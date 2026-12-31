// SPDX-License-Identifier: GPL-3.0-or-later

// Package rangements : où c'est rangé. « Perceuse → garage, étagère 2 ». On
// cherche un objet, ou on ouvre un endroit pour voir tout ce qu'il contient
// (un carton de déménagement, par exemple).
//
// Droits : toute la famille voit, ajoute et corrige. Un parent peut cacher
// une ligne aux enfants (les cadeaux dans l'armoire du haut).
package rangements

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// Module : le module « Où c'est rangé ».
type Module struct{ a *appli.App }

const mod = "rangements"

const (
	objetsMax = 2000 // par famille
	quoiMax   = 80
	lieuMax   = 80
	noteMax   = 200
	// lotMax : objets ajoutés d'un coup (un par ligne).
	lotMax = 50
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /rangements", mod, appli.Membre, m.page)
	a.Route("GET /rangements/nouveau", mod, appli.Membre, m.nouveau)
	a.Route("POST /rangements", mod, appli.Membre, m.creer)
	a.Route("POST /rangements/deplacer", mod, appli.Membre, m.deplacer)
	a.Route("GET /rangements/{id}", mod, appli.Membre, m.fiche)
	a.Route("POST /rangements/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /rangements/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🗄️", Texte: "Où c'est rangé", URL: "/rangements/nouveau"})
}

// parent : 1 pour un parent (il voit aussi les lignes cachées aux enfants).
func parent(c *appli.Contexte) int64 {
	if c.EstParent() {
		return 1
	}
	return 0
}

// endroit : un lieu et ce qu'il contient.
type endroit struct {
	Lieu   string
	Objets []donnees.Rangement
}

type vue struct {
	Q        string // recherche
	Lieu     string // un seul endroit ouvert
	Endroits []endroit
	Total    int // tous les objets de la famille
	Trouves  int
	LieuMax  int
}

func (m *Module) tous(ctx context.Context, c *appli.Contexte) ([]donnees.Rangement, error) {
	return m.a.Q.RangementsVisibles(ctx, donnees.RangementsVisiblesParams{FamilleID: c.Famille.ID, Parent: parent(c)})
}

// lieux : les endroits déjà connus, une fois chacun.
func lieux(l []donnees.Rangement) []string {
	var out []string
	for i, x := range l {
		if i == 0 || l[i-1].Lieu != x.Lieu {
			out = append(out, x.Lieu)
		}
	}
	return out
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.tous(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vue{Q: strings.TrimSpace(r.URL.Query().Get("q")), Lieu: r.URL.Query().Get("lieu"), Total: len(l), LieuMax: lieuMax}
	// Chaque mot cherché doit s'y trouver (« perceuse garage »), sans regarder
	// les accents ni les majuscules.
	mots := strings.Fields(texte.Plier(v.Q))
	for _, x := range l {
		if v.Lieu != "" && x.Lieu != v.Lieu {
			continue
		}
		if len(mots) > 0 && !contientTout(texte.Plier(x.Quoi+" "+x.Lieu+" "+x.Note), mots) {
			continue
		}
		v.Trouves++
		if n := len(v.Endroits); n == 0 || v.Endroits[n-1].Lieu != x.Lieu {
			v.Endroits = append(v.Endroits, endroit{Lieu: x.Lieu})
		}
		e := &v.Endroits[len(v.Endroits)-1]
		e.Objets = append(e.Objets, x)
	}
	titre := "Où c'est rangé"
	if v.Lieu != "" {
		titre = v.Lieu
	}
	m.a.Afficher(w, r, c, "rangements/liste", titre, mod, v)
}

func contientTout(t string, mots []string) bool {
	for _, x := range mots {
		if !strings.Contains(t, x) {
			return false
		}
	}
	return true
}

type form struct {
	Nouveau                             bool
	X                                   donnees.Rangement
	Lieux                               []string
	QuoiMax, LieuMax, NoteMax, TexteMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte, f form, titre string) {
	l, err := m.tous(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.Lieux, f.QuoiMax, f.LieuMax, f.NoteMax, f.TexteMax = lieux(l), quoiMax, lieuMax, noteMax, lotMax*(quoiMax+1)
	m.a.Afficher(w, r, c, "rangements/formulaire", titre, mod, f)
}

func (m *Module) nouveau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	lieu := r.URL.Query().Get("lieu")
	if utf8.RuneCountInString(lieu) > lieuMax {
		lieu = ""
	}
	m.formulaire(w, r, c, form{Nouveau: true, X: donnees.Rangement{Lieu: lieu}}, "Ranger quelque chose")
}

func (m *Module) un(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Rangement, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.RangementParID(r.Context(), donnees.RangementParIDParams{ID: id, FamilleID: c.Famille.ID, Parent: parent(c)})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette ligne n'existe plus.")
		return x, false
	}
	return x, true
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if x, ok := m.un(w, r, c); ok {
		m.formulaire(w, r, c, form{X: x}, x.Quoi)
	}
}

func propre(s string) string { return strings.Join(strings.Fields(s), " ") }

// lire : l'endroit, la note et « caché aux enfants » ; msg : ce qui ne va pas.
func lire(r *http.Request, c *appli.Contexte) (x donnees.Rangement, msg string) {
	x.Lieu, x.Note = propre(r.PostFormValue("lieu")), propre(r.PostFormValue("note"))
	if c.EstParent() && r.PostFormValue("parents") == "1" {
		x.Parents = 1
	}
	if n := utf8.RuneCountInString(x.Lieu); n < 1 || n > lieuMax {
		return x, "Dites où c'est (80 caractères au plus)."
	}
	if utf8.RuneCountInString(x.Note) > noteMax {
		return x, "Note trop longue (200 caractères)."
	}
	return x, ""
}

// creer : un ou plusieurs objets (un par ligne) au même endroit.
func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg := lire(r, c)
	var objets []string
	for l := range strings.Lines(r.PostFormValue("quoi")) {
		if s := propre(l); s != "" {
			objets = append(objets, s)
			if utf8.RuneCountInString(s) > quoiMax {
				msg = "Un nom est trop long (80 caractères au plus par ligne)."
			}
		}
	}
	switch {
	case msg != "":
	case len(objets) == 0:
		msg = "Dites ce qui est rangé."
	case len(objets) > lotMax:
		msg = "50 objets à la fois au plus."
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	n, err := m.a.Q.CompterRangements(ctx, donnees.CompterRangementsParams{FamilleID: c.Famille.ID, Parent: 1})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if int(n)+len(objets) > objetsMax {
		m.a.Echec(w, r, http.StatusBadRequest, "2000 objets au plus.")
		return
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		for _, o := range objets {
			if err := q.CreerRangement(ctx, donnees.CreerRangementParams{FamilleID: c.Famille.ID, Quoi: o, Lieu: x.Lieu, Note: x.Note, Parents: x.Parents,
				CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, ModifieLe: time.Now().Unix()}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, appli.Pluriel(len(objets), "objet noté", "objets notés")+" ✓")
	m.a.Rediriger(w, r, adresse(x.Lieu))
}

// adresse : la page d'un endroit.
func adresse(lieu string) string { return "/rangements?lieu=" + url.QueryEscape(lieu) }

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.un(w, r, c)
	if !ok {
		return
	}
	x, msg := lire(r, c)
	x.Quoi = propre(r.PostFormValue("quoi"))
	if n := utf8.RuneCountInString(x.Quoi); msg == "" && (n < 1 || n > quoiMax) {
		msg = "Dites ce que c'est (80 caractères au plus)."
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// Endroit pas touché : le carton déplacé entre-temps garde sa nouvelle place.
	if appli.PasTouche(r, "lieu") {
		x.Lieu = ancien.Lieu
	}
	if err := m.a.Q.ModifierRangement(r.Context(), donnees.ModifierRangementParams{Quoi: x.Quoi, Lieu: x.Lieu, Note: x.Note, Parents: x.Parents,
		ModifieLe: time.Now().Unix(), ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adresse(x.Lieu))
}

// deplacer : tout un endroit change de nom (le carton 4 va au grenier).
func (m *Module) deplacer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, x := r.PostFormValue("ancien"), propre(r.PostFormValue("lieu"))
	if n := utf8.RuneCountInString(x); n < 1 || n > lieuMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Dites où c'est (80 caractères au plus).")
		return
	}
	n, err := m.a.Q.DeplacerRangements(r.Context(), donnees.DeplacerRangementsParams{Nouveau: x, ModifieLe: time.Now().Unix(), FamilleID: c.Famille.ID, Ancien: ancien, Parent: parent(c)})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	texte := appli.Pluriel(int(n), "objet déplacé", "objets déplacés")
	if !c.EstParent() {
		texte = "Déplacé" // sans le nombre : il dirait qu'il y a des objets cachés
	}
	m.a.Flash(w, texte+" ✓")
	m.a.Rediriger(w, r, adresse(x))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.un(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerRangement(r.Context(), donnees.SupprimerRangementParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Quoi+" : enlevé de la liste")
	m.a.Rediriger(w, r, "/rangements")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	n, err := m.a.Q.CompterRangements(ctx, donnees.CompterRangementsParams{FamilleID: c.Famille.ID, Parent: parent(c)})
	if err != nil {
		return appli.Resume{}
	}
	if n == 0 {
		return appli.Resume{Info: "La perceuse, les décos", Vide: true}
	}
	if !c.EstParent() {
		// Pas de nombre : il dirait qu'il y a des lignes cachées.
		return appli.Resume{Info: "Chercher un objet"}
	}
	return appli.Resume{Info: appli.Pluriel(int(n), "objet noté", "objets notés")}
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherRangements(ctx, donnees.ChercherRangementsParams{FamilleID: c.Famille.ID, Parent: parent(c), Motif: q})
	var out []appli.Resultat
	for _, x := range l {
		out = append(out, appli.Resultat{Emoji: "🗄️", Titre: x.Quoi, Detail: x.Lieu, URL: "/rangements/" + strconv.FormatInt(x.ID, 10)})
	}
	return out, err
}
