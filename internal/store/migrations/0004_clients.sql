-- The Clients. A revoked one stays, so that the list still shows it.
CREATE TABLE clients (
    id           TEXT    NOT NULL PRIMARY KEY, -- The client ID. Random, and never changes
    name         TEXT    NOT NULL,             -- Not unique: the client ID tells two people with one name apart
    secret_hash  BLOB    NOT NULL,             -- SHA-256 of the client secret
    last_used_at INTEGER,                      -- Unix time in milliseconds, NULL when never used
    revoked_at   INTEGER,                      -- Unix time in milliseconds, NULL when not revoked
    created_at   INTEGER NOT NULL,             -- Unix time in milliseconds
    updated_at   INTEGER NOT NULL              -- Unix time in milliseconds
) STRICT;

-- The Mailboxes that each Client can use.
CREATE TABLE client_mailboxes (
    client_id  TEXT NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
    mailbox_id TEXT NOT NULL REFERENCES mailboxes (id) ON DELETE CASCADE,
    PRIMARY KEY (client_id, mailbox_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX client_mailboxes_mailbox_id ON client_mailboxes (mailbox_id);
