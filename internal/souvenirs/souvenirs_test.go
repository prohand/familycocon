// SPDX-License-Identifier: GPL-3.0-or-later

package souvenirs

import (
	"net/http"
	"strings"
	"testing"
	"time"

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

// Un souvenir du 29 février ressort le 28 les années sans 29.
func TestSouvenir29Fevrier(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/souvenirs/nouveau")
	marie.Post("/souvenirs", map[string]string{"genre": "mot", "texte": "Bissextile", "jour": "2024-02-29"})
	for j, veut := range map[string]int{"2024-02-29": 0, "2025-02-27": 0, "2025-02-28": 1, "2025-03-01": 0, "2028-02-28": 0, "2028-02-29": 1} {
		d, _ := time.Parse(formatJour, j)
		jour, aussi := memeJour(d)
		l, err := a.Q.SouvenirsDuJour(t.Context(), donnees.SouvenirsDuJourParams{FamilleID: 1, MoisJour: jour, Aussi: aussi, Jour: j})
		if err != nil || len(l) != veut {
			t.Errorf("%s : %d souvenir(s), attendu %d (%v)", j, len(l), veut, err)
		}
	}
}

// Un membre retiré : ses souvenirs restent les siens, même corrigés. Et la
// liste agrandie (« Plus anciens ») le reste quand elle se met à jour.
func TestSouvenirMembreParti(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/souvenirs/nouveau")
	x := map[string]string{"genre": "mot", "texte": "Un mot de Léa", "jour": "2020-01-02", "membre": "2"}
	marie.Post("/souvenirs", x)
	marie.Post("/souvenirs", map[string]string{"genre": "mot", "texte": "À tous", "jour": "2020-01-03"})
	if _, p := marie.Get("/souvenirs?qui=0&n=200"); !strings.Contains(p, `hx-get="/souvenirs?qui=0&amp;n=200"`) {
		t.Error("mise à jour de la liste sans « n »")
	}
	if code, _ := marie.Post("/famille/membres/2/retirer", nil); code != 200 {
		t.Fatalf("retrait : %d", code)
	}
	if _, p := marie.Get("/souvenirs"); !strings.Contains(p, "<b>Ancien membre</b>") {
		t.Error("liste : sans « Ancien membre »")
	}
	if _, p := marie.Get("/souvenirs/1"); !strings.Contains(p, `<option value="2" selected>Ancien membre</option>`) {
		t.Error("formulaire : l'ancien membre n'est pas choisi")
	}
	x["texte"] = "Un mot de Léa, corrigé"
	if code, _ := marie.Post("/souvenirs/1", x); code != 200 {
		t.Errorf("correction : %d", code)
	}
	if s, err := a.Q.SouvenirParID(t.Context(), donnees.SouvenirParIDParams{ID: 1, FamilleID: 1}); err != nil || s.MembreID.Int64 != 2 || s.Texte != x["texte"] {
		t.Errorf("après correction : %+v %v", s, err)
	}
	// Pas sur le souvenir d'un autre, ni sur un nouveau.
	if code, _ := marie.Post("/souvenirs/2", x); code != 400 {
		t.Errorf("ancien membre donné à un autre souvenir : %d", code)
	}
	if code, _ := marie.Post("/souvenirs", x); code != 400 {
		t.Errorf("nouveau souvenir d'un ancien membre : %d", code)
	}
}
