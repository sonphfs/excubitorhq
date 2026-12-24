# Threat model for the Opsgenie export tool

This is the short threat model that backlog task EXC-104 asks for ([backlog](../backlog.md)). It must be merged before the code of EXC-137 is written. It covers the standalone command-line tool only: raw capture (v0.1.0) and the offline conversion to neutral JSON (v0.1.1). The server has its own model in [threat-model.md](../threat-model.md), whose section "Opsgenie raw capture tool" lists the same four threats.

> **Status: Proposed, 2026-12-24.** The controls T1 to T5 of the raw capture (EXC-137) are implemented and tested against a fake server; see [capture.md](capture.md). T6 is implemented and tested in the conversion step; see [convert.md](convert.md). No real Opsgenie account has been available to the project (EXC-056, EXC-057).

## What the tool handles

- **A secret:** one Opsgenie API key, supplied by the person who runs the tool.
- **Personal data:** names, email addresses and phone numbers of the people in the account. They appear in the raw capture and again in the neutral JSON ([neutral-schema.md](neutral-schema.md)).
- **One network peer:** the Opsgenie API at `https://api.opsgenie.com` or `https://api.eu.opsgenie.com`. The conversion step uses no network.
- **Trust boundaries:** the user's machine and file system on one side, the network and the vendor's API on the other. The tool runs with the user's own rights and has no server, no listener and no database.

## Threats and mitigations

Each mitigation is a "Done when" criterion of EXC-137 or EXC-141, quoted from the backlog.

| # | STRIDE | Threat | Mitigation | Criterion quoted |
| --- | --- | --- | --- | --- |
| T1 | I | The API key leaks through a log line, an error message, the shell history or the process list | The key comes from the environment only, never from a command-line argument, and no output path prints it | EXC-137: "The API key is read from an environment variable and never logged." |
| T2 | I | Another user of the machine, a backup or a shared folder reads the capture, which holds names, email addresses and phone numbers | Files and the capture directory are created with owner-only permissions, not tightened after the write | EXC-137: "Output files are created readable by the owner only" |
| T3 | I | The person who runs the tool does not know the files hold personal data, and commits, uploads or attaches them to an issue | The capture command and the conversion report both say so in plain words | EXC-137: "a personal data warning is shown". EXC-141: "The report warns that the files hold personal data." |
| T4 | S, T, I | An attacker on the network path reads the key and the data, or alters the responses | TLS verification is always on and the tool offers no way to switch it off | EXC-137: "there is no flag to turn off TLS verification" |
| T5 | I | The key or the data is sent to a host other than the Opsgenie API: a redirect, a paging link in a response that names another host, telemetry, an update check | The client sends requests to the two API hosts only, refuses redirects and paging links that leave them, and a test on a fake server proves it | EXC-137: "no request goes to any destination other than the Opsgenie API (tested)" |
| T6 | I, R | An object that could not be converted disappears, and the user believes the saved data is complete | Every skipped object is in the `skipped` array and in the report | EXC-141: "Each object skipped during conversion has one line in the report with the reason; nothing is skipped silently." |

## Notes for the implementation of EXC-137

These follow from the criteria above. They are proposals for the developer, not new criteria.

- **T1.** Do not print request headers in any debug mode. Error messages show the request path and the status code, never the `Authorization` header. The manifest file records the base URL and the time, never the key.
- **T2.** Proposed modes: `0700` for the directory and `0600` for files, set at creation. On Windows the equivalent is not defined yet (open point 2).
- **T4.** No `--insecure` flag, no environment variable with that effect, and no option to load an extra CA bundle in v0.1.0.
- **T5.** The list-users response returns paging links as full URLs. The client builds the next request from `offset` and `limit` itself, or checks that the link's host is the configured API host. The fake-server test fails on any connection to another address.
- **T5.** The conversion step opens no socket. EXC-138 states "Converts from the raw capture, with no network", and EXC-143 requires that it "runs without network".
- **T3.** The neutral format has no field for a key or a token, and its schema rejects unknown fields, so a secret in a raw response cannot be copied into the neutral document.

## Not covered by a criterion

These are real risks with no matching criterion in EXC-137 or EXC-141. They are recorded here so that the developer and the project owner see them.

1. **The key can do more than read.** The vendor's pages say write requests fail when the key's integration is read-only. Proposed: the usage document tells the user to create a read-only key and to delete it after the capture. The tool itself only sends `GET` requests; proposed as a test in EXC-137.
2. **File permissions on Windows.** "Readable by the owner only" has no single meaning there. Not decided. The first version sets no access list on Windows, so the files inherit the permissions of the parent directory; the usage page says so.
3. **Proxy settings.** An `HTTPS_PROXY` variable would route requests through a third host. TLS still protects the content, but the destination criterion needs a decision: honor the proxy, or ignore it. The first version ignores it, which is the strict reading of the criterion; a user who can only reach the internet through a proxy cannot use the tool.
4. **Secrets inside raw responses.** The Get Integration sample shows no key, but this is unverified on a real account. The raw capture must be treated as holding secrets as well as personal data.
5. **The capture leaves the machine later.** The tool cannot prevent a user from sharing the files. EXC-057 keeps real captures "with the data provider or in private storage, never in the repository", and EXC-052 adds an anonymizer and a `testdata/` scanner.
6. **A tampered binary.** Covered by the release process, not by this page: signatures, checksum, SBOM and provenance in EXC-084.
7. **Rate limiting.** The API answers 429 when throttled. EXC-137 requires that "Pagination and rate limits are handled"; a retry loop must have a cap so that a bug cannot hammer the API with the user's key. The first version stops after 8 attempts per request.
