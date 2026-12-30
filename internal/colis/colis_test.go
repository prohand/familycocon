// SPDX-License-Identifier: GPL-3.0-or-later

package colis

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestColis(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/colis/nouveau")
	lea.Get("/colis/nouveau")
	for nom, x := range map[string]map[string]string{
		"sans nom": {"de": "Magasin"}, "date": {"quoi": "A", "prevu": "demain"}, "lien": {"quoi": "A", "lien": "javascript:alert(1)"}, "long": {"quoi": strings.Repeat("a", 81)},
	} {
		if code, _ := marie.Post("/colis", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	_, p := marie.Post("/colis", map[string]string{"quoi": "Chaussures", "de": "Magasin de sport", "lieu": "Point relais", "prevu": cle(-1), "limite": cle(1), "arrive": "1", "code": "4821", "lien": "https://exemple.fr/suivi"})
	if !strings.Contains(p, "À aller chercher") || !strings.Contains(p, "4821") || !strings.Contains(p, "dernier jour : demain") {
		t.Fatal("colis à retirer")
	}
	// Une surprise : personne d'autre ne la voit, nulle part.
	marie.Post("/colis", map[string]string{"quoi": "Vélo de Léa", "prevu": cle(2), "limite": cle(9), "prive": "1"})
	if _, p := lea.Get("/colis"); strings.Contains(p, "Vélo") || !strings.Contains(p, "Chaussures") {
		t.Error("Léa voit la surprise")
	}
	for _, u := range []string{"/colis/2", "/colis/2/recu", "/colis/2/supprimer"} {
		code := 0
		if strings.Count(u, "/") == 2 {
			code, _ = lea.Get(u)
		} else {
			code, _ = lea.Post(u, map[string]string{"recu": "1"})
		}
		if code != http.StatusNotFound {
			t.Errorf("%s par Léa : %d", u, code)
		}
	}
	m := &Module{a: a}
	f, _ := a.Q.FamilleParID(ctx, 1)
	debut := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, auj.Location())
	ech, err := m.echeances(ctx, f, debut, debut.AddDate(0, 0, 30))
	if err != nil || len(ech) != 3 {
		t.Fatalf("échéances : %v %v", ech, err)
	}
	for _, e := range ech {
		if strings.Contains(e.Titre, "Vélo") != (e.Pour == 1) {
			t.Errorf("échéance : %+v", e)
		}
	}
	mb, _ := a.Q.MembresDeFamille(ctx, 1)
	for _, x := range mb {
		c := a.NouveauContexte(x, f, "", nil)
		l, _ := m.chercher(ctx, c, "velo")
		if (len(l) == 1) != (x.ID == 1) {
			t.Errorf("recherche de %s : %v", x.Nom, l)
		}
		// Résumé du soir : une seule ligne, et la surprise à son auteur seulement.
		demain := debut.AddDate(0, 0, 2)
		d := a.TexteSoir(ctx, c, demain, a.Echeances(ctx, f, demain, demain.AddDate(0, 0, 1)))
		if n := strings.Count(d, "Vélo"); (n == 1) != (x.ID == 1) || n > 1 {
			t.Errorf("résumé du soir de %s : %q", x.Nom, d)
		}
	}
	// Léa : coche les chaussures, mais ne modifie que les siens.
	if code, _ := lea.Post("/colis/1", map[string]string{"quoi": "X"}); code != http.StatusForbidden {
		t.Errorf("Léa modifie : %d", code)
	}
	if _, p := lea.Post("/colis/1/recu", map[string]string{"recu": "1"}); !strings.Contains(p, "Pas reçu : Chaussures") {
		t.Error("reçu")
	}
	lea.Post("/colis", map[string]string{"quoi": "Cadeau pour maman", "prive": "1"})
	if _, p := marie.Get("/colis"); strings.Contains(p, "maman") {
		t.Error("Marie voit la surprise de Léa")
	}
	lea.Post("/colis", map[string]string{"quoi": "Livre"})
	// Un parent modifie, mais n'en fait pas « sa » surprise.
	if _, p := marie.Post("/colis/4", map[string]string{"quoi": "Livre de poche", "prive": "1"}); !strings.Contains(p, "Livre de poche") || strings.Contains(p, "🤫 Livre") {
		t.Error("modification par un parent")
	}
	if _, p := marie.Post("/colis/1/supprimer", nil); strings.Contains(p, "Chaussures") {
		t.Error("suppression")
	}
}
