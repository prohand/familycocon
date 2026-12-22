// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"familycocon/internal/donnees"
)

// Faire le tri dans les modules : l'appli en a beaucoup, et une famille n'en
// utilise qu'une partie. On note le dernier jour où quelqu'un a ouvert chaque
// module (une ligne par module et par famille, écrite une fois par jour au
// plus), et on propose aux parents de masquer ceux qui ne servent pas.
//
// Rien n'est masqué tout seul, et rien n'est jamais effacé.

const (
	triVide = 30 // jours sans ouvrir un module vide
	triDort = 90 // jours sans ouvrir un module qui contient quelque chose
	// triRepos : jours sans rien proposer après un tri ou un « Plus tard ».
	triRepos = 90
	// triMin : modules inutilisés avant d'en parler sur l'accueil.
	triMin = 3
)

// aProposer : ce module ne sert-il pas ? Un module rempli qu'on ouvre peu
// (garanties, papiers) sert peut-être par ses rappels : on attend plus.
func aProposer(vide bool, jours int) bool {
	return vide && jours >= triVide || jours >= triDort
}

// usagesVus : ce qui est déjà noté aujourd'hui, pour ne pas écrire dans la
// base à chaque page. Une petite entrée par famille et par module.
type usagesVus struct {
	mu  sync.Mutex
	vus map[cleUsage]string // jour noté
}

type cleUsage struct {
	famille int64
	module  string
}

// noter : faut-il écrire ce jour dans la base ?
func (u *usagesVus) noter(famille int64, module, jour string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	k := cleUsage{famille, module}
	if u.vus[k] >= jour {
		return false
	}
	if u.vus == nil {
		u.vus = map[cleUsage]string{}
	}
	u.vus[k] = jour
	return true
}

func (u *usagesVus) oublier(famille int64, module string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.vus, cleUsage{famille, module})
}

// noterUsage : ce module vient d'être ouvert. Une page qui se met à jour
// toute seule (htmx, sans lien touché) ne compte pas.
func (a *App) noterUsage(r *http.Request, c *Contexte, module string) {
	if module == "" || r.Method == http.MethodGet && EstHtmx(r) && r.Header.Get("HX-Boosted") == "" {
		return
	}
	jour := c.Maintenant().Format("2006-01-02")
	if !a.usages.noter(c.Famille.ID, module, jour) {
		return
	}
	if err := a.Q.NoterUsage(r.Context(), donnees.NoterUsageParams{FamilleID: c.Famille.ID, Module: module, Jour: jour}); err != nil {
		a.usages.oublier(c.Famille.ID, module)
		a.Journal.Warn("usage d'un module", "module", module, "erreur", err)
	}
}

// commencerUsages : un module allumé et jamais vu compte à partir
// d'aujourd'hui (ménage de chaque heure).
func (a *App) commencerUsages(ctx context.Context, maintenant time.Time) {
	familles, err := a.Q.ToutesFamilles(ctx)
	if err != nil {
		a.Journal.Warn("usage des modules", "erreur", err)
		return
	}
	for _, f := range familles {
		l, err := a.Q.UsageModules(ctx, f.ID)
		if err != nil {
			a.Journal.Warn("usage des modules", "erreur", err)
			return
		}
		jour := maintenant.In(lieuFamille(f)).Format("2006-01-02")
		for _, m := range strings.Split(f.Modules, ",") {
			if m == "" || slices.ContainsFunc(l, func(u donnees.ModuleUsage) bool { return u.Module == m }) {
				continue
			}
			if err := a.Q.CommencerUsage(ctx, donnees.CommencerUsageParams{FamilleID: f.ID, Module: m, Jour: jour}); err != nil {
				a.Journal.Warn("usage des modules", "erreur", err)
				return
			}
		}
	}
}

// changerModules : les modules allumés de la famille. Un module éteint est
// oublié du suivi : rallumé, il a de nouveau un mois pour servir.
func (a *App) changerModules(ctx context.Context, c *Contexte, actifs []string) error {
	err := a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ModifierModules(ctx, donnees.ModifierModulesParams{Modules: strings.Join(actifs, ","), ID: c.Famille.ID}); err != nil {
			return err
		}
		for _, m := range Catalogue {
			if !slices.Contains(actifs, m.Cle) {
				if err := q.OublierUsage(ctx, donnees.OublierUsageParams{FamilleID: c.Famille.ID, Module: m.Cle}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, m := range Catalogue {
		if !slices.Contains(actifs, m.Cle) {
			a.usages.oublier(c.Famille.ID, m.Cle)
		}
	}
	return nil
}

// usagesLus : le dernier jour de chaque module.
type usagesLus struct {
	par        map[string]string
	aujourdhui time.Time
}

// jours : depuis combien de jours ce module n'a pas été ouvert (0 : on ne
// sait pas encore).
func (u *usagesLus) jours(module string) int {
	j, err := time.ParseInLocation("2006-01-02", u.par[module], u.aujourdhui.Location())
	if err != nil {
		return 0
	}
	return max(0, int(u.aujourdhui.Sub(j).Hours()/24))
}

func (a *App) lireUsages(ctx context.Context, c *Contexte) (*usagesLus, error) {
	l, err := a.Q.UsageModules(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	u := &usagesLus{par: map[string]string{}, aujourdhui: c.Maintenant()}
	for _, x := range l {
		u.par[x.Module] = x.Jour
	}
	return u, nil
}

// usagesPourTri : pour l'accueil d'un parent ; nil s'il n'y a rien à
// proposer (enfant, ou tri fait il y a peu).
func (a *App) usagesPourTri(ctx context.Context, c *Contexte) *usagesLus {
	if !c.EstParent() || c.Famille.TriLe > c.Maintenant().AddDate(0, 0, -triRepos).Format("2006-01-02") {
		return nil
	}
	u, err := a.lireUsages(ctx, c)
	if err != nil {
		a.Journal.Warn("usage des modules", "erreur", err)
		return nil
	}
	return u
}

// moduleTri : un module sur la page « Faire le tri ».
type moduleTri struct {
	ModuleDef
	Depuis string // « 3 novembre »
	Coche  bool   // proposé d'office
}

type vueTri struct {
	Vides    []moduleTri // rien dedans
	Endormis []moduleTri // remplis, mais plus ouverts
	Autres   int         // ceux qui servent
}

func (a *App) pageTri(w http.ResponseWriter, r *http.Request, c *Contexte) {
	ctx := r.Context()
	u, err := a.lireUsages(ctx, c)
	if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	var v vueTri
	for _, m := range ModulesVisibles(c) {
		x := moduleTri{ModuleDef: m}
		vide := false
		if f := a.resumes[m.Cle]; f != nil {
			s := f(ctx, c)
			vide = s.Vide && s.Badge == 0
		}
		jours := u.jours(m.Cle)
		if jours > 0 {
			x.Depuis = DateCourte(u.aujourdhui.AddDate(0, 0, -jours), u.aujourdhui)
		}
		x.Coche = vide && aProposer(vide, jours)
		switch {
		case vide:
			v.Vides = append(v.Vides, x)
		case aProposer(vide, jours):
			v.Endormis = append(v.Endormis, x)
		default:
			v.Autres++
		}
	}
	a.Afficher(w, r, c, "tri", "Faire le tri", "", v)
}

// trier : POST /famille/tri (masquer_<module>=1).
func (a *App) trier(w http.ResponseWriter, r *http.Request, c *Contexte) {
	var actifs []string
	n := 0
	for _, m := range Catalogue {
		switch {
		case !c.Actif(m.Cle):
		case r.PostFormValue("masquer_"+m.Cle) == "1":
			n++
		default:
			actifs = append(actifs, m.Cle)
		}
	}
	if n == 0 {
		a.Echec(w, r, http.StatusBadRequest, "Cochez au moins un module à masquer.")
		return
	}
	if err := a.changerModules(r.Context(), c, actifs); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	if err := a.noterTri(r.Context(), c); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Journal.Info("tri des modules", "famille", c.Famille.ID, "masques", n)
	a.Publier(c, ModuleFamille, "")
	a.Flash(w, Pluriel(n, "module masqué", "modules masqués")+". Vous pouvez les rallumer dans Ma famille.")
	a.Rediriger(w, r, "/")
}

func (a *App) noterTri(ctx context.Context, c *Contexte) error {
	return a.Q.NoterTri(ctx, donnees.NoterTriParams{TriLe: c.Maintenant().Format("2006-01-02"), ID: c.Famille.ID})
}

func (a *App) trierPlusTard(w http.ResponseWriter, r *http.Request, c *Contexte) {
	if err := a.noterTri(r.Context(), c); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Flash(w, "D'accord. Le tri reste possible dans Ma famille.")
	a.Rediriger(w, r, "/")
}
