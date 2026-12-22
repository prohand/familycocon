// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"context"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestCalculer(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	auj := time.Date(2026, 12, 21, 10, 0, 0, 0, paris) // lundi
	cree := time.Date(2026, 11, 1, 9, 0, 0, 0, paris).Unix()
	jours := func(de, a int, sauf ...int) map[string]int64 {
		m := map[string]int64{}
		for i := de; i <= a; i++ {
			m[repetition.CleJour(auj.AddDate(0, 0, -i))] = 1
		}
		for _, i := range sauf {
			delete(m, repetition.CleJour(auj.AddDate(0, 0, -i)))
		}
		return m
	}
	for _, x := range []struct {
		nom   string
		h     donnees.Habitude
		jours map[string]int64
		serie int
		taux  int
	}{
		{"rien", donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: auj.Unix()}, nil, 0, -1},
		{"fait aujourd'hui aussi", donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: cree}, jours(0, 4), 5, 17},
		{"aujourd'hui pas encore fait", donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: cree}, jours(1, 4), 4, 14},
		{"hier manqué", donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: cree}, jours(0, 10, 1), 1, 33},
		{"plus de 30 jours de suite", donnees.Habitude{Repetition: "jour", Cible: 1, CreeLe: cree}, jours(0, 44), 45, 100},
		// Lundi, mercredi, vendredi : les autres jours ne cassent pas la série.
		{"certains jours", donnees.Habitude{Repetition: "jours:1,3,5", Cible: 1, CreeLe: cree}, jours(3, 7), 3, 25},
		{"cible pas atteinte", donnees.Habitude{Repetition: "jour", Cible: 8, CreeLe: cree}, jours(0, 4), 0, 0},
	} {
		l := calculer(x.h, x.jours, auj, paris)
		if l.Serie != x.serie || l.Taux != x.taux {
			t.Errorf("%s : série %d, taux %d ; attendu %d, %d", x.nom, l.Serie, l.Taux, x.serie, x.taux)
		}
		if len(l.Sept) != 7 || len(l.Mois) != 35 || l.Mois[34].Cle != "2026-12-27" || !l.Mois[34].AVenir {
			t.Errorf("%s : calendrier", x.nom)
		}
	}
}

func TestHabitudesDeBoutEnBout(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/habitudes/nouvelle")
	if code, p := marie.Post("/habitudes", map[string]string{"nom": "Boire de l'eau", "emoji": "💧", "repetition": "jour", "cible": "2"}); code != 200 || !strings.Contains(p, "0/2") {
		t.Fatalf("création : %d", code)
	}
	for _, mauvais := range []map[string]string{
		{"nom": "", "repetition": "jour", "cible": "1"}, {"nom": "x", "repetition": "mois", "cible": "1"},
		{"nom": "x", "repetition": "jour", "cible": "0"}, {"nom": "x", "repetition": "jour", "cible": "1", "rappel": "26:00"},
	} {
		if code, _ := marie.Post("/habitudes", mauvais); code != 400 {
			t.Fatalf("%v accepté : %d", mauvais, code)
		}
	}
	marie.Htmx = true
	marie.Post("/habitudes/1/plus", nil)
	_, p := marie.Post("/habitudes/1/plus", nil)
	if !strings.Contains(p, "2/2") || !strings.Contains(p, "🔥 1 jour") {
		t.Fatalf("deux verres :\n%s", p)
	}
	if _, p = marie.Post("/habitudes/1/plus", nil); !strings.Contains(p, "2/2") { // pas au-delà
		t.Fatal("cible dépassée")
	}
	if _, p = marie.Post("/habitudes/1/moins", nil); !strings.Contains(p, "1/2") {
		t.Fatal("une fois de moins")
	}
	// Hier rattrapé ; demain et il y a deux mois refusés.
	jour := func(n int) string { return repetition.CleJour(essai.Maintenant().AddDate(0, 0, n)) }
	if code, p := marie.Post("/habitudes/1/jour", map[string]string{"jour": jour(-1), "fait": "1"}); code != 200 || !strings.Contains(p, "mois-habitude") {
		t.Fatalf("hier : %d", code)
	}
	for _, n := range []int{1, -60} {
		if code, _ := marie.Post("/habitudes/1/jour", map[string]string{"jour": jour(n), "fait": "1"}); code != 400 {
			t.Fatalf("jour %d accepté", n)
		}
	}

	// Personnelles : ni l'autre parent, ni l'enfant.
	paul.Get("/habitudes")
	lea.Get("/habitudes")
	if _, p := paul.Get("/habitudes"); strings.Contains(p, "Boire") {
		t.Fatal("habitude de Marie vue par Paul")
	}
	paul.Htmx, lea.Htmx = true, true
	for _, chemin := range []string{"/plus", "/moins", "/jour", "/supprimer", ""} {
		for _, n := range []*essai.Navigateur{paul, lea} {
			if code, _ := n.Post("/habitudes/1"+chemin, map[string]string{"nom": "x", "repetition": "jour", "cible": "1", "jour": jour(0), "fait": "1"}); code != 404 {
				t.Fatalf("%s par un autre membre : %d", chemin, code)
			}
		}
	}
	// Un enfant n'en crée pas pour un autre ; un parent en crée pour l'enfant.
	if code, _ := lea.Post("/habitudes", map[string]string{"nom": "x", "repetition": "jour", "cible": "1", "membre": "1"}); code != 403 {
		t.Fatalf("enfant pour un parent : %d", code)
	}
	if code, _ := marie.Post("/habitudes", map[string]string{"nom": "x", "repetition": "jour", "cible": "1", "membre": "3"}); code != 403 {
		t.Fatalf("parent pour l'autre parent : %d", code)
	}
	marie.Post("/habitudes", map[string]string{"nom": "Lire", "repetition": "jour", "cible": "1", "membre": "2"})
	lea.Htmx, paul.Htmx = false, false
	if _, p := lea.Get("/habitudes"); !strings.Contains(p, "Lire") {
		t.Fatal("habitude créée par un parent absente chez l'enfant")
	}
	if _, p := paul.Get("/habitudes"); !strings.Contains(p, "Lire") || !strings.Contains(p, "<h2>Léa</h2>") {
		t.Fatal("habitude de l'enfant absente chez les parents")
	}
	// Départ de l'enfant : ses habitudes s'effacent, pas celles de Marie.
	if err := a.Q.SupprimerHabitudesMembre(t.Context(), donnees.SupprimerHabitudesMembreParams{FamilleID: 1, MembreID: 2}); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = a.DB.QueryRow("SELECT count(*) FROM habitudes").Scan(&n)
	if n != 1 {
		t.Fatalf("%d habitudes après le départ", n)
	}
}

// Rappel : à l'heure, un jour prévu, pas si c'est déjà fait, une seule fois.
func TestRappelHabitude(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	essai.Famille(t, srv)
	ctx := context.Background()
	h, err := a.Q.CreerHabitude(ctx, donnees.CreerHabitudeParams{FamilleID: 1, MembreID: 1, Nom: "Lire", Emoji: "📖", Repetition: "jour", Cible: 1, Rappel: "20:00", CreeLe: 1})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{a: a}
	soir := time.Date(2026, 12, 21, 20, 0, 0, 0, essai.Maintenant().Location())
	rappele := func() string {
		x, _ := a.Q.HabitudeParID(ctx, donnees.HabitudeParIDParams{ID: h.ID, FamilleID: 1})
		return x.RappeleLe
	}
	m.envoyerRappels(ctx, soir.Add(-time.Minute))
	if rappele() != "" {
		t.Fatal("rappel avant l'heure")
	}
	m.envoyerRappels(ctx, soir.Add(time.Minute))
	if rappele() != "2026-12-21" {
		t.Fatal("rappel pas envoyé")
	}
	if n, _ := a.Q.MarquerRappelHabitude(ctx, donnees.MarquerRappelHabitudeParams{Jour: "2026-12-21", ID: h.ID}); n != 0 {
		t.Fatal("rappel deux fois le même jour")
	}
	// Le lendemain, déjà fait : rien.
	_ = a.Q.NoterJourHabitude(ctx, donnees.NoterJourHabitudeParams{HabitudeID: h.ID, Jour: "2026-12-22", Nombre: 1})
	m.envoyerRappels(ctx, soir.AddDate(0, 0, 1))
	if rappele() != "2026-12-21" {
		t.Fatal("rappel d'une habitude déjà faite")
	}
	if rappelDu("jours:2", "20:00", 0, soir) || !rappelDu("jours:1", "20:00", 0, soir) || rappelDu("jour", "20:00", 0, soir.Add(16*time.Minute)) {
		t.Fatal("jours prévus ou rattrapage")
	}
}
