// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// planTest : un covoiturage tous les jours à minuit, chez nous puis Martin.
func planTest(t *testing.T, q *donnees.Queries, rotation, depuis string) {
	t.Helper()
	id, err := q.CreerCovoiturage(t.Context(), donnees.CreerCovoiturageParams{FamilleID: 1, Nom: "École", Jours: " 1 2 3 4 5 6 7 ", Aller: "00:00", Rotation: rotation,
		Vacances: 1, Depuis: depuis, Rappel: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"Nous", "Martin"} {
		nous := int64(1 - i)
		if err := q.CreerFamilleCovoiturage(t.Context(), donnees.CreerFamilleCovoiturageParams{CovoiturageID: id, Nom: n, Nous: nous, Rang: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
}

// Créé en août pour la rentrée : choisir qui commence ne doit pas faire
// démarrer les trajets (et les rappels) aujourd'hui.
func TestRecalerAvantLeDebut(t *testing.T) {
	for _, rotation := range []string{parSemaine, parJour} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		debut := essai.Maintenant().AddDate(0, 0, 30).Format(formatJour)
		planTest(t, a.Q, rotation, debut)
		marie.Get("/covoiturage/1")
		if code, _ := marie.Post("/covoiturage/1/recaler", map[string]string{"qui": "2"}); code != 200 {
			t.Fatalf("recaler : %d", code)
		}
		var depuis, premier string
		if err := a.DB.QueryRow("SELECT c.depuis, f.nom FROM covoiturages c JOIN covoiturages_familles f ON f.covoiturage_id = c.id AND f.rang = 0").Scan(&depuis, &premier); err != nil {
			t.Fatal(err)
		}
		if depuis != debut || premier != "Martin" {
			t.Errorf("%s : commence le %s (attendu %s) avec %s", rotation, depuis, debut, premier)
		}
	}
}

// Le trajet du jour est fait : la tuile annonce le suivant.
func TestTuileTrajetPasse(t *testing.T) {
	if essai.Maintenant().Format("15:04") == "00:00" {
		t.Skip("minuit pile : le trajet de 00:00 n'est pas encore passé")
	}
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	planTest(t, a.Q, parJour, essai.Maintenant().Format(formatJour))
	mb, _ := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: 1, FamilleID: 1})
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	m := &Module{a: a}
	if s := m.resume(t.Context(), a.NouveauContexte(mb, f, "", nil)).Info; !strings.HasPrefix(s, "À nous ") || strings.Contains(s, "aujourd") {
		t.Errorf("tuile : %q", s)
	}
}
