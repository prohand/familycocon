// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// 29 sous-tâches ; Paul et Marie en ajoutent chacun une, puis Marie une autre
// sur la page restée ouverte : jamais plus de 30 (ensuite, plus rien ne
// s'enregistrait, et une sous-tâche retirée revenait).
func TestSousTachesJamaisPlusDeTrente(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	var l []string
	for i := range 29 {
		l = append(l, fmt.Sprintf("Affaire %d", i+1))
	}
	liste := strings.Join(l, "\n")
	marie.Post("/taches", map[string]string{"titre": "Valise", "repetition": "unique", "etapes": liste})
	u := fmt.Sprintf("/taches/%d", idTache(t, a, "Valise"))
	_, page := marie.Get(u + "/modifier")
	_, autre := paul.Get(u + "/modifier")
	v := essai.Formulaire(t, autre, u)
	v.Set("etapes", liste+"\nCrème solaire")
	paul.PostValeurs(u, v)
	v = essai.Formulaire(t, page, u)
	v.Set("etapes", liste+"\nPasseports")
	code, p := marie.PostValeurs(u, v)
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM taches_etapes").Scan(&n); err != nil || n != 30 || code != 400 || !strings.Contains(p, "30 sous-tâches au plus") {
		t.Errorf("%d sous-tâches (%v), réponse %d, attendu 30 et un message", n, err, code)
	}
	// La page rechargée s'enregistre.
	_, page = marie.Get(u + "/modifier")
	v = essai.Formulaire(t, page, u)
	v.Set("titre", "La valise")
	if code, _ := marie.PostValeurs(u, v); code != 200 {
		t.Errorf("titre changé ensuite : réponse %d, attendu 200", code)
	}
}
