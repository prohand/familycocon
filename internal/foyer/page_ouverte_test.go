// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// Marie corrige le libellé de la vidange pendant que Paul la note faite : la
// prochaine reste dans un an, elle ne redevient pas en retard.
func TestPageOuverteGardeLEcheanceFaite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	auj := essai.Maintenant()
	jour := auj.AddDate(0, 0, -3).Format("2006-01-02")
	marie.Get("/vehicules/nouveau")
	marie.Post("/vehicules", map[string]string{"nom": "Kangoo", "genre": "voiture"})
	marie.Post("/suivi/vehicules/1/echeances", map[string]string{"libelle": "Vidange", "jour": jour, "repetition_mois": "12"})
	_, page := marie.Get("/vehicules/1")
	paul.Get("/vehicules/1")
	if code, p := paul.Post("/suivi/echeances/1/faite", map[string]string{"vu": jour, "jour": auj.Format("2006-01-02")}); code != 200 {
		t.Fatal(code, p)
	}
	v := essai.Formulaire(t, page, "/suivi/echeances/1")
	v.Set("libelle", "Vidange et filtre")
	if code, p := marie.PostValeurs("/suivi/echeances/1", v); code != 200 {
		t.Fatal(code, p)
	}
	var libelle, prochaine string
	lire := func() {
		t.Helper()
		if err := a.DB.QueryRow("SELECT libelle, jour FROM echeances").Scan(&libelle, &prochaine); err != nil {
			t.Fatal(err)
		}
	}
	lire()
	if attendu := suivi.AjouterMois(auj, 12).Format("2006-01-02"); prochaine != attendu || libelle != "Vidange et filtre" {
		t.Errorf("%s : prochaine le %s, attendu le %s", libelle, prochaine, attendu)
	}
	// Date changée exprès : elle est prise.
	_, page = marie.Get("/vehicules/1")
	v = essai.Formulaire(t, page, "/suivi/echeances/1")
	v.Set("jour", auj.AddDate(0, 0, 40).Format("2006-01-02"))
	marie.PostValeurs("/suivi/echeances/1", v)
	if lire(); prochaine != auj.AddDate(0, 0, 40).Format("2006-01-02") {
		t.Errorf("date choisie non prise : %s", prochaine)
	}
}
