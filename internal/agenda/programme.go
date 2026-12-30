// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"context"
	"slices"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// programme : les événements pour la page de la baby-sitter. Seulement ceux
// d'un enfant ou de toute la famille : le dentiste d'un parent ne la regarde
// pas. Les agendas externes (celui du travail…) n'y sont jamais.
func (m *Module) programme(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.LigneProgramme, error) {
	occ, err := m.Occurrences(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	var out []appli.LigneProgramme
	for _, o := range sansPartis(occ) {
		pourEnfant := len(o.Membres) == 0 || slices.ContainsFunc(o.Membres, func(mb *donnees.Membre) bool { return mb.Role != appli.RoleParent })
		if o.Evt.AbonnementID.Valid || !pourEnfant {
			continue
		}
		l := appli.LigneProgramme{Quand: o.Debut, Emoji: "🗓️", Texte: o.Evt.Titre, Note: o.Evt.Lieu}
		if o.Debut.Before(debut) {
			l.Quand = debut // déjà commencé
		}
		if o.Evt.Journee == 0 && !o.Debut.Before(minuit(debut)) { // commencé un autre jour : sans heure
			l.Heure = heureLongue(o.Debut)
		}
		var noms []string
		for _, mb := range o.Membres {
			noms = append(noms, mb.Nom)
		}
		if len(noms) > 0 {
			l.Texte += " (" + strings.Join(noms, ", ") + ")"
		}
		if o.Conducteur != nil {
			l.Note = strings.TrimPrefix(l.Note+" · 🚗 "+o.Conducteur.Nom+" emmène", " · ")
		}
		out = append(out, l)
	}
	return out, nil
}
