// SPDX-License-Identifier: GPL-3.0-or-later

package compteurs

import (
	"math"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/donnees"
)

// Calculs : la consommation entre deux relevés, et l'alerte quand elle
// grimpe. Rien ici ne lit la base.

const (
	formatJour = "2006-01-02"
	// seuilAlerte : consommation 1,5 fois plus forte que d'habitude.
	seuilAlerte = 1.5
	// periodesReference : à défaut de l'an dernier, comparé aux dernières
	// périodes (il en faut au moins deux).
	periodesReference = 3
	periodesMin       = 2
)

// periode : ce qui a été consommé entre deux relevés qui se suivent.
type periode struct {
	Du, Au  time.Time
	Jours   int
	Volume  float64 // en unités du compteur
	ParJour float64
}

// jourDe : une date sans fuseau (un changement d'heure ne décale rien).
func jourDe(s string) time.Time {
	t, _ := time.Parse(formatJour, s)
	return t
}

// periodes : entre les relevés (rangés par jour). Le premier relevé d'un
// compteur neuf n'a pas de période : le chiffre est reparti de zéro.
func periodes(l []donnees.CompteurReleve) []periode {
	var out []periode
	for i := 1; i < len(l); i++ {
		if l[i].Neuf == 1 {
			continue
		}
		p := periode{Du: jourDe(l[i-1].Jour), Au: jourDe(l[i].Jour), Volume: float64(l[i].Valeur-l[i-1].Valeur) / 1000}
		if p.Jours = int(p.Au.Sub(p.Du).Hours() / 24); p.Jours < 1 {
			continue
		}
		p.ParJour = p.Volume / float64(p.Jours)
		out = append(out, p)
	}
	return out
}

// anDernier : la consommation par jour aux mêmes dates, un an avant (faux si
// les relevés ne couvrent pas toute la période).
func anDernier(l []periode, p periode) (float64, bool) {
	du, au := p.Du.AddDate(-1, 0, 0), p.Au.AddDate(-1, 0, 0)
	volume, jours := 0.0, 0.0
	for _, x := range l {
		debut, fin := x.Du, x.Au
		if debut.Before(du) {
			debut = du
		}
		if fin.After(au) {
			fin = au
		}
		if n := fin.Sub(debut).Hours() / 24; n > 0 {
			volume, jours = volume+n*x.ParJour, jours+n
		}
	}
	if jours < 1 || jours < au.Sub(du).Hours()/24 {
		return 0, false
	}
	return volume / jours, true
}

// habitude : la consommation par jour à laquelle comparer la dernière
// période. L'an dernier à la même saison si c'est connu (le chauffage monte
// chaque hiver), sinon la moyenne des périodes d'avant.
func habitude(l []periode) (ref float64, anPasse, ok bool) {
	if len(l) == 0 {
		return 0, false, false
	}
	derniere := l[len(l)-1]
	if ref, ok = anDernier(l, derniere); ok {
		return ref, true, true
	}
	avant := l[:len(l)-1]
	avant = avant[max(0, len(avant)-periodesReference):]
	if len(avant) < periodesMin {
		return 0, false, false
	}
	volume, jours := 0.0, 0
	for _, p := range avant {
		volume, jours = volume+p.Volume, jours+p.Jours
	}
	return volume / float64(jours), false, true
}

// hausse : de combien (en %) la dernière période dépasse l'habitude ;
// 0 si elle ne dépasse pas le seuil d'alerte.
func hausse(l []periode) (pourcent int, anPasse bool) {
	ref, anPasse, ok := habitude(l)
	if !ok || ref <= 0 {
		return 0, false
	}
	if d := l[len(l)-1].ParJour; d >= ref*seuilAlerte {
		return int(math.Round((d/ref - 1) * 100)), anPasse
	}
	return 0, false
}

// lireValeur : « 1 234,567 » → 1234567 (millièmes).
func lireValeur(s string) (int64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(strings.TrimSpace(s))
	s = strings.Replace(s, ",", ".", 1)
	entier, dec, _ := strings.Cut(s, ".")
	if entier == "" || len(entier) > 10 || len(dec) > 3 {
		return 0, false
	}
	for _, x := range entier + dec {
		if x < '0' || x > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(entier+(dec + "000")[:3], 10, 64)
	return n, err == nil
}

// Prix d'une unité, en dix-millièmes (un kWh coûte 0,2016 €).
const prixMax = 1000 * 10000

// lirePrix : « 0,2016 » → 2016 (vide : 0, pas indiqué).
func lirePrix(s string) (int64, bool) {
	s = strings.Replace(strings.TrimSpace(s), ",", ".", 1)
	if s == "" {
		return 0, true
	}
	entier, dec, _ := strings.Cut(s, ".")
	if entier == "" || len(entier) > 4 || len(dec) > 4 || strings.Trim(entier+dec, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(entier+(dec + "0000")[:4], 10, 64)
	return n, err == nil && n <= prixMax
}

// ecrirePrix : 2016 → « 0,2016 » ; 45000 → « 4,5 » ; 0 → « ».
func ecrirePrix(v int64) string {
	if v == 0 {
		return ""
	}
	s := strconv.FormatInt(v/10000, 10)
	if d := v % 10000; d != 0 {
		s += "," + strings.TrimRight(strconv.FormatInt(10000+d, 10)[1:], "0")
	}
	return s
}

// cout : ce volume, en centimes.
func cout(volume float64, prix int64) int64 { return int64(math.Round(volume * float64(prix) / 100)) }

// ecrireValeur : 1234567 → « 1234,567 » ; 1234000 → « 1234 ».
func ecrireValeur(v int64) string {
	s := strconv.FormatInt(v/1000, 10)
	if d := v % 1000; d != 0 {
		s += "," + strings.TrimRight(strconv.FormatInt(1000+d, 10)[1:], "0")
	}
	return s
}

// ecrireVolume : assez de chiffres pour être utile, pas plus
// (« 0,42 », « 12,5 », « 340 »).
func ecrireVolume(v float64) string {
	dec := 0
	switch {
	case v < 10:
		dec = 2
	case v < 100:
		dec = 1
	}
	s := strconv.FormatFloat(v, 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.Replace(s, ".", ",", 1)
}
