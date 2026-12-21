// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// Un kilométrage tapé de travers dans le carnet, puis corrigé : le compteur
// du véhicule suit. Carnet de contacts fermé : le garage déjà noté est gardé.
func TestCompteurCorrigeEtContactGarde(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/vehicules/nouveau")
	_, page := marie.Post("/vehicules", map[string]string{"nom": "La Clio", "genre": "voiture", "kilometrage": "10 000"})
	id := essai.Trouver(t, page, `action="/vehicules/(\d+)/km"`)
	km := func() (k int64) {
		t.Helper()
		if err := a.DB.QueryRow(`SELECT kilometrage FROM vehicules WHERE id = ?`, id).Scan(&k); err != nil {
			t.Fatal(err)
		}
		return k
	}
	jour := essai.Maintenant().Format("2006-01-02")
	marie.Post("/suivi/vehicules/"+id+"/carnet", map[string]string{"libelle": "Vidange", "jour": jour, "montant": "60", "km": "105000"})
	if km() != 105000 {
		t.Fatalf("compteur : %d", km())
	}
	var ligne string
	if err := a.DB.QueryRow(`SELECT id FROM carnet WHERE km = 105000`).Scan(&ligne); err != nil {
		t.Fatal(err)
	}
	marie.Post("/suivi/carnet/"+ligne, map[string]string{"libelle": "Vidange", "jour": jour, "montant": "60", "km": "10500"})
	if km() != 10500 {
		t.Fatalf("compteur pas corrigé : %d", km())
	}

	if _, err := a.DB.Exec(`INSERT INTO contacts (id, famille_id, nom, cree_le, modifie_le) VALUES (5, 1, 'Garage du Pont', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(`UPDATE vehicules SET garage_id = 5`); err != nil {
		t.Fatal(err)
	}
	marie.Post("/vehicules/"+id, map[string]string{"nom": "La Clio bleue", "genre": "voiture", "kilometrage": "10500"})
	var garage int64
	if err := a.DB.QueryRow(`SELECT COALESCE(garage_id, 0) FROM vehicules WHERE nom = 'La Clio bleue'`).Scan(&garage); err != nil || garage != 5 {
		t.Fatalf("garage oublié : %d %v", garage, err)
	}
}

// Avant de supprimer un véhicule : les dépenses du budget restent, c'est dit.
// Un papier n'a pas de dépenses : rien à dire.
func TestSuppressionDitLeBudget(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		Brancher(a, suivi.Brancher(a))
		budget.Brancher(a)
	})
	marie := essai.Famille(t, srv)
	marie.Get("/vehicules/nouveau")
	_, page := marie.Post("/vehicules", map[string]string{"nom": "La Clio", "genre": "voiture"})
	if !strings.Contains(page, "Ses dépenses déjà au budget y restent.") {
		t.Error("véhicule : rien n'est dit des dépenses")
	}
	marie.Get("/papiers/nouveau")
	_, page = marie.Post("/papiers", map[string]string{"genre": "passeport", "membre_id": "0", "titulaire": "Mamie", "avance_mois": "3"})
	if !strings.Contains(page, "et tout son historique ?") || strings.Contains(page, "y restent.") {
		t.Errorf("papier : question avant de supprimer :\n%s", page)
	}
}
