// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Argent de poche : un parent donne, l'enfant note une dépense (il ne peut
// pas se donner d'argent ni toucher la tirelire d'un autre) ; le
// versement automatique est fait à l'ouverture de l'espace, une seule fois.
func TestArgentDePoche(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	_, page := marie.Get("/enfants")
	idLea := essai.Trouver(t, page, `href="/enfants/enfant/(\d+)">\s*<span class="avatar grand[^"]*">[^<]*</span>\s*<b>Léa`)
	idTom := essai.Trouver(t, page, `href="/enfants/enfant/(\d+)">\s*<span class="avatar grand[^"]*">[^<]*</span>\s*<b>Tom`)

	if code, _ := marie.Post("/enfants/poche/"+idLea, map[string]string{"sens": "donner", "montant": "10", "libelle": "Anniversaire"}); code != 200 {
		t.Fatalf("donner : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idLea, map[string]string{"sens": "donner", "montant": "100"}); code != http.StatusBadRequest {
		t.Fatalf("un enfant se donne de l'argent : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idTom, map[string]string{"sens": "depenser", "montant": "1"}); code != http.StatusNotFound {
		t.Fatalf("tirelire d'un autre enfant : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idLea, map[string]string{"sens": "depenser", "montant": "2,50", "libelle": "Bonbons"}); code != 200 {
		t.Fatalf("dépense : %d", code)
	}
	_, page = lea.Get("/enfants")
	if !strings.Contains(page, "Ma tirelire") || !strings.Contains(page, "7,50") || !strings.Contains(page, "Bonbons") {
		t.Fatalf("tirelire :\n%s", page)
	}
	if strings.Contains(page, "automatique</summary>") || strings.Contains(page, "/supprimer\" hx-confirm=\"Supprimer cette ligne") {
		t.Fatal("réglages de parent montrés à l'enfant")
	}
	// Versement automatique dès aujourd'hui : une fois, même si la page
	// est ouverte deux fois.
	auj := essai.Maintenant().Format("2006-01-02")
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "3", "frequence": "semaine", "depuis": auj}); code != 200 {
		t.Fatalf("règle : %d", code)
	}
	if code, _ := lea.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "300", "frequence": "semaine", "depuis": auj}); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("règle par un enfant : %d", code)
	}
	tom.Get("/enfants")
	_, page = tom.Get("/enfants")
	if n := strings.Count(page, "Argent de poche de la semaine"); n != 1 {
		t.Fatalf("%d versements, 1 attendu", n)
	}
	if _, page = marie.Get("/enfants"); !strings.Contains(page, "💰 3,00") {
		t.Fatalf("solde absent de la page des parents :\n%s", page)
	}
	if code, _ := marie.Post("/enfants/poche/"+idTom+"/regle", map[string]string{"montant": "3", "frequence": "jour", "depuis": auj}); code != 400 {
		t.Fatalf("fréquence inconnue : %d", code)
	}
}
