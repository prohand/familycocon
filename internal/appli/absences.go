// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"time"

	"familycocon/internal/donnees"
)

// Absences : « Paul en déplacement du 12 au 15 ». Écrites dans l'agenda
// (internal/agenda/absences.go), lues aussi par les tâches : pendant ce
// temps, le tour de rôle passe au suivant. C'est ici pour que les deux
// modules s'en servent sans se connaître.

// Absences : celles d'une famille, pas encore finies.
type Absences []donnees.Absence

// Absent : ce membre est-il absent ce jour-là (2026-12-24) ?
func (l Absences) Absent(membre int64, jour string) bool {
	for _, x := range l {
		if x.MembreID == membre && x.Du <= jour && jour <= x.Au {
			return true
		}
	}
	return false
}

// Du : les absences de ce jour, une par membre.
func (l Absences) Du(jour string) []donnees.Absence {
	var out []donnees.Absence
	vus := map[int64]bool{}
	for _, x := range l {
		if x.Du <= jour && jour <= x.Au && !vus[x.MembreID] {
			vus[x.MembreID] = true
			out = append(out, x)
		}
	}
	return out
}

// AbsencesDepuis : les absences qui ne sont pas finies ce jour-là, semaines
// de garde chez l'autre parent comprises (ID 0, voir garde.go).
func (a *App) AbsencesDepuis(ctx context.Context, famille int64, jour string) (Absences, error) {
	l, err := a.Q.AbsencesDepuis(ctx, donnees.AbsencesDepuisParams{FamilleID: famille, Depuis: jour})
	if err != nil {
		return nil, err
	}
	gardes, err := a.Gardes(ctx, famille)
	if err != nil {
		return nil, err
	}
	for _, g := range gardes {
		l = append(l, g.absences(jour)...)
	}
	return l, nil
}

// CongesFunc : les jours sans école de [debut, fin[ (jour → « Noël »,
// « Vacances de Noël »).
type CongesFunc func(ctx context.Context, c *Contexte, debut, fin time.Time) (map[string]string, error)

// AjouterConges : l'agenda fournit les vacances et les jours fériés.
func (a *App) AjouterConges(f CongesFunc) { a.conges = f }

// Conges : les jours sans école (vide si personne ne les fournit).
func (a *App) Conges(ctx context.Context, c *Contexte, debut, fin time.Time) (map[string]string, error) {
	if a.conges == nil {
		return nil, nil
	}
	return a.conges(ctx, c, debut, fin)
}
