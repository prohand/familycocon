// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Compteur de la voiture : changé, corrigé, plein noté à côté.
func TestCompteurVoiture(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant().Format("2006-01-02")
	km := func() (n int64) {
		t.Helper()
		if err := a.DB.QueryRow("SELECT kilometrage FROM vehicules WHERE id = 1").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	carnet := func(v string) string {
		t.Helper()
		if code, p := marie.Post("/suivi/vehicules/1/carnet", map[string]string{"libelle": "Révision", "jour": auj, "km": v}); code != 200 {
			t.Fatalf("carnet : %d %s", code, p)
		}
		var id string
		if err := a.DB.QueryRow("SELECT max(id) FROM carnet").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	suppr := func(id string) {
		t.Helper()
		if code, _ := marie.Post("/suivi/carnet/"+id+"/supprimer", nil); code != 200 {
			t.Fatalf("suppression : %d", code)
		}
	}
	marie.Post("/vehicules", map[string]string{"nom": "Clio", "genre": "voiture", "kilometrage": "85000"})
	// Faute de frappe, seule ligne du carnet : retour à ce qui était écrit.
	id := carnet("850000")
	if km() != 850000 {
		t.Fatal("carnet pas suivi")
	}
	if suppr(id); km() != 85000 {
		t.Errorf("faute supprimée : %d", km())
	}
	// Une ligne plus basse au carnet, puis « Noter » : on ne retombe pas dessous.
	carnet("85100")
	marie.Post("/vehicules/1/km", map[string]string{"km": "85500"})
	if suppr(carnet("855000")); km() != 85500 {
		t.Errorf("sous le kilométrage noté : %d", km())
	}
	// Fiche ouverte, plein noté entre-temps, fiche enregistrée sans y toucher.
	fiche := map[string]string{"nom": "Clio", "genre": "voiture", "kilometrage": "85500", "kilometrage_avant": "85500"}
	carnet("86000")
	if marie.Post("/vehicules/1", fiche); km() != 86000 {
		t.Errorf("plein écrasé par la fiche : %d", km())
	}
	// Tableau de bord changé : le compteur baisse, et c'est lui qu'on propose.
	if _, err := a.DB.Exec("UPDATE carnet SET cree_le = cree_le - 60"); err != nil {
		t.Fatal(err)
	}
	fiche["kilometrage"], fiche["kilometrage_avant"] = "120", "86000"
	if marie.Post("/vehicules/1", fiche); km() != 120 {
		t.Errorf("compteur pas baissé : %d", km())
	}
	if _, p := marie.Get("/vehicules/1"); !strings.Contains(p, "Compteur ✏️</small><b>120 km") {
		t.Error("ancien compteur montré")
	}
	if suppr(carnet("9000")); km() != 120 {
		t.Errorf("retour à l'ancien compteur : %d", km())
	}
}
