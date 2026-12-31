// SPDX-License-Identifier: GPL-3.0-or-later

// Package suivi : la mécanique commune aux modules Véhicules, Animaux et
// Prestataires.
//   - Échéances : « Contrôle technique le 15 mars », « Vaccin tous les
//     12 mois »… Elles apparaissent dans « À venir » et dans les rappels.
//   - Carnet : ce qui a été fait (date, coût, kilométrage, note).
//
// Marquer une échéance « faite » l'écrit au carnet et la reporte (si elle
// revient) ou l'enlève.
//
// Droits : tout le monde ajoute et coche ; seuls les parents suppriment.
package suivi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

// Modele : une échéance proposée (« Contrôle technique », 24 mois).
type Modele struct {
	Libelle string
	Mois    int64
}

// Objet : ce que suit un module (un véhicule, un animal, un prestataire).
type Objet struct {
	Module  string
	Emoji   string
	Modeles []Modele
	AvecKm  bool
	// SansEcheances : seulement le carnet (projets : les étapes tiennent lieu d'échéances).
	SansEcheances bool
	// SansCarnet : seulement les échéances (papiers : rien à noter au carnet).
	SansCarnet bool
	// Nom : le nom de l'objet {id} de la famille ; ok = faux s'il n'existe pas.
	Nom func(ctx context.Context, famille, id int64) (nom string, ok bool)
	// URL : la fiche de l'objet.
	URL func(id int64) string
	// Noms (facultatif) : les noms de tous les objets de la famille, en une
	// requête (rappels : pas une requête par échéance).
	Noms func(ctx context.Context, famille int64) (map[int64]string, error)
	// NoterKm (facultatif) : un kilométrage saisi au carnet met la fiche à jour.
	// jour : la date de la ligne ; decalage : l'heure locale, en secondes (une
	// vieille facture ne change pas un compteur écrit à la main depuis).
	NoterKm func(ctx context.Context, famille, id, km int64, jour string, decalage int64) error
	// CorrigerKm (facultatif) : la ligne du carnet qui donnait le compteur
	// (ancien) est corrigée ou supprimée : il revient au plus haut
	// kilométrage encore noté au carnet.
	CorrigerKm func(ctx context.Context, famille, id, ancien, decalage int64) error
	// Categorie : catégorie du budget des dépenses du carnet (« transport »…) ;
	// vide : pas de case « Ajouter aussi au budget ».
	Categorie string
	// Voit (facultatif) : ce membre voit-il l'objet {id} ? (projet privé :
	// son propriétaire seul). Absent : tous ceux qui ouvrent le module.
	Voit func(ctx context.Context, c *appli.Contexte, id int64) bool
	// Possede (facultatif) : l'objet {id} est à ce membre (projet privé d'un
	// enfant) : il supprime les lignes de son carnet, comme un parent.
	Possede func(ctx context.Context, c *appli.Contexte, id int64) bool
	// Budget (facultatif) : le réglage de l'objet {id} (BudgetNon,
	// BudgetCommun, BudgetPerso et le parent du budget perso). Il pré-règle
	// « Ajouter aussi au budget » des formulaires d'ajout.
	Budget func(ctx context.Context, famille, id int64) (compte string, persoDe int64)
}

// permis : le membre voit-il cet objet (module ouvert, objet non privé à
// un autre) ?
func (s *Suivi) permis(ctx context.Context, c *appli.Contexte, o Objet, objet int64) bool {
	return c.Voit(o.Module) && (o.Voit == nil || o.Voit(ctx, c, objet))
}

// peutSupprimer : un parent, ou le membre à qui est l'objet.
func peutSupprimer(ctx context.Context, c *appli.Contexte, o Objet, objet int64) bool {
	return c.EstParent() || (o.Possede != nil && o.Possede(ctx, c, objet))
}

// Plafonds par objet (garde-fous : la base ne grossit pas sans fin).
const (
	EcheancesMax = 100
	CarnetMax    = 5000
)

// Suivi : les objets suivis, par module.
type Suivi struct {
	a      *appli.App
	objets map[string]Objet
}

// Brancher ajoute les routes communes.
func Brancher(a *appli.App) *Suivi {
	s := &Suivi{a: a, objets: map[string]Objet{}}
	a.Route("POST /suivi/{module}/{objet}/echeances", "", appli.Membre, s.ajouterEcheance)
	a.Route("POST /suivi/{module}/{objet}/carnet", "", appli.Membre, s.ajouterCarnet)
	a.Route("POST /suivi/echeances/{id}/faite", "", appli.Membre, s.faite)
	a.Route("POST /suivi/echeances/{id}/supprimer", "", appli.Parent, s.supprimerEcheance)
	a.Route("POST /suivi/carnet/{id}/supprimer", "", appli.Membre, s.supprimerCarnet) // un parent, ou à qui est l'objet
	a.Route("POST /suivi/carnet/{id}", "", appli.Membre, s.modifierCarnet)
	a.Route("POST /suivi/echeances/{id}", "", appli.Membre, s.modifierEcheance)
	a.Route("POST /suivi/echeances/{id}/reporter", "", appli.Membre, s.reporter)
	a.Route("GET /suivi/{module}/{objet}/pleins", "", appli.Membre, s.suitePleins)
	a.Route("POST /suivi/ticket", "", appli.Parent, s.lireTicketHTTP)
	a.Route("POST /suivi/carnet/{id}/pieces", "", appli.Parent, s.ajouterPiece)
	a.Route("GET /suivi/pieces/{id}", "", appli.Parent, s.piece)
	a.Route("POST /suivi/pieces/{id}/supprimer", "", appli.Parent, s.supprimerPiece)
	// Documents d'une ligne du carnet (facture en PDF…) : parents seulement,
	// comme les photos (ils montrent des prix).
	a.AjouterJoints("carnet", func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		l, err := a.Q.LigneCarnetParID(ctx, donnees.LigneCarnetParIDParams{ID: id, FamilleID: c.Famille.ID})
		o, ok := s.objets[l.Module]
		ok = err == nil && ok && c.EstParent() && s.permis(ctx, c, o, l.ObjetID)
		return ok, ok
	})
	return s
}

// Enregistrer : un module confie ses objets au suivi (et ses échéances aux rappels).
func (s *Suivi) Enregistrer(o Objet) {
	s.objets[o.Module] = o
	if o.SansEcheances {
		return
	}
	s.a.AjouterEcheances(o.Module, func(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
		l, err := s.a.Q.EcheancesPeriode(ctx, donnees.EcheancesPeriodeParams{FamilleID: f.ID, Module: o.Module,
			Du: debut.Format("2006-01-02"), Au: fin.Format("2006-01-02")})
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, nil
		}
		// Les noms : tous d'un coup si le module sait le faire.
		nomDe := func(id int64) (string, bool) { return o.Nom(ctx, f.ID, id) }
		if o.Noms != nil {
			noms, err := o.Noms(ctx, f.ID)
			if err != nil {
				return nil, err
			}
			nomDe = func(id int64) (string, bool) { n, ok := noms[id]; return n, ok }
		}
		var out []appli.Echeance
		for _, e := range l {
			nom, ok := nomDe(e.ObjetID)
			if !ok {
				continue
			}
			j, err := time.ParseInLocation("2006-01-02", e.Jour, debut.Location())
			if err != nil {
				continue
			}
			out = append(out, appli.Echeance{Jour: j, Titre: e.Libelle + " · " + nom, Emoji: o.Emoji, URL: o.URL(e.ObjetID), Module: o.Module})
		}
		return out, nil
	})
}

// LigneEcheance : une échéance et quand elle tombe.
type LigneEcheance struct {
	donnees.Echeance
	Quand  string
	Retard bool
	Proche bool
}

// carnetLignes : lignes montrées (la limite de CarnetObjet et EntretienObjet).
const carnetLignes = 100

// Bloc : échéances et carnet d'un objet (affichés sur sa fiche).
type Bloc struct {
	Module        string
	ObjetID       int64
	Echeances     []LigneEcheance
	Carnet        []donnees.Carnet
	CarnetTronque bool // plus de lignes que la page n'en montre
	TotalAnnee    int64
	Total         int64 // depuis le début (tout le carnet, pas seulement les lignes affichées)
	SansEcheances bool
	SansCarnet    bool
	Modeles       []Modele
	AvecKm        bool
	Devise        string
	Aujourdhui    string
	PeutSupprimer bool                      // lignes du carnet : parents, ou à qui est l'objet
	PeutBudget    bool                      // case « Ajouter aussi au budget » (parent, budget activé)
	BudgetPerso   bool                      // proposer le budget perso d'abord (projet privé)
	BudgetDefaut  string                    // choix pré-réglé : « » (non), « 1 » (commun), « perso »
	Pieces        map[int64][]donnees.Piece // photos (tickets) par ligne, parents seulement
	Joints        map[int64][]appli.Joint   // documents par ligne, parents seulement
	Retour        string                    // la page de l'objet (après l'envoi d'un document)
	CoutKm        string                    // « 0,18 € / km » (véhicules)
	Conso         string                    // « 6,4 L / 100 km » (véhicules, avec des pleins notés)
	// Véhicules : onglets « Entretien », « Pleins » et « Chiffres » (voir pleins.go).
	Onglets        bool
	Onglet         string       // OngletEntretien, OngletPleins ou OngletChiffres
	Pleins         *VuePleins   // onglet « Pleins » (rempli par ChargerPleins)
	Chiffres       *VueChiffres // onglet « Chiffres » (rempli par ChargerChiffres)
	Ajout          *AjoutPlein  // fenêtre « Ajouter un plein » (ChargerAjout)
	Compteur       int64        // kilométrage connu (le plus haut noté)
	KmMax          int64        // kilométrage le plus haut du carnet
	NbPleins       int64
	NbEntretiens   int64
	CarburantAnnee int64
	EntretienAnnee int64
	DepenseAnnee   int64 // carburant et entretien de l'année (résumé)
	Annee          int
}

// Bloc : les échéances et le carnet de l'objet.
func (s *Suivi) Bloc(ctx context.Context, c *appli.Contexte, module string, objet int64) (*Bloc, error) {
	o := s.objets[module]
	auj := c.Maintenant()
	b := &Bloc{Module: module, ObjetID: objet, Modeles: o.Modeles, AvecKm: o.AvecKm, SansEcheances: o.SansEcheances, SansCarnet: o.SansCarnet, Devise: c.Famille.Devise, Aujourdhui: auj.Format("2006-01-02")}
	ech, err := s.a.Q.EcheancesObjet(ctx, donnees.EcheancesObjetParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet})
	if err != nil {
		return nil, err
	}
	for _, e := range ech {
		l := LigneEcheance{Echeance: e}
		l.Quand, l.Retard, l.Proche = quand(e.Jour, c)
		b.Echeances = append(b.Echeances, l)
	}
	// La liste montre les carnetLignes dernières lignes ; les totaux comptent tout.
	// Véhicules : le carnet d'entretien sans les pleins (onglet à part).
	if o.AvecKm {
		b.Onglets = true
		if b.Carnet, err = s.a.Q.EntretienObjet(ctx, donnees.EntretienObjetParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet}); err != nil {
			return nil, err
		}
		t, err := s.a.Q.TotauxPleinsEntretien(ctx, donnees.TotauxPleinsEntretienParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet,
			DebutAnnee: fmt.Sprintf("%04d-01-01", auj.Year()), FinAnnee: fmt.Sprintf("%04d-01-01", auj.Year()+1)})
		if err != nil {
			return nil, err
		}
		b.NbPleins, b.NbEntretiens, b.CarburantAnnee, b.EntretienAnnee = t.Pleins, t.Entretiens, t.CarburantAnnee, t.EntretienAnnee
		b.DepenseAnnee, b.Annee = t.CarburantAnnee+t.EntretienAnnee, auj.Year()
	} else if b.Carnet, err = s.a.Q.CarnetObjet(ctx, donnees.CarnetObjetParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet}); err != nil {
		return nil, err
	}
	b.CarnetTronque = len(b.Carnet) >= carnetLignes
	t, err := s.a.Q.TotauxCarnetObjet(ctx, donnees.TotauxCarnetObjetParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet,
		DebutAnnee: fmt.Sprintf("%04d-01-01", auj.Year()), FinAnnee: fmt.Sprintf("%04d-01-01", auj.Year()+1)})
	if err != nil {
		return nil, err
	}
	b.Total, b.TotalAnnee = t.Total, t.Annee
	b.PeutSupprimer = peutSupprimer(ctx, c, o, objet)
	b.PeutBudget = o.Categorie != "" && c.EstParent() && c.Actif("budget")
	// Réglage de l'objet (véhicule) : le choix est déjà fait. Le budget perso
	// d'un autre parent n'est pas proposé (il n'y écrit pas).
	if b.PeutBudget && o.Budget != nil {
		switch compte, perso := o.Budget(ctx, c.Famille.ID, objet); {
		case compte == BudgetCommun:
			b.BudgetDefaut = "1"
		case compte == BudgetPerso && perso == c.Membre.ID:
			b.BudgetDefaut = "perso"
		}
	}
	if c.EstParent() {
		if b.Pieces, err = s.piecesParLigne(ctx, c, module, objet); err != nil {
			return nil, err
		}
		if b.Joints, err = s.a.JointsParObjet(ctx, c, "carnet"); err != nil {
			return nil, err
		}
		b.Retour = o.URL(objet)
	}
	if o.AvecKm {
		if err := s.statsKm(ctx, c, b); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// piecesParLigne : les photos de l'objet, rangées par ligne du carnet.
func (s *Suivi) piecesParLigne(ctx context.Context, c *appli.Contexte, module string, objet int64) (map[int64][]donnees.Piece, error) {
	pieces, err := s.a.Q.PiecesObjet(ctx, donnees.PiecesObjetParams{FamilleID: c.Famille.ID, Module: module, ObjetID: objet})
	if err != nil {
		return nil, err
	}
	m := map[int64][]donnees.Piece{}
	for _, p := range pieces {
		m[p.CarnetID] = append(m[p.CarnetID], p)
	}
	return m, nil
}

// statsKm : coût au kilomètre (tout le carnet, sur les kilomètres notés) et
// consommation : le même calcul que l'onglet Chiffres sur toute la période
// (à chaque plein complet, les litres mis depuis le plein complet d'avant,
// pleins partiels compris, sur la distance parcourue ; voir consommations).
func (s *Suivi) statsKm(ctx context.Context, c *appli.Contexte, b *Bloc) error {
	km, err := s.a.Q.KmCarnetObjet(ctx, donnees.KmCarnetObjetParams{FamilleID: c.Famille.ID, Module: b.Module, ObjetID: b.ObjetID, Au: "9999-99-99"})
	if err != nil {
		return err
	}
	for _, k := range km {
		b.KmMax = max(b.KmMax, k.Km)
	}
	var d int64
	for _, n := range parcourus(km) {
		d += n
	}
	if d >= 100 && b.Total > 0 {
		b.CoutKm = appli.Montant(b.Total*100/d, c.Famille.Devise) + " pour 100 km"
	}
	pleins, err := s.a.Q.PleinsPeriodeObjet(ctx, donnees.PleinsPeriodeObjetParams{FamilleID: c.Famille.ID, Module: b.Module, ObjetID: b.ObjetID,
		Du: "0000-00-00", Au: "9999-99-99"})
	if err != nil {
		return err
	}
	b.Conso = consoTotale(consommations(pleins))
	return nil
}

// parcourus : les kilomètres faits à chaque relevé depuis celui d'avant (les
// relevés sont dans l'ordre des dates). Deux relevés de suite plus bas que le
// plus haut : le compteur a été changé, on repart de là. Mais s'ils
// continuent ce qu'il y avait avant ce plus haut, c'est lui qui était faux
// (« 120 000 » tapé au lieu de « 12 000 ») : il est oublié. Un seul relevé plus
// bas ne compte pas (faute de frappe).
func parcourus(l []donnees.KmCarnetObjetRow) []int64 {
	out := make([]int64, len(l))
	haut, avant := -1, -1 // le relevé le plus haut, et celui d'avant
	for i, k := range l {
		switch {
		case haut < 0:
			haut = i
		case k.Km >= l[haut].Km:
			out[i] = k.Km - l[haut].Km
			if k.Km > l[haut].Km {
				avant, haut = haut, i
			}
		case i+1 < len(l) && l[i+1].Km >= k.Km && l[i+1].Km < l[haut].Km:
			if avant >= 0 && k.Km >= l[avant].Km {
				out[haut] = 0
				out[i] = k.Km - l[avant].Km
			} else {
				avant = -1
			}
			haut = i
		}
	}
	return out
}

// consoTotale : « 6,2 L / 100 km » pour l'ensemble des pleins complets
// (litres sur distance, comme l'onglet Chiffres) ; « » sans plein complet.
func consoTotale(l []consoPlein) string {
	var litres, distance float64
	for _, p := range l {
		litres += p.litres
		distance += p.distance
	}
	if distance <= 0 {
		return ""
	}
	return virgule(litres/distance*100, 1) + " L / 100 km"
}

// quand : « Dans 12 jours », « En retard (…) » pour une échéance ; proche =
// dans les 30 jours.
func quand(jour string, c *appli.Contexte) (texte string, retard, proche bool) {
	j, err := time.ParseInLocation("2006-01-02", jour, c.Lieu)
	if err != nil {
		return "", false, false
	}
	auj := c.Maintenant()
	minuit := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, c.Lieu)
	if j.Before(minuit) {
		return "En retard (" + appli.Minuscule(appli.DateLongueAn(j, auj)) + ")", true, false
	}
	return appli.Quand(j, minuit), false, j.Sub(minuit) <= 30*24*time.Hour
}

// Alertes : pour chaque objet du module, sa première échéance si elle est en
// retard ou proche (« ⏰ Vaccin : dans 3 jours »). Une seule requête pour
// toute une liste.
func (s *Suivi) Alertes(ctx context.Context, c *appli.Contexte, module string) (map[int64]string, error) {
	return s.AlertesSauf(ctx, c, module, "")
}

// AlertesSauf : comme Alertes, sans compter les échéances de ce libellé
// (garantie finie : son entretien compte, plus sa « Fin de garantie »).
func (s *Suivi) AlertesSauf(ctx context.Context, c *appli.Contexte, module, sauf string) (map[int64]string, error) {
	l, err := s.a.Q.PremieresEcheancesModule(ctx, donnees.PremieresEcheancesModuleParams{FamilleID: c.Famille.ID, Module: module, Sauf: sauf})
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for _, e := range l {
		if texte, retard, proche := quand(e.Jour, c); texte != "" && (retard || proche) {
			out[e.ObjetID] = "⏰ " + e.Libelle + " : " + appli.Minuscule(texte)
		}
	}
	return out, nil
}

// SupprimerObjet : efface les échéances, le carnet et les photos d'un objet
// supprimé (dans la transaction q).
func (s *Suivi) SupprimerObjet(ctx context.Context, q *donnees.Queries, famille int64, module string, objet int64) error {
	if err := q.SupprimerSuiviObjet(ctx, donnees.SupprimerSuiviObjetParams{FamilleID: famille, Module: module, ObjetID: objet}); err != nil {
		return err
	}
	pieces, err := q.PiecesObjet(ctx, donnees.PiecesObjetParams{FamilleID: famille, Module: module, ObjetID: objet})
	if err != nil {
		return err
	}
	if err := q.SupprimerCarnetObjet(ctx, donnees.SupprimerCarnetObjetParams{FamilleID: famille, Module: module, ObjetID: objet}); err != nil {
		return err
	}
	// Les lignes des pièces partent avec le carnet ; leurs fichiers, une fois
	// la transaction réussie.
	s.a.ApresTransaction(q, func() { s.effacerFichiers(pieces) })
	return nil
}

// cible : l'objet de l'adresse (module activé, objet de la famille).
func (s *Suivi) cible(r *http.Request, c *appli.Contexte, module string, objet int64) (Objet, bool) {
	o, ok := s.objets[module]
	if !ok || !s.permis(r.Context(), c, o, objet) {
		return o, false
	}
	_, existe := o.Nom(r.Context(), c.Famille.ID, objet)
	return o, existe
}

// urlLigne : la fiche de l'objet, sur l'onglet « Pleins » pour un plein.
func urlLigne(o Objet, objet, litres int64) string {
	if o.AvecKm && litres > 0 {
		return o.URL(objet) + "?onglet=" + OngletPleins
	}
	return o.URL(objet)
}

// publier : les écrans ouverts sur ce module se rafraîchissent.
func (s *Suivi) publier(c *appli.Contexte, o Objet) { s.a.Publier(c, o.Module, "") }

func (s *Suivi) ajouterEcheance(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	objet, _ := strconv.ParseInt(r.PathValue("objet"), 10, 64)
	o, ok := s.cible(r, c, r.PathValue("module"), objet)
	if !ok || o.SansEcheances {
		s.a.Echec(w, r, http.StatusNotFound, "Introuvable.")
		return
	}
	libelle := strings.TrimSpace(r.PostFormValue("libelle"))
	jour, okJour := budget.LireJour(r.PostFormValue("jour"), c.Maintenant())
	mois, _ := strconv.ParseInt(r.PostFormValue("repetition_mois"), 10, 64)
	if n := utf8.RuneCountInString(libelle); n < 1 || n > 80 || !okJour || mois < 0 || mois > 120 {
		s.a.Echec(w, r, http.StatusBadRequest, "Indiquez quoi (80 caractères au plus) et une date.")
		return
	}
	if n, err := s.a.Q.CompterEcheancesObjet(r.Context(), donnees.CompterEcheancesObjetParams{FamilleID: c.Famille.ID, Module: o.Module, ObjetID: objet}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	} else if n >= EcheancesMax {
		s.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Trop d'échéances ici (%d au plus) : supprimez-en d'abord.", EcheancesMax))
		return
	}
	if err := s.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		// Double envoi : la même échéance, ajoutée à l'instant, n'est pas répétée.
		maintenant := time.Now().Unix()
		if deja, err := q.EcheanceIdentiqueRecente(r.Context(), donnees.EcheanceIdentiqueRecenteParams{FamilleID: c.Famille.ID, Module: o.Module,
			ObjetID: objet, Libelle: libelle, Jour: jour, RepetitionMois: mois, CreeLe: maintenant - 10}); err != nil || deja > 0 {
			return err
		}
		_, err := q.CreerEcheance(r.Context(), donnees.CreerEcheanceParams{
			FamilleID: c.Famille.ID, Module: o.Module, ObjetID: objet, Libelle: libelle, Jour: jour, RepetitionMois: mois, CreeLe: maintenant,
		})
		return err
	}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	s.publier(c, o)
	s.a.Flash(w, "Échéance ajoutée ⏰")
	s.a.Rediriger(w, r, o.URL(objet))
}

// Carburants : les types proposés pour un plein (« » : non précisé).
var Carburants = []string{"SP95-E10", "SP95", "SP98", "Gazole", "E85", "GPL"}

// carburantValide : un type de la liste (sinon « »).
func carburantValide(c string) string {
	for _, x := range Carburants {
		if x == c {
			return c
		}
	}
	return ""
}

// saisieCarnet : une ligne du carnet lue dans le formulaire.
type saisieCarnet struct {
	jour, libelle, note string
	carburant           string // plein seulement
	montant, km, litres int64
	oublie              int64  // 1 : le plein d'avant n'a pas été noté
	avecOublie          bool   // le formulaire propose la case (sinon : inchangé)
	budget              bool   // ajouter aussi au budget
	budgetPerso         bool   // … au budget perso du parent (sinon au compte commun)
	nom                 string // nom de l'objet (libellé de la dépense au budget)
}

// lireCarnetComplet : lireCarnet, plus les litres (plein) et la case budget.
func lireCarnetComplet(r *http.Request, c *appli.Contexte) (saisieCarnet, string) {
	var x saisieCarnet
	var msg string
	x.jour, x.libelle, x.note, x.montant, x.km, msg = lireCarnet(r, c)
	if msg != "" {
		return x, msg
	}
	if l := strings.TrimSpace(r.PostFormValue("litres")); l != "" {
		v, err := budget.LireMontantOuZero(l) // même écriture : « 42,5 » → 4250 centilitres
		if err != nil || v > 100000 {
			return x, "Litres invalides."
		}
		x.litres = v
	}
	if x.litres > 0 {
		x.carburant = carburantValide(r.PostFormValue("carburant"))
		if r.PostFormValue("oublie") == "1" {
			x.oublie = 1
		}
	}
	x.avecOublie = r.PostFormValue("avec_oublie") == "1"
	// « budget » : « 1 » (compte commun) ou « perso » (budget perso, privé).
	x.budget = r.PostFormValue("budget") == "1" || r.PostFormValue("budget") == "perso"
	x.budgetPerso = r.PostFormValue("budget") == "perso"
	// Les montants sont réservés aux parents (le budget est fermé aux
	// enfants) : un enfant n'en saisit pas.
	if !c.EstParent() {
		x.montant, x.budget = 0, false
	}
	return x, ""
}

// ligneCarnet : date, libellé, coût, kilométrage et note lus dans le formulaire.
func lireCarnet(r *http.Request, c *appli.Contexte) (jour, libelle, note string, montant, km int64, msg string) {
	jour, ok := budget.LireJour(r.PostFormValue("jour"), c.Maintenant())
	if !ok {
		return "", "", "", 0, 0, "Date invalide."
	}
	libelle = strings.TrimSpace(r.PostFormValue("libelle"))
	note = strings.TrimSpace(r.PostFormValue("note"))
	if utf8.RuneCountInString(libelle) > 80 || utf8.RuneCountInString(note) > 500 {
		return "", "", "", 0, 0, "Texte trop long."
	}
	if m := strings.TrimSpace(r.PostFormValue("montant")); m != "" {
		// « 0 » est accepté : une intervention gratuite.
		v, err := budget.LireMontantOuZero(m)
		if err != nil {
			return "", "", "", 0, 0, err.Error()
		}
		montant = v
	}
	if km, ok = LireKm(r.PostFormValue("km")); !ok {
		return "", "", "", 0, 0, "Kilométrage invalide."
	}
	return jour, libelle, note, montant, km, ""
}

// LireKm : un kilométrage écrit à la main (« 45 000 km » ; vide : 0).
func LireKm(s string) (int64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", "km", "", "KM", "", "Km", "").Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, true
	}
	km, err := strconv.ParseInt(s, 10, 64)
	return km, err == nil && km >= 0 && km <= 5_000_000
}

// ecrireCarnet : la ligne du carnet et, si demandé (parent, budget activé,
// montant non nul), la dépense au budget, liée à la ligne.
func (s *Suivi) ecrireCarnet(ctx context.Context, q *donnees.Queries, c *appli.Contexte, o Objet, objet int64, x saisieCarnet) (int64, error) {
	var op sql.NullInt64
	if x.budget && x.montant > 0 && o.Categorie != "" && c.EstParent() && c.Actif("budget") {
		libelle := libelleBudget(x.libelle, x.nom)
		var perso int64
		if x.budgetPerso {
			perso = c.Membre.ID
		}
		ope, err := q.CreerOperation(ctx, donnees.CreerOperationParams{FamilleID: c.Famille.ID, PersoDe: perso, Sens: "depense", Montant: x.montant,
			Categorie: o.Categorie, Libelle: libelle, Jour: x.jour, MembreID: memberID(c), CreePar: memberID(c), CreeLe: time.Now().Unix()})
		if err != nil {
			return 0, err
		}
		op = sql.NullInt64{Int64: ope.ID, Valid: true}
	}
	l, err := q.AjouterCarnet(ctx, donnees.AjouterCarnetParams{
		FamilleID: c.Famille.ID, Module: o.Module, ObjetID: objet, Jour: x.jour, Libelle: x.libelle, Montant: x.montant, Km: x.km,
		Litres: x.litres, Carburant: x.carburant, Note: x.note, OperationID: op, CreePar: memberID(c), CreeLe: time.Now().Unix(), Oublie: x.oublie,
	})
	return l.ID, err
}

// noterKm : un kilométrage saisi met la fiche à jour (hors transaction).
// La ligne du carnet est déjà écrite : une erreur ici va au journal.
func (s *Suivi) noterKm(ctx context.Context, c *appli.Contexte, o Objet, objet, km int64, jour string) {
	if km > 0 && o.NoterKm != nil {
		_, decalage := c.Maintenant().Zone()
		if err := o.NoterKm(ctx, c.Famille.ID, objet, km, jour, int64(decalage)); err != nil {
			s.a.Journal.Error("suivi : kilométrage non noté", "module", o.Module, "objet", objet, "erreur", err)
		}
	}
}

// corrigerKm : une ligne du carnet corrigée ou supprimée ne laisse pas au
// compteur un kilométrage faux (« 850 000 » tapé au lieu de « 85 000 »).
func (s *Suivi) corrigerKm(ctx context.Context, c *appli.Contexte, o Objet, objet, ancien int64) {
	if ancien > 0 && o.CorrigerKm != nil {
		_, decalage := c.Maintenant().Zone()
		if err := o.CorrigerKm(ctx, c.Famille.ID, objet, ancien, int64(decalage)); err != nil {
			s.a.Journal.Error("suivi : compteur non corrigé", "module", o.Module, "objet", objet, "erreur", err)
		}
	}
}

// AjouterMois : n mois plus tard, le même jour, ou le dernier jour du mois
// s'il n'existe pas (31 janvier + 1 mois = 28 février, pas 3 mars).
func AjouterMois(t time.Time, n int) time.Time {
	return repetition.AjouterMois(t, n)
}

// errDejaFaite : l'échéance a déjà été notée (double envoi).
var errDejaFaite = errors.New("échéance déjà notée")

func (s *Suivi) ajouterCarnet(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	objet, _ := strconv.ParseInt(r.PathValue("objet"), 10, 64)
	o, ok := s.cible(r, c, r.PathValue("module"), objet)
	if !ok || o.SansCarnet {
		s.a.Echec(w, r, http.StatusNotFound, "Introuvable.")
		return
	}
	x, msg := lireCarnetComplet(r, c)
	if msg == "" && x.libelle == "" {
		msg = "Indiquez ce qui a été fait."
	}
	if msg != "" {
		s.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	// Lu avant la transaction : une seule connexion à la base.
	x.nom, _ = o.Nom(ctx, c.Famille.ID, objet)
	if n, err := s.a.Q.CompterCarnetObjet(ctx, donnees.CompterCarnetObjetParams{FamilleID: c.Famille.ID, Module: o.Module, ObjetID: objet}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	} else if n >= CarnetMax {
		s.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Ce carnet est plein (%d lignes au plus).", CarnetMax))
		return
	}
	// Double envoi (double clic, réseau lent) : la même ligne, écrite par la
	// même personne dans les 10 dernières secondes, n'est pas répétée.
	// Vérifié et écrit d'un bloc : deux envois au même instant n'en font qu'un.
	var ligne int64
	if err := s.a.Transaction(ctx, func(q *donnees.Queries) error {
		deja, err := q.CarnetIdentiqueRecent(ctx, donnees.CarnetIdentiqueRecentParams{FamilleID: c.Famille.ID, Module: o.Module, ObjetID: objet,
			Jour: x.jour, Libelle: x.libelle, Montant: x.montant, Km: x.km, Note: x.note, CreePar: memberID(c), CreeLe: time.Now().Unix() - 10})
		if err != nil || deja > 0 {
			return err
		}
		ligne, err = s.ecrireCarnet(ctx, q, c, o, objet, x)
		return err
	}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	// Ticket scanné (onglet Pleins, parents) : sa photo est jointe au plein.
	ticketJoint := true
	if t := r.PostFormValue("ticket"); t != "" && ligne > 0 && c.EstParent() {
		ticketJoint = s.joindreTicket(ctx, c, ligne, t)
	}
	s.noterKm(ctx, c, o, objet, x.km, x.jour)
	s.publier(c, o)
	if x.budget {
		s.a.Publier(c, "budget", "")
	}
	if ticketJoint {
		s.a.Flash(w, "Ajouté au carnet ✓")
	} else {
		s.a.Flash(w, "Ajouté au carnet ✓ (photo du ticket non jointe)")
	}
	s.a.Rediriger(w, r, urlLigne(o, objet, x.litres))
}

// faite : l'échéance est faite → carnet, puis reportée ou enlevée.
func (s *Suivi) faite(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := s.a.Q.EcheanceParID(ctx, donnees.EcheanceParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		s.a.Echec(w, r, http.StatusNotFound, "Échéance introuvable.")
		return
	}
	o, ok := s.cible(r, c, e.Module, e.ObjetID)
	if !ok {
		s.a.Echec(w, r, http.StatusNotFound, "Introuvable.")
		return
	}
	if dejaVue(r, e) {
		s.a.Flash(w, "Déjà noté ✓")
		s.a.Rediriger(w, r, o.URL(e.ObjetID))
		return
	}
	x, msg := lireCarnetComplet(r, c)
	if msg != "" {
		s.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	x.libelle = e.Libelle
	x.nom, _ = o.Nom(ctx, c.Famille.ID, e.ObjetID) // avant la transaction
	jour, km := x.jour, x.km
	// Une seule fois, même si le bouton est envoyé deux fois : l'échéance
	// n'est reportée (ou retirée) que si elle est encore à sa date.
	var suivante time.Time
	err = s.a.Transaction(ctx, func(q *donnees.Queries) error {
		var n int64
		var err error
		if e.RepetitionMois > 0 {
			// Reportée à partir de la date où elle a été faite.
			fait, _ := time.Parse("2006-01-02", jour)
			suivante = AjouterMois(fait, int(e.RepetitionMois))
			n, err = q.ReporterEcheanceSiJour(ctx, donnees.ReporterEcheanceSiJourParams{Nouveau: suivante.Format("2006-01-02"),
				ID: e.ID, FamilleID: c.Famille.ID, Ancien: e.Jour})
		} else {
			n, err = q.SupprimerEcheanceSiJour(ctx, donnees.SupprimerEcheanceSiJourParams{ID: e.ID, FamilleID: c.Famille.ID, Jour: e.Jour})
		}
		if err != nil || n != 1 {
			return errors.Join(err, errDejaFaite)
		}
		if o.SansCarnet {
			// Papiers : pas de carnet (une ligne écrite ici ne se verrait
			// nulle part, ni coût ni note).
			return nil
		}
		_, err = s.ecrireCarnet(ctx, q, c, o, e.ObjetID, x)
		return err
	})
	switch {
	case errors.Is(err, errDejaFaite):
		s.a.Flash(w, "Déjà noté ✓")
	case err != nil:
		s.a.ErreurInterne(w, r, err)
		return
	case e.RepetitionMois > 0:
		s.noterKm(ctx, c, o, e.ObjetID, km, x.jour)
		s.publier(c, o)
		s.a.Flash(w, fmt.Sprintf("Fait ✓ Prochaine fois : %s", appli.Minuscule(appli.DateLongueAn(suivante, c.Maintenant()))))
	default:
		s.noterKm(ctx, c, o, e.ObjetID, km, x.jour)
		s.publier(c, o)
		s.a.Flash(w, "Fait ✓")
	}
	if err == nil && x.budget && x.montant > 0 && !o.SansCarnet {
		s.a.Publier(c, "budget", "")
	}
	s.a.Rediriger(w, r, o.URL(e.ObjetID))
}

// dejaVue : l'échéance a changé de date depuis que cette page a été ouverte
// (champ « vu ») : quelqu'un d'autre s'en est occupé, ou le bouton a été
// envoyé deux fois.
func dejaVue(r *http.Request, e donnees.Echeance) bool {
	vu := r.PostFormValue("vu")
	return vu != "" && vu != e.Jour
}

func (s *Suivi) supprimerEcheance(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := s.a.Q.EcheanceParID(r.Context(), donnees.EcheanceParIDParams{ID: id, FamilleID: c.Famille.ID})
	o, ok := s.objets[e.Module]
	if err != nil || !ok || !s.permis(r.Context(), c, o, e.ObjetID) {
		s.a.Echec(w, r, http.StatusNotFound, "Échéance introuvable.")
		return
	}
	if err := s.a.Q.SupprimerEcheance(r.Context(), donnees.SupprimerEcheanceParams{ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	s.publier(c, o)
	s.a.Flash(w, "Échéance supprimée")
	s.a.Rediriger(w, r, o.URL(e.ObjetID))
}

// operationSuit : la dépense ajoutée au budget avec la ligne du carnet
// suit-elle la ligne (correction, suppression) ? Seulement pour un parent
// (le budget leur est réservé), et jamais dans le budget perso d'un autre
// parent : elle reste à son propriétaire.
//
// Un enfant (qui corrige la date ou le libellé, jamais le coût) fait suivre
// une dépense du compte commun, pas celle d'un budget perso.
func (s *Suivi) operationSuit(ctx context.Context, c *appli.Contexte, l donnees.Carnet) bool {
	if !l.OperationID.Valid {
		return false
	}
	op, err := s.a.Q.OperationParID(ctx, donnees.OperationParIDParams{ID: l.OperationID.Int64, FamilleID: c.Famille.ID})
	if err != nil {
		return false
	}
	if !c.EstParent() {
		return op.PersoDe == 0
	}
	return op.PersoDe == 0 || op.PersoDe == c.Membre.ID
}

func (s *Suivi) supprimerCarnet(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := s.a.Q.LigneCarnetParID(r.Context(), donnees.LigneCarnetParIDParams{ID: id, FamilleID: c.Famille.ID})
	o, ok := s.objets[l.Module]
	if err != nil || !ok || !s.permis(r.Context(), c, o, l.ObjetID) {
		s.a.Echec(w, r, http.StatusNotFound, "Ligne introuvable.")
		return
	}
	if !peutSupprimer(r.Context(), c, o, l.ObjetID) {
		s.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer cette ligne.")
		return
	}
	// La dépense ajoutée au budget en même temps part avec elle, et ses photos.
	pieces, err := s.a.Q.PiecesLigne(r.Context(), donnees.PiecesLigneParams{CarnetID: l.ID, FamilleID: c.Famille.ID})
	if err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	suit := s.operationSuit(r.Context(), c, l)
	err = s.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		if suit {
			if err := q.SupprimerOperation(r.Context(), donnees.SupprimerOperationParams{ID: l.OperationID.Int64, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		return q.SupprimerLigneCarnet(r.Context(), donnees.SupprimerLigneCarnetParams{ID: l.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	s.effacerFichiers(pieces)
	s.corrigerKm(r.Context(), c, o, l.ObjetID, l.Km)
	s.publier(c, o)
	if suit {
		s.a.Publier(c, "budget", "")
	}
	s.a.Flash(w, "Ligne supprimée")
	s.a.Rediriger(w, r, urlLigne(o, l.ObjetID, l.Litres))
}

func memberID(c *appli.Contexte) sql.NullInt64 { return sql.NullInt64{Int64: c.Membre.ID, Valid: true} }

// modifierCarnet : corriger une ligne du carnet (tout le monde : une erreur
// de date ou de montant se corrige sans parent). La dépense liée au budget
// suit.
func (s *Suivi) modifierCarnet(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := s.a.Q.LigneCarnetParID(ctx, donnees.LigneCarnetParIDParams{ID: id, FamilleID: c.Famille.ID})
	o, ok := s.objets[l.Module]
	if err != nil || !ok || !s.permis(r.Context(), c, o, l.ObjetID) {
		s.a.Echec(w, r, http.StatusNotFound, "Ligne introuvable.")
		return
	}
	x, msg := lireCarnetComplet(r, c)
	if msg == "" && x.libelle == "" {
		msg = "Indiquez ce qui a été fait."
	}
	if msg != "" {
		s.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	x.nom, _ = o.Nom(ctx, c.Famille.ID, l.ObjetID) // avant la transaction
	if !c.EstParent() {
		x.montant = l.Montant // un enfant corrige la ligne sans voir ni effacer son coût
	}
	if !x.avecOublie && x.litres > 0 {
		x.oublie = l.Oublie // formulaire sans la case : la marque reste
	}
	suit := s.operationSuit(ctx, c, l)
	// Pas encore au budget et un coût ajouté : il y va si l'objet est réglé
	// pour (véhicule « Compte commun » ou « Mon budget perso »).
	persoAuto, auto := s.compteAuto(ctx, c, o, l.ObjetID)
	// Un coût déjà là sans dépense liée : elle a été retirée du budget
	// exprès, elle n'y revient pas en corrigeant une note.
	auto = auto && !l.OperationID.Valid && l.Montant == 0 && x.montant > 0
	err = s.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ModifierCarnet(ctx, donnees.ModifierCarnetParams{Jour: x.jour, Libelle: x.libelle, Montant: x.montant, Km: x.km,
			Litres: x.litres, Carburant: x.carburant, Note: x.note, Oublie: x.oublie, ID: l.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		if auto {
			op, err := q.CreerOperation(ctx, donnees.CreerOperationParams{FamilleID: c.Famille.ID, PersoDe: persoAuto, Sens: "depense", Montant: x.montant,
				Categorie: o.Categorie, Libelle: libelleBudget(x.libelle, x.nom), Jour: x.jour, MembreID: memberID(c), CreePar: memberID(c), CreeLe: time.Now().Unix()})
			if err != nil {
				return err
			}
			return q.LierCarnetOperation(ctx, donnees.LierCarnetOperationParams{OperationID: sql.NullInt64{Int64: op.ID, Valid: true}, ID: l.ID, FamilleID: c.Famille.ID})
		}
		if !suit {
			return nil
		}
		// Coût vidé (par un parent) : la dépense quitte le budget (le lien se
		// vide seul).
		if x.montant == 0 {
			if !c.EstParent() {
				return nil
			}
			return q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: l.OperationID.Int64, FamilleID: c.Famille.ID})
		}
		// Seulement ce qui change ici : un montant, un libellé ou un jour
		// corrigé dans Budget n'est pas remis comme avant.
		op, err := q.OperationParID(ctx, donnees.OperationParIDParams{ID: l.OperationID.Int64, FamilleID: c.Famille.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil // retirée du budget à l'instant
		} else if err != nil {
			return err
		}
		if x.montant != l.Montant {
			op.Montant = x.montant
		}
		if x.libelle != l.Libelle {
			op.Libelle = libelleBudget(x.libelle, x.nom)
		}
		if x.jour != l.Jour {
			op.Jour = x.jour
		}
		return q.ModifierOperationCarnet(ctx, donnees.ModifierOperationCarnetParams{Montant: op.Montant, Libelle: op.Libelle, Jour: op.Jour,
			ID: op.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	if x.km != l.Km {
		s.corrigerKm(ctx, c, o, l.ObjetID, l.Km)
		s.noterKm(ctx, c, o, l.ObjetID, x.km, x.jour) // pas changé : le compteur non plus
	}
	s.publier(c, o)
	if suit || auto {
		s.a.Publier(c, "budget", "")
	}
	s.a.Flash(w, "Ligne corrigée ✓")
	s.a.Rediriger(w, r, urlLigne(o, l.ObjetID, x.litres))
}

// echeance : l'échéance {id} de la famille et son objet.
func (s *Suivi) echeance(r *http.Request, c *appli.Contexte) (donnees.Echeance, Objet, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := s.a.Q.EcheanceParID(r.Context(), donnees.EcheanceParIDParams{ID: id, FamilleID: c.Famille.ID})
	o, ok := s.objets[e.Module]
	return e, o, err == nil && ok && s.permis(r.Context(), c, o, e.ObjetID)
}

// modifierEcheance : quoi, quand, fréquence (tout le monde).
func (s *Suivi) modifierEcheance(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, o, ok := s.echeance(r, c)
	if !ok {
		s.a.Echec(w, r, http.StatusNotFound, "Échéance introuvable.")
		return
	}
	libelle := strings.TrimSpace(r.PostFormValue("libelle"))
	jour, okJour := budget.LireJour(r.PostFormValue("jour"), c.Maintenant())
	mois, _ := strconv.ParseInt(r.PostFormValue("repetition_mois"), 10, 64)
	if n := utf8.RuneCountInString(libelle); n < 1 || n > 80 || !okJour || mois < 0 || mois > 120 {
		s.a.Echec(w, r, http.StatusBadRequest, "Indiquez quoi (80 caractères au plus) et une date.")
		return
	}
	// Date pas touchée : l'échéance cochée ou reportée entre-temps garde la nouvelle.
	if r.PostFormValue("vu") == jour {
		jour = e.Jour
	}
	if err := s.a.Q.ModifierEcheance(r.Context(), donnees.ModifierEcheanceParams{Libelle: libelle, Jour: jour, RepetitionMois: mois,
		ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	s.publier(c, o)
	s.a.Flash(w, "Échéance enregistrée ✓")
	s.a.Rediriger(w, r, o.URL(e.ObjetID))
}

// reporter : l'échéance est repoussée d'un mois (pas fait cette fois-ci).
func (s *Suivi) reporter(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, o, ok := s.echeance(r, c)
	if !ok {
		s.a.Echec(w, r, http.StatusNotFound, "Échéance introuvable.")
		return
	}
	if dejaVue(r, e) {
		s.a.Flash(w, "Déjà reportée ✓")
		s.a.Rediriger(w, r, o.URL(e.ObjetID))
		return
	}
	j, err := time.Parse("2006-01-02", e.Jour)
	if err != nil {
		s.a.Echec(w, r, http.StatusBadRequest, "Date invalide.")
		return
	}
	// En retard : un mois à partir d'aujourd'hui (sinon elle resterait en
	// retard après le report).
	if auj, err := time.Parse("2006-01-02", repetition.CleJour(c.Maintenant())); err == nil && j.Before(auj) {
		j = auj
	}
	suivante := AjouterMois(j, 1)
	// Une seule fois même en double envoi : seulement si elle est encore à sa date.
	if _, err := s.a.Q.ReporterEcheanceSiJour(r.Context(), donnees.ReporterEcheanceSiJourParams{Nouveau: suivante.Format("2006-01-02"),
		ID: e.ID, FamilleID: c.Famille.ID, Ancien: e.Jour}); err != nil {
		s.a.ErreurInterne(w, r, err)
		return
	}
	s.publier(c, o)
	s.a.Flash(w, "Reportée au "+appli.Minuscule(appli.DateLongueAn(suivante, c.Maintenant())))
	s.a.Rediriger(w, r, o.URL(e.ObjetID))
}
