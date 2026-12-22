# Mail Poller

Lets end-to-end tests read the emails an application sends, so a test can continue past an OTP or verification link without opening a webmail UI.

## Language

**Mailbox**:
One email address, with its credentials, whose mail can be read.
_Avoid_: Account, user, inbox (the inbox is only one folder of a Mailbox)

**Provider**:
A way of reaching a Mailbox, such as generic IMAP or Zimbra's own API. It names the access route, not the company hosting the mail.
_Avoid_: Driver, adapter, backend

**Message**:
A single email as received in a Mailbox, including its sender, recipients, subject, arrival time and body.
_Avoid_: Mail, email (as a noun for one item)

**Poll**:
Waiting for the first matching Message newer than a Bookmark, ending in that Message or a failure. A Poll never changes the Mailbox.
_Avoid_: Fetch, watch, listen

**Bookmark**:
A position in a Mailbox, taken before the test triggers an email. Every Message received later is newer than it, whatever any clock says.
_Avoid_: Timestamp, cursor, checkpoint

**OTP**:
A short one-time code carried in a Message that a test must type back into the application.
_Avoid_: PIN, token, verification code

**Verification link**:
A URL carried in a Message that a test must open to continue its flow.
_Avoid_: Magic link, confirmation URL

**Client**:
A named caller of the service, normally one QA engineer, identified by a client ID and client secret. A Client can Poll only the Mailboxes selected for it.
_Avoid_: API token, API key, user, consumer

**Activity log**:
The record of who did what with which Mailbox and how it ended, kept for 7 days. It never contains Message content, OTPs, Verification links or secrets.
_Avoid_: Audit trail, history, server logs
