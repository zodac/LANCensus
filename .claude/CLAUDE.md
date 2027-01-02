# LANCensus

@../ai-sandbox/rules/CLAUDE.md

A small self-hosted device inventory for a home network: it scans by ARP, groups the MACs of a device, shows uptime, and signs in with OpenID Connect
or a password. Go in `backend/`, SolidJS in `frontend/`, PostgreSQL, one container.

## Specification

`.claude/spec/` is the source of truth. **Before any work, read the files that the task touches**, and only those. Update them when a decision
changes. They hold decisions, reasons and limits, not what the code, its comments and its tests already show: replace text there rather than add to
it. *(Decided)* is settled with the owner: don't change it without asking. **Proposed** can still change.

| File | Read it for |
| ---- | ----------- |
| `core.md` | A new feature or dependency, what is left out on purpose, libraries, size limits, regressions that need a test |
| `scanning.md` | Tables and migrations, the scanner, online, offline and unknown, coverage, uptime |
| `devices.md` | Editing, merging and splitting devices, labels, port scan, Wake-on-LAN, backup and restore |
| `inventory.md` | Homebox, and other inventory tools |
| `notifications.md` | Apprise and its events, what is logged, the update check |
| `interface.md` | The layout, tooltips, colours, fonts, accessibility, and the labels, settings and API pages |
| `device-list.md` | The home page: its table, filters, columns, selection and shortcuts |
| `device-page.md` | A device's page, editing in place, how a randomised MAC is shown |
| `api-security.md` | Routes, the MCP server, sign-in, roles, sessions, headers, the container's hardening, accepted risks |
| `settings.md` | Environment variables (the README lists them all) |
| `release.md` | The gate, workflows, versions, screenshots, licences |

## Always

- Minimal: every feature and dependency needs a reason. No config file, and nothing that needs internet access.
- What is saved in the app wins over its environment variable, which only fills a new instance.
- A failed scan never makes a device offline.
- Every route needs a session unless it is listed as open. Never log a password or secret.
  The notification address is logged only at the start, without its password.
- Names, DNS names and vendors are untrusted text.
- Never edit a released migration: add one.
- A change to the API changes `backend/internal/web/openapi.json` too, and one that users notice changes the README.
- Commit messages are `[Category] message`, on `main`.

## Working here

- Search first, then read only the parts you need. Don't print several whole files at once.
- Test with `.github/scripts/lint_and_tests.sh --quiet [step...]`, without filters or loops of your own: it runs the steps at the same time, and
  prints one line for each and the end of a failed one's log. `--list` names the steps. The shared ones and the options are
  explained in `code-quality-config/scripts/README.md`, and the project's own are in `code-quality-config-overrides/gate.d`.
