# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

One administrator runs the dashboard and does two jobs in it:

- **Setup, now and then.** Register a Mailbox, check that the service can sign in to it, create a Client for a QA engineer and hand over its client ID and secret.
- **Diagnosis, almost every day.** A test failed. Find out whether the email arrived, whether the OTP or link was found, whether the filter was wrong or whether the login broke.

Both jobs weigh the same. QA engineers and their tests use the HTTP API, not the dashboard.

## Product Purpose

Mail Poller lets end-to-end tests read the emails an application sends, so that a test can continue past an OTP or a Verification link. The dashboard succeeds when the administrator gets a working Client into someone's hands without leaving the flow, and can say why a test got no Message within a minute.

## Positioning

A test takes a Bookmark, triggers the email and Polls for the first newer Message, so it never picks up an old OTP. The Mailbox is never changed: no Message is moved, deleted or marked as read.

## Operating Context

- Self-hosted: one Go binary that embeds the dashboard as static files and serves the API under `/api` on the same port. It runs on the administrator's own machine or behind a company proxy.
- Plain HTTP is common on a local machine. There, browsers don't let a page write to the clipboard.
- The administrator arrives from a failing test run with a Client name, a Mailbox name, a recipient address or an API error code such as `poll_timeout` in hand.

## Capabilities and Constraints

- Mailboxes: add, edit, remove, test the connection, browse folders and Messages, see the OTP and links that were found.
- Clients: create, edit, replace the secret, revoke. Revoking is final.
- Activity log: who did what with which Mailbox and how it ended, kept for 7 days, filtered by exact values.
- A client secret is shown once and must not outlive the page. A Mailbox password is never shown again.
- The HTML of a Message is untrusted: it stays in a sandboxed frame without remote content.
- No request leaves the dashboard's own origin. Fonts and icons are part of the build.
- Terms come from `GLOSSARY.md` and are capitalized in the interface: Mailbox, Message, Poll, Bookmark, Client, OTP, Activity log.
- The interface is in English.

## Evidence on Hand

There is no logo, brand palette or customer material. Screens for demonstrations need invented data, with addresses under `.example` domains.

## Product Principles

1. What is broken comes first: a rejected login or a failed Poll is never one more row among the others.
2. Every failure leads somewhere: from what went wrong to the Mailbox, Client or Message it is about.
3. A form shows what its settings lead to, and proves them before they are saved.
4. Say what the service knows and since when, never more.

## Accessibility & Inclusion

Text contrast of at least 4.5 to 1 in both color modes, everything reachable by keyboard with the focus kept in place after an action, and no meaning carried by color alone. The existing code already holds to this.
