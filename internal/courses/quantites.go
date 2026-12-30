// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Quantités : lire (« 1,5 kg », « 1/2 », « 1 500 g »), additionner et
// comparer. Les poids (g, kg) et les volumes (ml, cl, l) se convertissent.
// Aussi utilisé par les recettes (internal/menus).

// MotifNombre : un nombre écrit à la française (« 1,5 », « 1/2 », « 1 1/2 »,
// « ½ », « 1½ »).
const MotifNombre = `\d+[ \x{a0}]+\d+/\d+|\d+/\d+|\d+(?:[.,]\d+)?[ \x{a0}]?[½¼¾⅓⅔⅛]|[½¼¾⅓⅔⅛]|\d+(?:[.,]\d+)?`

var (
	fractions  = map[rune]float64{'½': 0.5, '¼': 0.25, '¾': 0.75, '⅓': 1.0 / 3, '⅔': 2.0 / 3, '⅛': 0.125}
	reMilliers = regexp.MustCompile(`(?i)^\s*(\d{1,3}(?:[ \x{a0}\x{202f}]\d{3})+)([.,]\d+)?[ \x{a0}\x{202f}]?(?:kg|gr?|mg|[dc]?l|ml|grammes?|litres?)\b`)
	// Unité collée au nombre, avant un nom : « 500g de farine ».
	reCollee = regexp.MustCompile(`(?i)^\s*(` + MotifNombre + `)(kg|gr|g|mg|cl|dl|ml|l)([ \x{a0}]+\S)`)
	// Deux nombres (« 2 à 3 oignons », « 200 g à 250 g de farine », « 2-3 kg ») :
	// le premier et son unité, puis le second.
	reFourchette = regexp.MustCompile(`(?i)^\s*(?:` + MotifNombre + `)(?:[ \x{a0}]*(kg|gr?|mg|[dc]?l|ml|grammes?|kilos?|litres?))?[ \x{a0}]*(?:à|ou|-|–)[ \x{a0}]*(` + MotifNombre + `)([ \x{a0}]*(?:kg|gr?|mg|[dc]?l|ml|grammes?|kilos?|litres?))?([ \x{a0}]+\S)`)
	// « 2 kg 500 de veau », « 1 l 500 », « 1 kg 200 g ».
	reReste  = regexp.MustCompile(`(?i)^\s*(\d+)[ \x{a0}]*(kg|kilos?|l|litres?)[ \x{a0}]+(\d{3})(?:[ \x{a0}]*(?:g|ml))?([ \x{a0}]+[^\s%])`)
	reMesure = regexp.MustCompile(`^(` + MotifNombre + `)[ \x{a0}]*([^\s\d]*)$`)
)

// Milliers : « 1 500 g de farine » → « 1500 g de farine » (espace normale,
// insécable ou fine). Seulement devant un poids ou un volume.
func Milliers(s string) string {
	m := reMilliers.FindStringSubmatchIndex(s)
	if m == nil {
		return s
	}
	return strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(s[:m[3]]) + s[m[3]:]
}

// unSeulNombre : une quantité écrite en deux nombres, en un seul. « 2 à 3
// oignons » : « 3 oignons » (assez pour la recette) ; « 2 kg 500 de veau » :
// « 2,5 kg de veau ».
func unSeulNombre(s string) string {
	if m := reFourchette.FindStringSubmatch(s); m != nil {
		unite := m[3]
		if unite == "" && m[1] != "" {
			unite = " " + m[1] // « 200 g à 250 de farine »
		}
		return m[2] + unite + m[4] + s[len(m[0]):]
	}
	if m := reReste.FindStringSubmatch(s); m != nil {
		return strings.TrimRight(m[1]+","+strings.TrimRight(m[3], "0"), ",") + " " + m[2] + m[4] + s[len(m[0]):]
	}
	return s
}

// Nombre : la valeur d'un nombre (voir MotifNombre).
func Nombre(s string) (float64, bool) {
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

// mesures : ce qui se convertit, en grammes (poids) ou en millilitres.
var mesures = map[string]struct {
	genre string
	vaut  float64
}{
	"mg": {"g", 0.001}, "g": {"g", 1}, "gr": {"g", 1}, "gramme": {"g", 1}, "kg": {"g", 1000}, "kilo": {"g", 1000},
	"ml": {"ml", 1}, "cl": {"ml", 10}, "dl": {"ml", 100}, "l": {"ml", 1000}, "litre": {"ml", 1000},
}

// mesure : « 1,5 kg » → 1500, genre « g » ; « 2 boîtes » → 2, genre « boite » ;
// « 3 » → 3, genre « ».
type mesure struct {
	valeur, vaut float64
	genre, unite string // unite : comme elle est écrite
}

func lireMesure(s string) (mesure, bool) {
	m := reMesure.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return mesure{}, false
	}
	n, ok := Nombre(m[1])
	x := mesure{valeur: n, vaut: 1, genre: Cle(m[2]), unite: m[2]}
	if y, connu := mesures[x.genre]; connu {
		x.genre, x.vaut, x.valeur = y.genre, y.vaut, n*y.vaut
	}
	return x, ok
}

// ecrire : la quantité, dans l'unité donnée (« 2,25 kg »).
func ecrire(valeur, vaut float64, unite string) string {
	n := math.Round(valeur/vaut*1000) / 1000
	if unite == "" {
		n = math.Round(n*100) / 100 // trois fois « 1/3 » : « 1 »
	}
	if i := len(unite) - 1; n < 2 && i > 0 && unites[strings.ToLower(unite)] && unites[strings.ToLower(unite[:i])] && strings.ContainsAny(unite[i:], "sx") {
		unite = unite[:i] // « 1 boîte », « 1 rouleau »
	} else if n >= 2 && !strings.HasSuffix(unite, "s") { // « 2 boîtes », « 2 rouleaux »
		for _, fin := range []string{"s", "x"} {
			if unites[strings.ToLower(unite)+fin] {
				unite += fin
				break
			}
		}
	}
	return strings.TrimSpace(strings.Replace(strconv.FormatFloat(n, 'f', -1, 64), ".", ",", 1) + " " + unite)
}

// combiner : a et b dans une seule quantité de valeur donnée. Unités
// différentes : en kilos ou en litres dès qu'il y en a un, sinon la plus petite.
func combiner(a, b mesure, valeur float64) string {
	if a.vaut == b.vaut {
		return ecrire(valeur, a.vaut, a.unite)
	}
	if a.vaut > b.vaut {
		a, b = b, a
	}
	if valeur >= 1000 {
		return ecrire(valeur, 1000, map[string]string{"g": "kg", "ml": "l"}[a.genre])
	}
	return ecrire(valeur, a.vaut, a.unite)
}

// Difference : ce qu'il manque pour passer d'une quantité à l'autre
// (« 2 » → « 3 » : « 1 » ; « 1 kg » → « 1,5 kg » : « 0,5 kg » ; « 500 g » →
// « 250 g » : « »). ok faux si elles ne se comparent pas (« 2 » et « 1 kg »).
func Difference(avant, apres string) (string, bool) {
	a, okA := lireMesure(avant)
	b, okB := lireMesure(apres)
	if !okA || !okB || a.genre != b.genre {
		return "", false
	}
	d := b.valeur - a.valeur
	if d < 1e-6 {
		return "", true
	}
	return combiner(a, b, d), true
}

// Additionner : la quantité d'un produit ajouté une seconde fois.
// « 2 » + « 3 » = « 5 », « 500 g » + « 1 kg » = « 1,5 kg » ; ce qui ne
// s'additionne pas est mis bout à bout (« 2 + 1 kg »). Trop long : « + … » le
// dit, rien ne disparaît en silence.
func Additionner(avant, ajout string) string {
	switch {
	case ajout == "":
		return avant
	case avant == "":
		return ajout
	}
	const entre, suite = " + ", "…"
	var parts []string
	for _, y := range strings.Split(avant+entre+ajout, entre) {
		b, okB := lireMesure(y)
		i := slices.IndexFunc(parts, func(x string) bool {
			a, okA := lireMesure(x)
			return okA && okB && a.genre == b.genre
		})
		if i < 0 {
			parts = append(parts, y)
			continue
		}
		a, _ := lireMesure(parts[i])
		parts[i] = combiner(a, b, a.valeur+b.valeur)
	}
	if somme := strings.Join(parts, entre); utf8.RuneCountInString(somme) <= quantiteMax {
		return somme
	}
	place := quantiteMax - utf8.RuneCountInString(entre+suite)
	for len(parts) > 1 && (parts[len(parts)-1] == suite || utf8.RuneCountInString(strings.Join(parts, entre)) > place) {
		parts = parts[:len(parts)-1]
	}
	r := []rune(strings.Join(parts, entre))
	return strings.TrimSpace(string(r[:min(len(r), place)])) + entre + suite
}
