// SPDX-License-Identifier: AGPL-3.0-or-later

package headwind

import (
	"crypto/md5" //nolint:gosec // matches the client
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListDevices(t *testing.T) {
	sum := md5.Sum([]byte("s3cret")) //nolint:gosec
	wantPassword := strings.ToUpper(hex.EncodeToString(sum[:]))

	var logins, searches atomic.Int32
	var tokenGen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hmdm/rest/public/jwt/login":
			var creds map[string]string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&creds))
			if creds["login"] != "fleet" || creds["password"] != wantPassword {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			logins.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": "tok" + string(rune('0'+tokenGen.Add(1)))})
		case "/hmdm/rest/private/devices/search":
			searches.Add(1)
			// The first token is treated as expired, to exercise the renewal.
			if r.Header.Get("Authorization") != "Bearer tok2" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			var body map[string]int
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, 2, body["pageNum"])
			require.Equal(t, 50, body["pageSize"])
			_, _ = w.Write([]byte(`{"status":"OK","data":{"devices":{"totalItemsCount":51,"items":[
				{"id":7,"number":"pixel-7","description":"Jameson's phone","lastUpdate":1764340000000,
				 "serial":"SER7","androidVersion":"15","mdmMode":true,"info":{"model":"Pixel 7"},
				 "groups":[{"id":1,"name":"Phones"}]}]}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL + "/hmdm", Login: "fleet", Password: "s3cret"})
	page, err := c.ListDevices(t.Context(), 2, 50)
	require.NoError(t, err)
	require.EqualValues(t, 51, page.Total)
	require.Len(t, page.Devices, 1)
	d := page.Devices[0]
	require.Equal(t, 7, d.ID)
	require.Equal(t, "pixel-7", d.Number)
	require.Equal(t, "Pixel 7", d.Info.Model)
	require.Equal(t, "Phones", d.Groups[0].Name)
	require.EqualValues(t, 2, logins.Load(), "signs in again after a rejected token")
	require.EqualValues(t, 2, searches.Load())
}

func TestSignInFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := NewClient(Config{BaseURL: srv.URL, Login: "x", Password: "y"}).ListDevices(t.Context(), 1, 10)
	require.ErrorContains(t, err, "sign-in")
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("ZEPHYREX_HEADWIND_URL", "http://127.0.0.1:8080/hmdm/")
	t.Setenv("ZEPHYREX_HEADWIND_LOGIN", "fleet")
	t.Setenv("ZEPHYREX_HEADWIND_PASSWORD", "")
	_, ok := ConfigFromEnv()
	require.False(t, ok)
	t.Setenv("ZEPHYREX_HEADWIND_PASSWORD", "p")
	cfg, ok := ConfigFromEnv()
	require.True(t, ok)
	require.Equal(t, "http://127.0.0.1:8080/hmdm", cfg.BaseURL)
}
