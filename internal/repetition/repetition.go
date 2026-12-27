// SPDX-License-Identifier: GPL-3.0-or-later

// Package repetition : règle de répétition d'une tâche (une fois, chaque
// jour, certains jours, chaque semaine), commune aux tâches ménagères et à
// l'espace enfants.
//
// Format en base (texte court) :
//
//	""              une fois
//	"jour"          chaque jour
//	"jours:1,3,5"   certains jours (1 = lundi … 7 = dimanche)
//	"semaine"       une fois par semaine (n'importe quel jour)
//	"2semaines"     une fois toutes les deux semaines
//	"mois"          une fois par mois
//
// Règles datées (tâches seulement ; la date de fin est celle à partir de
// laquelle la règle compte) :
//
//	"lemois:15:2026-12-21"   le 15 de chaque mois (31 : le dernier jour)
//	"tous:10j:2026-12-21"    tous les 10 jours (j, s : semaines, m : mois)
//	"apres:3m:2026-12-21"    3 mois après la dernière fois
package repetition

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Types de règle.
const (
	Unique  = ""
	Jour    = "jour"
	Jours   = "jours"
	Semaine = "semaine"
	// DeuxSemaines : une fois dans chaque période de deux semaines (comptées
	// à partir du lundi 1er janvier 2024 : les mêmes pour toute la famille).
	DeuxSemaines = "2semaines"
	Mois         = "mois"
	// Règles datées : une période commence un jour précis et dure jusqu'à la
	// suivante. Pas faite ce jour-là, la tâche est en retard.
	JourDuMois = "lemois"
	Tous       = "tous"
	// Apres : l'échéance dépend de la dernière fois où la tâche a été faite,
	// que cette page ne connaît pas (voir internal/taches/echeance.go).
	Apres = "apres"
)

// Unités de « tous les… » et « … après la dernière fois ».
const (
	UniteJours    = "j"
	UniteSemaines = "s"
	UniteMois     = "m"
)

// uniteMax : le plus grand nombre accepté pour chaque unité.
var uniteMax = map[string]int{UniteJours: 365, UniteSemaines: 52, UniteMois: 60}

// origineQuinzaines : premier lundi des périodes de deux semaines.
var origineQuinzaines = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// CleUnique : clé de l'occurrence d'une tâche « une fois ».
const CleUnique = "unique"

// Regle : une règle de répétition.
type Regle struct {
	Type  string
	Jours [8]bool // index 1 (lundi) à 7 (dimanche)
	// Règles datées : le jour du mois ou le nombre d'unités, l'unité, et le
	// jour à partir duquel la règle compte (« 2026-12-21 »).
	N      int
	Unite  string
	Depuis string
}

// NomsJours : initiales des jours, de lundi à dimanche.
var NomsJours = []string{"", "Lun", "Mar", "Mer", "Jeu", "Ven", "Sam", "Dim"}

// Lire décode une règle (une règle abîmée vaut « une fois »).
func Lire(s string) Regle {
	switch {
	case s == Jour || s == Semaine || s == DeuxSemaines || s == Mois:
		return Regle{Type: s}
	case strings.HasPrefix(s, Jours+":"):
		r := Regle{Type: Jours}
		for _, j := range strings.Split(strings.TrimPrefix(s, Jours+":"), ",") {
			if n, err := strconv.Atoi(j); err == nil && n >= 1 && n <= 7 {
				r.Jours[n] = true
			}
		}
		if r.String() == Jours+":" {
			return Regle{}
		}
		return r
	case strings.HasPrefix(s, JourDuMois+":"), strings.HasPrefix(s, Tous+":"), strings.HasPrefix(s, Apres+":"):
		m := strings.Split(s, ":")
		if len(m) != 3 {
			return Regle{}
		}
		r := Regle{Type: m[0], Depuis: m[2]}
		n := m[1]
		if r.Type != JourDuMois && n != "" {
			n, r.Unite = n[:len(n)-1], n[len(n)-1:]
		}
		r.N, _ = strconv.Atoi(n)
		if !r.datee() {
			return Regle{}
		}
		return r
	}
	return Regle{}
}

// Datee : la règle a des jours précis (le 15 du mois, tous les 10 jours…).
func (r Regle) Datee() bool { return r.Type == JourDuMois || r.Type == Tous || r.Type == Apres }

// datee : une règle datée dont les valeurs sont permises.
func (r Regle) datee() bool {
	if _, err := time.Parse(formatJour, r.Depuis); err != nil {
		return false
	}
	if r.Type == JourDuMois {
		return r.N >= 1 && r.N <= 31
	}
	return r.N >= 1 && r.N <= uniteMax[r.Unite]
}

// String : la règle au format de la base.
func (r Regle) String() string {
	switch r.Type {
	case Jours:
	case JourDuMois:
		return r.Type + ":" + strconv.Itoa(r.N) + ":" + r.Depuis
	case Tous, Apres:
		return r.Type + ":" + strconv.Itoa(r.N) + r.Unite + ":" + r.Depuis
	default:
		return r.Type
	}
	var l []string
	for i := 1; i <= 7; i++ {
		if r.Jours[i] {
			l = append(l, strconv.Itoa(i))
		}
	}
	return Jours + ":" + strings.Join(l, ",")
}

// Texte : la règle en français (« Chaque jour », « Lun, Mer »).
func (r Regle) Texte() string {
	switch r.Type {
	case Jour:
		return "Chaque jour"
	case Semaine:
		return "Chaque semaine"
	case DeuxSemaines:
		return "Toutes les 2 semaines"
	case Mois:
		return "Chaque mois"
	case JourDuMois:
		switch r.N {
		case 1:
			return "Le 1er du mois"
		case 31:
			return "Le dernier jour du mois"
		}
		return "Le " + strconv.Itoa(r.N) + " du mois"
	case Tous:
		switch {
		case r.N == 1 && r.Unite == UniteSemaines:
			return "Toutes les semaines"
		case r.N == 1:
			return "Tous les " + nomsUnites[r.Unite][1]
		case r.Unite == UniteSemaines:
			return "Toutes les " + strconv.Itoa(r.N) + " semaines"
		}
		return "Tous les " + strconv.Itoa(r.N) + " " + nomsUnites[r.Unite][1]
	case Apres:
		nom := nomsUnites[r.Unite][1]
		if r.N == 1 {
			nom = nomsUnites[r.Unite][0]
		}
		return strconv.Itoa(r.N) + " " + nom + " après la dernière fois"
	case Jours:
		var l []string
		for i := 1; i <= 7; i++ {
			if r.Jours[i] {
				l = append(l, NomsJours[i])
			}
		}
		if len(l) == 5 && !r.Jours[6] && !r.Jours[7] {
			return "En semaine"
		}
		return strings.Join(l, ", ")
	}
	return "Une fois"
}

// nomsUnites : singulier et pluriel.
var nomsUnites = map[string][2]string{
	UniteJours: {"jour", "jours"}, UniteSemaines: {"semaine", "semaines"}, UniteMois: {"mois", "mois"},
}

// Repete : la tâche revient-elle ?
func (r Regle) Repete() bool { return r.Type != Unique }

// NumeroJour : 1 (lundi) à 7 (dimanche).
func NumeroJour(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 7
	}
	return int(t.Weekday())
}

// Lundi : le lundi de la semaine du jour t (à minuit).
func Lundi(t time.Time) time.Time {
	j := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return j.AddDate(0, 0, -(NumeroJour(j) - 1))
}

// CleJour : « 2026-11-22 ».
func CleJour(t time.Time) string { return t.Format(formatJour) }

const formatJour = "2006-01-02"

// Occurrence : la tâche est-elle à faire le jour t, et sous quelle clé ?
// (la clé identifie l'occurrence : un même jour, une même semaine…).
func (r Regle) Occurrence(t time.Time) (cle string, aFaire bool) {
	switch r.Type {
	case Jour:
		return CleJour(t), true
	case Jours:
		return CleJour(t), r.Jours[NumeroJour(t)]
	case Semaine:
		return "s" + CleJour(Lundi(t)), true
	case DeuxSemaines:
		return "q" + CleJour(DebutQuinzaine(t)), true
	case Mois:
		return "m" + t.Format("2006-01"), true
	case JourDuMois, Tous:
		// La période ouverte le dernier jour prévu, jusqu'au suivant.
		debut, ok := r.Debut(t)
		if !ok {
			return "", false // pas encore commencée
		}
		return r.CleDebut(debut), true
	case Apres:
		return "", false // voir Apres
	}
	return CleUnique, true
}

// CleDebut : clé de l'occurrence d'une règle datée qui commence ce jour-là.
func (r Regle) CleDebut(debut time.Time) string {
	if r.Type == JourDuMois {
		return "l" + CleJour(debut)
	}
	return "t" + CleJour(debut)
}

// AjouterMois : n mois plus tard, en restant dans le bon mois (31 janvier +
// 1 mois = 28 février, pas 3 mars). L'heure est mise à minuit.
func AjouterMois(t time.Time, n int) time.Time {
	premier := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	return premier.AddDate(0, 0, min(t.Day(), premier.AddDate(0, 1, -1).Day())-1)
}

// Plus : le jour t plus k fois l'intervalle de la règle (Tous, Apres).
func (r Regle) Plus(t time.Time, k int) time.Time {
	switch r.Unite {
	case UniteMois:
		return AjouterMois(t, k*r.N)
	case UniteSemaines:
		return minuit(t).AddDate(0, 0, 7*k*r.N)
	}
	return minuit(t).AddDate(0, 0, k*r.N)
}

func minuit(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// Premier : le jour à partir duquel la règle compte, à minuit dans le
// fuseau de t.
func (r Regle) Premier(t time.Time) time.Time {
	d, err := time.ParseInLocation(formatJour, r.Depuis, t.Location())
	if err != nil {
		return minuit(t)
	}
	return d
}

// rangTous : combien d'intervalles entiers entre le premier jour et t
// (règle Tous ; t n'est pas avant le premier jour).
func (r Regle) rangTous(t time.Time) int {
	premier := r.Premier(t)
	if r.Unite != UniteMois {
		n := r.N
		if r.Unite == UniteSemaines {
			n *= 7
		}
		return int(joursDepuisOrigine(t)-joursDepuisOrigine(premier)) / n
	}
	k := ((t.Year()-premier.Year())*12 + int(t.Month()) - int(premier.Month())) / r.N
	if k > 0 && r.Plus(premier, k).After(t) {
		k--
	}
	return k
}

// dansLeMois : le jour N du mois de t (le dernier jour d'un mois plus court).
func (r Regle) dansLeMois(t time.Time, mois int) time.Time {
	premier := time.Date(t.Year(), t.Month()+time.Month(mois), 1, 0, 0, 0, 0, t.Location())
	return premier.AddDate(0, 0, min(r.N, premier.AddDate(0, 1, -1).Day())-1)
}

// Debut : le dernier jour prévu, au plus tard t (règles JourDuMois et Tous) ;
// faux si la règle n'a pas encore commencé.
func (r Regle) Debut(t time.Time) (time.Time, bool) {
	premier := r.Premier(t)
	if t.Before(premier) {
		return time.Time{}, false
	}
	if r.Type == Tous {
		return r.Plus(premier, r.rangTous(t)), true
	}
	d := r.dansLeMois(t, 0)
	if d.After(t) {
		d = r.dansLeMois(t, -1)
	}
	return d, !d.Before(premier)
}

// Suivant : le prochain jour prévu après t (règles JourDuMois et Tous).
func (r Regle) Suivant(t time.Time) time.Time {
	premier := r.Premier(t)
	if r.Type == Tous {
		if t.Before(premier) {
			return premier
		}
		return r.Plus(premier, r.rangTous(t)+1)
	}
	if t.Before(premier) {
		// Le premier jour prévu, premier compris.
		if d := r.dansLeMois(premier, 0); !d.Before(premier) {
			return d
		}
		return r.dansLeMois(premier, 1)
	}
	if d := r.dansLeMois(t, 0); d.After(t) {
		return d
	}
	return r.dansLeMois(t, 1)
}

// joursDepuisOrigine : jours entre l'origine (lundi 1er janvier 2024) et le
// jour t, comptés sur les dates (un changement d'heure ne décale rien).
func joursDepuisOrigine(t time.Time) int64 {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int64(d.Sub(origineQuinzaines) / (24 * time.Hour)) // toujours des jours entiers (UTC)
}

// Numero : le rang de l'occurrence du jour t (0, 1, 2…), qui sert au tour
// de rôle : l'occurrence n revient au membre n modulo leur nombre. Calculé
// sur le calendrier (pas de tâche de fond, le même pour tout le monde).
func (r Regle) Numero(t time.Time) int64 {
	jours := joursDepuisOrigine(t)
	semaines := jours / 7
	if jours < 0 {
		semaines = (jours - 6) / 7
	}
	switch r.Type {
	case Jour:
		return jours
	case Jours:
		// Chaque semaine compte autant d'occurrences que de jours cochés.
		var n, rang int64
		for i := 1; i <= 7; i++ {
			if r.Jours[i] {
				if i < NumeroJour(t) {
					rang++
				}
				n++
			}
		}
		return semaines*n + rang
	case Semaine:
		return semaines
	case DeuxSemaines:
		return semaines / 2
	case Mois:
		return int64(t.Year())*12 + int64(t.Month())
	case JourDuMois:
		if d, ok := r.Debut(t); ok {
			t = d
		} else {
			t = r.Suivant(t)
		}
		return int64(t.Year())*12 + int64(t.Month())
	case Tous:
		if t.Before(r.Premier(t)) {
			return 0
		}
		return int64(r.rangTous(t))
	}
	return 0
}

// DebutQuinzaine : le lundi qui ouvre la période de deux semaines du jour t.
func DebutQuinzaine(t time.Time) time.Time {
	lundi := Lundi(t)
	// Nombre de jours depuis l'origine, compté sur les dates (pas sur les
	// heures : un changement d'heure ne décale rien).
	jours := int(time.Date(lundi.Year(), lundi.Month(), lundi.Day(), 0, 0, 0, 0, time.UTC).Sub(origineQuinzaines).Hours() / 24)
	if (jours/7)%2 != 0 {
		lundi = lundi.AddDate(0, 0, -7)
	}
	return lundi
}

// DepuisFormulaire lit les champs « repetition » (unique, jour, jours,
// semaine, 2semaines, mois) et « jour1 » … « jour7 » d'un formulaire.
func DepuisFormulaire(v url.Values) (Regle, error) {
	switch t := v.Get("repetition"); t {
	case "", "unique":
		return Regle{}, nil
	case Jour, Semaine, DeuxSemaines, Mois:
		return Regle{Type: t}, nil
	case Jours:
		r := Regle{Type: Jours}
		n := 0
		for i := 1; i <= 7; i++ {
			if v.Get("jour"+strconv.Itoa(i)) == "1" {
				r.Jours[i] = true
				n++
			}
		}
		if n == 0 {
			return Regle{}, errors.New("Choisissez au moins un jour.")
		}
		return r, nil
	}
	return Regle{}, errors.New("Répétition inconnue.")
}

// DepuisFormulaireLibre : comme DepuisFormulaire, avec les règles datées
// des tâches : « lemois » (champ jour_mois), « tous » (tous_n, tous_unite) et
// « apres » (apres_n, apres_unite), à partir du jour « a_partir ». Vide : la
// date de l'ancienne règle si elle n'a pas changé, sinon aujourd'hui.
func DepuisFormulaireLibre(v url.Values, ancienne Regle, aujourdhui string) (Regle, error) {
	r := Regle{Type: v.Get("repetition")}
	switch r.Type {
	case JourDuMois:
		r.N, _ = strconv.Atoi(v.Get("jour_mois"))
	case Tous, Apres:
		r.N, _ = strconv.Atoi(v.Get(r.Type + "_n"))
		r.Unite = v.Get(r.Type + "_unite")
	default:
		return DepuisFormulaire(v)
	}
	if r.Type != JourDuMois {
		r.Depuis = v.Get("a_partir")
	}
	if r.Depuis == "" {
		r.Depuis = aujourdhui
		if ancienne.Type == r.Type && ancienne.N == r.N && ancienne.Unite == r.Unite {
			r.Depuis = ancienne.Depuis
		}
	}
	if d, err := time.Parse(formatJour, r.Depuis); err != nil || d.Year() < 2000 || d.Year() > 2200 {
		return Regle{}, errors.New("Date de début illisible.")
	}
	if !r.datee() {
		if r.Type == JourDuMois {
			return Regle{}, errors.New("Jour du mois : entre 1 et 31.")
		}
		return Regle{}, errors.New("Répétition : un nombre entre 1 et 365 jours, 52 semaines ou 60 mois.")
	}
	return r, nil
}
