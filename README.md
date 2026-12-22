# Mail Poller

Mail Poller lets end-to-end tests read the emails an application sends, so that a test can continue past an OTP or a Verification link. It is a small service that you host yourself. It reads a Mailbox over IMAP and gives tests an HTTP API, so any language and test runner can use it.

It is made for two groups of people:

- **QA engineers** call the API from their tests. Each one gets a Client: a client ID and client secret that work only for the Mailboxes selected for it. They never see a Mailbox password.
- **An administrator** registers Mailboxes and creates Clients in a dashboard. An Activity log shows who did what in the last 7 days.

A test does three things:

1. It takes a **Bookmark**, the current position in the Mailbox.
2. It triggers the email in the application under test.
3. It **Polls**: one request that waits for the first matching Message newer than the Bookmark, and returns it with its OTP and links.

Because of the Bookmark, a test never picks up an old OTP. Mailboxes are read-only: the service never changes, moves or deletes a Message, and never marks one as read.

## Quick start

You need Docker and an IMAP Mailbox. Use one that exists only for tests, not a person's own.

Create the settings, a password for the dashboard and a key that encrypts the Mailbox passwords:

```sh
(umask 077; set -C; cat > mail-poller.env <<EOF
MAIL_POLLER_ADMIN_PASSWORD=$(openssl rand -hex 16)
MAIL_POLLER_ENCRYPTION_KEY=$(openssl rand -base64 32)
EOF
)
```

Keep this file safe. Without its encryption key, every Mailbox password has to be entered again. The command doesn't replace a file that is already there.

Start the service:

```sh
docker run --detach --name mail-poller --restart unless-stopped \
  --publish 127.0.0.1:8080:8080 \
  --volume mail-poller-data:/data \
  --env-file mail-poller.env \
  ghcr.io/yhagus/mail-poller:latest
```

Then open <http://localhost:8080> and sign in with the password in `mail-poller.env`:

1. Under **Mailboxes**, choose **Add Mailbox**. The examples below use the name `sign-up`.
2. Under **Clients**, choose **Create Client** and select the Mailbox. Copy the client ID and the client secret: the secret is shown only once.

Safari doesn't keep you signed in over plain HTTP. Use another browser here, or [set up HTTPS](docs/deployment.md#https-behind-a-reverse-proxy).

This runs the service on your own machine. To run it for a team, read the [deployment guide](docs/deployment.md), which also covers running it without Docker.

## Try it with curl

These commands need [jq](https://jqlang.org). Fill in the credentials of your Client:

```sh
export MAIL_POLLER_URL=http://localhost:8080
export MAIL_POLLER_CLIENT_ID=your-client-id
export MAIL_POLLER_CLIENT_SECRET=your-client-secret
```

Take a Bookmark:

```sh
bookmark=$(curl --silent --show-error --request POST \
  --user "$MAIL_POLLER_CLIENT_ID:$MAIL_POLLER_CLIENT_SECRET" \
  "$MAIL_POLLER_URL/api/v1/mailboxes/sign-up/bookmarks" | jq --raw-output .bookmark)
```

Now trigger the email: sign up in your application with an address of the Mailbox, such as `qa+first-try@example.com`. Then Poll for it:

```sh
curl --silent --show-error --max-time 100 \
  --user "$MAIL_POLLER_CLIENT_ID:$MAIL_POLLER_CLIENT_SECRET" \
  --header 'Content-Type: application/json' \
  --data "{\"bookmark\": \"$bookmark\", \"recipient\": \"qa+first-try@example.com\"}" \
  "$MAIL_POLLER_URL/api/v1/mailboxes/sign-up/poll" | jq .
```

The response arrives as soon as the Message does:

```json
{
  "message": {
    "sender": { "address": "noreply@example.com", "name": "Example Shop" },
    "recipients": [{ "address": "qa+first-try@example.com", "name": null }],
    "subject": "Confirm your email address",
    "receivedAt": "2026-01-02T03:04:05Z",
    "text": "Your verification code is 482913.\n\nOr open https://app.example.com/confirm?id=7f3a\n",
    "html": null
  },
  "otp": { "status": "found", "value": "482913", "candidates": [] },
  "links": [{ "url": "https://app.example.com/confirm?id=7f3a", "text": null }]
}
```

When nothing matches in time, the error is `poll_timeout`. Its details have the filters that were used and how many new Messages they rejected, which tells "nothing arrived" from "my filter was wrong". The [API documentation](docs/api.md) has all fields, filters and errors.

## Use it with Playwright

Save this next to your tests as `mail-poller.ts`. It needs no extra package, and reads the same three variables as the curl commands.

```ts
import { randomUUID } from 'node:crypto'
import { test as base, expect, type APIRequestContext } from '@playwright/test'

const timeoutSeconds = 60

type PollFields = {
  bookmark: string
  recipient?: string
  sender?: string
  subject?: string
  otpPattern?: string
  linkDomain?: string
  linkText?: string
}

type Otp =
  | { status: 'found', value: string, candidates: [] }
  | { status: 'ambiguous', value: null, candidates: string[] }
  | { status: 'none', value: null, candidates: [] }

type PollResult = {
  message: { subject: string, text: string | null, html: string | null }
  otp: Otp
  links: { url: string, text: string | null }[]
}

class Mailbox {
  constructor(private api: APIRequestContext, private name: string) {}

  /** Takes a Bookmark. Do this before the step that triggers the email. */
  async takeBookmark(): Promise<string> {
    return (await this.post('bookmarks', {})).bookmark
  }

  /** Waits for the first matching Message newer than the Bookmark. */
  async poll(fields: PollFields): Promise<PollResult> {
    return this.post('poll', { timeoutSeconds, ...fields })
  }

  private async post(path: string, data: object) {
    const response = await this.api.post(`/api/v1/mailboxes/${encodeURIComponent(this.name)}/${path}`, {
      data,
      // The service can need 30 seconds more than the timeout of the Poll.
      timeout: (timeoutSeconds + 40) * 1000,
    }).catch((error: Error) => {
      // The other lines have the headers of the request, and so the client secret.
      throw new Error(error.message.split('\n')[0])
    })
    if (!response.ok()) throw new Error(`Mail Poller answered ${response.status()}: ${await response.text()}`)
    return response.json()
  }
}

function setting(name: string): string {
  const value = process.env[name]
  if (!value) throw new Error(`Set ${name} to run this test.`)
  return value
}

type Fixtures = {
  mailbox: Mailbox
  /** An address that no other test uses, so that parallel tests don't get each other's Messages. */
  recipient: string
}

export const test = base.extend<Fixtures>({
  mailbox: async ({ playwright }, use) => {
    const api = await playwright.request.newContext({
      baseURL: setting('MAIL_POLLER_URL'),
      httpCredentials: {
        username: setting('MAIL_POLLER_CLIENT_ID'),
        password: setting('MAIL_POLLER_CLIENT_SECRET'),
        send: 'always',
      },
    })
    await use(new Mailbox(api, 'sign-up'))
    await api.dispose()
  },

  recipient: async ({}, use) => {
    await use(`qa+${randomUUID()}@example.com`)
  },
})

export { expect }
```

Replace `sign-up` and `qa+...@example.com` with your Mailbox's name and address. A test then looks like this:

```ts
import { expect, test } from './mail-poller'

test('a new user confirms the email address', async ({ page, mailbox, recipient }) => {
  test.setTimeout(150_000) // Playwright's 30 seconds are too short to wait for an email.

  const bookmark = await mailbox.takeBookmark()

  await page.goto('https://app.example.com/sign-up')
  await page.getByLabel('Email').fill(recipient)
  await page.getByRole('button', { name: 'Sign up' }).click()

  const { otp } = await mailbox.poll({ bookmark, recipient })
  if (otp.status !== 'found') throw new Error(`The OTP is ${otp.status}.`)

  await page.getByLabel('Code').fill(otp.value)
  await page.getByRole('button', { name: 'Confirm' }).click()
  await expect(page.getByText('Welcome')).toBeVisible()
})
```

To follow a link instead, filter the links and open the one you get:

```ts
const { links } = await mailbox.poll({ bookmark, recipient, linkText: 'Confirm' })
expect(links).toHaveLength(1)
await page.goto(links[0].url)
```

## Good to know

- **Give each test its own recipient.** A Poll doesn't use a Message up, so two tests without different filters can get the same one. The examples use plus addressing: mail to `qa+anything@example.com` arrives in the Mailbox of `qa@example.com`. Whether that works depends on the mail server, so send yourself such an email first.
- **Without plus addressing**, give each parallel worker its own Mailbox, or run the tests that share a Mailbox one after another. Aliases of the Mailbox work as recipients too.
- **Use a dedicated test Mailbox.** A Client can read every new Message in the Mailboxes selected for it.
- **Set the HTTP client's timeout longer than the Poll's.** A Poll can take 30 seconds longer than its `timeoutSeconds`: 90 seconds by default, and 150 at most. Many clients give up earlier, Playwright's after 30 seconds.
- **Keep Playwright's reports and traces private.** They contain the headers of its requests, and so the client secret. If one gets out, the administrator can replace the secret.
- **Check the OTP's status.** When several codes are equally likely, the status is `ambiguous` and there is no value. An `otpPattern` settles it, see [how the OTP is found](docs/api.md#how-the-otp-is-found).

## Documentation

- [API](docs/api.md): every endpoint, field, filter, limit and error code
- [Deployment](docs/deployment.md): settings, HTTPS, private certificate authorities, backup and upgrades
- [Glossary](GLOSSARY.md) and [architecture decisions](docs/adr)

## Development

The service is written in Go, and the dashboard in [`web/`](web/README.md) is built into its binary. The checks that every change has to pass are in [`ci.yml`](.github/workflows/ci.yml). To build the Docker image from a clone and check it:

```sh
docker build --tag mail-poller .
scripts/check-container.sh
```

Pushing a tag such as `v1.2.3` runs the checks, publishes the Docker image, and attaches the binaries to the GitHub release of that tag.

## License

[MIT](LICENSE)
