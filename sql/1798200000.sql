-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- The lines over the plan are counted as they arrive and charged once a month, in a charge of
-- their own. And the key that signs licences, which the server makes for itself.

-- +migrate Up

-- before_plan are the lines of the month from before the current plan began, which do not count
-- towards it. over_lines and over_cents are what went over it, at the price of that moment, and
-- over_charge the charge they went to.
ALTER TABLE tract.billing_usage
    ADD COLUMN IF NOT EXISTS before_plan BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS over_lines  BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS over_cents  BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS over_charge TEXT   NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS billing_usage_to_charge_idx
    ON tract.billing_usage (owner_id, period) WHERE over_cents > 0 AND over_charge = '';

ALTER TABLE tract.billing_charges
    ADD COLUMN IF NOT EXISTS kind         TEXT   NOT NULL DEFAULT 'plan' CHECK (kind IN ('plan', 'lines')),
    ADD COLUMN IF NOT EXISTS amount_cents BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS lines        BIGINT NOT NULL DEFAULT 0;

UPDATE tract.billing_charges c SET amount_cents = r.amount_cents
FROM tract.billing_recurrences r WHERE r.recurrence_id = c.recurrence_id AND c.amount_cents = 0;

-- A charge for lines may be due on the same day as the plan.
ALTER TABLE tract.billing_charges DROP CONSTRAINT IF EXISTS billing_charges_recurrence_id_due_key;
CREATE UNIQUE INDEX IF NOT EXISTS billing_charges_plan_due_key
    ON tract.billing_charges (recurrence_id, due) WHERE kind = 'plan';

CREATE TABLE IF NOT EXISTS tract.billing_license_key (
    only_one    BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (only_one),
    private_key TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +migrate Down

DROP TABLE IF EXISTS tract.billing_license_key;
DELETE FROM tract.billing_charges WHERE kind = 'lines';
DROP INDEX IF EXISTS tract.billing_charges_plan_due_key;
ALTER TABLE tract.billing_charges
    ADD CONSTRAINT billing_charges_recurrence_id_due_key UNIQUE (recurrence_id, due),
    DROP COLUMN IF EXISTS kind, DROP COLUMN IF EXISTS amount_cents, DROP COLUMN IF EXISTS lines;
DROP INDEX IF EXISTS tract.billing_usage_to_charge_idx;
ALTER TABLE tract.billing_usage
    DROP COLUMN IF EXISTS before_plan, DROP COLUMN IF EXISTS over_lines, DROP COLUMN IF EXISTS over_cents, DROP COLUMN IF EXISTS over_charge;
