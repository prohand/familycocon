// SPDX-License-Identifier: GPL-3.0-or-later

package rangements

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestRangements(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/rangements/nouveau")
	lea.Get("/rangements/nouveau")
	for nom, x := range map[string]map[string]string{
		"sans objet": {"lieu": "Garage"}, "sans lieu": {"quoi": "Perceuse"}, "trop": {"lieu": "Cave", "quoi": strings.Repeat("a\n", lotMax+1)},
		"long": {"lieu": "Cave", "quoi": strings.Repeat("a", 81)},
	} {
		if code, _ := marie.Post("/rangements", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	// Plusieurs objets d'un coup.
	if code, p := marie.Post("/rangements", map[string]string{"quoi": "Perceuse\n\nNiveau à bulle\n", "lieu": "Garage, étagère 2", "note": "boîte bleue"}); code != 200 || !strings.Contains(p, "Perceuse") || !strings.Contains(p, "2 objets") {
		t.Fatalf("ajout : %d", code)
	}
	marie.Post("/rangements", map[string]string{"quoi": "Cadeau de Léa", "lieu": "Armoire", "parents": "1"})
	// Un enfant ne voit pas ce qui est caché, et ne peut pas le deviner.
	if _, p := lea.Get("/rangements"); strings.Contains(p, "Cadeau") || strings.Contains(p, "Armoire") || !strings.Contains(p, "Perceuse") {
		t.Error("Léa voit la ligne cachée")
	}
	if code, _ := lea.Get("/rangements/3"); code != http.StatusNotFound {
		t.Errorf("fiche cachée : %d", code)
	}
	if code, _ := lea.Post("/rangements/3/supprimer", nil); code != http.StatusNotFound {
		t.Errorf("suppression cachée : %d", code)
	}
	lea.Post("/rangements/deplacer", map[string]string{"ancien": "Armoire", "lieu": "Entrée"})
	if _, p := marie.Get("/rangements?lieu=Armoire"); !strings.Contains(p, "Cadeau de Léa") {
		t.Error("Léa a déplacé la ligne cachée")
	}
	// Recherche : sans accent, tous les mots, dans n'importe quel ordre.
	for q, trouve := range map[string]bool{"garage perceuse": true, "ETAGERE": true, "bleue": true, "perceuse cave": false} {
		if _, p := marie.Get("/rangements?q=" + url.QueryEscape(q)); strings.Contains(p, ">Perceuse") != trouve {
			t.Errorf("recherche %q", q)
		}
	}
	m := &Module{a: a}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	mb, _ := a.Q.MembresDeFamille(t.Context(), 1)
	for _, x := range mb {
		if l, _ := m.chercher(t.Context(), a.NouveauContexte(x, f, "", nil), "cadeau"); (len(l) == 1) != (x.ID == 1) {
			t.Errorf("recherche globale de %s : %v", x.Nom, l)
		}
	}
	// Léa corrige un objet visible ; « caché aux enfants » n'est pas pour elle.
	if _, p := lea.Post("/rangements/1", map[string]string{"quoi": "Perceuse", "lieu": "Cave", "parents": "1"}); !strings.Contains(p, "Perceuse") {
		t.Error("Léa modifie")
	}
	// Tout déplacer.
	if _, p := marie.Post("/rangements/deplacer", map[string]string{"ancien": "Garage, étagère 2", "lieu": "Carton 4"}); !strings.Contains(p, "Niveau à bulle") || !strings.Contains(p, "Carton 4") {
		t.Error("déplacer")
	}
	if _, p := marie.Post("/rangements/2/supprimer", nil); strings.Contains(p, `href="/rangements/2"`) {
		t.Error("suppression")
	}
}
