-- The Activity log. Client and Mailbox names are plain text, not foreign keys,
-- because entries outlive both. A text column is empty when it doesn't apply.
CREATE TABLE activity (
    id             INTEGER NOT NULL PRIMARY KEY,
    ended_at       INTEGER NOT NULL, -- Unix time in milliseconds
    duration_ms    INTEGER NOT NULL,
    actor          TEXT    NOT NULL,
    client_id      TEXT    NOT NULL,
    client_name    TEXT    NOT NULL,
    action         TEXT    NOT NULL,
    mailbox        TEXT    NOT NULL,
    filters        TEXT    NOT NULL, -- JSON object
    outcome        TEXT    NOT NULL,
    source_address TEXT    NOT NULL
) STRICT;

CREATE INDEX activity_ended_at ON activity (ended_at);
