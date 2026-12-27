// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"familycocon/internal/donnees"
)

// Deux « Remettre » en même temps (deux touchers, deux parents) : l'objet
// ne revient qu'une fois.
func TestRemettreDeuxFoisEnMemeTemps(t *testing.T) {
	a, _, marie := familleTest(t)
	ctx := context.Background()
	c := contexteDe(t, a, "marie")
	a.AjouterCorbeille(GenreCorbeille{Cle: "notes", Nom: "Note", Module: "notes", Table: "notes", Max: 100,
		Voir: func(*Contexte) bool { return true }, URL: func(int64) string { return "/corbeille" }})
	for tour := range 10 {
		n, err := a.Q.CreerNote(ctx, donnees.CreerNoteParams{FamilleID: c.Famille.ID, Titre: "Liste", Couleur: 1, CreeLe: 1, ModifieLe: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Transaction(ctx, func(q *donnees.Queries) error {
			return a.Jeter(ctx, q, c, Jete{Genre: "notes", ID: n.ID, Titre: "Liste"})
		}); err != nil {
			t.Fatal(err)
		}
		var id, le int64
		if err := a.DB.QueryRow(`SELECT id, supprime_le FROM corbeille`).Scan(&id, &le); err != nil {
			t.Fatal(err)
		}
		k, err := a.Q.CorbeilleParID(ctx, donnees.CorbeilleParIDParams{ID: id, FamilleID: c.Famille.ID, SupprimeLe: le})
		if err != nil {
			t.Fatal(err)
		}
		// Les deux demandes ont lu l'élément avant que l'une ne le remette.
		for range 2 {
			_ = a.Transaction(ctx, func(q *donnees.Queries) error {
				_, err := a.remettre(ctx, q, k)
				return err
			})
		}
		var nb int
		if err := a.DB.QueryRow(`SELECT count(*) FROM notes`).Scan(&nb); err != nil || nb != tour+1 {
			t.Fatalf("tour %d : %d notes (%v)", tour, nb, err)
		}
	}
	// Par la page : jamais d'erreur du serveur, et un message clair.
	n, _ := a.Q.CreerNote(ctx, donnees.CreerNoteParams{FamilleID: c.Famille.ID, Titre: "Fin", Couleur: 1, CreeLe: 1, ModifieLe: 1})
	if err := a.Transaction(ctx, func(q *donnees.Queries) error {
		return a.Jeter(ctx, q, c, Jete{Genre: "notes", ID: n.ID, Titre: "Fin"})
	}); err != nil {
		t.Fatal(err)
	}
	var id, le int64
	if err := a.DB.QueryRow(`SELECT id, supprime_le FROM corbeille`).Scan(&id, &le); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			code, _ := marie.post("/corbeille/"+strconv.FormatInt(id, 10)+"/remettre", map[string]string{"le": strconv.FormatInt(le, 10)})
			if code != 200 && code != 404 {
				t.Errorf("statut %d", code)
			}
		})
	}
	wg.Wait()
	var nb int
	if err := a.DB.QueryRow(`SELECT count(*) FROM notes WHERE titre = 'Fin'`).Scan(&nb); err != nil || nb != 1 {
		t.Fatalf("%d notes « Fin » (%v)", nb, err)
	}
}

// Un long texte partagé avec un lien : le lien n'est pas coupé.
func TestPartagerLongTexteGardeLeLien(t *testing.T) {
	a, _, marie := familleTest(t)
	a.AjouterPartage(Partage{Module: "courses", Emoji: "🛒", Texte: "Aux courses", URL: "/courses", Poster: true})
	const lien = "https://exemple.fr/un-article"
	for nom, texte := range map[string]string{
		"lien à part":            strings.Repeat("mot ", 600),
		"lien à la fin du texte": strings.Repeat("mot ", 600) + lien,
	} {
		_, page := marie.get("/partager?" + url.Values{"titre": {"Article"}, "texte": {texte}, "lien": {lien}}.Encode())
		if !strings.Contains(page, lien) {
			t.Errorf("%s : lien perdu", nom)
		}
	}
	_, page := marie.get("/partager?" + url.Values{"texte": {"Voir " + lien}, "lien": {lien}}.Encode())
	if strings.Contains(page, "Voir "+lien+"\n"+lien) {
		t.Error("lien écrit deux fois")
	}
}
