// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Une tâche « une fois » faite ce matin, puis rendue régulière : elle reste
// faite, et sa coche reste comptée.
func TestUniqueFaitePuisReguliere(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	for i, rep := range []string{"semaine", "mois", "jour"} {
		titre := fmt.Sprintf("Filtre %d", i)
		marie.Post("/taches", map[string]string{"titre": titre, "repetition": "unique"})
		id := idTache(t, a, titre)
		if code, _ := marie.Post(fmt.Sprintf("/taches/%d/faire", id), nil); code != 200 {
			t.Fatal(code)
		}
		if code, p := marie.Post(fmt.Sprintf("/taches/%d", id), map[string]string{"titre": titre, "repetition": rep}); code != 200 {
			t.Fatal(code, p)
		}
		var n int
		if err := a.DB.QueryRow("SELECT count(*) FROM taches_faites WHERE tache_id = ?", id).Scan(&n); err != nil || n != 1 {
			t.Errorf("une fois → %s : %d coche gardée, attendu 1 (%v)", rep, n, err)
		}
		_, p := marie.Get("/taches")
		if strings.Contains(p, fmt.Sprintf(`/taches/%d/faire`, id)) {
			t.Errorf("une fois → %s : de nouveau à faire aujourd'hui", rep)
		}
	}
}

// Pareil pour « tous les 3 mois après la dernière fois ».
func TestUniqueFaitePuisApres(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/taches", map[string]string{"titre": "Filtre", "repetition": "unique"})
	id := idTache(t, a, "Filtre")
	marie.Post(fmt.Sprintf("/taches/%d/faire", id), nil)
	if code, p := marie.Post(fmt.Sprintf("/taches/%d", id), map[string]string{"titre": "Filtre", "repetition": "apres", "apres_n": "3", "apres_unite": "m"}); code != 200 {
		t.Fatal(code, p)
	}
	var rep string
	var n int
	_ = a.DB.QueryRow("SELECT repetition, (SELECT count(*) FROM taches_faites) FROM taches").Scan(&rep, &n)
	if n != 1 {
		t.Errorf("%s : %d coche, attendu 1", rep, n)
	}
	if _, p := marie.Get("/taches"); strings.Contains(p, fmt.Sprintf(`/taches/%d/faire`, id)) {
		t.Errorf("%s : de nouveau à faire aujourd'hui", rep)
	}
}

// « Après la dernière fois », puis « une fois », plusieurs fois de suite :
// aucune coche ne se perd.
func TestApresUniqueAllersRetours(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	apres := map[string]string{"titre": "Filtre", "repetition": "apres", "apres_n": "3", "apres_unite": "m"}
	marie.Post("/taches", apres)
	u := fmt.Sprintf("/taches/%d", idTache(t, a, "Filtre"))
	for i := range 3 {
		marie.Post(u+"/faire", nil)
		marie.Post(u, map[string]string{"titre": "Filtre", "repetition": "unique"})
		marie.Post(u+"/faire", nil)
		marie.Post(u, apres)
		var n int
		if err := a.DB.QueryRow("SELECT count(*) FROM taches_faites").Scan(&n); err != nil || n != 2*i+2 {
			t.Errorf("tour %d : %d coches (%v), attendu %d", i, n, err, 2*i+2)
		}
		// Il y a longtemps : de nouveau à faire.
		if _, err := a.DB.Exec("UPDATE taches_faites SET fait_le = fait_le - 86400*200"); err != nil {
			t.Fatal(err)
		}
	}
}
