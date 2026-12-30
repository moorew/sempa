# Changelog

All notable, user-facing changes to Sempa are documented here. The format is
based on [Keep a Changelog](https://keepachangelog.com/), and Sempa follows
[Semantic Versioning](https://semver.org/). Each release is also tagged in git
(`vX.Y.Z`) with auto-generated notes on the
[Releases page](https://github.com/moorew/sempa/releases).

## [1.34.4] - 2026-12-29

### Security
- **Patched vulnerable dependencies.** The server is now built with Go 1.27.5
  (was 1.27.4), and `go.mod` pins 1.26.12 (was 1.26.11), which fixes five
  standard-library vulnerabilities in HTTP and file-upload handling. The build
  and test tooling moves to patched versions of `tar`, `semver`, `minimatch`
  and `parse5`; none of those ship in the app.

## [1.34.3] - 2026-12-07

### Fixed
- **Unfinished tasks didn't roll over to the new day.** The rollover banner
  only looked at yesterday, so on a Monday it missed Friday's leftovers, and
  it was worked out once when the board opened, so a window left open past
  midnight never offered anything. It now gathers unfinished tasks from the
  past 7 days, re-checks when the day turns over (a dismissal lasts for that
  day only), and says "from earlier" when they aren't all yesterday's. The
  planning ritual's carry-over step uses the same 7-day look-back.
- **The update prompt offered the Windows installer on Linux.** The desktop
  app now reports its OS, CPU architecture and how it was installed, and the
  prompt downloads the matching file: the amd64 or arm64 `.deb`, the x86_64
  or aarch64 `.rpm`, or the AppImage. Windows on ARM gets the arm64 installer.
  Flatpak installs aren't prompted, since Flathub delivers their updates.

## [1.34.2] - 2026-12-06

### Fixed
- **Linux: the open window showed a generic icon and a second dock entry.**
  The window reported its app id as `sempa`, while the launcher expects
  `ca.sempa.Sempa`, so GNOME couldn't match the two. The window now reports
  `ca.sempa.Sempa` on Wayland and X11, so it shows the Sempa icon and shares
  one dock and alt-tab entry with the launcher.
- **Linux: the window opened small on large screens.** The first launch now
  sizes the window to the screen, and Sempa remembers its size and maximised
  state from then on (and its position, where the desktop allows apps to set
  it; GNOME on Wayland places windows itself).
- **Linux: deb/rpm installs no longer register a second `sempa://` handler.**
  The packaged launcher already handles `sempa://` links. Only the AppImage
  registers one now, and the leftover `sempa-handler.desktop` from earlier
  versions is removed on first launch.

## [1.33.1] - 2026-11-30

### Fixed
- **Clicking a project bar made the board jump.** Opening the project in the
  side panel scrolled the whole page and board along with the panel's list.
  Now only the list scrolls.
- **Project bars ran under the board's left edge.** A project that started
  before the first visible day is now drawn from the edge of the board with a
  ‹, so its outline and title are never cut off. The highlight ring's top edge
  is no longer clipped, and the day marks sit just under each bar instead of
  under its title.
- **The project page's Target date picker ran off the right edge.** Date
  pickers near the right edge now open right-aligned.

## [1.33.0] - 2026-11-30

### Added
- **See a project's tasks on the day board.** Each project bar now has a small
  mark under every day that has one of its tasks (hollow once that day's are
  done). Click a bar to highlight the project, like selecting an all-day event:
  its tasks stay lit in every day column, the rest fade, and the Projects tab
  opens on it. Click the bar again or press Esc to clear.

### Fixed
- **Project titles and today's column slid under the board's left edge.** The
  board assumed a smaller gap between day columns than it draws, so each
  re-anchor or scroll back drifted it a little further. Long projects' titles
  also now stay visible as you scroll on every desktop platform.
- **The board stayed on the last day you opened it.** Left open overnight or
  for a few days, the day board (and the week view) now moves on to today if
  that's where you were, instead of waiting for you to press Today.
- **"Signed out — tap to sign in" did nothing.** If the server had stopped
  accepting a session, the sign-in check still called it valid and sent you
  straight back to the app. The tap now opens the sign-in form and returns you
  where you were. A "not allowed" response no longer shows as signed out.

## [1.32.0] - 2026-11-24

### Added
- **Projects on the day board.** On desktop, every open project now runs as a
  bar across the day columns from its start date to its target date, so a
  multi-week project stays in view while you plan. Each bar shows how many of
  its tasks aren't on a day yet. An overdue project keeps running to today, and
  one with no target date runs open-ended.
- **Projects tab in the day board's side panel.** Click a project's bar (or the
  new Projects tab) to see each open project's progress, its tasks that aren't
  on a day yet and the next few that are. Drag a task onto a day to plan it, or
  add one with **Add task**.

### Fixed
- **Self-hosted logins went to the wrong server** ([#106]). The published web
  build had our own server address compiled in, so a self-hosted install sent
  sign-in and every other request there, whatever `APP_URL` said. The web app
  now talks to the server it's loaded from. `docker-compose.yml` also no longer
  defaults `APP_URL` to our address: set it in `.env` (a value in `.env.local`
  is overridden by the compose file).

### Security
- The server is built with Go 1.27.4 (the image was still on 1.27.0) and
  go-smtp 0.25.1, which fixes several `net/http`, `crypto/tls` and `crypto/x509`
  vulnerabilities and one in the inbound email receiver. The runtime image is
  Alpine 3.24.4.
- SvelteKit 3.4 and adapter-static 4.0.1 (build-time fixes, including one
  that could put server-only values in the client bundle) and patched
  build-tool dependencies (glob, minimatch).
- Sign-in redirects reject a second `/` or `\` explicitly (no change in
  behaviour; makes the guard visible to code scanning).

[#106]: https://github.com/moorew/sempa/issues/106

## [1.31.0] - 2026-11-02

### Security
Fixes from a full security audit (November 2026). Most matter only when other
household members have accounts; a few apply to every install.

- **Integrations are admin-only.** Any signed-in member could read, use, change
  or delete the instance's integrations and their stored credentials (Jira,
  Fastmail, Gmail, CalDAV, AI), the notification webhook secret and the server
  timezone. Everything under Settings → Integrations, notification settings and
  device pairing now needs an admin. Members still see whether Jira and AI are on.
- **CalDAV can't send your Fastmail password elsewhere.** A calendar address on
  another host was accepted and every sync sent the app password to it. Only
  calendars on the Fastmail server are accepted now, and only the connecting
  user's tasks are exported.
- **Drive backup can't be hijacked.** A Gmail sign-in started by a member could
  finish the admin-only Drive backup connection, so backups went to the
  member's Drive. Each OAuth flow's state is now bound to that flow and to the
  admin who started it.
- **No script through link previews.** The preview image proxy served SVG files
  from Sempa's own address, so one crafted link could run script as the signed-in
  user. It now serves only plain image formats, with scripts blocked.
- **Backups no longer contain login tokens,** in any mode, and restoring an old
  backup no longer brings back sessions that were signed out.
- **Signing out really signs out.** Deleting a user, changing a password, an
  admin password reset, and signing out on desktop or Android now end the
  affected sessions on the server. A deleted user's old token is rejected
  instead of writing into the household head's account.
- **Calendars and reminders are private.** Calendar subscriptions (and their
  private feed links) are per user, and reminders and the morning digest go only
  to the task owner's own browsers and phones. The Fastmail calendar shows only
  for admins.
- **Recurring tasks can't be wiped by another member.** The day/week views took
  the client's "today" for rollover across every user's tasks, so any member or
  paired device could delete or hide others' recurring tasks. Rollover now only
  touches the caller's own tasks and ignores dates more than two days off.
- **Login throttle can't be dodged** by a LAN or tailnet device forging
  `X-Forwarded-For`. Forwarded addresses are trusted only from loopback by
  default (`SEMPA_TRUSTED_PROXIES` to add a proxy).
- **Shared desktop and Android devices.** Signing out (or another account, or
  another server) now clears the offline copy and its queued edits, so the next
  person can't read them or have them uploaded into their account. A signed-out
  Android phone no longer opens on the last account's data while offline.
- **Sign-in links must come from the app.** A `sempa://` or
  `com.clevercode.sempa://` login link is only honoured if this app started the
  sign-in, so a link from a web page or another app can't switch your account.
- **Safer links everywhere.** Task source links, email links and calendar-event
  links only open as http(s); `javascript:` and other schemes are dropped on the
  server and ignored by the app. The post-Google-sign-in redirect only goes to
  pages on this server, and an unverified Google email is refused.
- Members can't read internal services through the webhook test or a Jira host,
  and upstream error bodies are no longer echoed back. Web Push subscriptions
  must be a public https push service. The link-preview and calendar-feed
  fetchers also refuse Tailscale (100.64.0.0/10) and other non-public ranges.
- Request bodies are capped at 1 MB on every JSON endpoint, responses from Jira,
  AI and Google are size-capped, and AI model downloads are bounded in size,
  time and concurrency.
- Other fixes: un-sharing a row no longer deletes it from its owner's offline
  devices; making a recurring task private also makes its instances private;
  list reordering is limited to your own lists; integration import keys can't be
  claimed by a client; CSV export opens formula-looking cells as text; calendar
  event text can't add fields when synced to CalDAV.
- CI: a pull request's Linux build can no longer cancel a release's signing step.

### Changed
- **The built-in SMTP receiver is off by default.** It used to listen on 2525 on
  every interface and accept any sender. To use it, set `SMTP_PORT` **and** the
  new `SMTP_RECIPIENT_TOKEN` (the recipient address must carry it); without the
  token it won't start. The Cloudflare email webhook is unaffected. Setup and
  upgrade steps: [docs/EMAIL.md](docs/EMAIL.md).
- New [docs/FILES.md](docs/FILES.md) lists which files Sempa accepts and how
  each opens; the attachment area now says "any type" and explains on hover.
- Device pairing approval (`/devices/pair/approve`) works again; it was
  shadowed by the public pairing routes and always returned 404. It is admin-only.

## [1.30.0] - 2026-10-31

### Added
- **Use any model your Tailscale Aperture gateway serves.** Settings →
  Integrations → AI now has **Where the model runs**: *On this server* (Ollama,
  as before) or *Aperture*. Enter your gateway's URL and Sempa lists every model
  Aperture offers this server: Claude, Gemini, OpenAI, or models hosted on your
  tailnet. Pick one and it runs every AI feature, including email-title cleanup.
  No API keys live in Sempa; Aperture recognises the server by its tailnet
  identity. Models that need your own provider key (passthrough) are listed
  separately with how to set them up in Aperture. **Try it** sends one short
  prompt and shows the answer and how long it took. See `docs/APERTURE.md`.
- `APERTURE_BASE_URL` can seed the gateway URL for new installs.

### Changed
- The AI settings card is now **AI assist**, and its copy says where prompts go:
  nothing leaves the server with the local model; with Aperture they go to
  whichever provider serves the model you picked. Your local model settings are
  kept when you switch, so switching back is one tap.

## [1.29.0] - 2026-10-31

### Changed
- **A new app icon on every platform.** Same idea, lighter touch: the day
  thread and its three tasks are slimmer and sit in the middle of the tile with
  room to breathe. The first task is checked off, today's task glows honey, and
  the rest stay soft cream. Windows, Linux (including the tray's monochrome
  icon), Android (including the theme-matched icons), iOS, the web app and its
  home-screen icon, and sempa.ca all get it.
- The **iOS app** now uses the Sempa icon. It was still showing the framework's
  placeholder.

## [1.28.0] - 2026-10-30

### Added
- **Choose your phone's bottom bar.** Settings → Appearance → Bottom bar lets
  you pick up to four places for the tab bar (Today, Schedule, Projects,
  Insights, whatever you use most) and put them in your order. Everything else
  stays one tap away under More, so nothing is ever out of reach. It's set per
  device, and Reset brings back Today, Week, Journal and Lists.
- The **More sheet** now lists every place you haven't pinned, grouped into
  Plan, Inbox and Review, each with its own coloured icon. Insights is in there
  now too, and an **Edit tabs** button jumps straight to the picker. More stays
  highlighted while you're on a page that lives in it.

### Fixed
- The soft shadow under the selected date in the phone date strip (Today and
  Schedule) is no longer cut off at the bottom.
- **Android widget, dark mode:** today's count bubble used light text on the
  lightened dark-mode accent, which was hard to read. It now uses the same
  colour pair as the app's buttons in every theme.
- **Settings back links** now return to the section you came from (Tags,
  Project statuses, Recurring and Time tracking go back to Tasks; Backup and
  Notifications to System; Gmail, Jira and Calendars to Integrations; Users to
  Account). On a phone they open that section directly instead of the list.

## [1.27.1] - 2026-10-30

### Changed
- **More colour, as in the 1.27 concept.** The refresh had leaned too
  monochrome; this brings back the pops of colour:
  - Task cards show their **first tag as a soft tinted chip** with its name
    (any further tags stay as dots), on desktop and Android.
  - **Android Today** gets a row of **project tiles** in each project's own
    colour, with open count, progress and due date.
  - The **task details sheet** lays out date, start, estimate, time logged and
    project as tiles with tinted icons; the desktop task view tints each detail
    by kind (date, time, estimate, logged, project, objective).
  - The **task editor** marks each field with a small tinted icon.
  - The **schedule** shows a warm "Now" chip, and the roll-over banner stays
    warm amber in every theme.
  - Each **list** gets its own soft colour (its project's, or a stable pick from
    a calm palette).

## [1.27.0] - 2026-10-30

### Changed
- **A visual refresh across every platform.** Same terracotta, same six themes,
  softer shapes. Web, Windows, Linux, Android and the Sempa Dock all move to a
  "cards on paper" look:
  - Cards and panels lift off a warm canvas with soft shadows instead of thin
    borders; dark themes lift surfaces with lightness, and OLED uses a hair of
    grey plus a faint edge (shadows vanish on true black).
  - Buttons, chips, search fields and filters are pills. The primary action
    carries a soft accent glow.
  - Colour moves from thin lines into soft blocks: timeline blocks take a tint
    of their first tag's colour, the task in progress is the one solid accent
    block, and the amber "now" line runs across the schedule.
  - Round check rings, an accent ring around the task in progress, and a
    time-used ring on phone cards.
  - Section labels switch from tracked ALL CAPS to sentence case, and type is a
    notch larger and bolder at the top.
- **Today (desktop)** gets a greeting header with round week navigation, summary
  tiles (done today with a progress ring, this week, time logged) beside your
  intention, and the schedule moves into a floating card with a segmented
  Schedule / Inbox / Goals control.
- **Today (Android)** gets a capsule date strip, a search and tag-filter row, a
  progress summary card and a floating rounded tab bar. Task details and the
  editor use raised sections, filled inputs and tinted tag chips; Save and
  Cancel stay at the top of the sheet.
- **Week, planning and shutdown**: objectives are raised cards with round checks
  and a week-progress ring; the planning and shutdown rituals use a pill stepper
  and calm centred cards; the review has stat tiles and a "focus for next week"
  card. **Journal** entries, **Insights** stat tiles and the **Focus** timer (a
  large progress ring with pill controls) follow suit.
- **Projects** become colour tiles with progress; project pages get a tinted
  header. **Lists**, **Backlog**, **Search**, **Reminders**, **Email** and
  **Jira** move to raised list surfaces with pill search and filters. Banners,
  the command palette, dialogs, menus and toasts are rounded raised surfaces.
- **Settings** are grouped raised sections with one consistent pill switch, and
  the Appearance theme picker previews each theme's own canvas, card and accent.
  **Sign-in and first-run setup** sit in a centred card.
- **Sempa Dock and cockpit**: the list is a raised card, the current task sits
  in a soft amber block on the day thread, keys and buttons are rounded, and
  timeline blocks tint by tag. The **desktop widget**, Pomodoro, sticky note,
  quick add and reminder popup match (the reminder popup now follows your theme).
- **Android home-screen widgets** get rounder cards, pill buttons and the new
  colours.
- Tag chips in detail and edit views are soft tints of each tag's own colour, so
  custom colours read well in every theme. Cards still show tags as dots.
- Titles render at the brand font's true extra-bold weight (the bundled variable
  font supported it; the app never asked for it).

### Accessibility
- Secondary ("dim") text now clears 3.5:1 contrast in every theme (it didn't
  before), and accent-coloured text uses a dedicated darker/lighter shade that
  holds AA on tinted backgrounds. Filled buttons with light text use a fill
  that holds AA in dark themes too.

## [1.26.0] - 2026-10-30

### Added
- **Projects** — long-lived, multi-month containers (like an epic in Jira or
  GitLab) for the work that spans weeks. A project has a description, colour,
  status, start and target dates, files, and a progress bar, and holds:
  - **tasks** (pick a project on any task; sub-tasks and recurring instances
    follow their parent automatically),
  - **weekly objectives** (each week's slice of the project),
  - **lists**.
  Find them under **Projects** in the sidebar, the mobile More sheet, the
  command palette and search. Deleting a project keeps its tasks, objectives
  and lists — they simply stop belonging to it.
- **Customisable project statuses** (Settings → Project statuses): rename,
  recolour, reorder, add and delete. Each status maps to one of five fixed
  categories (Planning, Active, On hold, Done, Archived) that decide how Sempa
  treats it.
- **Weekly planning shows your active projects for reference**, and each
  objective can be filed into a project; tasks added under that objective join
  the project too.
- Task cards mark a task's project with a small colour square (tags stay dots).
- Projects work offline and sync on desktop and Android like everything else.

### Fixed
- iOS builds run on macOS 15 runners (macOS 14 images are being retired, and
  their brownouts were cancelling the iOS job).

## [1.25.8] - 2026-10-30

### Fixed
- **Opening a task on the web no longer shows "500 Internal Error".** The server
  sent `null` instead of an empty list for a task with no sub-tasks, and the
  task panel crashed on it (SvelteKit 3 in 1.25.7 turned that into a full error
  page). Every API list endpoint now returns `[]` when empty, and the sub-task
  list tolerates `null` from an older server. Desktop and Android in offline
  mode were unaffected.
- **No more `state_unsafe_mutation` error when closing a dialog.** The viewport
  tracker re-measured synchronously on focus changes, which fire mid-teardown.
- **Self-hosted Docker builds use a clean `node_modules`.** A `.dockerignore`
  stops a stale host `frontend/node_modules` from overriding `npm ci`, which
  failed `vite build` on long-lived checkouts.

## [1.25.7] - 2026-10-30

### Security
- **Patched vulnerable dependencies.** Go 1.26.10 (eleven standard-library
  advisories in `net/http`, `crypto/tls`, `crypto/x509` and `net/textproto`),
  chi 5.5.0 (client-IP spoofing in `ClientIPFromXFF`; Sempa doesn't use that
  middleware, but the module is flagged), vite 8.3 and `@vitest/ui` 5.0.5
  (dev-server file-serving and `launch-editor` advisories; build tooling only,
  not shipped in the app), SvelteKit 3 (two advisories with no 2.x fix), and
  rustls 0.23.46 in the desktop shell (four TLS advisories).

### Changed
- **SvelteKit 3.** The config moved from `svelte.config.js` into
  `vite.config.ts`; pages now read the route from `$app/state` (Kit 3 removed
  `$app/stores`). The unused `@sveltejs/adapter-node` dependency is gone.
- **vite unpinned.** The 8.1+ rolldown build failure that forced the 8.0.x pin
  no longer reproduces: a cache-cold `docker build --no-cache` succeeds on 8.3.5.
- **Dependency refresh.** Tauri 2.12 plugins bumped on both the npm and cargo
  sides in lockstep (deep-link stays at 2.6.1: 2.6.2 fails to compile on
  Linux), Capacitor 8.5.3, vitest 5.0.5, and the GitHub Actions
  group. No user-visible behaviour change.

## [1.25.6] - 2026-10-06

### Security
- **Patched vulnerable dependencies.** Capacitor 8.5.2 (critical advisory),
  plus fixed versions of `@xmldom/xmldom`, `devalue`, `undici`,
  `brace-expansion`, `uuid` and `source-map-js`, and Go's
  `golang.org/x/crypto` 0.57. Open Dependabot alerts are now zero.

### Changed
- **Dependency refresh.** Tauri 2.12 with matching plugin versions on the
  desktop shell, Go 1.26 (from 1.25, which is out of upstream support),
  Docker base images golang 1.27-alpine and alpine 3.24.2, and vitest 5 and
  jsdom 30 for the test suite. No user-visible behaviour change.

## [1.25.4] - 2026-08-31

### Fixed
- **Re-pinned vite to 8.0.x, which unbreaks a cache-cold production build.**
  vite 8.1+ pairs with a rolldown that rejects one of vite's own plugins
  (`value "builtin:vite-wasm-fallback" does not match any variant of enum
  BindingBuiltinPluginName`), aborting `vite build`. It was pinned for this
  reason in 1.24.1; the grouped dependency update in #108 lifted the pin back to
  8.2.1. Dependabot is now configured to leave vite alone, so it can't be raised
  again without a deliberate change. No user-visible behaviour change.

## [1.25.3] - 2026-08-31

### Fixed
- **Sessions no longer expire out from under a client in daily use.** Login
  sessions had a hard 30-day lifetime with no way to refresh: once it lapsed the
  server deleted the row, and the client — which has no re-auth path — simply
  retried the dead token every 30 seconds, forever. A session now slides its
  expiry forward while it's being used (at most one renewal a day, so it costs
  nothing on the hot path). Paired-device tokens for the Dock are deliberately
  excluded and still expire on their short schedule, so a lost device stops
  working.
- **A signed-out client now says so.** A lapsed session showed up as a generic
  red "Sync error", because the reachability probe only checks the unauthenticated
  `/health` endpoint — which answers fine when you're signed out. The sync
  indicator now distinguishes the case: it reads "Signed out — tap to sign in"
  and takes you to the login screen. Queued offline edits are kept, not dropped,
  and upload once you sign back in.

## [1.25.2] - 2026-08-18

### Security
- **Patched six Go standard-library advisories.** The release image now builds
  the server on Go 1.26.6 (was 1.26.4) and `go.mod` pins 1.25.13 (was 1.25.12),
  covering GO-2026-6218 (`net/url`), GO-2026-6090 (`crypto/tls`), GO-2026-6089
  (`net/http`), GO-2026-6088 (`encoding/xml`), GO-2026-5972 (`encoding/asn1`)
  and GO-2026-5026 (IDNA Punycode). All six were reachable from code Sempa
  actually calls — TLS on every outbound integration, XML in the CalDAV client,
  ASN.1 in the FCM service-account key parse. Self-hosted, single-user impact
  was low; patched regardless.

## [1.25.1] - 2026-08-18

### Security
- **Patched build-time dependency advisories:** undici 7.29.0 (five advisories,
  one high), brace-expansion 5.0.9 (high), plus @sveltejs/kit 2.70.2 and nanoid
  3.3.18. All of these live in dev/build tooling — none ships in the server
  binary or the web bundle.

## [1.25.0] - 2026-07-27

### Added
- **The "how long did that take?" prompt now learns and stops asking.** It had
  back-off heuristics but no memory, so teaching it that email takes ~12 minutes
  changed nothing about the next prompt. Buckets now *graduate*: once a kind of
  work has 5+ logged samples **and** those durations agree, the prompt stops and
  the learned median is filled in automatically. The consistency gate matters as
  much as the count — "deep work" spanning 10 minutes to 4 hours keeps asking,
  because there a median is a number rather than a prediction. Auto-logging
  isn't silent: a toast says what was logged and offers one-tap **Change**, and
  correcting it writes a fresh sample so a wrong guess improves the next one.
  Settings → Time tracking shows what's been learned, what's still learning, and
  what's too variable, with per-bucket "Ask again".
- **Failing backups now surface in the app.** Google Drive backups had been
  failing silently since 2026-07-26 with nothing but a server log line to show
  for it. A backup that has quietly stopped is the worst kind, so failures are
  now visible in-app with a prompt to reconnect.

### Security
- Bumped quinn-proto to 0.11.15 (GHSA-4w2j-m93h-cj5j).

## [1.24.6] - 2026-07-27

### Fixed
- **Deleting a recurring template no longer orphans its series.** The delete
  hard-removed the row, and `recurrence_origin_id ... ON DELETE SET NULL` then
  silently detached every instance the series had ever generated. Nothing
  surfaced the damage: generation stopped, so the task vanished once the last
  pre-seeded instance rolled past, and because every rollover/dedup query keys
  on `recurrence_origin_id IS NOT NULL`, the detached rows became permanently
  unmanageable — stale copies stuck in the past, duplicate pairs frozen on a day
  forever. Templates are now *retired* (status flips to `cancelled`, the row
  stays), so the foreign key never fires and instances keep their link. Open,
  untouched instances are removed with proper tombstones; done or customised
  ones stay as history.
- **Jira surfaces are hidden when the integration isn't connected.** The
  day-board tab, mobile tile, command-palette entry, backlog filter chip and
  TaskPanel section previously rendered a "Failed to load the Jira issue" error
  block for disconnected users. Settings → Integrations and the onboarding card
  stay visible — they're how you connect.
- Recurring templates no longer show up in the Backlog on Tauri/Capacitor (they
  never did on web), and the local-first week/source listings gained the
  cancelled filter their siblings already had.

## [1.24.5] - 2026-07-22

### Security
- **Whole-instance backup and restore are now admin-only.** A backup download
  bundles every user's data (and, depending on mode, integration secrets) and a
  restore replaces all global data — both were reachable by any authenticated
  non-admin. Single-user installs with auth disabled pass through unchanged.
- **Hardened attachment downloads.** Responses now set
  `X-Content-Type-Options: nosniff`, serve only a strict allowlist of inert
  types inline (SVG/HTML/XML/JS and unknown types force a download), and
  sandbox non-inline responses via CSP — so an uploaded `text/html` can no
  longer execute under the app origin.
- **Closed the last SSRF gaps.** Link-preview image fetching now uses the
  guarded transport it was bypassing, and the iCal fetcher gained the same
  connect-time private-IP guard and redirect re-validation.
- **Client IPs can no longer be spoofed past the login throttles.** Replaced
  chi's unconditional `RealIP` with a trusted-proxy-aware version that only
  honours `X-Forwarded-For`/`X-Real-IP` from configured or default
  private/loopback peers. New `SEMPA_TRUSTED_PROXIES` setting.
- Bumped the tar override to ^7.5.19 (CVE-2026-59873, CVE-2026-59874).

## [1.24.4] - 2026-07-22

### Security
- Patched `crypto/tls` (GO-2026-5856) via the Go toolchain, plus serde_with and
  brace-expansion dependency advisories.

## [1.24.3] - 2026-07-08

### Fixed
- The day board's add-task pill now flows under the last card instead of
  pinning to the column's bottom edge.

## [1.24.2] - 2026-07-08

### Fixed
- **"Today" rolls over at midnight.** Any surface left open across the day
  boundary kept showing yesterday — worst on the always-on Dock cockpit, which
  never restarts, so it would insist it was Tuesday on a Wednesday. A new
  reactive clock store ticks the date over at the boundary (30s heartbeat plus
  visibility/focus for backgrounded windows) and is wired into every long-lived
  surface: day board, Dock cockpit, home, schedule, widget, MiniCalendar and
  overdue styling.

### Changed
- The per-day "Add task" button is now a compact accent pill that reveals on
  column hover or keyboard focus, and stays visible on touch devices.

## [1.24.1] - 2026-07-07

### Fixed
- Pinned vite to ~8.0.16 — 8.1.0 is a broken release that fails a clean install
  and breaks the production build.

## [1.24.0] - 2026-07-07

### Added
- **Plan objectives for any week.** The plan wizard gained a prev/next week
  switcher and a "This week" reset. No backend limitation ever existed — the
  restriction was purely navigational.

### Changed
- The day board's header "New task" button and the `n` shortcut now file the
  task on the day you're *viewing* rather than always today, matching what the
  per-column add buttons already did.
- The scheduled-time picker seeds to the current 30-minute slot when you pick a
  date (rather than 12:00 AM), and open selects scroll to the selected option
  instead of pinning to the top.
- Suggested tags that already exist in your tag set are applied automatically,
  capped at three, instead of being demoted to tap-to-add. The backend prompt
  was tightened to pick 1–3 genuine matches and avoid over-tagging.

## [1.23.9] - 2026-07-06

### Security
- **Hardened link-preview / AI-Import fetching against DNS rebinding.** The URL
  fetcher already refused hostnames that resolve to private or internal
  addresses, but the check and the actual connection re-resolved DNS
  independently — a narrow window in which a hostname could flip to an internal
  IP between the two. Fetches now also validate the IP **at connect time** (for
  the initial request and every redirect), so the address vetted is the address
  connected to. Self-hosted, single-user impact was low; closed regardless.

## [1.23.8] - 2026-07-06

### Fixed
- **The month calendars now start the week on Monday**, matching the rest of the
  app. The pop-up date picker and the mini month calendar were drawing their
  grids Sunday-first, out of step with every other week view.

## [1.23.7] - 2026-07-05

### Fixed
- **Historical duplicate recurring instances self-heal too.** The duplicate-heal
  from 1.23.5–1.23.6 only swept the current and upcoming weeks; a duplicate a
  past scheduling race had left on an older day is now collapsed as well, on
  every background pass. Only pristine, untouched copies are ever removed — a
  day's only instance, or one you've edited or logged time against, is never
  touched.

## [1.23.6] - 2026-07-05

### Fixed
- **Completed duplicate recurring instances heal, not just open ones.** If a
  scheduling race had left two identical copies on a day you later completed, both
  survived and double-counted the day in your history and insights. Pristine
  duplicates now collapse to one whether they're open or done, while a completed
  instance is never dropped in favour of a merely-planned one.

## [1.23.5] - 2026-07-05

### Fixed
- **Duplicate recurring tasks no longer ride across the week boundary.** A daily
  recurring task could occasionally get two copies on a future day that then
  persisted into the new week. The duplicate-heal now runs on every day the app
  materialises ahead of time, so stray copies are removed before you ever reach
  them — safely, only ever removing an untouched duplicate.

## [1.23.4] - 2026-07-02

### Fixed
- **The "Undo" toast is reachable on Android.** After deleting a task, the Undo
  toast sat behind the bottom tab bar and the phone's gesture-navigation zone, so
  the swipe-up gesture landed on it instead. Undo and drop-error toasts now sit
  above the tab bar and safe-area inset.

## [1.23.3] - 2026-07-01

### Fixed
- **AI Import writes tidy sub-task titles.** Imported steps now get a short,
  clean title with the full instruction kept in the step's detail, instead of a
  long title that truncated mid-word.

## [1.23.2] - 2026-06-30

### Fixed
- **Deleting a task now removes its sub-tasks** instead of leaving them behind on
  the board as orphaned tasks.

### Changed
- **AI Import splits each step into a short title plus a detail**, so imported
  sub-tasks read cleanly with the full instruction in the description.
- **Deleting a list uses the Sempa-styled confirmation dialog** rather than the
  browser's plain pop-up.

## [1.23.1] - 2026-06-30

### Added
- **AI Import is reachable on mobile** from the "More" menu's quick row, not just
  via the keyboard shortcut or the Lists-page button.

## [1.23.0] - 2026-06-30

### Added
- **Command palette (`Cmd/Ctrl+K`).** A keyboard-first launcher for jumping
  around Sempa and running actions — including "Import with AI" — with a search
  fallback so any query has a home.
- **Source links are a first-class part of a task.** A task created from a URL
  (including via AI Import) now carries the original link as its own field,
  rather than tucked into the notes.

## [1.22.0] - 2026-06-30

### Added
- **AI Import — turn a URL or pasted text into a task.** Point Sempa at a recipe
  or article, or paste in some text, and the local model extracts a task with
  ordered steps (as sub-tasks) plus a companion checklist of items (ingredients,
  supplies) — all in an editable preview before anything is saved. Recipes with
  structured data are read directly, without the model. Reachable from the Lists
  page and `Ctrl/⌘+Shift+I`, each entry point toggleable in Settings, and, like
  every AI feature, it stays entirely on your server and is off until you turn it
  on.

### Fixed
- **A deleted task no longer reappears on Android.** A delete made offline could
  be resurrected by a stale server copy on the next sync; deletes are now guarded
  by durable local tombstones, and a single failed change can no longer wedge the
  sync queue behind it.
- **Archived lists are reachable again** — the "Show archived" toggle now always
  appears on the Lists page.

## [1.21.3] - 2026-06-28

### Fixed
- **Android reminders now raise a system notification, not just an in-app
  banner.** When a reminder came due while the app was open (or its scheduled
  OS alarm was missing), only the in-app banner showed — silent and easy to miss
  if you weren't looking at the screen. The in-app reminder poll now also posts a
  real OS notification (with sound) on Android, reusing the task's notification id
  so it collapses with a scheduled alarm rather than duplicating it. This mirrors
  the native-notification backup desktop already had.

## [1.21.2] - 2026-06-28

### Fixed
- **Android reminders fire again after an app update.** Updating the app makes
  Android silently cancel every on-device alarm we'd scheduled, but the local
  bookkeeping still believed those reminders were armed — so they were never
  re-scheduled and quietly stopped firing. The app now re-arms every upcoming
  reminder whenever it detects it's running a new version.

## [1.21.1] - 2026-06-26

### Fixed
- **Reconnecting Google Drive on Android returns you to the app**, not the web
  app. The consent flow now bounces back through a `com.clevercode.sempa://`
  deep link (the same path Google sign-in uses) so the Custom Tab closes and the
  backup page re-checks status automatically.
- **Appearance toggles use the Sempa-styled switch** instead of the raw OS
  checkbox (Use system UI font, Match system accent, Use system title bar), and
  the system-font description is now device-neutral ("your device's font")
  instead of always saying "desktop".

### Changed
- **Clearer guidance on the 7-day Google token expiry.** The "backups are
  failing" banner and the README now explain that an OAuth app left in "Testing"
  expires refresh tokens every 7 days, and link to the step to publish it to
  Production — the permanent fix. The README also lists the Drive backup
  redirect URI that must be authorised.

### Added
- **Links to the full backup guide** (`sempa.ca/docs.html#backup`) from the
  Backup & Restore page header and the Google Drive destination, covering setup
  and reconnecting.

## [1.21.0] - 2026-06-25

### Fixed
- **Recurring tasks no longer disappear in the evening.** The server computed
  "today" from its UTC clock, so the daily rollover ran at the wrong moment
  (e.g. 8pm US-Eastern) and deleted that day's still-pending recurring task.
  Sempa now uses a configured home timezone for every day boundary.

### Added
- **Timezone support.** Set your home timezone during install (auto-detected) or
  any time in **Settings → Notifications → Timezone**. It governs when the day
  rolls over for recurring tasks, the daily board, and the morning digest.
- **Travel-aware.** Your task times float — an 8am task stays 8am wherever you
  are — and the day boundary follows your device automatically. When you land in
  a new timezone, Sempa offers to make it your home or keep it just for the trip
  (and reverts on its own when you get back).

## [1.20.0] - 2026-06-22

### Added
- **Swipe a task left to push it to tomorrow** (mobile), alongside the existing
  swipe-right-to-complete. A quick gesture to clear today without opening the task.

## [1.19.0] - 2026-06-22

### Added
- **Quick actions on the Android app icon.** Long-press Sempa on your home screen
  for shortcuts straight to **New task**, **Plan today**, and **Daily shutdown** —
  no need to open the app and navigate first.

## [1.18.0] - 2026-06-22

### Added
- **Share to Sempa (Android).** Share a link or text from any app — browser, email,
  anything — and pick Sempa: it opens a new task prefilled with what you shared (a
  page's title becomes the task, its URL drops into the notes as a link). Capture
  without leaving the app you're in.

## [1.17.0] - 2026-06-22

### Added
- **Share weekly objectives with your household.** Objectives now have the same
  Private/Shared control as tasks and lists (multi-user installs only): right-click
  an objective → "Share with household" / "Make private". Shared objectives show a
  small people icon. Completes the multi-user sharing model.

## [1.16.1] - 2026-06-22

### Fixed
- **Focus widget resting face.** The face's lines were too thick and the eyes/smile
  merged into one blob; the stroke is lighter now and the eyes and smile are spaced
  apart so it reads as a calm face.

## [1.16.0] - 2026-06-21

### Added
- **Theme-matched app icon (Android, opt-in).** When you switch theme, Sempa asks
  if you'd like to match the home-screen app icon too. Say yes and the launcher icon
  swaps to an accent-coloured variant (Terracotta, Forest, Plum, Slate, OLED, Ocean).
  It's always your choice — nothing changes the icon silently — because Android
  briefly refreshes the launcher icon when it switches.

## [1.15.0] - 2026-06-21

### Added
- **Widgets now follow your theme.** All home-screen widgets pick up the active
  theme's colours — accent preset (Terracotta, Forest, Plum, Slate, OLED, Ocean)
  and light/dark — and update when you change it.
- **Calm resting state for the focus widget.** When there are no tasks, the focus
  widget shows a friendly resting face with "All clear · Tap to plan today", so it
  looks good on your home screen all the time.

## [1.14.4] - 2026-06-21

### Fixed
- **App no longer crashes when finishing/discarding a focus session** (which left
  the "How long did you work?" sheet stuck on every launch). The focus service was
  started with `startForegroundService()` but stopped without `startForeground()`,
  violating Android's contract; it now promotes to the foreground for an instant
  before tearing down, so Done/Discard/Stop are safe and the stuck sheet clears.

### Changed
- **Focus widget rebuilt for a proper, resizable timer.** It's now a native widget
  (not Glance) so it shows a real ticking countdown with the phase, task, and
  Pause/Resume + Done controls — and it works from a small tile up to a large one.
  Idle, it lists today's tasks to start. (Remove and re-add the widget after
  updating.)

## [1.14.3] - 2026-06-21

### Fixed
- **Starting a task from the home-screen widget no longer pops "How long did you
  work on that?".** A leftover, unconfirmed prior session could ambush a fresh
  start; the widget start now supersedes it, ignores any stale notification action,
  and begins cleanly. Also made the timer's single-owner coordination
  desktop-only, so on Android the start always takes effect immediately.
- **Widget picker previews.** Replaced the oversized app-icon previews with proper
  per-widget mock previews (Focus timer, Today's tasks, Weekly overview, Progress)
  so each widget is recognisable before you add it.

## [1.14.2] - 2026-06-21

### Changed
- **The Android focus widget now shows a live, ticking countdown.** Instead of a
  static "X min left", the widget mirrors the running app timer with a real mm:ss
  countdown (a native chronometer that ticks on its own — no battery cost), kept in
  sync with start/pause/resume. It keeps ticking with the app closed.

## [1.14.1] - 2026-06-21

### Fixed
- **Home-screen widget picker now names each widget.** All four widgets showed as
  "sempa" with a blank white preview, so you couldn't tell which was the focus
  timer. They now have distinct labels — "Sempa · Focus timer", "Sempa · Today's
  tasks", "Sempa · Weekly overview", "Sempa · Progress" — and show the app icon as
  a preview instead of a white square.

## [1.14.0] - 2026-06-21

### Added
- **Android home-screen focus widget.** Add the Sempa focus widget to your home
  screen to run the Pomodoro timer without opening the app: when a session is
  active it shows the phase, task, and minutes left with Pause/Resume and Done
  controls; when idle it lists today's tasks so you can tap one to start focusing
  (the app opens briefly to begin, and time is logged as usual on finish). The
  widget mirrors the native focus service, so it keeps working while the app is
  closed.

## [1.13.0] - 2026-06-21

### Added
- **Floating focus-timer widget on the desktop.** Pop the Pomodoro timer out into
  its own compact, always-on-top window that stays above your other apps — start a
  task from today's list, pause/resume, and log time without the main window in
  focus. Open it from the tray ("Focus timer") or the pop-out button on the in-app
  timer. Under the hood the timer now coordinates across windows (a single owner
  drives the clock) so the main window and the widget never double-count.
  _(The Android home-screen widget is coming in a follow-up.)_

## [1.12.4] - 2026-06-21

### Fixed
- **Android/desktop sync no longer gets stuck at "1 to sync".** A task or weekly
  objective created offline logged its `shared` flag as a SQLite integer (`0`/`1`),
  but the server expects a JSON boolean and rejected the push — wedging the whole
  outbox so nothing synced afterwards. The sync engine now sends `shared` as a
  proper boolean, which also clears any mutation already stuck from this. (A
  follow-on to the 1.12.3 sharing fix.)

## [1.12.3] - 2026-06-21

### Fixed
- **Sharing now works on the desktop and Android apps.** The Private/Shared
  toggle wrote a `shared` column that the on-device database didn't have, so it
  errored on tasks and silently did nothing on lists. The column is now mirrored
  through the local schema, the on-open reconcile, the desktop migration, sync,
  and the local API — so the toggle works offline-first and syncs both ways.
  (The web app was unaffected.)

## [1.12.2] - 2026-06-21

### Changed
- **Sharing control is now an on-brand toggle.** The list sharing checkbox was a
  default browser checkbox; it's now the same themed Sempa switch used elsewhere,
  and the label is simply **Private / Shared** (was "Share with household").

## [1.12.1] - 2026-06-20

### Added
- **Invite members with Google — no password stored.** Settings → Account → Users
  now invites people by email as **Google-only accounts**: they sign in with
  Google and Sempa never holds a credential for them. A password account is still
  available behind a toggle if you want one.

### Security
- **Google sign-in is now closed by default.** A Google account can sign in only
  if it was invited, is on the env allow-list, or is the very first account on a
  fresh server. Previously an *empty* allow-list let any Google account create
  itself — that fall-open is fixed.

## [1.12.0] - 2026-06-20

### Added
- **Multi-user: private by default, share what you choose.** Every task, list,
  weekly objective, plan, journal entry and pomodoro session is now scoped to its
  owner — others on the same Sempa never see your data unless you share it. A
  **Private / Shared** toggle on tasks and lists lets the household see and edit
  the things you opt in (sharing a task cascades to its sub-tasks; sharing a list
  to its items). Daily plans, journals, insights and pomodoro stats stay strictly
  personal. The sharing controls only appear once a second account exists.
- Un-sharing immediately removes an item from everyone else (the owner keeps it).

### Changed
- All reads, search, realtime sync and the offline `/sync/changes` pull are
  scoped per user, so each account only ever receives its own + shared data.

### Notes
- Your existing data was assigned to your account in v1.11.2, so nothing changes
  for you — you still see everything you had. A new household member starts with a
  clean, private space and sees only what you share.
- Offline display of shared-state and a Shared toggle for weekly objectives are
  planned follow-ups (the backend already supports objective sharing).

## [1.11.2] - 2026-06-20

### Changed
- **Multi-user: data-ownership foundation (internal).** Every user-owned entity
  (tasks, lists, list items, weekly objectives, daily plans, week reviews,
  pomodoro sessions) now carries an `owner_id`, and a one-time startup backfill
  assigns all your existing data to your account. Behaviour is unchanged — data is
  still shared across accounts — but this is the groundwork for per-user privacy,
  landing next.

## [1.11.1] - 2026-06-20

### Fixed
- **"Users & password" is now under Settings → Account**, where account and
  credential management belongs — it was previously buried under the Tasks
  settings section and hard to find.

## [1.11.0] - 2026-06-20

### Added
- **Multi-user accounts — foundation.** Real per-user identities with credential
  management at **Settings → Users & password**: an admin can add people
  (email + password), reset passwords, and grant admin; everyone can change their
  own password. Google sign-in now creates a user record (the first sign-in — or
  your env login — becomes admin), and password users don't need the email
  allow-list. Your existing env `SEMPA_USERNAME`/`SEMPA_PASSWORD` login keeps
  working as a bootstrap admin, so you can't be locked out.
- **Security hardening:** bcrypt password storage, login rate-limiting,
  constant-time credential checks with timing-uniform "unknown user" handling,
  and admin-gated user management.

### Note
- This is the **identity** layer only. Per-user data ownership and **shared
  lists/tasks/objectives** come next — until then, all data is still shared across
  accounts (anyone who logs in sees everything). After deploying, log out and back
  in once so your session picks up your new user identity.

## [1.10.0] - 2026-06-20

### Added
- **Android focus-timer notification.** While a focus session runs, an ongoing
  notification shows the task and a **live countdown** — and it keeps ticking on
  the lock screen and in the shade even when the app is fully closed (a foreground
  service using Android's native notification chronometer, so the timer never
  freezes). **Pause** and **Done** buttons control it from the shade; the in-app
  timer stays the source of truth and reconciles taps made while the app was shut.

## [1.9.2] - 2026-06-20

### Fixed
- **Adding list items keeps the keyboard up.** Tapping Add (or hitting return) no
  longer dismisses the keyboard — the input stays focused so you can rattle off
  items one after another. Same for creating lists.

## [1.9.1] - 2026-06-20

### Added
- **Lists now work offline.** Lists and their items are local-first like tasks —
  created, edited, reordered, and checked off with no server or internet, syncing
  when you're back online. (Wired `lists`/`list_items` through the local schema,
  Tauri migration, local API, and the sync engine's pull/push/tombstone paths.)
- **Lists in the bottom tab bar** on mobile, for one-tap access (no more digging
  through “More”).

## [1.9.0] - 2026-06-20

### Added
- **Lists.** A new **Lists** view for standalone, undated checklists (e.g. an
  ongoing groceries list). Add items, **drag to reorder**, and check items off
  (they grey out / strike through in place). Lists persist independently and can
  be **linked to a task** from the task editor's new "Lists" section — attach an
  existing list or create one for the task. **Organize with AI** groups a list's
  items into natural categories; **Export Markdown** downloads it (name as the
  title, items as bullets). Lists can be archived/unarchived, with an optional
  per-list "archive when its task is completed" cleanup. *(Currently requires a
  reachable server; full offline sync is a planned follow-up.)*
- **Self-heal for stranded recurring duplicates.** After each sync, local-first
  clients reconcile their recurring instances against the server's authoritative
  set and drop orphans the server no longer has (the lingering phantom duplicate).
  Safe by construction: only ever touches server-generated instances (never
  offline-created items), aborts on any fetch failure, reconciles only per-(origin,
  date) buckets the server reports, and never deletes an edit pending upload.

### Changed
- **Smarter tag suggestions.** "Suggest tags" now auto-adds an existing tag only
  when it clearly applies (its word is in the title/notes, or it's the detected
  activity), and offers everything else — uncertain existing tags, the activity
  itself, and new ideas — as tap-to-add chips. All tag matching is now
  case-insensitive/canonical, so "personal" + "Personal" can't both appear, and
  irrelevant guesses are no longer auto-applied.

## [1.8.1] - 2026-06-20

### Fixed
- **Phantom duplicate recurring tasks on phones/offline.** Recurrence cleanup
  deleted instances with raw SQL that bypassed the sync layer, so local-first
  devices were never told to drop them — leaving a stale copy alongside the
  freshly-generated one. All recurrence deletes now record sync tombstones so
  every device converges to one instance per day. (A duplicate that was stranded
  on a device *before* this fix needs deleting once in the app — it'll stay gone.)

## [1.8.0] - 2026-06-20

### Added
- **Edit recurring tasks.** Settings → Recurring Tasks now has an edit button on
  each template that opens the full task editor — change the title, notes, tags,
  time estimate, *and the schedule* (e.g. daily → weekdays). Edits propagate to
  upcoming occurrences while anything you've already customised or worked on is
  left untouched. Recurring instances also now inherit the template's time
  estimate, so they feed capacity and the time profile.

## [1.7.0] - 2026-06-20

### Added
- **Time insights screen.** A new **Insights** view (in the nav, and linked from
  Settings → Time tracking) shows your planned-vs-actual profile: a plain-language
  calibration headline ("1.8× longer than you plan"), planned-vs-actual totals,
  multipliers **by activity** and **by tag**, and a recent-tasks list with the
  over/under on each. Shows a friendly "still learning" state until there's data.

## [1.6.0] - 2026-06-20

### Added
- **Realistic day capacity.** The capacity check now judges a day by *realistic*
  time — your estimates × how long that kind of work actually takes you — so a
  day of optimistic guesses still trips the limit ("Realistically ~7h — over your
  6h"). With no history yet it matches your estimates. Toggle in Settings → Time
  tracking.
- **Smarter tag suggestions.** "Suggest tags" now proposes a few concise **new**
  tags when your existing ones don't fit, instead of only ever reusing the
  current set.

### Fixed
- **Duplicate recurring tasks.** Once a recurring instance was customised (or
  carried forward from a missed day), the generator created a second, pristine
  copy for the same day. Recurring tasks are now strictly one-per-day, with a
  self-healing pass that removes existing duplicates (keeping the one you edited).
- **First-run walkthrough re-opening on every launch.** A start-up race let it
  read its "already seen" flag before settings finished loading; it now waits.

## [1.5.0] - 2026-06-20

### Added
- **Day capacity indicator.** Set a realistic hours-per-day limit and Sempa
  subtly flags overload: setting a task's time that pushes a day past its limit
  shows a quiet line under the estimate (“That puts this day at 7h — over your
  6h”), and each day's planned total warms when it's over. No pop-ups — just a
  nudge to plan a day you can finish. Toggle and set the limit in
  Settings → Time tracking.

## [1.4.0] - 2026-06-20

### Added
- **Capture time on every completion.** Finish a task without the focus timer and
  Sempa pops a quick "How long did that take?" prompt — one-tap chips or a custom
  value — so even the small tasks you'd forget to track still build your
  planned-vs-actual profile. It's smart about it: skips trivially-quick tasks,
  backs off during a burst of completions, and pauses after repeated skips so it
  never nags. Never double-asks when the focus timer already logged the time.
- **Auto-detected activity types.** Tasks are classified into activities (Email,
  Meeting, Deep work, Admin, Errand…) from their title, each with a sensible
  default time that pre-fills the prompt instantly. When the local AI is on, it
  refines the suggestion from your own history in the background.
- **Time-tracking settings** (Settings → Time tracking) — toggle the completion
  prompt, skip-quick-tasks, edit the default time for each activity, set focus
  timer durations, and replay the intro.
- **First-run walkthrough** — a short, dismissible intro to the time-tracking
  features, re-watchable anytime from the settings above.

## [1.3.1] - 2026-06-19

### Fixed
- **Focus widget: "time spent" now counts up live.** The elapsed readout was
  static while the countdown moved; it now ticks second-by-second so you can see
  time accruing against your estimate.
- **Finishing from the widget now completes the task.** Marking a task done via
  the focus widget logged the time but left the task looking open in the day view
  (so you'd complete it twice); the completed status is now reflected immediately.

## [1.3.0] - 2026-06-19

### Added
- **Focus timer & time tracking, rebuilt for time-blindness.** A persistent
  Pomodoro widget now follows you across the whole app, showing the task, the
  countdown, and how far you're running **past your estimate** so overruns are
  visible in the moment. It measures real elapsed time (and survives reloads and
  navigation) rather than assuming a fixed block.
- **Confirm-and-adjust logging.** When you finish or stop a session, Sempa shows
  the measured time and asks you to confirm or adjust it (including “didn't really
  work on it”) — so the time logged against a task is honest, even if you walked
  away mid-timer.
- **Planned-vs-actual profile.** As you log confirmed times, Sempa learns how your
  estimates compare to reality — overall and per tag — and **nudges** your future
  estimates toward realistic numbers. **Plan my day** is calibrated by the same
  history so the schedule isn't over-optimistic.
- **AI time prediction (local).** An **Estimate with AI** action predicts how long
  a task will take. It works from day one with a clearly-labelled general estimate
  and a “learning your timing” indicator, then becomes **personalized** — grounded
  in your own similar past tasks — once you've logged a few sessions.
- **Reminder → one-tap Focus.** A task reminder's primary action now starts a focus
  session pre-loaded with the task and its planned duration.

## [1.2.0] - 2026-06-19

### Added
- **Sempa for Linux** — a native desktop app (Tauri/WebKitGTK) shipping as
  `.AppImage`, `.deb`, `.rpm` (x86_64 + aarch64) and an AUR `sempa-bin` package,
  with Flatpak/Flathub on the way. App id `ca.sempa.Sempa`, the `sempa://` URL
  scheme, and launcher actions (New task / Plan day / Shutdown ritual).
- **Native Linux feel** — follows the system light/dark scheme (live) and accent,
  mirrors your window-button layout in the in-brand titlebar (with a "Use system
  title bar" option), self-hosted brand fonts (offline, no CDN), reduced-motion
  and high-contrast support, and a responsive icon rail + ultrawide **cockpit mode**.
- **Linux surfaces** — tray (`StatusNotifierItem`), a global **Quick-Add** window
  (`Ctrl/Cmd+Shift+Space`), and a **Launch at login** toggle.
- **The Sempa Dock** — a Raspberry Pi touch appliance (kiosk image scaffold) that
  boots straight into today on the day thread, with an on-screen keyboard and an
  ambient idle face.
- **Device pairing** — pair a Dock (or any device) with a short code approved from
  a signed-in app; it gets a scoped, revocable token and never holds your password.

### Security
- Desktop bearer token now lives in the OS **Secret Service keyring** instead of
  plaintext; tightened the desktop CSP (`font-src 'self'`); least-privilege
  Flatpak (no `--filesystem=home`, portal-brokered).
- Patched a transitive `undici` advisory (dev/test tooling only).

## [1.0.150] - 2026-06-17

### Changed
- **The daily quote no longer makes the top of the day/home views taller.** On
  mobile it greets you under the header and then smoothly eases out of the way;
  on desktop it sits beside the header (no extra row) and collapses out of sight
  when the window is too narrow to spare the room.

### Added
- **Reorder tasks within a day on mobile.** Long-press a task card to pick it up,
  then drag it into the order you want — the list reshuffles under your finger
  and the new priority order is saved.

### Fixed
- **Same-day drag-to-reorder now reliably sticks.** Dropping a card in a new spot
  renormalises the day's ordering, so reordering works even when several tasks
  shared the same stored position (previously the move could silently do nothing).
- **The task editor is far less twitchy on Android.** Scrolling a menu or list
  inside the editor, or a small flick near the top, no longer tears the whole
  sheet away — a dismiss now needs a deliberate pull on the body (or the handle),
  and gestures that begin inside a nested scrollable are left to scroll.

## [1.0.149] - 2026-06-17

### Security
- **The server container now runs as a non-root user** (uid 10001) — resolves
  the last Trivy/Scorecard hardening item (DS-0002). Fresh installs work out of
  the box (the data volume inherits the right ownership); existing installs are
  re-owned automatically by `install.sh` / `deploy/update.sh`, with a documented
  one-liner for manual stacks.

### Changed
- **`install.sh` can now pull the prebuilt GHCR image** instead of building from
  source (option 2 → `docker compose pull sempa`), and `docker-compose.yml`
  carries the `ghcr.io/moorew/sempa` image tag for that path.
- README documents pulling the image, the non-root upgrade note, and verifying
  signed downloads with cosign.

## [1.0.148] - 2026-06-17

### Fixed
- **Release signing is now resilient.** The cosign signing step retries up to 3×
  to ride out transient Sigstore/Fulcio OIDC hiccups (one such hiccup failed the
  1.0.147 signing). This is the version that actually ships cosign-signed
  installers + the GHCR image.

## [1.0.147] - 2026-06-17

### Fixed
- **Release tooling** so the 1.0.146 signing/GHCR work actually ships: pin
  **cosign to v2** (v4 deprecated the `--output-signature`/`--output-certificate`
  flags, which broke the 1.0.146 signing step), and have the tagger dispatch the
  new **publish-image** workflow (bot-created tags don't trigger tag workflows on
  their own). Signed releases + the GHCR image land from this version.

## [1.0.146] - 2026-06-17

### Security
- **Signed releases.** Desktop and Android release artifacts are now signed with
  **cosign** (keyless / Sigstore — no private keys to manage). Each download ships
  with a `.cosign.sig` + `.cosign.pem`; verify with `cosign verify-blob` (see the
  README → *Verifying release downloads*). Satisfies OpenSSF Scorecard
  Signed-Releases.
- **Prebuilt images on GHCR.** Each release now publishes a multi-arch
  (amd64/arm64) server image to `ghcr.io/moorew/sempa`, so you can pull instead of
  building from source. `install.sh` still builds from source by default.
- **Digest-pinned Docker base images** (reproducible builds; Scorecard
  Pinned-Dependencies).
- Documented the remaining OpenSSF Scorecard posture (single-maintainer and
  Tauri-Linux-build-graph items) in `SECURITY.md`.

## [1.0.145] - 2026-06-17

### Security
- **Triaged the GitHub code-scanning backlog to zero open items** — fixed the
  genuinely actionable findings and documented the rest (with rationale) in
  [SECURITY.md](SECURITY.md):
  - The session **logout** cookie now carries `HttpOnly` / `Secure` / `SameSite`,
    matching the active session cookie.
  - **Pinned the Docker base image** (no longer `:latest`) and added a container
    **health check**.
  - **Least-privilege CI**: release workflows are now read-only by default, with
    write scopes granted per-job.
  - Removed a **stray committed build binary** (`backend/server`) and ignored it;
    added a **Dependabot cooldown** to slow supply-chain churn.
  - Documented the accepted/mitigated findings — link-preview & webhook SSRF
    (owner-configured / IP-validated), the Linux-only `glib` advisory,
    container-as-root (deferred), and the single-maintainer Scorecard signals.

## [1.0.144] - 2026-06-17

### Security
- **Dynamic analysis in CI.** Go tests now run under the race detector, and the
  parsers that handle untrusted external input (iCal feeds, imported emails,
  recurrence rules, and local-model output) are fuzzed with Go's native fuzzing —
  a smoke run on every push/PR and a longer weekly sweep.

### Fixed
- **Link-preview parser could crash on certain malformed pages.** Fuzzing
  surfaced a slice-bounds panic in the unfurl HTML parser when a page's `</head>`
  detection ran over a lowercased copy whose byte length differed from the
  original (e.g. due to characters like `İ`); it now matches case-insensitively on
  the original markup. The crashing input is kept as a regression seed.

## [1.0.143] - 2026-06-17

### Security
- **Hardened the dependency supply chain.** Pinned patched versions of vulnerable
  build-time transitive dependencies (`tar`, `uuid`, `minimatch`, `cookie`) via
  npm `overrides` — these tools (Capacitor asset generation, xcode project
  tooling) never ship in the server, web bundle, or apps. Documented the
  dependency- and vulnerability-remediation process in `SECURITY.md`, including
  the one reviewed/accepted finding (`glib`, a Linux-only Tauri build-graph
  dependency that isn't in any shipped artifact).

### Internal
- **CI now runs the full test suite** (Go tests, frontend type-check, Vitest, and
  the UX invariant scripts) on every push and pull request to `main`.
- **GitHub Release notes are now drawn from this CHANGELOG** rather than an
  auto-generated commit list.
- Documentation now links to the full docs at [sempa.ca/docs.html](https://sempa.ca/docs.html).

## [1.0.142] - 2026-06-17

### Added
- **A calm celebration language.** Completing a task now blooms a small, warm
  flourish from the card (bloom + rising embers + a ripple). When you finish the
  last task of a day, that escalates to a quiet "day complete" moment with a
  light sweep across the day's progress bar; finishing the last weekly objective
  draws the cradle mark in a full-screen moment. Everything is on-brand, gated by
  reduced-motion, and silent by default — an optional soft chime lives under
  Settings → Appearance → Celebration sound.

### Changed
- **The daily encouragement is now a single quiet line** under the day/week
  header — it fades in, then settles back so it's present but recedes. It no
  longer flashes unreadably on the splash screen.
- **The task detail is now a roomier centered modal on desktop** (and a bottom
  sheet on mobile) instead of the cramped right-hand drawer. Long notes clamp to
  four lines with a "Show more", and a forwarded email shows as a tidy reader
  card with "Read full message" / "Open in mail" so a pasted thread can't run on.
- **Navigation feels more natural** — pages rise in gently, the day view's right
  panel crossfades between tabs, and the task modal scales/rises in and reverses
  out. All motion respects reduced-motion.

### Fixed
- **Local-AI JSON parsing** tolerates braces inside string values (e.g. a task
  title like `fix render() {}`) instead of truncating the model's response.

## [1.0.141] - 2026-06-17

### Changed
- **Sharper local-AI assists.** Reworked the prompts behind quick-add, task
  summaries, tag suggestions, breakdown, day planning, weekly review, reflection
  questions, tidy-notes, and email task-title cleanup so the small local model
  keeps specific names/projects, stops over-tagging, and respects length limits.
  Email titles now get a short body snippet for context, and the model runs at a
  lower temperature with a bounded token budget for faster, steadier output.

## [1.0.140] - 2026-06-16

### Changed
- **Settings is no longer one long scroll on desktop.** It now shows one section
  at a time (Account · Integrations · Tasks · Appearance · About), selected from
  the sub-nav — matching how mobile settings already worked. The active section is
  reflected in the URL (`?section=…`) so sections are linkable.

## [1.0.139] - 2026-06-16

### Changed
- **Daily encouragement is now much more subtle.** Instead of a fixed line on the
  day view, the quote appears with the logo animation when you open Sempa and
  flashes briefly when you complete a task, then fades. (Still toggleable/editable
  in Settings → Accounts.)

## [1.0.138] - 2026-06-16

### Fixed
- **Some Fastmail calendars were missing** (e.g. a shared "Family" calendar). The
  schedule only listed calendars that had an event on the day in view, and events
  were de-duplicated globally by UID across calendars — so a shared calendar whose
  events also live on another calendar could be zeroed out and vanish. Now **all
  discovered calendars are listed** (so you can show/hide and recolour every one,
  even with no events that day), and de-dup is per-calendar so shared calendars
  keep their events.

### Added
- Documentation: today's changes captured in this changelog, the README User
  Guide (schedule, tags export, objectives, calendars, Jira, daily encouragement),
  and a new `docs/JIRA.md`.

## [1.0.137] - 2026-06-16

### Added
- **Daily encouragement.** A quiet, rotating quote appears on the day view (stable
  through the day) to add a little personality. Subtle by design; turn it off or
  edit the list (add/remove/reset) in Settings → Accounts.

## [1.0.136] - 2026-06-16

### Added
- **Jira filters are now multi-select.** Pick any number of values per facet —
  e.g. Priority ∈ {P1, P2}, Status ∈ {To Do, Backlog} (OR within a facet, AND
  across facets) — as toggleable chips.
- **Your default Jira view.** The filters and scope you choose are saved and
  restored automatically, so your configured view is your default. "Reset to
  default view" returns to the built-in defaults.
- **Undo delete.** Deleting a task shows an Undo toast (recreates non-Jira
  tasks; Jira tasks return via re-sync — see below).
- **`docs/JIRA.md`** documents the Jira integration end to end.

### Fixed
- **Deleting a Jira task no longer loses it.** A deleted Jira-linked task now
  re-imports (an immediate re-sync on delete, plus Jira is now on the background
  poller), so it returns to the Jira panel instead of vanishing until a manual
  sync.

## [1.0.135] - 2026-06-16

### Added
- **Richer Jira tasks.** The issue description is copied into the task notes on
  import (offline-readable; existing tasks backfilled when their notes are empty,
  without overwriting edits).
- **Manage Jira from the task.** The task editor shows a live Jira section —
  current status, type, priority, assignee, labels, an "Open in Jira" link, and
  the issue's real workflow transitions as buttons, so you can change status
  without leaving Sempa.

## [1.0.134] - 2026-06-16

### Fixed
- **Email → task showed "task not found".** The task was created then immediately
  updated to the dropped day in a second call that raced the new row. Email-to-task
  now creates the task on the dropped day in a single request — no error, correct day.

## [1.0.133] - 2026-06-16

### Fixed
- **Reordering tasks within a day** did nothing (the drop index was computed
  against a differently-sorted list); it now reorders correctly.
- **Dragging a Jira issue onto a day** now lands it even when the issue isn't yet
  in the loaded board (it's fetched on drop).
- **Failed drops are visible.** Email/Jira/move failures now show a toast instead
  of being silently swallowed.

## [1.0.132] - 2026-06-16

### Fixed
- **Critical: opening a task froze the app.** An internal effect looped
  (`effect_update_depth_exceeded`), wedging clicks, typing (the Add button stayed
  greyed) and drag-drop on web and desktop. Fixed.
- **Duplicate link previews.** A pasted link showed two preview cards in the task
  view; now one.

## [1.0.131] - 2026-06-16

### Fixed
- **Update prompt could open the GitHub page mid-build.** The in-app update
  notice is now held back until the platform's installer asset is actually
  published, and re-checks shortly after so it appears soon after the build lands.

## [1.0.130] - 2026-06-16

### Added
- **Proper right-click menus (desktop).** Right-click a task (Edit · Complete ·
  Focus · Delete), a weekly objective, or empty board space (New task · Go to
  today · Search). The generic webview menu is suppressed on desktop (text fields
  keep native copy/paste).

## [1.0.129] - 2026-06-16

### Fixed
- **Sync badge covered the Save button.** The floating online/offline indicator
  now hides while the task editor is open, on mobile and Windows.

## [1.0.128] - 2026-06-16

### Added
- **Recolour any calendar.** The schedule's Calendars panel now has a colour dot
  per calendar — including each Fastmail sub-calendar — tap to change its hue.

## [1.0.127] - 2026-06-16

### Changed
- **Calendars get distinct colours.** Each calendar is assigned its own brand hue
  (no more two calendars sharing a colour), and event blocks show the source
  calendar name so feeds stay distinguishable.
- **Bigger weekly-goal cards** in the day sidebar — each objective is a bordered
  card with a mini progress bar, easier to read and to drag.

## [1.0.126] - 2026-06-16

### Added
- **Schedule ↔ task sync.** Dropping a task on the calendar moves it into that
  day, snaps the block to the task's planned time (estimate, default 30 min), and
  resizing the block updates the planned time. Edits in the list reflect live on
  the calendar.
- **Tagged task export.** On the Search page, export the filtered task list as CSV
  or clean Markdown.
- **Drag an objective onto a day** to create a linked task; completing an
  objective's linked task(s) auto-completes the objective.

### Fixed
- **Android update download.** The updater now offers the Android APK on Android
  (it previously always handed back the Windows installer).
- **Objective Markdown export** is now a clean single-H1 bulleted list (no bold or
  subheadings).

## [1.0.125] - 2026-06-15

### Added
- **Drag to reorder weekly objectives.** Grab the handle on any objective on the
  Week page and drop it to change the order — it persists and syncs, just like
  reordering tasks. Works on desktop and the web app.

## [1.0.124] - 2026-06-15

### Fixed
- **Windows: grey box around reminder popups.** The floating reminder window was
  transparent, so Windows painted its backing grey wherever the cards didn't —
  showing as a grey box around the whole stack. The window is now opaque and
  painted edge-to-edge as a single dark panel (reminders are rows separated by
  hairlines, not separate floating cards), so there's no bare window area for the
  grey to show. Win11 still rounds the corners.

### Changed
- **In-app reminder & routine banners are far more compact.** Each reminder is now
  a single tidy row (icon + title + Open/Done/Snooze) instead of a tall two-row
  card, the "Plan your week" / "Daily shutdown" prompt is slimmer, and the two no
  longer leave a large gap between them. You still clearly see pending reminders
  without them taking over half the screen.

## [1.0.123] - 2026-06-15

### Fixed
- **AI "Suggest tags" returned nothing.** The prompt included a worked example
  whose tag values (`finance`, `home`, `work`) leaked into small models' answers
  (e.g. `llama3.2:3b` would reply `["work"]` for a Tailscale task). Since those
  aren't your tags, they were filtered out and you saw nothing. The prompt now
  restates *your* allowed tags and forbids inventing any — both `llama3.2:3b` and
  `qwen2.5:1.5b` now pick the right tags. "Suggest" also tells you when no tag
  matches instead of looking like a dead click.
- **AI "Plan my day" gave no visible result.** It reordered your tasks and saved
  the new order, but the Plan screen only showed a task *count*, so the change
  was invisible. It now shows the suggested order as a numbered list, surfaces
  any error, and the button becomes "re-plan" after running.

## [1.0.122] - 2026-06-15

### Fixed
- **AI features that "did nothing" (tidy notes, suggest tags, quick add, etc.).**
  Two causes: (1) the app called Ollama's `/api/generate`, which some models —
  including recent `llama3.2` builds — reject with *"does not support generate"*;
  it now uses `/api/chat`, which works across models. (2) AI failures were
  swallowed silently — the task panel now shows the error instead. If a model
  still errors with *"does not support generate/chat"*, re-pull it
  (`ollama pull <model>`) — a stale manifest from an Ollama upgrade can break the
  old copy.
- **Quick-add extraction** is much better: it now reliably resolves relative days
  ("tomorrow", weekday names), durations, and tags (added a worked example + the
  weekday to the prompt).

## [1.0.121] - 2026-06-15

### Fixed
- **Desktop: connecting Google (Drive backup / Gmail) no longer logs you out or
  makes data "disappear".** The consent flow used to navigate the desktop app's
  main window to a remote page, stranding it on the server's web login where the
  local database is (correctly) blocked — surfacing as
  `Command plugin:sql|load not allowed by ACL`. Desktop now opens OAuth in your
  **OS browser** and re-checks status when you return; the local DB is never left.
  (If you hit this: just relaunch the desktop app — your data is safe on the
  server and re-syncs.)
- **AI suggest-tags and quick-add tag parsing.** The allowed-tag list was passed
  to the model in a malformed shape, so tag suggestions came back empty / merged.
  Tags are now passed as a proper list (with an example), and quick-add gets the
  weekday so relative dates ("Thursday") resolve.

### Added
- **AI: Tidy up notes** — a ✦ on the task Notes field reformats messy / pasted
  text into clean paragraphs and bullet lists, preserving all content and URLs.
  Local-only, toggleable in Settings → Integrations → AI.

## [1.0.120] - 2026-06-14

### Added
- **AI assist (local model) across the app — all opt-in per feature** (Settings →
  Integrations → AI → "AI features"; each also requires the model to be reachable):
  - **Natural-language quick add** — the task title field gets a ✦ that parses
    "lunch w/ Sam thu 1pm 30m #personal" into title, date, time, estimate, and tags.
  - **Suggest tags** — ✦ on the task tag editor proposes tags from your existing set.
  - **Break into subtasks** — ✦ on a task creates a few concrete subtasks.
  - **Email/Jira → task summary + estimate** endpoint (shared helper).
  - **Plan my day** — Plan Day suggests an order for today's tasks around your events.
  - **Draft weekly review** — Week Review fills wins / challenges / next-focus from the week.
  - **Reflection prompts** — Shutdown suggests context-aware end-of-day questions.
  - New backend `internal/ai` client + `/api/v1/ai/*` endpoints; everything runs on
    your local Ollama model — nothing leaves the server.

### Changed
- **Mobile sync status is now hidden at rest.** It only appears while
  syncing/pending/offline/errored (bottom-left, above the tab bar) and disappears
  when synced, so it never sits on top of content. Desktop keeps the permanent
  bottom-right cloud.

## [1.0.119] - 2026-06-14

### Fixed
- **Mobile: the floating sync status no longer covers the "+" button.** On mobile the
  sync widget now sits in the bottom-left (above the tab bar); the bottom-right corner
  is left to the task-creation FAB. Desktop is unchanged (bottom-right).

## [1.0.118] - 2026-06-14

### Fixed
- **Backups failing silently with "refresh returned HTTP 400".** When the Google
  Drive refresh token expires or is revoked (Google returns `invalid_grant` — OAuth
  apps still in "Testing" status expire refresh tokens after 7 days), the error is now
  recognised as **re-auth required**. Backup → Google Drive shows a clear amber
  "Google access expired — Reconnect" banner (with a tip to publish the OAuth app so
  tokens stop expiring weekly) instead of reading as "Connected" while every backup
  fails. The token refresh error also now includes Google's actual message.

## [1.0.117] - 2026-06-14

### Added
- **AI model management.** Settings → Integrations → AI now lists every downloaded
  model with its on-disk **size**, lets you pick the active one, **download a new
  model with a live progress bar**, and **remove** a model (with a confirm that it
  must be re-downloaded). Backed by new server endpoints that proxy Ollama
  pull/delete and report progress.
- **Action feedback in AI settings.** Test/Save and model actions now report clearly
  ("Connected · N models", "AI settings saved", "Nothing to save", "Downloaded X",
  "Removed X") instead of silently doing nothing.

### Changed
- **Sync status is now a floating widget** (bottom-right): a permanent compact cloud
  icon (cloud-off when offline) whose label fades in only on hover, while
  syncing/pending/offline/errored, or briefly after a sync — freeing the left rail.
  The sidebar footer (utility icons + account) is correspondingly shorter.
- **Platform-correct keyboard shortcuts.** The Search hint shows `Ctrl+K` on
  Windows/Linux and `⌘K` on macOS, and the shortcut now actually opens Search.

## [1.0.116] - 2026-06-14

### Fixed
- **More theme-aware highlights.** The right-panel docks weren't fully themed: the
  Inbox/Email tab underline, unread dot and "→ Task" button, the Jira issue keys and
  links, the Jira "Medium" priority marker, and the weekly Goals progress bar/dots used
  fixed blue/yellow/amber that ignored the active theme. They now follow `--sempa-accent`
  (and `--sempa-amber` for the Medium-priority marker), matching the rest of the UI.
- **Local AI connection (deploy).** On the default compose, `OLLAMA_BASE_URL` resolved to
  a bridge hostname the host-networked app container couldn't reach. Combined with the
  1.0.115 compose change, the app now talks to Ollama over loopback; existing servers just
  set `OLLAMA_BASE_URL=http://127.0.0.1:11434`.

### Changed
- **Email view restyled.** The full Inbox now renders each message as a themed card (like
  the Reminders view) instead of a flat divider list, with inline "→ Task" / "Archive"
  actions — all using the theme tokens.

## [1.0.115] - 2026-06-14

### Added
- **In-app updates.** A subtle update indicator in the left rail, a brand-controlled
  "update available" toast (Download · What's new · Later), and **Settings → About**
  showing the current version, update channel (Stable/Beta), automatic-checks toggle,
  last-checked time, and a manual "Check for updates". Works on web and desktop by
  polling GitHub Releases — no signing required. The full silent background
  auto-update path (tauri-plugin-updater) is scaffolded and documented in
  `docs/UPDATER.md`; it activates once an updater signing key is added to CI.
- **Local AI is now opt-in at install.** `install.sh` asks whether you want local
  AI for text processing; if yes it starts Ollama, pulls `qwen2.5:1.5b`, prefills
  the in-app AI fields, and verifies the connection. Otherwise Ollama isn't started.
- **Sectioned navigation rail** with a pinned Search pill and a configurable grouping
  (Settings → Appearance: Spaces / Plan·Focus·Review / Flat, with Labels or Dividers).

### Fixed
- **Local AI connection.** Ollama ran on a bridge network the (host-networked) app
  container couldn't resolve (`http://ollama:11434`), so the AI test returned 404 /
  "not reachable". It now runs on the host namespace bound to loopback and the app
  talks to it over `127.0.0.1` — and only runs when you opt in.
- **Theme-aware highlights.** Orange/amber that ignored the active theme now follows
  it: the Pomodoro timer, overdue/focus task badges, backup warnings, the AI status
  dot, and the Schedule calendar swatches (no longer stuck orange in cool themes).
- **Left rail polish.** Footer icons no longer squash (distorting their highlight),
  the sync status no longer collides with the icons, and the account avatar is now a
  proper chip (avatar + email + Sign out) instead of an orphaned button.

## [1.0.114] - 2026-06-14

### Fixed
- **Installer no longer aborts when you enter a custom value.** `install.sh` ran
  under `set -e`, and its `ask_default` helper returned a non-zero status whenever
  you typed anything other than the default (App URL, host port, or username),
  silently exiting the script right after the first prompt. Accepting every
  default happened to work, which hid the bug.
- Made `install.sh` portable to hosts with BusyBox `grep` (e.g. minimal/Alpine
  systems): replaced `grep -oP` for the Docker version and URL port with
  bash-native parsing.
- Hardened the "update existing install" backup step so it can't abort when only
  one of `.env` / `.env.local` is present.

### Changed
- **Clarified Tailscale setup docs.** The README and installer now explain that
  the bundled `ts-sempa` sidecar joins the tailnet as its own dedicated node
  (`sempa.<your-tailnet>.ts.net`) rather than reusing the host machine's name,
  and document the MagicDNS/HTTPS and `tag:container` prerequisites. Removed the
  incorrect manual `tailscale cert` step (Serve provisions the cert automatically).
- Relicensed under AGPL-3.0; added CONTRIBUTING and this changelog.
- Routine dependency updates.

### Added
- Auto-tagging workflow: bumping the version in `frontend/package.json` on `main`
  now cuts the matching `vX.Y.Z` tag and kicks off the release builds.

## [1.0.113] - 2026-06-14

### Fixed
- **Recurring tasks now appear on future days across all platforms.** Recurring
  instances were generated lazily server-side only when a web client requested a
  given week, so offline-first desktop/Android clients (which read the local DB)
  saw a daily task "end" after the current week. A background poller now
  proactively materialises the current week plus the next two weeks.

### Security
- Updated Go toolchain to 1.25.11, fixing reachable standard-library
  vulnerabilities (GO-2026-5037/5038/5039, GO-2026-4986, GO-2026-4971).
- Updated `go-chi/chi` to v5.2.2, fixing GO-2025-3770 (open redirect).
- Added continuous security scanning (CodeQL, govulncheck, Trivy, gitleaks,
  zizmor, OpenSSF Scorecard) and Dependabot; pinned all GitHub Actions to commit
  SHAs.
