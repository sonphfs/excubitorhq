#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that every query stays inside one organization (EXC-114, ADR-0009).

Q1  organization_id is the first parameter of every query.
Q2  Every table of a query is filtered by that parameter, or joined on
    organization_id to a table that is. An OR beside that condition would
    undo it.
Q3  The package store has no SQL outside of its query files.

The check reads the text of the query, so it asks for a plain style: when a
query names several tables, each one has an alias, and organization_id is
written with the alias.

A query that must run before the organization is known has a line in
ALLOWED with the reason (Q4).
"""

import pathlib
import re
import subprocess
import sys

ALLOWED = {
    "GetUserOfAPIToken": "a request sends only its token, and the token tells the organization",
    "GetUserOfSession": "a request sends only its session, and the session tells the organization",
    "GetIntegrationOfToken": "an alert source sends only its token, and the token tells the organization",
}

QUERIES = re.compile(r"^internal/store/queries/.*\.sql$")
STORE_GO = re.compile(r"^internal/store/(?!gen/).*(?<!_test)\.go$")
STATEMENT = re.compile(r"[`\"]\s*(?:SELECT|INSERT|UPDATE|DELETE|WITH|MERGE)\b", re.IGNORECASE)
NAME = re.compile(r"^-- name: (\w+) :\w+[ \t]*$", re.MULTILINE)
COMMENT = re.compile(r"--[^\n]*|/\*.*?\*/", re.DOTALL)
STRING = re.compile(r"'(?:[^']|'')*'")
KEYWORDS = (
    "where|set|on|using|join|inner|left|right|full|cross|natural|order|group|having|limit|offset|for|union"
    "|except|intersect|returning|values|select|default|from|when|and|or|window|fetch|do"
)
TABLE = re.compile(
    r"\b(?P<verb>delete\s+from|insert\s+into|merge\s+into|from|join|update|using)\s+(?:only\s+)?(?P<table>[a-z_][\w.]*)"
    rf"(?:\s+(?:as\s+)?(?!(?:{KEYWORDS})\b)(?P<alias>[a-z_]\w*))?"
)
COMMA_TABLE = re.compile(r"\bfrom\s+[a-z_][\w.]*(?:\s+(?:as\s+)?[a-z_]\w*)?\s*,")
CTE = re.compile(r"(?:\bwith\s+(?:recursive\s+)?|\)\s*,\s*)([a-z_]\w*)\s*(?:\([^()]*\)\s*)?as\s+(?:(?:not\s+)?materialized\s+)?\(")
PARAMETER = r"(?:@organization_id\b|\$1(?!\d)|sqlc\.arg\(\s*organization_id\s*\))"
COLUMN = r"(?:([a-z_]\w*)\.)?organization_id"
FILTER = re.compile(rf"(?<![\w.@]){COLUMN}\s*=\s*{PARAMETER}|{PARAMETER}\s*=\s*{COLUMN}(?!\w)")
JOINED = re.compile(r"(?<![\w.])([a-z_]\w*)\.organization_id\s*=\s*([a-z_]\w*)\.organization_id\b")
INSERT = re.compile(rf"\binsert\s+into\s+(\w+)(?:\s+as\s+\w+)?\s*\(\s*(\w+)[^)]*\)\s*(?:values\s*\(|select\s+)\s*{PARAMETER}")
WORD = re.compile(r"[()]|\w+")
CLAUSES = {"where", "on", "join", "from", "group", "order", "having", "limit", "for", "union", "returning", "select", "set", "using"}
ANY_PARAMETER = re.compile(r"@\w+|\$\d+|sqlc\.n?arg\(\s*\w+\s*\)")


def split(text):
    """Yield (name, line number, statement) for each query of a file."""
    marks = list(NAME.finditer(text))
    for mark, following in zip(marks, [*marks[1:], None]):
        body = text[mark.end():following.start() if following else len(text)]
        yield mark[1], text.count("\n", 0, mark.start()) + 1, body


def undone(sql, match):
    """Tell whether an OR stands beside a condition, in the same parentheses."""
    before = [m[0] for m in WORD.finditer(sql, 0, match.start())][::-1]
    after = [m[0] for m in WORD.finditer(sql, match.end())]
    for words, opening, closing in ((before, ")", "("), (after, "(", ")")):
        depth = 0
        for word in words:
            if word == opening:
                depth += 1
            elif word == closing:
                depth -= 1
                if depth < 0:
                    break
            elif depth == 0 and word in CLAUSES:
                break
            elif depth == 0 and word == "or":
                return True
    return False


def problems_of(statement):
    sql = STRING.sub("''", COMMENT.sub(" ", statement)).lower()
    parameters = ANY_PARAMETER.findall(sql)
    if not parameters:
        return ["has no parameter organization_id (Q1)"]
    positional = any(p.startswith("$") for p in parameters)
    if positional and not FILTER.search(sql) and not INSERT.search(sql):
        return ["does not use $1 as organization_id (Q1)"]
    if not positional and "organization_id" not in parameters[0]:
        return ["does not have organization_id as its first parameter (Q1)"]
    if COMMA_TABLE.search(sql):
        return ["lists tables with a comma; write JOIN, so that the check can follow it (Q2)"]

    ctes = set(CTE.findall(sql))
    tables = {}
    # "ON CONFLICT DO UPDATE SET", "FOR UPDATE OF" and "IS DISTINCT FROM" name no table.
    plain = re.sub(r"\bdo\s+update\b|\bfor\s+(?:no\s+key\s+)?update\b(?:\s+of\s+\w+)?|\bdistinct\s+from\b", " ", sql)
    inserted = {m[1]: m[2] for m in INSERT.finditer(sql)}
    found = []
    for match in TABLE.finditer(plain):
        table, alias = match["table"], match["alias"] or match["table"]
        if table in ctes:
            continue
        if match["verb"].startswith("insert"):
            wanted = "id" if table == "organization" else "organization_id"
            if inserted.get(table) != wanted:
                found.append(f"inserts into {table} without {wanted} as the first column and value (Q2)")
            continue
        if alias in tables:
            found.append(f"uses the name {alias} for two tables; give each its own alias (Q2)")
        tables[alias] = table

    for match in (*FILTER.finditer(sql), *JOINED.finditer(sql)):
        if undone(sql, match):
            found.append(f"undoes {match[0]} with an OR; put the OR in parentheses (Q2)")

    safe = set()
    for match in FILTER.finditer(sql):
        alias = match[1] or match[2]
        if alias:
            safe.add(alias)
        elif len(tables) == 1:
            safe.update(tables)
    links = JOINED.findall(sql)
    changed = True
    while changed:
        changed = False
        for a, b in links:
            if (a in safe) != (b in safe):
                safe.update((a, b))
                changed = True
    for alias, table in tables.items():
        if alias not in safe:
            name = table if alias == table else f"{table} AS {alias}"
            found.append(f"does not limit {name} to the organization (Q2)")
    return found


def problems(name, text):
    if QUERIES.search(name):
        for query, line, statement in split(text):
            if query not in ALLOWED:
                for problem in problems_of(statement):
                    yield f"{name}:{line}: {query} {problem}"
    elif STORE_GO.search(name):
        for match in STATEMENT.finditer(text):
            line = text.count("\n", 0, match.start()) + 1
            yield f"{name}:{line}: SQL outside of internal/store/queries (Q3)"


def main():
    names = subprocess.run(["git", "ls-files", "-z"], check=True, capture_output=True).stdout.decode().split("\0")
    files = {n: pathlib.Path(n).read_text(encoding="utf-8") for n in names
             if (QUERIES.search(n) or STORE_GO.search(n)) and pathlib.Path(n).is_file()}
    queries = [q for n, text in files.items() if QUERIES.search(n) for q, _, _ in split(text)]
    found = [p for n, text in files.items() for p in problems(n, text)]
    found += [f"tools/check/orgquery.py: the allowed query {q} does not exist" for q in ALLOWED if q not in queries]
    print(*found, sep="\n", end="\n" if found else "")
    print(f"{len(queries)} queries checked for the organization, {len(found)} problems.")
    return 1 if found or not queries else 0


if __name__ == "__main__":
    sys.exit(main())
