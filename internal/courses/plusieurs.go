// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"context"
	"regexp"
	"strings"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Plusieurs produits d'un coup, tapés ou dictés au micro du clavier :
// « du pain, 1,5 kg de pommes et des œufs ».

const plusieursMax = 200 // produits par saisie (le champ fait 400 caractères)

// reArticle : « du pain » → « pain » (on parle ainsi quand on dicte).
var reArticle = regexp.MustCompile(`(?i)^(?:et )?(?:du |des |de la |de l['’]|un |une )?\s*`)

// reUn : « un kilo de pommes » → « 1 kilo de pommes ».
var reUn = regexp.MustCompile(`(?i)^(?:et )?une? (\S+) `)

// decouper : les produits de la saisie. Un seul s'il n'y a pas de virgule
// (« du pain » : « pain »), ou si c'est le nom d'un produit déjà connu (« Thon, à l'huile »).
func (m *Module) decouper(ctx context.Context, c *appli.Contexte, saisie string) []string {
	l := separer(saisie)
	if len(l) == 0 || l[0] == saisie {
		return []string{saisie}
	}
	nom, _ := Analyser(saisie)
	if _, err := m.a.Q.ProduitConnu(ctx, donnees.ProduitConnuParams{FamilleID: c.Famille.ID, Cle: Cle(nom)}); err == nil {
		return []string{saisie}
	}
	return l
}

// separer coupe aux virgules (pas « 1,5 »), et au dernier « et » s'il y a
// déjà une virgule : « poivre et sel » seul reste un produit.
func separer(saisie string) []string {
	var out []string
	garder := func(s string) {
		s = strings.TrimSpace(s)
		if m := reUn.FindStringSubmatch(s); m != nil && unites[strings.ToLower(m[1])] {
			s = "1 " + m[1] + " " + s[len(m[0]):]
		}
		s = strings.TrimSpace(reArticle.ReplaceAllString(s, ""))
		if s != "" && len(out) < plusieursMax {
			out = append(out, s)
		}
	}
	chiffre := func(i int) bool { return i >= 0 && i < len(saisie) && saisie[i] >= '0' && saisie[i] <= '9' }
	debut := 0
	for i := range len(saisie) {
		if x := saisie[i]; x == ';' || x == ',' && !(chiffre(i-1) && chiffre(i+1)) {
			garder(saisie[debut:i])
			debut = i + 1
		}
	}
	fin := saisie[debut:]
	if debut > 0 {
		if i := strings.LastIndex(fin, " et "); i >= 0 {
			garder(fin[:i])
			fin = fin[i+len(" et "):]
		}
	}
	garder(fin)
	return out
}
