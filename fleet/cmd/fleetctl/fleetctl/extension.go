// SPDX-License-Identifier: AGPL-3.0-or-later

package fleetctl

import (
	"github.com/fleetdm/fleet/v4/orbit/pkg/packaging"
	"github.com/urfave/cli/v2"
)

// ExtensionHooks are fleetctl's optional-feature extension points. Upstream
// wires these from its proprietary ee/ tree; here an extension package fills
// them from its init function. Every field is optional.
var ExtensionHooks struct {
	// Commands are extra top-level commands.
	Commands []*cli.Command
	// PackageFlags returns extra flags for `fleetctl package`, bound to opt.
	PackageFlags func(opt *packaging.Options) []cli.Flag
}

func extensionPackageFlags(opt *packaging.Options) []cli.Flag {
	if ExtensionHooks.PackageFlags == nil {
		return nil
	}
	return ExtensionHooks.PackageFlags(opt)
}
