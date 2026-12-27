// SPDX-License-Identifier: GPL-3.0-or-later

package poubelles

import (
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Corriger le nom d'un bac le soir, après le rappel : il ne repart pas. Une
// autre heure, ou une autre personne à prévenir : il repart.
func TestRappelPasRenvoyeApresModification(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	marie.Get("/poubelles/nouveau")
	ici := essai.Maintenant()
	bac := map[string]string{"nom": "Vere", "emoji": "🟢", "jour": string(rune('0' + numero(ici.AddDate(0, 0, 1)))), "rythme": semaine, "rappel": "19", "membre": "0"}
	marie.Post("/poubelles", bac)
	m := &Module{a: a}
	rappels := func() int {
		bacs, err := a.Q.PoubellesARappeler(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, l, err := m.aRappeler(ctx, bacs, time.Date(ici.Year(), ici.Month(), ici.Day(), 19, 30, 0, 0, ici.Location()))
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if n := rappels(); n != 1 {
		t.Fatalf("premier rappel : %d", n)
	}
	bac["nom"] = "Verre"
	marie.Post("/poubelles/1", bac)
	if n := rappels(); n != 0 {
		t.Errorf("nom corrigé : rappel envoyé une deuxième fois")
	}
	bac["membre"] = "2"
	marie.Post("/poubelles/1", bac)
	if n := rappels(); n != 1 {
		t.Errorf("autre personne : %d", n)
	}
	bac["rappel"] = "18"
	marie.Post("/poubelles/1", bac)
	if n := rappels(); n != 1 {
		t.Errorf("autre heure : %d", n)
	}
}
