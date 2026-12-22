# Mailboxes are read-only, and Bookmarks decide what is new

A test must not pick up an old OTP. The common fixes are to mark or delete used Messages, or to compare arrival times. We do neither: changing a Mailbox is unsafe when it is shared or belongs to a real person, clocks differ between the test machine and the mail server, and IMAP's date search only works by whole days. Instead, a test takes a Bookmark before triggering the email, and a Poll considers only Messages newer than it.

## Consequences

- Every test makes two calls, not one.
- Two tests polling the same Mailbox can both match the same Message. Parallel tests must filter by a unique recipient or use separate Mailboxes.
