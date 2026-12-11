// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// « Qui emmène ? » : un parent choisi (facultatif), montré sur l'événement et
// dans les listes ; un enfant refusé ; le rappel juste avant a un texte à
// part pour le conducteur ; le conducteur retiré de la famille, le champ se vide.
func TestQuiEmmene(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	essai.Enfant(t, srv, marie, "Léo")
	paris, _ := time.LoadLocation("Europe/Paris")
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 2)
	jour := d0.Format("2006-01-02")

	_, form := marie.Get("/agenda/nouveau")
	idPaul := essai.Trouver(t, form, `<option value="(\d+)">Paul</option>`)
	if strings.Contains(form, `">Léo</option>`) {
		t.Fatal("un enfant proposé dans « Qui emmène ? »")
	}
	// Un enfant (ou un inconnu) : refusé.
	_, fam := marie.Get("/famille")
	idLeo := essai.Trouver(t, fam, `/famille/membres/(\d+)/pin`)
	for _, v := range []string{idLeo, "9999", "abc"} {
		if code, _ := marie.Post("/agenda", map[string]string{"titre": "Judo", "date": jour, "heure_debut": "17:00", "conducteur": v}); code != http.StatusBadRequest {
			t.Fatalf("conducteur %s accepté : %d", v, code)
		}
	}
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Judo", "date": jour, "heure_debut": "17:00", "lieu": "Gymnase",
		"rappel_avant": "15min", "conducteur": idPaul})
	marie.Post("/agenda", map[string]string{"titre": "Piscine", "date": jour, "heure_debut": "18:00"})

	// Montré dans la liste de la semaine et sur la fiche.
	_, page := paul.Get("/agenda?date=" + jour)
	if !strings.Contains(page, "🚗 Paul emmène") || strings.Count(page, "🚗") != 1 {
		t.Fatalf("conducteur absent de la liste :\n%s", page)
	}
	id := essai.Trouver(t, page, `href="/agenda/(\d+)"[^>]*>\s*<span class="heure">17:00`)
	if _, fiche := marie.Get("/agenda/" + id); !strings.Contains(fiche, `<option value="`+idPaul+`" selected>Paul</option>`) {
		t.Fatal("conducteur non gardé sur la fiche")
	}

	// Rappel juste avant : le texte commun dit qui emmène ; Paul a le sien.
	m := &Module{a: a}
	l := m.rappelsAvantDus(t.Context(), time.Date(d0.Year(), d0.Month(), d0.Day(), 16, 45, 0, 0, paris))
	if len(l) != 1 || l[0].texte != "⏰ Dans 15 min : Judo à 17 h 00 (📍 Gymnase) · 🚗 Paul" ||
		l[0].texteConducteur != "🚗 C'est toi qui emmènes · Dans 15 min : Judo à 17 h 00 (📍 Gymnase)" || l[0].conducteur == 0 {
		t.Fatalf("rappel : %+v", l)
	}

	// Résumé de la semaine : Paul emmène une fois sur deux événements.
	famille, err := a.Q.FamilleParID(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	idP, _ := strconv.ParseInt(idPaul, 10, 64)
	mbPaul, err := a.Q.MembreParID(t.Context(), donnees.MembreParIDParams{ID: idP, FamilleID: 1})
	if err != nil {
		t.Fatal(err)
	}
	cPaul := a.NouveauContexte(mbPaul, famille, "", nil)
	if s, err := m.semaine(t.Context(), cPaul, d0, d0.AddDate(0, 0, 7)); err != nil || s != "2 événements dont 1 où tu emmènes" {
		t.Fatalf("résumé de la semaine : %q %v", s, err)
	}
	if s, _ := m.semaine(t.Context(), cPaul, d0.AddDate(0, 0, 1), d0.AddDate(0, 0, 7)); s != "" {
		t.Fatalf("semaine vide : %q", s)
	}

	// Modifier sans conducteur : vidé ; puis de nouveau Paul.
	marie.Get("/agenda/" + id)
	marie.Post("/agenda/"+id, map[string]string{"titre": "Judo", "date": jour, "heure_debut": "17:00"})
	if _, page = marie.Get("/agenda?date=" + jour); strings.Contains(page, "🚗") {
		t.Fatal("conducteur non retiré")
	}
	marie.Post("/agenda/"+id, map[string]string{"titre": "Judo", "date": jour, "heure_debut": "17:00", "conducteur": idPaul})
	// Paul quitte la famille : plus personne n'emmène.
	marie.Get("/famille")
	if code, _ := marie.Post("/famille/membres/"+idPaul+"/retirer", nil); code != 200 {
		t.Fatalf("retrait de Paul : %d", code)
	}
	if _, page = marie.Get("/agenda?date=" + jour); strings.Contains(page, "🚗") {
		t.Fatal("conducteur parti encore affiché")
	}
	if _, fiche := marie.Get("/agenda/" + id); strings.Contains(fiche, "selected>Paul") {
		t.Fatal("conducteur parti encore choisi")
	}
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM evenements WHERE conducteur_id IS NOT NULL").Scan(&n); err != nil || n != 0 {
		t.Fatalf("champ non vidé en base : %d %v", n, err)
	}
}
