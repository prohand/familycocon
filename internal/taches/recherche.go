// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"strconv"
	"strings"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// detailMax : longueur montrée d'un commentaire trouvé.
const detailMax = 80

// extrait : le début du texte, sur une ligne.
func extrait(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}

// chercher : recherche globale (tâches en cours : titre, description,
// sous-tâches et commentaires).
func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherTaches(ctx, donnees.ChercherTachesParams{FamilleID: c.Famille.ID, Motif: q, MembreID: moi(c), Parent: estParent(c), Depuis: debutDuJour(c)})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, t := range l {
		x := appli.Resultat{Emoji: t.Emoji, Titre: t.Titre, URL: "/taches"}
		// Trouvée dans une sous-tâche ou un commentaire : dire lequel, sinon
		// on ne voit pas pourquoi elle est là.
		switch {
		case t.DansTache == 1:
		case t.Etape != "":
			x.Detail = "☑️ " + t.Etape
		case t.Commentaire != "":
			x.Detail, x.URL = "💬 "+extrait(t.Commentaire, detailMax), "/taches/"+strconv.FormatInt(t.ID, 10)+"/commentaires"
		}
		out = append(out, x)
	}
	return out, nil
}
