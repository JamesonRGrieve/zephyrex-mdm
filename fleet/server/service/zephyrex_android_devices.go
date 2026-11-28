// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/fleetdm/fleet/v4/server/contexts/ctxerr"
	"github.com/fleetdm/fleet/v4/server/fleet"
	"github.com/fleetdm/fleet/v4/server/zephyrex/headwind"
)

// zephyrex-mdm: Android devices are managed by the Headwind MDM server that runs beside
// Fleet. GET /api/v1/zephyrex/android/devices reads them from Headwind and returns them in
// Fleet-host-like fields, so a client (the Frappe bridge) maps both engines to one shape.
// The contract is docs/api.md at the repository root.

const (
	zephyrexAndroidDefaultPerPage = 100
	zephyrexAndroidMaxPerPage     = 500
	// A device that reported within this window is online.
	zephyrexAndroidOnlineWindow = 2 * time.Hour
	// A device silent for longer than this is missing.
	zephyrexAndroidMissingAfter = 30 * 24 * time.Hour
)

var (
	headwindClientOnce sync.Once
	headwindClient     *headwind.Client
)

// headwindFromEnv returns the Headwind client configured by ZEPHYREX_HEADWIND_*, or nil.
func headwindFromEnv() *headwind.Client {
	headwindClientOnce.Do(func() {
		if cfg, ok := headwind.ConfigFromEnv(); ok {
			headwindClient = headwind.NewClient(cfg)
		}
	})
	return headwindClient
}

type listZephyrexAndroidDevicesRequest struct {
	Page    int `query:"page,optional"`
	PerPage int `query:"per_page,optional"`
}

type zephyrexAndroidDeviceMDM struct {
	EnrollmentStatus string `json:"enrollment_status"`
}

type zephyrexAndroidDevice struct {
	ID             int                      `json:"id"`
	DisplayName    string                   `json:"display_name"`
	ComputerName   string                   `json:"computer_name"`
	Hostname       string                   `json:"hostname"`
	Platform       string                   `json:"platform"`
	OSVersion      string                   `json:"os_version"`
	HardwareSerial string                   `json:"hardware_serial"`
	HardwareModel  string                   `json:"hardware_model"`
	Status         string                   `json:"status"`
	SeenTime       *time.Time               `json:"seen_time"`
	MDM            zephyrexAndroidDeviceMDM `json:"mdm"`
	TeamName       *string                  `json:"team_name"`
}

type listZephyrexAndroidDevicesResponse struct {
	Devices []zephyrexAndroidDevice `json:"devices"`
	Err     error                   `json:"error,omitempty"`
}

func (r listZephyrexAndroidDevicesResponse) Error() error { return r.Err }

func listZephyrexAndroidDevicesEndpoint(ctx context.Context, request interface{}, svc fleet.Service) (fleet.Errorer, error) {
	req := request.(*listZephyrexAndroidDevicesRequest)
	core, ok := svc.(interface {
		listZephyrexAndroidDevices(ctx context.Context, page, perPage int) ([]zephyrexAndroidDevice, error)
	})
	if !ok {
		return listZephyrexAndroidDevicesResponse{Err: ctxerr.New(ctx, "android device listing needs the core service")}, nil
	}
	devices, err := core.listZephyrexAndroidDevices(ctx, req.Page, req.PerPage)
	if err != nil {
		return listZephyrexAndroidDevicesResponse{Err: err}, nil
	}
	return listZephyrexAndroidDevicesResponse{Devices: devices}, nil
}

func (svc *Service) listZephyrexAndroidDevices(ctx context.Context, page, perPage int) ([]zephyrexAndroidDevice, error) {
	// Same permission as listing hosts.
	if err := svc.authz.Authorize(ctx, &fleet.Host{}, fleet.ActionList); err != nil {
		return nil, err
	}
	client := headwindFromEnv()
	if client == nil {
		return nil, ctxerr.Wrap(ctx, &fleet.BadRequestError{Message: "Android management (Headwind) is not configured on this server"})
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = zephyrexAndroidDefaultPerPage
	}
	if perPage > zephyrexAndroidMaxPerPage {
		perPage = zephyrexAndroidMaxPerPage
	}
	result, err := client.ListDevices(ctx, page, perPage)
	if err != nil {
		return nil, ctxerr.Wrap(ctx, err, "list headwind devices")
	}
	now := time.Now()
	devices := make([]zephyrexAndroidDevice, 0, len(result.Devices))
	for _, d := range result.Devices {
		devices = append(devices, toZephyrexAndroidDevice(d, now))
	}
	return devices, nil
}

func toZephyrexAndroidDevice(d headwind.Device, now time.Time) zephyrexAndroidDevice {
	out := zephyrexAndroidDevice{
		ID:             d.ID,
		DisplayName:    d.Number,
		ComputerName:   d.Number,
		Hostname:       d.Number,
		Platform:       "android",
		OSVersion:      d.AndroidVersion,
		HardwareSerial: d.Serial,
		MDM:            zephyrexAndroidDeviceMDM{EnrollmentStatus: "Pending"},
	}
	if desc := strings.TrimSpace(d.Description); desc != "" {
		out.DisplayName = desc
	}
	if d.Info != nil {
		out.HardwareModel = d.Info.Model
		if out.OSVersion == "" {
			out.OSVersion = d.Info.AndroidVersion
		}
		if out.HardwareSerial == "" {
			out.HardwareSerial = d.Info.Serial
		}
	}
	if len(d.Groups) > 0 {
		out.TeamName = &d.Groups[0].Name
	}
	switch {
	case d.LastUpdate <= 0:
		out.Status = "new"
	default:
		seen := time.UnixMilli(d.LastUpdate).UTC()
		out.SeenTime = &seen
		out.MDM.EnrollmentStatus = "On (manual)"
		if d.MDMMode != nil && *d.MDMMode {
			out.MDM.EnrollmentStatus = "On (company-owned)"
		}
		switch age := now.Sub(seen); {
		case age <= zephyrexAndroidOnlineWindow:
			out.Status = "online"
		case age <= zephyrexAndroidMissingAfter:
			out.Status = "offline"
		default:
			out.Status = "missing"
		}
	}
	return out
}
