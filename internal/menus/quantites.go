// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"familycocon/internal/courses"
)

// Quantités d'une recette adaptées au nombre de personnes : « 200 g de
// farine » pour 4 devient « 300 g de farine » pour 6. Le serveur fait le
// calcul : ce qui part aux courses est déjà adapté.

// personnesMax : nombre de personnes d'une recette ou d'un repas.
const personnesMax = 50

var (
	// Nombre en tête, ou deux (« 2 à 3 gousses », « 2-3 carottes »).
	reQuantite = regexp.MustCompile(`^(` + courses.MotifNombre + `)(?:([ \x{a0}]*(?:à|ou|-|–)[ \x{a0}]*)(` + courses.MotifNombre + `))?`)
	// Unité collée au nombre ou séparée : mot entier seulement (« g » mais
	// pas « gousses »).
	reUnite = regexp.MustCompile(`(?i)^[ \x{a0}]*(kg|grammes?|gr|g|mg|litres?|l|dl|cl|ml)\.?(?:[ \x{a0}]|$)`)
	// La suite de « 2 kg 500 de veau », « 1 kg 200 g ».
	reGrammes = regexp.MustCompile(`(?i)^[ \x{a0}]+(\d{3})(?:[ \x{a0}]*(?:g|ml))?([ \x{a0}]|$)`)
	// Seconde quantité avec son unité (« 200 g à 250 g de farine »).
	reSuite    = regexp.MustCompile(`^([ \x{a0}]*(?:à|ou|-|–)[ \x{a0}]*)(` + courses.MotifNombre + `)`)
	uniteCourt = map[string]string{"gramme": "g", "grammes": "g", "gr": "g", "litre": "l", "litres": "l"}
)

// arrondir : une quantité facile à lire et à acheter. Grammes et
// millilitres : entiers (de 5 en 5 à partir de 100) ; autres unités : deux
// chiffres après la virgule ; ce qui se compte (œufs, oignons) : entier à
// partir de 3, sinon au demi (et le quart).
func arrondir(v float64, unite string) string {
	// Moins d'un gramme (« 0,1 g de safran ») : comme les autres unités.
	if v < 1 && unite != "" {
		unite = "kg"
	}
	switch unite {
	case "g", "ml", "mg":
		if v >= 100 {
			v = math.Round(v/5) * 5
		} else {
			v = math.Round(v)
		}
	case "":
		if v < 0.375 {
			return "1/4"
		}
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
	ligne = strings.ReplaceAll(courses.Milliers(ligne), "\u202f", "\u00a0")
	m := reQuantite.FindStringSubmatch(ligne)
	if m == nil {
		return ligne
	}
	reste := ligne[len(m[0]):]
	unite := ""
	finUnite := 0 // où finit l'unité dans reste
	if u := reUnite.FindStringSubmatchIndex(reste); u != nil {
		unite, finUnite = uniteDe(reste[u[2]:u[3]]), u[3]
	} else if reste != "" && !strings.HasPrefix(reste, " ") && !strings.HasPrefix(reste, "\u00a0") {
		return ligne // « 7up », « 00 » collé à un mot : pas une quantité
	}
	facteur := float64(pour) / float64(de)
	a, ok := courses.Nombre(m[1])
	if !ok {
		return ligne
	}
	// « 1/8 de chou » pour moins de monde : le plus petit écrit est « 1/4 ».
	if unite == "" && a < 0.25 && facteur < 1 {
		return ligne
	}
	// « 2 kg 500 de veau » : deux kilos et demi.
	if s := reGrammes.FindStringSubmatch(reste[finUnite:]); s != nil && m[3] == "" && (unite == "kg" || unite == "l") {
		if g, ok := courses.Nombre(s[1]); ok {
			return arrondir((a+g/1000)*facteur, unite) + reste[:finUnite] + s[2] + reste[finUnite+len(s[0]):]
		}
	}
	out := arrondir(a*facteur, unite)
	if m[3] != "" {
		b, ok := courses.Nombre(m[3])
		if !ok {
			return ligne
		}
		if haut := arrondir(b*facteur, unite); haut != out {
			out += m[2] + haut
		}
	}
	// « 200 g à 250 g » : le second nombre, dans son unité.
	if s := reSuite.FindStringSubmatch(reste[finUnite:]); s != nil && finUnite > 0 && m[3] == "" {
		fin := reste[finUnite+len(s[0]):]
		u := reUnite.FindStringSubmatch(fin)
		if b, ok := courses.Nombre(s[2]); ok && u != nil {
			return out + reste[:finUnite] + s[1] + arrondir(b*facteur, uniteDe(u[1])) + fin
		}
	}
	return out + reste
}

// uniteDe : l'unité en minuscules et en court (« Grammes » : « g »).
func uniteDe(u string) string {
	u = strings.ToLower(u)
	if c := uniteCourt[u]; c != "" {
		return c
	}
	return u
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
