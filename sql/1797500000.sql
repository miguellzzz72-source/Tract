-- Licensed under the Business Source License 1.1. See LICENSE.md.
--
-- Who did what in each account, and when.

-- +migrate Up

-- Names are kept as they were on that day: people change theirs, and keys are revoked.
CREATE TABLE IF NOT EXISTS tract.audit_events (
    event_id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id    TEXT        NOT NULL,
    at          TIMESTAMPTZ NOT NULL,
    action      TEXT        NOT NULL,
    actor_kind  TEXT        NOT NULL CHECK (actor_kind IN ('person', 'api_key', 'master_key', 'operator', 'nobody')),
    actor_id    TEXT        NOT NULL DEFAULT '',
    actor_name  TEXT        NOT NULL DEFAULT '',
    target_id   TEXT        NOT NULL DEFAULT '',
    target_name TEXT        NOT NULL DEFAULT '',
    details     JSONB       NOT NULL DEFAULT '{}',
    client_ip   TEXT        NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS audit_events_owner_idx ON tract.audit_events (owner_id, event_id DESC);

-- Tract never changes an event. This also stops whoever would do it through the
-- application's own connection by mistake. It does not stop who owns the database.
-- +migrate StatementBegin
CREATE OR REPLACE FUNCTION tract.audit_events_are_final() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit events cannot be changed or removed';
END;
$$ LANGUAGE plpgsql;
-- +migrate StatementEnd

DROP TRIGGER IF EXISTS audit_events_final ON tract.audit_events;
CREATE TRIGGER audit_events_final BEFORE UPDATE OR DELETE OR TRUNCATE ON tract.audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION tract.audit_events_are_final();

-- +migrate Down

DROP TABLE IF EXISTS tract.audit_events;
DROP FUNCTION IF EXISTS tract.audit_events_are_final();
