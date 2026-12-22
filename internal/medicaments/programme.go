// SPDX-License-Identifier: GPL-3.0-or-later

package medicaments

import (
	"context"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// retardMax : au-delà, une prise pas cochée n'est plus « à donner ».
const retardMax = 2 * time.Hour

// programme : les médicaments des enfants, pour la page de la baby-sitter.
// Une prise du jour déjà cochée est montrée « déjà donné », et un médicament
// « si besoin » dit sa dernière prise : surtout pas de double dose.
func (m *Module) programme(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.LigneProgramme, error) {
	v, err := m.vue(ctx, c)
	if err != nil {
		return nil, err
	}
	enfant := func(mb *donnees.Membre) bool { return mb != nil && mb.Role != appli.RoleParent }
	joindre := func(l ...string) string {
		var out []string
		for _, s := range l {
			if s != "" {
				out = append(out, s)
			}
		}
		return strings.Join(out, " · ")
	}
	heure := func(j time.Time, h string) time.Time {
		t, err := time.Parse("15:04", h)
		if err != nil {
			return j
		}
		return time.Date(j.Year(), j.Month(), j.Day(), t.Hour(), t.Minute(), 0, 0, c.Lieu)
	}
	enClair := func(h string) string { return strings.Replace(h, ":", " h ", 1) } // « 20 h 30 », comme l'agenda
	auj := c.Maintenant()
	var out []appli.LigneProgramme
	for _, p := range v.Prises {
		if quand := heure(auj, p.Heure); enfant(p.Membre) && quand.Before(fin) {
			l := appli.LigneProgramme{Quand: quand, Heure: enClair(p.Heure), Emoji: "💊", Texte: p.Membre.Nom + " : " + joindre(p.Nom, p.Dose), Note: p.Note, Fait: p.Faite}
			if !p.Faite && quand.Before(debut.Add(-retardMax)) {
				// Oubliée, ou donnée sans être cochée : la baby-sitter ne peut pas
				// le savoir.
				l.Note = joindre(l.Note, "⚠️ pas cochée : demandez aux parents avant de donner")
			}
			out = append(out, l)
		}
	}
	for _, x := range v.SiBesoin {
		if enfant(x.Membre) {
			out = append(out, appli.LigneProgramme{Quand: auj, Emoji: "💊", Texte: x.Membre.Nom + ", si besoin : " + joindre(x.Nom, x.Dose), Note: joindre(x.Note, x.Derniere)})
		}
	}
	// Les jours suivants (un lien peut durer un week-end).
	for i := 1; i <= 7; i++ {
		j := time.Date(auj.Year(), auj.Month(), auj.Day()+i, 0, 0, 0, 0, c.Lieu)
		if !j.Before(fin) {
			break
		}
		for _, x := range v.Lignes {
			if !enfant(x.Membre) {
				continue
			}
			for _, h := range prevues(x.Medicament, repetition.CleJour(j)) {
				if quand := heure(j, h); quand.Before(fin) {
					out = append(out, appli.LigneProgramme{Quand: quand, Heure: enClair(h), Emoji: "💊", Texte: x.Membre.Nom + " : " + joindre(x.Nom, x.Dose), Note: x.Note})
				}
			}
		}
	}
	return out, nil
}
