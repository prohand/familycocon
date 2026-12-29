// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

// Une catégorie entière passe en « Parents seulement » : les nouvelles déjà
// écrites de ses tâches et de ses notes ne sont plus montrées aux enfants.
func TestActiviteCategorieCachee(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a); notes.Brancher(a) })
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	tom := essai.Enfant(t, srv, marie, "Tom")
	for _, x := range []string{"taches", "notes"} {
		if code, _ := marie.Post("/"+x+"/categories", map[string]string{"nom": "Cadeaux", "emoji": "🎁"}); code != 200 {
			t.Fatalf("catégorie de %s : %d", x, code)
		}
	}
	id := essai.Trouver(t, func() string { _, p := marie.Get("/taches/nouvelle"); return p }(), `<option value="(\d+)"[^>]*>[^<]*Cadeaux`)
	marie.Post("/taches", map[string]string{"titre": "Acheter le vélo", "repetition": "unique", "visibilite": "famille", "categorie": id})
	marie.Post("/taches", map[string]string{"titre": "Balayer", "repetition": "unique", "visibilite": "famille"})
	id2 := essai.Trouver(t, func() string { _, p := marie.Get("/notes/nouvelle"); return p }(), `<option value="(\d+)"[^>]*>[^<]*Cadeaux`)
	marie.Post("/notes", map[string]string{"titre": "Idées de Noël", "texte": "x", "visibilite": "famille", "categorie": id2})
	voit := func(qui string, n *essai.Navigateur, quoi string, veut bool) {
		t.Helper()
		if _, p := n.Get("/activite"); strings.Contains(p, quoi) != veut {
			t.Errorf("%s, %q : attendu %v", qui, quoi, veut)
		}
	}
	voit("Tom avant", tom, "Acheter le vélo", true)
	voit("Tom avant", tom, "Idées de Noël", true)
	marie.Post("/taches/categories", map[string]string{"action": "parents", "id": id, "parents": "1"})
	marie.Post("/notes/categories", map[string]string{"action": "parents", "id": id2, "parents": "1"})
	for _, x := range []string{"Acheter le vélo", "Idées de Noël"} {
		voit("Tom après", tom, x, false)
		voit("Paul", paul, x, true)
	}
	voit("Tom", tom, "Balayer", true)
}

// Changement d'heure (Paris) : le rappel de 2 h 30 part une seule fois, la
// nuit où cette heure n'existe pas comme celle où elle existe deux fois.
func TestRappelChangementDHeure(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	m := &Module{a: a}
	marie.Post("/taches", map[string]string{"titre": "Four", "repetition": "jour", "rappel": "02:30"})
	marie.Post("/taches", map[string]string{"titre": "Volets", "repetition": "jour", "rappel": "18:00", "rappel_avant": "1h"})
	a.DB.Exec("UPDATE taches SET cree_le = 1700000000") // l'essai marche encore après 2027
	paris, _ := time.LoadLocation("Europe/Paris")
	for _, x := range []struct {
		jour string
		four []string
	}{{"2027-03-28", []string{"03:30"}}, {"2027-10-31", []string{"02:30"}}} {
		d, _ := time.ParseInLocation("2006-01-02", x.jour, paris)
		var heures []string
		vus := 0
		for q := d; q.Before(d.AddDate(0, 0, 1)); q = q.Add(5 * time.Minute) {
			m.envoyerRappels(t.Context(), q)
			var n int
			if err := a.DB.QueryRow("SELECT count(*) FROM taches_rappels").Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > vus {
				heures = append(heures, q.In(paris).Format("15:04"))
			}
			vus = n
		}
		if got, veut := strings.Join(heures, " "), strings.Join(append(x.four, "17:00", "18:00"), " "); got != veut {
			t.Errorf("%s : %s, attendu %s", x.jour, got, veut)
		}
		a.DB.Exec("DELETE FROM taches_rappels")
	}
}
