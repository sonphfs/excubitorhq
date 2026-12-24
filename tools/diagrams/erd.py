# SPDX-License-Identifier: Apache-2.0
"""Entity-relationship diagrams, built from docs/design/schema-v0.sql.

The tables, columns, primary keys and foreign keys are read from the SQL file
on every run, so the diagrams cannot drift from it. Only the placement of the
tables is written here: each diagram lists its columns of tables from left to
right, and a name that starts with "~" is drawn as a reference box for a table
whose columns are shown in another diagram.

Foreign keys to the organization table are not drawn: every table has one.
"""
import os
import re

SQL = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "docs", "design", "schema-v0.sql")

TABLE_W = 300
ROW_H = 16
HEAD_H = 26
STUB_H = 30
GAP_Y = 28
LANE = 8
TOP = 120
MARGIN = 30


def _split(body):
    parts, depth, cur = [], 0, ""
    for ch in body:
        depth += ch == "("
        depth -= ch == ")"
        if ch == "," and depth == 0:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    return [" ".join(p.split()) for p in parts + [cur] if p.strip()]


def parse(path=SQL):
    """Return {table: {"cols": [(name, type, not_null)], "pk": [...], "fks": [([cols], target)]}}."""
    with open(path, encoding="utf-8") as fh:
        sql = re.sub(r"--[^\n]*", "", fh.read())
    tables = {}
    for m in re.finditer(r"CREATE TABLE (\w+) \((.*?)\)\s*(?:PARTITION BY[^;]*)?;", sql, re.S):
        cols, pk, fks = [], [], []
        for part in _split(m.group(2)):
            key = re.match(r"(?:CONSTRAINT \w+ )?PRIMARY KEY \(([^)]*)\)", part)
            ref = re.match(r"(?:CONSTRAINT \w+ )?FOREIGN KEY \(([^)]*)\) REFERENCES (\w+)", part)
            if key:
                pk = [c.strip() for c in key.group(1).split(",")]
            elif ref:
                fks.append(([c.strip() for c in ref.group(1).split(",")], ref.group(2)))
            elif not re.match(r"(CONSTRAINT|UNIQUE|CHECK|EXCLUDE)\b", part):
                word = part.split()
                cols.append((word[0], word[1], "NOT NULL" in part or "GENERATED" in part))
                if "PRIMARY KEY" in part:
                    pk = [word[0]]
                inline = re.search(r"REFERENCES (\w+)", part)
                if inline:
                    fks.append(([word[0]], inline.group(1)))
        tables[m.group(1)] = {"cols": cols, "pk": pk, "fks": fks}
    return tables


LEGEND = ("How to read this diagram\n"
          "PK primary key, FK foreign key, ? nullable column. An arrow starts at the foreign key column and points to the referenced table.\n"
          "Every table carries organization_id and every foreign key includes it; the links to organization are not drawn.\n"
          "A grey dashed box is a table whose columns are shown in another diagram.")

LAYOUTS = [
    ("schema-identity", "Schema v0: identity and access", [
        ["organization", "team", "team_member"],
        ["users", "~chat_channel"],
        ["user_session", "api_token", "idempotency_key", "audit_log"],
    ]),
    ("schema-oncall", "Schema v0: schedules and escalation policies", [
        ["~team", "schedule", "escalation_policy"],
        ["schedule_layer", "schedule_override", "escalation_step"],
        ["schedule_layer_member", "oncall_shift_log", "~users", "~chat_channel"],
    ]),
    ("schema-alerting", "Schema v0: services, ingestion and alert groups", [
        ["~team", "~escalation_policy", "service", "integration", "integration_token"],
        ["alert_event", "alert_group", "silence"],
        ["alert_group_event", "escalation_run", "alert_group_timer", "~users"],
    ]),
    ("schema-notification", "Schema v0: notifications and chat", [
        ["~alert_group", "~escalation_run", "notification_rule", "contact_method", "notification_channel_config"],
        ["notification", "chat_identity", "chat_link_code", "chat_consumer_lease"],
        ["notification_attempt", "chat_action_token", "chat_channel", "~users"],
    ]),
]

DOMAINS = [
    ("Identity and access", ["organization", "users", "team", "team_member", "user_session", "api_token",
                             "idempotency_key", "audit_log"]),
    ("Schedules and escalation policies", ["schedule", "schedule_layer", "schedule_layer_member",
                                           "schedule_override", "oncall_shift_log", "escalation_policy",
                                           "escalation_step"]),
    ("Services and ingestion", ["service", "integration", "integration_token", "alert_event"]),
    ("Alert groups and engine", ["alert_group", "alert_group_event", "escalation_run", "alert_group_timer",
                                 "silence"]),
    ("Notifications", ["notification_rule", "contact_method", "notification", "notification_attempt",
                       "notification_channel_config"]),
    ("Chat", ["chat_channel", "chat_identity", "chat_link_code", "chat_action_token", "chat_consumer_lease"]),
]


def _label(name, table):
    rows = [name]
    fk_cols = {c for cols, target in table["fks"] if target != "organization" for c in cols if c != "organization_id"}
    for col, kind, not_null in table["cols"]:
        tag = "PK" if col in table["pk"] else "FK" if col in fk_cols else ""
        rows.append("%s|%s|%s%s" % (tag, col, kind, "" if not_null or col in table["pk"] else "?"))
    return "\n".join(rows)


def _build(name, title, columns, tables):
    shown = [t.lstrip("~") for col in columns for t in col]
    # Geometry of every box, gutters still unknown: y first.
    boxes = {}
    for ci, col in enumerate(columns):
        y = TOP
        for entry in col:
            stub = entry.startswith("~")
            t = entry.lstrip("~")
            h = STUB_H if stub else HEAD_H + ROW_H * len(tables[t]["cols"]) + 6
            boxes[t] = {"col": ci, "y": y, "h": h, "stub": stub}
            y += h + GAP_Y
    # Edges and lane allocation per gutter. Gutter g lies left of column g.
    lanes = [0] * (len(columns) + 1)
    channel = 0
    plan = []
    for t in shown:
        if boxes[t]["stub"]:
            continue
        names = [c[0] for c in tables[t]["cols"]]
        for cols, target in tables[t]["fks"]:
            if target == "organization":
                continue
            if target not in boxes:
                raise SystemExit("%s: %s references %s, which is not placed" % (name, t, target))
            col = [c for c in cols if c != "organization_id"][0]
            cy = boxes[t]["y"] + HEAD_H + ROW_H * names.index(col) + ROW_H / 2 + 2
            ci, pj = boxes[t]["col"], boxes[target]["col"]
            if pj == ci:
                side, gut_a, gut_b, enter = "L", ci, ci, "L"
            elif pj == ci + 1:
                side, gut_a, gut_b, enter = "R", ci + 1, ci + 1, "L"
            elif pj == ci - 1:
                side, gut_a, gut_b, enter = "L", ci, ci, "R"
            elif pj > ci:
                side, gut_a, gut_b, enter = "R", ci + 1, pj, "L"
            else:
                side, gut_a, gut_b, enter = "L", ci, pj + 1, "R"
            lane_a = lanes[gut_a]
            lanes[gut_a] += 1
            lane_b, chan = lane_a, None
            if gut_b != gut_a:
                lane_b = lanes[gut_b]
                lanes[gut_b] += 1
                chan = channel
                channel += 1
            plan.append((t, target, cy, side, gut_a, lane_a, gut_b, lane_b, enter, chan))
    widths = [max(60, 36 + LANE * n) for n in lanes]
    left = [0] * len(columns)
    x = MARGIN
    for ci in range(len(columns)):
        x += widths[ci]
        left[ci] = x
        x += TABLE_W
    total_w = x + widths[-1] + MARGIN
    gut_x = [MARGIN + sum(widths[:g]) + TABLE_W * g for g in range(len(columns) + 1)]

    nodes = []
    bottom = 0
    for t in shown:
        b = boxes[t]
        nodes.append((t, "stub" if b["stub"] else "table", left[b["col"]], b["y"], TABLE_W, b["h"],
                      t if b["stub"] else _label(t, tables[t])))
        bottom = max(bottom, b["y"] + b["h"])
    incoming = {}
    for p in plan:
        incoming.setdefault((p[1], p[8]), []).append(p)
    edges = []
    for (target, enter), group in incoming.items():
        b = boxes[target]
        group.sort(key=lambda p: p[2])
        for k, (t, _, cy, side, gut_a, lane_a, gut_b, lane_b, _, chan) in enumerate(group):
            ty = b["y"] + b["h"] * (k + 1) / (len(group) + 1)
            sx = left[boxes[t]["col"]] + (TABLE_W if side == "R" else 0)
            tx = left[b["col"]] + (TABLE_W if enter == "R" else 0)
            ax = gut_x[gut_a] + 18 + LANE * lane_a
            if chan is None:
                pts = [(sx, cy), (ax, cy), (ax, ty), (tx, ty)]
            else:
                bx = gut_x[gut_b] + 18 + LANE * lane_b
                top = TOP - 14 - LANE * chan
                pts = [(sx, cy), (ax, cy), (ax, top), (bx, top), (bx, ty), (tx, ty)]
            edges.append((t, target, [(int(round(px)), int(round(py))) for px, py in pts], "", {"color": "#5b6b7f"}))
    nodes.append(("legend", "note", MARGIN + 30, bottom + 30, min(total_w - 2 * MARGIN - 60, 1080), 96, LEGEND))
    return {"name": name, "title": title, "size": (int(total_w), int(bottom + 150)), "nodes": nodes, "edges": edges}


def _overview(tables):
    """All tables grouped by area, with the number of foreign keys between areas."""
    area_of = {t: i for i, (_, names) in enumerate(DOMAINS) for t in names}
    missing = sorted(set(tables) - set(area_of))
    if missing:
        raise SystemExit("schema-overview: tables without an area: %r" % missing)
    count = {}
    for t, table in tables.items():
        for _, target in table["fks"]:
            a, b = area_of[t], area_of[target]
            if target != "organization" and a != b:
                count[(a, b)] = count.get((a, b), 0) + 1
    pairs = sorted(count)
    cross = [p for p in pairs if p[0] // 3 != p[1] // 3]
    far = [p for p in pairs if p[0] // 3 == p[1] // 3 and abs(p[0] - p[1]) == 2]
    gw, gh, gap, chip_h, pad = 470, 196, 110, 26, 14
    top_y = 110 + 18 * len([p for p in far if p[0] < 3])
    low_y = top_y + gh + 50 + 18 * len(cross)
    xs = [60 + (gw + gap) * c for c in range(3)]
    geo = {i: (xs[i % 3], top_y if i < 3 else low_y) for i in range(6)}
    nodes = []
    for i, (title, names) in enumerate(DOMAINS):
        x, y = geo[i]
        nodes.append(("d%d" % i, "group", x, y, gw, gh, title))
        cw = (gw - 3 * pad) // 2
        for k, t in enumerate(names):
            nodes.append(("t_" + t, "tname", x + pad + (k % 2) * (cw + pad), y + 40 + (k // 2) * (chip_h + 8),
                          cw, chip_h, "%s (%d)" % (t, len(tables[t]["cols"]))))
    ports = {}

    def port(i, side):
        """Next free x on the top or bottom side of area i."""
        k = ports.get((i, side), 0)
        ports[(i, side)] = k + 1
        return geo[i][0] + 50 + 42 * k

    edges, side_rows, lane, far_top, far_low = [], {}, 0, 0, 0
    for a, b in pairs:
        (ax, ay), (bx, by) = geo[a], geo[b]
        if a // 3 != b // 3:
            y = top_y + gh + 34 + 18 * lane
            lane += 1
            sa, sb = ("B", "T") if a < 3 else ("T", "B")
            pa, pb = port(a, sa), port(b, "B" if b < 3 else "T")
            pts = [(pa, ay + gh if a < 3 else ay), (pa, y), (pb, y), (pb, by + gh if b < 3 else by)]
        elif abs(a - b) == 1:
            k = side_rows.get((min(a, b)), 0)
            side_rows[min(a, b)] = k + 1
            y = ay + 70 + 56 * k
            pts = [(ax + gw, y), (bx, y)] if b > a else [(ax, y), (bx + gw, y)]
        else:
            if a < 3:
                y = top_y - 22 - 18 * far_top
                far_top += 1
                pa, pb = port(a, "T"), port(b, "T")
                pts = [(pa, ay), (pa, y), (pb, y), (pb, by)]
            else:
                y = low_y + gh + 22 + 18 * far_low
                far_low += 1
                pa, pb = port(a, "B"), port(b, "B")
                pts = [(pa, ay + gh), (pa, y), (pb, y), (pb, by + gh)]
        edges.append(("d%d" % a, "d%d" % b, pts, "%d FK" % count[(a, b)], {"color": "#5b6b7f"}))
    note = ("How to read this diagram\n"
            "Each box is a table with its number of columns. An arrow from one area to another carries the number of foreign keys that point that way.\n"
            "Foreign keys inside an area, and the organization_id link that every table has, are not drawn. The columns are in the four detailed diagrams.")
    bottom = low_y + gh + 30 + 18 * far_low
    nodes.append(("legend", "note", 60, bottom + 10, xs[2] + gw - 60, 80, note))
    return {"name": "schema-overview", "title": "Schema v0: %d tables in six areas" % len(tables),
            "size": (xs[2] + gw + 60, bottom + 110), "nodes": nodes, "edges": edges}


def diagrams():
    tables = parse()
    placed = {t for _, _, cols in LAYOUTS for col in cols for t in col if not t.startswith("~")}
    missing = sorted(set(tables) - placed)
    if missing:
        raise SystemExit("tables not drawn in any detailed diagram: %r" % missing)
    return [_overview(tables)] + [_build(n, t, c, tables) for n, t, c in LAYOUTS]
