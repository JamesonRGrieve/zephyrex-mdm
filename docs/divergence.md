<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# Divergence from upstream

One row per place this fork differs from upstream, with the reason. Paths are
relative to the engine directory.

## Fleet (`fleet/`)

| Area | Upstream | Here | Why |
|---|---|---|---|
| `ee/` | proprietary tree | absent from history | AGPL fork of the MIT core only |
| `server/extension/` (new) | core imports ee/ packages directly | extension points (`Hooks`) for licence loading, CA clients, NDES error handling, SCEP proxy, host identity, calendar, Fleet-maintained app manifests; stand-ins report "not available in this build" | paid features become optional extensions; the core builds and runs without them |
| `server/extension/premium/` (new) | cmd/fleet wires ee service, SCIM, host-identity/conditional-access SCEP, IdP, HTTP-signature middleware, Google Workspace, vuln webhook mapper, four ee cron jobs | the same calls go through `premium` hooks; absent hooks leave the core service unwrapped, register no routes and make jobs no-ops | same |
| `orbit/pkg/orbitext/` (new) | orbit uses ee host identity, securehw and httpsig proxy | `orbitext` hooks; `--fleet-managed-host-identity-certificate` fails with "not available in this build" without them | same |
| `cmd/fleetctl/fleetctl/extension.go` (new) | `fleetctl updates` and `package --local-wix-dir` come from ee | added only by an extension through `ExtensionHooks` | same |
| `server/fleet/host_identity_certificate.go` (new) | `HostIdentityCertificate` type lives in ee | core type, fields from the core's own `host_identity_scep_certificates` queries | the datastore interface needs it |
| `cmd/fleet/serve.go`, `cron.go`, `cron_registration.go` | ee constructors | extension/premium calls in place; host-identity SCEP only registered when its extension exists | cut-over |
| `server/mdm/apple/profile_processor.go`, `server/service/microsoft_mdm.go`, `script_variables.go` | ee scep/digicert/ejbca | `extension` accessors | cut-over |
| `server/service/handler.go` `RegisterSCEPProxy` | always registers | registers nothing without the SCEP proxy extension | cut-over |
| `server/service/middleware/auth`, `orbit.go`, `osquery.go` | ee httpsig | `extension` host identity; `VerifyHostIdentity` fails closed without the extension | cut-over |
| `server/datastore/mysql/mysql.go` depot constructors | ee depots | `extension` depots, same signatures | cut-over |
| `server/service/calendar/calendar.go` | ee Google calendar | `extension.UserCalendar` | cut-over |
| `server/mdm/maintainedapps/sync.go` `Hydrate` | parses ee manifest types | `extension.SelectMaintainedAppVersion` | cut-over; the manifest format is ee's |
| `server/service/sessions.go` | Premium-only roles can't log in without a licence | allowed | operator: lift MIT-side licence gates |
| `server/service/integration_sso_test.go` | `TestSSOLoginDisallowedWithPremiumRoles` expects 402 | `TestSSOLoginAllowedWithPremiumRoles` expects 200 | follows the lifted gate |
| `server/api_endpoints` `Validate` (+ new extension.go) | every catalog endpoint must be registered, so startup panics without SCIM | SCIM catalog paths are optional | SCIM is an extension here; found by the integration bench |
| `cmd/fleet/serve.go` | | refuses a premium licence when no premium service extension is linked | `EnterpriseOverrides` would be nil |
| `server/service/users.go` | Premium-only roles can't be assigned without a licence | allowed | same |
| `server/service/sso_jit.go` (new), `GetSSOUser` | JIT SSO user creation and role sync are Premium (ee) | in the core, from `sso_settings.enable_jit_provisioning` and the documented `FLEET_JIT_USER_ROLE_*` attributes | operator: lift MIT-side licence gates; full SSO |
| `cmd/maintained-apps/`, `tools/software/fma-script-hashes/`, `orbit/cmd/fetch_cert/`, `tools/calendar/calendar.go`, five FMA workflows in `.github/workflows/` | developer tools for ee features | removed | they only drive ee code |
| `server/zephyrex/headwind/` (new), `server/service/zephyrex_android_devices.go` (new), one route in `handler.go`, one entry in `api_endpoints.yml` | no Headwind | `GET /api/v1/zephyrex/android/devices` reads Android devices from Headwind (JWT service account from `ZEPHYREX_HEADWIND_URL`/`_LOGIN`/`_PASSWORD`) and returns Fleet-host-like fields; authorized like listing hosts | one device list across both engines (docs/api.md) |
| `server/service/svctest`, `integrationtest/android/suite.go` | wire ee services into test servers | wire `premium` hooks | cut-over |
| Tests tagged `//go:build zephyrex_ee` (never set): `server/service` integration_mdm_scep, integration_certificate_authorities, integration_enterprise_calendar, integration_enterprise_software_{installers,batch,fma}, integration_software_titles, integration_apple_vpp_config, software_installers, middleware/auth/auth; `server/cron/calendar_cron`; `server/mdm/{scep/enrollment/enrollment,maintainedapps/sync,apple/profile_processor}`; `server/datastore/mysql/host_identity_scep`; `cmd/fleetctl` generate_gitops, generate_gitops_scriptsetup, gitops_enterprise_integration and gitops/software; `server/service` integration_android_certificate_templates; `server/service/testing_fma_utils_test.go` and `integration_mdm_setup_experience_fma_test.go` (moved out of testing_utils_test.go and integration_mdm_setup_experience_test.go; `createAndEnrollAndroidDevice` moved to untagged integration_android_enroll_helpers_test.go) | run | skipped | they exercise paid features or use ee test helpers; an extension that provides the feature re-enables them |
| `server/service/testing_utils_test.go`, `integration_mdm_test.go` | wire ee services into the test servers | wire `extension`/`premium` | cut-over |

## Headwind (`headwind/`)

| Area | Upstream | Here | Why |
|---|---|---|---|
| `server/src/main/java/com/zephyrex/hmdm/sso/` (new) | no SSO in the Community edition | OpenID Connect sign-in for the console (Authentik): `/rest/public/sso/oidc/{options,login,callback}`, authorization code + PKCE, ID token verified with nimbus-jose-jwt (signature via JWKS, issuer, audience, expiry, nonce); matches an existing user by login or email; configured by `oidc.*` context parameters | operator: full SSO, one Authentik login for both engines |
| `AuthResource.login` | opens the session inline | the post-authentication steps are `completeLogin(user, req, identityProviderVerified)`; SSO skips Headwind's own 2FA (the IdP does MFA) | SSO reuses the exact session setup |
| `PublicRestModule` | | binds `OidcSsoResource` | wiring |
| `server/pom.xml` | | adds `com.nimbusds:nimbus-jose-jwt` 9.37.3 (Apache-2.0) | ID token verification |
| `login.html`, `login.controller.js` | password form only | "Sign in with SSO" button when SSO is configured; shows the SSO failure reason | SSO entry point |
