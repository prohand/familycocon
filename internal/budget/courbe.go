// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"errors"
	"fmt"
	"html/template"
	"regexp"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
)

// Courbe des dépenses du mois, dessinée en SVG par le serveur (pas de
// bibliothèque de graphiques côté navigateur) : dépenses cumulées jour après
// jour, ce mois-ci (trait plein) et le mois précédent (pointillés).
// Les couleurs viennent de la feuille de style (classes) : le mode sombre
// marche tout seul.

const (
	largeur = 600
	hauteur = 220
	margeG  = 8
	margeD  = 8
	margeH  = 16
	margeB  = 26
)

// Courbe : cumuls par jour (index 0 = le 1er du mois), en centimes.
type Courbe struct {
	Actuel    []int64 // jusqu'à aujourd'hui seulement
	Precedent []int64 // mois entier
	Jours     int     // nombre de jours du mois affiché
	Devise    string
}

// SVG dessine la courbe.
func (c Courbe) SVG() template.HTML {
	maxi := int64(1)
	for _, l := range [][]int64{c.Actuel, c.Precedent} {
		for _, v := range l {
			maxi = max(maxi, v)
		}
	}
	maxi = arrondiHaut(maxi)
	x := func(i, n int) float64 {
		if n <= 1 {
			return margeG
		}
		return margeG + float64(i)*float64(largeur-margeG-margeD)/float64(n-1)
	}
	y := func(v int64) float64 {
		return margeH + float64(hauteur-margeH-margeB)*(1-float64(v)/float64(maxi))
	}
	points := func(l []int64, n int) string {
		var b strings.Builder
		for i, v := range l {
			fmt.Fprintf(&b, "%.1f,%.1f ", x(i, n), y(v))
		}
		return strings.TrimSpace(b.String())
	}
	var s strings.Builder
	fmt.Fprintf(&s, `<svg class="courbe" viewBox="0 0 %d %d" role="img" aria-label="Dépenses cumulées du mois">`, largeur, hauteur)
	// Lignes de repère : 0, moitié, maximum.
	for _, f := range []int64{0, maxi / 2, maxi} {
		fmt.Fprintf(&s, `<line class="repere" x1="%d" y1="%.1f" x2="%d" y2="%.1f"/>`, margeG, y(f), largeur-margeD, y(f))
		if f > 0 {
			fmt.Fprintf(&s, `<text class="etiquette-axe" x="%d" y="%.1f">%s</text>`, margeG+2, y(f)-4, template.HTMLEscapeString(court(f, c.Devise)))
		}
	}
	// Jours repères : 1, 15, dernier.
	for _, j := range []int{1, 15, c.Jours} {
		fmt.Fprintf(&s, `<text class="etiquette-axe" x="%.1f" y="%d" text-anchor="middle">%d</text>`, max(min(x(j-1, c.Jours), largeur-14), 14), hauteur-6, j)
	}
	// Mois précédent : même échelle de jours que le mois affiché (le 15 sous
	// le 15) ; ses jours en trop (un 31 sous un mois de 30) ne sont pas tracés.
	if prec := c.Precedent[:min(len(c.Precedent), c.Jours)]; len(prec) > 1 {
		fmt.Fprintf(&s, `<polyline class="precedent" points="%s"/>`, points(prec, c.Jours))
	}
	if len(c.Actuel) > 0 {
		pts := points(c.Actuel, c.Jours)
		// Surface sous la courbe.
		fmt.Fprintf(&s, `<polygon class="surface" points="%.1f,%.1f %s %.1f,%.1f"/>`, x(0, c.Jours), y(0), pts, x(len(c.Actuel)-1, c.Jours), y(0))
		fmt.Fprintf(&s, `<polyline class="actuel" points="%s"/>`, pts)
		dernier := len(c.Actuel) - 1
		fmt.Fprintf(&s, `<circle class="point" cx="%.1f" cy="%.1f" r="6"/>`, x(dernier, c.Jours), y(c.Actuel[dernier]))
	}
	s.WriteString(`</svg>`)
	return template.HTML(s.String()) // #nosec G203 -- construit ici, textes échappés
}

// arrondiHaut : 1 234,00 € → 1 500 € (pour une échelle lisible).
func arrondiHaut(v int64) int64 {
	pas := int64(1000) // 10 €
	for pas*10 < v {
		pas *= 10
	}
	for _, m := range []int64{1, 2, 5, 10} {
		if pas*m >= v {
			return pas * m
		}
	}
	return v
}

// court : « 1,5 k€ », « 300 € ».
func court(centimes int64, devise string) string {
	// Le symbole de la devise : celui d'appli.Montant (« 0,00 € » sans le « 0,00 »).
	sym := strings.TrimSpace(strings.TrimPrefix(appli.Montant(0, devise), "0,00"))
	e := centimes / 100
	if e >= 1000 {
		k := strconv.FormatFloat(float64(e)/1000, 'f', 1, 64)
		return strings.Replace(strings.TrimSuffix(k, ".0"), ".", ",", 1) + " k" + sym
	}
	return strconv.FormatInt(e, 10) + " " + sym
}

// LireMontant lit un montant saisi : « 12 », « 12,5 », « 1 234,56 € »,
// « 12.50 » → centimes. Strictement positif, au plus 10 millions.
func LireMontant(s string) (int64, error) {
	c, err := LireMontantOuZero(s)
	if err != nil || c == 0 {
		return 0, errMontant
	}
	return c, nil
}

var (
	reDeviseMilieu = regexp.MustCompile(`^([\d ]*\d) ?[€$£] ?(\d{2})$`)
	reMilliers     = regexp.MustCompile(`^\d{1,3}(?: \d{3})+(?: ?[.,] ?\d{0,2})?$|^\d+ ?[.,] ?\d{0,2}$`)
)

// LireMontantOuZero : comme LireMontant, mais « 0 » est accepté (il veut dire
// « aucun » : pas de budget pour un projet, intervention gratuite).
func LireMontantOuZero(s string) (int64, error) {
	s = strings.Join(strings.Fields(s), " ") // aussi les espaces insécables
	// « 12€50 », « 12 € 50 » : douze euros cinquante, pas mille deux cent cinquante.
	s = reDeviseMilieu.ReplaceAllString(s, "$1,$2")
	s = strings.TrimSpace(strings.Trim(s, "€$£ "))
	// Des espaces : seulement entre les milliers (« 1 234,56 »), sinon « 12 50 »
	// ferait 1 250.
	if strings.Contains(s, " ") && !reMilliers.MatchString(s) {
		return 0, errMontant
	}
	s = strings.ReplaceAll(s, " ", "")
	s = strings.Replace(s, ",", ".", 1)
	if s == "" || strings.Count(s, ".") > 1 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, errMontant
	}
	entier, dec, _ := strings.Cut(s, ".")
	if len(dec) > 2 || entier == "" && dec == "" {
		return 0, errMontant
	}
	// Chiffres seulement (« 12.-5 » refusé).
	for _, c := range entier + dec {
		if c < '0' || c > '9' {
			return 0, errMontant
		}
	}
	for len(dec) < 2 {
		dec += "0"
	}
	if entier == "" {
		entier = "0"
	}
	e, err1 := strconv.ParseInt(entier, 10, 64)
	d, err2 := strconv.ParseInt(dec, 10, 64)
	if err1 != nil || err2 != nil || e > 10_000_000 {
		return 0, errMontant
	}
	return e*100 + d, nil
}

// MontantSaisie : 1234 centimes → « 12,34 » (pour un champ de formulaire).
func MontantSaisie(n int64) string {
	return fmt.Sprintf("%d,%02d", n/100, n%100)
}

// LireJour : une date « AAAA-MM-JJ » saisie, entre 1900 et dans 50 ans (une
// date absurde, « 9999-06-01 », fausserait les tris et les rappels).
func LireJour(v string, aujourdhui time.Time) (string, bool) {
	j, err := time.Parse("2006-01-02", v)
	if err != nil || j.Year() < 1900 || j.Year() > aujourdhui.Year()+50 {
		return "", false
	}
	return v, true
}

var errMontant = errors.New("Montant invalide (ex. : 12,50).")
