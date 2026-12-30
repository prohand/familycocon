// SPDX-License-Identifier: GPL-3.0-or-later

// Package frais : l'argent qu'on avance et qui doit revenir.
//   - frais.go : les frais de santé (« Orthodontiste, 60 € »), avec ce que
//     rendent la Sécu et la mutuelle, et un rappel si rien n'arrive ;
//   - partages.go : les frais partagés avec l'autre parent (« cantine 80 €,
//     moitié chacun »), le solde, et un relevé à lui envoyer.
//
// Droits : les parents seulement.
package frais

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Frais.
type Module struct{ a *appli.App }

const mod = "frais"

// Bornes.
const (
	fraisMax   = 1000 // par famille (la requête FraisFamille en lit autant)
	retoursMax = 20   // par frais
	titreMax   = 80
	finisVus   = 40
	attente    = 1 // mois sans nouvelle avant le rappel
)

const formatJour = "2006-01-02"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /frais", mod, appli.Parent, m.page)
	a.Route("GET /frais/nouveau", mod, appli.Parent, m.nouveau)
	a.Route("POST /frais", mod, appli.Parent, m.creer)
	a.Route("GET /frais/{id}", mod, appli.Parent, m.fiche)
	a.Route("POST /frais/{id}", mod, appli.Parent, m.modifier)
	a.Route("POST /frais/{id}/retours", mod, appli.Parent, m.ajouterRetour)
	a.Route("POST /frais/{id}/retours/{retour}/supprimer", mod, appli.Parent, m.supprimerRetour)
	a.Route("POST /frais/{id}/relance", mod, appli.Parent, m.relance)
	a.Route("POST /frais/{id}/clore", mod, appli.Parent, m.clore)
	a.Route("POST /frais/{id}/supprimer", mod, appli.Parent, m.supprimer)
	m.brancherPartages()
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "💸", Texte: "Un frais de santé à rembourser", URL: "/frais/nouveau"})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "⚖️", Texte: "Un frais partagé", URL: "/partages"})
}

// Source : qui rembourse.
type Source struct{ Cle, Nom, De string }

// Sources, dans l'ordre où l'argent arrive.
var Sources = []Source{
	{"secu", "Sécu", "de la Sécu"},
	{"mutuelle", "Mutuelle", "de la mutuelle"},
	{"autre", "Autre", "d'ailleurs"},
}

func sourceParCle(cle string) (Source, bool) {
	for _, s := range Sources {
		if s.Cle == cle {
			return s, true
		}
	}
	return Source{}, false
}

// suivi : un frais et où il en est.
type suivi struct {
	donnees.FraisFamilleRow
	Pour    string // prénom
	Date    string
	Attend  []string // « de la Sécu », « de la mutuelle » : rien reçu encore
	Reste   int64    // à notre charge pour l'instant
	Fini    bool
	Relance bool // rien reçu depuis un mois
}

// Manque : « de la Sécu ni de la mutuelle ».
func (s suivi) Manque() string { return strings.Join(s.Attend, " ni ") }

func suivre(x donnees.FraisFamilleRow, maintenant time.Time) suivi {
	s := suivi{FraisFamilleRow: x, Reste: max(0, x.Montant-x.Recu)}
	if j, err := time.ParseInLocation(formatJour, x.Jour, maintenant.Location()); err == nil {
		s.Date = appli.DateCourte(j, maintenant)
	}
	if x.Clos == 0 && s.Reste > 0 {
		if x.Secu == 1 && x.NbSecu == 0 {
			s.Attend = append(s.Attend, Sources[0].De)
		}
		if x.Mutuelle == 1 && x.NbMutuelle == 0 {
			s.Attend = append(s.Attend, Sources[1].De)
		}
	}
	s.Fini = len(s.Attend) == 0
	s.Relance = !s.Fini && x.Rappel <= repetition.CleJour(maintenant)
	return s
}

// tous : les frais de la famille, du plus récent au plus ancien.
func (m *Module) tous(ctx context.Context, famille int64, maintenant time.Time) ([]suivi, error) {
	l, err := m.a.Q.FraisFamille(ctx, famille)
	if err != nil {
		return nil, err
	}
	out := make([]suivi, 0, len(l))
	for _, x := range l {
		out = append(out, suivre(x, maintenant))
	}
	return out, nil
}

type vue struct {
	EnCours, Finis []suivi
	Attendu        int64 // encore dehors
	Annee          string
	Paye, Rendu    int64 // cette année
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.tous(ctx, c.Famille.ID, c.Maintenant())
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	parID := appli.MembresParID(membres)
	v := vue{Annee: c.Maintenant().Format("2006")}
	for _, x := range l {
		if mb := parID[x.MembreID.Int64]; mb != nil {
			x.Pour = mb.Nom
		}
		if strings.HasPrefix(x.Jour, v.Annee) {
			v.Paye += x.Montant
			v.Rendu += x.Recu
		}
		if !x.Fini {
			v.Attendu += x.Reste
			v.EnCours = append(v.EnCours, x)
		} else if len(v.Finis) < finisVus {
			v.Finis = append(v.Finis, x)
		}
	}
	m.a.Afficher(w, r, c, "frais/liste", "Frais", mod, v)
}

type formFrais struct {
	Nouveau    bool
	F          donnees.Frais
	Montant    string
	Membres    []donnees.Membre
	Aujourdhui string
	Budget     bool
	TitreMax   int
}

type vueFiche struct {
	formFrais
	S       suivi
	Retours []retour
	Sources []Source
	Propose string // la source encore attendue, choisie d'avance
}

type retour struct {
	donnees.FraisRetour
	Nom, Date string
}

func (m *Module) nouveau(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	auj := repetition.CleJour(c.Maintenant())
	m.a.Afficher(w, r, c, "frais/nouveau", "Frais de santé", mod, formFrais{Nouveau: true, F: donnees.Frais{Jour: auj, Secu: 1, Mutuelle: 1},
		Membres: membres, Aujourdhui: auj, Budget: c.Voit("budget"), TitreMax: titreMax})
}

// frais : celui de l'adresse ({id}).
func (m *Module) frais(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Frais, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.FraisParID(r.Context(), donnees.FraisParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce frais n'existe plus.")
		return x, false
	}
	return x, true
}

// etat : le frais avec ses retours comptés.
func etat(x donnees.Frais, retours []donnees.FraisRetour, maintenant time.Time) suivi {
	y := donnees.FraisFamilleRow{ID: x.ID, FamilleID: x.FamilleID, MembreID: x.MembreID, Titre: x.Titre, Jour: x.Jour, Montant: x.Montant,
		Secu: x.Secu, Mutuelle: x.Mutuelle, Clos: x.Clos, Rappel: x.Rappel, OperationID: x.OperationID, CreePar: x.CreePar, CreeLe: x.CreeLe}
	for _, r := range retours {
		y.Recu += r.Montant
		switch r.Source {
		case "secu":
			y.NbSecu++
		case "mutuelle":
			y.NbMutuelle++
		}
	}
	return suivre(y, maintenant)
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	l, err := m.a.Q.RetoursFrais(ctx, x.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	maintenant := c.Maintenant()
	v := vueFiche{S: etat(x, l, maintenant), Sources: Sources, Propose: "autre", formFrais: formFrais{F: x, Montant: budget.MontantSaisie(x.Montant),
		Membres: membres, Aujourdhui: repetition.CleJour(maintenant), Budget: c.Voit("budget"), TitreMax: titreMax}}
	if mb := appli.MembresParID(membres)[x.MembreID.Int64]; mb != nil {
		v.S.Pour = mb.Nom
	}
	switch {
	case x.Secu == 1 && v.S.NbSecu == 0:
		v.Propose = "secu"
	case x.Mutuelle == 1 && v.S.NbMutuelle == 0:
		v.Propose = "mutuelle"
	}
	for _, y := range l {
		s, _ := sourceParCle(y.Source)
		z := retour{FraisRetour: y, Nom: s.Nom}
		if j, err := time.ParseInLocation(formatJour, y.Jour, c.Lieu); err == nil {
			z.Date = appli.DateCourte(j, maintenant)
		}
		v.Retours = append(v.Retours, z)
	}
	m.a.Afficher(w, r, c, "frais/fiche", x.Titre, mod, v)
}

// jourPasse : une date de 2000 à aujourd'hui.
func jourPasse(s, aujourdhui string) bool {
	j, err := time.Parse(formatJour, s)
	return err == nil && j.Year() >= 2000 && s <= aujourdhui
}

// dansUnMois : le jour du rappel, un mois après jour.
func dansUnMois(jour string) string {
	j, err := time.Parse(formatJour, jour)
	if err != nil {
		return jour
	}
	return repetition.CleJour(repetition.AjouterMois(j, attente))
}

// pourQui : le membre choisi (champ « membre »), s'il est de la famille.
func (m *Module) pourQui(r *http.Request, c *appli.Contexte) (sql.NullInt64, error) {
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		return sql.NullInt64{}, err
	}
	id, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	return sql.NullInt64{Int64: id, Valid: appli.MembresParID(membres)[id] != nil}, nil
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func (m *Module) lire(r *http.Request, c *appli.Contexte) (x donnees.Frais, msg string, err error) {
	x.Titre = strings.Join(strings.Fields(r.PostFormValue("titre")), " ")
	x.Jour = r.PostFormValue("jour")
	if n := utf8.RuneCountInString(x.Titre); n < 1 || n > titreMax {
		return x, "Dites ce que c'est, en 80 caractères au plus.", nil
	}
	if !jourPasse(x.Jour, repetition.CleJour(c.Maintenant())) {
		return x, "Date invalide (pas dans le futur).", nil
	}
	if x.Montant, err = budget.LireMontant(r.PostFormValue("montant")); err != nil {
		return x, "Montant invalide (ex. : 60 ou 58,50).", nil
	}
	if r.PostFormValue("secu") == "1" {
		x.Secu = 1
	}
	if r.PostFormValue("mutuelle") == "1" {
		x.Mutuelle = 1
	}
	x.MembreID, err = m.pourQui(r, c)
	return x, "", err
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg, err := m.lire(r, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	auBudget := r.PostFormValue("budget") == "1" && c.Voit("budget")
	plein := false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.CompterFrais(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		if plein = n >= fraisMax; plein {
			return nil
		}
		// Double envoi : le même frais, pour la même personne, noté à l'instant.
		if deja, err := q.FraisIdentiqueRecent(ctx, donnees.FraisIdentiqueRecentParams{FamilleID: c.Famille.ID, Membre: x.MembreID.Int64, Titre: x.Titre,
			Jour: x.Jour, Montant: x.Montant, CreePar: appli.IDMembre(c), Depuis: time.Now().Unix() - 10}); err != nil || deja > 0 {
			return err
		}
		var op sql.NullInt64
		if auBudget {
			o, err := budget.Ajouter(ctx, q, c, budget.Ecriture{Montant: x.Montant, Categorie: "sante", Libelle: x.Titre, Jour: x.Jour})
			if err != nil {
				return err
			}
			op = sql.NullInt64{Int64: o.ID, Valid: true}
		}
		return q.CreerFrais(ctx, donnees.CreerFraisParams{FamilleID: c.Famille.ID, MembreID: x.MembreID, Titre: x.Titre, Jour: x.Jour, Montant: x.Montant,
			Secu: x.Secu, Mutuelle: x.Mutuelle, Rappel: dansUnMois(x.Jour), OperationID: op,
			CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if plein {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 1000 frais : supprimez-en d'abord.")
		return
	}
	m.publier(c, auBudget)
	m.a.Flash(w, x.Titre+" : c'est noté ✓")
	m.a.Rediriger(w, r, "/frais")
}

// publier : les pages ouvertes se rechargent (celles du budget aussi).
func (m *Module) publier(c *appli.Contexte, budget bool) {
	m.a.Publier(c, mod, "")
	if budget {
		m.a.Publier(c, "budget", "")
	}
}

func adresse(id int64) string { return "/frais/" + strconv.FormatInt(id, 10) }

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	ancien, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	x, msg, err := m.lire(r, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// Autre date : le rappel la suit, sauf s'il a été repoussé.
	x.Rappel = ancien.Rappel
	if ancien.Rappel == dansUnMois(ancien.Jour) {
		x.Rappel = dansUnMois(x.Jour)
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.RetoursFrais(ctx, ancien.ID)
		if err != nil {
			return err
		}
		var recu int64
		for _, y := range l {
			recu += y.Montant
		}
		if x.Montant < recu {
			msg = appli.Montant(recu, c.Famille.Devise) + " sont déjà revenus : le montant payé ne peut pas être plus petit."
			return nil
		}
		if err := q.ModifierFrais(ctx, donnees.ModifierFraisParams{MembreID: x.MembreID, Titre: x.Titre, Jour: x.Jour, Montant: x.Montant,
			Secu: x.Secu, Mutuelle: x.Mutuelle, Rappel: x.Rappel, ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil || !ancien.OperationID.Valid {
			return err
		}
		// Seulement ce qui change ici : ce qui a été corrigé dans Budget reste.
		op, err := q.OperationParID(ctx, donnees.OperationParIDParams{ID: ancien.OperationID.Int64, FamilleID: c.Famille.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil // retirée du budget à l'instant
		} else if err != nil {
			return err
		}
		if x.Montant != ancien.Montant {
			op.Montant = x.Montant
		}
		if x.Titre != ancien.Titre {
			op.Libelle = x.Titre
		}
		if x.Jour != ancien.Jour {
			op.Jour = x.Jour
		}
		return q.SuivreOperation(ctx, donnees.SuivreOperationParams{Montant: op.Montant, Libelle: op.Libelle, Jour: op.Jour,
			ID: op.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusConflict, msg)
		return
	}
	m.publier(c, ancien.OperationID.Valid)
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adresse(ancien.ID))
}

// ajouterRetour : ce que la Sécu, la mutuelle ou un autre a rendu. 0 : elle a
// répondu, mais ne rend rien.
func (m *Module) ajouterRetour(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	s, connue := sourceParCle(r.PostFormValue("source"))
	jour := r.PostFormValue("jour")
	montant, err := budget.LireMontantOuZero(r.PostFormValue("montant"))
	msg := ""
	switch {
	case !connue:
		msg = "Qui a remboursé ?"
	case !jourPasse(jour, repetition.CleJour(c.Maintenant())):
		msg = "Date invalide (pas dans le futur)."
	case err != nil:
		msg = "Montant invalide (ex. : 16,50 ; 0 si rien n'est rendu)."
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	auBudget := r.PostFormValue("budget") == "1" && montant > 0 && c.Voit("budget")
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.RetoursFrais(ctx, x.ID)
		if err != nil {
			return err
		}
		if len(l) >= retoursMax {
			msg = "20 remboursements au plus par frais."
			return nil
		}
		recu := montant
		for _, y := range l {
			recu += y.Montant
			// Double envoi : le même remboursement, tout juste noté.
			if y.Source == s.Cle && y.Jour == jour && y.Montant == montant {
				msg = "Ce remboursement est déjà noté."
			}
		}
		if recu > x.Montant {
			msg = "C'est plus que le montant payé : vérifiez le chiffre."
		}
		if msg != "" {
			return nil
		}
		var op sql.NullInt64
		if auBudget {
			o, err := budget.Ajouter(ctx, q, c, budget.Ecriture{Montant: montant, Categorie: "remboursements", Libelle: x.Titre + " (" + s.Nom + ")", Jour: jour})
			if err != nil {
				return err
			}
			op = sql.NullInt64{Int64: o.ID, Valid: true}
		}
		if err := q.CreerRetourFrais(ctx, donnees.CreerRetourFraisParams{FraisID: x.ID, Source: s.Cle, Jour: jour, Montant: montant, OperationID: op}); err != nil {
			return err
		}
		// L'autre est encore attendu : un mois de plus à partir de maintenant.
		if d := dansUnMois(jour); d > x.Rappel {
			return q.RepousserFrais(ctx, donnees.RepousserFraisParams{Rappel: d, ID: x.ID, FamilleID: c.Famille.ID})
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusConflict, msg)
		return
	}
	m.publier(c, auBudget)
	m.a.Flash(w, "Remboursement noté ✓")
	m.a.Rediriger(w, r, adresse(x.ID))
}

// effacerRetour : un remboursement et ce qu'il a écrit au budget.
func effacerRetour(ctx context.Context, q *donnees.Queries, famille int64, y donnees.FraisRetour) error {
	if y.OperationID.Valid {
		if err := q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: y.OperationID.Int64, FamilleID: famille}); err != nil {
			return err
		}
	}
	_, err := q.SupprimerRetourFrais(ctx, donnees.SupprimerRetourFraisParams{ID: y.ID, FraisID: y.FraisID})
	return err
}

func (m *Module) supprimerRetour(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("retour"), 10, 64)
	trouve, auBudget := false, false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.RetoursFrais(ctx, x.ID)
		if err != nil {
			return err
		}
		for _, y := range l {
			if y.ID == id {
				trouve, auBudget = true, y.OperationID.Valid
				if err := effacerRetour(ctx, q, c.Famille.ID, y); err != nil {
					return err
				}
				// Il avait repoussé la relance d'un mois : elle revient.
				if x.Rappel != dansUnMois(y.Jour) {
					return nil
				}
				rappel := dansUnMois(x.Jour)
				for _, z := range l {
					if z.ID != id {
						rappel = max(rappel, dansUnMois(z.Jour))
					}
				}
				return q.RepousserFrais(ctx, donnees.RepousserFraisParams{Rappel: rappel, ID: x.ID, FamilleID: c.Famille.ID})
			}
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if !trouve {
		m.a.Echec(w, r, http.StatusNotFound, "Ce remboursement n'existe plus.")
		return
	}
	m.publier(c, auBudget)
	m.a.Flash(w, "Remboursement retiré")
	m.a.Rediriger(w, r, adresse(x.ID))
}

// relance : « J'ai relancé » : prochain rappel dans un mois.
func (m *Module) relance(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.RepousserFrais(r.Context(), donnees.RepousserFraisParams{Rappel: dansUnMois(repetition.CleJour(c.Maintenant())), ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.publier(c, false)
	m.a.Flash(w, "Noté : prochain rappel dans un mois")
	m.a.Rediriger(w, r, adresse(x.ID))
}

// clore : « On n'attend plus rien » ; annuler=1 : si, finalement.
func (m *Module) clore(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	clos, texte := int64(1), "Rangé : on n'attend plus rien"
	if r.PostFormValue("annuler") == "1" {
		clos, texte = 0, "De nouveau en attente"
	}
	if err := m.a.Q.CloreFrais(r.Context(), donnees.CloreFraisParams{Clos: clos, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.publier(c, false)
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(x.ID))
}

// supprimer : le frais, ses remboursements, et ce qu'ils ont écrit au budget.
func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.frais(w, r, c)
	if !ok {
		return
	}
	auBudget := x.OperationID.Valid
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.RetoursFrais(ctx, x.ID)
		if err != nil {
			return err
		}
		for _, y := range l {
			auBudget = auBudget || y.OperationID.Valid
			if err := effacerRetour(ctx, q, c.Famille.ID, y); err != nil {
				return err
			}
		}
		if x.OperationID.Valid {
			if err := q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: x.OperationID.Int64, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		return q.SupprimerFrais(ctx, donnees.SupprimerFraisParams{ID: x.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.publier(c, auBudget)
	m.a.Flash(w, x.Titre+" supprimé")
	m.a.Rediriger(w, r, "/frais")
}

// ---------- Ailleurs dans l'appli ----------

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.tous(ctx, c.Famille.ID, c.Maintenant())
	if err != nil {
		return appli.Resume{}
	}
	var attendu int64
	enCours, relances := 0, 0
	for _, x := range l {
		if x.Fini {
			continue
		}
		enCours++
		attendu += x.Reste
		if x.Relance {
			relances++
		}
	}
	switch {
	case relances > 0:
		return appli.Resume{Info: appli.Pluriel(relances, "frais à relancer", "frais à relancer"), Badge: relances}
	case enCours > 0:
		return appli.Resume{Info: appli.Montant(attendu, c.Famille.Devise) + " attendus"}
	}
	p, err := m.a.Q.PartagesFamille(ctx, c.Famille.ID)
	return appli.Resume{Info: "Santé, frais partagés", Vide: len(l) == 0 && err == nil && len(p) == 0}
}

// echeances : le jour où un remboursement aurait dû arriver.
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.tous(ctx, f.ID, debut)
	if err != nil {
		return nil, err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, x := range l {
		if x.Fini || x.Rappel < du || x.Rappel >= au {
			continue
		}
		if j, err := time.ParseInLocation(formatJour, x.Rappel, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: "Remboursement à vérifier : " + x.Titre, Emoji: "💸", URL: adresse(x.ID), Module: mod, Parents: true})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherFrais(ctx, donnees.ChercherFraisParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	p, err := m.a.Q.ChercherPartages(ctx, donnees.ChercherPartagesParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	date := func(jour string) string {
		j, err := time.ParseInLocation(formatJour, jour, c.Lieu)
		if err != nil {
			return ""
		}
		return appli.DateCourte(j, c.Maintenant())
	}
	var out []appli.Resultat
	for _, x := range l {
		out = append(out, appli.Resultat{Emoji: "💸", Titre: x.Titre, Detail: appli.Montant(x.Montant, c.Famille.Devise) + ", le " + date(x.Jour), URL: adresse(x.ID)})
	}
	for _, x := range p {
		out = append(out, appli.Resultat{Emoji: "⚖️", Titre: x.Libelle, Detail: "frais partagé, " + appli.Montant(x.Montant, c.Famille.Devise) + ", le " + date(x.Jour),
			URL: adressePartage(x.PartageID)})
	}
	return out, nil
}
