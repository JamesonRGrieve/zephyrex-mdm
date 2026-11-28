#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Import an upstream release as a git-archive snapshot on its upstream-* branch.
# Usage: scripts/import-upstream.sh fleet fleet-v4.96.0
#        scripts/import-upstream.sh headwind v5.41.4
set -euo pipefail
engine=${1:?engine: fleet|headwind}; tag=${2:?tag}
case $engine in
  fleet)    url=https://github.com/fleetdm/fleet.git;       prefix=fleet/;    exclude=(':(exclude)ee') ;;
  headwind) url=https://github.com/h-mdm/hmdm-server.git;   prefix=headwind/; exclude=() ;;
  *) echo "unknown engine $engine" >&2; exit 2 ;;
esac
repo=$(git rev-parse --show-toplevel); cd "$repo"
[ -z "$(git status --porcelain)" ] || { echo "working tree not clean" >&2; exit 1; }
start=$(git symbolic-ref --short HEAD)
tmp=$(mktemp -d "${TMPDIR:-/var/tmp}/zmdm-import.XXXXXX"); trap 'rm -rf "$tmp"' EXIT
git clone -q --depth 1 --branch "$tag" "$url" "$tmp/src"
sha=$(git -C "$tmp/src" rev-parse HEAD)
git checkout -q "upstream-$engine"
git rm -rq "$prefix"
(cd "$tmp/src" && git archive --format=tar --prefix="$prefix" HEAD -- . "${exclude[@]}") | tar -x
[ "$engine" != fleet ] || [ ! -e fleet/ee ] || { echo "ee/ present, aborting" >&2; exit 1; }
git add -f -A "$prefix"
git commit -q -m "Import $engine $tag${exclude:+ (ee/ excluded)}" \
  -m "Upstream: ${url%.git} tag $tag, commit $sha."
git checkout -q "$start"
echo "imported $engine $tag ($sha) on upstream-$engine; now: git merge upstream-$engine"
