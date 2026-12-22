// SPDX-License-Identifier: GPL-3.0-or-later

package repetition

import (
	"net/url"
	"testing"
	"time"
)

func jourTest(t *testing.T, s string) time.Time {
	t.Helper()
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	j, err := time.ParseInLocation("2006-01-02", s, paris)
	if err != nil {
		t.Fatal(err)
	}
	return j.Add(20 * time.Hour) // le soir : l'heure ne doit rien changer
}

// Règles datées : écrites puis relues, et une règle abîmée vaut « une fois ».
func TestDateesLecture(t *testing.T) {
	for s, texte := range map[string]string{
		"lemois:15:2026-12-21": "Le 15 du mois",
		"lemois:1:2026-12-21":  "Le 1er du mois",
		"lemois:31:2026-12-21": "Le dernier jour du mois",
		"tous:10j:2026-12-21":  "Tous les 10 jours",
		"tous:3s:2026-12-21":   "Toutes les 3 semaines",
		"tous:1s:2026-12-21":   "Toutes les semaines",
		"apres:3m:2026-12-21":  "3 mois après la dernière fois",
		"apres:1j:2026-12-21":  "1 jour après la dernière fois",
	} {
		r := Lire(s)
		if r.String() != s || r.Texte() != texte || !r.Repete() || !r.Datee() {
			t.Errorf("%q relu en %q (%q)", s, r.String(), r.Texte())
		}
	}
	for _, s := range []string{"lemois:32:2026-12-21", "lemois:15:", "lemois:15", "tous:0j:2026-12-21", "tous::2026-12-21",
		"tous:10x:2026-12-21", "tous:999j:2026-12-21", "apres:3m:demain", "apres:3m:2026-12-21:x"} {
		if r := Lire(s); r.Type != Unique {
			t.Errorf("%q accepté : %+v", s, r)
		}
	}
}

func TestDateesPeriodes(t *testing.T) {
	cas := []struct{ regle, jour, debut, suivant string }{
		// Le 15 : avant la première fois, le jour même, après, au Nouvel An.
		{"lemois:15:2026-12-21", "2026-12-21", "", "2027-01-15"},
		{"lemois:15:2026-12-15", "2026-12-15", "2026-12-15", "2027-01-15"},
		{"lemois:15:2026-12-10", "2027-01-14", "2026-12-15", "2027-01-15"},
		// Le dernier jour des mois plus courts.
		{"lemois:31:2026-12-01", "2027-02-28", "2027-02-28", "2027-03-31"},
		{"lemois:31:2026-12-01", "2027-02-27", "2027-01-31", "2027-02-28"},
		{"lemois:31:2027-02-01", "2027-01-20", "", "2027-02-28"},
		// Tous les 10 jours, changement d'heure du 28 mars compris.
		{"tous:10j:2027-03-20", "2027-03-29", "2027-03-20", "2027-03-30"},
		{"tous:10j:2027-03-20", "2027-03-30", "2027-03-30", "2027-04-09"},
		{"tous:10j:2027-03-20", "2027-03-19", "", "2027-03-20"},
		{"tous:3s:2026-12-21", "2027-01-11", "2027-01-11", "2027-02-01"},
		// Tous les mois depuis un 31 : sans glisser au 28 après février.
		{"tous:1m:2026-12-31", "2027-02-28", "2027-02-28", "2027-03-31"},
		{"tous:1m:2026-12-31", "2027-03-30", "2027-02-28", "2027-03-31"},
		{"tous:3m:2026-11-30", "2027-02-27", "2026-11-30", "2027-02-28"},
	}
	for _, x := range cas {
		r, j := Lire(x.regle), jourTest(t, x.jour)
		d, ok := r.Debut(j)
		debut := ""
		if ok {
			debut = CleJour(d)
		}
		if suivant := CleJour(r.Suivant(j)); debut != x.debut || suivant != x.suivant {
			t.Errorf("%s le %s : %q puis %q, attendu %q puis %q", x.regle, x.jour, debut, suivant, x.debut, x.suivant)
		}
		if _, prevu := r.Occurrence(j); prevu != ok {
			t.Errorf("%s le %s : prévu %v", x.regle, x.jour, prevu)
		}
	}
	// Le numéro avance d'un à chaque fois (tour de rôle).
	for _, s := range []string{"lemois:31:2026-12-01", "tous:10j:2026-12-01", "tous:1m:2026-12-31"} {
		r, j := Lire(s), jourTest(t, "2027-01-05")
		for range 20 {
			n := r.Suivant(j)
			if r.Numero(n) != r.Numero(j)+1 {
				t.Fatalf("%s : numéro %d puis %d (%s)", s, r.Numero(j), r.Numero(n), CleJour(n))
			}
			j = n
		}
	}
}

func TestDepuisFormulaireLibre(t *testing.T) {
	ancienne := Lire("tous:10j:2026-01-01")
	cas := []struct {
		v      url.Values
		attend string // vide : refusé
	}{
		{url.Values{"repetition": {"lemois"}, "jour_mois": {"15"}}, "lemois:15:2026-12-21"},
		{url.Values{"repetition": {"lemois"}, "jour_mois": {"32"}}, ""},
		{url.Values{"repetition": {"tous"}, "tous_n": {"10"}, "tous_unite": {"j"}}, "tous:10j:2026-01-01"},
		{url.Values{"repetition": {"tous"}, "tous_n": {"9"}, "tous_unite": {"j"}}, "tous:9j:2026-12-21"},
		{url.Values{"repetition": {"tous"}, "tous_n": {"10"}, "tous_unite": {"j"}, "a_partir": {"2027-01-04"}}, "tous:10j:2027-01-04"},
		{url.Values{"repetition": {"tous"}, "tous_n": {"10"}, "tous_unite": {"x"}}, ""},
		{url.Values{"repetition": {"apres"}, "apres_n": {"3"}, "apres_unite": {"m"}, "a_partir": {"hier"}}, ""},
		{url.Values{"repetition": {"apres"}, "apres_n": {"3"}, "apres_unite": {"m"}}, "apres:3m:2026-12-21"},
		{url.Values{"repetition": {"jour"}}, "jour"},
	}
	for _, x := range cas {
		r, err := DepuisFormulaireLibre(x.v, ancienne, "2026-12-21")
		if (err != nil) != (x.attend == "") || (err == nil && r.String() != x.attend) {
			t.Errorf("%v : %q %v, attendu %q", x.v, r.String(), err, x.attend)
		}
	}
	// Les missions des enfants n'ont pas ces règles.
	if _, err := DepuisFormulaire(url.Values{"repetition": {"lemois"}, "jour_mois": {"15"}}); err == nil {
		t.Error("règle datée acceptée pour une mission")
	}
}
