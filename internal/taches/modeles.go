// SPDX-License-Identifier: GPL-3.0-or-later

package taches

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

// Modèles de tâches (« Départ en vacances », avec ses sous-tâches) et copie
// d'une tâche : les deux ouvrent le formulaire d'une nouvelle tâche déjà
// rempli. Rien n'est écrit avant « Ajouter la tâche ».
//
//	/taches/nouvelle?modele=3        un modèle de la famille
//	/taches/nouvelle?idee=vacances   une idée toute prête (ci-dessous)
//	/taches/nouvelle?copie=12        une tâche
//
// Un modèle garde le titre, la description, les sous-tâches et « importante ».
// Il est vu comme la tâche d'où il vient : privée, son créateur seul ;
// « parents seulement », les parents.

// modelesMax : modèles par famille.
const modelesMax = 50

// idee : un modèle tout prêt.
type idee struct{ Cle, Emoji, Titre, Etapes string }

var idees = []idee{
	{"vacances", "🧳", "Départ en vacances", "Valises\nTrousse de toilette et médicaments\nPapiers et billets\nChargeurs\nVider le frigo\nSortir les poubelles\nFermer l'eau et les volets\nConfier les clés, le courrier, les plantes"},
	{"rentree", "🎒", "Préparer la rentrée", "Acheter les fournitures\nÉtiqueter les affaires\nEssayer vêtements et chaussures\nAssurance scolaire\nInscription à la cantine\nInscription aux activités"},
	{"anniversaire", "🎂", "Anniversaire d'enfant", "Choisir la date et le lieu\nEnvoyer les invitations\nCommander ou faire le gâteau\nBougies et décorations\nPrévoir les jeux\nPetits cadeaux pour les invités"},
	{"menage", "🧽", "Grand ménage", "Dépoussiérer\nLaver les vitres\nNettoyer le frigo et le four\nNettoyer la salle de bain\nLaver les rideaux et les couettes\nTrier les placards"},
	{"invites", "🍽️", "Recevoir des invités", "Choisir le menu\nFaire les courses\nRanger et nettoyer\nPréparer les lits\nMettre la table"},
}

// Emoji : celui qu'aura la tâche.
func (x modele) Emoji() string { return DevinerEmoji(x.Titre) }

type modele struct {
	donnees.TachesModele
	Modifiable bool
	NbEtapes   int
}

// modele : le modèle id, si ce membre le voit.
func (m *Module) modele(r *http.Request, c *appli.Contexte, id string) (donnees.TachesModele, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return donnees.TachesModele{}, sql.ErrNoRows
	}
	return m.a.Q.ModeleTacheParID(r.Context(), donnees.ModeleTacheParIDParams{ID: n, FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c)})
}

// preremplir : le formulaire d'une nouvelle tâche, depuis un modèle, une idée
// ou une tâche à copier (rien de demandé : inchangé).
func (m *Module) preremplir(r *http.Request, c *appli.Contexte, f *formTache) error {
	q := r.URL.Query()
	switch {
	case q.Get("idee") != "":
		for _, x := range idees {
			if x.Cle == q.Get("idee") {
				f.Tache.Titre, f.Etapes, f.Origine = x.Titre, x.Etapes, "Depuis une idée : changez ce que vous voulez."
				return nil
			}
		}
		return sql.ErrNoRows
	case q.Get("modele") != "":
		x, err := m.modele(r, c, q.Get("modele"))
		if err != nil {
			return err
		}
		f.Tache.Titre, f.Tache.Description, f.Tache.Important, f.Etapes = x.Titre, x.Description, x.Important, x.Etapes
		f.Tache.Privee, f.Tache.Parents = x.Privee, x.Parents
		f.Origine = "Depuis le modèle « " + x.Titre + " »."
		if x.Parents == 1 && x.Privee == 0 && !c.EstParent() {
			return sql.ErrNoRows
		}
		return nil
	case q.Get("copie") != "":
		id, err := strconv.ParseInt(q.Get("copie"), 10, 64)
		if err != nil {
			return sql.ErrNoRows
		}
		t, err := m.a.Q.TacheParID(r.Context(), donnees.TacheParIDParams{ID: id, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		if !m.visible(r.Context(), c, t) || !m.copiable(r.Context(), c, t) {
			return sql.ErrNoRows
		}
		if t.Privee == 0 && m.cachee(r.Context(), t) {
			t.Parents = 1 // cachée par sa catégorie : la copie aussi
		}
		if f.Etapes, err = m.texteEtapes(r.Context(), t.ID); err != nil {
			return err
		}
		if t.DateRappel < repetition.CleJour(c.Maintenant()) {
			t.DateRappel = "" // déjà passée : à choisir
			if t.RappelAvant == avantVeille && t.Repetition == "" {
				t.RappelAvant = "" // la veille de quoi ? refusé sans date
			}
		}
		if _, ok := m.projetVisible(r.Context(), c, t.ProjetID.Int64); !ok {
			t.ProjetID = sql.NullInt64{} // projet privé d'un autre
		}
		f.Tache, f.Regle = t, repetition.Lire(t.Repetition)
		f.lireTour()
		// Une règle datée repart d'aujourd'hui, sauf si elle n'a pas commencé.
		if f.Regle.Depuis > repetition.CleJour(c.Maintenant()) {
			f.APartir = f.Regle.Depuis
		}
		f.Origine = "Copie de « " + t.Titre + " » : rien n'est ajouté avant d'avoir validé."
		return nil
	}
	return nil
}

// copiable : un enfant ne peut pas choisir « Parents seulement » : il ne
// copie pas une tâche cachée aux autres enfants (tous la verraient).
func (m *Module) copiable(ctx context.Context, c *appli.Contexte, t donnees.Tache) bool {
	return c.EstParent() || t.Privee == 1 || !m.cachee(ctx, t)
}

func (m *Module) pageModeles(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.a.Q.ModelesTaches(r.Context(), donnees.ModelesTachesParams{FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v struct {
		Modeles []modele
		Idees   []idee
	}
	v.Idees = idees
	for _, x := range l {
		e, _ := lireEtapes(x.Etapes)
		v.Modeles = append(v.Modeles, modele{TachesModele: x, NbEtapes: len(e), Modifiable: appli.PeutModifier(c, x.CreePar.Int64, x.CreePar.Valid)})
	}
	m.a.Afficher(w, r, c, "taches/modeles", "Modèles de tâches", mod, v)
}

// garderModele : « Garder comme modèle », depuis la page d'une tâche.
func (m *Module) garderModele(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	if !modifiable(c, t) || !m.copiable(ctx, c, t) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créée) peut en faire un modèle.")
		return
	}
	etapes, err := m.texteEtapes(ctx, t.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var parents int64
	if m.cachee(ctx, t) {
		parents = 1
	}
	createur := moi(c)
	if t.Privee == 1 {
		createur = t.CreePar // seul lui la voit (c'est forcément ce membre)
	}
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.CompterModelesTaches(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		if n >= modelesMax {
			return errModeles
		}
		return q.CreerModeleTache(ctx, donnees.CreerModeleTacheParams{FamilleID: c.Famille.ID, Titre: t.Titre, Description: t.Description,
			Etapes: etapes, Important: t.Important, Privee: t.Privee, Parents: parents, CreePar: createur, CreeLe: time.Now().Unix()})
	})
	if errors.Is(err, errModeles) {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d modèles au plus : supprimez-en un.", modelesMax))
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Modèle gardé 📋")
	m.a.Rediriger(w, r, "/taches/modeles")
}

// errModeles : plafond de modèles atteint.
var errModeles = errors.New("taches : trop de modèles")

// modelesPost : modifier ou supprimer un modèle (champs « action » et « id »).
func (m *Module) modelesPost(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, err := m.modele(r, c, r.PostFormValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		m.a.Echec(w, r, http.StatusNotFound, "Ce modèle n'existe plus.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if !appli.PeutModifier(c, x.CreePar.Int64, x.CreePar.Valid) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créé) peut changer ce modèle.")
		return
	}
	var bilan string
	switch r.PostFormValue("action") {
	case "supprimer":
		bilan = "Modèle supprimé"
		err = m.a.Q.SupprimerModeleTache(ctx, donnees.SupprimerModeleTacheParams{ID: x.ID, FamilleID: c.Famille.ID})
	case "modifier":
		titre := strings.TrimSpace(r.PostFormValue("titre"))
		if n := utf8.RuneCountInString(titre); n < 1 || n > 80 {
			m.a.Echec(w, r, http.StatusBadRequest, "Le titre doit faire entre 1 et 80 caractères.")
			return
		}
		etapes, msg := lireEtapes(r.PostFormValue("etapes"))
		if msg != "" {
			m.a.Echec(w, r, http.StatusBadRequest, msg)
			return
		}
		bilan = "Modèle enregistré ✓"
		parents := x.Parents
		if c.EstParent() && r.PostForm.Has("avec_parents") {
			parents = lireParents(r, c)
		}
		err = m.a.Q.ModifierModeleTache(ctx, donnees.ModifierModeleTacheParams{Titre: titre, Parents: parents, Etapes: strings.Join(etapes, "\n"), ID: x.ID, FamilleID: c.Famille.ID})
	default:
		m.a.Echec(w, r, http.StatusBadRequest, "Action inconnue.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, bilan)
	m.a.Rediriger(w, r, "/taches/modeles")
}

// LienModele : l'adresse d'une nouvelle tâche depuis ce modèle.
func (x modele) LienModele() string {
	return "/taches/nouvelle?" + url.Values{"modele": {strconv.FormatInt(x.ID, 10)}}.Encode()
}
