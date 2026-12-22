// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Rappel « la veille » : le jour visé est demain (qui est absent demain ne
// compte pas dans le tour).
func TestRappelVeilleJourVise(t *testing.T) {
	samedi := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	_, _, _, jour, du := rappelAvance(donnees.Tache{Repetition: "jours:7", RappelAvant: "veille"}, samedi, derniere{})
	if !du || jour != "2026-12-27" {
		t.Errorf("%v %q", du, jour)
	}
}

func TestRevueDecembre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	auj := essai.Maintenant()
	debut := jourEssai(4)
	regle := repetition.Regle{Type: repetition.Tous, N: 10, Unite: repetition.UniteJours, Depuis: debut}
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Filtre", "repetition": "unique"})
	id := idTache(t, a, "Filtre")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := a.DB.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Règle datée faite hier, en avance : c'est la fois d'après qui est annoncée.
	exec("UPDATE taches SET repetition = ? WHERE id = ?", regle.String(), id)
	exec("INSERT INTO taches_faites (tache_id, occurrence, fait_par, fait_le) VALUES (?, ?, 1, ?)", id, "t"+debut, auj.AddDate(0, 0, -1).Unix())
	_, p := marie.Get("/taches")
	d := auj.AddDate(0, 0, 14)
	if x := d.Format("02/01"); !strings.Contains(p, "📅 "+x) || strings.Contains(p, "📅 "+auj.AddDate(0, 0, 4).Format("02/01")) {
		t.Errorf("prochaine fois : attendu le %s", x)
	}
	// Copie d'une tâche à date passée, rappelée la veille : le formulaire
	// proposé est accepté tel quel (sans la veille d'on ne sait quel jour).
	marie.Post("/taches", map[string]string{"titre": "Colis", "repetition": "unique", "date_rappel": jourEssai(3), "rappel_avant": "veille"})
	colis := idTache(t, a, "Colis")
	exec("UPDATE taches SET date_rappel = ? WHERE id = ?", jourEssai(-3), colis)
	if _, p := marie.Get("/taches/nouvelle?copie=" + strconv.FormatInt(colis, 10)); !strings.Contains(p, "Copie de") || strings.Contains(p, `value="veille" selected`) {
		t.Error("copie : la veille reste choisie")
	}
	// Départ : le texte de ses tâches privées part aussi.
	paul.Get("/taches/nouvelle")
	paul.Post("/taches", map[string]string{"titre": "Cadeau surprise", "repetition": "unique", "visibilite": "privee", "description": "Un collier", "etapes": "Payer"})
	if idTache(t, a, "Cadeau surprise") == 0 {
		t.Fatal("tâche privée")
	}
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/membres/2/retirer", nil); code != 200 {
		t.Fatalf("retirer : %d", code)
	}
	var n int
	if err := a.DB.QueryRow(`SELECT (SELECT count(*) FROM taches WHERE titre LIKE 'Cadeau%' OR description <> '') + (SELECT count(*) FROM taches_etapes)`).Scan(&n); err != nil || n != 0 {
		t.Errorf("il reste %d textes privés %v", n, err)
	}
}
