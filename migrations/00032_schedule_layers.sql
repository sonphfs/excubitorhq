-- SPDX-License-Identifier: Apache-2.0
--
-- Schedules with several layers and time windows (backlog task EXC-303). The
-- layer at position 0 is the rotation of the schedule. A layer with a higher
-- position comes before the ones below it. The other tables have the
-- position of the layer already.

-- +goose Up
-- interval_count: a handover every so many days or weeks. windows: the local
-- times in which the layer is in force, as a list in JSON, which is empty for
-- all the time. They are only read and written together with the layer.
ALTER TABLE schedule_layer
    ADD COLUMN interval_count integer NOT NULL DEFAULT 1,
    ADD COLUMN windows jsonb NOT NULL DEFAULT '[]',
    ADD CONSTRAINT schedule_layer_interval_check CHECK (interval_count >= 1);

-- +goose Down
ALTER TABLE schedule_layer DROP COLUMN interval_count, DROP COLUMN windows;
