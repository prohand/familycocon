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
//     week-end, 24/12, le 24, le 24 décembre, dans 3 jours ;
//   - une heure : 18h, 18h30, 18:30, à midi ;
//   - une répétition : chaque jour, tous les lundis, chaque semaine, tous les
//     10 jours, le 15 du mois ;
//   - une personne : son prénom (ou « pour Léa ») tout à la fin, APRÈS un
//     jour ou une heure, ou « @Léa » n'importe où ;
//   - tâches : « !! », importante ;
//   - agenda : une fin, « 14h-16h », « de 14h à 16h », « du 12 au 19 juillet ».
//
// Prudence : ces mots ne sont lus qu'au début ou à la fin du texte (seuls
// « demain », « ce soir »… le sont au milieu), et un prénom seul reste dans
// le titre : « Cadeau Léa » ne doit pas prévenir Léa.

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
	joursSemaine bool // la date vient d'un nom de jour (« lundi »)
}

var numerosJours = map[string]int{"lundi": 1, "mardi": 2, "mercredi": 3, "jeudi": 4, "vendredi": 5, "samedi": 6, "dimanche": 7}

var numerosMois = map[string]int{"janvier": 1, "fevrier": 2, "mars": 3, "avril": 4, "mai": 5, "juin": 6, "juillet": 7,
	"aout": 8, "septembre": 9, "octobre": 10, "novembre": 11, "decembre": 12}

// Expressions comprises, sur le texte sans majuscules ni accents.
var (
	reHeure     = regexp.MustCompile(`^(?:(a|vers|pour|avant) )?([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d))$`)
	reMidi      = regexp.MustCompile(`^(?:a )?midi$`)
	reNumerique = regexp.MustCompile(`^(?:(?:le|pour le|avant le) )?(\d{1,2})/(\d{1,2})(?:/(\d{4}))?$`)
	reLe        = regexp.MustCompile(`^(?:pour |avant )?le (1er|\d{1,2})(?: ([a-z]+))?(?: (\d{4}))?$`)
	reDans      = regexp.MustCompile(`^dans (un|une|\d{1,3}) (jours?|semaines?|mois)$`)
	reJour      = regexp.MustCompile(`^(?:pour |avant )?(lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche)(?: prochain)?$`)
	reChaque    = regexp.MustCompile(`^(?:chaque|tous les) (jour|semaine|mois|lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche|an|annee)s?$`)
	reDeuxJours = regexp.MustCompile(`^(?:chaque|tous les) (lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche)s? et (lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche)s?$`)
	rePlage     = regexp.MustCompile(`^(?:de )?([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d))?(?: ?- ?| a )([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d))$`)
	rePeriode   = regexp.MustCompile(`^du (1er|\d{1,2})(?:/(\d{1,2})| ([a-z]+))? au (1er|\d{1,2})(?:/(\d{1,2})| ([a-z]+))?$`)
	reTousLesN  = regexp.MustCompile(`^(?:tous|toutes) les (\d{1,3}) (jours|semaines|mois)$`)
	reDuMois    = regexp.MustCompile(`^le (1er|\d{1,2}) (?:du mois|de chaque mois)$`)
)

// motsExpression : longueur de la plus longue expression (« du 28 décembre
// au 3 janvier »).
const motsExpression = 6

// lireExpression : l'expression entière, si elle est comprise, est notée
// dans t. Une même information n'est pas lue deux fois.
func (t *Comprise) lireExpression(s string, maintenant time.Time) bool {
	auj := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())
	date := func(j time.Time) bool {
		if t.Date != "" || (t.Regle.Repete() && !t.options.Agenda) {
			return false
		}
		t.Date = repetition.CleJour(j)
		return true
	}
	regle := func(r repetition.Regle) bool {
		if (t.Date != "" && !t.options.Agenda) || t.Regle.Repete() {
			return false
		}
		if r.Datee() {
			r.Depuis = repetition.CleJour(auj)
			// Relue : les valeurs sont vérifiées (« le 40 du mois »).
			if r = repetition.Lire(r.String()); !r.Repete() {
				return false
			}
		}
		if t.options.Accepte != nil && !t.options.Accepte(r) {
			return false
		}
		t.Regle = r
		return true
	}
	heure := func(h, m int) bool {
		if t.Heure != "" {
			return false
		}
		t.Heure = ecrireHeure(h, m)
		return true
	}
	switch strings.TrimPrefix(s, "pour ") {
	case "aujourd'hui":
		return date(auj)
	case "demain":
		return date(auj.AddDate(0, 0, 1))
	case "apres-demain", "apres demain":
		return date(auj.AddDate(0, 0, 2))
	case "ce soir":
		if t.Heure != "" { // « ce soir 20h »
			return date(auj)
		}
		return date(auj) && heure(19, 0)
	case "ce week-end", "ce weekend", "ce week end":
		if n := repetition.NumeroJour(auj); n < 6 {
			return date(auj.AddDate(0, 0, 6-n))
		}
		return date(auj)
	}
	if t.options.Agenda {
		if m := rePlage.FindStringSubmatch(s); m != nil {
			h, _ := strconv.Atoi(m[1])
			mn, _ := strconv.Atoi(m[2] + m[3])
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
	if m := reNumerique.FindStringSubmatch(s); m != nil {
		j, _ := strconv.Atoi(m[1])
		mois, _ := strconv.Atoi(m[2])
		an, _ := strconv.Atoi(m[3])
		if d, ok := jourDansAnnee(auj, j, mois, an); ok {
			return date(d)
		}
		return false
	}
	if m := reDuMois.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(strings.TrimSuffix(m[1], "er"))
		return regle(repetition.Regle{Type: repetition.JourDuMois, N: n})
	}
	if m := reLe.FindStringSubmatch(s); m != nil {
		j, _ := strconv.Atoi(strings.TrimSuffix(m[1], "er"))
		if m[2] == "" {
			if d, ok := jourDansMois(auj, j); ok && m[3] == "" {
				return date(d)
			}
			return false
		}
		an, _ := strconv.Atoi(m[3])
		if d, ok := jourDansAnnee(auj, j, numerosMois[m[2]], an); ok {
			return date(d)
		}
		return false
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
		// Le prochain (dans 7 jours si c'est aujourd'hui).
		n := (numerosJours[m[1]] - repetition.NumeroJour(auj) + 7) % 7
		if n == 0 {
			n = 7
		}
		if !date(auj.AddDate(0, 0, n)) {
			return false
		}
		t.joursSemaine = true
		return true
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
		r := repetition.Regle{Type: repetition.Jours}
		r.Jours[numerosJours[m[1]]] = true
		return regle(r)
	}
	if m := reDeuxJours.FindStringSubmatch(s); m != nil {
		r := repetition.Regle{Type: repetition.Jours}
		r.Jours[numerosJours[m[1]]], r.Jours[numerosJours[m[2]]] = true, true
		return regle(r)
	}
	if m := reTousLesN.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return regle(repetition.Regle{Type: repetition.Tous, N: n, Unite: uniteDe(m[2])})
	}
	return false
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

// jourDansAnnee : le j/mois de cette année, ou de l'an prochain s'il est
// passé ; an : l'année écrite (0 : aucune).
func jourDansAnnee(auj time.Time, j, mois, an int) (time.Time, bool) {
	if mois < 1 || mois > 12 {
		return time.Time{}, false
	}
	a := an
	if an == 0 {
		a = auj.Year()
	}
	d := time.Date(a, time.Month(mois), j, 0, 0, 0, 0, auj.Location())
	if an == 0 && d.Before(auj) {
		d = time.Date(a+1, time.Month(mois), j, 0, 0, 0, 0, auj.Location())
	}
	return d, d.Day() == j && !d.Before(auj)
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
var milieu = map[string]bool{"aujourd'hui": true, "demain": true, "apres-demain": true, "ce soir": true}

// Lire comprend le texte d'un ajout rapide.
func Lire(ecrit string, maintenant time.Time, membres []donnees.Membre, options Options) Comprise {
	t := Comprise{options: options}
	mots := strings.Fields(ecrit)
	// Les mêmes mots, sans majuscules, accents, apostrophe courbe ni virgule.
	plies := make([]string, len(mots))
	for i, m := range mots {
		plies[i] = strings.TrimRight(texte.Plier(strings.ReplaceAll(m, "’", "'")), ",")
	}
	retirer := func(i, n int) {
		mots = append(mots[:i:i], mots[i+n:]...)
		plies = append(plies[:i:i], plies[i+n:]...)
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
	// Une expression à la fin (longueur : la plus longue d'abord) ; elle ne
	// doit jamais prendre tout le texte (il faut un titre).
	aLaFin := func() bool {
		for n := min(motsExpression, len(mots)-1); n >= 1; n-- {
			// « … du 12/7 au 19/7 » : jamais la fin seule.
			if avant := plies[len(plies)-n-1]; avant == "au" || avant == "du" || avant == "jusqu'au" {
				continue
			}
			if t.lireExpression(strings.Join(plies[len(plies)-n:], " "), maintenant) {
				retirer(len(mots)-n, n)
				return true
			}
		}
		return false
	}
	auDebut := func() bool {
		for n := min(motsExpression, len(mots)-1); n >= 1; n-- {
			if t.lireExpression(strings.Join(plies[:n], " "), maintenant) {
				retirer(0, n)
				return true
			}
		}
		return false
	}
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
	for auDebut() {
	}
	for n := 2; n >= 1; n-- {
		for i := 1; i+n < len(mots); i++ {
			x := strings.Join(plies[i:i+n], " ")
			if milieu[x] && !dependDe(plies[i-1]) && t.lireExpression(x, maintenant) {
				retirer(i, n)
			}
		}
	}
	t.Titre = strings.TrimRight(strings.Join(mots, " "), " ,")
	t.completer(maintenant)
	return t
}

// dependDe : « le cours de demain » : demain fait partie du titre.
func dependDe(mot string) bool {
	return mot == "de" || mot == "d'" || mot == "pour" || mot == "a"
}

// completer : une heure sans jour, c'est aujourd'hui, ou demain si elle est
// passée.
func (t *Comprise) completer(maintenant time.Time) {
	if t.Heure == "" || t.Date != "" || t.Regle.Repete() {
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
