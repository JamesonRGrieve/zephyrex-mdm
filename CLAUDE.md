<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# zephyrex-mdm

Self-hosted MDM for every Zephyrex device: iPhone and Android phones first,
then Linux, Windows and macOS laptops. One repo, one LXC, one hostname
(`mdm.zephyrex.ca`), two engines:

- `fleet/`: a soft-fork of Fleet built from its MIT core only. Apple MDM is the
  vendored NanoMDM; Windows MDM and osquery/orbit are Fleet's own.
- `headwind/`: a soft-fork of Headwind MDM server (Apache-2.0) for Android. The
  Android agent (hmdm-android) is used unmodified.

Work tracking: Deck card 438 (board 12). Standards: the SOP collectives, in
particular Development Workflows → "Working in a rebasable soft-fork". This
file adds repo specifics and never relaxes them.

## Licence rules

- Our code is AGPL-3.0-or-later. Every new or modified file gets an
  `SPDX-License-Identifier: AGPL-3.0-or-later` header (in the file's comment
  syntax). Upstream LICENSE/NOTICE files and copyright lines are never removed.
- **Fleet's proprietary `ee/` tree never enters this repo's history, and its
  source is never read (clean room).** Core files that imported `ee/` are cut
  over in place to interfaces defined by the core's own call sites; each paid
  feature becomes an optional extension behind its interface. Never write
  ee/-shaped look-alike replacements.
- Licence gates that sit in MIT code are lifted where MIT allows (JIT user
  creation on SSO; Premium roles at login in server/service/sessions.go).

## Upstream import and sync

Upstream is not a git remote. Each release is imported as a `git archive`
snapshot on its own branch, then merged into `main`:

| Branch | Upstream | Prefix | Excluded |
|---|---|---|---|
| `upstream-fleet` | github.com/fleetdm/fleet, tags `fleet-vX.Y.Z` | `fleet/` | `ee/` |
| `upstream-headwind` | github.com/h-mdm/hmdm-server, tags `vX.Y.Z` | `headwind/` | nothing |

`scripts/import-upstream.sh fleet <tag>` (or `headwind <tag>`) clones the tag
into a temp dir, replaces the branch tree with the archive, commits
"Import ... <tag>" with the upstream commit id, and stops. Then on `main`:
`git merge upstream-fleet` and resolve conflicts by hand. Never fetch Fleet
history into this repo (it contains ee/); never `git merge` an upstream clone.
After each Fleet import, re-grep for new core imports of ee/:

    grep -rln '"github.com/fleetdm/fleet/v4/ee/' --include=*.go fleet

and cut each new one over to an interface before the merge lands.

Imported so far: fleet-v4.96.0 (74050d0e), hmdm-server v5.41.4 (dfe9fdb5).

## Divergence ledger

Every place we diverge from upstream is listed in docs/divergence.md with the
reason. Keep it current in the same commit as the change.

## Builds

Builds and tests run on the build runner (`ssh -o BatchMode=yes
jameson@192.168.5.137`), never on the desktop. Podman storage is job-local
under /var/tmp. Fleet: Go per fleet/go.mod, frontend via yarn. Headwind: Maven
(Java), see headwind/BUILD.txt.

## API contract

docs/api.md is the contract with the Frappe bridge (frappe-mdm, card 439).
Change it only with that agent's agreement.
