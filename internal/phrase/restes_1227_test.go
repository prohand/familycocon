// SPDX-License-Identifier: GPL-3.0-or-later

package phrase

import (
	"testing"
	"time"
)

// « avant » devant un jour ou midi : l'échéance, jamais un titre qui finit
// par « avant ». Dans le doute, le texte reste entier.
func TestAvant(t *testing.T) {
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct{ texte, titre, date, heure string }{
		{"Taxe avant le 15", "Taxe", "2027-01-15", ""},
		{"Dossier avant vendredi", "Dossier", "2026-12-25", ""},
		{"Dossier avant demain", "Dossier", "2026-12-22", ""},
		{"Dossier avant demain soir", "Dossier", "2026-12-22", "19:00"},
		{"Appeler avant midi", "Appeler", "2026-12-21", "12:00"},
		{"Dossier avant ce week-end", "Dossier", "2026-12-26", ""},
		{"Dossier avant dans 3 jours", "Dossier avant dans 3 jours", "", ""},
		{"Appeler avant demain le plombier", "Appeler avant demain le plombier", "", ""},
	} {
		if x := Lire(c.texte, lundi, nil, Options{}); x.Titre != c.titre || x.Date != c.date || x.Heure != c.heure {
			t.Errorf("%q : %q %q %q", c.texte, x.Titre, x.Date, x.Heure)
		}
	}
}
