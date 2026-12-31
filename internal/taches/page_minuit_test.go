// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// La liste est restée ouverte après minuit (tablette de la cuisine) : cocher
// la tâche d'hier ne coche pas celle d'aujourd'hui (son rappel ne partirait
// plus), et décocher celle d'hier ne décoche pas celle d'aujourd'hui.
func TestTachePageDeLaVeille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Sortir le chien", "repetition": "jour"})
	u := fmt.Sprintf("/taches/%d", idTache(t, a, "Sortir le chien"))
	auj, hier := repetition.CleJour(essai.Maintenant()), repetition.CleJour(essai.Maintenant().AddDate(0, 0, -1))
	// La coche envoie-t-elle la fois montrée ? Si oui, la page d'hier envoie hier.
	page := func(geste string) map[string]string {
		_, p := marie.Get("/taches")
		if regexp.MustCompile(u + `/` + geste + `"[^>]*?fois[^>]*?` + auj).MatchString(p) {
			return map[string]string{"fois": hier}
		}
		return nil
	}
	faites := func() (n int) {
		if err := a.DB.QueryRow("SELECT count(*) FROM taches_faites WHERE occurrence = ?", auj).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	code, _ := marie.Post(u+"/faire", page("faire"))
	if n := faites(); code != http.StatusConflict || n != 0 {
		t.Errorf("cocher sur la page d'hier : réponse %d, faite aujourd'hui %d fois (attendu 409, 0)", code, n)
	}
	// Page rechargée : la coche du jour marche.
	if code, _ := marie.Post(u+"/faire", map[string]string{"fois": auj}); code != 200 || faites() != 1 {
		t.Errorf("cocher sur la page du jour : réponse %d, faite %d fois (attendu 200, 1)", code, faites())
	}
	code, _ = marie.Post(u+"/defaire", page("defaire"))
	if n := faites(); code != http.StatusConflict || n != 1 {
		t.Errorf("décocher sur la page d'hier : réponse %d, faite aujourd'hui %d fois (attendu 409, 1)", code, n)
	}
}

// Pareil pour une sous-tâche, et pour « C'est fait » du minuteur.
func TestEtapeEtMinuteurDeLaVeille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Devoirs", "repetition": "jour", "etapes": "Lecture"})
	id := idTache(t, a, "Devoirs")
	u := fmt.Sprintf("/taches/%d", id)
	auj, hier := repetition.CleJour(essai.Maintenant()), repetition.CleJour(essai.Maintenant().AddDate(0, 0, -1))
	if _, p := marie.Get("/taches"); !regexp.MustCompile(u + `/etapes/1"[^>]*?fois[^>]*?` + auj).MatchString(p) {
		t.Error("la sous-tâche n'envoie pas la fois montrée")
	}
	_, p := marie.Get(fmt.Sprintf("/taches/minuteur?tache=%d", id))
	if v := essai.Formulaire(t, p, u+"/faire"); v.Get("fois") != auj {
		t.Errorf("minuteur : fois %q, attendu %q", v.Get("fois"), auj)
	}
	for _, x := range []struct {
		fois string
		code int
	}{{hier, http.StatusConflict}, {auj, http.StatusOK}} {
		if code, _ := marie.Post(u+"/etapes/1", map[string]string{"fois": x.fois, "cochee": "1"}); code != x.code {
			t.Errorf("sous-tâche, page du %s : réponse %d, attendu %d", x.fois, code, x.code)
		}
	}
}
