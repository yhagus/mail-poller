-- One row per signed-in dashboard session. The identifier itself is never stored.
CREATE TABLE sessions (
    id_hash    BLOB    NOT NULL PRIMARY KEY, -- SHA-256 of the session identifier
    expires_at INTEGER NOT NULL              -- Unix time in seconds
) STRICT;
