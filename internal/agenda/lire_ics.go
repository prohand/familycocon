// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"bufio"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Lecture d'un fichier iCalendar (RFC 5545) venu d'ailleurs : l'agenda de
// l'école, du club de foot… Seul ce qui sert à l'agenda de la famille est
// lu : titre, lieu, description, début, fin, répétition simple, fois
// annulées. Le reste (alarmes, participants, pièces jointes) est ignoré.

// evtExterne : un événement lu dans le fichier.
type evtExterne struct {
	UID        string
	Titre      string
	Lieu       string
	Note       string
	Debut, Fin time.Time
	Journee    bool
	Repetition string // même codage que la colonne evenements.repetition
	RepFin     string // « 2027-06-30 » ou ""
	Exclus     []string
	annule     bool   // STATUS:CANCELLED
	recurrence string // RECURRENCE-ID : jour de la fois remplacée
	regle      bool   // une RRULE, même trop compliquée pour l'agenda
}

// Bornes : un fichier énorme ou abîmé ne doit pas remplir la base.
const (
	icsMaxEvenements = 1500
	icsMaxLigne      = 64 << 10
	icsTitreMax      = 200
	icsLieuMax       = 200
	icsNoteMax       = 2000
)

// ligneICS : une propriété (« DTSTART;TZID=Europe/Paris:20270105T083000 »).
type ligneICS struct {
	nom    string
	params map[string]string
	valeur string
}

// lignesICS : déplie les lignes coupées (une ligne qui commence par une
// espace continue la précédente) et découpe chaque propriété.
func lignesICS(r io.Reader) ([]ligneICS, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), icsMaxLigne)
	var brutes []string
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if l != "" && (l[0] == ' ' || l[0] == '\t') && len(brutes) > 0 {
			brutes[len(brutes)-1] += l[1:]
			continue
		}
		brutes = append(brutes, l)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]ligneICS, 0, len(brutes))
	for _, b := range brutes {
		if l, ok := decouperICS(b); ok {
			out = append(out, l)
		}
	}
	return out, nil
}

// decouperICS : « NOM;P1=v;P2="v:x":valeur ». Les deux-points entre
// guillemets ne coupent pas.
func decouperICS(s string) (ligneICS, bool) {
	guillemets := false
	fin := -1
	for i, r := range s {
		if r == '"' {
			guillemets = !guillemets
		} else if r == ':' && !guillemets {
			fin = i
			break
		}
	}
	if fin <= 0 {
		return ligneICS{}, false
	}
	tete := strings.Split(s[:fin], ";")
	l := ligneICS{nom: strings.ToUpper(tete[0]), valeur: s[fin+1:], params: map[string]string{}}
	for _, p := range tete[1:] {
		if k, v, ok := strings.Cut(p, "="); ok {
			l.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
		}
	}
	return l, true
}

// texteICS : enlève les échappements (« \n », « \, », « \; ») et les
// caractères de contrôle, coupe à max caractères.
func texteICS(s string, max int) string {
	r := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)
	s = r.Replace(s)
	s = strings.Map(func(c rune) rune {
		if c == '\n' {
			return c
		}
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, s)
	s = strings.TrimSpace(s)
	if n := []rune(s); len(n) > max {
		s = strings.TrimSpace(string(n[:max-1])) + "…"
	}
	return s
}

// dateICS : « 20270105 » (journée), « 20270105T083000Z » (UTC),
// « 20270105T083000 » avec ou sans TZID (heure locale). Un fuseau inconnu
// (noms Windows) prend celui de la famille.
func dateICS(l ligneICS, lieu *time.Location) (t time.Time, journee bool, ok bool) {
	v := strings.TrimSpace(l.valeur)
	if i := strings.IndexByte(v, ','); i >= 0 { // plusieurs dates : la première
		v = v[:i]
	}
	if len(v) == 8 || l.params["VALUE"] == "DATE" {
		t, err := time.ParseInLocation("20060102", v[:min(8, len(v))], lieu)
		return t, true, err == nil
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		return t.In(lieu), false, err == nil
	}
	ici := lieu
	if tz := l.params["TZID"]; tz != "" {
		if x, err := time.LoadLocation(tz); err == nil {
			ici = x
		}
	}
	t, err := time.ParseInLocation("20060102T150405", v, ici)
	return t.In(lieu), false, err == nil
}

// dureeICS : « P1D », « PT1H30M », « P2W » (sans mois ni année, interdits
// par la norme).
func dureeICS(s string) (time.Duration, bool) {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "+"), "P")
	var d time.Duration
	heure := false
	n := 0
	lu := false
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			n = n*10 + int(c-'0')
			lu = true
			if n > 100000 {
				return 0, false
			}
		case c == 'T':
			heure = true
		case c == 'W':
			d += time.Duration(n) * 7 * 24 * time.Hour
			n = 0
		case c == 'D':
			d += time.Duration(n) * 24 * time.Hour
			n = 0
		case c == 'H' && heure:
			d += time.Duration(n) * time.Hour
			n = 0
		case c == 'M' && heure:
			d += time.Duration(n) * time.Minute
			n = 0
		case c == 'S' && heure:
			d += time.Duration(n) * time.Second
			n = 0
		default:
			return 0, false
		}
	}
	return d, lu
}

// joursICS : « MO,WE » → 1,3 (lundi = 1).
var joursICS = map[string]int{"MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6, "SU": 7}

// regleICS : traduit une RRULE simple en répétition de l'agenda. Une règle
// que l'agenda ne sait pas suivre exactement (BYSETPOS, toutes les heures,
// certains mois seulement, « le 5e vendredi »…) rend "" : seule la
// première fois est gardée (plutôt que des fois à de mauvaises dates).
func regleICS(rrule string, debut time.Time, lieu *time.Location) (rep, fin string) {
	p := map[string]string{}
	for _, x := range strings.Split(strings.ToUpper(rrule), ";") {
		if k, v, ok := strings.Cut(x, "="); ok {
			p[k] = v
		}
	}
	for _, k := range []string{"BYSETPOS", "BYYEARDAY", "BYWEEKNO", "BYHOUR", "BYMINUTE", "BYSECOND"} {
		if p[k] != "" {
			return "", ""
		}
	}
	// Certains mois seulement (« de septembre à juin ») : l'agenda ne sait
	// pas. Seul le mois de la première fois, pour une règle annuelle, passe.
	if m := p["BYMONTH"]; m != "" && (p["FREQ"] != "YEARLY" || m != strconv.Itoa(int(debut.Month()))) {
		return "", ""
	}
	// Le jour du mois : seulement celui de la première fois (« le 15 »).
	if j := p["BYMONTHDAY"]; j != "" && (p["FREQ"] != "MONTHLY" && p["FREQ"] != "YEARLY" || j != strconv.Itoa(debut.Day())) {
		return "", ""
	}
	intervalle := 1
	if v := p["INTERVAL"]; v != "" {
		var err error
		if intervalle, err = strconv.Atoi(v); err != nil || intervalle < 1 {
			return "", ""
		}
	}
	// BYDAY : « MO,TH » (des jours), « 2TU » (le 2e mardi), « -1FR » (le
	// dernier vendredi).
	var jours []int
	rang, aRang := 0, false
	for _, j := range strings.Split(p["BYDAY"], ",") {
		if j == "" {
			continue
		}
		if len(j) > 2 {
			n, err := strconv.Atoi(j[:len(j)-2])
			if err != nil || n == 0 {
				return "", ""
			}
			rang, aRang = n, true
			j = j[len(j)-2:]
		}
		n, ok := joursICS[j]
		if !ok {
			return "", ""
		}
		jours = append(jours, n)
	}
	sort.Ints(jours)
	plusieurs := len(jours) > 1
	jourDebut := repetition.NumeroJour(debut)
	switch {
	case aRang && (plusieurs || p["FREQ"] != "MONTHLY"):
		return "", ""
	case p["FREQ"] == "DAILY" && intervalle == 1:
		rep = "jour"
		if len(jours) > 0 {
			rep = joursTexte(jours)
		}
	case p["FREQ"] == "WEEKLY" && intervalle == 1 && len(jours) > 0 && (plusieurs || jours[0] != jourDebut):
		rep = joursTexte(jours) // « le mardi » (la première fois peut être un autre jour)
	case p["FREQ"] == "WEEKLY" && intervalle <= 2 && (len(jours) == 0 || jours[0] == jourDebut):
		rep = map[int]string{1: "semaine", 2: "2semaines"}[intervalle]
	case p["FREQ"] == "MONTHLY" && intervalle == 1 && aRang && jours[0] == jourDebut && rangICS(rang, debut):
		rep = "mois-rang"
	case p["FREQ"] == "MONTHLY" && len(jours) == 0:
		rep = map[int]string{1: "mois", 2: "2mois", 3: "trimestre", 6: "semestre"}[intervalle]
	case p["FREQ"] == "YEARLY" && intervalle == 1 && len(jours) == 0:
		rep = "an"
	}
	if rep == "" {
		return "", ""
	}
	if u := p["UNTIL"]; u != "" {
		t, journee, ok := dateICS(ligneICS{valeur: u, params: map[string]string{}}, lieu)
		if !ok {
			return "", ""
		}
		// UNTIL est un instant : la fois de ce jour-là, si elle commence
		// après, n'en fait pas partie.
		if !journee && time.Date(t.Year(), t.Month(), t.Day(), debut.Hour(), debut.Minute(), debut.Second(), 0, lieu).After(t) {
			t = t.AddDate(0, 0, -1)
		}
		fin = repetition.CleJour(t)
	} else if c := p["COUNT"]; c != "" {
		n, err := strconv.Atoi(c)
		if err != nil || n < 1 {
			return "", ""
		}
		if n == 1 {
			return "", "" // une seule fois
		}
		// La dernière fois, comptée avec les règles de l'agenda (les jours
		// cochés, le 2e mardi de chaque mois…).
		d, ok := niemeFois(rep, debut, min(n, 5000), lieu)
		if !ok {
			return "", ""
		}
		fin = repetition.CleJour(d)
	}
	return rep, fin
}

// rangICS : le rang d'une règle « 2TU » ou « -1FR » est-il celui que
// l'agenda donne à la première fois ? L'agenda compte du 1er au 4e, et
// « le dernier » pour une 5e semaine.
func rangICS(n int, debut time.Time) bool {
	dernier := debut.AddDate(0, 0, 7).Month() != debut.Month()
	switch {
	case n >= 1 && n <= 4:
		return rang(debut) == n
	case n == -1:
		return dernier && rang(debut) == 5
	}
	return false // 5e, avant-dernier… : pas dans l'agenda
}

// niemeFois : le début de la n-ième fois (la première : debut) d'une
// répétition de l'agenda.
func niemeFois(rep string, debut time.Time, n int, lieu *time.Location) (time.Time, bool) {
	e := donnees.Evenement{Debut: debut.Unix(), Fin: debut.Unix() + 60, Repetition: rep}
	de, vu := debut, 0
	for tour := 0; tour < 100; tour++ {
		l := deplier(e, lieu, de, de.AddDate(3, 0, 0))
		avance := false
		for _, f := range l {
			if f[0].Before(de) {
				continue // déjà comptée
			}
			if vu++; vu == n {
				return f[0], true
			}
			de, avance = f[0].Add(time.Second), true
		}
		if !avance {
			return time.Time{}, false
		}
	}
	return time.Time{}, false
}

// joursTexte : « jours:1,3 ».
func joursTexte(j []int) string {
	s := make([]string, len(j))
	for i, n := range j {
		s[i] = strconv.Itoa(n)
	}
	return repetition.Jours + ":" + strings.Join(s, ",")
}

// lireICS : les événements du fichier qui touchent la période [depuis,
// jusqua], dans l'ordre. Les fois remplacées (RECURRENCE-ID) deviennent
// des événements à part, et la fois d'origine est retirée de la série.
func lireICS(r io.Reader, lieu *time.Location, depuis, jusqua time.Time) ([]evtExterne, error) {
	lignes, err := lignesICS(r)
	if err != nil {
		return nil, err
	}
	var tous []evtExterne
	var e *evtExterne
	var rrule string
	var dtend, duree *ligneICS
	profondeur := 0 // composant dans le VEVENT (VALARM) : ignoré
	for i := range lignes {
		l := lignes[i]
		switch {
		case l.nom == "BEGIN" && strings.EqualFold(l.valeur, "VEVENT"):
			e, rrule, dtend, duree, profondeur = &evtExterne{}, "", nil, nil, 0
			continue
		case e == nil:
			continue
		case l.nom == "BEGIN":
			profondeur++
			continue
		case l.nom == "END" && profondeur > 0:
			profondeur--
			continue
		case l.nom == "END" && strings.EqualFold(l.valeur, "VEVENT"):
			if finirICS(e, rrule, dtend, duree, lieu) {
				tous = append(tous, *e)
			}
			e = nil
			continue
		case profondeur > 0:
			continue
		}
		switch l.nom {
		case "UID":
			e.UID = strings.TrimSpace(l.valeur)
		case "SUMMARY":
			e.Titre = texteICS(l.valeur, icsTitreMax)
		case "LOCATION":
			e.Lieu = texteICS(l.valeur, icsLieuMax)
		case "DESCRIPTION":
			e.Note = texteICS(l.valeur, icsNoteMax)
		case "STATUS":
			e.annule = strings.EqualFold(strings.TrimSpace(l.valeur), "CANCELLED")
		case "DTSTART":
			if t, j, ok := dateICS(l, lieu); ok {
				e.Debut, e.Journee = t, j
			}
		case "DTEND":
			dtend = &lignes[i]
		case "DURATION":
			duree = &lignes[i]
		case "RRULE":
			rrule = l.valeur
		case "EXDATE":
			for _, v := range strings.Split(l.valeur, ",") {
				x := l
				x.valeur = v
				if t, _, ok := dateICS(x, lieu); ok {
					e.Exclus = append(e.Exclus, repetition.CleJour(t))
				}
			}
		case "RECURRENCE-ID":
			if t, _, ok := dateICS(l, lieu); ok {
				e.recurrence = repetition.CleJour(t)
			}
		}
	}
	// Fois remplacées ou annulées : retirées de leur série. Une série
	// réduite à sa première fois (règle trop compliquée) la perd si elle
	// a été déplacée (sinon elle serait là deux fois).
	series := map[string]int{}
	for i, x := range tous {
		if x.recurrence == "" && x.regle && x.UID != "" {
			series[x.UID] = i
		}
	}
	for _, x := range tous {
		if x.recurrence != "" {
			if i, ok := series[x.UID]; ok {
				if tous[i].Repetition != "" {
					tous[i].Exclus = append(tous[i].Exclus, x.recurrence)
				} else if x.recurrence == repetition.CleJour(tous[i].Debut) {
					tous[i].annule = true
				}
			}
		}
	}
	depuisCle := repetition.CleJour(depuis)
	var out []evtExterne
	for _, x := range tous {
		if x.annule || x.Debut.After(jusqua) {
			continue
		}
		if x.Repetition == "" && x.Fin.Before(depuis) {
			continue
		}
		if x.Repetition != "" && x.RepFin != "" && x.RepFin < depuisCle {
			continue
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Debut.Before(out[j].Debut) })
	if len(out) > icsMaxEvenements {
		out = out[:icsMaxEvenements]
	}
	return out, nil
}

// finirICS : calcule la fin et la répétition ; faux si l'événement est
// inutilisable (pas de début).
func finirICS(e *evtExterne, rrule string, dtend, duree *ligneICS, lieu *time.Location) bool {
	if e.Debut.IsZero() {
		return false
	}
	if e.Titre == "" {
		e.Titre = "(sans titre)"
	}
	// Fin : DTEND, sinon DURATION, sinon une journée ou l'heure de début.
	fin := e.Debut
	if e.Journee {
		fin = e.Debut.AddDate(0, 0, 1)
	}
	if dtend != nil {
		if t, _, ok := dateICS(*dtend, lieu); ok && t.After(e.Debut) {
			fin = t
		}
	} else if duree != nil {
		if d, ok := dureeICS(duree.valeur); ok && d > 0 {
			fin = e.Debut.Add(d)
			if e.Journee { // en jours de calendrier (changement d'heure : 23 ou 25 h)
				fin = e.Debut.AddDate(0, 0, int(d/(24*time.Hour))).Add(d % (24 * time.Hour))
			}
		}
	}
	if e.Journee {
		// Comme l'agenda : fin du dernier jour (DTEND est exclu).
		e.Debut = minuit(e.Debut)
		e.Fin = minuit(fin).Add(-time.Second)
		if !e.Fin.After(e.Debut) {
			e.Fin = e.Debut.AddDate(0, 0, 1).Add(-time.Second)
		}
	} else {
		e.Fin = fin
	}
	if rrule != "" && e.recurrence == "" {
		e.regle = true
		e.Repetition, e.RepFin = regleICS(rrule, e.Debut, lieu)
		// Une fois plus longue que l'écart entre deux fois : on ne garde
		// que la première (l'agenda refuse aussi ces répétitions).
		if e.Repetition != "" && e.Fin.Sub(e.Debut) > dureeMax(lireRegle(e.Repetition).Type)+time.Hour {
			e.Repetition, e.RepFin = "", ""
		}
	}
	if e.Repetition == "" {
		// Seule la première fois reste : annulée (EXDATE), plus rien.
		for _, x := range e.Exclus {
			if e.regle && x == repetition.CleJour(e.Debut) {
				e.annule = true
			}
		}
		e.Exclus = nil
	}
	return true
}
