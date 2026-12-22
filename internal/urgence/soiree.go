// SPDX-License-Identifier: GPL-3.0-or-later

package urgence

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Lien de la baby-sitter : une page lue sans compte, avec la fiche urgence,
// les consignes du soir, le programme des enfants et, au choix du parent, le
// Wi-Fi et les médicaments.
//
// Sécurité : le lien porte un jeton de 256 bits, impossible à deviner. Il est
// montré une seule fois, seule son empreinte est en base, il s'arrête tout
// seul et un parent peut le couper avant. La page ne permet que de lire. Le
// jeton n'est pas écrit au journal (cheminsSecrets, appli/intergiciels.go).

const (
	liensMax      = 10 // en cours, par famille
	prenomMax     = 40
	soirConsignes = 1000
)

// durees : combien de temps le lien marche.
var durees = []struct {
	Heures int
	Nom    string
}{{12, "12 heures (une soirée)"}, {24, "24 heures"}, {72, "3 jours (un week-end)"}, {168, "7 jours"}}

func (m *Module) brancherSoiree() {
	a := m.a
	a.Route("GET /urgence/soiree", "", appli.Parent, m.pageLiens)
	a.Route("POST /urgence/soiree", "", appli.Parent, m.creerSoiree)
	a.Route("POST /urgence/soiree/{id}/couper", "", appli.Parent, m.couperSoiree)
	// Sans session : le lien secret suffit.
	a.Mux.HandleFunc("GET /soiree/{jeton}", m.pageSoiree)
	a.AjouterMinute(func(ctx context.Context, maintenant time.Time) {
		if maintenant.Minute() != 30 {
			return
		}
		if err := a.Q.OublierSoirees(ctx, maintenant.Unix()); err != nil {
			a.Journal.Warn("liens baby-sitter : ménage", "erreur", err)
		}
	})
}

// jusquAu : « mercredi 23 décembre à 02:31 ».
func jusquAu(t time.Time) string {
	return appli.Minuscule(appli.DateLongue(t)) + " à " + t.Format("15:04")
}

// lienActif : un lien en cours, sur la page du parent.
type lienActif struct {
	donnees.Soiree
	Fin    string // « mercredi 23 décembre à 08:00 »
	Ouvert string // « aujourd'hui à 19:12 »
}

type vueLiens struct {
	Lien                    string // montré une seule fois
	Pour                    string
	Liens                   []lienActif
	Durees                  any
	Wifi                    bool // un Wi-Fi est noté
	Programme, Medicaments  bool // modules allumés
	PrenomMax, ConsignesMax int
}

func (m *Module) pageLiens(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.afficherLiens(w, r, c, "", "")
}

func (m *Module) afficherLiens(w http.ResponseWriter, r *http.Request, c *appli.Contexte, jeton, pour string) {
	ctx, maintenant := r.Context(), c.Maintenant()
	l, err := m.a.Q.SoireesFamille(ctx, donnees.SoireesFamilleParams{FamilleID: c.Famille.ID, ExpireLe: maintenant.Unix()})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueLiens{Pour: pour, Durees: durees, Programme: c.Voit("agenda") || c.Voit("menus"), Medicaments: c.Voit("medicaments"), PrenomMax: prenomMax, ConsignesMax: soirConsignes}
	if x, err := m.a.Q.WifiFamille(ctx, c.Famille.ID); err == nil {
		v.Wifi = x.Nom != ""
	}
	for _, x := range l {
		a := lienActif{Soiree: x, Fin: jusquAu(c.Heure(x.ExpireLe))}
		if x.OuvertLe > 0 {
			t := c.Heure(x.OuvertLe)
			a.Ouvert = appli.JourProche(t, maintenant) + " à " + t.Format("15:04")
		}
		v.Liens = append(v.Liens, a)
	}
	if jeton != "" {
		u := *m.a.Config.URLPublique
		u.Path = "/soiree/" + jeton
		v.Lien = u.String()
	}
	m.a.Afficher(w, r, c, "urgence/liens", "Lien pour la baby-sitter", "", v)
}

func (m *Module) creerSoiree(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x := donnees.CreerSoireeParams{FamilleID: c.Famille.ID, CreePar: c.Membre.ID,
		Nom: strings.Join(strings.Fields(r.PostFormValue("nom")), " "), Consignes: strings.TrimSpace(r.PostFormValue("consignes"))}
	heures, _ := strconv.Atoi(r.PostFormValue("duree"))
	connue := false
	for _, d := range durees {
		connue = connue || d.Heures == heures
	}
	n := utf8.RuneCountInString
	msg := ""
	switch {
	case x.Nom == "" || n(x.Nom) > prenomMax:
		msg = "Dites pour qui est ce lien (40 caractères au plus)."
	case n(x.Consignes) > soirConsignes:
		msg = "Consignes trop longues (1000 caractères)."
	case !connue:
		msg = "Choisissez combien de temps le lien marche."
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	for champ, p := range map[string]*int64{"wifi": &x.Wifi, "programme": &x.Programme, "medicaments": &x.Medicaments} {
		if r.PostFormValue(champ) == "1" {
			*p = 1
		}
	}
	maintenant := time.Now()
	if n, err := m.a.Q.CompterSoirees(ctx, donnees.CompterSoireesParams{FamilleID: c.Famille.ID, ExpireLe: maintenant.Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= liensMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 10 liens en cours : coupez-en un.")
		return
	}
	var jeton string
	jeton, x.Empreinte = appli.NouveauJeton()
	x.CreeLe, x.ExpireLe = maintenant.Unix(), maintenant.Add(time.Duration(heures)*time.Hour).Unix()
	if err := m.a.Q.CreerSoiree(ctx, x); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Journal.Info("lien baby-sitter créé", "membre", c.Membre.ID, "heures", heures)
	// Pas de redirection : le lien n'est montré qu'ici, une seule fois.
	m.afficherLiens(w, r, c, jeton, x.Nom)
}

func (m *Module) couperSoiree(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := m.a.Q.SupprimerSoiree(r.Context(), donnees.SupprimerSoireeParams{ID: id, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Lien coupé : il ne marche plus")
	m.a.Rediriger(w, r, "/urgence/soiree")
}

// jourProgramme : le programme d'un jour.
type jourProgramme struct {
	Titre  string
	Lignes []appli.LigneProgramme
}

type vueSoiree struct {
	S         donnees.Soiree
	Famille   string
	Fin       string
	Jours     []jourProgramme
	Programme bool // même vide, le dire
	Wifi      *donnees.Wifi
	Fiche     *vueUrgence
}

// pageSoiree : la page de la baby-sitter, sans session.
func (m *Module) pageSoiree(w http.ResponseWriter, r *http.Request) {
	// Jamais dans un moteur de recherche, jamais gardée, et l'adresse secrète
	// n'est donnée à aucun autre site.
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	ctx, jeton := r.Context(), r.PathValue("jeton")
	maintenant := time.Now()
	perdu := func() {
		m.a.PageErreur(w, r, nil, http.StatusNotFound, "Ce lien ne marche plus", "Il a expiré, ou il a été coupé. Demandez-en un autre aux parents. En cas d'urgence : le 15 ou le 112.")
	}
	if b, err := base64.RawURLEncoding.DecodeString(jeton); err != nil || len(b) != 32 {
		perdu()
		return
	}
	s, err := m.a.Q.SoireeParEmpreinte(ctx, donnees.SoireeParEmpreinteParams{Empreinte: appli.Empreinte256(jeton), ExpireLe: maintenant.Unix()})
	if err != nil {
		perdu()
		return
	}
	mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: s.CreePar, FamilleID: s.FamilleID})
	if err != nil {
		perdu()
		return
	}
	f, err := m.a.Q.FamilleParID(ctx, s.FamilleID)
	if err != nil {
		perdu()
		return
	}
	v, err := m.lireSoiree(ctx, m.a.NouveauContexte(mb, f, "", nil), s)
	if err != nil {
		m.a.Journal.Error("page de la baby-sitter", "erreur", err)
		m.a.PageErreur(w, r, nil, http.StatusInternalServerError, "Petit souci", "Réessayez dans un instant. En cas d'urgence : le 15 ou le 112.")
		return
	}
	// Pour que le parent sache que le lien est bien arrivé (à la minute près :
	// pas d'écriture à chaque rechargement).
	if r.Method == http.MethodGet && maintenant.Unix()-s.OuvertLe >= 60 {
		if err := m.a.Q.OuvrirSoiree(ctx, donnees.OuvrirSoireeParams{OuvertLe: maintenant.Unix(), ID: s.ID}); err != nil {
			m.a.Journal.Warn("page de la baby-sitter : lecture non notée", "erreur", err)
		}
	}
	vue := m.a.NouvelleVue(w, r, nil, "Garde des enfants", "")
	vue.Donnees = v
	m.a.Gabarits.Executer(w, http.StatusOK, "urgence/soiree", "base.html", vue)
}

// lireSoiree : ce que la baby-sitter voit. c : le parent qui a fait le lien.
func (m *Module) lireSoiree(ctx context.Context, c *appli.Contexte, s donnees.Soiree) (*vueSoiree, error) {
	fiche, err := m.lire(ctx, c)
	if err != nil {
		return nil, err
	}
	maintenant, fin := c.Maintenant(), c.Heure(s.ExpireLe)
	v := &vueSoiree{S: s, Famille: c.Famille.Nom, Fiche: fiche, Fin: jusquAu(fin)}
	if s.Wifi == 1 {
		if x, err := m.a.Q.WifiFamille(ctx, c.Famille.ID); err == nil && x.Nom != "" {
			v.Wifi = &x
		}
	}
	var modules []string
	if s.Programme == 1 {
		modules = append(modules, "agenda", "menus")
		v.Programme = c.Voit("agenda") || c.Voit("menus")
	}
	if s.Medicaments == 1 {
		modules = append(modules, "medicaments")
	}
	l, err := m.a.Programme(ctx, c, maintenant, fin, modules...)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		titre := appli.Quand(x.Quand, maintenant)
		if n := len(v.Jours); n == 0 || v.Jours[n-1].Titre != titre {
			v.Jours = append(v.Jours, jourProgramme{Titre: titre})
		}
		j := &v.Jours[len(v.Jours)-1]
		j.Lignes = append(j.Lignes, x)
	}
	return v, nil
}
