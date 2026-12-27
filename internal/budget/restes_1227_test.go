// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"testing"

	"familycocon/internal/essai"
)

// Même dépense pour deux personnes (« Qui ? ») : deux opérations. La même
// personne deux fois de suite : un double envoi, une seule.
func TestDoubleEnvoiRegardeQui(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	marie.Get("/budget/nouvelle")
	for table, frequence := range map[string]string{"operations WHERE recurrence_id IS NULL": "", "recurrences": "mois"} {
		for i, x := range []struct {
			membre  string
			attendu int
		}{{"1", 1}, {"1", 1}, {"2", 2}, {"2", 2}, {"0", 3}, {"0", 3}} {
			marie.Post("/budget", map[string]string{"montant": "25", "categorie": "loisirs", "libelle": "Cinéma",
				"jour": essai.Maintenant().Format("2006-01-02"), "membre": x.membre, "frequence": frequence})
			var n int
			if err := a.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != x.attendu {
				t.Errorf("%s, envoi %d : %d, %d attendus (%v)", table, i+1, n, x.attendu, err)
			}
		}
	}
}
