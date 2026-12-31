// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Papiers à rendre : l'autorisation de sortie, le chèque de la coopérative,
// la photo à signer. Rappel une semaine avant et le matin même (échéances),
// et la veille à 18 h : c'est le soir qu'on signe.
//
// Droits : comme les devoirs, l'enfant voit et coche les siens, un parent
// ceux de chacun.

const (
	papiersMax       = 100 // par enfant
	quoiMax          = 120
	joursRendus      = 14 // un papier rendu reste montré deux semaines
	joursPapier      = 90 // ensuite effacé
	joursPapierAvant = 3  // montré sur l'accueil trois jours avant
)

// lignePapier : un papier à l'écran.
type lignePapier struct {
	donnees.EcolePapier
	Membre *donnees.Membre
	Quand  string
	Retard bool
}

type vuePapiers struct {
	Eleves   []donnees.Membre
	Eleve    *donnees.Membre
	Papiers  []lignePapier
	Rendus   []lignePapier
	QuoiMax  int
	Min, Max string
}

func adressePapiers(eleve int64) string {
	return "/ecole/papiers?enfant=" + strconv.FormatInt(eleve, 10)
}

// papiers : ceux que ce membre voit ; rendus : ceux rendus depuis peu aussi.
func (m *Module) papiers(ctx context.Context, c *appli.Contexte, p *planning) ([]lignePapier, error) {
	auj := c.Maintenant()
	l, err := m.a.Q.PapiersEcole(ctx, donnees.PapiersEcoleParams{FamilleID: c.Famille.ID, Depuis: repetition.CleJour(auj.AddDate(0, 0, -joursRendus)),
		DepuisLe: auj.AddDate(0, 0, -joursRendus).Unix()})
	if err != nil || len(l) == 0 {
		return nil, err
	}
	eleves := appli.MembresParID(p.elevesVus(c))
	var out []lignePapier
	for _, x := range l {
		mb := eleves[x.MembreID]
		if mb == nil {
			continue
		}
		lg := lignePapier{EcolePapier: x, Membre: mb, Quand: x.Jour, Retard: x.RenduLe == 0 && x.Jour < repetition.CleJour(auj)}
		if j, err := time.ParseInLocation(formatJour, x.Jour, c.Lieu); err == nil {
			lg.Quand = appli.Quand(j, auj)
		}
		out = append(out, lg)
	}
	return out, nil
}

func (m *Module) pagePapiers(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx, auj := r.Context(), c.Maintenant()
	p, err := m.charger(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := &vuePapiers{Eleves: p.elevesVus(c), QuoiMax: quoiMax, Min: repetition.CleJour(auj), Max: repetition.CleJour(auj.AddDate(0, 0, joursDevoir))}
	if v.Eleve = choisi(v.Eleves, c, r); v.Eleve != nil {
		l, err := m.papiers(ctx, c, p)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		for _, x := range l {
			switch {
			case x.MembreID != v.Eleve.ID:
			case x.RenduLe > 0:
				v.Rendus = append(v.Rendus, x)
			default:
				v.Papiers = append(v.Papiers, x)
			}
		}
	}
	m.a.Afficher(w, r, c, "ecole/papiers", "Papiers à rendre", mod, v)
}

func (m *Module) creerPapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx, auj := r.Context(), c.Maintenant()
	eleve, ok := m.eleve(w, r, c)
	if !ok {
		return
	}
	quoi, jour := strings.Join(strings.Fields(r.PostFormValue("quoi")), " "), r.PostFormValue("jour")
	msg := ""
	if n := utf8.RuneCountInString(quoi); n < 1 || n > quoiMax {
		msg = "Dites quel papier (120 caractères au plus)."
	} else if _, err := time.Parse(formatJour, jour); err != nil || jour < repetition.CleJour(auj) || jour > repetition.CleJour(auj.AddDate(0, 0, joursDevoir)) {
		msg = "Choisissez un jour à venir, dans l'année."
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterPapiersEcole(ctx, donnees.CompterPapiersEcoleParams{FamilleID: c.Famille.ID, MembreID: eleve}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= papiersMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 100 papiers : supprimez-en d'abord.")
		return
	}
	if err := m.a.Q.CreerPapierEcole(ctx, donnees.CreerPapierEcoleParams{FamilleID: c.Famille.ID, MembreID: eleve, Quoi: quoi, Jour: jour, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Pour demain, noté après 18 h : le rappel de ce soir repart avec lui.
	if jour == repetition.CleJour(auj.AddDate(0, 0, 1)) {
		if err := m.a.Q.NoterServeur(ctx, donnees.NoterServeurParams{Nom: "papiers-ecole:" + strconv.FormatInt(c.Famille.ID, 10), Valeur: []byte{}}); err != nil {
			m.a.Journal.Warn("papiers de l'école : rappel de ce soir", "erreur", err)
		}
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Papier noté ✓")
	m.a.Rediriger(w, r, adressePapiers(eleve))
}

// papier : le papier {id}, si ce membre le voit. Répond sinon.
func (m *Module) papier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.EcolePapier, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.PapierEcoleParID(r.Context(), donnees.PapierEcoleParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil || !modifiable(c, x.MembreID) {
		m.a.Echec(w, r, http.StatusNotFound, "Ce papier n'existe plus.")
		return x, false
	}
	return x, true
}

func (m *Module) rendrePapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.papier(w, r, c)
	if !ok {
		return
	}
	rendu := int64(0)
	if r.PostFormValue("rendu") == "1" {
		rendu = time.Now().Unix()
	}
	if err := m.a.Q.RendrePapierEcole(r.Context(), donnees.RendrePapierEcoleParams{RenduLe: rendu, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Rediriger(w, r, retourDe(r, adressePapiers(x.MembreID)))
}

func (m *Module) supprimerPapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.papier(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerPapierEcole(r.Context(), donnees.SupprimerPapierEcoleParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Papier supprimé")
	m.a.Rediriger(w, r, adressePapiers(x.MembreID))
}

// papiersBientot : ceux de l'accueil (en retard, ou à rendre bientôt).
func (m *Module) papiersBientot(ctx context.Context, c *appli.Contexte, p *planning) ([]lignePapier, error) {
	l, err := m.papiers(ctx, c, p)
	fin := repetition.CleJour(c.Maintenant().AddDate(0, 0, joursPapierAvant))
	return slices.DeleteFunc(l, func(x lignePapier) bool { return x.RenduLe > 0 || x.Jour > fin }), err
}

// echeances : « À venir » et la notification du matin. Aux parents : c'est
// eux qui signent (l'enfant a les siens sur l'accueil).
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.PapiersEcole(ctx, donnees.PapiersEcoleParams{FamilleID: f.ID, Depuis: repetition.CleJour(debut), DepuisLe: debut.Unix()})
	if err != nil || len(l) == 0 {
		return nil, err
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	noms := appli.MembresParID(membres)
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, x := range l {
		mb := noms[x.MembreID]
		j, err := time.ParseInLocation(formatJour, x.Jour, debut.Location())
		if err != nil || mb == nil || x.RenduLe > 0 || x.Jour < du || x.Jour >= au {
			continue
		}
		out = append(out, appli.Echeance{Jour: j, Emoji: "📝", Titre: "À rendre à l'école : " + x.Quoi + " (" + mb.Nom + ")", URL: adressePapiers(x.MembreID), Module: mod, Parents: true})
	}
	return out, nil
}

// rappelerPapiers : à 18 h, les papiers à rendre demain, aux parents et à
// l'enfant. Une seule petite lecture quand il n'y en a pas.
func (m *Module) rappelerPapiers(ctx context.Context, maintenant time.Time) {
	familles, err := m.a.Q.FamillesPapiersEcole(ctx, donnees.FamillesPapiersEcoleParams{
		// Un jour de marge de chaque côté, pour tous les fuseaux.
		Du: repetition.CleJour(maintenant), Au: repetition.CleJour(maintenant.AddDate(0, 0, 2))})
	if err != nil {
		m.a.Journal.Error("papiers de l'école", "erreur", err)
		return
	}
	for _, id := range familles {
		if err := m.rappelerPapiersFamille(ctx, id, maintenant); err != nil {
			m.a.Journal.Error("papiers de l'école", "famille", id, "erreur", err)
		}
	}
}

func (m *Module) rappelerPapiersFamille(ctx context.Context, famille int64, maintenant time.Time) error {
	c, err := m.soirDe(ctx, famille, "papiers-ecole:", maintenant)
	if err != nil || c == nil {
		return err
	}
	p, err := m.charger(ctx, c)
	if err != nil {
		return err
	}
	l, err := m.papiers(ctx, c, p)
	if err != nil {
		return err
	}
	ici := maintenant.In(c.Lieu)
	demain := repetition.CleJour(time.Date(ici.Year(), ici.Month(), ici.Day()+1, 12, 0, 0, 0, c.Lieu))
	var tous []string
	enfants := map[int64][]string{}
	for _, x := range l {
		if x.Jour == demain && x.RenduLe == 0 {
			tous = append(tous, x.Quoi+" ("+x.Membre.Nom+")")
			enfants[x.MembreID] = append(enfants[x.MembreID], x.Quoi)
		}
	}
	if len(tous) == 0 {
		return nil
	}
	parents := m.a.Parents(ctx, c)
	m.a.RappelerDepuis(ctx, famille, moduleRappels, mod, "📝 À rendre demain à l'école : "+strings.Join(tous, ", "), "/ecole/papiers", parents, appli.FinDeJour(ici))
	for id, quoi := range enfants {
		if !slices.Contains(parents, id) {
			m.a.RappelerDepuis(ctx, famille, moduleRappels, mod, "📝 À rendre demain : "+strings.Join(quoi, ", "), adressePapiers(id), []int64{id}, appli.FinDeJour(ici))
		}
	}
	return nil
}
