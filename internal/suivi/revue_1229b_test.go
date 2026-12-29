// SPDX-License-Identifier: GPL-3.0-or-later

package suivi

import (
	"testing"
	"time"
)

func TestRevueAvant29Fevrier(t *testing.T) {
	d, f := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)
	if _, b, _, _ := avant("2028", d, f); b.Format("2006-01-02") != "2027-02-28" {
		t.Errorf("%s", b.Format("2006-01-02"))
	}
}
