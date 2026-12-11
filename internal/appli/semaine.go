// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Résumé de la semaine : le dimanche à 18 h (heure de la famille), une
// notification pour la semaine qui vient (lundi à dimanche) :
//
//	📅 Ta semaine : 4 événements, 3 repas à prévoir
//	🎂 Mercredi : Anniversaire de Paul
//
// Construit comme le rappel du matin (rappels.go) : les échéances des
// modules (Echeances), plus une petite phrase de chaque module qui en
// fournit une (AjouterSemaine). Chaque membre a SA notification, calculée
// avec ses droits : modules réservés aux parents, échéances privées,
// modules cachés à un enfant. Elle se tait pendant ses heures calmes
// (rien d'urgent). Le jour envoyé est noté en base (table serveur) : un
// serveur arrêté à 18 h rattrape à son retour, jusqu'à 21 h, et rien n'est
// envoyé deux fois.

// moduleSemaine : clé de la notification (page Moi › Notifications).
const moduleSemaine = "semaine"

// heureSemaine : l'heure du résumé, le dimanche (heure de la famille).
const heureSemaine = 18

// finSemaine : après cette heure, un résumé manqué n'est plus envoyé.
const finSemaine = 21

// echeancesSemaineMax : échéances nommées dans le résumé (les autres : « … et 2 autres »).
const echeancesSemaineMax = 4

// SemaineFunc : la phrase d'un module pour la semaine [debut, fin[ de ce
// membre (« 4 événements », « 3 repas à prévoir ») ; vide : rien à dire.
type SemaineFunc func(ctx context.Context, c *Contexte, debut, fin time.Time) (string, error)

type partSemaine struct {
	module string
	ordre  int
	f      SemaineFunc
}

// AjouterSemaine : le module ajoute sa phrase au résumé de la semaine
// (ordre : place dans la phrase, les plus petits d'abord).
func (a *App) AjouterSemaine(module string, ordre int, f SemaineFunc) {
	a.semaines = append(a.semaines, partSemaine{module: module, ordre: ordre, f: f})
	sort.SliceStable(a.semaines, func(i, j int) bool { return a.semaines[i].ordre < a.semaines[j].ordre })
}

// cleSemaine : nom de la ligne « résumé envoyé le » d'une famille (table serveur).
func cleSemaine(famille int64) string { return "semaine:" + strconv.FormatInt(famille, 10) }

// TexteSemaine : le texte du résumé pour ce membre (vide : rien à dire).
// ech : les échéances de la famille pour la semaine (lues une fois).
func (a *App) TexteSemaine(ctx context.Context, c *Contexte, debut, fin time.Time, ech []Echeance) string {
	var morceaux []string
	for _, p := range a.semaines {
		if !c.Voit(p.module) { // désactivé, caché à cet enfant ou réservé aux parents
			continue
		}
		s, err := p.f(ctx, c, debut, fin)
		if err != nil {
			a.Journal.Error("résumé de la semaine", "module", p.module, "erreur", err)
			continue
		}
		if s != "" {
			morceaux = append(morceaux, s)
		}
	}
	var lignes []string
	reste := 0
	for _, e := range ech {
		if !e.PourMembre(c.Membre.ID, c.EstParent()) || c.Caches[e.Module] {
			continue
		}
		if len(lignes) == echeancesSemaineMax {
			reste++
			continue
		}
		j := JourFR(e.Jour)
		lignes = append(lignes, e.Emoji+" "+strings.ToUpper(j[:1])+j[1:]+" : "+e.Titre)
	}
	if len(morceaux) == 0 && len(lignes) == 0 {
		return ""
	}
	t := "📅 Ta semaine"
	if len(morceaux) > 0 {
		t += " : " + strings.Join(morceaux, ", ")
	}
	if reste > 0 {
		lignes = append(lignes, "… et "+Pluriel(reste, "autre", "autres"))
	}
	if len(lignes) > 0 {
		t += "\n" + strings.Join(lignes, "\n")
	}
	return t
}

// EnvoyerSemaine : le résumé de la semaine à toutes les familles, tout de
// suite (tests ; en service, voir rappelsQuotidiens).
func (a *App) EnvoyerSemaine(ctx context.Context, maintenant time.Time) int {
	return a.envoyerSemaineA(ctx, maintenant, false)
}

// envoyerSemaineA : si seulDimanche, seulement aux familles pour qui c'est
// dimanche entre 18 h et 21 h et qui n'ont pas encore eu leur résumé.
// Renvoie le nombre de notifications mises en file.
func (a *App) envoyerSemaineA(ctx context.Context, maintenant time.Time, seulDimanche bool) int {
	defer a.rattraper("résumé de la semaine")
	if a.Push == nil {
		return 0
	}
	familles, err := a.Q.ToutesFamilles(ctx)
	if err != nil {
		a.Journal.Error("résumé de la semaine : familles", "erreur", err)
		return 0
	}
	n := 0
	for _, f := range familles {
		local := maintenant.Add(time.Minute).In(lieuFamille(f)) // minuteur un peu en avance : arrondi
		auj := minuitDe(local)
		if seulDimanche {
			if local.Weekday() != time.Sunday || local.Hour() < heureSemaine || local.Hour() >= finSemaine {
				continue
			}
			jour := auj.Format("2006-01-02")
			if dernier, err := a.Q.LireServeur(ctx, cleSemaine(f.ID)); err == nil && string(dernier) == jour {
				continue // déjà envoyé ce dimanche
			}
			if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleSemaine(f.ID), Valeur: []byte(jour)}); err != nil {
				a.Journal.Error("résumé de la semaine : jour non noté", "erreur", err)
				continue // plutôt aucun résumé que le même à chaque heure
			}
		}
		// La semaine qui vient : de lundi (demain, le dimanche) à dimanche.
		debut := auj.AddDate(0, 0, 1)
		if auj.Weekday() != time.Sunday {
			debut = repetition.Lundi(auj).AddDate(0, 0, 7)
		}
		fin := debut.AddDate(0, 0, 7)
		membres, err := a.Q.MembresDeFamille(ctx, f.ID)
		if err != nil {
			a.Journal.Error("résumé de la semaine : membres", "erreur", err)
			continue
		}
		var ech []Echeance
		lues := false
		for _, mb := range membres {
			if !contient(strings.Split(mb.PushModules, ","), moduleSemaine) {
				continue // résumé coupé dans Moi › Notifications
			}
			if !lues {
				ech, lues = a.Echeances(ctx, f, debut, fin), true
			}
			c := a.NouveauContexte(mb, f, "", nil)
			texte := a.TexteSemaine(ctx, c, debut, fin, ech)
			if texte == "" {
				continue
			}
			url := "/"
			if c.Voit("agenda") {
				url = "/agenda?date=" + repetition.CleJour(debut)
			}
			a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleSemaine, texte: texte, url: url,
				pour: []int64{mb.ID}, toujours: true})
			n++
		}
	}
	if n > 0 {
		a.Journal.Info("résumés de la semaine envoyés", "nombre", n)
	}
	return n
}
