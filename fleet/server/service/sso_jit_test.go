// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"
	"testing"
	"time"

	"github.com/fleetdm/fleet/v4/server/fleet"
	"github.com/fleetdm/fleet/v4/server/mock"
	"github.com/stretchr/testify/require"
)

type stubSSOAuth struct {
	email, name string
	attrs       []fleet.SAMLAttribute
}

func (a stubSSOAuth) UserID() string                             { return a.email }
func (a stubSSOAuth) UserDisplayName() string                    { return a.name }
func (a stubSSOAuth) AssertionAttributes() []fleet.SAMLAttribute { return a.attrs }
func (a stubSSOAuth) AssertionID() string                        { return "id" }
func (a stubSSOAuth) AssertionNotOnOrAfter() time.Time           { return time.Now().Add(time.Minute) }

func TestApplySSORoles(t *testing.T) {
	user := &fleet.User{GlobalRole: new(fleet.RoleObserver)}
	applySSORoles(user, fleet.SSORolesInfo{Teams: []fleet.TeamRole{{ID: 3, Role: fleet.RoleMaintainer}}})
	require.Nil(t, user.GlobalRole)
	require.Len(t, user.Teams, 1)
	require.Equal(t, uint(3), user.Teams[0].ID)
	require.Equal(t, fleet.RoleMaintainer, user.Teams[0].Role)

	applySSORoles(user, fleet.SSORolesInfo{Global: new(fleet.RoleAdmin)})
	require.Equal(t, fleet.RoleAdmin, *user.GlobalRole)
	require.Empty(t, user.Teams)
}

func TestJITProvisionSSOUserDisabled(t *testing.T) {
	ds := new(mock.Store)
	ds.AppConfigFunc = func(ctx context.Context) (*fleet.AppConfig, error) {
		return &fleet.AppConfig{SSOSettings: &fleet.SSOSettings{EnableSSO: true}}, nil
	}
	ds.NewUserFunc = func(ctx context.Context, user *fleet.User) (*fleet.User, error) {
		t.Fatal("must not create a user with JIT provisioning off")
		return nil, nil
	}
	svc := &Service{ds: ds}

	user, err := svc.jitProvisionSSOUser(t.Context(), stubSSOAuth{email: "a@example.com"})
	require.NoError(t, err)
	require.Nil(t, user)

	// Role sync is a no-op too.
	existing := &fleet.User{GlobalRole: new(fleet.RoleObserver)}
	require.NoError(t, svc.syncSSOUserRoles(t.Context(), existing, stubSSOAuth{
		attrs: []fleet.SAMLAttribute{{Name: "FLEET_JIT_USER_ROLE_GLOBAL", Values: []fleet.SAMLAttributeValue{{Value: "admin"}}}},
	}))
	require.Equal(t, fleet.RoleObserver, *existing.GlobalRole)
}

func TestSyncSSOUserRolesEnabled(t *testing.T) {
	ds := new(mock.Store)
	ds.AppConfigFunc = func(ctx context.Context) (*fleet.AppConfig, error) {
		return &fleet.AppConfig{SSOSettings: &fleet.SSOSettings{EnableSSO: true, EnableJITProvisioning: true}}, nil
	}
	var saved *fleet.User
	ds.SaveUserFunc = func(ctx context.Context, user *fleet.User) error {
		saved = user
		return nil
	}
	svc := &Service{ds: ds}

	// No role attributes: nothing changes and nothing is saved.
	existing := &fleet.User{GlobalRole: new(fleet.RoleObserver)}
	require.NoError(t, svc.syncSSOUserRoles(t.Context(), existing, stubSSOAuth{}))
	require.Nil(t, saved)

	require.NoError(t, svc.syncSSOUserRoles(t.Context(), existing, stubSSOAuth{
		attrs: []fleet.SAMLAttribute{{Name: "FLEET_JIT_USER_ROLE_GLOBAL", Values: []fleet.SAMLAttributeValue{{Value: "admin"}}}},
	}))
	require.NotNil(t, saved)
	require.Equal(t, fleet.RoleAdmin, *saved.GlobalRole)
}
