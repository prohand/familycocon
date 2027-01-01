// SPDX-License-Identifier: GPL-3.0-or-later

// Package foyer : trois modules bâtis sur le même modèle (liste, fiche,
// échéances et carnet via le paquet suivi) :
//   - Véhicules : contrôle technique, assurance, vidange, kilométrage ;
//   - Animaux : vaccins, vermifuge, vétérinaire ;
//   - Prestataires : plombier, nounou, ramonage… et leurs interventions ;
//   - Garanties : appareils achetés, fin de garantie, facture ;
//   - Activités : le judo, la musique, leurs papiers ;
//   - Papiers : carte d'identité, passeport, permis (parents) ;
//   - Santé : rendez-vous, vaccins, taille et poids de chaque membre (parents).
//
// Droits : tout le monde consulte, ajoute et corrige ; seuls les parents
// suppriment.
package foyer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
	"familycocon/internal/suivi"
)

// Module : les trois modules du foyer.
type Module struct {
	a *appli.App
	s *suivi.Suivi
}

// Brancher ajoute les routes des trois modules.
func Brancher(a *appli.App, s *suivi.Suivi) {
	m := &Module{a: a, s: s}
	m.brancherVehicules()
	m.brancherAnimaux()
	m.brancherPrestataires()
	m.brancherGaranties()
	m.brancherActivites()
	m.brancherPapiers()
	m.brancherSante()
	m.brancherDocuments()
}

// Element : une ligne de la liste d'un module.
type Element struct {
	URL, Emoji, Nom, Detail string
	Alerte                  string          // échéance en retard ou proche
	Membre                  *donnees.Membre // fiche d'une personne : son visage, pas l'emoji
}

type vueListe struct {
	Titre, Emoji, Module, Nouveau, TexteNouveau, Vide string
	Elements                                          []Element
	Anciens                                           []Element // véhicules vendus, activités arrêtées
	TitreAnciens                                      string
	Replier                                           bool   // Anciens repliés (garanties finies)
	Fuelio                                            string // import Fuelio de tous les véhicules (adresse)
	FuelioBudget                                      []OptionBudget
}

// Lien : un bouton de la fiche (appeler, écrire, site…).
type Lien struct {
	URL          template.URL // tel:, sms:, mailto: ou http(s), construit ici
	Emoji, Texte string
	Externe      bool
}

type vueFiche struct {
	Retour, TitreRetour string
	Emoji, Nom, Sous    string
	Infos               []string
	Notes               string // notes de la fiche, mises en forme (internal/riche)
	Liens               []Lien
	Suivi               *suivi.Bloc
	TitreSuivi          string
	TitreCarnet         string
	Modifier, Supprimer string
	Corbeille           bool           // supprimé : gardé 30 jours dans la corbeille
	KmURL               string         // formulaire « kilométrage » (véhicules)
	FuelioURL           string         // reprise d'une sauvegarde Fuelio (véhicules, parents)
	FuelioBudget        []OptionBudget // « 💶 Ajouter aussi au budget » de la reprise (parents, budget activé)
	Kilometrage         int64          // compteur noté sur le véhicule
	Ouvrir              string         // fenêtre d'ajout à ouvrir (« plein », « entretien »)
	// Documents de la fiche (carte grise, carnet de vaccins, facture…) :
	// véhicules, animaux, garanties.
	Joints   *appli.VueJoints
	Mesures  *VueMesures // taille et poids (santé)
	Autres   []Lien      // les autres véhicules (fenêtre « Ajouter un plein »)
	Contacts []ContactCite
}

// ContactCite : un contact du carnet cité par la fiche (vétérinaire, garage…).
type ContactCite struct {
	Role, Nom, URL string
	Tel            string // pour « appeler »
}

// contactsChoix : les contacts du carnet, pour les listes de choix (nom et
// métier seulement). En cas d'erreur : liste vide, et une ligne au journal.
// Vide aussi si aucun module ouvert à ce membre ne montre le carnet.
func (m *Module) contactsChoix(ctx context.Context, c *appli.Contexte) []donnees.ContactsChoixRow {
	if !montreCarnet(c) {
		return nil
	}
	l, err := m.a.Q.ContactsChoix(ctx, c.Famille.ID)
	if err != nil {
		m.a.Journal.Error("foyer : liste des contacts", "erreur", err)
	}
	// Prestataires seul : les contacts « pro », comme dans le carnet.
	return slices.DeleteFunc(l, func(x donnees.ContactsChoixRow) bool { return !contacts.PeutVoir(c, x.Pro) })
}

// ObjetsMax : véhicules ou animaux par famille (garde-fou).
const ObjetsMax = 100

// montreCarnet : un module qui montre le carnet de contacts est-il ouvert ?
func montreCarnet(c *appli.Contexte) bool {
	return contacts.PeutVoir(c, 1)
}

// lireContact : le contact choisi dans le champ (seulement de la famille).
// Pas de champ dans le formulaire (carnet fermé à ce membre), ou ancien
// contact que ce membre ne voit pas (absent de sa liste) : l'ancien est gardé.
func (m *Module) lireContact(r *http.Request, c *appli.Contexte, champ string, ancien sql.NullInt64) sql.NullInt64 {
	if _, envoye := r.PostForm[champ]; !envoye || !montreCarnet(c) {
		return ancien
	}
	id, _ := strconv.ParseInt(r.PostFormValue(champ), 10, 64)
	if x, err := m.a.Q.ContactParID(r.Context(), donnees.ContactParIDParams{ID: id, FamilleID: c.Famille.ID}); err != nil || !contacts.PeutVoir(c, x.Pro) {
		if ancien.Valid {
			if y, err := m.a.Q.ContactParID(r.Context(), donnees.ContactParIDParams{ID: ancien.Int64, FamilleID: c.Famille.ID}); err == nil && !contacts.PeutVoir(c, y.Pro) {
				return ancien
			}
		}
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: id, Valid: true}
}

// citer : le contact id (s'il existe encore), pour la fiche.
func (m *Module) citer(ctx context.Context, c *appli.Contexte, role string, id sql.NullInt64) (ContactCite, bool) {
	// Rien si aucun module ne montre le carnet.
	if !id.Valid || !montreCarnet(c) {
		return ContactCite{}, false
	}
	x, err := m.a.Q.ContactParID(ctx, donnees.ContactParIDParams{ID: id.Int64, FamilleID: c.Famille.ID})
	if err != nil || !contacts.PeutVoir(c, x.Pro) {
		return ContactCite{}, false
	}
	tel := contacts.PremierTel(x.Telephone, x.TelFixe, x.TelTravail)
	return ContactCite{Role: role, Nom: x.Nom, URL: fmt.Sprintf("/contacts/%d", x.ID), Tel: contacts.LienTel(tel)}, true
}

// alertes : pour chaque objet du module, sa prochaine échéance si elle est
// en retard ou proche (une requête pour toute la liste).
func (m *Module) alertes(ctx context.Context, c *appli.Contexte, module string) map[int64]string {
	al, err := m.s.Alertes(ctx, c, module)
	if err != nil {
		m.a.Journal.Error("foyer : échéances", "module", module, "erreur", err)
	}
	return al
}

func idDe(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// modulesDocuments : les fiches qui ont des documents joints (carte grise,
// assurance, passeport et vaccins, facture et notice). Tout le monde les
// voit (comme la fiche) ; les parents seuls en ajoutent ou en retirent.
var modulesDocuments = map[string]bool{modVehicules: true, modAnimaux: true, modGaranties: true, modActivites: true, modPapiers: true, modSante: true}

// brancherDocuments : droits des documents de ces fiches.
func (m *Module) brancherDocuments() {
	existe := map[string]func(ctx context.Context, famille, id int64) bool{
		modVehicules: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.VehiculeParID(ctx, donnees.VehiculeParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
		modAnimaux: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.AnimalParID(ctx, donnees.AnimalParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
		modGaranties: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.GarantieParID(ctx, donnees.GarantieParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
		modActivites: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.ActiviteParID(ctx, donnees.ActiviteParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
		modPapiers: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.PapierParID(ctx, donnees.PapierParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
		modSante: func(ctx context.Context, famille, id int64) bool {
			_, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: id, FamilleID: famille})
			return err == nil
		},
	}
	for module, f := range existe {
		m.a.AjouterJoints(module, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
			voir := c.Voit(module) && f(ctx, c.Famille.ID, id)
			return voir, voir && c.EstParent()
		})
	}
}

func (m *Module) afficherFiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte, module string, objet int64, v vueFiche) {
	b, err := m.s.Bloc(r.Context(), c, module, objet)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Véhicules : onglets « Pleins » et « Chiffres », fenêtres d'ajout.
	if b.Onglets {
		ctx, q := r.Context(), r.URL.Query()
		var err error
		switch q.Get("onglet") {
		case suivi.OngletPleins:
			b.Onglet = suivi.OngletPleins
			err = m.s.ChargerPleins(ctx, c, b)
		case suivi.OngletChiffres:
			b.Onglet = suivi.OngletChiffres
			err = m.s.ChargerChiffres(ctx, c, b, q.Get("periode"), q.Get("du"), q.Get("au"))
		}
		if err == nil {
			err = m.s.ChargerAjout(ctx, c, b)
		}
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		// Celui de la fiche (il suit le carnet) : après un changement de
		// compteur, le plus haut du carnet est celui de l'ancien.
		if b.Compteur = v.Kilometrage; b.Compteur == 0 {
			b.Compteur = b.KmMax
		}
		v.Ouvrir = q.Get("ajout") // « plein » ou « entretien » : fenêtre ouverte tout de suite
	}
	v.Suivi = b
	if modulesDocuments[module] {
		j, err := m.a.Joints(r.Context(), c, module, objet, c.EstParent(), r.URL.Path)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		v.Joints = &j
	}
	m.a.Afficher(w, r, c, "foyer/fiche", v.Nom, module, v)
}

// supprimerObjet : l'objet, ses échéances et son carnet, ensemble.
func (m *Module) supprimerObjet(w http.ResponseWriter, r *http.Request, c *appli.Contexte, module string, id int64, nom, retour string,
	suppr func(ctx context.Context, q *donnees.Queries) error) {
	ctx := r.Context()
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := suppr(ctx, q); err != nil {
			return err
		}
		return m.s.SupprimerObjet(ctx, q, c.Famille.ID, module, id)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, module, "")
	m.a.Flash(w, nom+" supprimé(e)")
	m.a.Rediriger(w, r, retour)
}

// age : voir appli.Age.
func age(naissance string, maintenant time.Time) string { return appli.Age(naissance, maintenant) }

// errTropLong : un champ dépasse sa longueur (le formulaire affiche son
// propre message).
var errTropLong = errors.New("champ trop long")

// texte : champ de formulaire nettoyé, au plus max caractères.
func texte(r *http.Request, champ string, max int) (string, error) {
	v := strings.TrimSpace(r.PostFormValue(champ))
	if utf8.RuneCountInString(v) > max {
		return "", errTropLong
	}
	return v, nil
}

// lireKm : « 45 000 », « 45000 km » → 45000. Vide : 0 (inconnu). ok = faux
// si ce n'est pas un nombre entre 0 et 5 millions.
func lireKm(s string) (int64, bool) { return suivi.LireKm(s) }
