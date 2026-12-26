# Fixtures of the importer from Grafana OnCall

Both files were captured on 2026-12-26 with `excubitor grafana-oncall capture` from a sample installation of the public image `grafana/oncall:v1.16.11`. The installation was filled with made-up people and schedules by a script. Nothing here comes from a team that uses Grafana OnCall, and no name, address or number belongs to a person.

| File | Contents |
| --- | --- |
| `company.json` | A company made by hand, with teams, escalation chains, integrations, routes, a shift swap and nine schedules. Some objects of each kind cannot be imported |
| `rotations.json` | 40 schedules with random rotations: 20 like those of the web UI, and 20 made with the API. There is nothing else in it |

After the capture, the addresses of the integrations were changed to `oncall.example.com` with made-up tokens, and `final_shifts` was cut down to the address of the person, the start and the end. `final_shifts` is what Grafana OnCall itself says about the 30 days after the capture, and `TestThirtyDays` compares the import with it.

A fixture that a real team provides must be made anonymous before it is added.
