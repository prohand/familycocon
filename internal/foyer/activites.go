// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/suivi"
	txt "familycocon/internal/texte"
)

// Activités : le judo, la musique… Une fiche par activité et par personne :
// le club, les séances, l'équipement, le prix de la saison. Les papiers à
// rendre (certificat médical, assurance), la réinscription et la cotisation
// sont des échéances du suivi : elles sont rappelées comme les autres. Les
// papiers eux-mêmes se joignent à la fiche.
//
// Une activité arrêtée reste en bas de la liste, sans rappel.

const modActivites = "activites"

func (m *Module) brancherActivites() {
	a := m.a
	a.Route("GET /activites", modActivites, appli.Membre, m.listeActivites)
	a.Route("GET /activites/nouvelle", modActivites, appli.Membre, m.formActivite)
	a.Route("POST /activites", modActivites, appli.Membre, m.enregistrerActivite)
	a.Route("GET /activites/{id}", modActivites, appli.Membre, m.ficheActivite)
	a.Route("GET /activites/{id}/modifier", modActivites, appli.Membre, m.formActivite)
	a.Route("POST /activites/{id}", modActivites, appli.Membre, m.enregistrerActivite)
	a.Route("POST /activites/{id}/supprimer", modActivites, appli.Parent, m.supprimerActivite)
	a.AjouterRecherche(modActivites, m.chercherActivites)

	m.s.Enregistrer(suivi.Objet{
		Module: modActivites, Emoji: "🥋", Categorie: "loisirs",
		Modeles: []suivi.Modele{{Libelle: "Réinscription", Mois: 12}, {Libelle: "Certificat médical", Mois: 0}, {Libelle: "Attestation d'assurance", Mois: 12},
			{Libelle: "Cotisation", Mois: 0}, {Libelle: "Gala, tournoi", Mois: 0}, {Libelle: "Équipement", Mois: 0}},
		Nom: func(ctx context.Context, famille, id int64) (string, bool) {
			x, err := a.Q.ActiviteParID(ctx, donnees.ActiviteParIDParams{ID: id, FamilleID: famille})
			return x.Nom, err == nil
		},
		// Pas les activités arrêtées : sans nom ici, pas de rappel.
		Noms: func(ctx context.Context, famille int64) (map[int64]string, error) {
			l, err := a.Q.ActivitesFamille(ctx, famille)
			if err != nil {
				return nil, err
			}
			membres, err := a.Q.MembresDeFamille(ctx, famille)
			noms := make(map[int64]string, len(l))
			for _, x := range l {
				if x.Arretee == 0 {
					noms[x.ID] = nomActivite(x, membres)
				}
			}
			return noms, err
		},
		URL: func(id int64) string { return fmt.Sprintf("/activites/%d", id) },
	})
	a.AjouterResume(modActivites, func(ctx context.Context, c *appli.Contexte) appli.Resume {
		l, err := a.Q.ActivitesFamille(ctx, c.Famille.ID)
		if err != nil {
			return appli.Resume{}
		}
		alertes, n := m.alertes(ctx, c, modActivites), 0
		for _, x := range l {
			if x.Arretee == 1 {
				continue
			}
			if al := alertes[x.ID]; al != "" {
				return appli.Resume{Info: al, Badge: 1}
			}
			n++
		}
		if n == 0 {
			return appli.Resume{Info: "Clubs, papiers", Vide: len(l) == 0}
		}
		return appli.Resume{Info: appli.Pluriel(n, "en cours", "en cours")}
	})
	// Un membre qui quitte la famille : ses activités s'arrêtent.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.ArreterActivitesMembre(ctx, donnees.ArreterActivitesMembreParams{FamilleID: famille, MembreID: sql.NullInt64{Int64: membre, Valid: true}})
	})
	a.AjouterAction(appli.Ajout{Module: modActivites, Emoji: "🥋", Texte: "Une activité", URL: "/activites/nouvelle"})
}

// nomActivite : « Judo (Léa) ».
func nomActivite(x donnees.Activite, membres []donnees.Membre) string {
	if n := nomMembre(x.MembreID, membres); n != "" {
		return x.Nom + " (" + n + ")"
	}
	return x.Nom
}

func nomMembre(id sql.NullInt64, membres []donnees.Membre) string {
	if i := slices.IndexFunc(membres, func(mb donnees.Membre) bool { return id.Valid && mb.ID == id.Int64 }); i >= 0 {
		return membres[i].Nom
	}
	return ""
}

func (m *Module) activite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Activite, bool) {
	x, err := m.a.Q.ActiviteParID(r.Context(), donnees.ActiviteParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette activité n'existe plus.")
		return x, false
	}
	return x, true
}

func (m *Module) listeActivites(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.a.Q.ActivitesFamille(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueListe{Titre: "Activités", Emoji: "🥋", Module: modActivites, Nouveau: "/activites/nouvelle", TexteNouveau: "＋ Activité", TitreAnciens: "🏁 Arrêtées",
		Vide: "Judo, musique, dessin… Notez le club, l'équipement et les papiers à rendre : la réinscription sera rappelée."}
	alertes := m.alertes(r.Context(), c, modActivites)
	for _, x := range l {
		var d []string
		for _, s := range []string{nomMembre(x.MembreID, membres), x.Seances} {
			if s != "" {
				d = append(d, s)
			}
		}
		e := Element{URL: fmt.Sprintf("/activites/%d", x.ID), Emoji: "🥋", Nom: x.Nom, Detail: strings.Join(d, " · ")}
		if x.Arretee == 1 {
			v.Anciens = append(v.Anciens, e)
			continue
		}
		e.Alerte = alertes[x.ID]
		v.Elements = append(v.Elements, e)
	}
	m.a.Afficher(w, r, c, "foyer/liste", "Activités", modActivites, v)
}

func (m *Module) ficheActivite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.activite(w, r, c)
	if !ok {
		return
	}
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueFiche{Retour: "/activites", TitreRetour: "Activités", Emoji: "🥋", Nom: x.Nom, Sous: nomMembre(x.MembreID, membres), Notes: x.Notes,
		TitreSuivi: "Papiers et dates", TitreCarnet: "Dépenses et résultats",
		Modifier: fmt.Sprintf("/activites/%d/modifier", x.ID), Supprimer: fmt.Sprintf("/activites/%d/supprimer", x.ID)}
	if x.Arretee == 1 {
		v.Infos = append(v.Infos, "🏁 Arrêtée (plus de rappels)")
	}
	for _, i := range []struct{ avant, texte string }{{"🏟️ ", x.Club}, {"🗓️ ", x.Seances}, {"📍 ", x.Lieu}, {"🎒 À préparer :\n", x.Equipement}} {
		if i.texte != "" {
			v.Infos = append(v.Infos, i.avant+i.texte)
		}
	}
	if x.Prix > 0 && c.EstParent() {
		v.Infos = append(v.Infos, "💶 "+appli.Montant(x.Prix, c.Famille.Devise)+" pour la saison")
	}
	if ct, ok := m.citer(r.Context(), c, "📇 Contact", x.ContactID); ok {
		v.Contacts = append(v.Contacts, ct)
	}
	m.afficherFiche(w, r, c, modActivites, x.ID, v)
}

type formActivite struct {
	Nouvelle bool
	X        donnees.Activite
	Prix     string
	Membres  []donnees.Membre
	Contacts []donnees.ContactsChoixRow
}

func (m *Module) formActivite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formActivite{Nouvelle: r.PathValue("id") == ""}
	if !f.Nouvelle {
		var ok bool
		if f.X, ok = m.activite(w, r, c); !ok {
			return
		}
		if f.X.Prix > 0 {
			f.Prix = budget.MontantSaisie(f.X.Prix)
		}
	}
	var err error
	if f.Membres, err = m.a.Membres(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.Contacts = m.contactsChoix(r.Context(), c)
	m.a.Afficher(w, r, c, "foyer/activite", "Activité", modActivites, f)
}

func (m *Module) enregistrerActivite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	nom, err1 := texte(r, "nom", 60)
	club, err2 := texte(r, "club", 80)
	lieu, err3 := texte(r, "lieu", 200)
	seances, err4 := texte(r, "seances", 120)
	equipement, err5 := texte(r, "equipement", 500)
	notes, err6 := texte(r, "notes", 1000)
	if err := firstErr(err1, err2, err3, err4, err5, err6); err != nil || nom == "" {
		m.a.Echec(w, r, http.StatusBadRequest, "Nom (60 caractères) ou un autre champ invalide.")
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	qui, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	membre := sql.NullInt64{Int64: qui, Valid: qui > 0}
	var ancien donnees.Activite
	if r.PathValue("id") != "" {
		var ok bool
		if ancien, ok = m.activite(w, r, c); !ok {
			return
		}
	}
	// Un membre parti reste accepté sur ses activités.
	if membre.Valid && membre != ancien.MembreID && nomMembre(membre, membres) == "" {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un membre de la famille.")
		return
	}
	prix := ancien.Prix // réservé aux parents : celui déjà noté est gardé
	if c.EstParent() {
		prix = 0
		if p := strings.TrimSpace(r.PostFormValue("prix")); p != "" {
			if prix, err = budget.LireMontantOuZero(p); err != nil {
				m.a.Echec(w, r, http.StatusBadRequest, err.Error())
				return
			}
		}
	}
	var arretee int64
	if r.PostFormValue("arretee") == "1" {
		arretee = 1
	}
	contact, id := m.lireContact(r, c, "contact_id", ancien.ContactID), ancien.ID
	if id != 0 {
		err = m.a.Q.ModifierActivite(ctx, donnees.ModifierActiviteParams{MembreID: membre, Nom: nom, Club: club, ContactID: contact, Lieu: lieu,
			Seances: seances, Prix: prix, Equipement: equipement, Notes: notes, Arretee: arretee, ID: id, FamilleID: c.Famille.ID})
	} else {
		n, errN := m.a.Q.CompterActivites(ctx, c.Famille.ID)
		if errN == nil && n >= ObjetsMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Trop d'activités (100 au plus).")
			return
		}
		if err = errN; err == nil {
			var x donnees.Activite
			x, err = m.a.Q.CreerActivite(ctx, donnees.CreerActiviteParams{FamilleID: c.Famille.ID, MembreID: membre, Nom: nom, Club: club, ContactID: contact,
				Lieu: lieu, Seances: seances, Prix: prix, Equipement: equipement, Notes: notes, Arretee: arretee, CreeLe: time.Now().Unix()})
			id = x.ID
		}
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, modActivites, "")
	m.a.Flash(w, "Activité enregistrée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/activites/%d", id))
}

func (m *Module) supprimerActivite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.activite(w, r, c)
	if !ok {
		return
	}
	m.supprimerObjet(w, r, c, modActivites, x.ID, x.Nom, "/activites", func(ctx context.Context, q *donnees.Queries) error {
		return q.SupprimerActivite(ctx, donnees.SupprimerActiviteParams{ID: x.ID, FamilleID: c.Famille.ID})
	})
}

// chercherActivites : recherche globale (nom, club, lieu, équipement).
func (m *Module) chercherActivites(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ActivitesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	var out []appli.Resultat
	for _, x := range l {
		if txt.Contient(x.Nom+" "+x.Club+" "+x.Lieu+" "+x.Equipement, q) {
			out = append(out, appli.Resultat{Emoji: "🥋", Titre: nomActivite(x, membres), Detail: x.Seances, URL: fmt.Sprintf("/activites/%d", x.ID)})
		}
	}
	return out, err
}
