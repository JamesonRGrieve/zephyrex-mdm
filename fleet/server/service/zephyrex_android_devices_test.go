// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"testing"
	"time"

	"github.com/fleetdm/fleet/v4/server/zephyrex/headwind"
	"github.com/stretchr/testify/require"
)

func TestToZephyrexAndroidDevice(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	mdm := true

	d := headwind.Device{ID: 3, Number: "pixel", Description: " Jameson's phone ", Serial: "S1",
		AndroidVersion: "15", MDMMode: &mdm, LastUpdate: now.Add(-time.Hour).UnixMilli()}
	d.Groups = append(d.Groups, struct {
		Name string `json:"name"`
	}{Name: "Phones"})
	got := toZephyrexAndroidDevice(d, now)
	require.Equal(t, 3, got.ID)
	require.Equal(t, "Jameson's phone", got.DisplayName)
	require.Equal(t, "pixel", got.Hostname)
	require.Equal(t, "android", got.Platform)
	require.Equal(t, "15", got.OSVersion)
	require.Equal(t, "S1", got.HardwareSerial)
	require.Equal(t, "online", got.Status)
	require.Equal(t, "On (company-owned)", got.MDM.EnrollmentStatus)
	require.NotNil(t, got.TeamName)
	require.Equal(t, "Phones", *got.TeamName)
	require.Equal(t, now.Add(-time.Hour), *got.SeenTime)

	got = toZephyrexAndroidDevice(headwind.Device{ID: 4, Number: "n", LastUpdate: now.Add(-48 * time.Hour).UnixMilli()}, now)
	require.Equal(t, "offline", got.Status)
	require.Equal(t, "n", got.DisplayName)
	require.Nil(t, got.TeamName)

	got = toZephyrexAndroidDevice(headwind.Device{ID: 5, LastUpdate: now.Add(-60 * 24 * time.Hour).UnixMilli()}, now)
	require.Equal(t, "missing", got.Status)

	got = toZephyrexAndroidDevice(headwind.Device{ID: 6}, now)
	require.Equal(t, "new", got.Status)
	require.Nil(t, got.SeenTime)
	require.Equal(t, "Pending", got.MDM.EnrollmentStatus)
}
