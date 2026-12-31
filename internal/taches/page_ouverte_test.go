// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"slices"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Marie a la page « Modifier » ouverte ; Paul reporte la tâche (bouton de la
// liste). Marie enregistre une description : la tâche reste reportée.
func TestPageOuverteGardeLeReport(t *testing.T) {
	auj := essai.Maintenant()
	for _, x := range []struct{ quand, date, rappel string }{
		{"demain", repetition.CleJour(auj.AddDate(0, 0, 1)), "09:00"},
		{"soir", repetition.CleJour(auj), heureSoir},
	} {
		if x.quand == "soir" && auj.Format(formatHeure) >= "18:00" {
			continue // « Ce soir » n'est plus proposé
		}
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		paul := essai.Parent(t, srv, marie, "Paul")
		marie.Get("/taches/nouvelle")
		marie.Post("/taches", map[string]string{"titre": "Appeler le plombier", "repetition": "unique", "date_rappel": repetition.CleJour(auj), "rappel": "09:00"})
		u := fmt.Sprintf("/taches/%d", idTache(t, a, "Appeler le plombier"))
		_, page := marie.Get(u + "/modifier")
		paul.Get("/taches")
		if code, p := paul.Post(u+"/reporter", map[string]string{"quand": x.quand}); code != 200 {
			t.Fatal(code, p)
		}
		v := essai.Formulaire(t, page, u)
		v.Set("description", "Son numéro est sur le frigo")
		if code, p := marie.PostValeurs(u, v); code != 200 {
			t.Fatal(code, p)
		}
		var date, rappel, description, cle string
		if err := a.DB.QueryRow("SELECT date_rappel, rappel, description, reporte_cle FROM taches").Scan(&date, &rappel, &description, &cle); err != nil {
			t.Fatal(err)
		}
		if date != x.date || rappel != x.rappel || description == "" || (x.quand == "soir") != (cle == cleSoir) {
			t.Errorf("%s : prévue le %s à %s (%q), attendu le %s à %s", x.quand, date, rappel, cle, x.date, x.rappel)
		}
		// Changée exprès : la nouvelle date est prise.
		_, page = marie.Get(u + "/modifier")
		v = essai.Formulaire(t, page, u)
		v.Set("date_rappel", repetition.CleJour(auj.AddDate(0, 0, 9)))
		marie.PostValeurs(u, v)
		if _ = a.DB.QueryRow("SELECT date_rappel FROM taches").Scan(&date); date != repetition.CleJour(auj.AddDate(0, 0, 9)) {
			t.Errorf("date choisie non prise : %s", date)
		}
	}
}

// Deux parents ajoutent chacun une sous-tâche à la même valise : les deux
// restent, et celle qu'un des deux a retirée ne revient pas.
func TestPageOuverteGardeLesSousTaches(t *testing.T) {
	for _, x := range []struct {
		marie  string
		attend []string
	}{
		{"Maillots\nDoudou", []string{"Maillots", "Crème solaire"}},                           // pas touchées
		{"Maillots\nDoudou\nPasseports", []string{"Maillots", "Passeports", "Crème solaire"}}, // une de plus
	} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		paul := essai.Parent(t, srv, marie, "Paul")
		marie.Get("/taches/nouvelle")
		marie.Post("/taches", map[string]string{"titre": "Valise", "repetition": "unique", "etapes": "Maillots\nDoudou"})
		id := idTache(t, a, "Valise")
		u := fmt.Sprintf("/taches/%d", id)
		_, page := marie.Get(u + "/modifier")
		_, autre := paul.Get(u + "/modifier")
		v := essai.Formulaire(t, autre, u)
		v.Set("etapes", "Maillots\r\nCrème solaire")
		paul.PostValeurs(u, v)
		v = essai.Formulaire(t, page, u)
		v.Set("description", "Départ samedi")
		v.Set("etapes", x.marie)
		if code, p := marie.PostValeurs(u, v); code != 200 {
			t.Fatal(code, p)
		}
		l, err := a.Q.EtapesTache(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		var noms []string
		for _, e := range l {
			noms = append(noms, e.Texte)
		}
		if !slices.Equal(noms, x.attend) {
			t.Errorf("sous-tâches %q, attendu %q", noms, x.attend)
		}
	}
}
