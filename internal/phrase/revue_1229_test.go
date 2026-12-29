// SPDX-License-Identifier: GPL-3.0-or-later

package phrase

import (
	"testing"
	"time"
)

// Une plage ou une liste n'est jamais lue à moitié : le texte reste entier.
func TestPlagesEtListesEntieres(t *testing.T) {
	mardi := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	cas := []struct {
		texte, titre, date, heure, fin, regle string
		agenda                                bool
	}{
		{"Réunion demain 14h – 16h", "Réunion", "2026-12-30", "14:00", "16:00", "", true},
		{"Réunion demain 14h–16h", "Réunion", "2026-12-30", "14:00", "16:00", "", true},
		{"Réunion demain 14h – 16h", "Réunion 14h – 16h", "2026-12-30", "", "", "", false},
		{"Vacances 12 - 19 juillet", "Vacances 12 - 19 juillet", "", "", "", "", true},
		{"Camp 12/07 - 19/07", "Camp 12/07 - 19/07", "", "", "", "", true},
		{"Judo lundi, mercredi 17h", "Judo lundi, mercredi 17h", "", "", "", "", true},
		{"Judo lundi et mercredi 17h", "Judo lundi et mercredi 17h", "", "", "", "", false},
		{"Appeler le médecin 23h", "Appeler le médecin", "2026-12-29", "23:00", "", "", false},
		{"Judo lundi mercredi 17h", "Judo lundi mercredi 17h", "", "", "", "", false},
		{"Garde lundi / mercredi", "Garde lundi / mercredi", "", "", "", "", false},
		{"Judo lundi & mercredi", "Judo lundi & mercredi", "", "", "", "", true},
		{"Médicament 8h, 20h", "Médicament 8h, 20h", "", "", "", "", false},
		{"Bus tous les jours sauf dimanche", "Bus tous les jours sauf dimanche", "", "", "", "", false},
		{"Lundi, mercredi judo", "Lundi, mercredi judo", "", "", "", "", true},
		// Toujours compris.
		{"Courses - demain", "Courses", "2026-12-30", "", "", "", false},
		{"Demain, appeler le plombier", "appeler le plombier", "2026-12-30", "", "", "", false},
		{"Repas midi demain 12h", "Repas midi", "2026-12-30", "12:00", "", "", false},
		{"Groupe 3 - lundi", "Groupe 3", "2027-01-04", "", "", "", false},
		{"Préparer les affaires de lundi dimanche soir", "Préparer les affaires de lundi", "2027-01-03", "19:00", "", "", false},
		// Un jour dans le titre, un autre à la fin.
		{"Préparer le sac du lundi dimanche soir", "Préparer le sac du lundi", "2027-01-03", "19:00", "", "", false},
		{"Annuler le cours du mardi demain", "Annuler le cours du mardi", "2026-12-30", "", "", "", false},
		{"Valise pour samedi, vendredi soir", "Valise pour samedi", "2027-01-01", "19:00", "", "", false},
		{"Réunion du lundi demain 18h", "Réunion du lundi", "2026-12-30", "18:00", "", "", true},
		// Un tiret entre le jour et l'heure ; un numéro avant l'heure.
		{"Dentiste samedi - 10h", "Dentiste", "2027-01-02", "10:00", "", "", false},
		{"Rentrée 4 janvier - 8h30", "Rentrée", "2027-01-04", "08:30", "", "", true},
		{"Poubelles tous les mardis - 19h", "Poubelles", "", "19:00", "", "jours:2", false},
		{"Camp samedi 18h - dimanche 10h", "Camp samedi 18h - dimanche 10h", "", "", "", "", true},
		{"Salle 3 - 14h demain", "Salle 3", "2026-12-30", "14:00", "", "", false},
		// Un 29 février, et une date qui n'existe pas.
		{"Anniversaire Jules 29 février", "Anniversaire Jules", "2028-02-29", "", "", "", true},
		{"Anniversaire Jules le 29 février chaque année", "Anniversaire Jules", "", "", "", "tous:12m:2028-02-29", false},
		{"Fête 31/11 chaque année", "Fête 31/11 chaque année", "", "", "", "", false},
		{"Fête 31/11 chaque année", "Fête 31/11 chaque année", "", "", "", "", true},
		{"Impôts 29 février 2027", "Impôts 29 février 2027", "", "", "", "", true},
	}
	for _, c := range cas {
		x := Lire(c.texte, mardi, nil, Options{Agenda: c.agenda})
		if x.Titre != c.titre || x.Date != c.date || x.Heure != c.heure || x.HeureFin != c.fin || x.Regle.String() != c.regle {
			t.Errorf("%q → titre %q, date %q, heure %q-%q, règle %q", c.texte, x.Titre, x.Date, x.Heure, x.HeureFin, x.Regle)
		}
	}
}
