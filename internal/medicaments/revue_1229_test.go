// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Ajouté à 20:00:20 pour 20:00 : la prise est rappelée.
func TestRappelMemeMinute(t *testing.T) {
	le := func(h, m, s int) time.Time { return time.Date(2026, 12, 20, h, m, s, 0, time.UTC) }
	x := donnees.Medicament{Heures: "20:00", TousLes: 1, Du: "2026-12-20", CreeLe: le(20, 0, 20).Unix()}
	if _, h, ok := aRappeler(x, le(20, 0, 59)); !ok || h != "20:00" {
		t.Errorf("même minute : %q %v", h, ok)
	}
	x.CreeLe = le(20, 1, 0).Unix()
	if _, _, ok := aRappeler(x, le(20, 1, 30)); ok {
		t.Error("ajouté la minute d'après : rappelé quand même")
	}
}
