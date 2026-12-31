// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un prélèvement régulier déjà écrit, repoussé au mois prochain (« la banque
// le prend le 2 ») : il quitte le mois en cours, « Les prochains mois » doit
// le montrer dans l'autre, comme la page de ce mois.
func TestProchainsMoisAvecPrelevementRepousse(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	debut, _ := mois(auj)
	suivant := debut.AddDate(0, 1, 1) // le 2 du mois prochain
	if code, p := marie.Post("/budget", map[string]string{"compte": "commun", "categorie": "logement", "montant": "123,45",
		"libelle": "Assurance", "jour": auj.Format("2006-01-02"), "debut": auj.Format("2006-01-02"), "frequence": "annee"}); code != 200 {
		t.Fatal(code, p)
	}
	marie.Get("/budget")
	var id int64
	if err := a.DB.QueryRow("SELECT id FROM operations WHERE recurrence_id IS NOT NULL").Scan(&id); err != nil {
		t.Fatal(err)
	}
	total := func() string {
		_, p := marie.Get("/budget/prochains?compte=commun")
		_, p, _ = strings.Cut(p, "Sur 12 mois")
		p, _, _ = strings.Cut(p, "</tr>")
		return p
	}
	if x := total(); !strings.Contains(x, "123,45") {
		t.Fatalf("avant : %s", x)
	}
	if code, p := marie.Post("/budget/"+strconv.FormatInt(id, 10), map[string]string{"compte": "commun", "categorie": "logement", "montant": "123,45",
		"libelle": "Assurance", "jour": suivant.Format("2006-01-02")}); code != 200 {
		t.Fatal(code, p)
	}
	if _, p := marie.Get("/budget?compte=commun&mois=" + suivant.Format("2006-01")); !strings.Contains(p, "123,45") {
		t.Fatal("la page du mois prochain ne montre pas le prélèvement")
	}
	if x := total(); !strings.Contains(x, "123,45") {
		t.Errorf("le prélèvement repoussé n'est plus dans aucun mois : %s", x)
	}
}
