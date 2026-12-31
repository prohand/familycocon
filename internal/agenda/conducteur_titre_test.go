// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// « Qui emmène cette fois ? » d'une fois renommée : la nouvelle dit son titre
// à elle, pas celui des autres fois.
func TestConducteurFoisDitSonTitre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 8).Format("2006-01-02")
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": essai.Maintenant().AddDate(0, 0, 1).Format("2006-01-02"),
		"heure_debut": "17:00", "repetition": "semaine", "membre_1": "1"})
	if code, p := marie.Post("/agenda/1/fois", map[string]string{"jour": jour, "titre": "Compétition à Lyon", "date": jour, "heure_debut": "08:00"}); code != 200 {
		t.Fatal(code, p)
	}
	code, page := marie.Post("/agenda/1/conducteur", map[string]string{"jour": jour, "conducteur": "1"})
	if code != 200 {
		t.Fatal(code)
	}
	var texte string
	if err := a.DB.QueryRow("SELECT texte FROM journal WHERE texte LIKE '%emmène%'").Scan(&texte); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(texte, "« Compétition à Lyon »") {
		t.Errorf("nouvelle : %s", texte)
	}
	if strings.Contains(page, "« Judo » ") {
		t.Error("le message affiché dit « Judo »")
	}
}
