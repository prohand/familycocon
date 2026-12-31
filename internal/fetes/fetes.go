// SPDX-License-Identifier: GPL-3.0-or-later

// Package fetes : un goûter d'anniversaire et ses invités. On note qui vient,
// les allergies et un numéro pour chaque enfant. Un lien (ou son QR code sur
// un carton) permet aux invités de répondre sans compte (reponse.go).
//
// Droits : toute la famille voit la fête et qui vient ; les parents seuls la
// préparent, et lisent les allergies, les numéros et les petits mots.
package fetes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// Module : le module « Fêtes ».
type Module struct{ a *appli.App }

const mod = "fetes"

const (
	fetesMax   = 200 // par famille
	invitesMax = 80  // par fête
	titreMax   = 80
	lieuMax    = 200
	messageMax = 600
	nomMax     = 60
	allergMax  = 120
	telMax     = 30
	motMax     = 200
	// joursGardes : ce que les invités ont écrit (allergies, téléphone, mot)
	// est effacé un mois après la fête.
	joursGardes = 30

	formatJour = "2006-01-02"
)

// Réponses d'un invité.
const (
	attend   = 0
	vient    = 1
	vientPas = 2
)

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /fetes", mod, appli.Membre, m.liste)
	a.Route("GET /fetes/nouvelle", mod, appli.Parent, m.formulaire)
	a.Route("POST /fetes", mod, appli.Parent, m.enregistrer)
	a.Route("GET /fetes/{id}", mod, appli.Membre, m.fiche)
	a.Route("GET /fetes/{id}/modifier", mod, appli.Parent, m.formulaire)
	a.Route("POST /fetes/{id}", mod, appli.Parent, m.enregistrer)
	a.Route("POST /fetes/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("POST /fetes/{id}/invites", mod, appli.Parent, m.inviter)
	a.Route("GET /fetes/{id}/invites/{invite}", mod, appli.Parent, m.formInvite)
	a.Route("POST /fetes/{id}/invites/{invite}", mod, appli.Parent, m.modifierInvite)
	a.Route("POST /fetes/{id}/invites/{invite}/supprimer", mod, appli.Parent, m.supprimerInvite)
	a.Route("POST /fetes/{id}/lien", mod, appli.Parent, m.lien)
	a.Route("GET /fetes/{id}/carton", mod, appli.Parent, m.carton)
	// Sans session : le lien secret suffit.
	a.Mux.HandleFunc("GET /fete/{jeton}", m.pageReponse)
	a.Mux.HandleFunc("POST /fete/{jeton}", m.repondre)
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterJour(m.menage)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🎉", Texte: "Une fête", URL: "/fetes/nouvelle", Parents: true})
}

// compte : combien d'invités viennent, ne viennent pas, n'ont pas répondu.
type compte struct{ Oui, Non, Attente int64 }

// Texte : « 8 oui, 1 non, 3 sans réponse ».
func (n compte) Texte() string {
	var l []string
	if n.Oui > 0 {
		l = append(l, strconv.FormatInt(n.Oui, 10)+" oui")
	}
	if n.Non > 0 {
		l = append(l, strconv.FormatInt(n.Non, 10)+" non")
	}
	if n.Attente > 0 {
		l = append(l, strconv.FormatInt(n.Attente, 10)+" sans réponse")
	}
	return strings.Join(l, ", ")
}

func (n *compte) ajouter(reponse, nombre int64) {
	switch reponse {
	case vient:
		n.Oui += nombre
	case vientPas:
		n.Non += nombre
	default:
		n.Attente += nombre
	}
}

func (m *Module) comptes(ctx context.Context, famille int64) (map[int64]compte, error) {
	l, err := m.a.Q.InvitesFamille(ctx, famille)
	out := map[int64]compte{}
	for _, x := range l {
		n := out[x.FeteID]
		n.ajouter(x.Reponse, x.Nombre)
		out[x.FeteID] = n
	}
	return out, err
}

// horaire : « 14 h 30 – 17 h », « 14 h 30 » ou rien.
func horaire(f donnees.Fete) string {
	switch {
	case f.Debut == "":
		return ""
	case f.Fin == "":
		return appli.Heure(f.Debut)
	}
	return appli.Heure(f.Debut) + " – " + appli.Heure(f.Fin)
}

func jourDe(s string, lieu *time.Location) time.Time {
	j, _ := time.ParseInLocation(formatJour, s, lieu)
	return j
}

// quand : « Samedi 9 janvier 2027, 14 h 30 – 17 h ».
func quand(f donnees.Fete, c *appli.Contexte) string {
	t := appli.DateLongueAn(jourDe(f.Jour, c.Lieu), c.Maintenant())
	if h := horaire(f); h != "" {
		t += ", " + h
	}
	return t
}

func adresse(id int64) string { return "/fetes/" + strconv.FormatInt(id, 10) }

func aujourdhui(c *appli.Contexte) string { return c.Maintenant().Format(formatJour) }

type ligne struct {
	donnees.Fete
	Quand, Invites string
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.a.Q.FetesFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	n, err := m.comptes(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v struct{ AVenir, Passees []ligne }
	for _, f := range l { // la plus lointaine d'abord
		x := ligne{Fete: f, Quand: quand(f, c), Invites: n[f.ID].Texte()}
		if f.Jour < aujourdhui(c) {
			v.Passees = append(v.Passees, x)
		} else {
			v.AVenir = append([]ligne{x}, v.AVenir...)
		}
	}
	m.a.Afficher(w, r, c, "fetes/liste", "Fêtes", mod, v)
}

func (m *Module) une(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Fete, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	f, err := m.a.Q.FeteParID(r.Context(), donnees.FeteParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette fête n'existe plus.")
		return f, false
	}
	return f, true
}

// invite : un invité de la fiche.
type invite struct {
	donnees.FeteInvite
	Appel   string // numéro à composer
	EnDeux  bool   // même nom qu'un autre : peut-être deux réponses
	Reponse string // « 12/12 », arrivée par le lien
}

type vueFiche struct {
	F             donnees.Fete
	Quand, Avant  string
	Passee        bool
	N             compte
	Viennent, Non []invite
	Attente       []invite
	Allergies     []invite // ceux qui viennent
	Total         int
	Lien          string
	NomMax, Reste int
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, ok := m.une(w, r, c)
	if !ok {
		return
	}
	l, err := m.a.Q.InvitesFete(r.Context(), f.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueFiche{F: f, Quand: quand(f, c), Passee: f.Jour < aujourdhui(c), Total: len(l), NomMax: nomMax, Reste: invitesMax - len(l)}
	if f.ReponseAvant != "" {
		v.Avant = appli.Minuscule(appli.DateLongueAn(jourDe(f.ReponseAvant, c.Lieu), c.Maintenant()))
	}
	noms := map[string]int{}
	for _, x := range l {
		noms[texte.Plier(x.Nom)]++
	}
	for _, x := range l {
		if !c.EstParent() {
			x.Allergies, x.Tel, x.Mot = "", "", ""
		}
		i := invite{FeteInvite: x, Appel: contacts.LienTel(x.Tel), EnDeux: noms[texte.Plier(x.Nom)] > 1}
		if x.ReponduLe > 0 {
			i.Reponse = appli.JourProche(c.Heure(x.ReponduLe), c.Maintenant())
		}
		v.N.ajouter(x.Reponse, 1)
		switch x.Reponse {
		case vient:
			v.Viennent = append(v.Viennent, i)
			if x.Allergies != "" {
				v.Allergies = append(v.Allergies, i)
			}
		case vientPas:
			v.Non = append(v.Non, i)
		default:
			v.Attente = append(v.Attente, i)
		}
	}
	if c.EstParent() && !v.Passee {
		v.Lien = m.urlLien(f)
	}
	m.a.Afficher(w, r, c, "fetes/fiche", f.Titre, mod, v)
}

// urlLien : l'adresse complète pour répondre (vide : pas de lien).
func (m *Module) urlLien(f donnees.Fete) string {
	if f.Jeton == "" {
		return ""
	}
	u := *m.a.Config.URLPublique
	u.Path = "/fete/" + f.Jeton
	return u.String()
}

type formFete struct {
	Nouvelle                      bool
	F                             donnees.Fete
	TitreMax, LieuMax, MessageMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formFete{Nouvelle: r.PathValue("id") == "", TitreMax: titreMax, LieuMax: lieuMax, MessageMax: messageMax}
	titre := "Une fête"
	if f.Nouvelle {
		f.F = donnees.Fete{Debut: "14:30", Fin: "17:00"}
	} else {
		var ok bool
		if f.F, ok = m.une(w, r, c); !ok {
			return
		}
		titre = f.F.Titre
	}
	m.a.Afficher(w, r, c, "fetes/formulaire", titre, mod, f)
}

func propre(s string) string { return strings.Join(strings.Fields(s), " ") }

func trop(s string, max int) bool { return utf8.RuneCountInString(s) > max }

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func lire(r *http.Request, c *appli.Contexte) (f donnees.Fete, msg string) {
	f.Titre, f.Lieu, f.Message = propre(r.PostFormValue("titre")), propre(r.PostFormValue("lieu")), strings.TrimSpace(r.PostFormValue("message"))
	f.Jour, f.Debut, f.Fin, f.ReponseAvant = r.PostFormValue("jour"), r.PostFormValue("debut"), r.PostFormValue("fin"), r.PostFormValue("reponse_avant")
	if f.Titre == "" || trop(f.Titre, titreMax) {
		return f, "Donnez un titre à la fête (80 caractères au plus)."
	}
	if trop(f.Lieu, lieuMax) || trop(f.Message, messageMax) {
		return f, "Lieu ou message trop long (200 et 600 caractères au plus)."
	}
	j, err := time.Parse(formatJour, f.Jour)
	if an := c.Maintenant().Year(); err != nil || j.Year() < an-10 || j.Year() > an+3 {
		return f, "Donnez le jour de la fête."
	}
	for _, h := range []string{f.Debut, f.Fin} {
		if _, err := time.Parse("15:04", h); h != "" && err != nil {
			return f, "Heure invalide."
		}
	}
	if f.Fin != "" && f.Debut == "" {
		return f, "Donnez aussi l'heure du début."
	}
	if _, err := time.Parse(formatJour, f.ReponseAvant); f.ReponseAvant != "" && (err != nil || f.ReponseAvant > f.Jour) {
		return f, "La réponse est attendue avant le jour de la fête."
	}
	return f, ""
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	f, msg := lire(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var err error
	if r.PathValue("id") != "" {
		ancienne, ok := m.une(w, r, c)
		if !ok {
			return
		}
		f.ID = ancienne.ID
		err = m.a.Q.ModifierFete(ctx, donnees.ModifierFeteParams{Titre: f.Titre, Jour: f.Jour, Debut: f.Debut, Fin: f.Fin, Lieu: f.Lieu, Message: f.Message,
			ReponseAvant: f.ReponseAvant, ID: f.ID, FamilleID: c.Famille.ID})
	} else {
		n, errN := m.a.Q.CompterFetes(ctx, c.Famille.ID)
		if errN == nil && n >= fetesMax {
			m.a.Echec(w, r, http.StatusBadRequest, "200 fêtes au plus : supprimez les plus anciennes.")
			return
		}
		if err = errN; err == nil {
			f.ID, err = m.a.Q.CreerFete(ctx, donnees.CreerFeteParams{FamilleID: c.Famille.ID, Titre: f.Titre, Jour: f.Jour, Debut: f.Debut, Fin: f.Fin,
				Lieu: f.Lieu, Message: f.Message, ReponseAvant: f.ReponseAvant, CreeLe: time.Now().Unix()})
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Fête enregistrée 🎉")
	m.a.Rediriger(w, r, adresse(f.ID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, ok := m.une(w, r, c)
	if !ok {
		return
	}
	// « Tom vient » reste dans l'activité, sans ouvrir la fête qui reprendra
	// ce numéro.
	ctx := r.Context()
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := appli.DetacherActivite(ctx, q, c.Famille.ID, mod, adresse(f.ID)); err != nil {
			return err
		}
		return q.SupprimerFete(ctx, donnees.SupprimerFeteParams{ID: f.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Fête supprimée")
	m.a.Rediriger(w, r, "/fetes")
}

// inviter : un ou plusieurs invités (un nom par ligne). Un nom déjà dans la
// liste n'est pas ajouté deux fois.
func (m *Module) inviter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	f, ok := m.une(w, r, c)
	if !ok {
		return
	}
	deja, err := m.a.Q.InvitesFete(ctx, f.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	connus := map[string]bool{}
	for _, x := range deja {
		connus[texte.Plier(x.Nom)] = true
	}
	var noms []string
	for l := range strings.Lines(r.PostFormValue("noms")) {
		n := propre(l)
		if trop(n, nomMax) {
			m.a.Echec(w, r, http.StatusBadRequest, "Un nom est trop long (60 caractères au plus par ligne).")
			return
		}
		if n != "" && !connus[texte.Plier(n)] {
			connus[texte.Plier(n)] = true
			noms = append(noms, n)
		}
	}
	switch {
	case len(noms) == 0:
		m.a.Echec(w, r, http.StatusBadRequest, "Écrivez au moins un nouveau nom, un par ligne.")
		return
	case len(deja)+len(noms) > invitesMax:
		m.a.Echec(w, r, http.StatusBadRequest, "80 invités au plus.")
		return
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		for _, n := range noms {
			if err := q.CreerInvite(ctx, donnees.CreerInviteParams{FeteID: f.ID, Nom: n, CreeLe: time.Now().Unix()}); err != nil {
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
	m.a.Flash(w, appli.Pluriel(len(noms), "invité ajouté", "invités ajoutés")+" ✓")
	m.a.Rediriger(w, r, adresse(f.ID))
}

func (m *Module) unInvite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Fete, donnees.FeteInvite, bool) {
	f, ok := m.une(w, r, c)
	if !ok {
		return f, donnees.FeteInvite{}, false
	}
	id, _ := strconv.ParseInt(r.PathValue("invite"), 10, 64)
	x, err := m.a.Q.InviteParID(r.Context(), donnees.InviteParIDParams{ID: id, ID_2: f.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cet invité n'est plus dans la liste.")
		return f, x, false
	}
	return f, x, true
}

func (m *Module) formInvite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, x, ok := m.unInvite(w, r, c)
	if !ok {
		return
	}
	m.montrerInvite(w, r, c, http.StatusOK, f, x, x)
}

// montrerInvite : le formulaire d'un invité. x : ce qui est dans les cases ;
// enBase : la fiche telle qu'elle est maintenant (montrée si elle a changé
// pendant la saisie).
func (m *Module) montrerInvite(w http.ResponseWriter, r *http.Request, c *appli.Contexte, statut int, f donnees.Fete, x, enBase donnees.FeteInvite) {
	v := m.a.NouvelleVue(w, r, c, enBase.Nom, mod)
	v.Donnees = struct {
		F                                 donnees.Fete
		X, EnBase                         donnees.FeteInvite
		Version                           string
		Change                            bool
		NomMax, AllergMax, TelMax, MotMax int
	}{f, x, enBase, version(enBase), statut == http.StatusConflict, nomMax, allergMax, telMax, motMax}
	if err := m.a.Gabarits.Executer(w, statut, "fetes/invite", "base.html", v); err != nil {
		m.a.ErreurInterne(w, r, err)
	}
}

// version : l'état d'un invité, en court. Dans le formulaire du parent : si
// l'invité répond par le lien pendant la saisie, sa réponse n'est pas écrasée.
func version(x donnees.FeteInvite) string {
	h := sha256.Sum256(fmt.Appendf(nil, "%q %d %q %q %q %d", x.Nom, x.Reponse, x.Allergies, x.Tel, x.Mot, x.ReponduLe))
	return hex.EncodeToString(h[:8])
}

// lireInvite : les champs communs au formulaire du parent et à la réponse
// par le lien.
func lireInvite(r *http.Request) (x donnees.FeteInvite, msg string) {
	x.Nom, x.Allergies, x.Tel, x.Mot = propre(r.PostFormValue("nom")), propre(r.PostFormValue("allergies")), propre(r.PostFormValue("tel")), propre(r.PostFormValue("mot"))
	x.Reponse, _ = strconv.ParseInt(r.PostFormValue("reponse"), 10, 64)
	switch {
	case x.Nom == "" || trop(x.Nom, nomMax):
		msg = "Écrivez le nom de l'enfant (60 caractères au plus)."
	case trop(x.Allergies, allergMax) || trop(x.Tel, telMax) || trop(x.Mot, motMax):
		msg = "Un texte est trop long."
	case x.Reponse < attend || x.Reponse > vientPas:
		msg = "Choisissez une réponse."
	}
	return x, msg
}

func (m *Module) modifierInvite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, ancien, ok := m.unInvite(w, r, c)
	if !ok {
		return
	}
	x, msg := lireInvite(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	change := false
	if err := m.a.Transaction(r.Context(), func(q *donnees.Queries) (err error) {
		// Relu ici : une réponse a pu arriver à l'instant.
		if ancien, err = q.InviteParID(r.Context(), donnees.InviteParIDParams{ID: ancien.ID, ID_2: f.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		if change = r.PostFormValue("version") != version(ancien); change {
			return nil
		}
		if x.Reponse == ancien.Reponse {
			x.ReponduLe = ancien.ReponduLe // sinon : la réponse vient maintenant du parent
		}
		return q.ModifierInvite(r.Context(), donnees.ModifierInviteParams{Nom: x.Nom, Reponse: x.Reponse, Allergies: x.Allergies, Tel: x.Tel, Mot: x.Mot,
			ReponduLe: x.ReponduLe, ID: ancien.ID, FeteID: f.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if change {
		m.montrerInvite(w, r, c, http.StatusConflict, f, x, ancien)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" : enregistré ✓")
	m.a.Rediriger(w, r, adresse(f.ID))
}

func (m *Module) supprimerInvite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, x, ok := m.unInvite(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerInvite(r.Context(), donnees.SupprimerInviteParams{ID: x.ID, FeteID: f.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" : enlevé de la liste")
	m.a.Rediriger(w, r, adresse(f.ID))
}

// lien : créer le lien de réponse (ouvrir=1) ou le couper.
func (m *Module) lien(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, ok := m.une(w, r, c)
	if !ok {
		return
	}
	jeton, texte := "", "Lien coupé : il ne marche plus"
	if r.PostFormValue("ouvrir") == "1" {
		if f.Jour < aujourdhui(c) {
			m.a.Echec(w, r, http.StatusBadRequest, "La fête est passée.")
			return
		}
		if jeton = f.Jeton; jeton == "" {
			jeton, _ = appli.NouveauJeton()
		}
		texte = "Lien prêt : envoyez-le aux invités"
	}
	if err := m.a.Q.LienFete(r.Context(), donnees.LienFeteParams{Jeton: jeton, ID: f.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(f.ID))
}

// carton : l'invitation à imprimer, avec le QR code du lien.
func (m *Module) carton(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f, ok := m.une(w, r, c)
	if !ok {
		return
	}
	v := struct {
		F            donnees.Fete
		Quand, Avant string
		QR           template.URL
	}{F: f, Quand: quand(f, c)}
	if f.ReponseAvant != "" {
		v.Avant = appli.Minuscule(appli.DateLongueAn(jourDe(f.ReponseAvant, c.Lieu), c.Maintenant()))
	}
	if u := m.urlLien(f); u != "" {
		var err error
		if v.QR, err = appli.CodeQR(u); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	}
	m.a.Afficher(w, r, c, "fetes/carton", "Carton d'invitation", mod, v)
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.a.Q.FetesFamille(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	var prochaine *donnees.Fete
	for i := range l { // la plus lointaine d'abord
		if l[i].Jour >= aujourdhui(c) {
			prochaine = &l[i]
		}
	}
	if prochaine == nil {
		return appli.Resume{Info: "Invités, réponses", Vide: len(l) == 0}
	}
	return appli.Resume{Info: prochaine.Titre + " : " + appli.Minuscule(appli.Quand(jourDe(prochaine.Jour, c.Lieu), c.Maintenant()))}
}

// echeances : le jour de la fête, et le dernier jour pour répondre (aux
// parents, s'il manque des réponses).
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	du, au := debut.Format(formatJour), fin.Format(formatJour)
	l, err := m.a.Q.FetesPeriode(ctx, donnees.FetesPeriodeParams{FamilleID: f.ID, Du: du, Au: au})
	if err != nil || len(l) == 0 {
		return nil, err
	}
	n, err := m.comptes(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	var out []appli.Echeance
	for _, x := range l {
		if x.Jour >= du && x.Jour < au {
			t := x.Titre
			if h := horaire(x); h != "" {
				t += " · " + h
			}
			out = append(out, appli.Echeance{Jour: jourDe(x.Jour, debut.Location()), Emoji: "🎉", Titre: t, URL: adresse(x.ID), Module: mod})
		}
		if manque := n[x.ID].Attente; manque > 0 && x.ReponseAvant >= du && x.ReponseAvant < au && x.ReponseAvant != x.Jour {
			out = append(out, appli.Echeance{Jour: jourDe(x.ReponseAvant, debut.Location()), Emoji: "💌", Titre: x.Titre + " : " + appli.Pluriel(manque, "invité n'a pas répondu", "invités n'ont pas répondu"),
				URL: adresse(x.ID), Module: mod, Parents: true})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.FetesFamille(ctx, c.Famille.ID)
	var out []appli.Resultat
	for _, f := range l {
		if texte.Contient(f.Titre, q) {
			out = append(out, appli.Resultat{Emoji: "🎉", Titre: f.Titre, Detail: quand(f, c), URL: adresse(f.ID)})
		}
	}
	return out, err
}

// menage : une fois par jour, ce que les invités ont écrit il y a longtemps.
func (m *Module) menage(ctx context.Context, maintenant time.Time) {
	if err := m.a.Q.OublierInvites(ctx, maintenant.AddDate(0, 0, -joursGardes).Format(formatJour)); err != nil {
		m.a.Journal.Warn("fêtes : ménage", "erreur", err)
	}
}
