// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestActivites(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	marie.Get("/activites/nouvelle")
	lea.Get("/activites/nouvelle")
	for nom, x := range map[string]map[string]string{"sans nom": {"club": "A"}, "membre": {"nom": "Judo", "membre": "99"}, "prix": {"nom": "Judo", "prix": "x"}} {
		if code, _ := marie.Post("/activites", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	marie.Post("/activites", map[string]string{"nom": "Judo", "membre": "2", "club": "Dojo", "seances": "Mercredi", "prix": "210", "equipement": "Kimono\nCeinture"})
	_, p := marie.Get("/activites/1")
	if !strings.Contains(p, "210,00") || !strings.Contains(p, "Kimono") || !strings.Contains(p, "Réinscription") {
		t.Error("fiche du parent")
	}
	// Le prix est pour les parents, et un enfant ne l'efface pas.
	if _, p := lea.Get("/activites/1"); strings.Contains(p, "210,00") || !strings.Contains(p, "Ceinture") {
		t.Error("fiche de l'enfant")
	}
	lea.Post("/activites/1", map[string]string{"nom": "Judo", "membre": "2", "seances": "Jeudi"})
	x, _ := a.Q.ActiviteParID(ctx, donnees.ActiviteParIDParams{ID: 1, FamilleID: 1})
	if x.Prix != 21000 || x.Seances != "Jeudi" {
		t.Errorf("après l'enfant : %+v", x)
	}
	if code, _ := lea.Post("/activites/1/supprimer", nil); code != http.StatusForbidden {
		t.Errorf("supprimée par un enfant : %d", code)
	}
	// Une réinscription proche alerte ; une activité arrêtée se tait.
	jour := essai.Maintenant().AddDate(0, 0, 2).Format("2006-01-02")
	if code, _ := marie.Post("/suivi/activites/1/echeances", map[string]string{"libelle": "Réinscription", "jour": jour, "repetition_mois": "12"}); code != http.StatusOK {
		t.Fatalf("échéance : %d", code)
	}
	if _, p := marie.Get("/activites"); !strings.Contains(p, `class="alerte"`) {
		t.Error("pas d'alerte")
	}
	if err := a.Q.ArreterActivitesMembre(ctx, donnees.ArreterActivitesMembreParams{FamilleID: 1, MembreID: x.MembreID}); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/activites"); strings.Contains(p, `class="alerte"`) || !strings.Contains(p, "Arrêtées") {
		t.Error("activité arrêtée")
	}
}
