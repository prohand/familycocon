// SPDX-License-Identifier: GPL-3.0-or-later

package poubelles

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Bac d'une fois par mois, pas ramassé un jour férié : 100 jours suffisent
// toujours pour trouver le prochain passage (45 ne suffisaient pas).
func TestRevueBacDuMois(t *testing.T) {
	for _, rythme := range []string{"mois1", "mois2", "mois3", "mois4", "mois5"} {
		for jour := int64(1); jour <= 7; jour++ {
			p := donnees.Poubelle{Nom: "Encombrants", Jour: jour, Rythme: rythme, Ferie: "annulee"}
			for du := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC); du.Year() < 2031; du = du.AddDate(0, 0, 3) {
				if len(collectes(p, du, du.AddDate(0, 0, 100), "france")) == 0 {
					t.Fatalf("%s, jour %d : rien trouvé à partir du %s", rythme, jour, du.Format(formatJour))
				}
			}
		}
	}
}
