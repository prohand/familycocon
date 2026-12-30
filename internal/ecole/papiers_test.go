// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestPapiersARendre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	ctx, auj := t.Context(), essai.Maintenant()
	cle := func(j int) string { return repetition.CleJour(auj.AddDate(0, 0, j)) }
	marie.Get("/ecole/papiers")
	lea.Get("/ecole/papiers")
	tom.Get("/ecole/papiers")
	for nom, x := range map[string]map[string]string{"sans texte": {"enfant": "2", "jour": cle(1)}, "sans date": {"enfant": "2", "quoi": "A"},
		"passé": {"enfant": "2", "quoi": "A", "jour": cle(-1)}, "sans enfant": {"quoi": "A", "jour": cle(1)}} {
		if code, _ := marie.Post("/ecole/papiers", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, _ := tom.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "A", "jour": cle(1)}); code != http.StatusForbidden {
		t.Errorf("Tom écrit pour Léa : %d", code)
	}
	if code, p := marie.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "Autorisation de sortie", "jour": cle(1)}); code != 200 || !strings.Contains(p, "à rendre : demain") {
		t.Fatalf("création : %d", code)
	}
	marie.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "Photo de classe", "jour": cle(10)})
	// L'accueil : ce qui presse seulement (« À venir » dit le reste aux
	// parents) ; les frères et sœurs ne le voient pas.
	if _, p := lea.Get("/"); !strings.Contains(p, "Rendu : Autorisation de sortie") || strings.Contains(p, "Photo de classe") {
		t.Error("accueil de Léa")
	}
	if _, p := marie.Get("/"); !strings.Contains(p, "Rendu : Autorisation de sortie") || strings.Contains(p, "Rendu : Photo") || !strings.Contains(p, "Photo de classe (Léa)") {
		t.Error("accueil de Marie")
	}
	if _, p := tom.Get("/"); strings.Contains(p, "Autorisation") {
		t.Error("Tom voit le papier de Léa")
	}
	if code, _ := tom.Post("/ecole/papiers/1/rendre", map[string]string{"rendu": "1"}); code != http.StatusNotFound {
		t.Errorf("Tom coche : %d", code)
	}
	m := &Module{a: a}
	f, _ := a.Q.FamilleParID(ctx, 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, lieu)
	if ech, err := m.echeances(ctx, f, debut, debut.AddDate(0, 0, 11)); err != nil || len(ech) != 2 || !ech[0].Parents || !strings.Contains(ech[0].Titre, "(Léa)") {
		t.Errorf("échéances : %v %v", ech, err)
	}
	mb, _ := a.Q.MembresDeFamille(ctx, 1)
	for _, x := range mb {
		l, _ := m.demain(ctx, a.NouveauContexte(x, f, "", nil), debut.AddDate(0, 0, 1), debut.AddDate(0, 0, 2))
		if (len(l) == 1) != (x.Nom == "Léa") { // Marie : dans ses échéances
			t.Errorf("résumé du soir de %s : %v", x.Nom, l)
		}
	}
	// Rappel de la veille : une fois, à 18 h.
	note := func() string { b, _ := a.Q.LireServeur(ctx, "papiers-ecole:1"); return string(b) }
	a18h := time.Date(auj.Year(), auj.Month(), auj.Day(), 18, 0, 0, 0, lieu)
	if m.rappelerPapiers(ctx, a18h.Add(-time.Minute)); note() != "" {
		t.Errorf("avant 18 h : %q", note())
	}
	if m.rappelerPapiers(ctx, a18h); note() != cle(0) {
		t.Errorf("à 18 h : %q", note())
	}
	// Rendu : plus rien nulle part.
	if _, p := lea.Post("/ecole/papiers/1/rendre", map[string]string{"rendu": "1"}); !strings.Contains(p, "Pas rendu : Autorisation") {
		t.Error("rendu")
	}
	if ech, _ := m.echeances(ctx, f, debut, debut.AddDate(0, 0, 11)); len(ech) != 1 {
		t.Errorf("échéances après : %v", ech)
	}
	if _, p := marie.Post("/ecole/papiers/2/supprimer", nil); strings.Contains(p, "Photo de classe") {
		t.Error("suppression")
	}
	// Le départ de Léa efface ses papiers.
	marie.Get("/famille")
	marie.Post("/famille/membres/2/retirer", nil)
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM ecole_papiers").Scan(&n); err != nil || n != 0 {
		t.Errorf("papiers après le départ : %d %v", n, err)
	}
}
