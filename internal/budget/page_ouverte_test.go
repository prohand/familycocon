// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"net/http"
	"testing"

	"familycocon/internal/essai"
)

// Paul arrête la salle de sport pendant que Marie en corrige le libellé : elle
// ne repart pas (et n'écrit plus de dépense chaque mois).
func TestPageOuverteNeRelancePas(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/budget/nouvelle")
	marie.Post("/budget", map[string]string{"montant": "30", "categorie": "loisirs", "jour": essai.Maintenant().Format("2006-01-02"), "frequence": "mois", "libelle": "Sport"})
	_, page := marie.Get("/recurrences/1")
	paul.Get("/recurrences/1")
	if code, p := paul.Post("/recurrences/1/arreter", nil); code != 200 {
		t.Fatal(code, p)
	}
	v := essai.Formulaire(t, page, "/recurrences/1")
	v.Set("libelle", "Salle de sport")
	code, _ := marie.PostValeurs("/recurrences/1", v)
	lire := func() bool {
		t.Helper()
		l, err := a.Q.RecurrencesFamille(t.Context(), 1)
		if err != nil || len(l) != 1 {
			t.Fatal(err, l)
		}
		_, active := Prochaine(l[0])
		return active
	}
	if lire() || code != http.StatusConflict {
		t.Errorf("réponse %d ; repartie : %v (attendu 409, toujours arrêtée)", code, lire())
	}
	// Page rechargée : une nouvelle date, choisie exprès, la relance.
	_, page = marie.Get("/recurrences/1")
	v = essai.Formulaire(t, page, "/recurrences/1")
	v.Set("prochaine", essai.Maintenant().AddDate(0, 0, 40).Format("2006-01-02"))
	v.Set("fin", "")
	if code, p := marie.PostValeurs("/recurrences/1", v); code != 200 || !lire() {
		t.Errorf("relancer : %d\n%s", code, p)
	}
}
