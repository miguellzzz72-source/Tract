-- +migrate Up
ALTER TABLE tract.transactions ADD COLUMN effective_date TIMESTAMP;


-- +migrate Down
ALTER TABLE tract.transactions DROP COLUMN effective_date;
