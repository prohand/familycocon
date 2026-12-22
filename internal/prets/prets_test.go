// SPDX-License-Identifier: GPL-3.0-or-later

package prets

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestPrets(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/prets/nouveau")
	lea.Get("/prets/nouveau")
	for nom, x := range map[string]map[string]string{
		"sans objet": {"qui": "Marc"}, "sans personne": {"objet": "Livre"}, "futur": {"objet": "A", "qui": "B", "depuis": cle(2)},
		"retour avant": {"objet": "A", "qui": "B", "depuis": cle(-2), "retour": cle(-3)},
	} {
		if code, _ := marie.Post("/prets", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	marie.Post("/prets", map[string]string{"sens": "prete", "objet": "Perceuse", "qui": "Marc", "depuis": cle(-20), "retour": cle(-1)})
	code, p := lea.Post("/prets", map[string]string{"sens": "emprunte", "objet": "Bande dessinée", "qui": "Bibliothèque", "retour": cle(3)})
	if code != 200 || !strings.Contains(p, "prêté à Marc") || !strings.Contains(p, "En retard") || !strings.Contains(p, "emprunté à Bibliothèque") {
		t.Fatalf("liste : %d", code)
	}
	if strings.Contains(p, `href="/prets/1"`) || !strings.Contains(p, `href="/prets/2"`) {
		t.Error("Léa modifie seulement ce qu'elle a noté")
	}
	if code, _ := lea.Post("/prets/1", map[string]string{"objet": "X", "qui": "Y"}); code != http.StatusForbidden {
		t.Errorf("Léa modifie la perceuse : %d", code)
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "1 retour en retard") {
		t.Error("tuile")
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	if l, err := (&Module{a: a}).echeances(t.Context(), f, debut, debut.AddDate(0, 0, 7)); err != nil || len(l) != 1 || l[0].Titre != "À rendre : Bande dessinée (Bibliothèque)" {
		t.Errorf("échéances : %v %v", l, err)
	}
	if _, p := marie.Get("/chercher?q=PERCEUSE"); !strings.Contains(p, "prêté à Marc") {
		t.Error("recherche")
	}
	// Rendu : tout le monde peut le dire, et revenir en arrière.
	if _, p := lea.Post("/prets/1/rendu", nil); !strings.Contains(p, "rendu le") || strings.Contains(p, "En retard") {
		t.Error("rendu")
	}
	if _, p := lea.Post("/prets/1/rendu", map[string]string{"annuler": "1"}); !strings.Contains(p, "En retard") {
		t.Error("pas encore rendu")
	}
	if _, p := marie.Post("/prets/1/supprimer", nil); strings.Contains(p, "prêté à Marc") {
		t.Error("supprimé")
	}
}
