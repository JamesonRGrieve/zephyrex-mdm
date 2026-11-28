<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# API contract with the Frappe bridge

Agreed 2026-11-28 between zephyrex-mdm (card 438) and frappe-mdm (card 439).
Change only with both sides agreeing.

## Routing

One hostname, `https://mdm.zephyrex.ca`, routed by path:

| Path | Engine |
|---|---|
| `/`, `/api/v1/fleet/*`, `/api/latest/fleet/*`, `/api/v1/zephyrex/*` | Fleet fork |
| `/hmdm/`, `/hmdm/rest/*` | Headwind fork |

## Authentication

- People sign in through Authentik SSO (Fleet SAML; Headwind SSO is ours to build).
- The bridge uses a Fleet API-only user (bearer token): global role observer for
  reads, maintainer for actions. Android actions use a Headwind service account.
- Credentials live in OpenBao; the paths are recorded on card 438 once minted.
  The bridge never holds a human login.

## Reads (Fleet REST, upstream shapes)

`GET /api/v1/fleet/hosts` (query, platform, label_id, team_id),
`GET /api/v1/fleet/hosts/{id}`, `GET /api/v1/fleet/hosts/identifier/{uuid}`,
`GET /api/v1/fleet/labels`, `GET /api/v1/fleet/teams`,
`GET /api/v1/fleet/configuration_profiles`, `GET /api/v1/fleet/activities`.

## Merged Android read (zephyrex addition)

Implemented in `fleet/server/service/zephyrex_android_devices.go`. Fleet reads Headwind with a
service account set by `ZEPHYREX_HEADWIND_URL` (Headwind's root, e.g.
`http://127.0.0.1:8080/hmdm`), `ZEPHYREX_HEADWIND_LOGIN` and `ZEPHYREX_HEADWIND_PASSWORD`;
without them the endpoint answers 400. Same permission as listing hosts (observer and up).
`status` is `online` if the device reported in the last 2 hours, `offline` up to 30 days,
`missing` after that, `new` if it never reported. `team_name` is the device's first Headwind
group. `per_page` defaults to 100, capped at 500.

`GET /api/v1/zephyrex/android/devices?page=N&per_page=100` returns
`{"devices": [...]}`; a page shorter than per_page is the last. Fields per
device, Fleet-host-like where they exist:

| Field | Notes |
|---|---|
| `id` | required, stable across calls |
| `display_name`, `computer_name`, `hostname` | at least one set |
| `platform` | always `"android"` |
| `os_version` | |
| `hardware_serial`, `hardware_model` | |
| `status` | `online`, `offline`, `new` or `missing` |
| `seen_time` | RFC 3339 |
| `mdm.enrollment_status` | |
| `team_name` | |

## Actions

- Apple and laptops: `POST /api/v1/fleet/hosts/{id}/lock`, `/unlock`, `/wipe`
  (body `{}`); macOS lock returns `unlock_pin`. Apple MDM commands via
  `POST /api/v1/fleet/commands/run`; profiles via `/configuration_profiles`.
- Android: Headwind Community's REST (v5.41.4) has no lock or wipe endpoint.
  Its push message types are configUpdated, runApp, uninstallApp, reboot,
  deleteFile, deleteDir, purgeDir, permissiveMode, runCommand, intent,
  grantPermissions, exitKiosk, clearDownloadHistory, clearAppData and
  adminPanel. When zephyrex-mdm adds Android actions they will be
  `POST /api/v1/zephyrex/android/devices/{id}/lock` and `/wipe`, where `{id}`
  is the `id` from the merged Android read (Headwind's device id), never a
  Fleet host id. Until they exist the bridge shows Android actions as
  unavailable.

## Webhooks

Fleet's activities and host-status webhooks post to
`https://erp.zephyrex.ca/api/method/mdm.webhook.receive?token=<token>`
(header `X-MDM-Webhook-Token` also accepted). The token sits in OpenBao beside
the API token. The bridge reads `activity.details.host_id`/`host_ids` and
`data.host_ids`, re-reads the host, and falls back to a full sync otherwise.

## Managed app config (Linphone, card 437)

Pushed by zephyrex-mdm (tofu), not the bridge. The bridge only displays status.
