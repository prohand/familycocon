// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Doublon signalé à la création ; fusion : la fiche gardée est complétée,
// l'autre disparaît ; seuls les parents fusionnent.
func TestDoublonsEtFusion(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/contacts/nouveau")
	_, page := marie.Post("/contacts", map[string]string{"nom": "Hélène Dupont", "telephone": "06 12 34 56 78"})
	garde := essai.Trouver(t, page, `action="/contacts/(\d+)/favori"`)
	_, page = marie.Post("/contacts", map[string]string{"nom": "helene dupont", "email": "helene@exemple.fr", "groupes": "École"})
	if !strings.Contains(page, "existe déjà") || !strings.Contains(page, "Doublon possible") {
		t.Fatalf("doublon non signalé :\n%s", page)
	}
	autre := essai.Trouver(t, page, `action="/contacts/(\d+)/favori"`)
	if code, _ := lea.Post("/contacts/"+garde+"/fusionner", map[string]string{"autre": autre}); code != 403 {
		t.Fatalf("fusion par un enfant : %d", code)
	}
	if code, _ := marie.Post("/contacts/"+garde+"/fusionner", map[string]string{"autre": autre}); code != 200 {
		t.Fatalf("fusion : %d", code)
	}
	_, page = marie.Get("/contacts/" + garde)
	if !strings.Contains(page, "helene@exemple.fr") || !strings.Contains(page, "École") || strings.Contains(page, "Doublon possible") {
		t.Fatalf("fiche fusionnée :\n%s", page)
	}
	if code, _ := marie.Get("/contacts/" + autre); code != 404 {
		t.Fatal("l'autre fiche existe encore")
	}
}

// Plus de 10 groupes à deux : refusé, aucun n'est perdu en silence.
func TestFusionTropDeGroupes(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts/nouveau")
	marie.Post("/contacts", map[string]string{"nom": "Anne", "groupes": "a,b,c,d,e,f,g,h,i"})
	marie.Post("/contacts", map[string]string{"nom": "Anne", "groupes": "A,j,k"})
	if code, p := marie.Post("/contacts/1/fusionner", map[string]string{"autre": "2"}); code != 400 || !strings.Contains(p, "10 groupes") {
		t.Errorf("fusion à 11 groupes : %d", code)
	}
	if code, _ := marie.Get("/contacts/2"); code != 200 {
		t.Errorf("l'autre fiche a disparu : %d", code)
	}
	marie.Post("/contacts", map[string]string{"nom": "Anne", "groupes": "A,j"})
	if code, _ := marie.Post("/contacts/1/fusionner", map[string]string{"autre": "3"}); code != 200 {
		t.Errorf("fusion à 10 groupes : %d", code)
	}
}
