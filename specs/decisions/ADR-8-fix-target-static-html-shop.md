# ADR-8 Applying fixes: our own static HTML test shop, git as change log

Status: proposed (2026-12-17), needs agreement of Fässler and Kahraman and the supervisor's OK

**Context.** Extension 1 (`specs/13-fix-apply.md`, outline section 12) asks for one source system to be supported
completely: either our own static HTML test shops or our own WooCommerce test shop. The choice has to be written down
before implementation starts.

**Decision.** We support **static HTML**. Fixes are written into a fifth, resettable test shop **Werkstatt** whose files
are a git working copy on the server. Every fix, failed attempt and undo is a git commit in that repository.

**Why.**
- The static shops and their generator are ours and already tested end to end (T-3); the WooCommerce shop has never been
  set up (M1 open, needs Docker on the dev machines, which nb1 does not have).
- A file has a plain version (its hash), so the conflict check (E1-3b), atomic writes (E1-3c) and undo (E1-5) are simple and
  testable without a database or a running CMS.
- git gives a change log, undo data and restart safety (E1-6c) for free, and keeps them out of our scan storage (ADR-6).
- A separate shop keeps the four existing shops read-only, so fixes never break their `expected.json` and the e2e test.

**Consequences.**
- New writable volume on vps1 (`/srv/fixlab/werkstatt`), served by nginx with `Cache-Control: no-store`; the API container
  mounts it read-write. The other shops stay baked into the image.
- The public demo can be changed by anyone within the write rate limit; it is reset to the tag `seed` nightly and on
  operator request (E1-6f).
- A1 fixes are limited to colours from a `style` attribute or a single-class stylesheet rule; other CSS origins are
  rejected with a reason (E1-1c/d). Real shops use far more complex CSS; that limit is listed under known limits.
- A WooCommerce adapter stays possible behind the same interface (E1-6e, optional).

**Alternatives considered.**
- *WooCommerce test shop via REST API:* closer to real shops, but needs the M1 Docker setup first, object versions are
  weaker (modified date), and theme CSS lives outside the API.
- *Two hosted versions (before/after):* open question from 09.11.; does not prove that our tool changed the source, and
  undo would be just switching hosts.
