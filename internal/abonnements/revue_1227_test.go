// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Prélevé le 31, commencé dans un mois court : « debut » vaut « 2027-02-31 »
// et le premier prélèvement tombe le 28. Il compte dans l'historique des prix.
func TestPrixDebutLe31(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	// Un mois court, déjà passé.
	auj := essai.Maintenant()
	fin := time.Date(auj.Year(), auj.Month()-1, 0, 0, 0, 0, 0, time.UTC)
	for fin.Day() == 31 {
		fin = time.Date(fin.Year(), fin.Month(), 0, 0, 0, 0, 0, time.UTC)
	}
	marie.Get("/abonnements/nouveau")
	marie.Post("/abonnements", map[string]string{"nom": "Box", "montant": "30", "frequence": "mois", "prochain": fin.Format("2006-01-02")})
	for _, sql := range []string{
		`UPDATE recurrences SET debut = substr(debut, 1, 8) || '31'`,
		`UPDATE operations SET montant = 2800 WHERE id = (SELECT id FROM operations ORDER BY jour LIMIT 1)`,
	} {
		if _, err := a.DB.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "📈 &#43;2,00") {
		t.Error("liste : la hausse depuis le premier prélèvement n'est pas dite")
	}
	if _, p := marie.Get("/abonnements/1"); !strings.Contains(p, "📈 Prix") || !strings.Contains(p, fin.Format("02/01/2006")) {
		t.Error("fiche : le premier prix manque")
	}
}

// Un abonnement a toujours un nom : le vider depuis le budget est refusé.
func TestNomAbonnementGarde(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, 10).Format("2006-01-02")
	marie.Get("/abonnements/nouveau")
	marie.Post("/abonnements", map[string]string{"nom": "Box", "montant": "30", "frequence": "mois", "prochain": jour})
	v := map[string]string{"montant": "30", "categorie": "abonnements", "frequence": "mois", "prochaine": jour, "libelle": " "}
	if code, _ := marie.Post("/recurrences/1", v); code != 400 {
		t.Errorf("nom vide : %d", code)
	}
	v["libelle"] = "Internet"
	if code, _ := marie.Post("/recurrences/1", v); code != 200 {
		t.Errorf("nouveau nom : %d", code)
	}
	if _, p := marie.Get("/abonnements"); !strings.Contains(p, "Internet") {
		t.Error("nom de l'abonnement")
	}
}

// Abonnement arrêté depuis le budget : la page Abonnements ouverte sur un
// autre appareil se met à jour.
func TestAbonnementArreteDepuisLeBudget(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/abonnements/nouveau")
	marie.Post("/abonnements", map[string]string{"nom": "Box", "montant": "30", "frequence": "mois", "prochain": essai.Maintenant().AddDate(0, 0, 10).Format("2006-01-02")})
	ctx, annuler := context.WithTimeout(t.Context(), 3*time.Second)
	defer annuler()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/direct", nil)
	rep, err := marie.C.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	for i := 0; i < 100 && a.Direct.Nombre() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	marie.Post("/recurrences/1/arreter", nil)
	for l := bufio.NewScanner(rep.Body); l.Scan(); {
		if strings.Contains(l.Text(), `"module":"abonnements"`) {
			return
		}
	}
	t.Error("la page Abonnements n'est pas prévenue")
}
