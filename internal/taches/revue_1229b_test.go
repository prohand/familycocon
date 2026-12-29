// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"database/sql"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// « Une fois » cochée puis redatée : elle revient, avec son rappel.
func TestRevueUniqueRedatee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Post("/taches", map[string]string{"titre": "Vidange", "repetition": "unique", "date_rappel": jourEssai(0), "rappel": "08:00"})
	id := idTache(t, a, "Vidange")
	marie.Post(fmt.Sprintf("/taches/%d/faire", id), nil)
	// À refaire dans 5 jours : on change la date.
	if code, _ := marie.Post(fmt.Sprintf("/taches/%d", id), map[string]string{"titre": "Vidange", "repetition": "unique", "date_rappel": jourEssai(5), "rappel": "08:00"}); code != 200 {
		t.Fatal(code)
	}
	x := essai.Maintenant().AddDate(0, 0, 5)
	(&Module{a: a}).envoyerRappels(t.Context(), time.Date(x.Year(), x.Month(), x.Day(), 8, 0, 30, 0, x.Location()))
	var n int
	a.DB.QueryRow("SELECT count(*) FROM taches_rappels WHERE tache_id = ? AND jour = ?", id, jourEssai(5)).Scan(&n)
	if n != 1 {
		t.Error("aucun rappel à la nouvelle date")
	}
	// Le lendemain de la coche, la tâche n'est plus nulle part.
	a.DB.Exec("UPDATE taches_faites SET fait_le = fait_le - 86400")
	if _, p := marie.Get("/taches"); !strings.Contains(p, fmt.Sprintf("/taches/%d/faire", id)) {
		t.Error("la tâche a disparu de la liste")
	}
}

// Tour de rôle : un membre quitte la famille, ou le formulaire change le
// tour. Celui dont c'est le tour le garde, puis la suite continue.
func TestRevueTourGarde(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Parent(t, srv, marie, "Paul")
	essai.Enfant(t, srv, marie, "Tom")
	essai.Enfant(t, srv, marie, "Léa")
	m := &Module{a: a}
	// Les trois semaines qui viennent : qui fait la tâche ?
	qui := func(id int64) (out []int64) {
		t.Helper()
		membres, _ := a.Q.MembresDeFamille(t.Context(), 1)
		x, err := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
		if err != nil {
			t.Fatal(err)
		}
		tr, _, err := m.toursTache(t.Context(), x, repetition.CleJour(essai.Maintenant()))
		if err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			out = append(out, assigneLe(x, repetition.Lire(x.Repetition), essai.Maintenant().AddDate(0, 0, 7*i), appli.MembresParID(membres), tr).ID)
		}
		return out
	}
	ajouter := func(titre string, tour ...string) int64 {
		marie.PostValeurs("/taches", url.Values{"titre": {titre}, "repetition": {"semaine"}, "assigne": {"tour"}, "tour": tour})
		return idTache(t, a, titre)
	}
	un, deux, trois := ajouter("Un", "1", "2", "3"), ajouter("Deux", "2", "3", "1"), ajouter("Trois", "3", "1", "2")
	avant := map[int64][]int64{un: qui(un), deux: qui(deux), trois: qui(trois)}
	faite := avant[deux] // la fois de cette semaine est faite : c'est la prochaine qui compte
	marie.Post(fmt.Sprintf("/taches/%d/faire", deux), nil)
	// Tom (3) quitte la famille : les autres restent dans le même ordre.
	marie.Post("/famille/membres/3/retirer", nil)
	for id, l := range avant {
		var veut []int64
		for _, x := range slices.Concat(l, l) {
			if x != 3 && len(veut) < 3 {
				veut = append(veut, x)
			}
		}
		got := qui(id)
		if id == deux {
			got, veut = got[1:2], nil
			for _, x := range faite[1:] {
				if x != 3 && veut == nil {
					veut = []int64{x}
				}
			}
		}
		if !slices.Equal(got, veut) {
			t.Errorf("tâche %d : avant %v, après le départ de Tom %v, attendu %v", id, l, got, veut)
		}
	}
	// Le formulaire ajoute Léa (4) : même personne cette semaine.
	l := qui(un)
	marie.PostValeurs(fmt.Sprintf("/taches/%d", un), url.Values{"titre": {"Un"}, "repetition": {"semaine"}, "assigne": {"tour"}, "tour": {"1", "2", "4"}})
	if got := qui(un); got[0] != l[0] || !slices.Contains(got, 4) {
		t.Errorf("Léa ajoutée au tour : %v puis %v", l, got)
	}
	// Rien de tout ça n'est un « tour passé » à la main.
	if h, err := a.Q.HistoriqueToursPasses(t.Context(), donnees.HistoriqueToursPassesParams{FamilleID: 1, MembreID: sql.NullInt64{Int64: 1, Valid: true}, Depuis: 1, Parent: 1}); err != nil || len(h) != 0 {
		t.Errorf("historique : %v %v", h, err)
	}
}

// « Ce soir » puis « Demain » : l'heure d'origine revient.
func TestRevueCeSoirPuisDemain(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	a.DB.Exec("UPDATE familles SET fuseau = 'Pacific/Honolulu'") // la journée y est encore longue
	ici, _ := time.LoadLocation("Pacific/Honolulu")
	if time.Now().In(ici).Format("15:04") >= "18:30" {
		t.Skip("trop tard")
	}
	marie.Post("/taches", map[string]string{"titre": "Colis", "repetition": "unique", "date_rappel": time.Now().In(ici).Format("2006-01-02"), "rappel": "08:00"})
	id := idTache(t, a, "Colis")
	c1, _ := marie.Post(fmt.Sprintf("/taches/%d/reporter", id), map[string]string{"quand": "soir"})
	c2, _ := marie.Post(fmt.Sprintf("/taches/%d/reporter", id), map[string]string{"quand": "demain"})
	var h, d string
	a.DB.QueryRow("SELECT rappel, date_rappel FROM taches WHERE id = ?", id).Scan(&h, &d)
	if h != "08:00" {
		t.Errorf("%d %d, %s : rappel de demain à %s, attendu 08:00", c1, c2, d, h)
	}
}

// Le tour changé par deux membres au même instant : décalé une seule fois.
func TestRevueTourDeuxEnvois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Parent(t, srv, marie, "Paul")
	essai.Enfant(t, srv, marie, "Tom")
	essai.Enfant(t, srv, marie, "Léa")
	membres, _ := a.Q.MembresDeFamille(t.Context(), 1)
	qui := func(id int64) int64 {
		x, _ := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
		tr, _, _ := (&Module{a: a}).toursTache(t.Context(), x, repetition.CleJour(essai.Maintenant()))
		return assigneLe(x, repetition.Lire(x.Repetition), essai.Maintenant(), appli.MembresParID(membres), tr).ID
	}
	for i := range 8 {
		titre := fmt.Sprintf("Tour %d", i)
		f := url.Values{"titre": {titre}, "repetition": {"semaine"}, "assigne": {"tour"}, "tour": {"1", "2", "3"}}
		marie.PostValeurs("/taches", f)
		id := idTache(t, a, titre)
		avant := qui(id)
		f["tour"] = []string{"4", "1", "2", "3"}
		var g sync.WaitGroup
		for range 2 {
			g.Go(func() { marie.PostValeurs(fmt.Sprintf("/taches/%d", id), f) })
		}
		g.Wait()
		if apres := qui(id); apres != avant {
			t.Errorf("%s : %d puis %d", titre, avant, apres)
		}
	}
}

// Faite, puis sa répétition change : elle reste faite si la nouvelle période
// est la même, et revient à la suivante.
func TestRevueRepetitionApresCoche(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	for i, x := range []struct {
		de, vers string
		ilYa     int // jours depuis la coche
		faite    bool
	}{{"jour", "semaine", 0, true}, {"semaine", "jour", 0, true}, {"jour", "mois", 0, true}, {"jour", "semaine", 7, false}, {"jour", "mois", 40, false}} {
		titre := fmt.Sprintf("Four %d", i)
		marie.Post("/taches", map[string]string{"titre": titre, "repetition": x.de})
		id := idTache(t, a, titre)
		le := auj.AddDate(0, 0, -x.ilYa)
		cle, _ := repetition.Lire(x.de).Occurrence(le)
		if _, err := a.DB.Exec("INSERT INTO taches_faites (tache_id, occurrence, fait_par, fait_le) VALUES (?, ?, 1, ?)", id, cle, le.Unix()); err != nil {
			t.Fatal(err)
		}
		marie.Post(fmt.Sprintf("/taches/%d", id), map[string]string{"titre": titre, "repetition": x.vers})
		cle, _ = repetition.Lire(x.vers).Occurrence(auj)
		_, err := a.Q.FaiteParOccurrence(t.Context(), donnees.FaiteParOccurrenceParams{TacheID: id, Occurrence: cle})
		if (err == nil) != x.faite {
			t.Errorf("%s puis %s, cochée il y a %d jours : faite = %v", x.de, x.vers, x.ilYa, err == nil)
		}
	}
	// Première fois dans trois jours : la coche d'aujourd'hui ne la remplace pas.
	marie.Post("/taches", map[string]string{"titre": "Filtre", "repetition": "jour"})
	id := idTache(t, a, "Filtre")
	marie.Post(fmt.Sprintf("/taches/%d/faire", id), nil)
	x, _ := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
	r := repetition.Regle{Type: repetition.Tous, N: 10, Unite: "j", Depuis: repetition.CleJour(auj.AddDate(0, 0, 3))}
	if p := passageRegle(x, r, auj, derniere{}); !p.AVenir {
		t.Fatalf("pas encore commencée : %+v", p)
	}
	avant, _ := a.Q.DerniereCoche(t.Context(), id)
	if err := garderCoche(t.Context(), a.Q, x, r, auj); err != nil {
		t.Fatal(err)
	}
	if apres, _ := a.Q.DerniereCoche(t.Context(), id); apres != avant {
		t.Errorf("faite d'avance : %+v", apres)
	}
}
