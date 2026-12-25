# Mail Poller

Mail Poller lets end-to-end tests read the emails an application sends, so that a test can continue past an OTP or a Verification link. You host it yourself, in Docker or as a single binary, and any language or test runner can use its HTTP API.

## Features

- **[Polls](docs/api.md#poll)** — Wait for an email with one request, which returns the first matching Message.
- **[Bookmarks](docs/api.md#take-a-bookmark)** — Mark the position in a Mailbox before the test triggers the email, so that it never picks up an old OTP.
- **[OTPs](docs/api.md#how-the-otp-is-found) and [links](docs/api.md#how-links-are-found)** — Get the code and the links of a Message without parsing it yourself.
- **Read-only Mailboxes** — Connect any IMAP Mailbox over TLS. No Message is changed, moved, deleted or marked as read.
- **Clients** — Give each QA engineer a client ID and secret for selected Mailboxes, and never a Mailbox password.
- **Dashboard** — Manage Mailboxes and Clients, and see in the Activity log who did what in the last 7 days.

**Use a Mailbox that exists only for tests**, not a person's own. A Client can read every new Message in the Mailboxes selected for it, and the administrator can read all Messages in the dashboard.

## Quick start

You need Git, Docker with Compose, and an IMAP Mailbox. In a clone, create a password for the dashboard and a key that encrypts the Mailbox passwords, then start the service:

```sh
git clone https://github.com/yhagus/mail-poller.git
cd mail-poller

(umask 077; set -C; cat > mail-poller.env <<END
MAIL_POLLER_ADMIN_PASSWORD=$(openssl rand -hex 16)
MAIL_POLLER_ENCRYPTION_KEY=$(openssl rand -base64 32)
END
)

docker compose up --detach
```

**Keep `mail-poller.env` safe.** Without its encryption key, every Mailbox password has to be entered again. The command doesn't replace a file that is already there.

Open <http://localhost:8080> and sign in with the password in `mail-poller.env`:

1. Under **Mailboxes**, choose **Add Mailbox**. The examples use the name `sign-up`.
2. Under **Clients**, choose **Create Client** and select the Mailbox. Copy the client ID and the client secret: the secret is shown only once.

**Safari:** it doesn't keep you signed in over plain HTTP. Use another browser here, or [set up HTTPS](docs/deployment.md#https-behind-a-reverse-proxy).

Now list the Mailboxes that your Client can use:

```sh
export MAIL_POLLER_URL=http://localhost:8080
export MAIL_POLLER_CLIENT_ID=your-client-id
export MAIL_POLLER_CLIENT_SECRET=your-client-secret

curl --user "$MAIL_POLLER_CLIENT_ID:$MAIL_POLLER_CLIENT_SECRET" "$MAIL_POLLER_URL/api/v1/mailboxes"
```

To read your first OTP, follow the [testing guide](docs/testing.md), which has examples for curl and Playwright. This setup is only reachable from your own machine. To run it for a team, read the [deployment guide](docs/deployment.md).

## Useful commands

```sh
# Run the service
docker compose up --detach              # Start it, or apply changes in mail-poller.env
docker compose up --build --detach      # Rebuild and restart it after a git pull
docker compose down                     # Stop it and keep its data

# Check on it
docker compose logs --follow            # Follow the log
curl localhost:8080/api/v1/health       # See whether it is running

# Work on the code
go test ./...                           # Test the service
(cd web && bun install && bun run dev)  # Start the dashboard for development
scripts/check-container.sh              # Build the Docker image and check it
```

When a test gets an error, look up its code in the [error list](docs/api.md#errors), or find the request in the dashboard's Activity log.

[Testing guide](docs/testing.md) · [API](docs/api.md) · [Deployment](docs/deployment.md) · [Without Docker](docs/deployment.md#without-docker) · [Glossary](GLOSSARY.md) · [Architecture decisions](docs/adr) · [Dashboard development](web/README.md) · [License](LICENSE)
