-- The registered Mailboxes.
CREATE TABLE mailboxes (
    id                 TEXT    NOT NULL PRIMARY KEY, -- Random. The password is encrypted for this ID, so it never changes
    name               TEXT    NOT NULL UNIQUE,
    provider           TEXT    NOT NULL,
    host               TEXT    NOT NULL,
    port               INTEGER NOT NULL,
    tls_mode           TEXT    NOT NULL,
    username           TEXT    NOT NULL,
    encrypted_password BLOB    NOT NULL,
    settings_version   INTEGER NOT NULL, -- Goes up when anything that a login uses changes
    login_status       TEXT    NOT NULL,
    created_at         INTEGER NOT NULL, -- Unix time in milliseconds
    updated_at         INTEGER NOT NULL  -- Unix time in milliseconds
) STRICT;
