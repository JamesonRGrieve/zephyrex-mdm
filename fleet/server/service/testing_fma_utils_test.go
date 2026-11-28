// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build zephyrex_ee

// zephyrex-mdm: moved out of testing_utils_test.go unchanged; it serves
// Fleet-maintained app manifests, a paid feature (see docs/divergence.md).

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	ma "github.com/fleetdm/fleet/v4/ee/maintained-apps"
	"github.com/fleetdm/fleet/v4/server/dev_mode"
	"github.com/fleetdm/fleet/v4/server/fleet"
	maintained_apps "github.com/fleetdm/fleet/v4/server/mdm/maintainedapps"
	"github.com/stretchr/testify/require"
)

type fmaTestState struct {
	version        string
	installerBytes []byte
	sha256         string
	installerPath  string
	patchQuery     string
	// installScript is the manifest install script content. Defaults to a
	// placeholder when empty; set it to vary the script across builds (a real FMA
	// script embeds the versioned installer filename, so a rebuild changes it).
	installScript string
	// installerDelay holds each installer download for this long, standing in for a slow but reachable CDN.
	installerDelay time.Duration
	// noCheckSHA publishes Homebrew's no_check sentinel instead of the computed
	// digest, the way a cask without a hash does. sha256 still holds the real
	// digest of installerBytes so assertions can compare against it.
	noCheckSHA bool
	// contentDisposition stands in for a vendor whose download URL carries no filename.
	contentDisposition string
}

func (s *fmaTestState) ComputeSHA(b []byte) {
	h := sha256.New()
	h.Write(b)
	s.sha256 = hex.EncodeToString(h.Sum(nil))
}

// startFMAServers returns a func reporting how many installer downloads have
// been served for an installerPath, so a test can assert that a re-apply moved
// no bytes.
func startFMAServers(t *testing.T, ds fleet.Datastore, states map[string]*fmaTestState) func(installerPath string) int {
	if len(states) == 0 {
		states = make(map[string]*fmaTestState, 1)
		states["/zoom/windows.json"] = &fmaTestState{
			version:        "1.0",
			installerBytes: []byte("xyz"),
			installerPath:  "/zoom.msi",
		}
	}

	for _, state := range states {
		state.ComputeSHA(state.installerBytes)
	}
	var downloadMu sync.Mutex
	downloads := make(map[string]int)

	// Mock installer server — routes by path to serve per-FMA bytes. The lookup
	// happens per request so a test can change a state's installerPath or bytes
	// between applies (recomputing sha256) without restarting the server.
	installerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloadMu.Lock()
		defer downloadMu.Unlock()

		for _, state := range states {
			if state.installerPath == r.URL.Path {
				downloads[r.URL.Path]++
				if state.contentDisposition != "" {
					w.Header().Set("Content-Disposition", state.contentDisposition)
				}
				if state.installerDelay > 0 {
					select {
					case <-time.After(state.installerDelay):
					case <-r.Context().Done():
						return
					}
				}
				_, _ = w.Write(state.installerBytes)
				return
			}
		}
		http.NotFound(w, r)
	}))

	// Locate the repo's apps.json so the manifest server can serve it.
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("could not locate myself to serve apps.json file")
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))
	appsJSONPath := filepath.Join(repoRoot, "ee", "maintained-apps", "outputs", "apps.json")

	manifestServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/apps.json" {
			b, err := os.ReadFile(appsJSONPath)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
			return
		}

		var state *fmaTestState
		state, found := states[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}

		manifestSHA := state.sha256
		if state.noCheckSHA {
			manifestSHA = "no_check"
		}

		versions := []*ma.FMAManifestApp{
			{
				Version: state.version,
				Queries: ma.FMAQueries{
					Exists:  "SELECT 1 FROM osquery_info;",
					Patched: state.patchQuery,
				},
				InstallerURL:       installerServer.URL + state.installerPath,
				InstallScriptRef:   "foobaz",
				UninstallScriptRef: "foobaz",
				SHA256:             manifestSHA,
				DefaultCategories:  []string{"Productivity"},
			},
		}
		installScript := state.installScript
		if installScript == "" {
			installScript = "Hello World!"
		}
		manifest := ma.FMAManifestFile{
			Versions: versions,
			Refs:     map[string]string{"foobaz": installScript},
		}
		require.NoError(t, json.NewEncoder(w).Encode(manifest))
	}))
	t.Cleanup(func() {
		manifestServer.Close()
		installerServer.Close()
	})
	dev_mode.SetOverride("FLEET_DEV_MAINTAINED_APPS_BASE_URL", manifestServer.URL, t)
	dev_mode.SetOverride("FLEET_DEV_MAINTAINED_APPS_FALLBACK_BASE_URL", manifestServer.URL, t)

	require.NoError(t, maintained_apps.SyncAppsList(t.Context(), ds))

	return func(installerPath string) int {
		downloadMu.Lock()
		defer downloadMu.Unlock()
		return downloads[installerPath]
	}
}
