// SPDX-License-Identifier: GPL-3.0-or-later

package souvenirs

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestSouvenirs(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx, auj := t.Context(), essai.Maintenant()
	membres, _ := a.Q.MembresDeFamille(ctx, 1)
	idLea := ""
	for _, mb := range membres {
		if mb.Nom == "Léa" {
			idLea = string(rune('0' + mb.ID))
			_ = a.Q.ModifierNaissance(ctx, donnees.ModifierNaissanceParams{Naissance: auj.AddDate(-5, 0, -1).Format(formatJour), ID: mb.ID, FamilleID: 1})
		}
	}
	marie.Get("/souvenirs/nouveau")
	lea.Get("/souvenirs/nouveau")
	jour := auj.Format(formatJour)
	for nom, x := range map[string]map[string]string{
		"vide": {"genre": "mot", "jour": jour}, "genre": {"genre": "x", "texte": "a", "jour": jour}, "futur": {"genre": "mot", "texte": "a", "jour": "2999-01-01"},
		"membre": {"genre": "mot", "texte": "a", "jour": jour, "membre": "99"}, "long": {"genre": "mot", "texte": strings.Repeat("a", 601), "jour": jour},
	} {
		if code, _ := marie.Post("/souvenirs", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	// Le même jour il y a deux ans : sur l'accueil, avec l'âge.
	avant := auj.AddDate(-2, 0, 0)
	marie.Post("/souvenirs", map[string]string{"genre": "mot", "texte": "La lune nous suit !", "jour": avant.Format(formatJour), "membre": idLea})
	lea.Post("/souvenirs", map[string]string{"genre": "premiere", "texte": "Première dent", "jour": jour})
	m := &Module{a: a}
	fam, _ := a.Q.FamilleParID(ctx, 1)
	c := a.NouveauContexte(membres[0], fam, "", nil)
	if avant.Day() == auj.Day() { // pas le 29 février
		h, err := m.blocAccueil(ctx, c)
		if s := string(h); err != nil || !strings.Contains(s, "La lune nous suit") || !strings.Contains(s, "Il y a 2 ans") || !strings.Contains(s, "3 ans") || strings.Contains(s, "dent") {
			t.Errorf("accueil : %s %v", h, err)
		}
	}
	if _, p := marie.Get("/souvenirs?qui=" + idLea); !strings.Contains(p, "lune") || strings.Contains(p, "Première dent") {
		t.Error("filtre")
	}
	if _, p := marie.Get("/souvenirs/imprimer"); strings.Index(p, "lune") > strings.Index(p, "Première dent") {
		t.Error("à imprimer : du plus ancien au plus récent")
	}
	// Léa corrige le sien, pas celui de Marie ; un parent corrige tout.
	if code, _ := lea.Post("/souvenirs/1/supprimer", nil); code != http.StatusForbidden {
		t.Errorf("souvenir d'un autre : %d", code)
	}
	if code, _ := lea.Get("/souvenirs/2"); code != http.StatusOK {
		t.Errorf("le sien : %d", code)
	}
	if code, _ := marie.Post("/souvenirs/2/supprimer", nil); code != http.StatusOK {
		t.Errorf("par un parent : %d", code)
	}
	r, err := m.chercher(ctx, c, "LUNE")
	if err != nil || len(r) != 1 {
		t.Errorf("recherche : %v %v", r, err)
	}
}

// L'année est écrite au-dessus du premier souvenir de chacune.
func TestTitrerAnnees(t *testing.T) {
	l := func(jours ...string) (out []ligne) {
		for _, j := range jours {
			out = append(out, ligne{Souvenir: donnees.Souvenir{Jour: j}})
		}
		return out
	}
	x := l("2026-12-01", "2026-01-01", "2024-05-05")
	titrerAnnees(x)
	if x[0].Annee != "2026" || x[1].Annee != "" || x[2].Annee != "2024" {
		t.Errorf("années : %+v", x)
	}
	x = l("2026-12-01", "2026-01-01")
	titrerAnnees(x)
	titrerAnnees(nil)
	if x[0].Annee != "" {
		t.Error("titre pour une seule année")
	}
}
