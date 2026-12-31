-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Whose each ledger is. A deployment may serve several companies, and money never crosses
-- from one to another.

-- +migrate Up

-- Everything there is belongs to the operator. A constant default does not rewrite the
-- tables, so this is as quick with a million transactions as with none.
ALTER TABLE tract.ledgers      ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default'
    CONSTRAINT ledgers_owner_check CHECK (owner_id = 'default' OR owner_id LIKE 'acct\_%');
ALTER TABLE tract.identity     ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default'
    CONSTRAINT identity_owner_check CHECK (owner_id = 'default' OR owner_id LIKE 'acct\_%');
ALTER TABLE tract.balances     ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.accounts     ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE tract.transactions ADD COLUMN IF NOT EXISTS owner_id TEXT NOT NULL DEFAULT 'default';

-- The database works the owner out and checks it, because it is the one place every write
-- goes through: single inserts, bulk copies and whatever is written later. A balance is its
-- ledger's, and a transaction is its balances'.

-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.own_balance() RETURNS trigger AS $$
DECLARE
    holder TEXT;
BEGIN
    SELECT owner_id INTO holder FROM tract.ledgers WHERE ledger_id = NEW.ledger_id;
    IF holder IS NOT NULL THEN
        NEW.owner_id := holder;
    END IF;
    IF NEW.identity_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM tract.identity WHERE identity_id = NEW.identity_id AND owner_id <> NEW.owner_id) THEN
        RAISE EXCEPTION 'the identity % belongs to another account', NEW.identity_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'one_owner';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +migrate StatementEnd

-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.own_account() RETURNS trigger AS $$
DECLARE
    holders INTEGER;
BEGIN
    SELECT count(DISTINCT owner_id), min(owner_id) INTO holders, NEW.owner_id FROM (
        SELECT owner_id FROM tract.ledgers WHERE ledger_id = NEW.ledger_id
        UNION ALL SELECT owner_id FROM tract.balances WHERE balance_id = NEW.balance_id
        UNION ALL SELECT owner_id FROM tract.identity WHERE identity_id = NEW.identity_id
    ) AS linked;
    IF holders > 1 THEN
        RAISE EXCEPTION 'the ledger, the balance and the identity belong to different accounts'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'one_owner';
    END IF;
    NEW.owner_id := COALESCE(NEW.owner_id, 'default');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +migrate StatementEnd

-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.own_transaction() RETURNS trigger AS $$
DECLARE
    first_owner TEXT;
    last_owner  TEXT;
BEGIN
    SELECT min(owner_id), max(owner_id) INTO first_owner, last_owner
    FROM tract.balances WHERE balance_id IN (NEW.source, NEW.destination);
    IF first_owner <> last_owner THEN
        RAISE EXCEPTION 'the balances % and % belong to different accounts', NEW.source, NEW.destination
            USING ERRCODE = 'check_violation', CONSTRAINT = 'one_owner';
    END IF;
    IF first_owner IS NOT NULL THEN
        NEW.owner_id := first_owner;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +migrate StatementEnd

-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.keep_owner() RETURNS trigger AS $$
BEGIN
    IF NEW.owner_id <> OLD.owner_id THEN
        RAISE EXCEPTION 'what belongs to an account does not move to another'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'one_owner';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +migrate StatementEnd

CREATE TRIGGER balances_owner BEFORE INSERT ON tract.balances
    FOR EACH ROW EXECUTE FUNCTION tract.own_balance();
CREATE TRIGGER accounts_owner BEFORE INSERT ON tract.accounts
    FOR EACH ROW EXECUTE FUNCTION tract.own_account();
CREATE TRIGGER transactions_owner BEFORE INSERT ON tract.transactions
    FOR EACH ROW EXECUTE FUNCTION tract.own_transaction();

-- Every transaction updates its balances and names ledger_id, so these run only when what
-- they check moves. The second sees what the first worked out: they go by name.
CREATE TRIGGER balances_relinked BEFORE UPDATE OF ledger_id, identity_id, owner_id ON tract.balances
    FOR EACH ROW WHEN (NEW.ledger_id IS DISTINCT FROM OLD.ledger_id OR NEW.identity_id IS DISTINCT FROM OLD.identity_id)
    EXECUTE FUNCTION tract.own_balance();
CREATE TRIGGER balances_z_keep_owner BEFORE UPDATE OF ledger_id, identity_id, owner_id ON tract.balances
    FOR EACH ROW WHEN (NEW.owner_id IS DISTINCT FROM OLD.owner_id) EXECUTE FUNCTION tract.keep_owner();
CREATE TRIGGER ledgers_keep_owner BEFORE UPDATE OF owner_id ON tract.ledgers
    FOR EACH ROW EXECUTE FUNCTION tract.keep_owner();
CREATE TRIGGER identity_keep_owner BEFORE UPDATE OF owner_id ON tract.identity
    FOR EACH ROW EXECUTE FUNCTION tract.keep_owner();

-- +migrate Down

-- Without the column nobody could tell whose each ledger was, and every company would see
-- the others'.
-- +migrate StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM tract.ledgers WHERE owner_id <> 'default')
        OR EXISTS (SELECT 1 FROM tract.identity WHERE owner_id <> 'default') THEN
        RAISE EXCEPTION 'there are ledgers of other accounts; undoing this would mix them with the operator''s';
    END IF;
END;
$$;
-- +migrate StatementEnd

DROP TRIGGER IF EXISTS identity_keep_owner ON tract.identity;
DROP TRIGGER IF EXISTS ledgers_keep_owner ON tract.ledgers;
DROP TRIGGER IF EXISTS balances_z_keep_owner ON tract.balances;
DROP TRIGGER IF EXISTS balances_relinked ON tract.balances;
DROP TRIGGER IF EXISTS transactions_owner ON tract.transactions;
DROP TRIGGER IF EXISTS accounts_owner ON tract.accounts;
DROP TRIGGER IF EXISTS balances_owner ON tract.balances;
DROP FUNCTION IF EXISTS tract.keep_owner();
DROP FUNCTION IF EXISTS tract.own_transaction();
DROP FUNCTION IF EXISTS tract.own_account();
DROP FUNCTION IF EXISTS tract.own_balance();
ALTER TABLE tract.transactions DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.accounts     DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.balances     DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.identity     DROP COLUMN IF EXISTS owner_id;
ALTER TABLE tract.ledgers      DROP COLUMN IF EXISTS owner_id;
