// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func jour(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSemainesAB(t *testing.T) {
	// Lundi 7 décembre 2026 : semaine A.
	for _, x := range []struct{ jour, attendu string }{
		{"2026-12-07", "A"}, {"2026-12-13", "A"}, {"2026-12-14", "B"}, {"2026-12-21", "A"},
		{"2026-12-06", "B"}, {"2026-11-29", "A"}, {"2027-01-04", "A"}, {"2027-04-05", "B"},
	} {
		if l := lettre("2026-12-07", jour(x.jour)); l != x.attendu {
			t.Errorf("%s : semaine %q, attendu %q", x.jour, l, x.attendu)
		}
	}
	// Changement d'heure (25 octobre 2026) : pas de décalage.
	paris, _ := time.LoadLocation("Europe/Paris")
	if l := lettre("2026-10-19", time.Date(2026, 10, 26, 0, 30, 0, 0, paris)); l != "B" {
		t.Errorf("après le changement d'heure : %q", l)
	}
	if lettre("", jour("2026-12-07")) != "" {
		t.Error("sans semaine A connue : pas de lettre")
	}
}

func TestHeures(t *testing.T) {
	for s, attendu := range map[string]string{"08:30": "8 h 30", "14:00": "14 h", "00:15": "0 h 15"} {
		if h := Heure(s); h != attendu {
			t.Errorf("%s : %q", s, h)
		}
	}
	l := []donnees.Cours{{Debut: "10:00", Fin: "11:00"}, {Debut: "08:30", Fin: "12:00"}}
	if h := horaires(l); h != "8 h 30 – 12 h" {
		t.Errorf("horaires : %q", h)
	}
}

func TestEmploiDuTemps(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, p := marie.Get("/ecole"); !strings.Contains(p, "fait pour les enfants") {
		t.Fatal("page sans enfant")
	}
	lea := essai.Enfant(t, srv, marie, "Léa") // n° 2
	tom := essai.Enfant(t, srv, marie, "Tom") // n° 3
	cours := func(plus map[string]string) map[string]string {
		m := map[string]string{"enfant": "2", "nom": "Maths", "jour": "1", "debut": "08:30", "fin": "09:30", "semaine": ""}
		for k, v := range plus {
			m[k] = v
		}
		return m
	}
	marie.Get("/ecole/nouveau?enfant=2")
	// Refus.
	for nom, m := range map[string]map[string]string{
		"sans nom": {"nom": " "}, "jour": {"jour": "8"}, "heure": {"debut": "8h"}, "fin avant": {"fin": "08:00"},
		"semaine": {"semaine": "C"}, "inconnu": {"enfant": "99"},
	} {
		if code, _ := marie.Post("/ecole", cours(m)); code != http.StatusBadRequest {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	// « Ajouter le suivant » : même jour, à la suite.
	code, p := marie.Post("/ecole", cours(map[string]string{"encore": "1"}))
	if code != 200 || !strings.Contains(p, `name="debut" value="09:30"`) || !strings.Contains(p, "Maths ajouté") {
		t.Fatalf("cours suivant : %d\n%s", code, p)
	}
	marie.Post("/ecole", cours(map[string]string{"nom": "Piscine", "jour": "2", "semaine": "A", "salle": "Bassin"}))
	marie.Post("/ecole", cours(map[string]string{"nom": "Musique", "jour": "2", "semaine": "B"}))
	_, p = marie.Get("/ecole?enfant=2")
	if !strings.Contains(p, "Piscine") || !strings.Contains(p, "Musique") || !strings.Contains(p, "À régler") {
		t.Fatalf("semaine non réglée : tout est montré, avec un avis\n%s", p)
	}
	// Cette semaine est une B : Musique ; l'autre semaine, Piscine.
	marie.Post("/ecole/semaines", map[string]string{"enfant": "2", "choix": "B"})
	_, p = marie.Get("/ecole?enfant=2")
	if strings.Contains(p, "Piscine") || !strings.Contains(p, "Musique") || !strings.Contains(p, "Semaine B (en cours)") {
		t.Fatalf("semaine B :\n%s", p)
	}
	if _, p = marie.Get("/ecole?enfant=2&semaine=A"); !strings.Contains(p, "Piscine") || strings.Contains(p, "Musique") {
		t.Fatal("semaine A")
	}
	if code, _ := marie.Post("/ecole/semaines", map[string]string{"enfant": "2", "choix": "Z"}); code != http.StatusBadRequest {
		t.Fatalf("choix inconnu : %d", code)
	}

	// Droits : Tom voit l'emploi du temps de Léa, sans pouvoir le changer.
	_, p = tom.Get("/ecole?enfant=2")
	if !strings.Contains(p, "Maths") || strings.Contains(p, `href="/ecole/1"`) || strings.Contains(p, "＋ Cours") {
		t.Fatal("Tom doit seulement lire celui de Léa")
	}
	for _, x := range []struct {
		chemin string
		champs map[string]string
	}{{"/ecole", cours(nil)}, {"/ecole/1", cours(nil)}, {"/ecole/1/supprimer", nil}, {"/ecole/semaines", map[string]string{"enfant": "2", "choix": "A"}}} {
		if code, _ := tom.Post(x.chemin, x.champs); code != http.StatusForbidden {
			t.Errorf("%s par Tom : %d", x.chemin, code)
		}
	}
	if code, _ := tom.Get("/ecole/1"); code != http.StatusForbidden {
		t.Errorf("formulaire du cours de Léa pour Tom : %d", code)
	}
	// Léa modifie le sien.
	lea.Get("/ecole")
	if code, p := lea.Post("/ecole/1", cours(map[string]string{"nom": "Mathématiques"})); code != 200 || !strings.Contains(p, "Mathématiques") {
		t.Fatalf("modifier : %d", code)
	}
	// Recherche, puis suppression.
	if _, p := marie.Get("/chercher?q=piscine"); !strings.Contains(p, "Léa, mardi à 8 h 30") {
		t.Fatalf("recherche :\n%s", p)
	}
	if code, _ := lea.Post("/ecole/1/supprimer", nil); code != 200 {
		t.Fatalf("supprimer : %d", code)
	}
	// Léa quitte la famille : ses cours partent.
	marie.Get("/famille")
	marie.Post("/famille/membres/2/retirer", nil)
	var n int
	if err := a.DB.QueryRow("SELECT (SELECT count(*) FROM ecole_cours) + (SELECT count(*) FROM ecole_semaines)").Scan(&n); err != nil || n != 0 {
		t.Fatalf("cours restants après le départ : %d, %v", n, err)
	}
}

// Accueil et résumé du soir : la journée, puis celle de demain ; rien les
// jours sans école.
func TestJournee(t *testing.T) {
	var m *Module
	conges := map[string]string{}
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		m = &Module{a: a}
		Brancher(a)
		a.AjouterConges(func(_ context.Context, _ *appli.Contexte, _, _ time.Time) (map[string]string, error) {
			return conges, nil
		})
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	essai.Enfant(t, srv, marie, "Tom")
	auj := essai.Maintenant()
	demain := time.Date(auj.Year(), auj.Month(), auj.Day()+1, 0, 0, 0, 0, auj.Location())
	ajouter := func(eleve int64, j time.Time, debut, fin, nom string) {
		if err := a.Q.CreerCours(t.Context(), donnees.CreerCoursParams{FamilleID: 1, MembreID: eleve, Jour: int64(repetition.NumeroJour(j)),
			Debut: debut, Fin: fin, Nom: nom, CreeLe: 1}); err != nil {
			t.Fatal(err)
		}
	}
	ajouter(2, demain, "08:30", "09:30", "Maths")
	ajouter(2, demain, "14:00", "16:30", "Sport")
	ajouter(3, demain, "09:00", "11:30", "Dessin")
	if _, p := marie.Get("/"); !strings.Contains(p, "École demain") || !strings.Contains(p, "Léa · 8 h 30 – 16 h 30") || !strings.Contains(p, "Tom · 9 h – 11 h 30") {
		t.Fatalf("accueil de Marie :\n%s", p)
	}
	if _, p := lea.Get("/"); !strings.Contains(p, "14 h Sport") || strings.Contains(p, "Dessin") {
		t.Fatal("accueil de Léa : ses cours seulement")
	}
	// Tant que la journée n'est pas finie, c'est elle qui est montrée.
	ajouter(2, auj, "00:00", "23:59", "Classe verte")
	if _, p := marie.Get("/"); !strings.Contains(p, "Classe verte") || strings.Contains(p, "École demain") {
		t.Fatal("cours du jour attendus")
	}
	soir := func(id int64) string {
		t.Helper()
		f, _ := a.Q.FamilleParID(t.Context(), 1)
		mb, _ := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: id, FamilleID: 1})
		l, err := m.demain(t.Context(), a.NouveauContexte(mb, f, "", nil), demain, demain.AddDate(0, 0, 1))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(l, "|")
	}
	if s := soir(1); s != "🎒 Léa : 8 h 30 – 16 h 30|🎒 Tom : 9 h – 11 h 30" {
		t.Errorf("soir de Marie : %q", s)
	}
	if s := soir(2); s != "🎒 8 h 30 – 16 h 30 : Maths, Sport" {
		t.Errorf("soir de Léa : %q", s)
	}
	conges[repetition.CleJour(auj)], conges[repetition.CleJour(demain)] = "Vacances de Noël", "Vacances de Noël"
	if s := soir(1); s != "" {
		t.Errorf("soir en vacances : %q", s)
	}
	if _, p := marie.Get("/"); strings.Contains(p, "Classe verte") || strings.Contains(p, "École demain") {
		t.Fatal("cours montrés pendant les vacances")
	}
	if _, p := marie.Get("/ecole"); !strings.Contains(p, "Vacances de Noël : pas d'école") {
		t.Fatal("la page dit que ce sont les vacances")
	}
}
