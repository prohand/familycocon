// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"testing"
	"time"

	"familycocon/internal/essai"
)

// « janv », « ven » ne sont pas compris : l'événement ne doit pas être écrit
// aujourd'hui (ou demain) à la place.
func TestRevue1230JourAbrege(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda")
	jour := essai.Maintenant().AddDate(0, 1, 0)
	mois := []string{"janv", "févr", "mars", "avr", "mai", "juin", "juil", "août", "sept", "oct", "nov", "déc"}[jour.Month()-1]
	texte := "Coiffeur " + jour.Format("2") + " " + mois + ". 14h"
	marie.Post("/agenda/rapide", map[string]string{"texte": texte})
	var titre string
	var debut int64
	if a.DB.QueryRow("SELECT titre, debut FROM evenements").Scan(&titre, &debut) == nil {
		if d := time.Unix(debut, 0).In(jour.Location()); d.Format("2006-01-02") != jour.Format("2006-01-02") {
			t.Errorf("%q → « %s » le %s", texte, titre, d.Format("02/01 15:04"))
		}
	}
}
