// SPDX-License-Identifier: AGPL-3.0-or-later

package apiendpoints

// extensionServedPaths are catalog paths that only an optional extension serves (SCIM, from
// server/extension/premium). Validate doesn't require them: without the extension they're
// simply not registered.
var extensionServedPaths = map[string]struct{}{
	"/api/v1/fleet/scim/Users":                 {},
	"/api/v1/fleet/scim/Users/:id":             {},
	"/api/v1/fleet/scim/Groups":                {},
	"/api/v1/fleet/scim/Groups/:id":            {},
	"/api/v1/fleet/scim/Schemas":               {},
	"/api/v1/fleet/scim/ServiceProviderConfig": {},
	"/api/v1/fleet/scim/ResourceTypes":         {},
}

func isExtensionServed(path string) bool {
	_, ok := extensionServedPaths[path]
	return ok
}
