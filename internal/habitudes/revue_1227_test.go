// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Créée pendant la minute de son rappel (20:00:40 pour 20:00) : il part.
func TestRappelMinuteDeCreation(t *testing.T) {
	soir := time.Date(2026, 12, 21, 20, 1, 0, 0, time.UTC)
	cree := func(s int) int64 { return time.Date(2026, 12, 21, 20, 0, s, 0, time.UTC).Unix() }
	if !rappelDu("jour", "20:00", cree(40), soir) {
		t.Error("rappel perdu")
	}
	if rappelDu("jour", "20:00", cree(60), soir) {
		t.Error("rappel d'une heure passée avant la création")
	}
}

// Un jour à venir n'est pas « pas fait ».
func TestJourAVenir(t *testing.T) {
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	l := calculer(donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: 1}, passe{}, lundi, time.UTC)
	for _, j := range l.Mois {
		if j.AVenir && strings.Contains(j.Texte, "pas fait") {
			t.Fatalf("jour à venir : %q", j.Texte)
		}
	}
}
