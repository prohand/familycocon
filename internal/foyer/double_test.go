// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// « C'est fait » et « Dans 1 mois » touchés sur une page déjà dépassée (deux
// téléphones, double envoi) : comptés une seule fois.
func TestEcheanceUneSeuleFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/vehicules")
	marie.Post("/vehicules", map[string]string{"nom": "Clio", "genre": "voiture"})
	jour := essai.Maintenant().AddDate(0, 0, 3).Format("2006-01-02")
	marie.Post("/suivi/vehicules/1/echeances", map[string]string{"libelle": "Vidange", "jour": jour, "repetition_mois": "12"})
	lire := func() (jour string, carnet int) {
		if err := a.DB.QueryRow("SELECT (SELECT jour FROM echeances), (SELECT count(*) FROM carnet)").Scan(&jour, &carnet); err != nil {
			t.Fatal(err)
		}
		return
	}
	for range 2 {
		marie.Post("/suivi/echeances/1/reporter", map[string]string{"vu": jour})
	}
	j, _ := lire()
	if j != suivi.AjouterMois(essai.Maintenant().AddDate(0, 0, 3), 1).Format("2006-01-02") {
		t.Errorf("reportée au %s", j)
	}
	avant := j
	for range 2 {
		marie.Post("/suivi/echeances/1/faite", map[string]string{"vu": avant, "jour": essai.Maintenant().Format("2006-01-02")})
	}
	if _, n := lire(); n != 1 {
		t.Errorf("%d lignes au carnet", n)
	}
}
