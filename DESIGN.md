---
name: Mail Poller
description: Airmail stationery for following a Poll to its result
colors:
  pitch-100: "#dee9ff"
  pitch-200: "#c7daff"
  pitch-300: "#a1c0ff"
  pitch-600: "#3256df"
  pitch-900: "#1c3272"
  turf-50: "#f5f8fe"
  turf-100: "#edf2fa"
  turf-200: "#dde5f1"
  turf-300: "#b7c4da"
  turf-400: "#8899b6"
  turf-500: "#61708a"
  turf-600: "#52627c"
  turf-800: "#293955"
  turf-900: "#172746"
  turf-950: "#0d1729"
  booked-50: "#fdf0f0"
  booked-400: "#ee7680"
  booked-500: "#e5323f"
  booked-700: "#a81523"
  booked-800: "#87131f"
  booked-950: "#3d070d"
  caution-400: "#ffd21f"
  white: "#ffffff"
  sheet-dark: "#15233b"
  stripe-dark: "#1c2d49"
  worked-light: "#087b5d"
  worked-dark: "#61e1bb"
  amber-light: "#925400"
  amber-dark: "#ffc473"
typography:
  display:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "3rem"
    fontWeight: 700
    lineHeight: 1
    letterSpacing: "-0.025em"
  headline:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.875rem"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.025em"
  title:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.4
    letterSpacing: "-0.025em"
  section-title:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.025em"
  body:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.45
  label:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 600
    lineHeight: 1.45
  detail:
    fontFamily: "Archivo Variable, ui-sans-serif, system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.4
rounded:
  control: "9px"
  navigation: "12px"
  sheet: "16px"
  message: "18px"
  panel: "24px"
  full: "9999px"
spacing:
  field-gap: "16px"
  panel: "20px"
  section-gap: "24px"
  form-group-gap: "36px"
  page-x: "40px"
components:
  button-primary:
    backgroundColor: "{colors.pitch-600}"
    textColor: "{colors.white}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "8px 12px"
  button-outline:
    backgroundColor: "transparent"
    textColor: "{colors.pitch-600}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "8px 12px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.pitch-600}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "8px 12px"
  input:
    backgroundColor: "{colors.white}"
    textColor: "{colors.turf-800}"
    rounded: "{rounded.control}"
    padding: "8px 12px"
  sheet:
    backgroundColor: "{colors.white}"
    rounded: "{rounded.sheet}"
  panel:
    backgroundColor: "{colors.pitch-900}"
    textColor: "{colors.white}"
    rounded: "{rounded.panel}"
    padding: "20px"
  rail:
    backgroundColor: "{colors.white}"
    width: "240px"
  table-cell:
    textColor: "{colors.turf-800}"
    padding: "16px 20px"
---
# Design System: Mail Poller

## Overview

**Creative North Star: "Airmail"**

Airmail stationery turns diagnosis into a readable route: a light navigation rail, white sheets on a cool blue canvas, deep ink text and blue actions. Thin rules align dense operational facts; slim routes show where a Poll ended. Dark mode uses ink surfaces with lighter blue actions.

The envelope wordmark is the only illustrative motif. Product language stays literal: Mailbox, Message, Poll, Bookmark, Client, OTP and Activity log. Fonts and icons are bundled with the application.

**Key Characteristics:**

- White sheets and thin rules on a cool canvas.
- Normal-width Archivo with compact, semibold headings.
- Tabular times and a shared Poll route.
- Quiet error tints with explicit recovery actions.

## Colors

The palette combines postal blue, cool paper and ink with reserved operational status colors. Frontmatter uses the existing CSS token names; `pitch`, `turf` and `booked` are implementation identifiers, not interface language.

### Primary

- **Postal blue:** `pitch-600` drives light-mode actions and focus. `pitch-300` takes this role in dark mode.
- **Deep blue:** `pitch-900` holds connection checks, credential guidance and OTP panels in both modes. These panels use white controls and text, with `pitch-100` supporting text.
- **Selection blue:** `pitch-100` selects a Message in light mode; deep blue selects it in dark mode.

### Secondary

- **Recovery red:** `booked-700` is light-mode error text, `booked-400` dark-mode error text. A rejected Mailbox uses `booked-50`, or `booked-950` at half opacity in dark mode. Error routes use `booked-500`.
- **Match green:** `worked-light` and `worked-dark` identify successful outcomes.
- **Wait amber:** `amber-light` and `amber-dark` identify unmatched outcomes in words. Route strokes use the framework’s amber-500. The one-time credential warning uses `caution-400`.

### Neutral

- **Canvas:** `turf-50`, changing to `turf-950` in dark mode.
- **Sheet:** white, changing to `sheet-dark` in dark mode. The rail shares this surface.
- **Rule:** `turf-200`, changing to `turf-800` in dark mode.
- **Ink:** headings use `turf-900`, body text `turf-800` and supporting text `turf-600`; dark mode uses white, `turf-200` and `turf-300` respectively.
- **Quiet fill:** `turf-100` or `stripe-dark`; used for supporting surfaces and hover rather than alternating lawn stripes.

**The Shape And Word Rule.** Status meaning must remain legible without its color.

## Typography

Archivo Variable serves display, headings and body at normal width. The former stretched display voice is retired. The heading utility sets weight 700 and tracking −0.025em. System monospace is reserved for IDs, secrets, environment variables and link addresses.

- **Display:** a found OTP (48px, line-height 1), with tabular figures.
- **Headline:** page titles (30px; 24px below 640px).
- **Title:** summaries, sheet headings and dialog titles (20px).
- **Section title:** form groups and supporting panel headings (18px).
- **Body / label:** operational text and semibold labels (15px); row names use 16px semibold.
- **Detail:** timestamps, addresses and table headings (13px). Times and durations use tabular figures.

## Layout

The rail is 240px wide with a 96px wordmark header and a thin right rule. Navigation folds into a drawer below 1024px. Page header and content share horizontal padding: 16px on phones, 24px from 640px and 40px from 1024px. Main sections have 24px gaps; the page header starts 20px down, or 32px on desktop. Actions wrap when space runs out.

Forms use columns up to 576px and 368px, separated by 40px. The contextual panel becomes sticky on desktop and stacks below fields on narrow screens. Field groups are 36px apart, fields 16px apart. Forms keep their own routes; dialogs handle confirmations and credentials shown once.

Tables consolidate hidden facts into visible cells: Mailboxes below 1280px, Clients below 1024px and Activity log below 1400px. The Mailbox reader has independently scrolling folder, Message list and Message panes. Folders fold below 1280px; list and Message alternate below 1024px. Long unbroken values wrap.

## Elevation & Depth

Sheets are flat: a surface color and a thin rule distinguish them from the canvas. No page-section shadows. Floating dialogs and menus retain the framework’s large shadow, with a thin outline; modal and drawer overlays use `turf-950` at 60% opacity.

## Shapes

The sheet utility has a literal 16px radius. Theme-scaled controls use 9px, navigation and dialogs 12px, Message selections 18px, and deep-blue panels 24px. These values follow the current 6px theme base; radius utilities are proportional rather than literal pixel names. Poll strokes are pill-shaped, ending in a circle for a match or a small diamond otherwise.

## Components

### Buttons

Semibold controls use solid blue for the main action, outlines for secondary work and ghosts for Refresh and Cancel. A large button uses 8px by 12px padding. Solid hover and active backgrounds use 75% of the primary color; outlines and ghosts use a light primary fill. Dark mode uses light blue with ink text. Deep-blue panels scope primary controls to white with blue text. Destructive confirmation buttons are solid red; destructive entry actions use outlines or menu items.

Links and buttons have a visible 3px focus outline, offset 2px; the rail brings it inside the item. The scope changes focus to white inside deep-blue panels.

### Inputs / Fields

White fields with accented outlines, 16px input text, labels above and contextual help below. Focus uses the primary ring; errors stay beside their field. General errors use a soft alert above the form and scroll into view. Fieldsets use section titles and spacing without extra containers.

### Navigation

A blue envelope and wordmark top a white rail. Three icon-and-label links use semibold text, quiet hover fill and a selected primary treatment. Sign out and color mode sit below a divider at the bottom.

### Sheets and tables

Latest Polls and tables share the sheet surface. Table headings use a quiet fill at 60% opacity, 13px semibold text and a bottom rule. Body rows are divided by fine rules, with 16px text and 16px by 20px cells. Activity log cells use 10px padding. Rejected Mailboxes sort first and expose a recovery button; Activity failures and unmatched outcomes use faint red and yellow tints.

### Poll routes

Up to five Polls share an axis from 0 to 120 seconds, ticked every 15 seconds. The route is 8px thick with a 12px endpoint; its faint continuation shows the request’s time limit. Compact Activity routes use a 4px stroke and 8px endpoint. Facts and outcome flank the route on wide containers; below a 768px container width, the route sits beneath them. Outcomes lead to a fix or filtered Activity log when appropriate.

The route extends once from its Bookmark (600ms, cubic-bezier(0.16, 1, 0.3, 1)); reduced motion removes the animation. Decorative routes are hidden from assistive technology while adjacent text states their facts.

### Status and connection checks

Status icons are circle-check, clock, circle-alert and circle-dashed for worked, unmatched, failed and unknown. Connection checks repeat the route idea vertically across reach, certificate and login stops. Stops have explicit state labels, filled circles when passed and a red diamond when failed.

### OTP and credentials

A deep-blue panel gives the OTP a large tabular treatment and a Copy action. Credential fields use monospace and selection-friendly values; the one-time secret warning is amber. Secret dialogs close through their explicit completion action.

## Do's and Don'ts

### Do:

- **Do** use semantic theme variables so sheets, text and actions follow color mode.
- **Do** pair status color with an icon, shape or explicit outcome text.
- **Do** keep Poll routes and their adjacent facts equivalent.
- **Do** keep text contrast at least 4.5 to 1 and preserve keyboard focus.
- **Do** bundle fonts and icons on the dashboard’s own origin.

### Don't:

- **Don’t** restore the green rail, lawn stripes, scoreboard type or football status cards.
- **Don’t** use red for a revoked Client or a Poll without a match.
- **Don’t** make page sections float with decorative shadows.
- **Don’t** place Mailbox or Client forms in dialogs.
- **Don’t** import remote imagery, fonts or icon services.
