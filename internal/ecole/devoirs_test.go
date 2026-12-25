// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestDevoirs(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	tom := essai.Enfant(t, srv, marie, "Tom") // n° 3
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	// Léa a Maths dans trois jours (et ce même jour chaque semaine).
	marie.Get("/ecole/nouveau?enfant=2")
	j := strconv.Itoa((int(auj.AddDate(0, 0, 3).Weekday())+6)%7 + 1)
	if code, _ := marie.Post("/ecole", map[string]string{"enfant": "2", "jour": j, "debut": "09:00", "fin": "10:00", "nom": "Maths"}); code != 200 {
		t.Fatalf("cours : %d", code)
	}
	lea.Get("/ecole/devoirs")
	tom.Get("/ecole/devoirs")
	for nom, x := range map[string]map[string]string{
		"vide": {"enfant": "2", "jour": cle(1)}, "hier": {"enfant": "2", "texte": "A", "jour": cle(-1)},
		"sans jour ni matière": {"enfant": "2", "texte": "A"}, "matière sans cours": {"enfant": "2", "texte": "A", "matiere": "Latin"},
	} {
		if code, _ := lea.Post("/ecole/devoirs", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	// Sans date : le prochain cours de Maths.
	if code, p := lea.Post("/ecole/devoirs", map[string]string{"enfant": "2", "matiere": "maths", "texte": "Pages 7 et 8"}); code != 200 || !strings.Contains(p, "Pages 7 et 8") {
		t.Fatalf("devoir : %d", code)
	}
	if d, err := a.Q.DevoirParID(t.Context(), donnees.DevoirParIDParams{ID: 1, FamilleID: 1}); err != nil || d.Jour != cle(3) {
		t.Errorf("prochain cours : %q (attendu %s) %v", d.Jour, cle(3), err)
	}
	marie.Get("/ecole/devoirs?enfant=2")
	marie.Post("/ecole/devoirs", map[string]string{"enfant": "2", "texte": "Signer le carnet", "jour": cle(1)})
	// Le frère ne voit rien, et n'écrit pas pour elle.
	if _, p := tom.Get("/ecole/devoirs?enfant=2"); strings.Contains(p, "Pages 7 et 8") {
		t.Error("Tom voit les devoirs de Léa")
	}
	if code, _ := tom.Post("/ecole/devoirs", map[string]string{"enfant": "2", "texte": "A", "jour": cle(1)}); code != http.StatusForbidden {
		t.Errorf("Tom écrit pour Léa : %d", code)
	}
	for _, u := range []string{"/ecole/devoirs/1/cocher", "/ecole/devoirs/1/modifier", "/ecole/devoirs/1/supprimer"} {
		if code, _ := tom.Post(u, map[string]string{"fait": "1", "texte": "A", "jour": cle(1)}); code != 404 {
			t.Errorf("Tom : %s %d", u, code)
		}
	}
	// Accueil : jusqu'à après-demain, et coché de là.
	if _, p := lea.Get("/"); !strings.Contains(p, "Signer le carnet") || strings.Contains(p, "Pages 7 et 8") {
		t.Error("accueil de Léa")
	}
	if _, p := lea.Post("/ecole/devoirs/2/cocher", map[string]string{"fait": "1", "retour": "accueil"}); !strings.Contains(p, "Bonjour Léa") || strings.Contains(p, "Signer le carnet") {
		t.Error("coché depuis l'accueil")
	}
	if _, p := tom.Get("/"); strings.Contains(p, "Signer le carnet") {
		t.Error("accueil de Tom")
	}
}

func TestSac(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	auj := essai.Maintenant()
	demain := auj.AddDate(0, 0, 1)
	marie.Get("/ecole/nouveau?enfant=2")
	j := strconv.Itoa((int(demain.Weekday())+6)%7 + 1)
	marie.Post("/ecole", map[string]string{"enfant": "2", "jour": j, "debut": "09:00", "fin": "10:00", "nom": "Piscine", "affaires": "maillot, bonnet"})
	if _, p := lea.Get("/"); !strings.Contains(p, "maillot, bonnet (Piscine)") || !strings.Contains(p, "Sac prêt : Léa") {
		t.Fatal("accueil : le sac de demain")
	}
	tom.Get("/")
	if code, _ := tom.Post("/ecole/sac", map[string]string{"enfant": "2", "jour": repetition.CleJour(demain), "pret": "1"}); code != 403 {
		t.Errorf("Tom : %d", code)
	}
	if code, _ := lea.Post("/ecole/sac", map[string]string{"enfant": "2", "jour": auj.AddDate(0, 0, -1).Format(formatJour), "pret": "1"}); code != 400 {
		t.Errorf("hier : %d", code)
	}
	if _, p := lea.Post("/ecole/sac", map[string]string{"enfant": "2", "jour": repetition.CleJour(demain), "pret": "1", "retour": "accueil"}); !strings.Contains(p, "Sac pas prêt : Léa") {
		t.Error("sac prêt")
	}
	// Le rappel de 18 h : noté une fois par soir, pas avant l'heure.
	m := &Module{a: a}
	note := func() string {
		b, _ := a.Q.LireServeur(t.Context(), "sac:1")
		return string(b)
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	a18h := time.Date(auj.Year(), auj.Month(), auj.Day(), 18, 0, 0, 0, lieu)
	if m.rappelerSacs(t.Context(), a18h.Add(-time.Minute)); note() != "" {
		t.Errorf("avant 18 h : %q", note())
	}
	if m.rappelerSacs(t.Context(), a18h); note() != repetition.CleJour(auj) {
		t.Errorf("à 18 h : %q", note())
	}
}

// Un enfant absent, ou chez l'autre parent, n'est pas annoncé à l'école
// (accueil, tableau, tuile, résumé du soir) ; son frère, si.
func TestEcoleEnfantAbsent(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	essai.Enfant(t, srv, marie, "Tom") // n° 3
	auj := essai.Maintenant()
	cle := func(j int) string { return auj.AddDate(0, 0, j).Format(formatJour) }
	marie.Get("/ecole/nouveau?enfant=2")
	for i, enfant := range []string{"2", "3"} {
		for j := range 2 { // aujourd'hui et demain
			marie.Post("/ecole", map[string]string{"enfant": enfant, "nom": "Cours", "jour": strconv.Itoa(repetition.NumeroJour(auj.AddDate(0, 0, j))),
				"debut": "00:00", "fin": "23:59", "affaires": []string{"Maillot", "Flûte"}[i]})
		}
	}
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	f.Feries = ""
	l, _ := a.Q.MembresDeFamille(t.Context(), 1)
	c := a.NouveauContexte(l[0], f, "", nil)
	m := &Module{a: a}
	demain := time.Date(auj.Year(), auj.Month(), auj.Day()+1, 0, 0, 0, 0, c.Lieu)
	// vus : ce que disent l'accueil (ou le tableau), la tuile et le soir.
	vus := func() (jour, tuile, soir string) {
		t.Helper()
		p, err := m.charger(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		j, err := m.journee(t.Context(), c, p, true)
		if err != nil {
			t.Fatal(err)
		}
		if j != nil {
			for _, e := range j.Lignes {
				jour += e.Membre.Nom
			}
		}
		s, err := m.demain(t.Context(), c, demain, demain.AddDate(0, 0, 1))
		if err != nil {
			t.Fatal(err)
		}
		return jour, m.resume(t.Context(), c).Info, strings.Join(s, " ")
	}
	if j, r, s := vus(); j != "LéaTom" || r != "2 enfants ont cours" || !strings.Contains(s, "Maillot") || !strings.Contains(s, "Flûte") {
		t.Fatalf("tous là : %q %q %q", j, r, s)
	}
	essaiSans := func(cas string) {
		t.Helper()
		if j, r, s := vus(); j != "Tom" || !strings.HasPrefix(r, "Tom") || strings.Contains(s, "Léa") || !strings.Contains(s, "Tom") {
			t.Errorf("%s : %q %q %q", cas, j, r, s)
		}
	}
	if _, err := a.DB.Exec("INSERT INTO absences (famille_id, membre_id, du, au, motif, cree_le) VALUES (1, 2, ?, ?, 'Voyage', 0)", cle(0), cle(3)); err != nil {
		t.Fatal(err)
	}
	essaiSans("Léa absente")
	a.DB.Exec("DELETE FROM absences")
	// Garde : à la maison la semaine d'avant, chez l'autre depuis avant-hier.
	if _, err := a.DB.Exec("INSERT INTO gardes (membre_id, famille_id, debut, depuis, chez) VALUES (2, 1, ?, ?, 'Papa')", cle(-9), cle(-9)); err != nil {
		t.Fatal(err)
	}
	essaiSans("Léa chez son père")
	// Elle va quand même à l'école : elle voit toujours ses cours.
	p, _ := m.charger(t.Context(), c)
	lea := a.NouveauContexte(l[1], f, "", nil)
	if j, err := m.journee(t.Context(), lea, p, false); err != nil || j == nil || len(j.Lignes) != 1 || lea.Membre.Nom != "Léa" {
		t.Errorf("Léa ne voit plus ses cours : %+v %v", j, err)
	}
	a.DB.Exec("INSERT INTO absences (famille_id, membre_id, du, au, motif, cree_le) VALUES (1, 3, ?, ?, 'Voyage', 0)", cle(0), cle(3))
	if j, r, s := vus(); j != "" || strings.Contains(r, "Pas cours") || s != "" {
		t.Errorf("personne : %q %q %q", j, r, s)
	}
}
