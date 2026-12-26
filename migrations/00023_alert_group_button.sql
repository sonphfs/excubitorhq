-- SPDX-License-Identifier: Apache-2.0
--
-- The buttons below a message about an alert group (backlog task EXC-215,
-- ADR-0018). A button carries its token and nothing else. The token is no
-- secret: who may press is checked at each press.

-- +goose Up
CREATE TABLE alert_group_button (
    organization_id uuid    NOT NULL,
    token           bytea   NOT NULL, -- random
    alert_group_id  uuid    NOT NULL,
    action          text    NOT NULL,
    snooze_seconds  integer NOT NULL DEFAULT 0,
    PRIMARY KEY (organization_id, token),
    FOREIGN KEY (organization_id, alert_group_id) REFERENCES alert_group (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT alert_group_button_token_check CHECK (octet_length(token) = 16),
    -- The actions choose_snooze and back change the buttons only.
    CONSTRAINT alert_group_button_action_check CHECK (action IN ('acknowledge', 'choose_snooze', 'snooze', 'back', 'resolve')),
    CONSTRAINT alert_group_button_snooze_check CHECK ((action = 'snooze') = (snooze_seconds > 0)),
    CONSTRAINT alert_group_button_once_key UNIQUE (organization_id, alert_group_id, action, snooze_seconds)
);

-- +goose Down
DROP TABLE alert_group_button;
