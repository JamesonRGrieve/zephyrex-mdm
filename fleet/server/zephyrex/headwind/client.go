// SPDX-License-Identifier: AGPL-3.0-or-later

// Package headwind is a client for the Headwind MDM server that runs beside Fleet in
// zephyrex-mdm and manages the Android devices. It signs in to Headwind's JWT API with a
// service account and reads its private REST API.
package headwind

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // Headwind's API takes the MD5 of the password; it is not used for security here.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fleetdm/fleet/v4/pkg/fleethttp"
)

// Config locates Headwind and the service account Fleet signs in with.
type Config struct {
	// BaseURL is Headwind's web application root, e.g. http://127.0.0.1:8080/hmdm.
	BaseURL string
	Login   string
	// Password is the account's plain password; the client sends its MD5 as Headwind expects.
	Password string
}

// ConfigFromEnv reads ZEPHYREX_HEADWIND_URL, ZEPHYREX_HEADWIND_LOGIN and ZEPHYREX_HEADWIND_PASSWORD.
// It returns false when Headwind isn't configured.
func ConfigFromEnv() (Config, bool) {
	c := Config{
		BaseURL:  strings.TrimRight(os.Getenv("ZEPHYREX_HEADWIND_URL"), "/"),
		Login:    os.Getenv("ZEPHYREX_HEADWIND_LOGIN"),
		Password: os.Getenv("ZEPHYREX_HEADWIND_PASSWORD"),
	}
	return c, c.BaseURL != "" && c.Login != "" && c.Password != ""
}

// ErrNotConfigured is returned when no Headwind server is configured.
var ErrNotConfigured = errors.New("headwind is not configured")

// Client talks to one Headwind server. It is safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client

	mu    sync.Mutex
	token string
}

// NewClient returns a client for cfg.
func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: fleethttp.NewClient(fleethttp.WithTimeout(30 * time.Second))}
}

// Device is the part of a Headwind device record that Fleet uses.
type Device struct {
	ID          int    `json:"id"`
	Number      string `json:"number"`
	Description string `json:"description"`
	// LastUpdate is when the device last reported, in Unix milliseconds; 0 if never.
	LastUpdate     int64  `json:"lastUpdate"`
	EnrollTime     int64  `json:"enrollTime"`
	Serial         string `json:"serial"`
	AndroidVersion string `json:"androidVersion"`
	MDMMode        *bool  `json:"mdmMode"`
	Info           *struct {
		Model          string `json:"model"`
		Serial         string `json:"serial"`
		AndroidVersion string `json:"androidVersion"`
	} `json:"info"`
	Groups []struct {
		Name string `json:"name"`
	} `json:"groups"`
}

// DevicePage is one page of devices with the total count.
type DevicePage struct {
	Devices []Device
	Total   int64
}

// ListDevices returns page (1-based) of perPage devices, ordered by Headwind's default.
func (c *Client) ListDevices(ctx context.Context, page, perPage int) (*DevicePage, error) {
	body := map[string]any{"pageNum": page, "pageSize": perPage}
	var resp struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Data    struct {
			Devices struct {
				Items           []Device `json:"items"`
				TotalItemsCount int64    `json:"totalItemsCount"`
			} `json:"devices"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/rest/private/devices/search", body, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "OK" {
		return nil, fmt.Errorf("headwind device search: %s %s", resp.Status, resp.Message)
	}
	return &DevicePage{Devices: resp.Data.Devices.Items, Total: resp.Data.Devices.TotalItemsCount}, nil
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.bearer(ctx, attempt > 0)
		if err != nil {
			return err
		}
		status, err := c.send(ctx, method, path, token, in, out)
		if err != nil {
			return err
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			continue // token expired or revoked: sign in again once
		}
		if status >= 300 {
			return fmt.Errorf("headwind %s %s: HTTP %d", method, path, status)
		}
		return nil
	}
	return fmt.Errorf("headwind %s %s: not authorized", method, path)
}

func (c *Client) bearer(ctx context.Context, renew bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && !renew {
		return c.token, nil
	}
	sum := md5.Sum([]byte(c.cfg.Password)) //nolint:gosec // see import
	creds := map[string]string{"login": c.cfg.Login, "password": strings.ToUpper(hex.EncodeToString(sum[:]))}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	status, err := c.send(ctx, http.MethodPost, "/rest/public/jwt/login", "", creds, &tok)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK || tok.IDToken == "" {
		return "", fmt.Errorf("headwind sign-in as %q failed: HTTP %d", c.cfg.Login, status)
	}
	c.token = tok.IDToken
	return c.token, nil
}

func (c *Client) send(ctx context.Context, method, path, token string, in, out any) (int, error) {
	var reqBody io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, reqBody)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, res.Body)
		return res.StatusCode, nil
	}
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			return res.StatusCode, fmt.Errorf("decode headwind %s: %w", path, err)
		}
	}
	return res.StatusCode, nil
}
