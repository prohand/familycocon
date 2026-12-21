// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Le jour du passage à l'heure d'été ne dure que 23 heures.
func TestQuandHeureEte(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("fuseaux absents")
	}
	auj := time.Date(2026, 3, 28, 12, 0, 0, 0, paris)
	for jours, attendu := range map[int]string{0: "Aujourd'hui", 1: "Demain", 2: "Dans 2 jours"} {
		if q := Quand(auj.AddDate(0, 0, jours), auj); q != attendu {
			t.Errorf("+%d : %s", jours, q)
		}
	}
}

// Ce qui suit une transaction n'est fait que si elle réussit.
func TestApresTransaction(t *testing.T) {
	a := nouvelleAppTest(t, nil)
	fait := 0
	panne := errors.New("panne")
	err := a.Transaction(context.Background(), func(q *donnees.Queries) error {
		a.ApresTransaction(q, func() { fait++ })
		return panne
	})
	if !errors.Is(err, panne) || fait != 0 {
		t.Fatalf("transaction annulée : %v, %d", err, fait)
	}
	if err := a.Transaction(context.Background(), func(q *donnees.Queries) error {
		a.ApresTransaction(q, func() { fait++ })
		a.ApresTransaction(q, func() { fait++ })
		return nil
	}); err != nil || fait != 2 {
		t.Fatalf("transaction réussie : %v, %d", err, fait)
	}
}

func TestMinuscule(t *testing.T) {
	for s, v := range map[string]string{"Mardi 3 mars": "mardi 3 mars", "Été": "été", "": ""} {
		if m := Minuscule(s); m != v {
			t.Errorf("%q : %q", s, m)
		}
	}
}

// Taille du texte choisie dans Moi : posée sur la page, gardée avec le thème.
func TestTailleTexte(t *testing.T) {
	_, _, marie := familleTest(t)
	marie.get("/moi")
	marie.post("/moi/theme", map[string]string{"theme": "", "texte": "grand"})
	if _, page := marie.get("/"); !strings.Contains(page, `<html lang="fr" data-texte="grand">`) {
		t.Fatal("texte grand non appliqué")
	}
	if code, _ := marie.post("/moi/theme", map[string]string{"theme": "", "texte": "geant"}); code != 400 {
		t.Fatalf("taille inconnue acceptée : %d", code)
	}
}
