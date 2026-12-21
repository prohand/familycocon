// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Quantités d'une recette adaptées au nombre de personnes : « 200 g de
// farine » pour 4 devient « 300 g de farine » pour 6. Le serveur fait le
// calcul : ce qui part aux courses est déjà adapté.

// personnesMax : nombre de personnes d'une recette ou d'un repas.
const personnesMax = 50

const motifNombre = `\d+[ \x{a0}]+\d+/\d+|\d+/\d+|\d+(?:[.,]\d+)?[ \x{a0}]?[½¼¾⅓⅔⅛]|[½¼¾⅓⅔⅛]|\d+(?:[.,]\d+)?`

var (
	// Nombre en tête, ou deux (« 2 à 3 gousses », « 2-3 carottes »).
	reQuantite = regexp.MustCompile(`^(` + motifNombre + `)(?:([ \x{a0}]*(?:à|ou|-|–)[ \x{a0}]*)(` + motifNombre + `))?`)
	// Unité collée au nombre ou séparée : mot entier seulement (« g » mais
	// pas « gousses »).
	reUnite    = regexp.MustCompile(`(?i)^[ \x{a0}]*(kg|grammes?|gr|g|mg|litres?|l|dl|cl|ml)\.?(?:[ \x{a0}]|$)`)
	fractions  = map[rune]float64{'½': 0.5, '¼': 0.25, '¾': 0.75, '⅓': 1.0 / 3, '⅔': 2.0 / 3, '⅛': 0.125}
	uniteCourt = map[string]string{"gramme": "g", "grammes": "g", "gr": "g", "litre": "l", "litres": "l"}
)

// nombre : « 1,5 », « 1/2 », « 1 1/2 », « ½ », « 1½ » → valeur.
func nombre(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " "))
	total := 0.0
	if r := []rune(s); len(r) > 0 && fractions[r[len(r)-1]] > 0 {
		total, s = fractions[r[len(r)-1]], strings.TrimSpace(string(r[:len(r)-1]))
		if s == "" {
			return total, true
		}
	}
	for _, mot := range strings.Fields(s) {
		if haut, bas, ok := strings.Cut(mot, "/"); ok {
			h, err1 := strconv.ParseFloat(haut, 64)
			b, err2 := strconv.ParseFloat(bas, 64)
			if err1 != nil || err2 != nil || b == 0 {
				return 0, false
			}
			total += h / b
			continue
		}
		n, err := strconv.ParseFloat(strings.Replace(mot, ",", ".", 1), 64)
		if err != nil {
			return 0, false
		}
		total += n
	}
	return total, total < 1e6
}

// arrondir : une quantité facile à lire et à acheter. Grammes et
// millilitres : entiers (de 5 en 5 à partir de 100) ; autres unités : deux
// chiffres après la virgule ; ce qui se compte (œufs, oignons) : entier à
// partir de 3, sinon au demi.
func arrondir(v float64, unite string) string {
	switch unite {
	case "g", "ml", "mg":
		if v >= 100 {
			v = math.Round(v/5) * 5
		} else {
			v = max(1, math.Round(v))
		}
	case "":
		if v >= 3 {
			v = math.Round(v)
		} else {
			v = max(0.5, math.Round(v*2)/2)
		}
		if v == 0.5 {
			return "1/2"
		}
	default:
		v = max(0.01, math.Round(v*100)/100)
	}
	return strings.Replace(strconv.FormatFloat(v, 'f', -1, 64), ".", ",", 1)
}

// adapterLigne : la ligne d'ingrédient écrite pour « de » personnes, pour
// « pour » personnes. Sans nombre en tête (« Sel ») : inchangée.
func adapterLigne(ligne string, de, pour int64) string {
	if de <= 0 || pour <= 0 || de == pour {
		return ligne
	}
	m := reQuantite.FindStringSubmatch(ligne)
	if m == nil {
		return ligne
	}
	reste := ligne[len(m[0]):]
	unite := ""
	if u := reUnite.FindStringSubmatch(reste); u != nil {
		if unite = strings.ToLower(u[1]); uniteCourt[unite] != "" {
			unite = uniteCourt[unite]
		}
	} else if reste != "" && !strings.HasPrefix(reste, " ") && !strings.HasPrefix(reste, "\u00a0") {
		return ligne // « 7up », « 00 » collé à un mot : pas une quantité
	}
	facteur := float64(pour) / float64(de)
	a, ok := nombre(m[1])
	if !ok {
		return ligne
	}
	out := arrondir(a*facteur, unite)
	if m[3] != "" {
		b, ok := nombre(m[3])
		if !ok {
			return ligne
		}
		if haut := arrondir(b*facteur, unite); haut != out {
			out += m[2] + haut
		}
	}
	return out + reste
}

// adapter : toutes les lignes d'une recette.
func adapter(ingredients string, de, pour int64) string {
	l := lignes(ingredients)
	for i := range l {
		l[i] = adapterLigne(l[i], de, pour)
	}
	return strings.Join(l, "\n")
}

// lirePersonnes : le nombre saisi, entre 1 et personnesMax (0 : vide).
func lirePersonnes(s string) (int64, bool) {
	if s = strings.TrimSpace(s); s == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= 0 && n <= personnesMax
}
