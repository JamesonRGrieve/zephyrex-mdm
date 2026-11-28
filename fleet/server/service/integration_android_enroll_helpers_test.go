// SPDX-License-Identifier: AGPL-3.0-or-later

// zephyrex-mdm: moved unchanged out of integration_mdm_setup_experience_test.go,
// which needs a paid-feature extension, because core Android tests use it.

package service

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/fleetdm/fleet/v4/server/fleet"
	"github.com/fleetdm/fleet/v4/server/mdm/android"
	android_service "github.com/fleetdm/fleet/v4/server/mdm/android/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/androidmanagement/v1"
)

func (s *integrationMDMTestSuite) createAndEnrollAndroidDevice(t *testing.T, name string, teamID *uint, companyOwned bool) (host *fleet.Host, deviceInfo androidmanagement.Device, pubSubToken fleet.MDMConfigAsset) {
	ctx := t.Context()

	// get the required secrets to enroll an Android device
	secrets, err := s.ds.GetEnrollSecrets(ctx, teamID)
	require.NoError(t, err)
	require.Len(t, secrets, 1)

	assets, err := s.ds.GetAllMDMConfigAssetsByName(ctx, []fleet.MDMAssetName{fleet.MDMAssetAndroidPubSubToken}, nil)
	require.NoError(t, err)
	pubsubToken := assets[fleet.MDMAssetAndroidPubSubToken]
	require.NotEmpty(t, pubsubToken.Value)

	// enroll an Android device
	deviceID := createAndroidDeviceID(name)
	identifier := strings.ToUpper(uuid.New().String())
	deviceInfo = androidmanagement.Device{
		Name:                deviceID,
		EnrollmentTokenData: fmt.Sprintf(`{"EnrollSecret": "%s"}`, secrets[0].Secret),
	}
	var enrollmentMessage *android.PubSubMessage
	if companyOwned {
		enrollmentMessage = enrollmentMessageWithSerialNumber(t, deviceInfo, identifier)
	} else {
		enrollmentMessage = enrollmentMessageWithEnterpriseSpecificID(t, deviceInfo, identifier)
	}

	req := android_service.PubSubPushRequest{PubSubMessage: *enrollmentMessage}
	s.Do("POST", "/api/v1/fleet/android_enterprise/pubsub", &req, http.StatusOK, "token", string(pubsubToken.Value))

	var hosts listHostsResponse
	s.DoJSON("GET", "/api/latest/fleet/hosts", nil, http.StatusOK, &hosts, "query", identifier)
	require.Len(t, hosts.Hosts, 1)
	hostResp := hosts.Hosts[0]
	require.EqualValues(t, fleet.AndroidPlatform, hostResp.Host.Platform)

	if teamID != nil {
		require.NotNil(t, hostResp.Host.TeamID)
		require.EqualValues(t, *teamID, *hostResp.Host.TeamID)
	} else {
		require.Nil(t, hostResp.Host.TeamID)
	}

	return hostResp.Host, deviceInfo, pubsubToken
}
