// SPDX-License-Identifier: GPL-3.0-or-later

package nounou

import (
	"testing"
	"time"
)

// Départ à 2 h 30 le lendemain du passage à l'heure d'été : cette heure
// n'existe pas la veille.
func TestRevueMinutesHeureEte(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		jour, de, a string
		veut        int
	}{
		{"2026-03-29", "20:00", "02:30", 390}, {"2026-03-29", "20:00", "01:30", 330},
		{"2026-03-28", "20:00", "03:30", 390},                                 // la nuit même : une heure de moins
		{"2026-10-24", "20:00", "03:30", 510},                                 // une heure de plus
		{"2026-06-10", "08:30", "17:00", 510}, {"2026-06-10", "08:30", "", 0}, // pas encore partie
	} {
		if n := minutes(x.jour, x.de, x.a, paris); n != x.veut {
			t.Errorf("%s %s → %s : %d, attendu %d", x.jour, x.de, x.a, n, x.veut)
		}
	}
}
