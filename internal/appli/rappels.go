// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"fmt"
	"html/template"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/donnees"
)

// Rappels : les dates à ne pas oublier (anniversaires, contrôle technique,
// vaccin du chien, fin d'un projet…). Chaque module fournit ses échéances ;
// l'accueil montre « À venir » (30 jours), et chaque matin une notification
// rappelle ce qui tombe aujourd'hui et dans 7 jours.

// Echeance : une date à venir.
type Echeance struct {
	Jour    time.Time // à minuit, dans le fuseau de la famille
	Titre   string    // « Anniversaire de Mamie (80 ans) »
	Emoji   string
	URL     string
	Module  string
	Parents bool  // module réservé aux parents (budget, abonnements) : rien pour les enfants
	Avant   int   // un rappel en plus, tant de jours avant (0 : seulement 7 jours avant et le jour même ; avantMax au plus)
	Pour    int64 // privée (abonnement ou projet privé) : ce membre seulement ; 0 : selon Parents
}

// PourMembre : ce membre voit-il cette échéance ?
func (e Echeance) PourMembre(membre int64, parent bool) bool {
	if e.Pour != 0 {
		return e.Pour == membre
	}
	return !e.Parents || parent
}

// EcheancesFunc : échéances d'un module pour une famille, du jour debut
// (inclus) au jour fin (exclu).
type EcheancesFunc func(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]Echeance, error)

// AjouterEcheances : le module fournit ses échéances.
func (a *App) AjouterEcheances(module string, f EcheancesFunc) { a.echeances[module] = f }

// moduleRappels : clé des notifications de rappel (page Moi › Notifications).
const moduleRappels = "rappels"

// PushParDefaut : modules qui notifient un nouveau membre.
const PushParDefaut = "agenda,taches,menus,enfants,sondages,cadeaux,voyages," + moduleRappels

// PushParDefautParent : ceux d'un nouveau parent (plus le résumé de la semaine).
const PushParDefautParent = PushParDefaut + ",fetes," + moduleSemaine

// pushParDefautRole : les notifications d'un nouveau membre selon son rôle.
func pushParDefautRole(role string) string {
	if role == RoleParent {
		return PushParDefautParent
	}
	return PushParDefaut
}

// lieuFamille : le fuseau de la famille.
func lieuFamille(f donnees.Famille) *time.Location {
	if l, err := time.LoadLocation(f.Fuseau); err == nil {
		return l
	}
	return time.UTC
}

// minuitDe : le jour t à 00:00.
func minuitDe(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// Echeances : les échéances des modules activés, triées par date.
func (a *App) Echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) []Echeance {
	actifs := map[string]bool{}
	for _, m := range splitModules(f.Modules) {
		actifs[m] = true
	}
	var out []Echeance
	for module, fn := range a.echeances {
		if module != "" && !actifs[module] { // « » : le socle, toujours là
			continue
		}
		l, err := fn(ctx, f, debut, fin)
		if err != nil {
			a.Journal.Error("échéances", "module", module, "erreur", err)
			continue
		}
		if def, ok := ModuleParCle(module); ok && def.Parents {
			for i := range l {
				l[i].Parents = true
			}
		}
		out = append(out, l...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Jour.Equal(out[j].Jour) {
			return out[i].Jour.Before(out[j].Jour)
		}
		return out[i].Titre < out[j].Titre
	})
	return out
}

func splitModules(s string) []string {
	var out []string
	debut := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			if i > debut {
				out = append(out, s[debut:i])
			}
			debut = i + 1
		}
	}
	return out
}

// Quand : « Aujourd'hui », « Demain », « Dans 5 jours », « Samedi 12 décembre ».
func Quand(jour, aujourdhui time.Time) string {
	// Arrondi : un jour de changement d'heure dure 23 ou 25 h.
	n := int(math.Round(minuitDe(jour).Sub(minuitDe(aujourdhui)).Hours() / 24))
	switch {
	case n == 0:
		return "Aujourd'hui"
	case n == 1:
		return "Demain"
	case n > 1 && n <= 7:
		return "Dans " + strconv.Itoa(n) + " jours"
	}
	return DateLongueAn(jour, aujourdhui)
}

type ligneAVenir struct {
	Echeance
	Quand  string
	Proche bool // aujourd'hui ou demain
}

// aVenirMax : lignes du bloc « À venir », repliées comprises.
const aVenirMax = 20

type blocAVenirDonnees struct {
	Lignes, Suite []ligneAVenir
	Total         int
}

// blocAVenir : bloc de l'accueil, les 30 prochains jours.
func (a *App) blocAVenir(ctx context.Context, c *Contexte) (template.HTML, error) {
	auj := minuitDe(c.Maintenant())
	var ech []Echeance
	for _, e := range a.Echeances(ctx, c.Famille, auj, auj.AddDate(0, 0, 31)) {
		if e.PourMembre(c.Membre.ID, c.EstParent()) && !c.Caches[e.Module] {
			ech = append(ech, e)
		}
	}
	if len(ech) == 0 {
		return "", nil
	}
	if len(ech) > aVenirMax {
		ech = ech[:aVenirMax]
	}
	// Les 3 premières lignes, et tout ce qui tombe aujourd'hui ou demain ; le
	// reste est replié (« Voir les 5 autres »).
	var d blocAVenirDonnees
	for i, e := range ech {
		l := ligneAVenir{Echeance: e, Quand: Quand(e.Jour, auj), Proche: e.Jour.Before(auj.AddDate(0, 0, 2))}
		if i < 3 || l.Proche {
			d.Lignes = append(d.Lignes, l)
		} else {
			d.Suite = append(d.Suite, l)
		}
	}
	// Une seule ligne cachée prendrait autant de place que son bouton.
	if len(d.Suite) == 1 {
		d.Lignes, d.Suite = append(d.Lignes, d.Suite...), nil
	}
	d.Total = len(ech)
	return a.RendreBloc("accueil", "a-venir", c, d)
}

// HeuresRappels : les heures proposées pour les rappels (Ma famille ›
// Réglages), dans le fuseau de la famille. 9 h si rien n'est choisi. La
// dernière laisse encore du temps avant finRattrapage.
var HeuresRappels = []int64{6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18}

// heureDeRappel : est-ce le moment des rappels pour cette famille ?
func heureDeRappel(f donnees.Famille, heure int) bool {
	return heure >= int(f.HeureRappels) && heure < finRattrapage
}

// finRattrapage : après cette heure, un rappel manqué n'est plus envoyé
// (pas de notification tard le soir).
const finRattrapage = 20

// rappelsQuotidiens : au démarrage puis à chaque heure pile, les familles
// pour qui l'heure choisie (9 h au départ) est passée et qui n'ont pas encore eu
// leurs rappels du jour reçoivent une notification pour ce qui tombe
// aujourd'hui et dans 7 jours. Le jour envoyé est noté en base : un serveur
// arrêté à cette heure rattrape à son retour, et rien n'est envoyé deux fois.
//
// Le résumé de la semaine (le dimanche à 18 h, semaine.go) et celui du soir
// (19 h, soir.go) suivent le même rythme.
func (a *App) rappelsQuotidiens(ctx context.Context) {
	a.envoyerRappelsA(ctx, time.Now(), true)
	a.envoyerSemaineA(ctx, time.Now(), true)
	a.envoyerSoirA(ctx, time.Now(), true)
	a.envoyerAlerte(ctx, time.Now())
	for {
		maintenant := time.Now()
		minuteur := time.NewTimer(maintenant.Truncate(time.Hour).Add(time.Hour).Sub(maintenant))
		select {
		case <-ctx.Done():
			minuteur.Stop()
			return
		case t := <-minuteur.C:
			a.envoyerRappelsA(ctx, t, true)
			a.envoyerSemaineA(ctx, t, true)
			a.envoyerSoirA(ctx, t, true)
			a.envoyerAlerte(ctx, t)
		}
	}
}

// cleRappels : nom de la ligne « rappels envoyés le » d'une famille (table serveur).
func cleRappels(famille int64) string { return "rappels:" + strconv.FormatInt(famille, 10) }

// EnvoyerRappels : les notifications de rappel du jour (toutes les familles).
func (a *App) EnvoyerRappels(ctx context.Context, maintenant time.Time) int {
	return a.envoyerRappelsA(ctx, maintenant, false)
}

// envoyerRappelsA : si aLHeure, seulement aux familles dont l'heure est
// passée et qui n'ont pas encore eu leurs rappels du jour.
func (a *App) envoyerRappelsA(ctx context.Context, maintenant time.Time, aLHeure bool) int {
	defer a.rattraper("rappels")
	if a.Push == nil {
		return 0
	}
	familles, err := a.Q.ToutesFamilles(ctx)
	if err != nil {
		a.Journal.Error("rappels : familles", "erreur", err)
		return 0
	}
	n := 0
	for _, f := range familles {
		var ancienJour []byte                                   // jour des derniers rappels, avant celui-ci (aLHeure)
		local := maintenant.Add(time.Minute).In(lieuFamille(f)) // minuteur un peu en avance : arrondi
		auj := minuitDe(local)
		if aLHeure {
			if !heureDeRappel(f, local.Hour()) {
				continue
			}
			jour := auj.Format("2006-01-02")
			dernier, err := a.Q.LireServeur(ctx, cleRappels(f.ID))
			if err == nil && string(dernier) == jour {
				continue // déjà envoyés aujourd'hui
			}
			ancienJour = dernier
			if err := a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleRappels(f.ID), Valeur: []byte(jour)}); err != nil {
				a.Journal.Error("rappels : jour non noté", "erreur", err)
				continue // plutôt aucun rappel que le même à chaque heure
			}
		}
		// Une seule notification par matin (sinon chacune remplace la
		// précédente à l'écran) : les parents ont tout, les autres membres
		// n'ont pas ce qui est réservé aux parents (abonnements…).
		var tous, parents []Echeance
		var lignesTous, lignesParents []string
		// Échéances privées (abonnement, projet privé) : à leur propriétaire
		// seulement, qui reçoit alors sa propre notification (les autres
		// lignes comprises).
		prives := map[int64][]Echeance{}
		lignesPrives := map[int64][]string{}
		nFamille := 0
		for _, periode := range [][2]int{{0, 1}, {7, 8}, {1, avantMax + 1}} {
			for _, e := range a.Echeances(ctx, f, auj.AddDate(0, 0, periode[0]), auj.AddDate(0, 0, periode[1])) {
				quand := "Aujourd'hui"
				switch periode[0] {
				case 7:
					quand = "Dans 7 jours"
				case 1: // celles qui demandent un rappel de plus, ce jour-là
					if e.Avant <= 0 || e.Avant == 7 || !minuitDe(e.Jour).Equal(auj.AddDate(0, 0, e.Avant)) {
						continue
					}
					quand = "Dans " + Pluriel(e.Avant, "jour", "jours")
				}
				ligne := fmt.Sprintf("%s %s : %s", e.Emoji, quand, e.Titre)
				nFamille++
				if e.Pour != 0 {
					prives[e.Pour], lignesPrives[e.Pour] = append(prives[e.Pour], e), append(lignesPrives[e.Pour], ligne)
					continue
				}
				parents, lignesParents = append(parents, e), append(lignesParents, ligne)
				if !e.Parents {
					tous, lignesTous = append(tous, e), append(lignesTous, ligne)
				}
			}
		}
		// Enfants à qui un parent a caché des modules (page Famille) : leur
		// notification à eux, sans les lignes de ces modules.
		caches := map[int64]map[string]bool{}
		if len(tous) > 0 || len(prives) > 0 {
			membres, err := a.Q.MembresDeFamille(ctx, f.ID)
			if err != nil {
				// Sans la liste, on ne sait pas quels modules sont cachés aux
				// enfants : rien pour cette famille ce tour-ci (plutôt que des
				// lignes de modules cachés). Le jour n'est pas gardé : un
				// prochain tour réessaie.
				a.Journal.Error("rappels : membres", "erreur", err)
				if aLHeure {
					if len(ancienJour) == 0 {
						ancienJour = []byte("aucun")
					}
					_ = a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: cleRappels(f.ID), Valeur: ancienJour})
				}
				continue
			}
			for _, mb := range membres {
				if mc := ModulesCaches(mb); mc != nil {
					caches[mb.ID] = mc
				}
			}
		}
		n += nFamille
		// Les membres qui ont des échéances privées : leur notification à eux.
		var avecPrives []int64
		for membre, l := range prives {
			mb, err := a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: membre, FamilleID: f.ID})
			if err != nil || mb.Actif == 0 {
				continue
			}
			ech, lignes := append(append([]Echeance{}, l...), tous...), append(append([]string{}, lignesPrives[membre]...), lignesTous...)
			if mb.Role == RoleParent {
				ech, lignes = append(append([]Echeance{}, l...), parents...), append(append([]string{}, lignesPrives[membre]...), lignesParents...)
			}
			avecPrives = append(avecPrives, membre)
			if ech, lignes = sansCaches(ech, lignes, caches[membre]); len(ech) == 0 {
				continue
			}
			texte, url := texteRappels(ech, lignes)
			a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleRappels, texte: texte, url: url, pour: []int64{membre}, valide: FinDeJour(local)})
		}
		for membre, mc := range caches {
			if slices.Contains(avecPrives, membre) {
				continue // déjà fait plus haut
			}
			avecPrives = append(avecPrives, membre) // pas la notification commune
			if ech, lignes := sansCaches(tous, lignesTous, mc); len(ech) > 0 {
				texte, url := texteRappels(ech, lignes)
				a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleRappels, texte: texte, url: url, pour: []int64{membre}, valide: FinDeJour(local)})
			}
		}
		if len(parents) > 0 {
			texte, url := texteRappels(parents, lignesParents)
			a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleRappels, texte: texte, url: url, parents: true, sauf: avecPrives, valide: FinDeJour(local)})
		}
		if len(tous) > 0 {
			texte, url := texteRappels(tous, lignesTous)
			a.Push.annoncerEnAttendant(ctx, annonce{famille: f.ID, module: moduleRappels, texte: texte, url: url, sansParents: true, sauf: avecPrives, valide: FinDeJour(local)})
		}
	}
	if n > 0 {
		a.Journal.Info("rappels envoyés", "nombre", n)
	}
	return n
}

// sansCaches : les échéances (et leurs lignes) sans celles des modules
// cachés à un enfant.
func sansCaches(ech []Echeance, lignes []string, caches map[string]bool) ([]Echeance, []string) {
	if len(caches) == 0 {
		return ech, lignes
	}
	var e2 []Echeance
	var l2 []string
	for i, e := range ech {
		if !caches[e.Module] {
			e2, l2 = append(e2, e), append(l2, lignes[i])
		}
	}
	return e2, l2
}

// avantMax : le plus tôt qu'une échéance peut demander un rappel (Avant).
const avantMax = 60

// lignesMatin : lignes montrées au plus dans la notification du matin.
const lignesMatin = 12

// texteRappels : le texte de la notification du matin (une ligne par
// rappel) et la page ouverte au toucher : celle de l'échéance s'il n'y en a
// qu'une, l'accueil (« À venir ») sinon.
func texteRappels(ech []Echeance, lignes []string) (string, string) {
	if len(ech) == 1 {
		url := ech[0].URL
		if url == "" {
			url = "/"
		}
		return lignes[0], url
	}
	// Trop de lignes : les premières, l'accueil a tout.
	if n := len(lignes) - lignesMatin; n > 1 {
		return strings.Join(lignes[:lignesMatin], "\n") + "\n… et " + strconv.Itoa(n) + " autres", "/"
	}
	return strings.Join(lignes, "\n"), "/"
}
