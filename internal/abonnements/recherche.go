// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"context"
	"strconv"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/repetition"
	"familycocon/internal/riche"
	"familycocon/internal/texte"
)

// chercher : recherche globale (nom et notes des abonnements). Comme le
// module : parents seulement, et les abonnements privés d'un autre parent
// ne sont pas lus (ListeAbonnements ne rend que ceux que ce membre voit).
// La liste est courte (quelques dizaines) : le tri se fait ici.
func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	if !c.EstParent() {
		return nil, nil
	}
	l, err := m.abonnements(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		if !texte.Contient(x.Libelle, q) && !texte.Contient(x.Notes, q) && !texte.Contient(riche.Simple(x.Notes), q) {
			continue
		}
		detail := appli.Montant(budget.MontantDu(recurrence(x), repetition.CleJour(c.Maintenant())), c.Famille.Devise) + " · " + budget.NomFrequence(x.Frequence)
		if _, ok := budget.Prochaine(recurrence(x)); !ok {
			detail = "Résilié"
		}
		if x.PersoDe != 0 {
			detail += " · privé"
		}
		out = append(out, appli.Resultat{Emoji: image(x.Emoji, x.Libelle), Titre: x.Libelle, Detail: detail, URL: "/abonnements/" + strconv.FormatInt(x.ID, 10)})
	}
	return out, nil
}
