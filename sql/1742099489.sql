-- +migrate Up

-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.prevent_snapshot_update()
   RETURNS TRIGGER
   LANGUAGE plpgsql
AS $$
BEGIN
   -- Allow updates to meta_data column only
   IF (NEW.meta_data IS DISTINCT FROM OLD.meta_data) AND (
       NEW.balance_id = OLD.balance_id AND
       NEW.ledger_id = OLD.ledger_id AND
       NEW.balance = OLD.balance AND
       NEW.credit_balance = OLD.credit_balance AND
       NEW.debit_balance = OLD.debit_balance AND
       NEW.inflight_balance = OLD.inflight_balance AND
       NEW.inflight_credit_balance = OLD.inflight_credit_balance AND
       NEW.inflight_debit_balance = OLD.inflight_debit_balance AND
       NEW.currency = OLD.currency AND
       NEW.snapshot_time = OLD.snapshot_time AND
       NEW.created_at = OLD.created_at AND
       NEW.last_tx_id = OLD.last_tx_id
   ) THEN
       RETURN NEW;
   ELSE
       RAISE EXCEPTION 'Cannot modify balance snapshot data. Only meta_data field can be updated.';
   END IF;
END;
$$;
-- +migrate StatementEnd

-- +migrate StatementBegin
-- Drop the trigger if it exists and recreate it
DROP TRIGGER IF EXISTS prevent_snapshot_update_trigger ON tract.balance_snapshots;

CREATE TRIGGER prevent_snapshot_update_trigger
   BEFORE UPDATE ON tract.balance_snapshots
   FOR EACH ROW
   EXECUTE FUNCTION tract.prevent_snapshot_update();
-- +migrate StatementEnd

-- +migrate Down

-- +migrate StatementBegin
DROP TRIGGER IF EXISTS prevent_snapshot_update_trigger ON tract.balance_snapshots;
DROP FUNCTION IF EXISTS tract.prevent_snapshot_update();
-- +migrate StatementEnd