// SPDX-License-Identifier: AGPL-3.0-or-later

// Package extension holds the optional-feature extension points of the
// zephyrex-mdm Fleet fork that sit below the service layer.
//
// Upstream Fleet wires these features straight to its proprietary ee/ tree,
// which this fork does not contain. Here each feature is a hook in Hooks,
// shaped by what the core's call sites need. An extension package fills its
// hooks from an init function and is linked in with a blank import. A hook
// left nil means the feature is absent: the accessor functions below then give
// the core a value that reports the feature as unavailable, so a call site
// never has to nil-check and never panics.
//
// Points used only by the server's composition root (cmd/fleet) live in the
// sibling package premium, which may import the service layer.
package extension

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/fleetdm/fleet/v4/server/config"
	"github.com/fleetdm/fleet/v4/server/fleet"
	scep_depot "github.com/fleetdm/fleet/v4/server/mdm/scep/depot"
	scepserver "github.com/fleetdm/fleet/v4/server/mdm/scep/server"
	"github.com/jmoiron/sqlx"
)

// ErrUnavailable is returned, wrapped, by every stand-in for an absent extension.
var ErrUnavailable = errors.New("feature not available in this build")

func unavailable(feature string) error {
	return &unavailableError{feature: feature}
}

type unavailableError struct{ feature string }

func (e *unavailableError) Error() string { return e.feature + ": " + ErrUnavailable.Error() }
func (e *unavailableError) Unwrap() error { return ErrUnavailable }

// UserCalendarConfig is what the core passes to build a user calendar client.
type UserCalendarConfig struct {
	Context           context.Context
	IntegrationConfig *fleet.GoogleCalendarIntegration
	ServerURL         string
	Logger            *slog.Logger
}

// MaintainedAppVersion is one version of a Fleet-maintained app, as the core
// reads it out of the app's published manifest.
type MaintainedAppVersion struct {
	Version               string
	Platform              string
	InstallerURL          string
	SHA256                string
	InstallScript         string
	UninstallScript       string
	AutomaticInstallQuery string
	PatchQuery            string
	AppOpenQuery          string
	UpgradeCode           string
	Categories            []string
}

// Hooks are the extension points. Every field is optional.
var Hooks struct {
	// LoadLicense validates a license key. Without it every key loads as the free tier.
	LoadLicense func(key string) (*fleet.LicenseInfo, error)

	// Certificate authority clients used when profiles and scripts reference CA variables.
	NewSCEPConfigService func(logger *slog.Logger) fleet.SCEPConfigService
	NewDigiCertService   func(logger *slog.Logger) fleet.DigiCertService
	NewEJBCAService      func(logger *slog.Logger) fleet.EJBCAService
	NewESTService        func(logger *slog.Logger) fleet.ESTService
	NewGoogleCASService  func(logger *slog.Logger) fleet.GoogleCASService

	// NDES challenge error classification, used when an NDES challenge fetch fails.
	IsTerminalNDESChallengeError     func(err error) bool
	NDESChallengeErrorToDetail       func(err error) string
	NDESChallengeErrorToScriptDetail func(err error) string

	// NewSCEPProxyService serves the SCEP proxy route for third-party CAs.
	NewSCEPProxyService func(ds fleet.Datastore, logger *slog.Logger, timeout *time.Duration) scepserver.ServiceWithIdentifier

	// Host identity certificates (HTTP message signatures from fleetd).
	HostIdentityFromContext       func(ctx context.Context) (*fleet.HostIdentityCertificate, bool)
	IsHostIdentitySigAuthEndpoint func(requestPath string) bool
	VerifyHostIdentity            func(ctx context.Context, ds fleet.Datastore, host *fleet.Host) error
	NewHostIdentitySCEPDepot      func(db *sqlx.DB, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) (scep_depot.Depot, error)
	NewConditionalAccessSCEPDepot func(db *sqlx.DB, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) (scep_depot.Depot, error)

	// Calendar integration.
	NewUserCalendar             func(cfg *UserCalendarConfig) fleet.UserCalendar
	ClassifyCalendarRemoteError func(err error) (isRemote bool, statusCode int, body string)

	// SelectMaintainedAppVersion parses the manifest of the Fleet-maintained app
	// slug and returns the requested version, or the latest when version is
	// empty. It returns nil, nil when the manifest doesn't list that version.
	SelectMaintainedAppVersion func(manifest []byte, slug, version string) (*MaintainedAppVersion, error)
}

// LoadLicense validates key through the license extension, or returns the free tier.
func LoadLicense(key string) (*fleet.LicenseInfo, error) {
	if Hooks.LoadLicense != nil {
		return Hooks.LoadLicense(key)
	}
	return &fleet.LicenseInfo{Tier: fleet.TierFree}, nil
}

// SCEPConfigService returns the SCEP/NDES configuration client.
func SCEPConfigService(logger *slog.Logger) fleet.SCEPConfigService {
	if Hooks.NewSCEPConfigService != nil {
		return Hooks.NewSCEPConfigService(logger)
	}
	return noSCEPConfig{}
}

// DigiCertService returns the DigiCert client.
func DigiCertService(logger *slog.Logger) fleet.DigiCertService {
	if Hooks.NewDigiCertService != nil {
		return Hooks.NewDigiCertService(logger)
	}
	return noDigiCert{}
}

// EJBCAService returns the EJBCA client.
func EJBCAService(logger *slog.Logger) fleet.EJBCAService {
	if Hooks.NewEJBCAService != nil {
		return Hooks.NewEJBCAService(logger)
	}
	return noEJBCA{}
}

// ESTService returns the EST client.
func ESTService(logger *slog.Logger) fleet.ESTService {
	if Hooks.NewESTService != nil {
		return Hooks.NewESTService(logger)
	}
	return noEST{}
}

// GoogleCASService returns the Google CAS client.
func GoogleCASService(logger *slog.Logger) fleet.GoogleCASService {
	if Hooks.NewGoogleCASService != nil {
		return Hooks.NewGoogleCASService(logger)
	}
	return noGoogleCAS{}
}

// IsTerminalNDESChallengeError reports whether a failed NDES challenge fetch
// won't clear on retry. Without the extension every failure is terminal: the
// stand-in client always fails the same way.
func IsTerminalNDESChallengeError(err error) bool {
	if Hooks.IsTerminalNDESChallengeError != nil {
		return Hooks.IsTerminalNDESChallengeError(err)
	}
	return true
}

// NDESChallengeErrorToDetail turns a failed NDES challenge fetch into a profile status detail.
func NDESChallengeErrorToDetail(err error) string {
	if Hooks.NDESChallengeErrorToDetail != nil {
		return Hooks.NDESChallengeErrorToDetail(err)
	}
	return "Couldn't get an NDES SCEP challenge: " + err.Error()
}

// NDESChallengeErrorToScriptDetail turns a failed NDES challenge fetch into a script failure message.
func NDESChallengeErrorToScriptDetail(err error) string {
	if Hooks.NDESChallengeErrorToScriptDetail != nil {
		return Hooks.NDESChallengeErrorToScriptDetail(err)
	}
	return "Couldn't get an NDES SCEP challenge: " + err.Error()
}

// SCEPProxyService returns the SCEP proxy service, or nil when absent.
func SCEPProxyService(ds fleet.Datastore, logger *slog.Logger, timeout *time.Duration) scepserver.ServiceWithIdentifier {
	if Hooks.NewSCEPProxyService != nil {
		return Hooks.NewSCEPProxyService(ds, logger, timeout)
	}
	return nil
}

// HostIdentityFromContext returns the host identity certificate that signed the request.
func HostIdentityFromContext(ctx context.Context) (*fleet.HostIdentityCertificate, bool) {
	if Hooks.HostIdentityFromContext != nil {
		return Hooks.HostIdentityFromContext(ctx)
	}
	return nil, false
}

// IsHostIdentitySigAuthEndpoint reports whether a signed request to requestPath authenticates by its signature alone.
func IsHostIdentitySigAuthEndpoint(requestPath string) bool {
	if Hooks.IsHostIdentitySigAuthEndpoint != nil {
		return Hooks.IsHostIdentitySigAuthEndpoint(requestPath)
	}
	return false
}

// VerifyHostIdentity checks that the request was signed by host's identity
// certificate. Without the extension it fails closed.
func VerifyHostIdentity(ctx context.Context, ds fleet.Datastore, host *fleet.Host) error {
	if Hooks.VerifyHostIdentity != nil {
		return Hooks.VerifyHostIdentity(ctx, ds, host)
	}
	return unavailable("host identity verification")
}

// NewHostIdentitySCEPDepot returns the SCEP depot for host identity certificates.
func NewHostIdentitySCEPDepot(db *sqlx.DB, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) (scep_depot.Depot, error) {
	if Hooks.NewHostIdentitySCEPDepot != nil {
		return Hooks.NewHostIdentitySCEPDepot(db, ds, logger, cfg)
	}
	return nil, unavailable("host identity SCEP")
}

// NewConditionalAccessSCEPDepot returns the SCEP depot for conditional access certificates.
func NewConditionalAccessSCEPDepot(db *sqlx.DB, ds fleet.Datastore, logger *slog.Logger, cfg *config.FleetConfig) (scep_depot.Depot, error) {
	if Hooks.NewConditionalAccessSCEPDepot != nil {
		return Hooks.NewConditionalAccessSCEPDepot(db, ds, logger, cfg)
	}
	return nil, unavailable("conditional access SCEP")
}

// UserCalendar returns a calendar client for one user.
func UserCalendar(cfg *UserCalendarConfig) fleet.UserCalendar {
	if Hooks.NewUserCalendar != nil {
		return Hooks.NewUserCalendar(cfg)
	}
	return noCalendar{}
}

// ClassifyCalendarRemoteError reports whether err came from the calendar provider, with its status and body.
func ClassifyCalendarRemoteError(err error) (isRemote bool, statusCode int, body string) {
	if Hooks.ClassifyCalendarRemoteError != nil {
		return Hooks.ClassifyCalendarRemoteError(err)
	}
	return false, 0, ""
}

// SelectMaintainedAppVersion reads one version out of a Fleet-maintained app manifest.
func SelectMaintainedAppVersion(manifest []byte, slug, version string) (*MaintainedAppVersion, error) {
	if Hooks.SelectMaintainedAppVersion != nil {
		return Hooks.SelectMaintainedAppVersion(manifest, slug, version)
	}
	return nil, unavailable("Fleet-maintained apps")
}
