// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"crypto/rand"
	"encoding/hex"
)

// newUUID is a random version 4 UUID (RFC 9562), as Idempotency-Key takes it.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // the RFC 9562 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32], nil
}
