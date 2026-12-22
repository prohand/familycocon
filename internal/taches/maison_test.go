// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

func TestListeMaison(t *testing.T) {
	cles := map[string]bool{}
	for _, x := range tousLesEntretiens() {
		r := repetition.Regle{Type: repetition.Apres, N: x.Mois, Unite: repetition.UniteMois, Depuis: "2026-12-26"}
		if cles[x.Cle] || repetition.Lire(r.String()) != r || utf8.RuneCountInString(x.Titre) > 80 || x.Emoji == "" {
			t.Errorf("ligne à revoir : %+v", x)
		}
		cles[x.Cle] = true
	}
	mardi := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	if s := repetition.CleJour(premierJour(mardi, 0)) + " " + repetition.CleJour(premierJour(mardi, 2)); s != "2026-12-26 2027-01-09" {
		t.Error(s)
	}
	samedi := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	if s := repetition.CleJour(premierJour(samedi, 0)); s != "2027-01-02" {
		t.Error(s)
	}
}

func TestMaison(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/maison")
	if code, _ := marie.Post("/taches/maison", nil); code != 400 {
		t.Errorf("rien de coché : %d", code)
	}
	choix := url.Values{"choix": {"fumee", "vmc", "inconnu"}}
	marie.PostValeurs("/taches/maison", choix)
	marie.PostValeurs("/taches/maison", choix) // deux fois : rien de plus
	l, err := a.Q.ExportTaches(t.Context(), donnees.ExportTachesParams{FamilleID: 1, Membre: sql.NullInt64{Int64: 1, Valid: true}})
	if err != nil || len(l) != 2 {
		t.Fatalf("tâches : %d %v", len(l), err)
	}
	if l[0].Repetition == l[1].Repetition || !strings.HasPrefix(l[0].Repetition, "apres:1m:") || !strings.HasPrefix(l[1].Repetition, "apres:3m:") {
		t.Errorf("délais : %s, %s", l[0].Repetition, l[1].Repetition)
	}
	if _, p := marie.Get("/taches/maison"); strings.Count(p, "déjà dans vos tâches") != 2 {
		t.Error("déjà là")
	}
}
