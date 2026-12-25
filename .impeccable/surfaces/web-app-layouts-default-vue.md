---
version: 1
slug: "web-app-layouts-default-vue"
primary_target: "web/app/layouts/default.vue"
related_targets: ["web/app/pages/mailboxes/index.vue"]
---

# Dashboard

Mode: Operate. Scope: every page of the dashboard and its Mailbox and Client forms.

Audience and job: one administrator who sets up Mailboxes and Clients now and then, and finds out almost daily why a test got no Message. Both weigh the same.

Constraints: the Go API stays as it is. Every existing address keeps working. A client secret is shown once and doesn't outlive the page. HTML of a Message stays in its sandboxed frame. No request leaves the origin. Terms come from GLOSSARY.md, never from football.

## Direction contract

THESIS: Follow each Poll along a route to its result.

OWN-WORLD: Airmail stationery. A clear white sidebar and sheets on a cool pale blue canvas for daytime diagnosis, blue actions, deep ink text, thin rules and tabular times. Dark mode uses ink surfaces for late shifts.

STORY: Check the latest Polls, identify the failed login first and open the fix or investigate the Activity log.

FIRST VIEWPORT: At 1440 by 900, white navigation with a blue envelope and wordmark, Mailboxes heading with Refresh and blue Add Mailbox. Latest Polls in one white sheet with aligned slim green, amber or red routes and outcomes, then the Mailbox summary and ruled table with quiet red recovery row. On phones navigation folds away and routes sit below the facts.

FORM: Airmail, seed:e9ca69c9b852176b. Chosen sketch .impeccable/mocks/decision/airmail.html. Poll routes extend once, with a static reduced motion state. Repeat on Client detail and in the Activity log. Keep forms on their own routes and dialogs for confirmation and credentials.

FINISH: Review desktop and phone, verify workflows and document shipped tokens.
