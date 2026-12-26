// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Le prix d'aujourd'hui est comparé au plus ancien prélèvement des 13
// derniers mois ; la fiche montre chaque prix.
func TestEvolutionDuPrix(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	box := map[string]string{"nom": "Box", "montant": "30", "frequence": "mois", "prochain": jour(-100)}
	marie.Post("/abonnements", box)
	marie.Post("/abonnements", map[string]string{"nom": "Films", "montant": "10", "frequence": "mois", "prochain": jour(-100)})
	if _, p := marie.Get("/abonnements"); strings.Contains(p, "📈") || strings.Contains(p, "📉") {
		t.Error("prix stable : rien à dire")
	}
	if _, p := marie.Get("/abonnements/1"); strings.Contains(p, "📈 Prix") {
		t.Error("fiche : un seul prix")
	}
	// Hausse : même date de prélèvement, nouveau montant.
	_, fiche := marie.Get("/abonnements/1")
	box["prochain"] = essai.Trouver(t, fiche, `name="prochain" value="([0-9-]+)"`)
	box["montant"] = "33"
	if code, _ := marie.Post("/abonnements/1", box); code != 200 {
		t.Fatal("modifier")
	}
	_, p := marie.Get("/abonnements")
	if !strings.Contains(p, "📈 &#43;3,00") || !strings.Contains(p, "&#43;36,00") || strings.Count(p, "depuis le") != 1 {
		t.Errorf("hausse : %s", p)
	}
	// Baisse, puis un vieux prix dans le budget : la fiche les montre.
	box["montant"] = "25"
	marie.Post("/abonnements/1", box)
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "📉 −5,00") || !strings.Contains(p, "−60,00") {
		t.Error("baisse")
	}
	if _, err := a.DB.Exec(`UPDATE operations SET montant = 2800 WHERE id = (SELECT min(id) FROM operations WHERE recurrence_id = 1)`); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/abonnements/1"); !strings.Contains(p, "📈 Prix") || !strings.Contains(p, "&#43;2,00") {
		t.Errorf("historique : %s", p)
	}
	// Fréquence changée : 25 par mois et 250 par an ne se comparent pas.
	box["frequence"], box["montant"], box["prochain"] = "annee", "250", jour(20)
	if code, _ := marie.Post("/abonnements/1", box); code != 200 {
		t.Fatal("fréquence")
	}
	if _, p := marie.Get("/abonnements"); strings.Contains(p, "📈") {
		t.Error("autre fréquence : pas de comparaison")
	}
}

func TestPrevenir(t *testing.T) {
	for _, x := range []struct {
		prevenir, montant int64
		jours             int
	}{{-1, 4999, 0}, {-1, 5000, 15}, {0, 90000, 0}, {30, 100, 30}} {
		if n := avance(x.prevenir, x.montant); n != x.jours {
			t.Errorf("%+v : %d", x, n)
		}
	}
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 15).Format("2006-01-02")
	v := map[string]string{"nom": "Assurance", "montant": "240", "frequence": "annee", "prochain": jour, "prevenir": "7"}
	if code, _ := marie.Post("/abonnements", v); code != 400 {
		t.Errorf("délai inconnu : %d", code)
	}
	v["prevenir"] = "30"
	marie.Post("/abonnements", v)
	delete(v, "prevenir") // ancien formulaire : le choix reste
	marie.Post("/abonnements/1", v)
	if _, p := marie.Get("/abonnements/1"); !strings.Contains(p, `<option value="30" selected>1 mois avant`) || !strings.Contains(p, "à partir de 50 EUR.") {
		t.Errorf("choix gardé : %s", p)
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	auj := essai.Maintenant()
	if e := a.Echeances(t.Context(), f, auj, auj.AddDate(0, 0, 31)); len(e) != 1 || e[0].Avant != 30 {
		t.Errorf("échéance : %+v", e)
	}
}
