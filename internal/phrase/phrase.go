// SPDX-License-Identifier: GPL-3.0-or-later

// Package phrase : lit un texte écrit d'un trait (« Poubelles demain 18h
// Léa », « Dentiste mardi 14h-15h ») pour les ajouts rapides des tâches et de
// l'agenda.
package phrase

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
	"familycocon/internal/texte"
)

// Ce qui est compris :
//   - un jour : aujourd'hui, ce soir, demain, après-demain, lundi, ce
//     week-end, 24/12, le 24, le 24 décembre, mardi 29 décembre, dans 3
//     jours, et le moment : demain matin, samedi soir ;
//   - une heure : 18h, 18h30, 18:30, à midi ;
//   - une répétition : chaque jour, tous les lundis, les lundis, tous les
//     soirs, chaque semaine, tous les 10 jours, le 15 du mois ; avec un
//     jour, il est le départ : « le 15 mai chaque année » ;
//   - une personne : son prénom (ou « pour Léa ») tout à la fin, APRÈS un
//     jour ou une heure, ou « @Léa » n'importe où ;
//   - tâches : « !! », importante ;
//   - agenda : une fin, « 14h-16h », « de 14h à 16h », « du 12 au 19 juillet ».
//
// Prudence : ces mots ne sont lus qu'au début ou à la fin du texte (seuls
// « demain », « ce soir »… le sont au milieu), et un prénom seul reste dans
// le titre : « Cadeau Léa » ne doit pas prévenir Léa. Un jour resté dans le
// titre (pas compris) : aucune date n'est inventée à sa place.

const (
	formatDate  = "2006-01-02"
	formatHeure = "15:04"
)

// Options : ce qui change selon le module.
type Options struct {
	// Agenda : lit aussi une heure ou un jour de fin, accepte un jour et une
	// répétition ensemble (« Judo mardi chaque semaine »), et laisse « !! ».
	Agenda bool
	// Accepte : la répétition existe-t-elle dans ce module ? (nil : toutes)
	// Refusée, elle reste dans le titre.
	Accepte func(repetition.Regle) bool
}

// Comprise : ce qui a été compris du texte.
type Comprise struct {
	Titre        string
	Date, Heure  string // « 2026-12-22 », « 18:00 » (vides : rien)
	DateFin      string // agenda : dernier jour (vide : le même)
	HeureFin     string // agenda (avant Heure : le lendemain)
	Regle        repetition.Regle
	Membre       *donnees.Membre
	Important    bool
	options      Options
	joursSemaine bool   // la date vient d'un nom de jour (« lundi »)
	depart       bool   // tâche : Regle.Depuis vient du texte
	moment       string // « matin », « midi », « soir », « apres-midi »
	jourMois     int    // la date vient d'un numéro seul (« le 5 »)
}

var numerosJours = map[string]int{"lundi": 1, "mardi": 2, "mercredi": 3, "jeudi": 4, "vendredi": 5, "samedi": 6, "dimanche": 7}

var numerosMois = map[string]int{"janvier": 1, "fevrier": 2, "mars": 3, "avril": 4, "mai": 5, "juin": 6, "juillet": 7,
	"aout": 8, "septembre": 9, "octobre": 10, "novembre": 11, "decembre": 12}

// Morceaux des expressions : un jour, un mois, un moment de la journée.
const (
	unJour   = `(lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche)`
	unMois   = `(janvier|fevrier|mars|avril|mai|juin|juillet|aout|septembre|octobre|novembre|decembre)`
	unMoment = `(matin|midi|apres-midi|soir)`
)

// Expressions comprises, sur le texte sans majuscules ni accents.
var (
	reHeure     = regexp.MustCompile(`^(?:(a|vers|pour|avant) )?([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d))$`)
	reMidi      = regexp.MustCompile(`^(?:(?:a|pour|avant) )?midi$`)
	reProche    = regexp.MustCompile(`^(?:pour |avant )?(aujourd'hui|demain|apres-demain|apres demain|ce|cet)(?: ` + unMoment + `)?$`)
	reNumerique = regexp.MustCompile(`^(?:pour |avant )?(?:le )?(?:` + unJour + ` )?(\d{1,2})/(\d{1,2})(?:/(\d{4}))?$`)
	reDate      = regexp.MustCompile(`^(?:pour |avant )?(?:le )?(?:` + unJour + ` )?(1er|\d{1,2}) ` + unMois + `(?: (\d{4}))?$`)
	reLe        = regexp.MustCompile(`^(?:pour |avant )?(?:le |le ` + unJour + ` |` + unJour + ` )(1er|\d{1,2})$`)
	reDans      = regexp.MustCompile(`^dans (un|une|\d{1,3}) (jours?|semaines?|mois)$`)
	reJour      = regexp.MustCompile(`^(?:pour |avant )?(?:le |ce )?` + unJour + `(?: prochain)?(?: ` + unMoment + `)?$`)
	reChaque    = regexp.MustCompile(`^(?:chaque|tous les|toutes les) (jour|semaine|mois|an|annee|matin|midi|apres-midi|soir)s?$`)
	reChaqueJ   = regexp.MustCompile(`^(?:(?:chaque|tous les) ` + unJour + `s?|les ` + unJour + `s)(?: ` + unMoment + `)?$`)
	reDeuxJours = regexp.MustCompile(`^(?:chaque|tous les|les) ` + unJour + `s? et ` + unJour + `s?(?: ` + unMoment + `)?$`)
	rePlage     = regexp.MustCompile(`^(?:de )?([01]?\d|2[0-3])(h|:)?([0-5]\d)?(?: ?- ?| a )([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d))$`)
	rePeriode   = regexp.MustCompile(`^du (1er|\d{1,2})(?:/(\d{1,2})| ([a-z]+))? au (1er|\d{1,2})(?:/(\d{1,2})| ([a-z]+))?$`)
	reTousLesN  = regexp.MustCompile(`^(?:tous|toutes) les (\d{1,3}) (jours|semaines|mois)$`)
	reDuMois    = regexp.MustCompile(`^le (1er|\d{1,2}) (?:du mois|de chaque mois)$`)
	// « … de demain matin » : la suite du titre, pas une date.
	reFinMoment = regexp.MustCompile(` ` + unMoment + `$`)
	// Une date à la fin du titre, donc pas comprise (« 31/11 »).
	reDateFin = regexp.MustCompile(`(?:^| )(?:\d{1,2} ` + unMois + `|\d{1,2}/\d{1,2})$`)
	// « 19 » ou « 16h » : le nombre qui suit un tiret.
	reDebutNombre = regexp.MustCompile(`^(\d{1,2})(h\d{0,2})?$`)
	// Un jour écrit dans le titre, donc pas compris.
	reReste = regexp.MustCompile(`\b` + unJour + `s?\b|\bdemain\b|\bweek[- ]?ends?\b|\b\d{1,2} ` + unMois + `\b|\b\d{1,2}/\d{1,2}\b` +
		// « 12.01 », « 12-01 », « le 12 à la mairie », « la semaine prochaine ».
		`|\b\d{1,2}[.-](?:0[1-9]|1[0-2])\b|\ble (?:1er|\d{1,2})(?: |$)|\b(?:semaine|mois|annee) prochaine?\b|\bquinzaine\b` +
		`|\b(?:chaque|tous les|toutes les) (?:\w+ )?(?:jour|semaine|mois|an|annee|nuit|` + unMoment + `)s?\b|\bdans \w+ (?:jours?|semaines?|mois|ans?)\b`)
)

// motsExpression : longueur de la plus longue expression (« du 28 décembre
// au 3 janvier »).
const motsExpression = 6

// lireExpression : l'expression entière, si elle est comprise, est notée
// dans t. Une même information n'est pas lue deux fois.
func (t *Comprise) lireExpression(s string, maintenant time.Time) bool {
	auj := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())
	date := func(j time.Time) bool {
		// Tâche, « … le 15 mai chaque année » : la répétition part de ce jour.
		if !t.options.Agenda && t.Regle.Type == repetition.Tous && !t.depart {
			t.Regle.Depuis, t.depart = repetition.CleJour(j), true
			return true
		}
		if t.Date != "" || (t.Regle.Repete() && !t.options.Agenda) {
			return false
		}
		t.Date = repetition.CleJour(j)
		return true
	}
	regle := func(r repetition.Regle) bool {
		if t.Regle.Repete() {
			return false
		}
		depart := false
		if t.Date != "" && !t.options.Agenda {
			// Tâche, le jour d'abord : « chaque année le 15 mai », « chaque
			// mois le 5 ».
			switch {
			case r.Type == repetition.Tous:
				depart = true
			case r.Type == repetition.Mois && t.jourMois > 0:
				r = repetition.Regle{Type: repetition.JourDuMois, N: t.jourMois}
			default:
				return false
			}
		}
		if r.Datee() {
			r.Depuis = repetition.CleJour(auj)
			if depart {
				r.Depuis = t.Date
			}
			// Relue : les valeurs sont vérifiées (« le 40 du mois »).
			if r = repetition.Lire(r.String()); !r.Repete() {
				return false
			}
		}
		if t.options.Accepte != nil && !t.options.Accepte(r) {
			return false
		}
		t.Regle = r
		if !t.options.Agenda {
			t.Date, t.depart = "", depart
		}
		return true
	}
	heure := func(h, m int) bool {
		if t.Heure != "" {
			return false
		}
		t.Heure = ecrireHeure(h, m)
		return true
	}
	moment := func(ok bool, quand string) bool {
		if ok && quand != "" {
			t.moment = quand
		}
		return ok
	}
	if m := reProche.FindStringSubmatch(s); m != nil {
		switch m[1] {
		case "demain":
			return moment(date(auj.AddDate(0, 0, 1)), m[2])
		case "apres-demain", "apres demain":
			return moment(date(auj.AddDate(0, 0, 2)), m[2])
		case "ce", "cet": // « ce soir »
			return m[2] != "" && moment(date(auj), m[2])
		}
		return moment(date(auj), m[2])
	}
	switch strings.TrimPrefix(strings.TrimPrefix(s, "pour "), "avant ") {
	case "ce week-end", "ce weekend", "ce week end":
		if n := repetition.NumeroJour(auj); n < 6 {
			return date(auj.AddDate(0, 0, 6-n))
		}
		return date(auj)
	}
	if t.options.Agenda {
		if m := rePlage.FindStringSubmatch(s); m != nil {
			h, _ := strconv.Atoi(m[1])
			mn, _ := strconv.Atoi(m[3])
			// « 14-16h » oui, « 1430-16h » non ; « Randonnée 2-3h » : une
			// durée, pas deux heures du matin.
			if m[2] == "" && (m[3] != "" || h < 6) || m[2] == ":" && m[3] == "" {
				return false
			}
			hf, _ := strconv.Atoi(m[4])
			mf, _ := strconv.Atoi(m[5] + m[6])
			if (h == hf && mn == mf) || !heure(h, mn) {
				return false
			}
			t.HeureFin = ecrireHeure(hf, mf)
			return true
		}
		if m := rePeriode.FindStringSubmatch(s); m != nil {
			d, f, ok := periode(auj, m)
			if !ok || !date(d) {
				return false
			}
			t.DateFin = repetition.CleJour(f)
			return true
		}
	}
	if reMidi.MatchString(s) {
		return heure(12, 0)
	}
	if m := reHeure.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[2])
		mn, _ := strconv.Atoi(m[3] + m[4])
		// « Sport 1h » : une durée, pas une heure du matin.
		if m[1] == "" && m[4] == "" && h < 6 {
			return false
		}
		return heure(h, mn)
	}
	// « mardi 29 décembre » : le jour écrit doit être le bon.
	bonJour := func(d time.Time, nom string) bool { return nom == "" || numerosJours[nom] == repetition.NumeroJour(d) }
	if m := reNumerique.FindStringSubmatch(s); m != nil {
		j, _ := strconv.Atoi(m[2])
		mois, _ := strconv.Atoi(m[3])
		an, _ := strconv.Atoi(m[4])
		d, ok := jourDansAnnee(auj, j, mois, an)
		return ok && bonJour(d, m[1]) && date(d)
	}
	if m := reDuMois.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(strings.TrimSuffix(m[1], "er"))
		return regle(repetition.Regle{Type: repetition.JourDuMois, N: n})
	}
	if m := reDate.FindStringSubmatch(s); m != nil {
		j, _ := strconv.Atoi(strings.TrimSuffix(m[2], "er"))
		an, _ := strconv.Atoi(m[4])
		d, ok := jourDansAnnee(auj, j, numerosMois[m[3]], an)
		return ok && bonJour(d, m[1]) && date(d)
	}
	if m := reLe.FindStringSubmatch(s); m != nil {
		j, _ := strconv.Atoi(strings.TrimSuffix(m[3], "er"))
		// Tâche, « le 5 chaque mois » : le 5 du mois.
		seul := m[1]+m[2] == ""
		if seul && !t.options.Agenda && t.Regle.Type == repetition.Mois {
			t.Regle = repetition.Regle{}
			if !regle(repetition.Regle{Type: repetition.JourDuMois, N: j}) {
				t.Regle = repetition.Regle{Type: repetition.Mois}
				return false
			}
			return true
		}
		d, ok := jourDansMois(auj, j)
		if !ok || !bonJour(d, m[1]+m[2]) || !date(d) {
			return false
		}
		if seul {
			t.jourMois = j
		}
		return true
	}
	if m := reDans.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			n = 1
		}
		r := repetition.Regle{N: 1, Unite: uniteDe(m[2])}
		return n > 0 && date(r.Plus(auj, n))
	}
	if m := reJour.FindStringSubmatch(s); m != nil {
		// Tâche, « Judo mardi toutes les semaines » : tous les mardis.
		if !t.options.Agenda && t.Date == "" && t.Regle.Type == repetition.Semaine {
			t.Regle = repetition.Regle{}
			if !regle(lesJours(m[1])) {
				t.Regle = repetition.Regle{Type: repetition.Semaine}
				return false
			}
			return moment(true, m[2])
		}
		// Le prochain (dans 7 jours si c'est aujourd'hui).
		n := (numerosJours[m[1]] - repetition.NumeroJour(auj) + 7) % 7
		if n == 0 {
			n = 7
		}
		if !date(auj.AddDate(0, 0, n)) {
			return false
		}
		t.joursSemaine = true
		return moment(true, m[2])
	}
	if m := reChaque.FindStringSubmatch(s); m != nil {
		switch m[1] {
		case "jour":
			return regle(repetition.Regle{Type: repetition.Jour})
		case "semaine":
			return regle(repetition.Regle{Type: repetition.Semaine})
		case "mois":
			return regle(repetition.Regle{Type: repetition.Mois})
		case "an", "annee":
			return regle(repetition.Regle{Type: repetition.Tous, N: 12, Unite: repetition.UniteMois})
		}
		return moment(regle(repetition.Regle{Type: repetition.Jour}), m[1]) // « tous les soirs »
	}
	if m := reChaqueJ.FindStringSubmatch(s); m != nil {
		return moment(regle(lesJours(m[1]+m[2])), m[3])
	}
	if m := reDeuxJours.FindStringSubmatch(s); m != nil {
		return moment(regle(lesJours(m[1], m[2])), m[3])
	}
	if m := reTousLesN.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return regle(repetition.Regle{Type: repetition.Tous, N: n, Unite: uniteDe(m[2])})
	}
	return false
}

// lesJours : « tous les mardis et jeudis ».
func lesJours(noms ...string) repetition.Regle {
	r := repetition.Regle{Type: repetition.Jours}
	for _, n := range noms {
		r.Jours[numerosJours[n]] = true
	}
	return r
}

func ecrireHeure(h, m int) string {
	return time.Date(2000, 1, 1, h, m, 0, 0, time.UTC).Format(formatHeure)
}

// periode : « du 12 au 19 juillet », « du 28/12 au 3/1 », « du 12 au 19 »
// (m : les morceaux de rePeriode). La fin est la prochaine à venir ; le début
// est juste avant (il peut être déjà passé).
func periode(auj time.Time, m []string) (debut, fin time.Time, ok bool) {
	lire := func(j, chiffre, nom string) (int, int) {
		n, _ := strconv.Atoi(strings.TrimSuffix(j, "er"))
		mois, _ := strconv.Atoi(chiffre)
		if nom != "" {
			if mois = numerosMois[nom]; mois == 0 {
				mois = -1 // pas un mois
			}
		}
		return n, mois
	}
	jd, md := lire(m[1], m[2], m[3])
	jf, mf := lire(m[4], m[5], m[6])
	if mf == 0 { // « du 12 au 19 »
		if md != 0 {
			return debut, fin, false
		}
		fin, ok = jourDansMois(auj, jf)
	} else {
		fin, ok = jourDansAnnee(auj, jf, mf, 0)
	}
	if !ok {
		return debut, fin, false
	}
	pas := 12
	if md == 0 {
		md, pas = int(fin.Month()), 1
	}
	if md < 1 || md > 12 {
		return debut, fin, false
	}
	debut = time.Date(fin.Year(), time.Month(md), jd, 0, 0, 0, 0, auj.Location())
	if debut.After(fin) {
		debut = time.Date(fin.Year(), time.Month(md-pas), jd, 0, 0, 0, 0, auj.Location())
	}
	return debut, fin, debut.Day() == jd && debut.Before(fin)
}

func uniteDe(mot string) string {
	switch mot[0] {
	case 'j':
		return repetition.UniteJours
	case 's':
		return repetition.UniteSemaines
	}
	return repetition.UniteMois
}

// jourDansAnnee : le prochain j/mois (cette année, l'an prochain s'il est
// passé, la prochaine année bissextile pour un 29 février) ; an : l'année
// écrite (0 : aucune).
func jourDansAnnee(auj time.Time, j, mois, an int) (time.Time, bool) {
	if mois < 1 || mois > 12 {
		return time.Time{}, false
	}
	a := an
	n := 0 // années à essayer de plus
	if an == 0 {
		a, n = auj.Year(), 8 // « 29 février » : jusqu'à 8 ans (2096 à 2104)
	}
	for k := 0; k <= n; k++ {
		if d := time.Date(a+k, time.Month(mois), j, 0, 0, 0, 0, auj.Location()); d.Day() == j && !d.Before(auj) {
			return d, true
		}
	}
	return time.Time{}, false
}

// jourDansMois : le prochain « 24 » (ce mois-ci, ou le premier mois qui a ce
// jour).
func jourDansMois(auj time.Time, j int) (time.Time, bool) {
	for k := 0; k <= 3; k++ {
		d := time.Date(auj.Year(), auj.Month()+time.Month(k), j, 0, 0, 0, 0, auj.Location())
		if d.Day() == j && !d.Before(auj) {
			return d, true
		}
	}
	return time.Time{}, false
}

// milieu : expressions assez claires pour être lues au milieu du texte
// (« Appeler demain le plombier »).
var milieu = map[string]bool{"aujourd'hui": true, "demain": true, "apres-demain": true, "ce matin": true, "ce midi": true,
	"cet apres-midi": true, "ce soir": true, "demain matin": true, "demain midi": true, "demain apres-midi": true, "demain soir": true}

// Lire comprend le texte d'un ajout rapide.
func Lire(ecrit string, maintenant time.Time, membres []donnees.Membre, options Options) Comprise {
	t := Comprise{options: options}
	mots := strings.Fields(ecrit)
	// Les mêmes mots, sans majuscules, accents, apostrophe courbe, tiret long ni
	// virgule.
	plies := make([]string, len(mots))
	simples := strings.NewReplacer("–", "-", "—", "-")
	for i, m := range mots {
		plies[i] = strings.TrimRight(texte.Plier(simples.Replace(m)), ",")
	}
	// Le point final d'une phrase dictée (« demain à 14h30. »).
	if n := len(plies); n > 0 {
		plies[n-1] = strings.TrimRight(plies[n-1], ".")
	}
	enEntier(plies, mots)
	retirer := func(i, n int) {
		mots = append(mots[:i:i], mots[i+n:]...)
		plies = append(plies[:i:i], plies[i+n:]...)
	}
	// « 14 h », « 14 h 30 » : l'heure écrite avec des espaces, un seul mot.
	for i := 0; i+1 < len(mots); i++ {
		if n := heureEspacee(plies[i:]); n > 0 {
			mots[i], plies[i] = strings.Join(mots[i:i+n], " "), strings.Join(plies[i:i+n], "")
			retirer(i+1, n-1)
		}
	}
	// « !! » et « @Léa », n'importe où.
	for i := 0; i < len(mots) && len(mots) > 1; {
		if mots[i] == "!!" && !options.Agenda {
			t.Important = true
			retirer(i, 1)
			continue
		}
		if t.Membre == nil && strings.HasPrefix(plies[i], "@") {
			if mb, n := membreDebut(plies[i:], membres); mb != nil && n < len(mots) {
				t.Membre = mb
				retirer(i, n)
				continue
			}
		}
		i++
	}
	entier, motsEntier := t, mots
	pliesTout := plies
	// Une expression à la fin (longueur : la plus longue d'abord) ; elle ne
	// doit jamais prendre tout le texte (il faut un titre).
	var aLaFin func() bool
	aLaFin = func() bool {
		// « samedi - 10h » : le tiret entre le jour et l'heure.
		if n := len(plies); n > 2 && n < len(pliesTout) && liaisons[plies[n-1]] {
			garde, motsAvant, pliesAvant := t, mots, plies
			retirer(n-1, 1)
			if aLaFin() {
				return true
			}
			t, mots, plies = garde, motsAvant, pliesAvant
			return false
		}
		for n := min(motsExpression, len(mots)-1); n >= 1; n-- {
			avant, x := plies[len(plies)-n-1], strings.Join(plies[len(plies)-n:], " ")
			// « … du 12/7 au jeudi 19/7 », « lundi et mardi » : jamais la fin
			// seule, ni un morceau de cette fin (« 19/7 »).
			if lieA(avant, x) {
				if copie := t; copie.lireExpression(x, maintenant) {
					return false
				}
				continue
			}
			if t.lireExpression(x, maintenant) {
				retirer(len(mots)-n, n)
				return true
			}
		}
		return false
	}
	auDebut := func() bool {
		for n := min(motsExpression, len(mots)-1); n >= 1; n-- {
			if !suivi(plies[n:]) && t.lireExpression(strings.Join(plies[:n], " "), maintenant) {
				retirer(0, n)
				return true
			}
		}
		return false
	}
	// Retour au texte entier si la fin (ou le début) n'est lue qu'à moitié.
	depart, motsDepart, pliesDepart := t, mots, plies
	// Un prénom à la fin ne compte que si un jour ou une heure le précède.
	if t.Membre == nil {
		for _, n := range []int{3, 2, 1} {
			if len(mots) <= n+1 {
				continue
			}
			mb := membreNomme(strings.Join(plies[len(plies)-n:], " "), membres)
			if mb == nil {
				continue
			}
			garde, motsAvant, pliesAvant := t, mots, plies
			retirer(len(mots)-n, n)
			if plies[len(plies)-1] == "pour" && len(mots) > 2 { // « demain pour Léa »
				retirer(len(mots)-1, 1)
			}
			if aLaFin() {
				t.Membre = mb
			} else {
				t, mots, plies = garde, motsAvant, pliesAvant
			}
			break
		}
	}
	for aLaFin() {
	}
	if n := len(plies); n < len(pliesDepart) && t.resteAvant(mots, plies, pliesDepart[n]) {
		t, mots, plies = depart, motsDepart, pliesDepart
	}
	depart, motsDepart, pliesDepart = t, mots, plies
	for auDebut() {
	}
	if n := len(pliesDepart) - len(plies); n > 0 && t.resteApres(plies, strings.HasSuffix(motsDepart[n-1], ",")) {
		t, mots, plies = depart, motsDepart, pliesDepart
	}
	for n := 2; n >= 1; n-- {
		for i := 1; i+n < len(mots); i++ {
			x := strings.Join(plies[i:i+n], " ")
			if milieu[x] && !dependDe(plies[i-1]) && !suivi(plies[i+n:]) && t.lireExpression(x, maintenant) {
				retirer(i, n)
			}
		}
	}
	// « Fête 31/11 chaque année » : la date n'existe pas, la répétition ne part
	// pas d'aujourd'hui à la place.
	if t.Regle.Type == repetition.Tous && t.Date == "" && !t.depart && reDateFin.MatchString(strings.Join(plies, " ")) {
		t = Comprise{options: options, Titre: strings.Join(strings.Fields(ecrit), " ")}
		return t
	}
	t.Titre = strings.TrimRight(strings.Join(mots, " "), " ,-–—")
	// « Lundi 14h : dentiste » : le signe allait avec le jour.
	if n := len(pliesDepart) - len(plies); n > 0 {
		t.Titre = strings.TrimLeft(t.Titre, " ,:-–—")
	}
	if len(mots) < len(motsEntier) {
		t.Titre = strings.TrimRight(t.Titre, " :")
	}
	if t.Titre == "" {
		t = entier
		t.Titre = strings.Join(motsEntier, " ")
		return t
	}
	reste := strings.Join(plies, " ")
	// « Coiffeur sam 14h » : samedi, sans doute ; pas aujourd'hui. (« Sam », avec
	// sa majuscule, est un prénom ; « à la mer » n'est pas mercredi.)
	if n := len(mots); n > 1 && joursCourts[mots[n-1]] != "" && !articles[plies[n-2]] {
		reste += " " + joursCourts[mots[n-1]]
	}
	t.completer(maintenant, reste)
	// Une tâche avec une heure et un jour pas compris (« Judo lundi et mercredi
	// 17h ») sonnerait tous les jours : le texte reste entier, sans rappel.
	if !options.Agenda && t.Heure != "" && t.Date == "" && !t.Regle.Repete() {
		t = entier
		t.Titre = strings.Join(motsEntier, " ")
	}
	return t
}

// joursCourts, moisCourts : les abréviations (sans leur point).
var (
	joursCourts = map[string]string{"lun": "lundi", "mar": "mardi", "mer": "mercredi", "jeu": "jeudi", "ven": "vendredi", "sam": "samedi", "dim": "dimanche"}
	moisCourts  = map[string]string{"janv": "janvier", "jan": "janvier", "fevr": "fevrier", "fev": "fevrier", "avr": "avril", "juil": "juillet",
		"sept": "septembre", "oct": "octobre", "nov": "novembre", "dec": "decembre"}
)

// articles : devant « mer », « jeu », « sam » : pas un jour abrégé.
var articles = map[string]bool{"la": true, "le": true, "un": true, "du": true, "de": true, "en": true, "au": true, "ce": true}

// enEntier : les abréviations, en entier dans plies : « 12 janv. » →
// « 12 janvier », « sam. » → « samedi ». Sans son point, « jeu » ou « mer » est
// aussi un vrai mot, et « Sam » un prénom : ils ne sont des jours que devant
// une date (« mar 12 janvier »). « dès » et « d'ici » se lisent comme « pour ».
func enEntier(plies, mots []string) {
	numero := func(i int) bool {
		if i < 0 || i >= len(plies) {
			return false
		}
		n, err := strconv.Atoi(strings.TrimSuffix(plies[i], "er"))
		return err == nil && n >= 1 && n <= 31
	}
	for i, p := range plies {
		court := strings.TrimSuffix(p, ".")
		if m := moisCourts[court]; m != "" && numero(i-1) {
			plies[i] = m
		}
		if p == "d'ici" || p == "des" && strings.EqualFold(mots[i], "dès") {
			plies[i] = "pour"
		}
	}
	for i, p := range plies {
		court := strings.TrimSuffix(p, ".")
		j := joursCourts[court]
		if j == "" {
			continue
		}
		date := numero(i+1) && i+2 < len(plies) && numerosMois[plies[i+2]] > 0 || i+1 < len(plies) && reNumerique.MatchString(plies[i+1])
		// Le point final a déjà été retiré de plies : relu dans mots.
		point := strings.HasSuffix(strings.TrimRight(mots[i], ","), ".") && i > 0
		if date || point || court == "lun" || court == "ven" || court == "dim" {
			plies[i] = j
		}
	}
}

// liaisons : signes entre deux jours ou deux heures (« 14h - 16h »).
var liaisons = map[string]bool{"-": true, "/": true, "&": true, "+": true, "→": true, "->": true}

// repete : ces mots donnent un jour ou une heure alors qu'il y en a déjà un.
// lie : une virgule ou un tiret les relie ; sinon un nom de jour ou une heure en
// chiffres seulement (« Repas midi demain 12h » : midi est dans le titre).
func (t *Comprise) repete(mots []string, lie bool) bool {
	x := Comprise{options: Options{Agenda: true}}
	s := strings.Join(mots, " ")
	if !x.lireExpression(s, time.Now()) {
		return false
	}
	if x.Heure != "" {
		return t.Heure != "" && (lie || !reMidi.MatchString(s))
	}
	return (t.Date != "" || t.Regle.Repete()) && (lie || x.joursSemaine || x.Regle.Type == repetition.Jours)
}

// resteAvant : ce qui a été lu à la fin (à partir du mot lu) n'est que la fin
// de quelque chose de plus long, « 14h - 16h », « lundi, mercredi », « 12 - 19
// juillet » : le titre se termine par un autre jour, ou une autre heure.
func (t *Comprise) resteAvant(mots, plies []string, lu string) bool {
	fin := len(plies)
	for fin > 0 && liaisons[plies[fin-1]] {
		fin--
	}
	if fin == 0 {
		return false
	}
	suivant := reDebutNombre.FindStringSubmatch(lu)
	// « 12 - 19 juillet », « 14 - 16h » : un numéro seul, un tiret, un plus grand.
	// « Salle 3 - 14h » : pas une plage (comme rePlage dans l'agenda).
	if fin < len(plies) && suivant != nil {
		a, err := strconv.Atoi(strings.TrimSuffix(plies[fin-1], "er"))
		if b, _ := strconv.Atoi(suivant[1]); err == nil && a < b && b <= 31 && (suivant[2] == "" || a >= 6) {
			return true
		}
	}
	lie := fin < len(plies) || strings.HasSuffix(mots[fin-1], ",")
	for n := min(motsExpression, fin-1); n >= 1; n-- {
		if t.repete(plies[fin-n:fin], lie) {
			// « Affaires de lundi dimanche soir » : lundi est dans le titre ;
			// « lundi 29 décembre » : le jour écrit n'est pas le bon.
			prec := plies[fin-n-1]
			if fin == len(plies) && (dependDe(prec) || prec == "du" || dependDe(plies[fin-n])) {
				return false
			}
			return lie || suivant == nil
		}
	}
	return false
}

// resteApres : la même chose au début du texte (« Lundi, mercredi judo »).
func (t *Comprise) resteApres(plies []string, lie bool) bool {
	debut := 0
	for debut < len(plies) && liaisons[plies[debut]] {
		debut++
	}
	for n := min(motsExpression, len(plies)-debut-1); n >= 1; n-- {
		if t.repete(plies[debut:debut+n], lie || debut > 0) {
			return true
		}
	}
	return false
}

// dependDe : « le cours de demain », « appeler avant demain le plombier » :
// demain fait partie du titre.
func dependDe(mot string) bool {
	return mot == "de" || mot == "d'" || mot == "pour" || mot == "a" || mot == "avant"
}

// lieA : x (un jour, une heure) est la fin de quelque chose commencé avant :
// « du 12 au 19 », « lundi et mardi », « de 14h à 16h ». « avant » compris avec
// le jour (« avant vendredi ») est déjà lu ; seul, il ne doit pas rester là.
func lieA(avant, x string) bool {
	switch avant {
	case "au", "du", "a", "et", "ou", "sauf", "depuis", "jusqu'au", "jusqu'a", "avant":
		return true
	case "de":
		return reFinMoment.MatchString(x)
	}
	return strings.HasPrefix(x, "a ") && reHeure.MatchString(avant)
}

// heureEspacee : le nombre de mots d'une heure écrite « 14 h » (2), « 14 h 30 »
// ou « 14 h30 » ; 0 si ce n'en est pas une.
func heureEspacee(mots []string) int {
	for n := min(3, len(mots)); n > 1; n-- {
		if strings.HasPrefix(mots[1], "h") && reHeure.MatchString(strings.Join(mots[:n], "")) {
			return n
		}
	}
	return 0
}

// suivi : un autre jour vient juste après (« demain et jeudi »).
func suivi(apres []string) bool {
	return len(apres) > 1 && (apres[0] == "et" || apres[0] == "ou") && reReste.MatchString(apres[1])
}

// completer : ce qui n'est pas écrit. « soir » sans heure : 19 h ; « midi » :
// 12 h ; un autre moment reste dans le titre. Une heure sans jour, c'est
// aujourd'hui, ou demain si elle est passée. reste : les mots du titre.
func (t *Comprise) completer(maintenant time.Time, reste string) {
	if t.moment != "" && t.Heure == "" {
		t.Heure = map[string]string{"midi": "12:00", "soir": "19:00"}[t.moment]
		// Déjà passée (« ce soir » écrit à 20 h 30) : pas d'heure.
		if t.Date == repetition.CleJour(maintenant) && t.Heure <= maintenant.Format(formatHeure) {
			t.Heure = ""
		}
		if t.Heure == "" {
			t.Titre += " (" + strings.Replace(t.moment, "apres", "après", 1) + ")"
		}
	}
	if t.Heure == "" || t.Date != "" || t.Regle.Repete() {
		return
	}
	// « Dentiste le 31 avril 14h » : surtout pas aujourd'hui.
	if reReste.MatchString(reste) {
		return
	}
	if t.Heure <= maintenant.Format(formatHeure) {
		maintenant = maintenant.AddDate(0, 0, 1)
	}
	t.Date = repetition.CleJour(maintenant)
}

// membreNomme : le membre qui porte ce prénom (nil : aucun, ou plusieurs).
func membreNomme(nom string, membres []donnees.Membre) *donnees.Membre {
	var out *donnees.Membre
	for i := range membres {
		if texte.Plier(strings.Join(strings.Fields(membres[i].Nom), " ")) == nom {
			if out != nil {
				return nil
			}
			out = &membres[i]
		}
	}
	return out
}

// membreDebut : « @Léa » ou « @Marie Claire » au début de ces mots, et le
// nombre de mots pris.
func membreDebut(plies []string, membres []donnees.Membre) (*donnees.Membre, int) {
	for n := min(3, len(plies)); n >= 1; n-- {
		if mb := membreNomme(strings.TrimPrefix(strings.Join(plies[:n], " "), "@"), membres); mb != nil {
			return mb, n
		}
	}
	return nil, 0
}

// Resume : ce qui a été compris, pour la notification (« demain à 18:00 ·
// pour Léa » ; vide : rien de particulier).
func (t Comprise) Resume(maintenant time.Time) string {
	var l []string
	if t.Regle.Repete() {
		l = append(l, appli.Minuscule(t.Regle.Texte()))
		if d, err := time.Parse(formatDate, t.Regle.Depuis); err == nil && t.depart {
			l[0] += " à partir du " + appli.DateCourte(d, maintenant)
		}
	}
	if j, err := time.Parse(formatDate, t.Date); err == nil {
		s := appli.JourProche(j, maintenant)
		if t.joursSemaine {
			s = appli.JourFR(j) + " " + appli.DateCourte(j, maintenant)
		}
		l = append(l, s)
	}
	if f, err := time.Parse(formatDate, t.DateFin); err == nil {
		l[len(l)-1] = "du " + appli.DateCourte(premier(t.Date), maintenant) + " au " + appli.DateCourte(f, maintenant)
	}
	if t.Heure != "" {
		h := "à " + t.Heure
		if t.HeureFin != "" {
			h = "de " + t.Heure + " à " + t.HeureFin
		}
		if len(l) > 0 {
			l[len(l)-1] += " " + h
		} else {
			l = append(l, h)
		}
	}
	if t.Membre != nil {
		l = append(l, "pour "+t.Membre.Nom)
	}
	if t.Important {
		l = append(l, "importante")
	}
	return strings.Join(l, " · ")
}

func premier(jour string) time.Time {
	j, _ := time.Parse(formatDate, jour)
	return j
}
