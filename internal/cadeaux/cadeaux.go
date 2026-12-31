// SPDX-License-Identifier: GPL-3.0-or-later

// Package cadeaux : chacun note ses envies ; les autres disent « je m'en
// occupe » pour ne pas offrir deux fois la même chose, et ajoutent leurs
// idées.
//
// LA règle, à garder partout : la personne concernée ne voit ni qui a
// réservé dans sa liste, ni les idées surprises des autres. Donc :
//   - lecture par CadeauxVisibles et CadeauVisible seulement (la base retire
//     déjà ces informations), export compris ;
//   - pas de texte publié à elle (saufLui), et rien qui change selon qu'un
//     cadeau est réservé ou non dans les réponses qu'elle reçoit.
package cadeaux

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
	"familycocon/internal/tailles"
	"familycocon/internal/texte"
)

// Module : le module Cadeaux.
type Module struct{ a *appli.App }

const mod = "cadeaux"

// Bornes.
const (
	cadeauxMax = 200 // par personne
	titreMax   = 100
	detailMax  = 300
	lienMax    = 500
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /cadeaux", mod, appli.Membre, m.page)
	a.Route("GET /cadeaux/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /cadeaux", mod, appli.Membre, m.creer)
	a.Route("GET /cadeaux/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /cadeaux/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /cadeaux/{id}/reserver", mod, appli.Membre, m.reserver)
	a.Route("POST /cadeaux/{id}/offert", mod, appli.Membre, m.offert)
	a.Route("POST /cadeaux/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterMinute(m.rappelerAnniversaires)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🎁", Texte: "Une envie, une idée cadeau", URL: "/cadeaux/nouveau"})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		if err := q.SupprimerCadeauxMembre(ctx, donnees.SupprimerCadeauxMembreParams{FamilleID: famille, PourID: membre}); err != nil {
			return err
		}
		return q.LibererCadeauxMembre(ctx, donnees.LibererCadeauxMembreParams{FamilleID: famille, ReservePar: sql.NullInt64{Int64: membre, Valid: true}})
	})
}

// ligne : un cadeau tel que ce membre peut le voir.
type ligne struct {
	donnees.CadeauxVisiblesRow
	Proposeur  *donnees.Membre // idée de quelqu'un d'autre
	Reserveur  *donnees.Membre // jamais rempli dans sa propre liste
	Mien       bool            // réservé par moi
	Modifiable bool
	Offert     string // « offert le 25/12 »
}

type vue struct {
	Membres  []donnees.Membre
	Pour     *donnees.Membre
	Moi      bool   // c'est ma liste
	Tailles  string // « Haut 8 ans · Chaussures 32 »
	Lignes   []ligne
	Offerts  []ligne
	MesListe []aOffrir // ce que j'ai réservé, toutes listes confondues
}

// aOffrir : un cadeau que ce membre s'est engagé à offrir.
type aOffrir struct {
	ID    int64
	Titre string
	Pour  *donnees.Membre
}

// modifiable : celui qui l'a écrit, ou un parent (qui le voit).
func modifiable(c *appli.Contexte, proposePar sql.NullInt64) bool {
	return appli.PeutModifier(c, proposePar.Int64, proposePar.Valid)
}

func (m *Module) visibles(ctx context.Context, c *appli.Contexte) ([]donnees.CadeauxVisiblesRow, error) {
	return m.a.Q.CadeauxVisibles(ctx, donnees.CadeauxVisiblesParams{Membre: c.Membre.ID, FamilleID: c.Famille.ID})
}

func adresse(pour int64) string { return "/cadeaux?pour=" + strconv.FormatInt(pour, 10) }

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	l, err := m.visibles(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	parID := appli.MembresParID(membres)
	voulu, _ := strconv.ParseInt(r.URL.Query().Get("pour"), 10, 64)
	v := vue{Membres: membres, Pour: parID[voulu]}
	if v.Pour == nil {
		v.Pour = parID[c.Membre.ID]
	}
	v.Moi = v.Pour.ID == c.Membre.ID
	v.Tailles = tailles.De(ctx, m.a, c, v.Pour.ID)
	maintenant := c.Maintenant()
	for _, x := range l {
		if x.ReservePar == c.Membre.ID && x.OffertLe == "" {
			v.MesListe = append(v.MesListe, aOffrir{ID: x.ID, Titre: x.Titre, Pour: parID[x.PourID]})
		}
		if x.PourID != v.Pour.ID {
			continue
		}
		y := ligne{CadeauxVisiblesRow: x, Reserveur: parID[x.ReservePar], Mien: x.ReservePar == c.Membre.ID, Modifiable: modifiable(c, x.ProposePar)}
		if x.Secret == 1 && x.ProposePar.Valid {
			y.Proposeur = parID[x.ProposePar.Int64]
		}
		if x.OffertLe != "" {
			if j, err := time.Parse("2006-01-02", x.OffertLe); err == nil {
				y.Offert = "offert le " + appli.DateCourte(j, maintenant)
			}
			v.Offerts = append(v.Offerts, y)
			continue
		}
		v.Lignes = append(v.Lignes, y)
	}
	m.a.Afficher(w, r, c, "cadeaux/liste", "Cadeaux", mod, v)
}

type formCadeau struct {
	Nouveau                      bool
	K                            donnees.Cadeau
	Membres                      []donnees.Membre
	Prix                         string
	TitreMax, DetailMax, LienMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f := formCadeau{Nouveau: r.PathValue("id") == "", Membres: membres, TitreMax: titreMax, DetailMax: detailMax, LienMax: lienMax}
	titre := "Une envie, une idée"
	if f.Nouveau {
		f.K.PourID = c.Membre.ID
		voulu, _ := strconv.ParseInt(r.URL.Query().Get("pour"), 10, 64)
		if slices.ContainsFunc(membres, func(mb donnees.Membre) bool { return mb.ID == voulu }) {
			f.K.PourID = voulu
		}
	} else {
		x, ok := m.cadeau(w, r, c)
		if !ok {
			return
		}
		if !modifiable(c, x.ProposePar) {
			m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a écrit) peut le modifier.")
			return
		}
		f.K, titre = x, x.Titre
		if x.Prix > 0 {
			f.Prix = budget.MontantSaisie(x.Prix)
		}
	}
	m.a.Afficher(w, r, c, "cadeaux/formulaire", titre, mod, f)
}

// cadeau : le cadeau {id}, si ce membre peut le voir (une surprise qui lui
// est destinée « n'existe pas »). La réservation n'est pas rendue à la
// personne concernée.
func (m *Module) cadeau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Cadeau, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.CadeauVisible(r.Context(), donnees.CadeauVisibleParams{ID: id, FamilleID: c.Famille.ID, Membre: c.Membre.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce cadeau n'est plus dans la liste.")
		return x, false
	}
	if x.PourID == c.Membre.ID {
		x.ReservePar = sql.NullInt64{}
	}
	return x, true
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func lire(r *http.Request) (x donnees.Cadeau, msg string) {
	x.Titre = strings.Join(strings.Fields(r.PostFormValue("titre")), " ")
	x.Detail = strings.TrimSpace(r.PostFormValue("detail"))
	x.Lien = strings.TrimSpace(r.PostFormValue("lien"))
	switch n := utf8.RuneCountInString(x.Titre); {
	case n < 1 || n > titreMax:
		return x, "Le cadeau doit faire entre 1 et 100 caractères."
	case utf8.RuneCountInString(x.Detail) > detailMax:
		return x, "Détail trop long (300 caractères)."
	case len(x.Lien) > lienMax:
		return x, "Lien trop long (500 caractères)."
	}
	if x.Lien != "" {
		// Seulement une adresse web : ni « javascript: », ni fichier.
		if u, err := url.Parse(x.Lien); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return x, "Lien invalide : il doit commencer par https://"
		}
	}
	if s := strings.TrimSpace(r.PostFormValue("prix")); s != "" {
		p, err := budget.LireMontantOuZero(s)
		if err != nil {
			return x, "Prix invalide (ex. : 25 ou 12,50)."
		}
		x.Prix = p
	}
	return x, ""
}

// saufLui : tous les membres sauf la personne concernée. L'auteur y est
// toujours : la liste n'est jamais vide (vide voudrait dire « toute la
// famille », et la surprise serait gâchée).
func (m *Module) saufLui(ctx context.Context, c *appli.Contexte, pour int64) []int64 {
	out := []int64{0}
	if c.Membre.ID != pour {
		out[0] = c.Membre.ID
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return out
	}
	for _, mb := range membres {
		if mb.ID != pour && mb.ID != c.Membre.ID {
			out = append(out, mb.ID)
		}
	}
	return out
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	pour, _ := strconv.ParseInt(r.PostFormValue("pour"), 10, 64)
	mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: pour, FamilleID: c.Famille.ID})
	if err != nil || mb.Actif == 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Pour qui ?")
		return
	}
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// Pour quelqu'un d'autre : une surprise, sauf s'il l'a demandé lui-même
	// (un parent qui écrit la liste d'un petit).
	secret := int64(0)
	if pour != c.Membre.ID && r.PostFormValue("envie") != "1" {
		secret = 1
	}
	if n, err := m.a.Q.CompterCadeaux(ctx, donnees.CompterCadeauxParams{FamilleID: c.Famille.ID, PourID: pour}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= cadeauxMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette liste est pleine : supprimez des cadeaux d'abord.")
		return
	}
	if err := m.a.Q.CreerCadeau(ctx, donnees.CreerCadeauParams{FamilleID: c.Famille.ID, PourID: pour, ProposePar: appli.IDMembre(c), Titre: x.Titre,
		Lien: x.Lien, Detail: x.Detail, Prix: x.Prix, Secret: secret, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	quoi := "Une envie de " + mb.Nom
	if secret == 1 {
		quoi = c.Membre.Nom + " a une idée pour " + mb.Nom
	}
	m.a.PublierLien(c, mod, quoi+" : "+x.Titre+" 🎁", adresse(pour), m.saufLui(ctx, c, pour))
	if secret == 1 {
		m.a.Flash(w, "Idée ajoutée : "+mb.Nom+" ne la voit pas 🤫")
	} else {
		m.a.Flash(w, "Ajouté à la liste ✓")
	}
	m.a.Rediriger(w, r, adresse(pour))
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.cadeau(w, r, c)
	if !ok {
		return
	}
	if !modifiable(c, ancien.ProposePar) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a écrit) peut le modifier.")
		return
	}
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierCadeau(r.Context(), donnees.ModifierCadeauParams{Titre: x.Titre, Lien: x.Lien, Detail: x.Detail, Prix: x.Prix,
		ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adresse(ancien.PourID))
}

// pourUnAutre : le cadeau {id} de la liste de quelqu'un d'autre.
func (m *Module) pourUnAutre(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Cadeau, bool) {
	x, ok := m.cadeau(w, r, c)
	if ok && x.PourID == c.Membre.ID {
		m.a.Echec(w, r, http.StatusForbidden, "C'est votre propre liste.")
		return x, false
	}
	return x, ok
}

// reserver : « je m'en occupe » (annuler=1 : plus maintenant).
func (m *Module) reserver(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.pourUnAutre(w, r, c)
	if !ok {
		return
	}
	var n int64
	var err error
	texte := "C'est noté : vous vous en occupez 🎁"
	if r.PostFormValue("annuler") == "1" {
		texte = "Le cadeau est de nouveau libre"
		n, err = m.a.Q.LibererCadeau(ctx, donnees.LibererCadeauParams{ID: x.ID, FamilleID: c.Famille.ID, ReservePar: appli.IDMembre(c)})
	} else {
		n, err = m.a.Q.ReserverCadeau(ctx, donnees.ReserverCadeauParams{ReservePar: appli.IDMembre(c), ID: x.ID, FamilleID: c.Famille.ID})
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n == 0 {
		m.a.Echec(w, r, http.StatusConflict, "Trop tard : la liste vient de changer.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(x.PourID))
}

// offert : le cadeau est donné. Seul celui qui s'en occupe peut le dire :
// à partir de là, la personne le voit dans « Déjà reçus ».
func (m *Module) offert(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.pourUnAutre(w, r, c)
	if !ok {
		return
	}
	n, err := m.a.Q.OffrirCadeau(r.Context(), donnees.OffrirCadeauParams{OffertLe: repetition.CleJour(c.Maintenant()), ID: x.ID, FamilleID: c.Famille.ID, ReservePar: appli.IDMembre(c)})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n == 0 {
		m.a.Echec(w, r, http.StatusConflict, "Seul celui qui s'occupe du cadeau peut le dire offert.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Offert 🎉")
	m.a.Rediriger(w, r, adresse(x.PourID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.cadeau(w, r, c)
	if !ok {
		return
	}
	if !modifiable(c, x.ProposePar) && x.PourID != c.Membre.ID {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a écrit) peut le supprimer.")
		return
	}
	if err := m.a.Q.SupprimerCadeau(ctx, donnees.SupprimerCadeauParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Les autres sont toujours prévenus, réservé ou non : celui qui s'en
	// occupait le sait, et la personne n'apprend rien.
	if x.OffertLe == "" {
		m.a.PublierLien(c, mod, "Plus dans la liste ("+m.nom(ctx, c, x.PourID)+") : "+x.Titre+" 🎁", adresse(x.PourID), m.saufLui(ctx, c, x.PourID))
	} else {
		m.a.Publier(c, mod, "")
	}
	m.a.Flash(w, "Supprimé")
	m.a.Rediriger(w, r, adresse(x.PourID))
}

func (m *Module) nom(ctx context.Context, c *appli.Contexte, id int64) string {
	membres, err := m.a.Membres(ctx, c)
	if err == nil {
		if mb := appli.MembresParID(membres)[id]; mb != nil {
			return mb.Nom
		}
	}
	return "?"
}

// resume : la tuile. Rien ici ne doit dire qu'une surprise se prépare.
func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.visibles(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	aMoi, aOffrir, autres := 0, 0, 0
	for _, x := range l {
		switch {
		case x.OffertLe != "":
		case x.PourID == c.Membre.ID:
			aMoi++
		case x.ReservePar == c.Membre.ID:
			aOffrir++
		default:
			autres++
		}
	}
	switch {
	case aOffrir > 0:
		return appli.Resume{Info: appli.Pluriel(aOffrir, "cadeau à offrir", "cadeaux à offrir")}
	case autres > 0:
		return appli.Resume{Info: appli.Pluriel(autres, "idée pour les autres", "idées pour les autres")}
	case aMoi > 0:
		return appli.Resume{Info: appli.Pluriel(aMoi, "envie", "envies")}
	}
	return appli.Resume{Info: "Envies et idées", Vide: len(l) == 0}
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.visibles(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		// 9 au plus : la page en montre 8 et dit s'il en reste.
		if len(out) < 9 && (texte.Contient(x.Titre, q) || texte.Contient(x.Detail, q)) {
			out = append(out, appli.Resultat{Emoji: "🎁", Titre: x.Titre, Detail: "pour " + m.nom(ctx, c, x.PourID), URL: adresse(x.PourID)})
		}
	}
	return out, nil
}
