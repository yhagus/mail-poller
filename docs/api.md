# API

[Client endpoints](#client-endpoints) are for tests, [management endpoints](#management-endpoints) for the administrator. The words with a capital, such as Bookmark and Poll, are defined in the [glossary](../GLOSSARY.md).

- [Basics](#basics)
- [Client endpoints](#client-endpoints): [list Mailboxes](#list-mailboxes), [take a Bookmark](#take-a-bookmark), [Poll](#poll)
- [How the OTP is found](#how-the-otp-is-found)
- [How links are found](#how-links-are-found)
- [Errors](#errors)
- [Management endpoints](#management-endpoints)
- [Health](#health)

## Basics

- Every path starts with `/api/v1`.
- Requests with a body need `Content-Type: application/json`. A body has at most 64 KiB, and a field that the endpoint doesn't know is an error, so a misspelled filter is never ignored.
- An optional field that is `null` counts as not sent.
- In a response every field is always there. One that doesn't apply is `null`, and a list without items is `[]`. The one exception is `details` in an error, which only some codes have.
- Times are RFC 3339 in UTC, such as `2026-01-02T03:04:05Z`.
- Percent-encode names in a path: the Mailbox `Sign up` is `/api/v1/mailboxes/Sign%20up`.

## Client endpoints

Send the client ID and client secret with every request, as the username and password of HTTP Basic authentication. There is no token to fetch first.

### List Mailboxes

`GET /api/v1/mailboxes` lists the Mailboxes that the Client can use, by name.

```json
{ "mailboxes": [{ "name": "sign-up" }] }
```

### Take a Bookmark

`POST /api/v1/mailboxes/{name}/bookmarks` takes a Bookmark. Do this before the step that triggers the email. The body is optional.

| Field | Default | Meaning |
| --- | --- | --- |
| `folder` | the Inbox | The folder to Poll later, with the name the mail server gives it, such as `Junk` or `Work/Codes`. 1 to 1000 characters. |

```json
{ "bookmark": "..." }
```

A Bookmark is an opaque string for one folder of one Mailbox. It doesn't expire, and one Bookmark can be used for any number of Polls. It stops working when the service's encryption key changes, or when the mail server replaces the folder.

The request takes at most 30 seconds.

### Poll

`POST /api/v1/mailboxes/{name}/poll` waits for the oldest matching Message newer than the Bookmark.

| Field | Default | Meaning |
| --- | --- | --- |
| `bookmark` | required | From the request above. It also decides the folder. |
| `timeoutSeconds` | 60 | How long to wait, 0 to 120. With 0 the Poll checks once. |
| `intervalSeconds` | 3 | The time between two checks, 1 to 120. |
| `recipient` | any | The whole address the Message was sent to, with its `+tag`. It is compared with To, Cc and the headers in which mail servers note the delivery address, such as `Delivered-To`. |
| `sender` | any | The whole address of the sender. |
| `subject` | any | Part of the subject. |
| `otpPattern` | the [default rules](#how-the-otp-is-found) | A regular expression for the OTP. |
| `linkDomain` | any | Return only links to this host and its subdomains. A host name such as `example.com`, not a URL. |
| `linkText` | any | Return only links with this in their text. |

`recipient`, `sender` and `subject` select the Message. When you send several, all of them must match. `otpPattern`, `linkDomain` and `linkText` only change what is returned with it: a Message without such a link still ends the Poll, with an empty `links`.

Upper and lower case are the same in all filters, but not in `otpPattern`. A filter has at most 1000 characters. An empty filter is an error, because it nearly always comes from a variable that the test forgot to set.

The response:

```json
{
  "message": {
    "sender": { "address": "noreply@example.com", "name": "Example Shop" },
    "recipients": [{ "address": "qa+first-try@example.com", "name": null }],
    "subject": "Confirm your email address",
    "receivedAt": "2026-01-02T03:04:05Z",
    "text": "Your verification code is 482913.\n",
    "html": "<p>Your verification code is <b>482913</b>.</p><p><a href=\"https://app.example.com/confirm?id=7f3a\">Confirm</a></p>"
  },
  "otp": { "status": "found", "value": "482913", "candidates": [] },
  "links": [{ "url": "https://app.example.com/confirm?id=7f3a", "text": "Confirm" }]
}
```

| Field | Meaning |
| --- | --- |
| `message.sender` | `null` when the Message names none. |
| `message.recipients` | Those in To, then those in Cc. |
| `message.receivedAt` | When the mail server received it, by the server's clock. |
| `message.text`, `message.html` | The two forms of the body, `null` for one it doesn't have. Lines end with `\n`. Attachments are left out, and only the first 5 MiB of a Message are read. |
| `otp.status` | `found`, `none`, or `ambiguous` when several codes are equally likely. |
| `otp.value` | The OTP, a string because it can start with 0. `null` unless the status is `found`. |
| `otp.candidates` | The codes to choose from when the status is `ambiguous`, at most 20. Otherwise empty. |
| `links` | At most 1000. `text` is `null` for a link without text. |

Polling doesn't use a Message up: the same Poll returns it again, and so does another Client's. Tests that run in parallel need [different recipients](../README.md#good-to-know).

**Timeouts.** The last check starts when `timeoutSeconds` have passed, and can take 30 seconds. So set the timeout of your HTTP client to more than `timeoutSeconds` + 30: more than 90 seconds by default, and more than 150 for the longest Poll. When the caller disconnects, the Poll stops.

## How the OTP is found

The service looks in the subject and the plain text, or in the text of the HTML when there is no plain text.

By default an OTP is a number of 4 to 8 digits that stands on its own. These never count:

- digits in longer numbers, words, URLs, email addresses, phone numbers, prices, dates and times
- quantities, limits and times, as in "3600 seconds", "limit 5000000" and "until 2359"
- numbers that the words before them give another meaning, as in "call 1500888", "kode pos 12190", "ref 48291377" and "previous code 571204"
- a number from 1900 to 2099, which is taken for a year, unless a code word is near it

What decides then is the place of a number in relation to a **code word**: code, OTP, passcode, PIN, token, password, verification and verify, and in Indonesian kode, sandi, verifikasi and memverifikasi. The strongest place comes first:

1. **Next to a code word**: "Your code is 482913", "482913 adalah kode Anda", "Kode OTP untuk login: 482913", "Enter 482913 to verify your email". A number on a line of its own is here too, when it is right below a text with a code word that has no number yet.
2. **In the same sentence** as a code word: "A login from Jakarta 12190 needs a code". "Kode toko: 5712" is here too, because it can be another kind of code. The cells in a row of an HTML table are one sentence.
3. **Anywhere else.** Two kinds of numbers in a sentence with a code word are here too. One comes after a "not" or "never" ("jangan", "tidak"), as in "Never share this code with 5712". The other is the one in "OTP transaksi 482913", because it can be the number of the transaction.

A number in the strongest place is the OTP when it is the only one there. When there are several in places 1 and 2 together, or several in place 3 and none higher up, the status is `ambiguous`. The Message and its links are still returned. The same code written twice is one code.

A wrong OTP does more harm than none, so four things keep a number from being chosen:

- **Another number that the reader is asked for**, as in "Enter 482913". The status is `ambiguous`, whatever the place of the first one is.
- **A number on a line of its own, or one of the two kinds under 3.** The status is `ambiguous` when the first one is only in place 2.
- **A number that belongs to something else**, as in "Your code for order 48291377". It is never the OTP itself, but a number in place 3 is `ambiguous` with it, because either can be meant. In a sentence without a code word, "order 48291377" doesn't count. After a colon the number is in place 2: "Verification code for your account: 482913".
- **A code in another form** next to a code word, as in "Your code is K7QX2M" or "482 913". The status is `none`, unless there is a number in place 1.

### When you need `otpPattern`

Send a pattern when the OTP:

- has letters, as in "K7QX2M", or fewer than 4 or more than 8 digits
- is attached to something else, as in "G-482913" or "482913.Do not share"
- has spaces or a dash inside, as in "482 913", or each digit in its own table cell
- comes out as `ambiguous`, or as `none` although the Message has one

Ignore `otp` in a Message that has only a link: a lone number in it, such as a postcode, is returned as the OTP. The same can happen when the OTP has only letters, or small letters, as in "k7qx2m". And a Message that mentions a code without having one can give the number it does have, as in "Kode verifikasi untuk nomor pesanan: 48291377" and "Kode verifikasi dikirim ke 08123456".

The pattern replaces the default rules. It is a regular expression in [Go's syntax](https://pkg.go.dev/regexp/syntax), which has no lookahead or lookbehind. The first capture group is the OTP, or the whole match when there is no group. In JSON, write each backslash twice:

```json
{ "bookmark": "...", "otpPattern": "code is ([A-Z0-9]{6})\\b" }
```

It is case-sensitive unless it starts with `(?i)`. Several different matches are `ambiguous`. A pattern has at most 300 characters, can't have very large repeat counts, and searches the first 256 KiB of the text.

## How links are found

`links` has the HTTP and HTTPS URLs of the HTML in their order, those of anchors as well as those written in the text. URLs that are only in the plain text come after them. A URL is returned once, with the first link text that it has.

To get the Verification link and not the ones in the footer, filter with `linkText` or `linkDomain`. A link without text never matches `linkText`.

## Errors

Every error has the same form:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "\"timeoutSeconds\" must be a whole number from 0 to 120.",
    "details": { "field": "timeoutSeconds" }
  }
}
```

React to `code`, which never changes for the same problem. `message` is for people and can change. `details` is only there for the codes that mention it below.

These can come from the Client endpoints:

| Code | Status | Meaning, and what to do |
| --- | --- | --- |
| `invalid_request` | 400 | Something in the request is missing or wrong. Correct it. `details.field` names the field or query parameter when it is about one. |
| `unauthorized` | 401 | The credentials are missing or wrong, or the Client is revoked. Check the client ID and client secret, or ask the administrator for new ones. |
| `mailbox_not_found` | 404 | There is no such Mailbox, or the Client can't use it. Check the name in the [list](#list-mailboxes), or ask the administrator for access. |
| `folder_not_found` | 404 | The Mailbox has no such folder, or it can't be opened. |
| `poll_timeout` | 408 | No Message matched in time. See [below](#poll_timeout). |
| `bookmark_invalid` | 409 | The Bookmark was changed, is for another Mailbox, or stopped working. Take a new one and trigger the email again. |
| `rate_limited` | 429 | Too many requests with wrong credentials came from this address: 20 in a minute. Correct them, and wait for the seconds in the `Retry-After` header. Correct credentials are refused too until then. |
| `mailbox_password_unreadable` | 500 | The service can't decrypt the saved password, usually because its encryption key changed. The administrator has to enter the Mailbox's password again. |
| `internal_error` | 500 | Something went wrong in the service. The operator finds the cause in its log. |
| `mailbox_login_rejected` | 502 | The mail server rejected the saved username or password. The service doesn't try again by itself, so that the account isn't locked. The administrator has to enter the password again, or run the connection test. |
| `mailbox_unreachable` | 502 | `details.reason` is `network` when the mail server didn't answer as expected: try again later. It is `certificate` when its certificate isn't valid: the operator may have to add a [certificate authority](deployment.md#private-certificate-authorities). |
| `not_found` | 404 | There is no such endpoint. Check the path, and that names in it are percent-encoded. |
| `method_not_allowed` | 405 | The endpoint has other methods, listed in the `Allow` header. |

During a Poll, a mail server that can't be reached for a moment isn't an error: the next check tries again. `mailbox_unreachable` means that the last check failed.

These come only from the management endpoints:

| Code | Status | Meaning, and what to do |
| --- | --- | --- |
| `message_not_found` | 404 | The folder has no Message with this ID any more. It was moved or deleted. |
| `client_not_found` | 404 | There is no Client with this client ID. |
| `client_revoked` | 409 | A revoked Client can't be changed. Create a new one. |

There, `unauthorized` means that the password is wrong or the session has ended: sign in again. `rate_limited` comes after 10 wrong passwords from an address in 15 minutes.

One more code is never sent, because nobody is left to receive it: `caller_disconnected`. The Activity log has it for requests whose caller left early.

### `poll_timeout`

```json
{
  "error": {
    "code": "poll_timeout",
    "message": "No Message matched in time. The details have the filters used, and how many new Messages they rejected.",
    "details": {
      "filters": {
        "recipient": "qa+first-try@example.com",
        "sender": null,
        "subject": null,
        "linkDomain": null,
        "linkText": null,
        "timeoutSeconds": 60,
        "intervalSeconds": 3
      },
      "rejectedMessages": 0
    }
  }
}
```

- `rejectedMessages` is 0: nothing arrived in the folder after the Bookmark. Check that the application sent the email, that the Bookmark was taken before that, and that the Message isn't in another folder, such as Junk. Slow delivery needs a longer `timeoutSeconds`.
- `rejectedMessages` is higher: Messages arrived, but your filters rejected them. Compare the filters with a Message.

Some HTTP clients repeat a request by themselves after status 408, such as curl with `--retry`. Turn that off for a Poll, or it waits all over again.

## Management endpoints

The dashboard uses these, and scripts can too. They need a session, and Client credentials don't work here.

| Endpoint | What it does |
| --- | --- |
| `POST /admin/session` | Signs in with `{"password": "..."}`. Returns `{"expiresAt"}` and the session cookie, which is valid for 12 hours. |
| `GET /admin/session` | Returns the current session. |
| `DELETE /admin/session` | Signs out. |
| `GET /admin/mailboxes` | Lists the Mailboxes: `{"mailboxes": [...]}`. |
| `POST /admin/mailboxes` | Adds a Mailbox. |
| `GET`, `PATCH`, `DELETE /admin/mailboxes/{name}` | Reads, edits or removes one. |
| `POST /admin/mailboxes/{name}/connection-test` | Signs in to the mail server with the saved settings. No body. Returns `{"status": "ok"}` or an error. |
| `POST /admin/connection-test` | The same for settings that aren't saved. Takes the fields of a Mailbox. |
| `GET /admin/mailboxes/{name}/folders` | Lists its folders. |
| `GET /admin/mailboxes/{name}/messages` | Lists the Messages in a folder. |
| `GET /admin/mailboxes/{name}/messages/{id}` | Reads one Message. |
| `GET /admin/clients` | Lists the Clients: `{"clients": [...]}`. |
| `POST /admin/clients` | Creates a Client. |
| `GET`, `PATCH /admin/clients/{clientId}` | Reads or edits one. |
| `POST /admin/clients/{clientId}/secret` | Replaces the client secret. The old one stops working at once. |
| `POST /admin/clients/{clientId}/revoke` | Revokes a Client, for good. It stays in the list. |
| `GET /admin/activity` | Lists the Activity log. |

Creating returns status 201, removing and signing out 204 without a body, and everything else 200. In a `PATCH`, a field that you leave out keeps its value.

For example, to add a Mailbox and create a Client for it with curl:

```sh
curl --silent --show-error --cookie-jar cookies.txt \
  --json '{"password": "your-dashboard-password"}' \
  http://localhost:8080/api/v1/admin/session

curl --silent --show-error --cookie cookies.txt \
  --json '{"name": "sign-up", "host": "imap.example.com", "port": 993, "tlsMode": "implicit",
    "username": "qa@example.com", "password": "your-mailbox-password"}' \
  http://localhost:8080/api/v1/admin/mailboxes

curl --silent --show-error --cookie cookies.txt \
  --json '{"name": "Checkout tests", "mailboxes": ["sign-up"]}' \
  http://localhost:8080/api/v1/admin/clients
```

### Mailboxes

| Field | Meaning |
| --- | --- |
| `name` | Unique, 1 to 100 characters, without `/`. |
| `provider` | Always `imap`, and optional. |
| `host`, `port` | The mail server. |
| `tlsMode` | `implicit`, usually with port 993, or `starttls`, usually with port 143. There is no mode without TLS. |
| `username`, `password` | The password is never returned. |

All of them except `provider` are required to add a Mailbox. A response also has `loginStatus`, `createdAt` and `updatedAt`. `loginStatus` is `ok`, `rejected`, or `unknown` when nobody has signed in with these settings yet. While it is `rejected`, Bookmarks and Polls fail with `mailbox_login_rejected`, until a new password is saved or a connection test succeeds.

### Clients

`name` has 1 to 100 characters, and `mailboxes` is the list of the names of the Mailboxes that the Client can use. Both are required to create one. A response also has `clientId`, `lastUsedAt`, `revokedAt`, `createdAt` and `updatedAt`.

Only the responses to creating a Client and to replacing its secret have `clientSecret`. The service keeps no copy that could be shown again.

### Folders and Messages

These read the mail server live and need no Bookmark. The service stores no Messages.

- **Folders**: `{"folders": [{"name", "role"}]}`, the Inbox first. `role` is `inbox`, `junk`, `sent`, `drafts`, `trash`, `archive`, or `null` when the mail server doesn't tell.
- **List of Messages**: `{"messages": [{"id", "sender", "recipients", "subject", "receivedAt"}], "nextCursor"}`, newest first. Query parameters: `folder` (default the Inbox), `limit` (1 to 100, default 25) and `cursor`.
- **One Message**: `{"message", "textFromHtml", "otp", "links"}`. `message` has the fields of a [Poll's](#poll) and its `id`, and `otp` and `links` follow the default rules. `textFromHtml` is the text of the HTML when the Message has no plain text, and `null` otherwise. Query parameter: `folder`.

An `id` is only valid together with its folder.

### Activity log

`GET /admin/activity` returns `{"entries": [...], "nextCursor"}`, newest first. These query parameters filter it:

| Parameter | Meaning |
| --- | --- |
| `client` | A client ID, or the exact name of a Client. |
| `mailbox` | The exact name of a Mailbox. |
| `action` | See below. |
| `outcome` | `ok`, or an error code. |
| `from`, `to` | RFC 3339 times. `from` is included and `to` is not. Write a `+` in a time as `%2B`. |
| `limit` | Entries per page, 1 to 200, default 50. |
| `cursor` | The `nextCursor` of the page before. It is `null` on the last page. |

An entry has `id`, `time` (when the action ended), `actor` (`administrator` or `client`), `client` (`{"clientId", "name"}` or `null`), `action`, `mailbox`, `filters`, `outcome`, `durationMs` and `sourceAddress`.

The actions are:

- of Clients: `mailbox_list`, `bookmark_create`, `poll`
- of the administrator: `sign_in`, `sign_out`, `mailbox_list`, `mailbox_create`, `mailbox_read`, `mailbox_update`, `mailbox_delete`, `mailbox_test`, `folder_list`, `message_list`, `message_read`, `client_list`, `client_create`, `client_read`, `client_update`, `client_secret_replace`, `client_revoke`, `activity_list`

Every request of a Client and every action of the administrator has an entry, refused ones included. Two requests have none: reading the current session, and a request to a management endpoint without a valid session.

Entries are kept for 7 days. `filters` has the recipient, sender, subject and link filters of a Poll, the folder that was read, or the filters of the Activity log. An entry never has an OTP pattern, a Bookmark, a secret, or anything from a Message.

## Health

`GET /api/v1/health` needs no credentials, and returns `{"status": "ok"}` while the service is running. It doesn't check the mail servers.
