// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Nouveau montant dont la date est arrivée : la ligne et la moyenne le disent.
func TestRevueNouveauPrixRecurrences(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	marie.Get("/budget/nouvelle")
	marie.Post("/budget", map[string]string{"montant": "1200", "categorie": "assurances", "jour": jour(75), "frequence": "annee", "libelle": "Assurance"})
	if _, err := a.DB.Exec("UPDATE recurrences SET nouveau_montant = 240000, nouveau_le = ?", jour(-10)); err != nil {
		t.Fatal(err)
	}
	_, p := marie.Get("/budget/recurrences")
	p = strings.NewReplacer("\u202f", " ", "\u00a0", " ").Replace(p)
	_, p, _ = strings.Cut(p, "Chaque mois, en moyenne")
	if strings.Contains(p, "100,00") || !strings.Contains(p, "200,00") || !strings.Contains(p, "2 400,00") || strings.Contains(p, "📅") {
		t.Errorf("moyenne : ancien prix (100,00 au lieu de 200,00) ; ligne à 1 200 : %v ; ligne à 2 400 : %v", strings.Contains(p, "1 200,00"), strings.Contains(p, "2 400,00"))
	}
}
