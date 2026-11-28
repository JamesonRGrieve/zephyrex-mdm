// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"

	"github.com/fleetdm/fleet/v4/server/contexts/ctxerr"
	"github.com/fleetdm/fleet/v4/server/fleet"
)

// Just-in-time provisioning of SSO users. Upstream ships this only in its
// proprietary tier; zephyrex-mdm provides it in the core, driven by the
// documented sso_settings.enable_jit_provisioning setting and the
// FLEET_JIT_USER_ROLE_* SAML attributes (fleet.RolesFromSSOAttributes).

// jitProvisionSSOUser creates the account for an SSO login with no matching
// user. It returns nil, nil when JIT provisioning is disabled.
func (svc *Service) jitProvisionSSOUser(ctx context.Context, auth fleet.Auth) (*fleet.User, error) {
	appConfig, err := svc.ds.AppConfig(ctx)
	if err != nil {
		return nil, ctxerr.Wrap(ctx, err, "get app config for sso jit")
	}
	if appConfig.SSOSettings == nil || !appConfig.SSOSettings.EnableJITProvisioning {
		return nil, nil
	}

	roles, _, err := fleet.RolesFromSSOAttributes(auth.AssertionAttributes())
	if err != nil {
		return nil, ctxerr.Wrap(ctx, fleet.NewAuthFailedError(err.Error()), "parse sso jit roles")
	}

	name := auth.UserDisplayName()
	if name == "" {
		name = auth.UserID()
	}
	user := &fleet.User{
		Name:       name,
		Email:      auth.UserID(),
		SSOEnabled: true,
		Teams:      []fleet.UserTeam{},
	}
	if err := user.SetFakePassword(svc.config.Auth.SaltKeySize, svc.config.Auth.BcryptCost); err != nil {
		return nil, ctxerr.Wrap(ctx, err, "set sso jit stand-in password")
	}
	if roles.IsSet() {
		applySSORoles(user, roles)
	} else {
		user.GlobalRole = new(fleet.RoleObserver)
	}

	user, err = svc.ds.NewUser(ctx, user)
	if err != nil {
		return nil, ctxerr.Wrap(ctx, err, "create sso jit user")
	}
	if err := svc.NewActivity(ctx, user, fleet.ActivityTypeUserAddedBySSO{}); err != nil {
		return nil, ctxerr.Wrap(ctx, err, "create sso jit activity")
	}
	return user, nil
}

// syncSSOUserRoles updates an existing SSO user's roles from the login's role
// attributes when JIT provisioning is on. Without role attributes nothing changes.
func (svc *Service) syncSSOUserRoles(ctx context.Context, user *fleet.User, auth fleet.Auth) error {
	appConfig, err := svc.ds.AppConfig(ctx)
	if err != nil {
		return ctxerr.Wrap(ctx, err, "get app config for sso role sync")
	}
	if appConfig.SSOSettings == nil || !appConfig.SSOSettings.EnableJITProvisioning {
		return nil
	}
	roles, _, err := fleet.RolesFromSSOAttributes(auth.AssertionAttributes())
	if err != nil {
		return ctxerr.Wrap(ctx, fleet.NewAuthFailedError(err.Error()), "parse sso jit roles")
	}
	if !roles.IsSet() {
		return nil
	}
	applySSORoles(user, roles)
	if err := svc.ds.SaveUser(ctx, user); err != nil {
		return ctxerr.Wrap(ctx, err, "save sso jit roles")
	}
	return nil
}

func applySSORoles(user *fleet.User, roles fleet.SSORolesInfo) {
	if roles.Global != nil {
		user.GlobalRole = new(*roles.Global)
		user.Teams = []fleet.UserTeam{}
		return
	}
	user.GlobalRole = nil
	user.Teams = make([]fleet.UserTeam, 0, len(roles.Teams))
	for _, tr := range roles.Teams {
		user.Teams = append(user.Teams, fleet.UserTeam{Team: fleet.Team{ID: tr.ID}, Role: tr.Role})
	}
}
