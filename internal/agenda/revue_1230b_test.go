// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Le réveillon d'hier 20 h à 3 h ne se dit pas « 20:00 » aujourd'hui.
func TestRevueFeteDeLaVeille(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	marie.Post("/agenda", map[string]string{"titre": "Réveillon", "date": auj.AddDate(0, 0, -1).Format("2006-01-02"), "heure_debut": "20:00",
		"date_fin": auj.Format("2006-01-02"), "heure_fin": "03:00"})
	for _, u := range []string{"/", "/tableau"} {
		_, p := marie.Get(u)
		if !strings.Contains(p, "Réveillon") || !strings.Contains(p, "Jusqu&#39;à 03:00") || strings.Contains(p, "20:00") {
			t.Errorf("%s : la fête d'hier soir est montrée à 20:00", u)
		}
	}
	_, p := marie.Get("/agenda?date=" + auj.AddDate(0, 0, -1).Format("2006-01-02") + "&vue=mois&jour=" + auj.AddDate(0, 0, -1).Format("2006-01-02"))
	if !strings.Contains(p, "20:00<small>03:00</small>") {
		t.Error("le jour même : 20:00 – 03:00")
	}
}

func TestRevueHeureSelonLeJour(t *testing.T) {
	h := func(j, h int) time.Time { return time.Date(2027, 1, j, h, 0, 0, 0, time.UTC) }
	o := Occurrence{Debut: h(4, 18), Fin: h(6, 10)} // du lundi 18 h au mercredi 10 h
	for i, veut := range []string{"18:00/", "Journée/", "Jusqu'à 10:00/"} {
		l := duJour([]Occurrence{o}, h(4+i, 0))
		if s := l[0].Heure() + "/" + l[0].HeureFin(); s != veut {
			t.Errorf("jour %d : %s, attendu %s", i+1, s, veut)
		}
	}
	if len(duJour([]Occurrence{o}, h(7, 0))) != 0 {
		t.Error("fini")
	}
}

// Voyages caché à ce membre : l'absence se voit, pas le nom du voyage.
func TestRevueNomDuVoyageCache(t *testing.T) {
	l := []donnees.Absence{{MembreID: 1, Motif: "Surprise Disneyland"}, {MembreID: 1, Motif: "Déplacement"}}
	l[0].VoyageID.Int64, l[0].VoyageID.Valid = 3, true
	parID := map[int64]*donnees.Membre{1: {ID: 1, Nom: "Marie"}}
	for _, ouvert := range []bool{true, false} {
		c := &appli.Contexte{Actifs: map[string]bool{"voyages": ouvert}}
		x := absents(c, l, parID)
		if (x[0].Motif != "") != ouvert || x[1].Motif != "Déplacement" || l[0].Motif == "" {
			t.Errorf("ouvert %v : %q, %q", ouvert, x[0].Motif, x[1].Motif)
		}
	}
}
