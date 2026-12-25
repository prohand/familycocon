// SPDX-License-Identifier: GPL-3.0-or-later

package poubelles

import (
	"time"

	"familycocon/internal/agenda"
	"familycocon/internal/donnees"
)

// Le calcul des jours de collecte. Tout est fait à midi UTC : jamais de
// surprise avec le changement d'heure.

// Rythmes possibles.
const (
	semaine   = "semaine"   // toutes les semaines
	paire     = "paire"     // semaines de numéro pair
	impaire   = "impaire"   // semaines de numéro impair
	quinzaine = "quinzaine" // une semaine sur deux depuis une date
)

var rythmes = []struct{ Cle, Nom string }{
	{semaine, "toutes les semaines"}, {paire, "semaines paires"}, {impaire, "semaines impaires"}, {quinzaine, "une semaine sur deux, depuis une date"},
	{"mois1", "le 1er du mois"}, {"mois2", "le 2e du mois"}, {"mois3", "le 3e du mois"}, {"mois4", "le 4e du mois"}, {"mois5", "le dernier du mois"},
}

// Que se passe-t-il un jour férié ?
var choixFeries = []struct{ Cle, Nom string }{
	{"", "collecte comme d'habitude"}, {"lendemain", "collecte le lendemain"},
	{"semaine", "décalée d'un jour, et les jours suivants de la semaine aussi"}, {"annulee", "pas de collecte"},
}

const formatJour = "2006-01-02"

func cle(j time.Time) string { return j.Format(formatJour) }

// midi : le même jour, à midi UTC.
func midi(j time.Time) time.Time {
	return time.Date(j.Year(), j.Month(), j.Day(), 12, 0, 0, 0, time.UTC)
}

// numero : 1 lundi … 7 dimanche.
func numero(j time.Time) int64 { return int64((int(j.Weekday())+6)%7) + 1 }

func lundi(j time.Time) time.Time { return j.AddDate(0, 0, 1-int(numero(j))) }

// normale : ce jour est-il celui de la collecte, sans regarder les fériés ?
func normale(p donnees.Poubelle, j time.Time) bool {
	if numero(j) != p.Jour {
		return false
	}
	_, s := j.ISOWeek()
	switch p.Rythme {
	case semaine:
		return true
	case paire:
		return s%2 == 0
	case impaire:
		return s%2 == 1
	case quinzaine:
		d, err := time.Parse(formatJour, p.Depuis)
		if err != nil {
			return false
		}
		return int(lundi(j).Sub(lundi(midi(d))).Hours()/24)%14 == 0
	case "mois5":
		return j.AddDate(0, 0, 7).Month() != j.Month()
	case "mois1", "mois2", "mois3", "mois4":
		return (j.Day()-1)/7+1 == int(p.Rythme[4]-'0')
	}
	return false
}

// decalee : le vrai jour, une fois les fériés comptés (ok = faux : annulée).
func decalee(p donnees.Poubelle, j time.Time, feries string) (time.Time, bool) {
	switch p.Ferie {
	case "lendemain":
		for agenda.Ferie(j, feries) != "" {
			j = j.AddDate(0, 0, 1)
		}
	case "semaine":
		for d := lundi(j); !d.After(j); d = d.AddDate(0, 0, 1) {
			if agenda.Ferie(d, feries) != "" {
				// Jamais sur un autre férié (25 et 26 décembre en Alsace-Moselle).
				for j = j.AddDate(0, 0, 1); agenda.Ferie(j, feries) != ""; {
					j = j.AddDate(0, 0, 1)
				}
				return j, true
			}
		}
	case "annulee":
		return j, agenda.Ferie(j, feries) == ""
	}
	return j, true
}

// collectes : les jours de collecte de ce bac, de du (compris) à au (exclu).
func collectes(p donnees.Poubelle, du, au time.Time, feries string) []string {
	du, au = midi(du), midi(au)
	var out []string
	// Trois jours plus tôt : une collecte décalée peut tomber dans la période.
	for j := du.AddDate(0, 0, -3); j.Before(au); j = j.AddDate(0, 0, 1) {
		if !normale(p, j) {
			continue
		}
		if d, ok := decalee(p, j, feries); ok && !d.Before(du) && d.Before(au) {
			out = append(out, cle(d))
		}
	}
	return out
}
