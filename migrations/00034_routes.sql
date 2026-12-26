-- SPDX-License-Identifier: Apache-2.0
--
-- Rules that choose the escalation policy of an alert (backlog task EXC-301,
-- docs/specs/routing.md). The first one whose condition is met wins, and
-- integration.escalation_policy_id is the default route.

-- +goose Up
CREATE TABLE integration_route (
    organization_id      uuid    NOT NULL,
    integration_id       uuid    NOT NULL,
    position             integer NOT NULL, -- 1 is the first
    condition            text    NOT NULL, -- in CEL
    escalation_policy_id uuid    NOT NULL,
    PRIMARY KEY (organization_id, integration_id, position),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integration (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, escalation_policy_id) REFERENCES escalation_policy (organization_id, id),
    CONSTRAINT integration_route_position_check CHECK (position >= 1)
);

CREATE INDEX integration_route_policy_idx ON integration_route (organization_id, escalation_policy_id);

-- The policy of the rule that was met. NULL is the default route, also after
-- the policy was deleted.
ALTER TABLE alert_group
    ADD COLUMN escalation_policy_id uuid,
    ADD FOREIGN KEY (organization_id, escalation_policy_id)
        REFERENCES escalation_policy (organization_id, id) ON DELETE SET NULL (escalation_policy_id) NOT VALID;

-- +goose Down
ALTER TABLE alert_group DROP COLUMN escalation_policy_id;
DROP TABLE integration_route;
