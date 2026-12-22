// SPDX-License-Identifier: GPL-3.0-or-later

package sondages

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestSondage(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	voix := func() string {
		t.Helper()
		var s string
		if err := a.DB.QueryRow("SELECT coalesce(group_concat(membre_id || ':' || choix_id, ' '), '') FROM (SELECT * FROM sondages_votes ORDER BY membre_id, choix_id)").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	lea.Get("/sondages/nouveau")
	for nom, m := range map[string]map[string]string{
		"sans question": {"question": " ", "choix": "a\nb"}, "une réponse": {"question": "Où ?", "choix": "Pizza\n\npizza"},
		"trop": {"question": "Où ?", "choix": "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11"}, "longue": {"question": "Où ?", "choix": "a\n" + strings.Repeat("x", 61)},
	} {
		if code, _ := lea.Post("/sondages", m); code != http.StatusBadRequest {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if code, p := lea.Post("/sondages", map[string]string{"question": "On mange quoi samedi ?", "choix": "- Pizza\n- Crêpes\n"}); code != 200 || !strings.Contains(p, "0 sur 3") {
		t.Fatalf("créer : %d\n%s", code, p)
	}
	// Montré sur l'accueil à qui n'a pas voté.
	if _, p := marie.Get("/"); !strings.Contains(p, "À vous de voter") || !strings.Contains(p, "On mange quoi samedi ?") {
		t.Fatal("sondage absent de l'accueil")
	}
	marie.Htmx, lea.Htmx, tom.Htmx = true, true, true
	voter := func(n *essai.Navigateur, choix int) (int, string) {
		return n.Post("/sondages/1/voter", map[string]string{"choix": strconv.Itoa(choix)})
	}
	if code, p := voter(marie, 1); code != 200 || !strings.Contains(p, `aria-pressed="true"`) || !strings.Contains(p, "1 sur 3") {
		t.Fatalf("voter : %d\n%s", code, p)
	}
	voter(marie, 2) // change d'avis : une seule voix
	if v := voix(); v != "1:2" {
		t.Fatalf("votes : %q", v)
	}
	voter(marie, 2) // retire son vote
	if v := voix(); v != "" {
		t.Fatalf("vote non retiré : %q", v)
	}
	if code, _ := voter(marie, 99); code != http.StatusBadRequest {
		t.Fatalf("réponse inconnue : %d", code)
	}
	voter(marie, 2)
	marie.Htmx = false
	if _, p := marie.Get("/"); strings.Contains(p, "À vous de voter") {
		t.Fatal("déjà voté : plus sur l'accueil")
	}
	voter(tom, 2)
	voter(lea, 1)
	// Tom n'est ni parent ni l'auteur.
	if code, _ := tom.Post("/sondages/1/terminer", nil); code != http.StatusForbidden {
		t.Fatalf("terminer par Tom : %d", code)
	}
	if code, _ := tom.Post("/sondages/1/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("supprimer par Tom : %d", code)
	}
	if _, p := tom.Get("/sondages"); strings.Contains(p, "/terminer") {
		t.Fatal("bouton Terminer montré à Tom")
	}
	lea.Htmx = false
	if _, p := lea.Post("/sondages/1/terminer", nil); !strings.Contains(p, "🏆 Crêpes") || strings.Contains(p, "🏆 Pizza") {
		t.Fatalf("résultat :\n%s", p)
	}
	if code, _ := voter(tom, 1); code != http.StatusBadRequest {
		t.Fatalf("vote après la fin : %d", code)
	}
	if _, p := marie.Get("/chercher?q=crepes"); !strings.Contains(p, "On mange quoi samedi ?") {
		t.Fatal("recherche dans les réponses")
	}

	// Plusieurs réponses ; oublié 30 jours : terminé tout seul.
	marie.Get("/sondages/nouveau")
	marie.Post("/sondages", map[string]string{"question": "Quels jours ?", "choix": "Lundi\nMardi\nJeudi", "plusieurs": "1"})
	marie.Post("/sondages/2/voter", map[string]string{"choix": "3"})
	marie.Post("/sondages/2/voter", map[string]string{"choix": "5"})
	if v := voix(); v != "1:2 1:3 1:5 2:1 3:2" {
		t.Fatalf("plusieurs réponses : %q", v)
	}
	m := &Module{a: a}
	trois := time.Now().Truncate(24 * time.Hour).Add(3 * time.Hour)
	ouvert := func() (n int) {
		a.DB.QueryRow("SELECT count(*) FROM sondages WHERE id = 2 AND clos_le = 0").Scan(&n)
		return n
	}
	m.menage(t.Context(), trois.AddDate(0, 0, 20))
	if ouvert() != 1 {
		t.Fatal("terminé trop tôt")
	}
	m.menage(t.Context(), trois.AddDate(0, 0, 32))
	if ouvert() != 0 {
		t.Fatal("pas terminé après 30 jours")
	}
	// Tom quitte la famille : son vote aussi.
	marie.Get("/famille")
	marie.Post("/famille/membres/3/retirer", nil)
	if v := voix(); strings.Contains(v, "3:2") {
		t.Fatalf("vote d'un membre parti : %q", v)
	}
	if code, _ := marie.Post("/sondages/1/supprimer", nil); code != 200 {
		t.Fatalf("supprimer : %d", code)
	}
}

// Une famille ne voit pas les sondages d'une autre : même numéro, introuvable.
func TestSondageAutreFamille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec(`INSERT INTO familles (id, nom, cree_le) VALUES (9, 'Autre', 1);
		INSERT INTO sondages (id, famille_id, question, cree_le) VALUES (7, 9, 'Secret ?', 1);
		INSERT INTO sondages_choix (id, sondage_id, texte) VALUES (70, 7, 'Oui')`); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/sondages"); strings.Contains(p, "Secret") {
		t.Fatal("sondage d'une autre famille montré")
	}
	for _, x := range []string{"voter", "terminer", "supprimer"} {
		if code, _ := marie.Post("/sondages/7/"+x, map[string]string{"choix": "70"}); code != http.StatusNotFound {
			t.Errorf("%s : %d", x, code)
		}
	}
}

// « Tout le monde a voté » : dit une fois, sans attendre un enfant à qui le
// module est caché.
func TestAvisUneSeuleFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	essai.Enfant(t, srv, marie, "Tom") // n° 3
	if _, err := a.DB.Exec("UPDATE membres SET modules_caches = 'sondages' WHERE id = 3"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/sondages/nouveau")
	marie.Post("/sondages", map[string]string{"question": "Où ?", "choix": "Mer\nMontagne"})
	lea.Get("/sondages")
	marie.Post("/sondages/1/voter", map[string]string{"choix": "1"})
	avis := func() (n int64) {
		if err := a.DB.QueryRow("SELECT avis_le FROM sondages").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if avis() != 0 {
		t.Error("Léa n'a pas voté")
	}
	if _, p := lea.Post("/sondages/1/voter", map[string]string{"choix": "1"}); avis() == 0 || !strings.Contains(p, "2 sur 2") {
		t.Error("tout le monde a voté")
	}
	if _, err := a.DB.Exec("UPDATE sondages SET avis_le = 5"); err != nil {
		t.Fatal(err)
	}
	lea.Post("/sondages/1/voter", map[string]string{"choix": "1"})
	lea.Post("/sondages/1/voter", map[string]string{"choix": "2"})
	if avis() != 5 {
		t.Error("dit deux fois")
	}
}
