// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"testing"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// Le même voyage envoyé deux fois (réseau coupé après le premier envoi, on
// touche de nouveau « Ajouter ») : un seul voyage, une seule absence.
func TestVoyageEnvoyeDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 5).Format("2006-01-02")
	f := map[string]string{"nom": "Bretagne", "du": jour, "au": jour, "voyageur": "1"}
	marie.Post("/voyages", f)
	marie.Post("/voyages", f)
	for _, table := range []string{"voyages", "absences", "journal"} {
		var n int
		if err := a.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s : %d lignes (%v), attendu 1", table, n, err)
		}
	}
}
