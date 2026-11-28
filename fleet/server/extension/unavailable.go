// SPDX-License-Identifier: AGPL-3.0-or-later

package extension

import (
	"context"
	"crypto/x509"
	"time"

	"github.com/fleetdm/fleet/v4/server/fleet"
)

// Stand-ins for absent extensions. Each method fails with ErrUnavailable.

type noSCEPConfig struct{}

func (noSCEPConfig) ValidateNDESSCEPAdminURL(context.Context, fleet.NDESSCEPProxyCA) error {
	return unavailable("NDES SCEP")
}

func (noSCEPConfig) GetNDESSCEPChallenge(context.Context, fleet.NDESSCEPProxyCA) (string, error) {
	return "", unavailable("NDES SCEP")
}

func (noSCEPConfig) ValidateSCEPURL(context.Context, string) error {
	return unavailable("custom SCEP")
}

func (noSCEPConfig) ValidateSmallstepChallengeURL(context.Context, fleet.SmallstepSCEPProxyCA) error {
	return unavailable("Smallstep SCEP")
}

func (noSCEPConfig) GetSmallstepSCEPChallenge(context.Context, fleet.SmallstepSCEPProxyCA) (string, error) {
	return "", unavailable("Smallstep SCEP")
}

type noDigiCert struct{}

func (noDigiCert) VerifyProfileID(context.Context, fleet.DigiCertCA) error {
	return unavailable("DigiCert")
}

func (noDigiCert) GetCertificate(context.Context, fleet.DigiCertCA) (*fleet.DigiCertCertificate, error) {
	return nil, unavailable("DigiCert")
}

type noEJBCA struct{}

func (noEJBCA) VerifyConnection(context.Context, fleet.EJBCA) error {
	return unavailable("EJBCA")
}

func (noEJBCA) GetCertificate(context.Context, fleet.EJBCA) (*fleet.EJBCACertificate, error) {
	return nil, unavailable("EJBCA")
}

type noEST struct{}

func (noEST) ValidateESTURL(context.Context, fleet.ESTProxyCA) error {
	return unavailable("EST")
}

func (noEST) GetCertificate(context.Context, fleet.ESTProxyCA, string) (*fleet.ESTCertificate, error) {
	return nil, unavailable("EST")
}

type noGoogleCAS struct{}

func (noGoogleCAS) VerifyCAPool(context.Context, fleet.GoogleCASCA) error {
	return unavailable("Google CAS")
}

func (noGoogleCAS) IssueCertificate(context.Context, fleet.GoogleCASCA, *x509.CertificateRequest) (*x509.Certificate, error) {
	return nil, unavailable("Google CAS")
}

type noCalendar struct{}

func (noCalendar) Configure(string) error { return unavailable("calendar") }

func (noCalendar) CreateEvent(time.Time, fleet.CalendarGenBodyFn, fleet.CalendarCreateEventOpts) (*fleet.CalendarEvent, error) {
	return nil, unavailable("calendar")
}

func (noCalendar) GetAndUpdateEvent(*fleet.CalendarEvent, fleet.CalendarGenBodyFn, fleet.CalendarGetAndUpdateEventOpts) (*fleet.CalendarEvent, bool, error) {
	return nil, false, unavailable("calendar")
}

func (noCalendar) UpdateEventBody(*fleet.CalendarEvent, fleet.CalendarGenBodyFn) (string, error) {
	return "", unavailable("calendar")
}

func (noCalendar) DeleteEvent(*fleet.CalendarEvent) error { return unavailable("calendar") }

func (noCalendar) StopEventChannel(*fleet.CalendarEvent) error { return unavailable("calendar") }

func (noCalendar) Get(*fleet.CalendarEvent, string) (interface{}, error) {
	return nil, unavailable("calendar")
}
