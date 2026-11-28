// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orbitext holds orbit's optional-feature extension points. Upstream
// wires these from its proprietary ee/ tree; here an extension package fills
// Hooks from its init function. Every hook is optional, and orbit refuses the
// matching flag when its hook is absent.
package orbitext

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"net/url"

	httpsig "github.com/remitly-oss/httpsig-go"
	"github.com/rs/zerolog"
)

// ErrUnavailable is returned when a flag needs an extension this build lacks.
var ErrUnavailable = errors.New("feature not available in this build")

// ErrSecureHWUnavailable is wrapped by SetupHostIdentity when the host has no
// usable secure hardware (TPM 2.0 or Secure Enclave).
var ErrSecureHWUnavailable = errors.New("secure hardware unavailable")

// ECCAlgorithm is the curve of a hardware-held signing key.
type ECCAlgorithm int

const (
	ECCAlgorithmP256 ECCAlgorithm = iota + 1
	ECCAlgorithmP384
)

// Signer is a hardware-held key that signs HTTP requests.
type Signer interface {
	crypto.Signer
	ECCAlgorithm() ECCAlgorithm
}

// HostIdentityOptions is what orbit passes when setting up its identity certificate.
type HostIdentityOptions struct {
	RootDir          string
	SCEPURL          string
	EnrollSecret     string
	CommonName       string
	FleetCertificate string
	Insecure         bool
	Logger           zerolog.Logger
	// Restart asks orbit to restart, e.g. after the certificate is renewed.
	Restart func(reason string)
}

// HostIdentity is an identity certificate with its hardware-held key.
type HostIdentity struct {
	Certificate     *x509.Certificate
	CertificatePath string
	Signer          Signer
	// Close releases the key.
	Close func()
}

// SigningProxy is a localhost proxy that signs osquery's requests to Fleet.
type SigningProxy interface {
	URL() *url.URL
	CertificatePath() string
	Serve() error
	Close() error
}

// Hooks are the extension points.
var Hooks struct {
	SetupHostIdentity func(ctx context.Context, opts HostIdentityOptions) (*HostIdentity, error)
	NewSigningProxy   func(dir, fleetURL, fleetCertificate string, insecure bool, signer *httpsig.Signer) (SigningProxy, error)
}

// SetupHostIdentity issues or loads orbit's identity certificate.
func SetupHostIdentity(ctx context.Context, opts HostIdentityOptions) (*HostIdentity, error) {
	if Hooks.SetupHostIdentity == nil || Hooks.NewSigningProxy == nil {
		return nil, ErrUnavailable
	}
	return Hooks.SetupHostIdentity(ctx, opts)
}

// NewSigningProxy starts the signing proxy for osquery.
func NewSigningProxy(dir, fleetURL, fleetCertificate string, insecure bool, signer *httpsig.Signer) (SigningProxy, error) {
	if Hooks.NewSigningProxy == nil {
		return nil, ErrUnavailable
	}
	return Hooks.NewSigningProxy(dir, fleetURL, fleetCertificate, insecure, signer)
}
