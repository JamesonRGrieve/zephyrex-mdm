<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# zephyrex-mdm

Self-hosted mobile device management for phones and laptops, built from the
open-source cores of two projects:

- [Fleet](https://github.com/fleetdm/fleet) (MIT core only) in `fleet/`, for
  iOS/iPadOS, macOS, Windows and Linux. Fleet's proprietary `ee/` tree is not
  part of this repository.
- [Headwind MDM](https://github.com/h-mdm/hmdm-server) (Apache-2.0) in
  `headwind/`, for Android.

Both run behind one hostname, routed by path, with single sign-on through an
OIDC/SAML identity provider.

## Status

Early. The upstream releases are imported (Fleet fleet-v4.96.0, Headwind
v5.41.4). The cut-over of Fleet's core away from `ee/` is in progress, so
`fleet/` does not build yet.

## Licence

AGPL-3.0-or-later ([LICENSE](LICENSE)) for our code. Upstream code keeps its
licence: MIT for Fleet ([fleet/LICENSE](fleet/LICENSE)), Apache-2.0 for
Headwind ([headwind/LICENSE](headwind/LICENSE), [headwind/NOTICE](headwind/NOTICE)).
See [NOTICE](NOTICE).
