// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Changer seulement la date du prélèvement garde l'historique des prix.
func TestPrixGardeAvecAutreDate(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	box := map[string]string{"nom": "Box", "montant": "25", "frequence": "mois", "prochain": jour(-100)}
	marie.Post("/abonnements", box)
	_, fiche := marie.Get("/abonnements/1")
	box["prochain"], box["montant"] = essai.Trouver(t, fiche, `name="prochain" value="([0-9-]+)"`), "30"
	marie.Post("/abonnements/1", box)
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "📈 &#43;5,00") {
		t.Fatal("hausse absente")
	}
	box["prochain"] = jour(25)
	if code, _ := marie.Post("/abonnements/1", box); code != 200 {
		t.Fatal(code)
	}
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "📈 &#43;5,00") {
		t.Error("autre date : hausse oubliée")
	}
	box["frequence"] = "annee"
	marie.Post("/abonnements/1", box)
	if _, p := marie.Get("/abonnements"); strings.Contains(p, "📈") {
		t.Error("autre fréquence : comparée quand même")
	}
}

// Nouveau prix arrivé, prélèvement annuel dans longtemps : le nouveau prix
// partout, plus l'ancien à côté de la hausse.
func TestNouveauPrixArrive(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	marie.Post("/abonnements", map[string]string{"nom": "Assurance", "montant": "100", "frequence": "annee", "prochain": jour(75)})
	if _, err := a.DB.Exec("UPDATE recurrences SET nouveau_montant = 12000, nouveau_le = ?", jour(-10)); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/abonnements"); strings.Contains(p, "100,00") || !strings.Contains(p, "120,00") || !strings.Contains(p, "10,00") || strings.Contains(p, "📅 120") {
		t.Errorf("ancien prix montré : %s", p)
	}
	if _, err := a.DB.Exec("UPDATE recurrences SET nouveau_le = ?", jour(10)); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "100,00") || !strings.Contains(p, "📅 120,00") {
		t.Error("prix à venir")
	}
}
