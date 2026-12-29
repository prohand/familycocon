// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/notes"
	"familycocon/internal/repetition"
)

// Tâche reportée à « Ce soir », puis son heure changée : la nouvelle heure
// compte, le report au même jour reste.
func TestHeureApresCeSoir(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Arroser", "repetition": "jour"})
	id := idTache(t, a, "Arroser")
	auj := repetition.CleJour(essai.Maintenant())
	if _, err := a.DB.Exec("UPDATE taches SET reporte_cle = ?, reporte_au = ?, reporte_heure = '19:00' WHERE id = ?", auj, auj, id); err != nil {
		t.Fatal(err)
	}
	lire := func() donnees.Tache {
		x, err := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	adresse := fmt.Sprintf("/taches/%d", id)
	marie.Post(adresse, map[string]string{"titre": "Arroser les fleurs", "repetition": "jour"})
	if x := lire(); x.Titre != "Arroser les fleurs" || x.ReporteHeure != "19:00" {
		t.Fatalf("titre seul : %+v", x)
	}
	marie.Post(adresse, map[string]string{"titre": "Arroser", "repetition": "jour", "rappel": "20:30"})
	if x := lire(); x.Rappel != "20:30" || x.ReporteHeure != "" || x.ReporteAu != auj || x.ReporteCle != auj {
		t.Errorf("heure changée : %+v", x)
	}
}

// Tâche ou note cachée après coup : « Ce qui s'est passé » ne la montre plus.
func TestActiviteCacheeAussi(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); notes.Brancher(a) })
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	tom := essai.Enfant(t, srv, marie, "Tom")
	voit := func(qui string, n *essai.Navigateur, quoi string, veut bool) {
		t.Helper()
		if _, p := n.Get("/activite"); strings.Contains(p, quoi) != veut {
			t.Errorf("%s, %q : attendu %v", qui, quoi, veut)
		}
	}
	tache := map[string]string{"titre": "Cacher le vélo", "repetition": "unique", "visibilite": "famille"}
	marie.Post("/taches", tache)
	marie.Post("/taches", map[string]string{"titre": "Balayer", "repetition": "unique", "visibilite": "famille"})
	marie.Post("/taches/1/commentaires", map[string]string{"texte": "chez mamie"})
	marie.Post("/notes", map[string]string{"titre": "Surprise", "texte": "x", "visibilite": "famille"})
	for _, x := range []string{"Cacher le vélo", "chez mamie", "Surprise"} {
		voit("Tom avant", tom, x, true)
	}
	tache["visibilite"], tache["titre"] = "parents", "Ranger"
	marie.Post("/taches/1", tache)
	marie.Post("/notes/1", map[string]string{"titre": "Surprise", "texte": "x", "visibilite": "privee"})
	for _, x := range []string{"Cacher le vélo", "chez mamie", "Surprise"} {
		voit("Tom après", tom, x, false)
		voit("Marie", marie, x, true)
	}
	voit("Paul", paul, "Cacher le vélo", true)
	voit("Paul", paul, "Surprise", false)
	voit("Tom", tom, "Balayer", true)
	tache["visibilite"] = "privee"
	marie.Post("/taches/1", tache)
	voit("Paul, tâche privée", paul, "chez mamie", false)
}
