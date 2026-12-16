-- +goose Up
CREATE TABLE customer_accounts (
 customer_id BIGINT PRIMARY KEY REFERENCES customers(id) ON DELETE CASCADE,
 username TEXT UNIQUE NOT NULL CHECK (btrim(username) <> ''),
 password_hash TEXT NOT NULL,
 revision BIGINT NOT NULL DEFAULT 1
);
-- +goose Down
DROP TABLE customer_accounts;
