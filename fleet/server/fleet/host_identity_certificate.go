// SPDX-License-Identifier: AGPL-3.0-or-later

package fleet

import "time"

// HostIdentityCertificate is a row of host_identity_scep_certificates: a
// certificate fleetd holds in secure hardware and signs its requests with.
type HostIdentityCertificate struct {
	SerialNumber  uint64    `db:"serial"`
	HostID        *uint     `db:"host_id"`
	Name          string    `db:"name"`
	NotValidAfter time.Time `db:"not_valid_after"`
	PublicKeyRaw  []byte    `db:"public_key_raw"`
	CreatedAt     time.Time `db:"created_at"`
}
