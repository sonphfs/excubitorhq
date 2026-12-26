# SPDX-License-Identifier: Apache-2.0
"""Diagram specifications: geometry and English labels.

A node is (id, kind, x, y, width, height, label).
An edge is (source, target, points, label, options). Points are absolute and
include the start and end points on the node borders. Options: both (arrow at
both ends), dashed, t (label position along the longest segment), dx, dy,
at (absolute label position).

Sources of truth for the content: system-analysis.md, docs/adr/0002, 0003,
0005, 0006, 0018, 0030, 0031, docs/implementation-analysis.md (deployment
profiles) and docs/threat-model.md. The schema diagrams are built in erd.py
from docs/design/schema-v0.sql.
The state machines follow system-analysis.md, the escalation flow follows
docs/specs/escalation-decision-table.md, and the last two follow ADR-0020
and ADR-0015.
"""
import erd

ARCHITECTURE = {
    "name": "architecture",
    "title": "Architecture: one binary, four roles, PostgreSQL as the only required dependency",
    "size": (1500, 760),
    "nodes": [
        ("bin", "group", 270, 50, 920, 240, "Excubitor: one Go binary, roles selected with --roles (default: all four in one process)"),
        ("pg", "group", 270, 380, 920, 340, "PostgreSQL: all state and the hot path queues"),
        ("src", "ext", 40, 130, 180, 130, "Alert sources\nAlertmanager,\nGrafana,\ngeneric webhook"),
        ("ingest", "role", 300, 130, 190, 130, "ingest\nauthenticates the token,\nwrites alert_event,\nreplies 202 after commit"),
        ("engine", "role", 530, 130, 190, 130, "engine\nnormalize, dedup,\nalert group state, routing,\nescalation, timers"),
        ("notifier", "role", 760, 130, 190, 130, "notifier\nsends from the outbox,\nretry, fallback channel,\nlease on sending"),
        ("api", "role", 990, 130, 170, 130, "api\nREST API, web UI,\ninbound chat\ngateway"),
        ("channels", "ext", 1260, 130, 200, 130, "Notification channels\nSlack, Telegram, email,\nSMS, voice, ntfy"),
        ("responder", "actor", 1260, 330, 200, 70, "Responder\non-call engineer"),
        ("inbox", "db", 300, 440, 190, 110, "alert_event\ninbox"),
        ("timer", "db", 530, 440, 190, 110, "alert_group_timer\ntimers"),
        ("outbox", "db", 760, 440, 190, 110, "notification\noutbox"),
        ("data", "db", 990, 440, 170, 110, "Configuration\nand state"),
        ("river", "db", 300, 600, 190, 100, "River\nbackground jobs only"),
        ("hint", "note", 560, 610, 600, 80, "Queue wake-up\nLISTEN/NOTIFY is only a hint. A 1-second poll is the fallback.\nEach role has its own connection pool and statement_timeout."),
        ("off", "ext", 40, 590, 180, 120, "Off the hot path\noutbound webhooks,\nimporters, analytics,\nstatus page, AI"),
    ],
    "edges": [
        ("src", "ingest", [(220, 195), (300, 195)], "1. webhook", {"dy": -16}),
        ("ingest", "inbox", [(365, 260), (365, 440)], "2. INSERT", {"at": (365, 350)}),
        ("inbox", "engine", [(452, 440), (452, 320), (568, 320), (568, 260)], "3. ordered batches", {"at": (510, 306)}),
        ("data", "engine", [(1075, 550), (1075, 578), (510, 578), (510, 195), (530, 195)], "4. read and update state", {"both": True, "t": 0.45}),
        ("engine", "timer", [(606, 260), (606, 440)], "5. INSERT timers", {"at": (606, 348)}),
        ("timer", "engine", [(672, 440), (672, 260)], "6. due rows, SKIP LOCKED", {"at": (672, 372)}),
        ("engine", "outbox", [(708, 260), (708, 300), (798, 300), (798, 440)], "7. INSERT", {"at": (798, 348)}),
        ("outbox", "notifier", [(893, 440), (893, 260)], "8. claim with lease", {"at": (893, 372)}),
        ("notifier", "channels", [(855, 130), (855, 95), (1360, 95), (1360, 130)], "9. send"),
        ("channels", "responder", [(1360, 260), (1360, 330)], "page"),
        ("responder", "api", [(1260, 365), (1110, 365), (1110, 260)], "10. ack, resolve, snooze", {"dy": -1}),
        ("api", "data", [(1040, 260), (1040, 440)], "11. update state, delete timers", {"at": (1080, 412)}),
        ("river", "off", [(300, 650), (220, 650)], "", {"dashed": True}),
    ],
}

CONTEXT = {
    "name": "system-context",
    "title": "System context: who and what the system talks to",
    "size": (1420, 760),
    "nodes": [
        ("sources", "group", 40, 150, 300, 300, "Alert sources"),
        ("chan", "group", 1080, 150, 300, 300, "Notification channels"),
        ("am", "ext", 60, 190, 260, 50, "Alertmanager"),
        ("graf", "ext", 60, 255, 260, 50, "Grafana"),
        ("hook", "ext", 60, 320, 260, 50, "Generic webhook"),
        ("hb", "ext", 60, 385, 260, 50, "Heartbeat senders"),
        ("chat", "ext", 1100, 190, 260, 50, "Slack, Telegram"),
        ("mail", "ext", 1100, 255, 260, 50, "Email"),
        ("tel", "ext", 1100, 320, 260, 50, "SMS, voice calls"),
        ("push", "ext", 1100, 385, 260, 50, "Mobile push, ntfy"),
        ("exc", "core", 560, 240, 300, 130, "Excubitor\non-call and incident management,\nself-hosted: one Go binary\nand PostgreSQL"),
        ("idp", "ext", 400, 60, 200, 60, "OIDC identity provider"),
        ("tickets", "ext", 620, 60, 220, 60, "Jira, GitHub Issues, Linear"),
        ("deadman", "ext", 860, 60, 200, 60, "External dead-man check"),
        ("tf", "ext", 60, 530, 260, 60, "Terraform provider, CLI"),
        ("sre", "actor", 60, 650, 260, 70, "SRE, platform"),
        ("web", "actor", 400, 650, 300, 70, "Web users\nteam lead, engineering manager, admin"),
        ("stake", "actor", 740, 650, 280, 70, "Stakeholder, customer"),
        ("oncall", "actor", 1080, 650, 300, 70, "Responders\non-call engineer, incident commander"),
    ],
    "edges": [
        ("sources", "exc", [(340, 280), (560, 280)], "alerts, heartbeats", {"dy": -14}),
        ("exc", "chan", [(860, 270), (1080, 270)], "pages", {"dy": -14}),
        ("chan", "exc", [(1080, 340), (860, 340)], "ack, resolve, snooze", {"dy": 14}),
        ("exc", "idp", [(600, 240), (600, 180), (500, 180), (500, 120)], "sign-in", {"dy": -1}),
        ("exc", "tickets", [(730, 240), (730, 120)], "action items"),
        ("exc", "deadman", [(820, 240), (820, 180), (960, 180), (960, 120)], "canary ping", {"dy": -1}),
        ("sre", "tf", [(190, 650), (190, 590)], ""),
        ("tf", "exc", [(320, 560), (600, 560), (600, 370)], "REST API", {"t": 0.4, "dy": -1}),
        ("web", "exc", [(680, 650), (680, 370)], "web UI"),
        ("stake", "exc", [(880, 650), (880, 470), (800, 470), (800, 370)], "status page", {"t": 0.5}),
        ("oncall", "chan", [(1230, 650), (1230, 450)], "chat, phone"),
    ],
}

DEPLOYMENT = {
    "name": "deployment-profiles",
    "title": "Deployment profiles: same binary and schema, different redundancy",
    "size": (1420, 780),
    "nodes": [
        ("single", "group", 40, 60, 560, 680, "Single profile: reference target 99.5% per month, not a commitment"),
        ("ha", "group", 640, 60, 740, 680, "HA profile: reference target 99.95% per month"),
        ("s_src", "ext", 100, 130, 260, 60, "Alert sources"),
        ("s_proc", "role", 100, 290, 260, 110, "1 process\nroles: ingest, engine,\nnotifier, api"),
        ("s_pg", "db", 100, 540, 260, 120, "1 PostgreSQL\nversion 16 or later"),
        ("s_dm", "ext", 410, 310, 170, 70, "External\ndead-man check"),
        ("h_src", "ext", 800, 120, 240, 50, "Alert sources"),
        ("h_lb", "ext", 800, 215, 240, 50, "Load balancer"),
        ("h_r1", "role", 680, 320, 220, 90, "Replica 1\nall four roles"),
        ("h_r2", "role", 940, 320, 220, 90, "Replica 2\nall four roles"),
        ("h_pool", "ext", 760, 470, 320, 60, "PgBouncer, transaction mode\noptional"),
        ("h_pri", "db", 680, 600, 220, 110, "PostgreSQL\nprimary"),
        ("h_sby", "db", 1090, 600, 220, 110, "PostgreSQL\nstandby"),
        ("h_dm", "ext", 1200, 330, 160, 70, "External\ndead-man check"),
    ],
    "edges": [
        ("s_src", "s_proc", [(230, 190), (230, 290)], "webhooks"),
        ("s_proc", "s_pg", [(230, 400), (230, 540)], "SQL", {"both": True}),
        ("s_proc", "s_dm", [(360, 345), (410, 345)], "canary every 30 s", {"dy": -58, "dx": 60}),
        ("h_src", "h_lb", [(920, 170), (920, 215)], ""),
        ("h_lb", "h_r1", [(860, 265), (860, 290), (790, 290), (790, 320)], ""),
        ("h_lb", "h_r2", [(980, 265), (980, 290), (1050, 290), (1050, 320)], ""),
        ("h_r1", "h_pool", [(790, 410), (790, 440), (860, 440), (860, 470)], "", {"both": True}),
        ("h_r2", "h_pool", [(1050, 410), (1050, 440), (980, 440), (980, 470)], "", {"both": True}),
        ("h_pool", "h_pri", [(790, 530), (790, 600)], "SQL", {"both": True}),
        ("h_pri", "h_sby", [(900, 655), (1090, 655)], "replication", {"dy": -14}),
        ("h_sby", "h_pri", [(1090, 690), (900, 690)], "automatic failover", {"dashed": True, "dy": 14}),
        ("h_r2", "h_dm", [(1160, 365), (1200, 365)], "canary every 30 s, each replica", {"dy": -60, "dx": 10}),
    ],
}

TRUST = {
    "name": "trust-boundaries",
    "title": "Trust boundaries: where each flow is authenticated",
    "size": (1500, 780),
    "nodes": [
        ("internet", "untrusted", 40, 60, 320, 400, "Untrusted: internet"),
        ("opzone", "trusted", 40, 520, 320, 200, "Trusted: operator"),
        ("proc", "trusted", 430, 60, 640, 380, "Trusted: Excubitor process (all outgoing HTTP uses one shared client)"),
        ("store", "trusted", 430, 520, 500, 200, "Trusted: data"),
        ("third", "third", 1140, 60, 320, 520, "Third parties: authenticated, not trusted"),
        ("outzone", "untrusted", 1140, 620, 320, 100, "Untrusted: outgoing HTTP targets"),
        ("src", "ext", 60, 110, 280, 80, "Alert sources, heartbeat senders\nintegration token,\nstored as a hash"),
        ("browser", "ext", 60, 220, 280, 80, "User browsers, API clients\nsession cookie with CSRF,\nor API token"),
        ("visitor", "ext", 60, 330, 280, 80, "Status page visitors\npublic, read-only,\nrate limited"),
        ("operator", "actor", 60, 580, 280, 90, "Operator\nCLI, deployment defaults,\nmaster key outside the database"),
        ("ingest", "role", 460, 110, 160, 80, "ingest"),
        ("api", "role", 650, 110, 390, 80, "api\nREST API, web UI, inbound chat gateway"),
        ("engine", "role", 460, 300, 200, 90, "engine\nCEL sandbox"),
        ("notifier", "role", 840, 300, 200, 90, "notifier\nsends to channels"),
        ("pgdb", "db", 550, 570, 260, 120, "PostgreSQL\nsecrets encrypted,\ntokens stored as hashes"),
        ("slack", "ext", 1160, 105, 280, 58, "Slack\nrequests verified by signing secret"),
        ("tg", "ext", 1160, 180, 280, 58, "Telegram\nsecret_token, linked from.id"),
        ("sms", "ext", 1160, 255, 280, 58, "SMS and voice provider\nsigned status callbacks"),
        ("idp", "ext", 1160, 330, 280, 58, "OIDC identity provider\naccounts linked by iss and sub"),
        ("relay", "ext", 1160, 405, 280, 58, "Push relay\nend-to-end encrypted content"),
        ("ai", "ext", 1160, 480, 280, 58, "AI provider\nsecrets filtered before sending"),
        ("out", "ext", 1160, 655, 280, 50, "Webhooks, workflow actions"),
    ],
    "edges": [
        ("src", "ingest", [(340, 150), (460, 150)], ""),
        ("browser", "api", [(340, 250), (700, 250), (700, 190)], ""),
        ("visitor", "api", [(340, 370), (400, 370), (400, 270), (760, 270), (760, 190)], ""),
        ("third", "api", [(1140, 150), (1040, 150)], "inbound", {"dy": -14}),
        ("proc", "third", [(1070, 345), (1140, 345)], "outbound", {"dy": -14}),
        ("proc", "out", [(1000, 440), (1000, 680), (1160, 680)], "HMAC signature, SSRF filter", {"t": 0.3}),
        ("proc", "store", [(680, 440), (680, 520)], "SQL, one pool per role", {"both": True}),
        ("operator", "store", [(340, 640), (430, 640)], "database credentials", {"at": (385, 690)}),
        ("operator", "proc", [(340, 600), (395, 600), (395, 420), (430, 420)], "host access", {"t": 0.5}),
    ],
}

OVERVIEW = {
    "name": "overview",
    "title": "Excubitor at a glance: from alert to postmortem in one self-hosted binary",
    "size": (1500, 800),
    "nodes": [
        ("stages", "group", 30, 56, 1440, 300, "What it does"),
        ("base", "group", 30, 376, 1440, 280, "What it runs on"),
        ("s1", "card_blue", 60, 96, 310, 190, "1  Signals\nWebhooks from Alertmanager,\nGrafana or any tool.\nCEL mapping, dedup, grouping,\nsilences, maintenance windows,\nheartbeats"),
        ("s2", "card_green", 420, 96, 310, 190, "2  Dispatch\nMulti-layer schedules, overrides,\nshift swaps.\nEscalation policies with repeat.\nSlack, Telegram, email, SMS,\nvoice, ntfy"),
        ("s3", "card_amber", 780, 96, 310, 190, "3  Coordinate\nDeclare an incident from chat.\nRoles, a dedicated channel\nor Telegram topic, a timeline.\nStatus page updates"),
        ("s4", "card_purple", 1140, 96, 310, 190, "4  Learn\nPostmortem drafted from\nthe timeline.\nAction items synced to trackers.\nMTTA, MTTR, on-call load"),
        ("c1", "chip", 115, 304, 200, 30, "paging core: M1a to M1c"),
        ("c2", "chip", 475, 304, 200, 30, "paging core: M1a to M1c"),
        ("c3", "chip", 835, 304, 200, 30, "M2, status page in M5"),
        ("c4", "chip", 1195, 304, 200, 30, "M5"),
        ("ingest", "role", 280, 420, 200, 80, "ingest\nwrite first, reply after commit"),
        ("engine", "role", 520, 420, 200, 80, "engine\nstate, routing, escalation"),
        ("notifier", "role", 760, 420, 200, 80, "notifier\nsend, retry, fallback"),
        ("api", "role", 1000, 420, 200, 80, "api\nREST, web UI, chat"),
        ("bin", "chip", 60, 445, 180, 30, "one Go binary, four roles"),
        ("pgdb", "db", 400, 545, 680, 90, "PostgreSQL\nthe only required dependency: data, inbox, timers and outbox"),
        ("two", "chip", 1240, 445, 200, 30, "two commands: init, then up"),
        ("g1", "card_green", 30, 680, 340, 96, "Durable before 202\nan alert is committed\nbefore the source gets a reply"),
        ("g2", "card_green", 397, 680, 340, 96, "Created once, sent at least once\n0 lost on a crash,\nduplicates bounded"),
        ("g3", "card_green", 764, 680, 340, 96, "No leader to lose\nany replica picks up a timer\non its next 1-second scan"),
        ("g4", "card_green", 1131, 680, 339, 96, "A pager that watches itself\na canary crosses the hot path\nevery 30 seconds"),
    ],
    "edges": [
        ("s1", "s2", [(370, 191), (420, 191)], ""),
        ("s2", "s3", [(730, 191), (780, 191)], ""),
        ("s3", "s4", [(1090, 191), (1140, 191)], ""),
        ("ingest", "pgdb", [(430, 500), (430, 551)], "", {"both": True}),
        ("engine", "pgdb", [(620, 500), (620, 546)], "", {"both": True}),
        ("notifier", "pgdb", [(860, 500), (860, 546)], "", {"both": True}),
        ("api", "pgdb", [(1050, 500), (1050, 551)], "", {"both": True}),
    ],
}

JOURNEY = {
    "name": "alert-journey",
    "title": "The journey of one alert, and the guarantee at each hop",
    "size": (1500, 640),
    "nodes": [
        ("src", "ext", 40, 70, 200, 90, "Alert source\nAlertmanager, Grafana,\nwebhook"),
        ("ingest", "role", 284, 70, 200, 90, "ingest\nauthenticate, write,\nreply 202"),
        ("engine", "role", 528, 70, 200, 90, "engine\ndedup, route,\nescalate"),
        ("notifier", "role", 772, 70, 200, 90, "notifier\nclaim, send,\nretry"),
        ("channel", "ext", 1016, 70, 200, 90, "Channel\nSlack, Telegram, email,\nSMS, voice, ntfy"),
        ("resp", "actor", 1260, 70, 200, 90, "Responder\nack, resolve,\nsnooze"),
        ("row1", "chip", 40, 190, 150, 28, "design guarantee"),
        ("g0", "card_green", 40, 236, 200, 130, "End-to-end latency\n99% under 10 s from\nreceived_at to the first\nnotification attempt"),
        ("g1", "card_green", 284, 236, 200, 130, "Durable before 202\nthe reply is sent only\nafter the commit"),
        ("g2", "card_green", 528, 236, 200, 130, "One page per problem\n1,000 events with one\nfingerprint: 1 alert group,\n1 page"),
        ("g3", "card_green", 772, 236, 200, 130, "No lost page\ncreated exactly once,\nsent at least once;\nduplicates bounded"),
        ("g4", "card_green", 1016, 236, 200, 130, "A channel can fail\nretry with backoff, then\nthe fallback channel"),
        ("g5", "card_green", 1260, 236, 200, 130, "Ack stops escalation\npending timers are deleted\nin the same transaction"),
        ("row2", "chip", 40, 398, 150, 28, "how it is checked"),
        ("e0", "card_grey", 40, 442, 200, 120, "Public benchmark\n500 alerts per second\nfor 10 minutes\nEXC-521, M1c"),
        ("e1", "card_grey", 284, 442, 200, 120, "Crash test\nkill -9 right after a 202;\nthe event is still processed\nEXC-152, M1a"),
        ("e2", "card_grey", 528, 442, 200, 120, "Exit criterion\nthrough two replicas\nM1a"),
        ("e3", "card_grey", 772, 442, 200, 120, "Chaos test\n20 rounds of kill -9 under\n50 alerts per second\nEXC-390, M1b"),
        ("e4", "card_grey", 1016, 442, 200, 120, "Built-in SLI\naccepted by at least\none channel within 60 s"),
        ("e5", "card_grey", 1260, 442, 200, 120, "Design record\nADR-0005"),
        ("foot", "note", 40, 584, 1420, 40, "Every figure is a design target until the measured result is published. No code exists yet."),
    ],
    "edges": [
        ("src", "ingest", [(240, 115), (284, 115)], ""),
        ("ingest", "engine", [(484, 115), (528, 115)], ""),
        ("engine", "notifier", [(728, 115), (772, 115)], ""),
        ("notifier", "channel", [(972, 115), (1016, 115)], ""),
        ("channel", "resp", [(1216, 115), (1260, 115)], ""),
        ("g0", "e0", [(215, 366), (215, 442)], "", {"dashed": True}),
        ("g1", "e1", [(384, 366), (384, 442)], "", {"dashed": True}),
        ("g2", "e2", [(628, 366), (628, 442)], "", {"dashed": True}),
        ("g3", "e3", [(872, 366), (872, 442)], "", {"dashed": True}),
        ("g4", "e4", [(1116, 366), (1116, 442)], "", {"dashed": True}),
        ("g5", "e5", [(1360, 366), (1360, 442)], "", {"dashed": True}),
        ("ingest", "g1", [(384, 160), (384, 236)], "", {"dashed": True}),
        ("engine", "g2", [(628, 160), (628, 236)], "", {"dashed": True}),
        ("notifier", "g3", [(872, 160), (872, 236)], "", {"dashed": True}),
        ("channel", "g4", [(1116, 160), (1116, 236)], "", {"dashed": True}),
        ("resp", "g5", [(1360, 160), (1360, 236)], "", {"dashed": True}),
        ("src", "g0", [(215, 160), (215, 236)], "", {"dashed": True}),
    ],
}


def _failure_rows():
    rows = [
        ("An ingest replica dies", "Reply only after commit\nAn event without a 202 was never accepted. The source retries.", "No accepted alert is lost"),
        ("An engine replica dies\nin the middle of a step", "Another replica takes the timer\nThe row lock is released; the next 1-second scan claims it.", "Step late by under 15 s\ndesign target"),
        ("A notifier replica dies\nin the middle of a send", "The lease expires\nAnother replica claims the notification and sends it.", "0 lost\nduplicates bounded by the requests in flight"),
        ("A channel provider is down", "Retry, then fall back\nBackoff first. When retries are exhausted, the fallback channel is used.", "Page on another channel"),
        ("The PostgreSQL primary fails\nHA profile", "Automatic failover to the standby\nReplicas reconnect to the new primary.", "Nothing lost\nwhile PostgreSQL keeps committed data"),
        ("The whole installation is down", "The canary goes silent\nThe 30-second canary stops reaching the external dead-man check.", "The operator is alerted\nby the external check"),
    ]
    nodes = [
        ("h1", "band", 40, 56, 360, 40, "If this fails"),
        ("h2", "band", 450, 56, 600, 40, "What the design does"),
        ("h3", "band", 1100, 56, 360, 40, "What you observe"),
    ]
    edges = []
    for i, (fail, does, see) in enumerate(rows):
        y = 112 + i * 96
        nodes += [("f%d" % i, "card_red", 40, y, 360, 80, fail),
                  ("d%d" % i, "card_blue", 450, y, 600, 80, does),
                  ("o%d" % i, "card_green", 1100, y, 360, 80, see)]
        edges += [("f%d" % i, "d%d" % i, [(400, y + 40), (450, y + 40)], ""),
                  ("d%d" % i, "o%d" % i, [(1050, y + 40), (1100, y + 40)], "")]
    nodes.append(("foot", "note", 40, 696, 1420, 40, "Design behavior from ADR-0003, ADR-0005 and ADR-0006. It becomes a measured result at M1b (chaos tests) and M1c (database chaos)."))
    return nodes, edges


_NODES, _EDGES = _failure_rows()
FAILURES = {
    "name": "failure-modes",
    "title": "What happens when something fails",
    "size": (1500, 756),
    "nodes": _NODES,
    "edges": _EDGES,
}

INTEGRATION = {
    "name": "integration-model",
    "title": "Integration model: four ways in, one normalized alert",
    "size": (1500, 740),
    "nodes": [
        ("l1", "card_blue", 40, 70, 400, 120, "1  Preset over the webhook\nAlertmanager, Grafana, generic webhook.\nCandidate presets: CloudWatch, Datadog,\nZabbix, Sentry and others"),
        ("l2", "card_green", 40, 215, 400, 120, "2  Compatibility endpoint\nAny tool that can send to PagerDuty:\nEvents API v2 format,\nonly the URL and key change"),
        ("l3", "card_amber", 40, 360, 400, 120, "3  Built-in transport\nHeartbeats, email,\nsynthetic checks"),
        ("l4", "card_purple", 40, 505, 400, 120, "4  External adapter\nA separate process polls or subscribes,\nthen posts to the webhook"),
        ("ingest", "role", 620, 230, 200, 120, "ingest\nauthenticate, apply limits,\nstore the raw payload,\nreply 202 after commit"),
        ("inbox", "db", 880, 235, 170, 110, "alert_event\nraw payload, inbox"),
        ("engine", "role", 1110, 230, 350, 120, "engine: CEL mapping\nthe preset of the integration runs\nin a sandbox with cost limits"),
        ("norm", "card_green", 1110, 410, 350, 120, "Normalized alert\ntitle, severity, status,\nlabels, fingerprint"),
        ("next", "role", 1110, 580, 350, 80, "Dedup, routing, escalation\nthe same path for every source"),
        ("bad", "card_red", 620, 420, 430, 100, "A payload that cannot be mapped\nis stored and reported to the integration owner.\nIt is never dropped silently"),
        ("rule", "note", 40, 660, 1010, 60, "No source-specific code on the hot path\nNo SDK and no outbound call is added for a source. Coverage grows through presets (data) and compatibility endpoints (protocols)."),
    ],
    "edges": [
        ("l1", "ingest", [(440, 130), (540, 130), (540, 250), (620, 250)], "M1a", {"at": (490, 130)}),
        ("l2", "ingest", [(440, 275), (620, 275)], "M1c", {"at": (490, 275)}),
        ("l3", "ingest", [(440, 420), (560, 420), (560, 305), (620, 305)], "M1c, M3, M6", {"at": (500, 420)}),
        ("l4", "ingest", [(440, 565), (585, 565), (585, 330), (620, 330)], "proposed", {"at": (500, 565), "dashed": True}),
        ("ingest", "inbox", [(820, 290), (880, 290)], ""),
        ("inbox", "engine", [(1050, 290), (1110, 290)], ""),
        ("engine", "norm", [(1285, 350), (1285, 410)], ""),
        ("norm", "next", [(1285, 530), (1285, 580)], ""),
        ("engine", "bad", [(1150, 350), (1150, 380), (835, 380), (835, 420)], "mapping failed", {"dashed": True, "at": (990, 380)}),
    ],
}

DOCMAP = {
    "name": "documentation-map",
    "title": "Documentation map: from the reason for the project to the code",
    "size": (1500, 520),
    "nodes": [
        ("why", "card_blue", 30, 70, 248, 230, "1  Why and for whom\nREADME\nWhy Excubitor\nRequirements and\ndifferentiators\nSegments and personas"),
        ("what", "card_green", 328, 70, 248, 230, "2  What it must do\nSystem analysis\nAcceptance criteria\nRequirements N8 to N25\nM1a scope\nSchedules and DST\nEscalation decision table\nMessages\nYAML configuration"),
        ("how", "card_purple", 626, 70, 248, 230, "3  How it is built\nArchitecture decision records\nCore schema draft\nAPI contract and OpenAPI\nIntegration model\nObservability conventions\nTest strategy\nThreat model"),
        ("when", "card_amber", 924, 70, 248, 230, "4  When and in what order\nRoadmap\nBacklog\nWork breakdown\nVersioning policy\nRelease runbook"),
        ("proof", "card_red", 1222, 70, 248, 230, "5  Evidence and code\nWrite-load spike\nWeaknesses and risks\nGo module skeleton\nCI: lint, test, build"),
        ("rule", "note", 30, 400, 1440, 90, "Traceability rule\nA statement in a later column traces back to an earlier one: a task cites the decision or requirement it implements,\nand a decision cites the requirement or design correction it answers. Evidence from column 5 is what moves a decision from Proposed to Accepted."),
    ],
    "edges": [
        ("why", "what", [(278, 185), (328, 185)], ""),
        ("what", "how", [(576, 185), (626, 185)], ""),
        ("how", "when", [(874, 185), (924, 185)], ""),
        ("when", "proof", [(1172, 185), (1222, 185)], ""),
        ("proof", "how", [(1346, 300), (1346, 350), (750, 350), (750, 300)], "measurements accept or reject decisions", {"dashed": True}),
    ],
}


ALERT_STATES = {
    "name": "alert-group-states",
    "title": "Alert group state machine",
    "size": (1380, 600),
    "nodes": [
        ("start", "actor", 40, 60, 220, 50, "First event with a new fingerprint"),
        ("firing", "core", 330, 220, 200, 70, "firing"),
        ("ack", "role", 760, 70, 220, 70, "acknowledged"),
        ("snoozed", "role", 760, 370, 220, 70, "snoozed"),
        ("resolved", "ext", 1140, 220, 180, 70, "resolved"),
        ("n1", "note", 40, 490, 620, 80, "Escalation\nEscalation runs only in the firing state. suppressed is a flag on the group,\nnot a state. It is checked when a notification would be created."),
        ("n2", "note", 700, 490, 620, 80, "After resolved\nA later event with the same fingerprint opens a new alert group."),
    ],
    "edges": [
        ("start", "firing", [(140, 110), (140, 255), (330, 255)], "opens the group", {"at": (230, 255)}),
        ("firing", "firing", [(350, 290), (350, 340), (290, 340), (290, 275), (330, 275)], "same fingerprint: repeat_count + 1", {"at": (190, 345)}),
        ("firing", "ack", [(400, 220), (400, 90), (760, 90)], "responder acks", {"at": (580, 90)}),
        ("ack", "firing", [(760, 125), (470, 125), (470, 220)], "acknowledgement expiry timer, no resolve", {"at": (615, 125)}),
        ("firing", "snoozed", [(400, 290), (400, 420), (760, 420)], "responder snoozes", {"at": (580, 420)}),
        ("snoozed", "firing", [(760, 385), (470, 385), (470, 290)], "snooze expiry timer", {"at": (615, 385)}),
        ("firing", "resolved", [(530, 255), (1140, 255)], "source sends resolved, or responder resolves", {"at": (835, 255)}),
        ("ack", "resolved", [(980, 105), (1230, 105), (1230, 220)], "resolved by source or responder", {"at": (1150, 105)}),
        ("snoozed", "resolved", [(980, 405), (1230, 405), (1230, 290)], "resolved by source or responder", {"at": (1150, 405)}),
    ],
}

NOTIFICATION_STATES = {
    "name": "notification-states",
    "title": "Notification state machine",
    "size": (1420, 500),
    "nodes": [
        ("start", "actor", 40, 165, 220, 70, "engine creates the row\nunique idempotency key"),
        ("pending", "role", 320, 165, 180, 70, "pending"),
        ("sending", "core", 760, 165, 180, 70, "sending"),
        ("sent", "actor", 1100, 60, 180, 70, "sent"),
        ("failed", "card_red", 1100, 280, 180, 70, "failed"),
        ("fb", "chip", 1010, 410, 370, 40, "a notification on the fallback channel is created"),
        ("n1", "note", 40, 380, 600, 80, "Check before sending\nBefore sending, notifier checks that the alert group is still firing."),
    ],
    "edges": [
        ("start", "pending", [(260, 200), (320, 200)], ""),
        ("pending", "sending", [(500, 185), (760, 185)], "notifier claims the row and takes a lease", {"at": (630, 165)}),
        ("sending", "pending", [(760, 218), (500, 218)], "send failed: retry with backoff", {"at": (630, 238)}),
        ("sending", "sending", [(800, 235), (800, 300), (900, 300), (900, 235)], "lease expired: another replica claims the row", {"at": (850, 316)}),
        ("sending", "sent", [(940, 185), (1010, 185), (1010, 95), (1100, 95)], "channel accepted the message", {"at": (975, 140)}),
        ("sending", "failed", [(940, 215), (1010, 215), (1010, 315), (1100, 315)], "retries exhausted", {"at": (1010, 268)}),
        ("failed", "fb", [(1190, 350), (1190, 410)], ""),
    ],
}

ESCALATION_FLOW = {
    "name": "escalation-flow",
    "title": "What the engine does when an escalation step comes due",
    "size": (1440, 720),
    "nodes": [
        ("due", "core", 40, 70, 200, 70, "A step comes due\n(the group is firing)"),
        ("q0", "card_amber", 300, 70, 220, 70, "Suppressed?\nDoes the group carry\nthe suppressed flag?"),
        ("q1", "card_amber", 600, 70, 300, 70, "Anyone to page?\nDoes the target resolve to a person\nwith a usable paging channel?"),
        ("page", "role", 1000, 70, 400, 70, "Create the notification rows and the timer for\nthe end of the wait, in one transaction (E01, E04)"),
        ("x0", "ext", 270, 220, 280, 80, "No notification and no further step.\nThe silence expiry timer starts\nescalation later (E08)"),
        ("skip", "ext", 590, 220, 320, 80, "No page. One notice in the shared channel.\nThe step is skipped at once, with no wait\n(E02, E03, E05)"),
        ("wait", "chip", 1080, 230, 320, 50, "the wait elapses with no acknowledgement"),
        ("q2", "card_amber", 1080, 360, 240, 70, "Last step?\nIs this the last step\nof the policy?"),
        ("next", "role", 700, 365, 280, 60, "The next step comes due (E10)"),
        ("q3", "card_amber", 1080, 490, 240, 70, "Repeats left?\nIs a repeat of the\npolicy left?"),
        ("loop", "role", 700, 495, 280, 60, "Loop number + 1: step 1 comes due\nwith new notification rows (E11)"),
        ("end", "card_red", 1000, 615, 400, 80, "End of the run (E12)\nOne notice with Ack and Resolve buttons in the\nshared channel. The group is marked unclaimed."),
        ("n1", "note", 40, 595, 900, 100, "At any time\nAn acknowledgement, a snooze or a resolve ends the escalation run (E14, E19, E21). A timer left behind is stale and does nothing (E26).\nIf a whole loop pages nobody, the run ends at once without the next loop (E13). Chat channel targets (E07) and failed notifications (E09)\nare in the decision table. Rows marked Proposed there wait for approval in EXC-266."),
    ],
    "edges": [
        ("due", "q0", [(240, 105), (300, 105)], ""),
        ("q0", "q1", [(520, 105), (600, 105)], "no", {"at": (560, 105)}),
        ("q0", "x0", [(410, 140), (410, 220)], "yes", {"at": (410, 180)}),
        ("q1", "page", [(900, 105), (1000, 105)], "yes", {"at": (950, 105)}),
        ("q1", "skip", [(750, 140), (750, 220)], "no", {"at": (750, 180)}),
        ("page", "wait", [(1240, 140), (1240, 230)], ""),
        ("wait", "q2", [(1240, 280), (1240, 360)], ""),
        ("skip", "q2", [(910, 260), (1030, 260), (1030, 380), (1080, 380)], ""),
        ("q2", "next", [(1080, 410), (980, 410)], "no", {"at": (1030, 410)}),
        ("q2", "q3", [(1200, 430), (1200, 490)], "yes", {"at": (1200, 460)}),
        ("q3", "loop", [(1080, 525), (980, 525)], "yes", {"at": (1030, 525)}),
        ("q3", "end", [(1200, 560), (1200, 615)], "no", {"at": (1200, 588)}),
        ("next", "due", [(700, 395), (170, 395), (170, 140)], ""),
        ("loop", "due", [(700, 525), (110, 525), (110, 140)], ""),
    ],
}

SECRETS = {
    "name": "secret-storage",
    "title": "How secrets and tokens are stored",
    "size": (1500, 650),
    "nodes": [
        ("g1", "third", 40, 60, 310, 250, "Outside the database"),
        ("g2", "group", 430, 60, 420, 250, "In process memory only"),
        ("g3", "trusted", 1020, 60, 440, 250, "PostgreSQL: row of the secret"),
        ("mk", "ext", 70, 120, 250, 90, "Master key, 32 bytes\nenvironment variable or file\nidentified by a key ID"),
        ("dk", "role", 460, 110, 360, 60, "Data key: random, one per secret value"),
        ("sv", "role", 460, 220, 360, 60, "Secret value, for example a bot token"),
        ("r1", "chip", 1050, 105, 380, 40, "ID of the master key that was used"),
        ("r2", "chip", 1050, 160, 380, 40, "encrypted data key and its nonce"),
        ("r3", "chip", 1050, 230, 380, 40, "ciphertext and its nonce"),
        ("g4", "trusted", 1020, 360, 440, 130, "PostgreSQL: row of the token"),
        ("tk", "actor", 40, 390, 330, 70, "Token: type prefix and 256 bits from\ncrypto/rand, shown once at creation"),
        ("sha", "role", 480, 390, 320, 70, "SHA-256 of the token"),
        ("r4", "chip", 1050, 405, 380, 40, "hash column with a unique index"),
        ("n1", "note", 40, 530, 1420, 90, "Rules\nThe additional authenticated data is built from the organization and the name of the secret, so a ciphertext copied to another row fails to decrypt.\nkeys rotate re-encrypts the data keys under the current master key and leaves the secret values untouched. Without a usable master key the process does not start."),
    ],
    "edges": [
        ("mk", "dk", [(320, 140), (460, 140)], "wraps", {"at": (390, 140)}),
        ("dk", "sv", [(640, 170), (640, 220)], "encrypts", {"at": (640, 195)}),
        ("dk", "r2", [(820, 140), (960, 140), (960, 180), (1050, 180)], "AES-256-GCM under the master key", {"at": (935, 118)}),
        ("sv", "r3", [(820, 250), (1050, 250)], "AES-256-GCM under the data key", {"at": (935, 272)}),
        ("tk", "sha", [(370, 425), (480, 425)], ""),
        ("sha", "r4", [(800, 425), (1050, 425)], "only the hash is stored", {"at": (925, 425)}),
    ],
}

PACKAGES = {
    "name": "package-dependencies",
    "title": "Allowed direction of imports between packages",
    "size": (1280, 650),
    "nodes": [
        ("cmd", "core", 540, 60, 220, 50, "cmd/excubitor"),
        ("app", "role", 440, 160, 420, 60, "app: ingest, engine, notifier, api"),
        ("notify", "card_blue", 40, 290, 240, 60, "notify\nand channel adapters"),
        ("pure", "card_green", 330, 290, 260, 70, "Pure core\nschedule, escalation,\nrouting, alert"),
        ("edges", "card_purple", 640, 290, 220, 60, "Edges\nhttpapi, chat"),
        ("off", "card_grey", 930, 290, 260, 70, "incident and later features\n(api role only)"),
        ("platform", "chip", 40, 430, 240, 50, "platform: outbound, obs"),
        ("clock", "chip", 360, 430, 200, 50, "clock"),
        ("auth", "role", 660, 430, 180, 60, "auth"),
        ("store", "role", 930, 430, 260, 60, "store"),
        ("db", "db", 930, 540, 260, 70, "platform/db (pgx)"),
        ("n1", "note", 40, 530, 820, 90, "How to read this diagram\nAn arrow means \"may import\". No arrow leads from the pure core or from the channel adapters to store.\nHot path packages never import incident or later features. The rules are to be enforced in CI\nwith depguard and forbidigo (EXC-064, EXC-116)."),
    ],
    "edges": [
        ("cmd", "app", [(650, 110), (650, 160)], ""),
        ("app", "notify", [(480, 220), (480, 250), (160, 250), (160, 290)], ""),
        ("app", "pure", [(540, 220), (540, 290)], ""),
        ("app", "edges", [(740, 220), (740, 290)], ""),
        ("app", "off", [(820, 220), (820, 250), (1060, 250), (1060, 290)], ""),
        ("app", "store", [(860, 190), (1235, 190), (1235, 460), (1190, 460)], ""),
        ("edges", "pure", [(640, 320), (590, 320)], ""),
        ("edges", "auth", [(750, 350), (750, 430)], ""),
        ("edges", "store", [(840, 350), (840, 395), (990, 395), (990, 430)], ""),
        ("off", "store", [(1100, 360), (1100, 430)], ""),
        ("auth", "store", [(840, 460), (930, 460)], ""),
        ("pure", "clock", [(460, 360), (460, 430)], ""),
        ("notify", "platform", [(160, 350), (160, 430)], ""),
        ("store", "db", [(1060, 490), (1060, 540)], ""),
    ],
}


DIAGRAMS = [OVERVIEW, JOURNEY, FAILURES, INTEGRATION, CONTEXT, ARCHITECTURE, DEPLOYMENT, TRUST, DOCMAP, ALERT_STATES,
            NOTIFICATION_STATES, ESCALATION_FLOW, SECRETS, PACKAGES] + erd.diagrams()
