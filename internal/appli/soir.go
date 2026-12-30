// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/donnees"
)

// Résumé du soir : à 19 h (heure de la famille), une seule notification
// avec le programme du lendemain :
//
//	🌙 Demain, mercredi 23 décembre
//	🎒 Léa : 8 h 30 – 16 h 30
//	🗓️ 14 h 00 · Dentiste (Léa)
//	✅ Poubelles
//
// Au choix : personne ne le reçoit tant qu'il ne l'a pas demandé dans Moi ›
// Notifications. Construit comme le résumé de la semaine (semaine.go) :
// chaque membre a le sien, avec ses droits ; rien pendant ses heures calmes ;
// un serveur arrêté à 19 h rattrape jusqu'à 21 h ; jamais deux fois.

// moduleSoir : clé de la notification (page Moi › Notifications).
const moduleSoir = "soir"

const (
	heureSoir = 19
	finSoir   = 21 // après cette heure, un résumé manqué n'est plus envoyé
	// lignesSoirMax : lignes du résumé (les autres : « … et 2 autres »).
	lignesSoirMax = 9
)

// notificationsAPart : celles qui ne sont pas un module du catalogue.
var notificationsAPart = []string{moduleRappels, moduleSemaine, moduleSoir}

// DemainFunc : les lignes d'un module pour le jour [debut, fin[ de ce membre
// (« ✅ Poubelles »).
type DemainFunc func(ctx context.Context, c *Contexte, debut, fin time.Time) ([]string, error)

type partDemain struct {
	module string
	ordre  int
	f      DemainFunc
}

// AjouterDemain : le module ajoute ses lignes au résumé du soir (les plus
// petits ordres d'abord).
func (a *App) AjouterDemain(module string, ordre int, f DemainFunc) {
	a.demains = append(a.demains, partDemain{module: module, ordre: ordre, f: f})
	sort.SliceStable(a.demains, func(i, j int) bool { return a.demains[i].ordre < a.demains[j].ordre })
}

func cleSoir(famille int64) string { return "soir:" + strconv.FormatInt(famille, 10) }

// TexteSoir : le programme du jour qui commence à debut, pour ce membre
// (vide : rien de prévu, donc pas de notification).
func (a *App) TexteSoir(ctx context.Context, c *Contexte, debut time.Time, ech []Echeance) string {
	fin := debut.AddDate(0, 0, 1)
	var lignes []string
	for _, p := range a.demains {
		if !c.Voit(p.module) {
			continue
		}
		l, err := p.f(ctx, c, debut, fin)
		if err != nil {
			a.Journal.Error("résumé du soir", "module", p.module, "erreur", err)
			continue
		}
		lignes = append(lignes, l...)
	}
	for _, e := range ech {
		// Les échéances de l'agenda sont ses événements : déjà écrits.
		if e.Module == "agenda" || !e.PourMembre(c.Membre.ID, c.EstParent()) || c.Caches[e.Module] {
			continue
		}
		lignes = append(lignes, e.Emoji+" "+e.Titre)
	}
	if len(lignes) == 0 {
		return ""
	}
	if reste := len(lignes) - lignesSoirMax; reste > 0 {
		lignes = append(lignes[:lignesSoirMax:lignesSoirMax], "… et "+Pluriel(reste, "autre", "autres"))
	}
	return "🌙 Demain, " + Minuscule(DateLongue(debut)) + "\n" + strings.Join(lignes, "\n")
}

// EnvoyerSoir : le résumé du soir tout de suite (tests ; en service, voir
// rappelsQuotidiens).
func (a *App) EnvoyerSoir(ctx context.Context, maintenant time.Time) int {
	return a.envoyerSoirA(ctx, maintenant, false)
}

// envoyerSoirA : si seulSoir, seulement aux familles pour qui il est entre
// 19 h et 21 h et qui ne l'ont pas encore eu ce soir. Renvoie le nombre de
// notifications mises en file.
func (a *App) envoyerSoirA(ctx context.Context, maintenant time.Time, seulSoir bool) int {
	defer a.rattraper("résumé du soir")
	if a.Push == nil {
		return 0
	}
	familles, err := a.Q.ToutesFamilles(ctx)
	if err != nil {
		a.Journal.Error("résumé du soir : familles", "erreur", err)
		return 0
	}
	n := 0
	for _, f := range familles {
		local := maintenant.Add(time.Minute).In(lieuFamille(f)) // minuteur un peu en avance : arrondi
		if seulSoir && (local.Hour() < heureSoir || local.Hour() >= finSoir) {
			continue
		}
		membres, err := a.Q.MembresDeFamille(ctx, f.ID)
		if err != nil {
			a.Journal.Error("résumé du soir : membres", "erreur", err)
			continue
		}
		var pour []donnees.Membre
		for _, mb := range membres {
			if contient(strings.Split(mb.PushModules, ","), moduleSoir) {
				pour = append(pour, mb)
			}
		}
		if len(pour) == 0 {
			continue // personne ne l'a demandé
		}
		auj := minuitDe(local)
		if seulSoir {
			jour := auj.Format("2006-01-02")
			if dernier, err := a.Q.LireServeur(ctx, cleSoir(f.ID)); err == nil && string(dernier) == jour {
				continue // déjà envoyé ce soir
			}
			if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleSoir(f.ID), Valeur: []byte(jour)}); err != nil {
				a.Journal.Error("résumé du soir : jour non noté", "erreur", err)
				continue // plutôt aucun résumé que le même à chaque heure
			}
		}
		debut := auj.AddDate(0, 0, 1)
		ech := a.Echeances(ctx, f, debut, debut.AddDate(0, 0, 1))
		for _, mb := range pour {
			c := a.NouveauContexte(mb, f, "", nil)
			texte := a.TexteSoir(ctx, c, debut, ech)
			if texte == "" {
				continue
			}
			url := "/"
			if c.Voit("agenda") {
				url = "/agenda?date=" + debut.Format("2006-01-02")
			}
			a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleSoir, texte: texte, url: url,
				pour: []int64{mb.ID}, toujours: true, valide: FinDeJour(local)})
			n++
		}
	}
	if n > 0 {
		a.Journal.Info("résumés du soir envoyés", "nombre", n)
	}
	return n
}
