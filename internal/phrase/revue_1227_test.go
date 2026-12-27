// SPDX-License-Identifier: GPL-3.0-or-later

package phrase

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Deux jours ou deux heures liés par un mot (« et », « à », « jusqu'à »…) :
// ils restent dans le titre, jamais le dernier seul.
func TestJamaisAMoitie(t *testing.T) {
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	membres := []donnees.Membre{{ID: 2, Nom: "Léa"}}
	for _, x := range []struct {
		agenda                    bool
		texte, titre, date, heure string
	}{
		{true, "Ski du 24/12 au jeudi 31/12", "Ski du 24/12 au jeudi 31/12", "", ""},
		{true, "Centre aéré du lundi 5 au vendredi 9 juillet", "Centre aéré du lundi 5 au vendredi 9 juillet", "", ""},
		{true, "Travaux jusqu'au mardi 5 janvier", "Travaux jusqu'au mardi 5 janvier", "", ""},
		{true, "Judo lundi et mercredi 17h", "Judo lundi et mercredi", "", "17:00"},
		{false, "Courses samedi ou dimanche", "Courses samedi ou dimanche", "", ""},
		{false, "Courses ce soir et demain", "Courses ce soir et demain", "", ""},
		{false, "Demain et jeudi garder Tom", "Demain et jeudi garder Tom", "", ""},
		{false, "Permanence de mardi à jeudi", "Permanence de mardi à jeudi", "", ""},
		{false, "Fièvre depuis lundi", "Fièvre depuis lundi", "", ""},
		{false, "Garderie jusqu'à 18h", "Garderie jusqu'à 18h", "", ""},
		{false, "Garder Tom de 14h à 16h", "Garder Tom de 14h à 16h", "", ""},
		{true, "Réunion mardi entre 14h et 16h", "Réunion mardi entre 14h et 16h", "", ""},
		{true, "Dentiste mardi 14 h 30", "Dentiste", "2026-12-22", "14:30"},
		{true, "Dentiste mardi à 9 h", "Dentiste", "2026-12-22", "09:00"},
		{false, "Garderie jusqu'à 18 h", "Garderie jusqu'à 18 h", "", ""},
		{false, "Louer 2 heures le court", "Louer 2 heures le court", "", ""},
		// Toujours compris.
		{true, "Garder Tom de 14h à 16h", "Garder Tom", "2026-12-21", "14:00"},
		{false, "Appeler Paul demain et lui dire", "Appeler Paul et lui dire", "2026-12-22", ""},
		{false, "Pain et lait demain à 18h Léa", "Pain et lait", "2026-12-22", "18:00"},
		{false, "Demain au marché", "au marché", "2026-12-22", ""},
		{false, "Aller au cinéma demain", "Aller au cinéma", "2026-12-22", ""},
	} {
		got := Lire(x.texte, lundi, membres, Options{Agenda: x.agenda})
		if got.Titre != x.titre || got.Date != x.date || got.Heure != x.heure {
			t.Errorf("%q → titre %q, date %q, heure %q", x.texte, got.Titre, got.Date, got.Heure)
		}
	}
}
