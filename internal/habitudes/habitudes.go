// SPDX-License-Identifier: GPL-3.0-or-later

// Package habitudes : ce qu'un membre veut faire régulièrement pour lui
// (boire de l'eau, lire, faire du sport) : un toucher par jour, les jours de
// suite (« 🔥 12 jours ») et un petit calendrier des 5 dernières semaines.
//
// Droits : chacun ne voit que ses habitudes. Un parent voit aussi celles des
// enfants, peut en créer pour eux et les cocher avec eux. Rien n'est
// annoncé au reste de la famille.
package habitudes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Habitudes.
type Module struct {
	a       *appli.App
	accueil appli.MemoRequete[[]donnees.HabitudesDuJourRow] // tuile et bloc de l'accueil
}

const mod = "habitudes"

// moduleRappels : la notification suit le réglage « Rappels » de Moi ›
// Notifications (comme les rappels de l'agenda).
const moduleRappels = "rappels"

// Bornes : habitudes par membre, longueur du nom, fois par jour.
const (
	habitudesMax = 20
	nomMax       = 60
	cibleMax     = 20
)

// Les mêmes, pour la reprise d'une autre appli (voir internal/tududi).
const (
	HabitudesMax = habitudesMax
	NomMax       = nomMax
	CibleMax     = cibleMax
)

// joursLus : jours relus pour compter les jours de suite.
const joursLus = 400

// semainesMontrees : semaines du calendrier (celle en cours comprise).
const semainesMontrees = 5

const (
	formatHeure   = "15:04"
	fenetreRappel = 15 * time.Minute
)

var emojis = []string{"💧", "📖", "🏃", "🧘", "🚶", "🚴", "🏋️", "🥗", "🍎", "😴", "🪥", "💊", "🎹", "🎸", "✍️", "🧠", "🌳", "📵", "🚭", "🙏", "🗣️", "🧹", "🌱", "⭐"}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /habitudes", mod, appli.Membre, m.page)
	a.Route("GET /habitudes/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /habitudes/nouvelle", mod, appli.Membre, m.formulaire)
	a.Route("POST /habitudes", mod, appli.Membre, m.creer)
	a.Route("GET /habitudes/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /habitudes/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /habitudes/{id}/plus", mod, appli.Membre, m.plus)
	a.Route("POST /habitudes/{id}/moins", mod, appli.Membre, m.moins)
	a.Route("POST /habitudes/{id}/jour", mod, appli.Membre, m.noterJour)
	a.Route("POST /habitudes/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterMinute(m.envoyerRappels)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 2, Rendre: m.blocAccueil})
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🌱", Texte: "Une habitude", URL: "/habitudes/nouvelle"})
	// Un membre qui part : ses habitudes ne regardaient que lui.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.SupprimerHabitudesMembre(ctx, donnees.SupprimerHabitudesMembreParams{FamilleID: famille, MembreID: membre})
	})
}

// États d'un jour (classes CSS).
const (
	fait    = "fait"
	partiel = "partiel" // 3 verres sur 8
	manque  = "manque"  // prévu, rien de fait
	libre   = "libre"   // pas prévu ce jour-là
)

// Jour : un jour d'une habitude.
type Jour struct {
	Cle        string // « 2026-12-21 »
	Numero     int    // 21
	Etat       string
	Texte      string // « Lundi 21 décembre : fait »
	Aujourdhui bool
	AVenir     bool
}

// Ligne : une habitude et ses chiffres.
type Ligne struct {
	donnees.Habitude
	Regle  repetition.Regle
	Auj    string // le jour montré, renvoyé par les boutons (« jour »)
	Nombre int64  // fois faites ce jour-là
	Prevue bool   // prévue ce jour-là
	Faite  bool
	Serie  int  // jours prévus faits à la suite
	EtPlus bool // la série remonte plus loin que les jours lus (« 400 + »)
	Taux   int  // % des jours prévus faits, sur 30 jours (-1 : trop tôt)
	Sept   []Jour
	Mois   []Jour // calendrier : semainesMontrees semaines, du lundi au dimanche
}

type groupe struct {
	Membre donnees.Membre
	Lignes []Ligne
}

type vueHabitudes struct {
	Miennes []Ligne
	Enfants []groupe // pour un parent
}

// passe : ce qui est noté d'une habitude.
type passe struct {
	jours map[string]int64         // fois faites par jour
	avant []donnees.HabitudesAvant // ses anciennes règles, de la plus ancienne à la plus récente
}

// ancienne : la règle remplacée depuis, si c'est elle qui valait ce jour-là
// (nil : celle d'aujourd'hui). Passer de 6 à 8 verres ne change pas les jours
// déjà réussis.
func (p passe) ancienne(cle string) *donnees.HabitudesAvant {
	for i := range p.avant {
		if cle < p.avant[i].JusquAu {
			return &p.avant[i]
		}
	}
	return nil
}

// calculer : les chiffres d'une habitude.
func calculer(h donnees.Habitude, p passe, maintenant time.Time, lieu *time.Location) Ligne {
	auj := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, lieu)
	cree := repetition.CleJour(time.Unix(h.CreeLe, 0).In(lieu))
	jours := p.jours
	l := Ligne{Habitude: h, Regle: repetition.Lire(h.Repetition), Auj: repetition.CleJour(auj), Nombre: jours[repetition.CleJour(auj)], Taux: -1}
	_, l.Prevue = l.Regle.Occurrence(auj)
	l.Faite = l.Nombre >= h.Cible
	// regleDu : prévue ce jour-là, et combien de fois ?
	regleDu := func(j time.Time, cle string) (prevu bool, cible int64) {
		regle, cible := l.Regle, h.Cible
		if x := p.ancienne(cle); x != nil {
			regle, cible = repetition.Lire(x.Repetition), x.Cible
		}
		_, prevu = regle.Occurrence(j)
		return prevu, cible
	}

	// Du plus récent au plus ancien : la série s'arrête au premier jour prévu
	// manqué. Aujourd'hui pas encore fait ne la casse pas (la journée n'est
	// pas finie) ; un jour non prévu ne compte ni en plus ni en moins.
	prevus, faits, suite, dernier := 0, 0, true, false
	for i := 0; i < joursLus; i++ {
		j := auj.AddDate(0, 0, -i)
		cle := repetition.CleJour(j)
		prevu, cible := regleDu(j, cle)
		ok := jours[cle] >= cible
		// Avant sa création : seulement les jours notés après coup.
		if !prevu || (cle < cree && !ok) {
			if prevu {
				suite = false
			}
			continue
		}
		if i == 0 && !ok {
			continue
		}
		dernier = ok
		if i < 30 {
			prevus++
			if ok {
				faits++
			}
		}
		if !ok {
			suite = false
		} else if suite {
			l.Serie++
		}
		if !suite && i >= 30 {
			break
		}
	}
	// Encore faite au plus ancien jour prévu qui a été lu (pas forcément le
	// dernier jour de la boucle : « le lundi ») : la série est plus longue.
	l.EtPlus = suite && dernier
	if prevus > 0 {
		l.Taux = (faits*100 + prevus/2) / prevus
	}
	jour := func(j time.Time) Jour {
		cle := repetition.CleJour(j)
		x := Jour{Cle: cle, Numero: j.Day(), Aujourdhui: cle == repetition.CleJour(auj), AVenir: j.After(auj)}
		prevu, cible := regleDu(j, cle)
		texte := ""
		switch n := jours[cle]; {
		case n >= cible:
			x.Etat, texte = fait, "fait"
		case n > 0:
			x.Etat, texte = partiel, fmt.Sprintf("%d sur %d", n, cible)
		case !prevu || (cle < cree):
			x.Etat, texte = libre, "pas prévu"
		case x.AVenir:
			x.Etat, texte = manque, "à venir"
		default:
			x.Etat, texte = manque, "pas fait"
		}
		x.Texte = appli.DateLongue(j) + " : " + texte
		return x
	}
	for i := 6; i >= 0; i-- {
		l.Sept = append(l.Sept, jour(auj.AddDate(0, 0, -i)))
	}
	debut := repetition.Lundi(auj).AddDate(0, 0, -7*(semainesMontrees-1))
	for i := range 7 * semainesMontrees {
		l.Mois = append(l.Mois, jour(debut.AddDate(0, 0, i)))
	}
	return l
}

func parent(c *appli.Contexte) int64 {
	if c.EstParent() {
		return 1
	}
	return 0
}

// passes : les jours notés et les anciennes règles, par habitude (celles que
// ce membre voit).
func (m *Module) passes(ctx context.Context, c *appli.Contexte) (map[int64]passe, error) {
	depuis := repetition.CleJour(c.Maintenant().AddDate(0, 0, -joursLus))
	l, err := m.a.Q.JoursHabitudes(ctx, donnees.JoursHabitudesParams{FamilleID: c.Famille.ID, MembreID: c.Membre.ID, Parent: parent(c), Depuis: depuis})
	if err != nil {
		return nil, err
	}
	avant, err := m.a.Q.ReglesAvantHabitudes(ctx, donnees.ReglesAvantHabitudesParams{FamilleID: c.Famille.ID, MembreID: c.Membre.ID, Parent: parent(c), Depuis: depuis})
	if err != nil {
		return nil, err
	}
	out := map[int64]passe{}
	for _, x := range l {
		p := out[x.HabitudeID]
		if p.jours == nil {
			p.jours = map[string]int64{}
			out[x.HabitudeID] = p
		}
		p.jours[x.Jour] = x.Nombre
	}
	for _, x := range avant {
		p := out[x.HabitudeID]
		p.avant = append(p.avant, x)
		out[x.HabitudeID] = p
	}
	return out, nil
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte) (*vueHabitudes, error) {
	passes, err := m.passes(ctx, c)
	if err != nil {
		return nil, err
	}
	miennes, err := m.a.Q.HabitudesMembre(ctx, donnees.HabitudesMembreParams{FamilleID: c.Famille.ID, MembreID: c.Membre.ID})
	if err != nil {
		return nil, err
	}
	v := &vueHabitudes{}
	for _, h := range miennes {
		v.Miennes = append(v.Miennes, calculer(h, passes[h.ID], c.Maintenant(), c.Lieu))
	}
	if !c.EstParent() {
		return v, nil
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	enfants, err := m.a.Q.HabitudesEnfants(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	for _, h := range enfants { // rangées par enfant
		mb := parID[h.MembreID]
		if mb == nil {
			continue
		}
		if n := len(v.Enfants); n == 0 || v.Enfants[n-1].Membre.ID != mb.ID {
			v.Enfants = append(v.Enfants, groupe{Membre: *mb})
		}
		g := &v.Enfants[len(v.Enfants)-1]
		g.Lignes = append(g.Lignes, calculer(h, passes[h.ID], c.Maintenant(), c.Lieu))
	}
	return v, nil
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "habitudes/liste", "Habitudes", mod, v)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !appli.EstFragment(r) {
		http.Redirect(w, r, "/habitudes", http.StatusSeeOther)
		return
	}
	v, err := m.vue(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "habitudes/liste", "habitudes", v)
}

// habitude : l'habitude {id}, si ce membre y a droit (la sienne ; celle d'un
// enfant pour un parent). Sinon, comme si elle n'existait pas.
func (m *Module) habitude(r *http.Request, c *appli.Contexte) (donnees.Habitude, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Habitude{}, sql.ErrNoRows
	}
	h, err := m.a.Q.HabitudeParID(r.Context(), donnees.HabitudeParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil || h.MembreID == c.Membre.ID {
		return h, err
	}
	if c.EstParent() {
		mb, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: h.MembreID, FamilleID: c.Famille.ID})
		if err == nil && mb.Role == appli.RoleEnfant {
			return h, nil
		}
	}
	return donnees.Habitude{}, sql.ErrNoRows
}

// trouver : comme habitude, et répond à la requête si elle n'existe pas.
func (m *Module) trouver(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Habitude, bool) {
	h, err := m.habitude(r, c)
	if errors.Is(err, sql.ErrNoRows) {
		m.a.Echec(w, r, http.StatusNotFound, "Cette habitude n'existe plus.")
		return h, false
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return h, false
	}
	return h, true
}

type formHabitude struct {
	Nouvelle bool
	Ligne    Ligne
	Emojis   []string
	Pour     []donnees.Membre // à la création, pour un parent : lui et les enfants
	CibleMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := &formHabitude{Nouvelle: r.PathValue("id") == "", Emojis: emojis, CibleMax: cibleMax}
	titre := "Nouvelle habitude"
	if f.Nouvelle {
		f.Ligne.Habitude = donnees.Habitude{Emoji: "🌱", Cible: 1, MembreID: c.Membre.ID}
		f.Ligne.Regle = repetition.Regle{Type: repetition.Jour}
		if c.EstParent() {
			membres, err := m.a.Membres(r.Context(), c)
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			for _, mb := range membres {
				if mb.ID == c.Membre.ID || mb.Role == appli.RoleEnfant {
					f.Pour = append(f.Pour, mb)
				}
			}
		}
	} else {
		h, ok := m.trouver(w, r, c)
		if !ok {
			return
		}
		passes, err := m.passes(r.Context(), c)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		f.Ligne, titre = calculer(h, passes[h.ID], c.Maintenant(), c.Lieu), h.Nom
	}
	m.a.Afficher(w, r, c, "habitudes/formulaire", titre, mod, f)
}

// lire : nom, emoji, jours, fois par jour et rappel du formulaire.
func lire(v url.Values) (h donnees.Habitude, msg string) {
	h.Nom = strings.TrimSpace(v.Get("nom"))
	if n := utf8.RuneCountInString(h.Nom); n < 1 || n > nomMax {
		return h, fmt.Sprintf("Le nom doit faire entre 1 et %d caractères.", nomMax)
	}
	h.Emoji = appli.LireEmoji(v.Get("emoji"), "🌱")
	regle, err := repetition.DepuisFormulaire(v)
	if err != nil {
		return h, err.Error()
	}
	if regle.Type != repetition.Jour && regle.Type != repetition.Jours {
		return h, "Choisissez « Chaque jour » ou « Certains jours »."
	}
	h.Repetition = regle.String()
	h.Cible, err = strconv.ParseInt(v.Get("cible"), 10, 64)
	if err != nil || h.Cible < 1 || h.Cible > cibleMax {
		return h, fmt.Sprintf("Combien de fois par jour : entre 1 et %d.", cibleMax)
	}
	if h.Rappel = strings.TrimSpace(v.Get("rappel")); h.Rappel != "" {
		t, err := time.Parse(formatHeure, h.Rappel)
		if err != nil {
			return h, "Heure du rappel illisible (ex. : 18:00)."
		}
		h.Rappel = t.Format(formatHeure)
	}
	return h, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
		return
	}
	h, msg := lire(r.PostForm)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	h.MembreID = c.Membre.ID
	// Pour un enfant : un parent seulement.
	if id, err := strconv.ParseInt(r.PostForm.Get("membre"), 10, 64); err == nil && id != c.Membre.ID {
		mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID})
		if err != nil || !c.EstParent() || mb.Role != appli.RoleEnfant {
			m.a.Echec(w, r, http.StatusForbidden, "Une habitude se crée pour soi, ou pour un enfant (parents).")
			return
		}
		h.MembreID = mb.ID
	}
	if n, err := m.a.Q.CompterHabitudes(ctx, donnees.CompterHabitudesParams{FamilleID: c.Famille.ID, MembreID: h.MembreID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= habitudesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d habitudes au plus : supprimez-en une.", habitudesMax))
		return
	}
	if _, err := m.a.Q.CreerHabitude(ctx, donnees.CreerHabitudeParams{FamilleID: c.Famille.ID, MembreID: h.MembreID, Nom: h.Nom, Emoji: h.Emoji,
		Repetition: h.Repetition, Cible: h.Cible, Rappel: h.Rappel, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Habitude ajoutée ✓")
	m.a.Rediriger(w, r, "/habitudes")
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	avant, ok := m.trouver(w, r, c)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
		return
	}
	h, msg := lire(r.PostForm)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		// Autre règle : les jours d'avant gardent l'ancienne (créée
		// aujourd'hui, elle n'en a pas : c'est une correction).
		auj := repetition.CleJour(c.Maintenant())
		if (h.Cible != avant.Cible || h.Repetition != avant.Repetition) && repetition.CleJour(c.Heure(avant.CreeLe)) < auj {
			if err := q.NoterRegleAvant(r.Context(), donnees.NoterRegleAvantParams{HabitudeID: avant.ID, JusquAu: auj,
				Repetition: avant.Repetition, Cible: avant.Cible}); err != nil {
				return err
			}
		}
		return q.ModifierHabitude(r.Context(), donnees.ModifierHabitudeParams{Nom: h.Nom, Emoji: h.Emoji, Repetition: h.Repetition,
			Cible: h.Cible, Rappel: h.Rappel, ID: avant.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Habitude enregistrée ✓")
	m.a.Rediriger(w, r, "/habitudes")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	h, ok := m.trouver(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerHabitude(r.Context(), donnees.SupprimerHabitudeParams{ID: h.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Habitude supprimée")
	m.a.Rediriger(w, r, "/habitudes")
}

// plus : une fois de plus aujourd'hui.
func (m *Module) plus(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	h, ok := m.trouver(w, r, c)
	if !ok {
		return
	}
	jour := repetition.CleJour(c.Maintenant())
	if m.autreJour(w, r, jour) {
		return
	}
	avant := m.nombre(r.Context(), h.ID, jour)
	if err := m.a.Q.AjouterJourHabitude(r.Context(), donnees.AjouterJourHabitudeParams{HabitudeID: h.ID, Jour: jour}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if avant == h.Cible-1 {
		appli.Notifier(w, h.Emoji+" "+h.Nom+" : bravo ! 🎉", false)
	}
	m.a.Publier(c, mod, "")
	// Depuis l'accueil : seule la ligne change.
	if r.PostFormValue("depuis") == "accueil" && appli.EstFragment(r) {
		n := m.nombre(r.Context(), h.ID, jour)
		m.a.Fragment(w, r, c, "habitudes/liste", "accueil-habitude", ligneAccueil{Habitude: h, Auj: jour, Nombre: n, Faite: n >= h.Cible})
		return
	}
	m.contenu(w, r, c)
}

// moins : une fois de moins aujourd'hui (erreur de toucher).
func (m *Module) moins(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	h, ok := m.trouver(w, r, c)
	if !ok {
		return
	}
	jour := repetition.CleJour(c.Maintenant())
	if m.autreJour(w, r, jour) {
		return
	}
	// Cible baissée depuis (8 verres, puis 6) : on repart de la nouvelle.
	if err := m.noter(r.Context(), h.ID, jour, min(m.nombre(r.Context(), h.ID, jour), h.Cible)-1); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.contenu(w, r, c)
}

// autreJour : la page montrait un autre jour (restée ouverte après minuit) : la
// fois compterait pour aujourd'hui. Hier se note dans le calendrier de l'habitude.
func (m *Module) autreJour(w http.ResponseWriter, r *http.Request, auj string) bool {
	if x := r.PostFormValue("jour"); x == "" || x == auj {
		return false
	}
	m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : rechargez-la.")
	return true
}

func (m *Module) nombre(ctx context.Context, id int64, jour string) int64 {
	n, err := m.a.Q.JourHabitude(ctx, donnees.JourHabitudeParams{HabitudeID: id, Jour: jour})
	if err != nil {
		return 0
	}
	return n
}

// noter : le nombre de fois d'un jour (0 ou moins : rien).
func (m *Module) noter(ctx context.Context, id int64, jour string, n int64) error {
	if n <= 0 {
		return m.a.Q.EffacerJourHabitude(ctx, donnees.EffacerJourHabitudeParams{HabitudeID: id, Jour: jour})
	}
	return m.a.Q.NoterJourHabitude(ctx, donnees.NoterJourHabitudeParams{HabitudeID: id, Jour: jour, Nombre: n})
}

// noterJour : un jour du calendrier marqué fait (fait=1) ou pas fait : un
// oubli d'hier se rattrape, sur les semaines montrées.
func (m *Module) noterJour(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	h, ok := m.trouver(w, r, c)
	if !ok {
		return
	}
	jour, auj := r.PostFormValue("jour"), c.Maintenant()
	debut := repetition.Lundi(auj).AddDate(0, 0, -7*(semainesMontrees-1))
	if _, err := time.Parse("2006-01-02", jour); err != nil || jour < repetition.CleJour(debut) || jour > repetition.CleJour(auj) {
		m.a.Echec(w, r, http.StatusBadRequest, "Ce jour ne peut pas être changé.")
		return
	}
	passes, err := m.passes(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var n int64
	if r.PostFormValue("fait") == "1" {
		n = h.Cible
		if x := passes[h.ID].ancienne(jour); x != nil {
			n = x.Cible // celle de ce jour-là
		}
	}
	if err := m.noter(r.Context(), h.ID, jour, n); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, "/habitudes/"+strconv.FormatInt(h.ID, 10))
		return
	}
	if passes, err = m.passes(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "habitudes/formulaire", "mois-habitude", calculer(h, passes[h.ID], auj, c.Lieu))
}

// duJour : mes habitudes et ce qui est fait aujourd'hui, lus une seule fois
// pour la tuile et le bloc de l'accueil.
func (m *Module) duJour(ctx context.Context, c *appli.Contexte) ([]donnees.HabitudesDuJourRow, error) {
	return m.accueil.Lire(c, func() ([]donnees.HabitudesDuJourRow, error) {
		return m.a.Q.HabitudesDuJour(ctx, donnees.HabitudesDuJourParams{Jour: repetition.CleJour(c.Maintenant()), FamilleID: c.Famille.ID, MembreID: c.Membre.ID})
	})
}

// resume : la tuile de l'accueil (« 2 sur 3 aujourd'hui »).
func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.duJour(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Aucune habitude", Vide: true}
	}
	auj := c.Maintenant()
	prevues, faites := 0, 0
	for _, h := range l {
		if _, prevu := repetition.Lire(h.Repetition).Occurrence(auj); !prevu {
			continue
		}
		prevues++
		if h.Fait >= h.Cible {
			faites++
		}
	}
	switch {
	case prevues == 0:
		return appli.Resume{Info: "Rien aujourd'hui"}
	case faites == prevues:
		return appli.Resume{Info: "Tout est fait 🎉"}
	}
	return appli.Resume{Info: fmt.Sprintf("%d sur %d aujourd'hui", faites, prevues)}
}

// envoyerRappels : chaque minute, les rappels arrivés à leur heure (jours
// prévus, si ce n'est pas déjà fait ; rattrapés pendant 15 minutes).
func (m *Module) envoyerRappels(ctx context.Context, maintenant time.Time) {
	l, err := m.a.Q.HabitudesAvecRappel(ctx)
	if err != nil {
		m.a.Journal.Error("rappels des habitudes", "erreur", err)
		return
	}
	lieux := map[string]*time.Location{}
	for _, h := range l {
		lieu, ok := lieux[h.Fuseau]
		if !ok {
			if lieu, err = time.LoadLocation(h.Fuseau); err != nil {
				lieu = time.UTC
			}
			lieux[h.Fuseau] = lieu
		}
		ici := maintenant.In(lieu)
		jour := repetition.CleJour(ici)
		if h.RappeleLe == jour || !rappelDu(h.Repetition, h.Rappel, h.CreeLe, ici) || m.nombre(ctx, h.ID, jour) >= h.Cible {
			continue
		}
		// Marqué d'abord : jamais deux fois.
		if n, err := m.a.Q.MarquerRappelHabitude(ctx, donnees.MarquerRappelHabitudeParams{Jour: jour, ID: h.ID}); err != nil || n == 0 {
			if err != nil {
				m.a.Journal.Error("rappel d'une habitude", "habitude", h.ID, "erreur", err)
			}
			continue
		}
		texte := "⏰ " + h.Emoji + " " + h.Nom
		m.a.RappelerDepuis(ctx, h.FamilleID, moduleRappels, mod, texte, "/habitudes", []int64{h.MembreID},
			appli.Validite{Jusqua: appli.FinDeJour(ici).Jusqua, Texte: func(ctx context.Context) string {
				if m.nombre(ctx, h.ID, jour) >= h.Cible {
					return "" // faite entre-temps
				}
				return texte
			}})
	}
}

// rappelDu : l'heure du rappel vient-elle de passer, un jour prévu ? (Créée
// pendant la minute même du rappel : il part.)
func rappelDu(regle, heure string, creeLe int64, ici time.Time) bool {
	h, err := time.Parse(formatHeure, heure)
	if err != nil {
		return false
	}
	cible := time.Date(ici.Year(), ici.Month(), ici.Day(), h.Hour(), h.Minute(), 0, 0, ici.Location())
	_, prevu := repetition.Lire(regle).Occurrence(ici)
	return prevu && !ici.Before(cible) && ici.Sub(cible) <= fenetreRappel && creeLe < cible.Unix()+60
}
