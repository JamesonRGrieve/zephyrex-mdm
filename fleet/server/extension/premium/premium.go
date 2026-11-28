// SPDX-License-Identifier: AGPL-3.0-or-later

// Package premium holds the extension points that only the server's
// composition root (cmd/fleet) and its test harness use: the service wrapper
// that adds paid features, extra HTTP routes, and scheduled jobs.
//
// Like package extension, every hook is optional and filled by an extension
// package's init function. The functions below stand in for absent hooks: a
// wrapper returns its input unchanged, a route registration registers
// nothing, and a job does nothing.
package premium

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/WatchBeam/clock"
	apiendpoints "github.com/fleetdm/fleet/v4/server/api_endpoints"
	"github.com/fleetdm/fleet/v4/server/config"
	"github.com/fleetdm/fleet/v4/server/cron"
	"github.com/fleetdm/fleet/v4/server/extension"
	"github.com/fleetdm/fleet/v4/server/fleet"
	"github.com/fleetdm/fleet/v4/server/mdm/android"
	"github.com/fleetdm/fleet/v4/server/mdm/android/service/androidmgmt"
	apple_mdm "github.com/fleetdm/fleet/v4/server/mdm/apple"
	nanodep_storage "github.com/fleetdm/fleet/v4/server/mdm/nanodep/storage"
	scep_depot "github.com/fleetdm/fleet/v4/server/mdm/scep/depot"
	"github.com/fleetdm/fleet/v4/server/microsoft/msgraph"
	"github.com/fleetdm/fleet/v4/server/sso"
	"github.com/fleetdm/fleet/v4/server/webhooks"
	"github.com/throttled/throttled/v2"
)

// ServiceDeps is what cmd/fleet hands the premium service wrapper.
type ServiceDeps struct {
	Datastore              fleet.Datastore
	Logger                 *slog.Logger
	Config                 config.FleetConfig
	MailService            fleet.MailService
	Clock                  clock.Clock
	DEPStorage             nanodep_storage.AllDEPStorage
	AppleCommander         *apple_mdm.MDMAppleCommander
	SSOSessionStore        sso.SessionStore
	ProfileMatcher         fleet.ProfileMatcher
	SoftwareInstallStore   fleet.SoftwareInstallerStore
	BootstrapPackageStore  fleet.MDMBootstrapPackageStore
	SoftwareTitleIconStore fleet.SoftwareTitleIconStore
	StagedUploadStore      fleet.StagedUploadStore
	DistributedLock        fleet.Lock
	KeyValueStore          fleet.KeyValueStore
	InstallAttempts        fleet.SoftwareInstallAttemptCounter
	SCEPConfigService      fleet.SCEPConfigService
	DigiCertService        fleet.DigiCertService
	EJBCAService           fleet.EJBCAService
	AndroidService         android.Service
	ESTService             fleet.ESTService
	GoogleCASService       fleet.GoogleCASService
	PSSONonceStore         fleet.PSSONonceStore
	NewMSGraphClient       func(cred *fleet.MicrosoftGraphCredential) (msgraph.Client, error)
}

// AndroidServiceDeps is what cmd/fleet hands the Android service wrapper.
type AndroidServiceDeps struct {
	Datastore   fleet.Datastore
	AMAPIClient androidmgmt.Client
	Logger      *slog.Logger
}

// GoogleWorkspaceLimits caps a Google Workspace directory sync.
type GoogleWorkspaceLimits struct {
	MaxUsers            int
	MaxGroups           int
	MaxGroupMembers     int
	MaxGroupMemberships int
}

// Hooks are the extension points. Every field is optional.
var Hooks struct {
	// WrapService adds paid features around the core service.
	WrapService func(core fleet.Service, deps ServiceDeps) (fleet.Service, error)
	// WrapAndroidService adds paid Android features around the core Android service.
	WrapAndroidService func(core android.Service, deps AndroidServiceDeps) (android.Service, error)

	// HTTP routes.
	RegisterSCIM                  func(mux *http.ServeMux, ds fleet.Datastore, svc fleet.Service, logger *slog.Logger, cfg *config.FleetConfig) error
	SCIMValidationRoutes          []apiendpoints.FeatureRouteFunc
	RegisterHostIdentitySCEP      func(mux *http.ServeMux, depot scep_depot.Depot, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) error
	RegisterConditionalAccessSCEP func(ctx context.Context, mux *http.ServeMux, depot scep_depot.Depot, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) error
	RegisterConditionalAccessIdP  func(mux *http.ServeMux, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig, limiter throttled.GCRAStore) error
	HTTPSigMiddleware             func(ds fleet.Datastore, requireSignature bool, logger *slog.Logger) (func(http.Handler) http.Handler, error)

	// Integrations.
	NewGoogleWorkspaceDirectoryFactory func(limits GoogleWorkspaceLimits) cron.GoogleWorkspaceDirectoryFactory
	NewVulnWebhookMapper               func() webhooks.VulnMapper

	// Scheduled jobs.
	UninstallSoftwareMigration         func(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error
	UpgradeCodeMigration               func(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error
	AutoUpdateFleetMaintainedApps      func(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error
	ReconcileAppStoreAppConfigurations func(ctx context.Context, ds fleet.Datastore, installer fleet.AppleMDMVPPInstaller, retries fleet.SoftwareInstallAttemptCounter, logger *slog.Logger) error
}

// HasServiceExtension reports whether a premium service wrapper is linked in.
func HasServiceExtension() bool {
	return Hooks.WrapService != nil
}

// WrapService returns the core service with paid features added, or unchanged.
func WrapService(core fleet.Service, deps ServiceDeps) (fleet.Service, error) {
	if Hooks.WrapService != nil {
		return Hooks.WrapService(core, deps)
	}
	return core, nil
}

// WrapAndroidService returns the Android service with paid features added, or unchanged.
func WrapAndroidService(core android.Service, deps AndroidServiceDeps) (android.Service, error) {
	if Hooks.WrapAndroidService != nil {
		return Hooks.WrapAndroidService(core, deps)
	}
	return core, nil
}

// RegisterSCIM serves the SCIM API, when its extension is present.
func RegisterSCIM(mux *http.ServeMux, ds fleet.Datastore, svc fleet.Service, logger *slog.Logger, cfg *config.FleetConfig) error {
	if Hooks.RegisterSCIM != nil {
		return Hooks.RegisterSCIM(mux, ds, svc, logger, cfg)
	}
	return nil
}

// SCIMValidationRoutes lists the SCIM routes for the API endpoint validator.
func SCIMValidationRoutes() []apiendpoints.FeatureRouteFunc {
	return Hooks.SCIMValidationRoutes
}

// HasHostIdentitySCEP reports whether host identity and conditional access SCEP can be served.
func HasHostIdentitySCEP() bool {
	return Hooks.RegisterHostIdentitySCEP != nil
}

// RegisterHostIdentitySCEP serves host identity SCEP, when its extension is present.
func RegisterHostIdentitySCEP(mux *http.ServeMux, depot scep_depot.Depot, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) error {
	if Hooks.RegisterHostIdentitySCEP != nil {
		return Hooks.RegisterHostIdentitySCEP(mux, depot, ds, logger, cfg)
	}
	return nil
}

// RegisterConditionalAccessSCEP serves conditional access SCEP, when its extension is present.
func RegisterConditionalAccessSCEP(ctx context.Context, mux *http.ServeMux, depot scep_depot.Depot, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) error {
	if Hooks.RegisterConditionalAccessSCEP != nil {
		return Hooks.RegisterConditionalAccessSCEP(ctx, mux, depot, ds, logger, cfg)
	}
	return nil
}

// RegisterConditionalAccessIdP serves the conditional access IdP, when its extension is present.
func RegisterConditionalAccessIdP(mux *http.ServeMux, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig, limiter throttled.GCRAStore) error {
	if Hooks.RegisterConditionalAccessIdP != nil {
		return Hooks.RegisterConditionalAccessIdP(mux, ds, logger, cfg, limiter)
	}
	return nil
}

// HTTPSigMiddleware returns the HTTP message signature verifier. Without the
// extension it returns nil, or an error when signatures are required.
func HTTPSigMiddleware(ds fleet.Datastore, requireSignature bool, logger *slog.Logger) (func(http.Handler) http.Handler, error) {
	if Hooks.HTTPSigMiddleware != nil {
		return Hooks.HTTPSigMiddleware(ds, requireSignature, logger)
	}
	if requireSignature {
		return nil, extension.ErrUnavailable
	}
	return nil, nil
}

// GoogleWorkspaceDirectoryFactory returns the Google Workspace directory
// factory. Without the extension the factory fails each sync as unavailable.
func GoogleWorkspaceDirectoryFactory(limits GoogleWorkspaceLimits) cron.GoogleWorkspaceDirectoryFactory {
	if Hooks.NewGoogleWorkspaceDirectoryFactory != nil {
		return Hooks.NewGoogleWorkspaceDirectoryFactory(limits)
	}
	return func(context.Context, *fleet.GoogleWorkspaceIntegration, *slog.Logger) (fleet.GoogleWorkspaceDirectory, error) {
		return nil, extension.ErrUnavailable
	}
}

// VulnWebhookMapper returns the extension's vulnerability webhook mapper, or the core one.
func VulnWebhookMapper() webhooks.VulnMapper {
	if Hooks.NewVulnWebhookMapper != nil {
		return Hooks.NewVulnWebhookMapper()
	}
	return webhooks.NewMapper()
}

// UninstallSoftwareMigration runs the extension's job, or does nothing.
func UninstallSoftwareMigration(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error {
	if Hooks.UninstallSoftwareMigration != nil {
		return Hooks.UninstallSoftwareMigration(ctx, ds, store, logger)
	}
	return nil
}

// UpgradeCodeMigration runs the extension's job, or does nothing.
func UpgradeCodeMigration(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error {
	if Hooks.UpgradeCodeMigration != nil {
		return Hooks.UpgradeCodeMigration(ctx, ds, store, logger)
	}
	return nil
}

// AutoUpdateFleetMaintainedApps runs the extension's job, or does nothing.
func AutoUpdateFleetMaintainedApps(ctx context.Context, ds fleet.Datastore, store fleet.SoftwareInstallerStore, logger *slog.Logger) error {
	if Hooks.AutoUpdateFleetMaintainedApps != nil {
		return Hooks.AutoUpdateFleetMaintainedApps(ctx, ds, store, logger)
	}
	return nil
}

// ReconcileAppStoreAppConfigurations runs the extension's job, or does nothing.
func ReconcileAppStoreAppConfigurations(ctx context.Context, ds fleet.Datastore, installer fleet.AppleMDMVPPInstaller, retries fleet.SoftwareInstallAttemptCounter, logger *slog.Logger) error {
	if Hooks.ReconcileAppStoreAppConfigurations != nil {
		return Hooks.ReconcileAppStoreAppConfigurations(ctx, ds, installer, retries, logger)
	}
	return nil
}
