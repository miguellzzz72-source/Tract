-- Edge-triggered balance monitors (#318). condition_state is the last observed
-- truth value of the monitor's condition; state_version is the balance version
-- that produced it, which lets a concurrent evaluation running on an older
-- balance be discarded instead of flipping the state back.
--
-- Existing monitors stay 'level', the behaviour they were created with; new
-- monitors default to 'edge'. Moving an old monitor to edge is an explicit PUT.

-- +migrate Up
ALTER TABLE tract.balance_monitors ADD COLUMN trigger_type TEXT NOT NULL DEFAULT 'level';
ALTER TABLE tract.balance_monitors ALTER COLUMN trigger_type SET DEFAULT 'edge';
ALTER TABLE tract.balance_monitors ADD CONSTRAINT balance_monitors_trigger_type_check CHECK (trigger_type IN ('edge', 'level'));
ALTER TABLE tract.balance_monitors ADD COLUMN condition_state BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE tract.balance_monitors ADD COLUMN state_version BIGINT NOT NULL DEFAULT 0;
ALTER TABLE tract.balance_monitors ADD COLUMN state_changed_at TIMESTAMP;

-- +migrate Down
ALTER TABLE tract.balance_monitors DROP CONSTRAINT IF EXISTS balance_monitors_trigger_type_check;
ALTER TABLE tract.balance_monitors DROP COLUMN state_changed_at;
ALTER TABLE tract.balance_monitors DROP COLUMN state_version;
ALTER TABLE tract.balance_monitors DROP COLUMN condition_state;
ALTER TABLE tract.balance_monitors DROP COLUMN trigger_type;
