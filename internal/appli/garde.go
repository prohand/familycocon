// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"time"

	"familycocon/internal/donnees"
)

// Garde alternée : un enfant est une semaine sur deux à la maison. Les
// semaines chez l'autre parent sont calculées, jamais écrites en base, et
// rendues avec les absences (ID 0) : agenda, tâches à tour de rôle, menus et
// sac suivent sans rien savoir de la garde.
//
// Le jour du changement compte comme un jour à la maison, à l'aller comme au
// retour : l'enfant y est le matin ou le soir.

// joursGarde : jusqu'où les semaines sont calculées (l'agenda et les tâches
// ne regardent pas plus loin).
const joursGarde = 400

// Garde : la garde d'un membre et ses semaines échangées.
type Garde struct {
	donnees.Garde
	echanges map[string]bool
}

// SemaineGarde : une semaine, du jour du changement au suivant.
type SemaineGarde struct {
	Debut    time.Time
	Ici      bool
	Echangee bool
}

func cleDate(t time.Time) string { return t.Format("2006-01-02") }

// Gardes : les gardes alternées de la famille (membres actifs).
func (a *App) Gardes(ctx context.Context, famille int64) ([]Garde, error) {
	l, err := a.Q.GardesFamille(ctx, famille)
	if err != nil || len(l) == 0 {
		return nil, err // presque toujours : une seule petite lecture
	}
	echanges, err := a.Q.EchangesFamille(ctx, famille)
	if err != nil {
		return nil, err
	}
	out := make([]Garde, len(l))
	for i, g := range l {
		out[i] = Garde{Garde: g, echanges: map[string]bool{}}
		for _, e := range echanges {
			if e.MembreID == g.MembreID {
				out[i].echanges[e.Semaine] = true
			}
		}
	}
	return out, nil
}

// Ou : « chez Papa », « chez l'autre parent ».
func (g Garde) Ou() string {
	if g.Chez == "" {
		return "chez l'autre parent"
	}
	return "chez " + g.Chez
}

// Semaines : n semaines, à partir de celle qui contient jour.
func (g Garde) Semaines(jour string, n int) []SemaineGarde {
	debut, err1 := time.Parse("2006-01-02", g.Debut)
	j, err2 := time.Parse("2006-01-02", jour)
	if err1 != nil || err2 != nil {
		return nil
	}
	jours := int(j.Sub(debut).Hours() / 24) // sans fuseau : des jours entiers
	k := jours / 7
	if jours%7 < 0 {
		k--
	}
	out := make([]SemaineGarde, n)
	for i := range out {
		s := SemaineGarde{Debut: debut.AddDate(0, 0, 7*(k+i))}
		s.Echangee = g.echanges[cleDate(s.Debut)]
		s.Ici = ((k+i)%2 == 0) != s.Echangee
		out[i] = s
	}
	return out
}

// absences : les séjours chez l'autre parent pas encore finis ce jour-là.
// Deux semaines de suite (échange) ne font qu'un séjour.
func (g Garde) absences(jour string) []donnees.Absence {
	// Une semaine de plus avant : jour peut être un jour de changement.
	j, err := time.Parse("2006-01-02", max(jour, g.Depuis))
	if err != nil {
		return nil
	}
	motif := g.Ou()
	var out []donnees.Absence
	suite := false // la semaine d'avant était déjà chez l'autre
	for _, s := range g.Semaines(cleDate(j.AddDate(0, 0, -7)), joursGarde/7+2) {
		if s.Ici {
			suite = false
			continue
		}
		fin := cleDate(s.Debut.AddDate(0, 0, 6)) // la veille du changement
		if suite {
			out[len(out)-1].Au = fin
			continue
		}
		suite = true
		out = append(out, donnees.Absence{FamilleID: g.FamilleID, MembreID: g.MembreID, Du: max(cleDate(s.Debut.AddDate(0, 0, 1)), g.Depuis), Au: fin, Motif: motif})
	}
	for len(out) > 0 && out[0].Au < max(jour, g.Depuis) {
		out = out[1:]
	}
	return out
}

// ChezAutre : ce membre dort-il chez l'autre parent ce jour-là ?
func (l Absences) ChezAutre(membre int64, jour string) bool {
	for _, x := range l {
		if x.ID == 0 && x.MembreID == membre && x.Du <= jour && jour <= x.Au {
			return true
		}
	}
	return false
}
