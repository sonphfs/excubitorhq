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


DIAGRAMS = [OVERVIEW, JOURNEY, FAILURES, INTEGRATION, CONTEXT, ARCHITECTURE, DEPLOYMENT, TRUST, DOCMAP] + erd.diagrams()
