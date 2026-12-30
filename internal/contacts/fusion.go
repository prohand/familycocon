// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// Longueur des textes d'une fiche (caractères).
const (
	notesMax = 2000
	ideesMax = 1000
)

// Citation : un endroit de l'application qui cite ce contact.
type Citation struct {
	Emoji, Texte, URL string
}

// citations : « 🐾 Rex · vétérinaire », « 🚗 La Clio · garage »,
// « 🗓️ 2 événements », pour la fiche (et la confirmation de suppression).
func (m *Module) citations(ctx context.Context, c *appli.Contexte, id int64) ([]Citation, error) {
	var out []Citation
	nid := sql.NullInt64{Int64: id, Valid: true}
	if c.Voit("animaux") {
		l, err := m.a.Q.CitesAnimaux(ctx, donnees.CitesAnimauxParams{FamilleID: c.Famille.ID, VeterinaireID: nid})
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			out = append(out, Citation{"🐾", x.Nom + " · vétérinaire", "/animaux/" + strconv.FormatInt(x.ID, 10)})
		}
	}
	if c.Voit("vehicules") {
		l, err := m.a.Q.CitesVehicules(ctx, donnees.CitesVehiculesParams{Contact: nid, FamilleID: c.Famille.ID})
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			role := "assureur"
			switch {
			case x.Garage == 1 && x.Assureur == 1:
				role = "garage et assureur"
			case x.Garage == 1:
				role = "garage"
			}
			out = append(out, Citation{"🚗", x.Nom + " · " + role, "/vehicules/" + strconv.FormatInt(x.ID, 10)})
		}
	}
	if c.Voit("garanties") {
		l, err := m.a.Q.CitesGaranties(ctx, donnees.CitesGarantiesParams{FamilleID: c.Famille.ID, MagasinID: nid})
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			out = append(out, Citation{"🧾", x.Nom + " · magasin", "/garanties/" + strconv.FormatInt(x.ID, 10)})
		}
	}
	if c.Voit("activites") {
		l, err := m.a.Q.CitesActivites(ctx, donnees.CitesActivitesParams{FamilleID: c.Famille.ID, ContactID: nid})
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			out = append(out, Citation{"🥋", x.Nom + " · contact", "/activites/" + strconv.FormatInt(x.ID, 10)})
		}
	}
	if c.Voit("agenda") {
		n, err := m.a.Q.CitesEvenements(ctx, donnees.CitesEvenementsParams{FamilleID: c.Famille.ID, ContactID: id})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			out = append(out, Citation{"🗓️", appli.Pluriel(int(n), "événement de l'agenda", "événements de l'agenda"), ""})
		}
	}
	return out, nil
}

// doublons : les autres fiches qui ont le même nom (sans majuscules ni
// accents) ou le même numéro de téléphone.
func (m *Module) doublons(ctx context.Context, c *appli.Contexte, ct donnees.Contact) ([]donnees.Contact, error) {
	tous, err := m.a.Q.ContactsFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	tels := map[string]bool{}
	for _, t := range []string{ct.Telephone, ct.TelFixe, ct.TelTravail} {
		if n := NumeroCompare(t); len(n) >= 6 {
			tels[n] = true
		}
	}
	nom := texte.Plier(strings.TrimSpace(ct.Nom))
	var out []donnees.Contact
	for _, x := range tous {
		if x.ID == ct.ID {
			continue
		}
		pareil := texte.Plier(strings.TrimSpace(x.Nom)) == nom
		for _, t := range []string{x.Telephone, x.TelFixe, x.TelTravail} {
			if n := NumeroCompare(t); n != "" && tels[n] {
				pareil = true
			}
		}
		if pareil && peutVoir(c, x) {
			out = append(out, x)
		}
	}
	return out, nil
}

// numerosFusion : les numéros de l'ancienne fiche que la fiche gardée n'a
// pas vont dans ses cases vides ; ceux qui restent sont rendus (ils iront
// dans les notes : rien n'est perdu).
func numerosFusion(g *donnees.Contact, ancien donnees.Contact) (reste []string) {
	cases := []*string{&g.Telephone, &g.TelFixe, &g.TelTravail}
	// Un texte sans numéro (« voir Marie ») est comparé tel quel.
	cle := func(t string) string {
		if n := NumeroCompare(t); n != "" {
			return n
		}
		return strings.ToLower(strings.TrimSpace(t))
	}
	connus := map[string]bool{"": true} // une case vide : rien à reprendre
	for _, t := range cases {
		connus[cle(*t)] = true
	}
	// D'abord chacun dans la même case, puis dans une autre case vide.
	attente := []string{}
	for i, t := range []string{ancien.Telephone, ancien.TelFixe, ancien.TelTravail} {
		if connus[cle(t)] {
			continue
		}
		connus[cle(t)] = true
		if strings.TrimSpace(*cases[i]) == "" {
			*cases[i] = t
			continue
		}
		attente = append(attente, t)
	}
	for _, t := range attente {
		place := false
		for _, k := range cases {
			if strings.TrimSpace(*k) == "" {
				*k, place = t, true
				break
			}
		}
		if !place {
			reste = append(reste, t)
		}
	}
	return reste
}

// premierRempli : a s'il est rempli, sinon b.
func premierRempli(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// fusionner : la fiche {id} garde tout ; l'autre (« ancien ») lui donne ce
// qui lui manque, ses liens (vétérinaire, garage, magasin, agenda,
// interventions) passent sur elle, puis elle est supprimée.
func (m *Module) fusionner(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	garde, ok := m.contact(r, c)
	if !ok || !actif(c) {
		m.a.Echec(w, r, http.StatusNotFound, "Contact introuvable.")
		return
	}
	idAncien, _ := strconv.ParseInt(r.PostFormValue("autre"), 10, 64)
	ancien, err := m.a.Q.ContactParID(ctx, donnees.ContactParIDParams{ID: idAncien, FamilleID: c.Famille.ID})
	if err != nil || ancien.ID == garde.ID {
		m.a.Echec(w, r, http.StatusNotFound, "Contact à fusionner introuvable.")
		return
	}
	g := garde
	// « Autres » (contact importé, jamais rangé) ne passe pas devant une vraie relation.
	if g.Relation == "" || (g.Relation == "autre" && ancien.Relation != "") {
		g.Relation = ancien.Relation
	}
	g.Naissance = premierRempli(g.Naissance, ancien.Naissance)
	autresNumeros := numerosFusion(&g, ancien)
	g.Email = premierRempli(g.Email, ancien.Email)
	g.Adresse = premierRempli(g.Adresse, ancien.Adresse)
	g.Societe = premierRempli(g.Societe, ancien.Societe)
	g.Metier = premierRempli(g.Metier, ancien.Metier)
	g.Site = premierRempli(g.Site, ancien.Site)
	g.Favori = max(g.Favori, ancien.Favori)
	g.Pro = max(g.Pro, ancien.Pro)
	g.Groupes = strings.Join(Groupes(g.Groupes+","+ancien.Groupes), ", ")
	// Une fiche a 10 groupes au plus : refusé plutôt que d'en perdre.
	for _, x := range Groupes(ancien.Groupes) {
		if !slices.ContainsFunc(Groupes(g.Groupes), func(y string) bool { return strings.EqualFold(x, y) }) {
			m.a.Echec(w, r, http.StatusBadRequest, "Les deux fiches réunies ont plus de 10 groupes : enlevez-en d'abord.")
			return
		}
	}
	if ancien.Notes != "" && !strings.Contains(g.Notes, ancien.Notes) {
		g.Notes = strings.TrimSpace(g.Notes + "\n" + ancien.Notes)
	}
	// Ce qui diffère d'une fiche à l'autre et n'a pas de place : noté.
	for _, t := range autresNumeros {
		g.Notes = strings.TrimSpace(g.Notes + "\nAutre numéro : " + t)
	}
	for _, x := range []struct{ nom, garde, ancien string }{
		{"Autre nom", g.Nom, ancien.Nom}, {"Autre e-mail", g.Email, ancien.Email}, {"Autre adresse", g.Adresse, ancien.Adresse},
		{"Autre date de naissance", g.Naissance, ancien.Naissance}, {"Autre société", g.Societe, ancien.Societe},
		{"Autre métier", g.Metier, ancien.Metier}, {"Autre site", g.Site, ancien.Site},
	} {
		if a := strings.Join(strings.Fields(x.ancien), " "); a != "" && !strings.EqualFold(a, strings.Join(strings.Fields(x.garde), " ")) {
			g.Notes = strings.TrimSpace(g.Notes + "\n" + x.nom + " : " + a)
		}
	}
	if ancien.Idees != "" && !strings.Contains(g.Idees, ancien.Idees) {
		g.Idees = strings.TrimSpace(g.Idees + "\n" + ancien.Idees)
	}
	// Trop long : refusé (couper perdrait du texte sans le dire).
	if utf8.RuneCountInString(g.Notes) > notesMax || utf8.RuneCountInString(g.Idees) > ideesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Les notes des deux fiches réunies sont trop longues (%d caractères au plus, %d pour les idées de cadeaux) : raccourcissez-les d'abord.", notesMax, ideesMax))
		return
	}
	gid, aid := sql.NullInt64{Int64: g.ID, Valid: true}, sql.NullInt64{Int64: ancien.ID, Valid: true}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ModifierContact(ctx, donnees.ModifierContactParams{Nom: g.Nom, Relation: g.Relation, Naissance: g.Naissance,
			Telephone: g.Telephone, TelFixe: g.TelFixe, TelTravail: g.TelTravail, Email: g.Email, Adresse: g.Adresse,
			Societe: g.Societe, Metier: g.Metier, Site: g.Site, Favori: g.Favori, Pro: g.Pro, Groupes: g.Groupes,
			Notes: g.Notes, Idees: g.Idees, ModifieLe: time.Now().Unix(), ID: g.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		f := c.Famille.ID
		for _, e := range []error{
			q.FusionAnimaux(ctx, donnees.FusionAnimauxParams{Garde: gid, FamilleID: f, Ancien: aid}),
			q.FusionGarages(ctx, donnees.FusionGaragesParams{Garde: gid, FamilleID: f, Ancien: aid}),
			q.FusionAssureurs(ctx, donnees.FusionAssureursParams{Garde: gid, FamilleID: f, Ancien: aid}),
			q.FusionMagasins(ctx, donnees.FusionMagasinsParams{Garde: gid, FamilleID: f, Ancien: aid}),
			q.FusionActivites(ctx, donnees.FusionActivitesParams{Garde: gid, FamilleID: f, Ancien: aid}),
			q.FusionEvenements(ctx, donnees.FusionEvenementsParams{Garde: g.ID, Ancien: ancien.ID}),
			q.FusionEcheances(ctx, donnees.FusionEcheancesParams{Garde: g.ID, FamilleID: f, Ancien: ancien.ID}),
			q.FusionCarnet(ctx, donnees.FusionCarnetParams{Garde: g.ID, FamilleID: f, Ancien: ancien.ID}),
		} {
			if e != nil {
				return e
			}
		}
		return q.SupprimerContact(ctx, donnees.SupprimerContactParams{ID: ancien.ID, FamilleID: f})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, modContacts, "")
	m.a.Flash(w, fmt.Sprintf("Fiches fusionnées : %s", g.Nom))
	m.a.Rediriger(w, r, fmt.Sprintf("/contacts/%d", g.ID))
}
