// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Chacun son tour : les familles sont dans l'ordre, la première commence le
// jour « depuis ». Le tour avance d'une famille par jour de trajet, ou par
// semaine. Les jours sans école (vacances, fériés) ne comptent pas : personne
// ne perd ni ne gagne un tour. Le retour peut être fait par la famille
// suivante. Un seul trajet se change sans décaler la suite.

const (
	aller      = "aller"
	retour     = "retour"
	parSemaine = "semaine"
	parJour    = "jour"
	formatJour = "2006-01-02"
)

// trajet : un aller ou un retour, un jour donné.
type trajet struct {
	Jour, Sens, Heure string
	Qui               int64 // 0 : personne (pas de trajet)
	Nom               string
	Nous              bool
	Change            bool // changé pour cette fois
}

// Dite : « 15 h 30 » dans une phrase (dans la colonne des heures : 15:30).
func (t trajet) Dite() string { return appli.Heure(t.Heure) }

// plan : un covoiturage et ce qu'il faut pour calculer les tours.
type plan struct {
	donnees.Covoiturage
	Familles []donnees.CovoiturageFamille // dans l'ordre du tour
	fois     []donnees.CovoiturageFois
}

func (p *plan) famille(id int64) (donnees.CovoiturageFamille, bool) {
	if i := slices.IndexFunc(p.Familles, func(f donnees.CovoiturageFamille) bool { return f.ID == id }); i >= 0 {
		return p.Familles[i], true
	}
	return donnees.CovoiturageFamille{}, false
}

// aLieu : y a-t-il un trajet ce jour-là ?
func (p *plan) aLieu(j time.Time, conges map[string]string) bool {
	return strings.Contains(p.Jours, " "+strconv.Itoa(repetition.NumeroJour(j))+" ") && (p.Vacances == 1 || conges[j.Format(formatJour)] == "")
}

// trajets : ceux de [du, au[. conges : les jours sans école depuis le début
// du covoiturage.
func (p *plan) trajets(du, au time.Time, conges map[string]string) []trajet {
	n := len(p.Familles)
	j, err := time.ParseInLocation(formatJour, p.Depuis, du.Location())
	if n == 0 || err != nil {
		return nil
	}
	premier, fin := du.Format(formatJour), au.Format(formatJour)
	rang, lundi := -1, ""
	var out []trajet
	for ; j.Format(formatJour) < fin; j = j.AddDate(0, 0, 1) {
		if !p.aLieu(j, conges) {
			continue
		}
		if l := repetition.CleJour(repetition.Lundi(j)); p.Rotation != parSemaine || l != lundi {
			rang, lundi = rang+1, l
		}
		cle := j.Format(formatJour)
		if cle < premier {
			continue
		}
		if p.Aller != "" {
			out = append(out, p.trajet(cle, aller, p.Aller, rang%n))
		}
		if p.Retour != "" {
			r := rang
			if p.Aller != "" { // sans aller, « le retour par la suivante » ne veut rien dire
				r += int(p.Alterne)
			}
			out = append(out, p.trajet(cle, retour, p.Retour, r%n))
		}
	}
	return out
}

func (p *plan) trajet(jour, sens, heure string, rang int) trajet {
	t := trajet{Jour: jour, Sens: sens, Heure: heure, Qui: p.Familles[rang].ID}
	if i := slices.IndexFunc(p.fois, func(f donnees.CovoiturageFois) bool { return f.Jour == jour && f.Sens == sens }); i >= 0 {
		t.Qui, t.Change = p.fois[i].Qui.Int64, true
	}
	if f, ok := p.famille(t.Qui); ok {
		t.Nom, t.Nous = f.Nom, f.Nous == 1
	}
	return t
}

// repartir : le premier jour et l'ordre des familles pour que le tour continue
// à partir de maintenant, quand un réglage change ce qui a déjà été fait (une
// famille de plus ou de moins, d'autres jours). Celle dont c'est le tour le
// garde ; si elle s'en va, c'est la suivante. Sans cela, tout le tour serait
// recompté depuis le début : la famille de cette semaine et les trajets
// passés changeraient. ok : le tour repart.
func (p *plan) repartir(x donnees.Covoiturage, familles []donnees.CovoiturageFamille, auj time.Time, conges map[string]string) (string, []donnees.CovoiturageFamille, bool) {
	memes := slices.EqualFunc(p.Familles, familles, func(a, b donnees.CovoiturageFamille) bool { return a.ID == b.ID })
	if memes && x.Jours == p.Jours && x.Rotation == p.Rotation && x.Vacances == p.Vacances {
		return "", nil, false
	}
	depuis := auj
	if x.Rotation == parSemaine {
		depuis = repetition.Lundi(auj)
	}
	// Pas encore commencé, ou un autre premier jour choisi : rien à garder.
	jour := max(depuis.Format(formatJour), p.Depuis)
	if x.Depuis != p.Depuis || p.Depuis >= auj.Format(formatJour) {
		return "", nil, false
	}
	// À qui était-ce ? Sans les échanges d'un jour, ni le retour par la suivante.
	q := *p
	q.fois, q.Alterne = nil, 0
	l := q.trajets(depuis, auj.AddDate(0, 0, joursVus), conges)
	if len(l) == 0 {
		return "", nil, false
	}
	i := slices.IndexFunc(p.Familles, func(f donnees.CovoiturageFamille) bool { return f.ID == l[0].Qui })
	for k := range p.Familles {
		id := p.Familles[(i+k)%len(p.Familles)].ID
		if n := slices.IndexFunc(familles, func(f donnees.CovoiturageFamille) bool { return f.ID == id }); n >= 0 {
			return jour, append(slices.Clone(familles[n:]), familles[:n]...), true
		}
	}
	return "", nil, false
}

// ranger : les familles envoyées, dans l'ordre actuel du tour ; les nouvelles
// à la fin.
func (p *plan) ranger(familles []donnees.CovoiturageFamille) {
	rang := func(f donnees.CovoiturageFamille) int {
		if i := slices.IndexFunc(p.Familles, func(x donnees.CovoiturageFamille) bool { return x.ID == f.ID }); i >= 0 {
			return i
		}
		return len(p.Familles)
	}
	slices.SortStableFunc(familles, func(a, b donnees.CovoiturageFamille) int { return rang(a) - rang(b) })
	for i := range familles {
		familles[i].Rang = int64(i)
	}
}

// jourTrajets : les trajets d'un même jour.
type jourTrajets struct {
	Cle, Quand string
	Trajets    []trajet
}

func parJours(l []trajet, c *appli.Contexte) []jourTrajets {
	var out []jourTrajets
	for i, t := range l {
		if i == 0 || l[i-1].Jour != t.Jour {
			out = append(out, jourTrajets{Cle: t.Jour, Quand: appli.Quand(jourDe(t.Jour, c.Lieu), c.Maintenant())})
		}
		d := &out[len(out)-1]
		d.Trajets = append(d.Trajets, t)
	}
	return out
}

func jourDe(s string, lieu *time.Location) time.Time {
	j, _ := time.ParseInLocation(formatJour, s, lieu)
	return j
}

func minuit(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// plans : les covoiturages de la famille, avec leurs familles.
func (m *Module) plans(ctx context.Context, famille int64) ([]plan, error) {
	l, err := m.a.Q.CovoituragesFamille(ctx, famille)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	familles, err := m.a.Q.FamillesCovoiturages(ctx, famille)
	if err != nil {
		return nil, err
	}
	fois, err := m.a.Q.FoisCovoiturages(ctx, famille)
	if err != nil {
		return nil, err
	}
	out := make([]plan, len(l))
	for i, x := range l {
		out[i].Covoiturage = x
		for _, f := range familles {
			if f.CovoiturageID == x.ID {
				out[i].Familles = append(out[i].Familles, f)
			}
		}
		for _, f := range fois {
			if f.CovoiturageID == x.ID {
				out[i].fois = append(out[i].fois, f)
			}
		}
	}
	return out, nil
}

// conges : les jours sans école depuis le début du plus ancien covoiturage.
func (m *Module) conges(ctx context.Context, c *appli.Contexte, l []plan, au time.Time) (map[string]string, error) {
	debut := ""
	for _, p := range l {
		if p.Vacances == 0 && (debut == "" || p.Depuis < debut) {
			debut = p.Depuis
		}
	}
	if debut == "" || debut >= au.Format(formatJour) {
		return nil, nil
	}
	return m.a.Conges(ctx, c, jourDe(debut, c.Lieu), au)
}

// avecTrajets : un covoiturage et ses trajets d'une période.
type avecTrajets struct {
	plan
	Trajets []trajet
}

// periode : les trajets de toute la famille, de [du, au[ (seulement les
// covoiturages qui en ont).
func (m *Module) periode(ctx context.Context, c *appli.Contexte, du, au time.Time) ([]avecTrajets, error) {
	l, err := m.plans(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	conges, err := m.conges(ctx, c, l, au)
	if err != nil {
		return nil, err
	}
	var out []avecTrajets
	for _, p := range l {
		if t := p.trajets(du, au, conges); len(t) > 0 {
			out = append(out, avecTrajets{p, t})
		}
	}
	return out, nil
}

// aNous : « aller et retour », « aller », « retour » ou « » (pas notre tour).
func aNous(l []trajet) string {
	var s []string
	for _, t := range l {
		if t.Nous {
			s = append(s, t.Sens+" à "+t.Dite())
		}
	}
	return strings.Join(s, " et ")
}
