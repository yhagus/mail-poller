# The service holds mailbox credentials, each QA holds a Client

A Mailbox password gives full access to its mail, so we don't want it copied into every CI pipeline. Mailboxes are registered with the service once, and each QA engineer gets their own Client: a revocable client ID and client secret limited to selected Mailboxes. One Client per person, rather than one shared token, lets the Activity log show who did what and lets one person's access be revoked alone. IMAP login needs the original password, so passwords are encrypted rather than hashed, using a key supplied through the environment and kept apart from the dashboard password.

## Consequences

- Losing the encryption key means re-entering every Mailbox password.
- The service is a high-value target: it listens on localhost by default and refuses to start without its secrets.
