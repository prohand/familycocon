// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/suivi"
	txt "familycocon/internal/texte"
)

// Papiers : carte d'identité, passeport, permis, carte Vitale, titre de
// séjour… de chaque membre (ou d'un proche, titulaire écrit à la main).
// Réservé aux parents (numéros personnels).
//
// La date de fin donne deux échéances du suivi, tenues à jour ici :
//   - « Demander le renouvellement », quelques mois avant (délais des
//     mairies pour une carte d'identité ou un passeport) ;
//   - « Fin de validité », le jour même.
// Elles arrivent dans « À venir », l'agenda et la notification du matin
// sans rien de plus. Une photo du papier se met dans les documents de la
// fiche (comme la carte grise d'un véhicule).

const modPapiers = "papiers"

// Échéances tenues à jour par le module.
const (
	libelleRenouveler = "Demander le renouvellement"
	libelleFinPapier  = "Fin de validité"
)

// GenrePapier : un genre de papier, son emoji et le délai conseillé pour
// demander le renouvellement (mois avant la fin).
type GenrePapier struct {
	Cle, Nom, Emoji string
	Avance          int64
}

// GenresPapiers : les genres proposés (« autre » en dernier).
var GenresPapiers = []GenrePapier{
	{"cni", "Carte d'identité", "🪪", 3},
	{"passeport", "Passeport", "🛂", 3},
	{"permis", "Permis de conduire", "🚗", 2},
	{"vitale", "Carte Vitale", "💚", 1},
	{"sejour", "Titre de séjour", "📄", 4},
	{"mutuelle", "Carte de mutuelle", "🩺", 1},
	{"assurance", "Attestation d'assurance", "🛡️", 1},
	{"autre", "Autre papier", "📄", 1},
}

func genrePapier(cle string) GenrePapier {
	for _, g := range GenresPapiers {
		if g.Cle == cle {
			return g
		}
	}
	return GenresPapiers[len(GenresPapiers)-1]
}

func (m *Module) brancherPapiers() {
	a := m.a
	a.Route("GET /papiers", modPapiers, appli.Parent, m.listePapiers)
	a.Route("GET /papiers/nouveau", modPapiers, appli.Parent, m.formPapier)
	a.Route("POST /papiers", modPapiers, appli.Parent, m.enregistrerPapier)
	a.Route("GET /papiers/{id}", modPapiers, appli.Parent, m.fichePapier)
	a.Route("GET /papiers/{id}/modifier", modPapiers, appli.Parent, m.formPapier)
	a.Route("POST /papiers/{id}", modPapiers, appli.Parent, m.enregistrerPapier)
	a.Route("POST /papiers/{id}/supprimer", modPapiers, appli.Parent, m.supprimerPapier)
	a.AjouterRecherche(modPapiers, m.chercherPapiers)
	// Un membre qui quitte la famille : ses papiers restent, avec son prénom
	// écrit à la main (il n'est plus trouvé parmi les membres actifs).
	// (Le membre est déjà désactivé ici : son prénom est lu par la requête.)
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.LibererPapiersMembre(ctx, donnees.LibererPapiersMembreParams{FamilleID: famille,
			MembreID: sql.NullInt64{Int64: membre, Valid: true}})
	})

	m.s.Enregistrer(suivi.Objet{
		Module: modPapiers, Emoji: "🛂", SansCarnet: true,
		Nom: func(ctx context.Context, famille, id int64) (string, bool) {
			x, err := a.Q.PapierParID(ctx, donnees.PapierParIDParams{ID: id, FamilleID: famille})
			if err != nil {
				return "", false
			}
			return m.nomPapier(ctx, famille, x), true
		},
		Noms: func(ctx context.Context, famille int64) (map[int64]string, error) {
			l, err := a.Q.PapiersFamille(ctx, famille)
			noms := make(map[int64]string, len(l))
			prenoms := m.prenoms(ctx, famille)
			for _, x := range l {
				noms[x.ID] = nomPapier(prenoms, x)
			}
			return noms, err
		},
		URL: func(id int64) string { return fmt.Sprintf("/papiers/%d", id) },
	})
	a.AjouterResume(modPapiers, func(ctx context.Context, c *appli.Contexte) appli.Resume {
		l, err := a.Q.PapiersFamille(ctx, c.Famille.ID)
		if err != nil || len(l) == 0 {
			return appli.Resume{Info: "Aucun papier", Vide: true}
		}
		alertes := m.alertes(ctx, c, modPapiers)
		for _, x := range l {
			if al := alertes[x.ID]; al != "" {
				return appli.Resume{Info: al, Badge: 1}
			}
		}
		return appli.Resume{Info: appli.Pluriel(len(l), "papier", "papiers")}
	})
	a.AjouterAction(appli.Ajout{Module: modPapiers, Emoji: "🛂", Texte: "Un papier", URL: "/papiers/nouveau"})
}

// prenoms : ceux des membres, lus une fois pour toute une liste de papiers.
func (m *Module) prenoms(ctx context.Context, famille int64) map[int64]string {
	l, err := m.a.Q.MembresDeFamille(ctx, famille)
	if err != nil {
		return nil // le nom écrit à la main suffit
	}
	out := make(map[int64]string, len(l))
	for _, mb := range l {
		out[mb.ID] = mb.Nom
	}
	return out
}

// nomPapier : « Passeport de Léa » (ou « Passeport » sans titulaire). Le
// prénom du membre, sinon le nom écrit à la main.
func nomPapier(prenoms map[int64]string, x donnees.Papier) string {
	nom, qui := genrePapier(x.Genre).Nom, x.Titulaire
	if p := prenoms[x.MembreID.Int64]; x.MembreID.Valid && p != "" {
		qui = p
	}
	if qui != "" {
		nom += " de " + qui
	}
	return nom
}

func (m *Module) nomPapier(ctx context.Context, famille int64, x donnees.Papier) string {
	return nomPapier(m.prenoms(ctx, famille), x)
}

// etatPapier : « Valable jusqu'au 12 avril 2031 », « Expiré depuis le … »
// ou « Sans date de fin ».
func etatPapier(x donnees.Papier, maintenant time.Time) string {
	fin, err := time.Parse("2006-01-02", x.Fin)
	if err != nil {
		return "Sans date de fin"
	}
	date := strings.ToLower(appli.DateLongue(fin)[:1]) + appli.DateLongue(fin)[1:] + " " + strconv.Itoa(fin.Year())
	if finie(fin, maintenant) {
		return "Expiré depuis le " + strings.TrimPrefix(date, strings.SplitN(date, " ", 2)[0]+" ")
	}
	return "Valable jusqu'au " + date
}

func (m *Module) papier(r *http.Request, c *appli.Contexte) (donnees.Papier, bool) {
	x, err := m.a.Q.PapierParID(r.Context(), donnees.PapierParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	return x, err == nil
}

func (m *Module) listePapiers(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.a.Q.PapiersFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueListe{Titre: "Papiers", Emoji: "🛂", Module: modPapiers, Nouveau: "/papiers/nouveau", TexteNouveau: "＋ Papier",
		Vide: "Carte d'identité, passeport, permis… : le renouvellement sera rappelé à temps (les mairies demandent souvent plusieurs mois)."}
	alertes := m.alertes(ctx, c, modPapiers)
	prenoms := m.prenoms(ctx, c.Famille.ID)
	for _, x := range l {
		v.Elements = append(v.Elements, Element{URL: fmt.Sprintf("/papiers/%d", x.ID), Emoji: genrePapier(x.Genre).Emoji,
			Nom: nomPapier(prenoms, x), Detail: etatPapier(x, c.Maintenant()), Alerte: alertes[x.ID]})
	}
	m.a.Afficher(w, r, c, "foyer/liste", "Papiers", modPapiers, v)
}

func (m *Module) fichePapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.papier(r, c)
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Papier introuvable", "Ce papier n'existe plus.")
		return
	}
	g := genrePapier(x.Genre)
	v := vueFiche{Retour: "/papiers", TitreRetour: "Papiers", Emoji: g.Emoji, Nom: m.nomPapier(r.Context(), c.Famille.ID, x),
		TitreSuivi: "À venir", Modifier: fmt.Sprintf("/papiers/%d/modifier", x.ID), Supprimer: fmt.Sprintf("/papiers/%d/supprimer", x.ID)}
	v.Infos = append(v.Infos, "📅 "+etatPapier(x, c.Maintenant()))
	if x.Numero != "" {
		v.Infos = append(v.Infos, "🔢 N° "+x.Numero)
	}
	if x.Rangement != "" {
		v.Infos = append(v.Infos, "📁 Rangé : "+x.Rangement)
	}
	if x.Fin != "" && x.AvanceMois > 0 {
		v.Infos = append(v.Infos, fmt.Sprintf("⏰ Renouvellement rappelé %d mois avant la fin", x.AvanceMois))
	}
	v.Notes = x.Notes
	m.afficherFiche(w, r, c, modPapiers, x.ID, v)
}

type formPapier struct {
	Nouveau bool
	P       donnees.Papier
	Genres  []GenrePapier
	Membres []donnees.Membre
	Avances []int64 // choix « n mois avant »
}

func (m *Module) formPapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formPapier{Nouveau: r.PathValue("id") == "", P: donnees.Papier{Genre: "cni", AvanceMois: 3}, Genres: GenresPapiers,
		Avances: []int64{1, 2, 3, 4, 6, 9, 12}}
	if !f.Nouveau {
		x, ok := m.papier(r, c)
		if !ok {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Papier introuvable", "Ce papier n'existe plus.")
			return
		}
		f.P = x
	}
	var err error
	if f.Membres, err = m.a.Membres(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "foyer/papier", "Papier", modPapiers, f)
}

// avanceMax : le renouvellement est rappelé au plus 12 mois avant la fin.
const avanceMax = 12

func (m *Module) enregistrerPapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	titulaire, err1 := texte(r, "titulaire", 60)
	numero, err2 := texte(r, "numero", 40)
	rangement, err3 := texte(r, "rangement", 200)
	notes, err4 := texte(r, "notes", 1000)
	if err := firstErr(err1, err2, err3, err4); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Un champ est trop long.")
		return
	}
	genre := r.PostFormValue("genre")
	if genrePapier(genre).Cle != genre {
		m.a.Echec(w, r, http.StatusBadRequest, "Genre de papier inconnu.")
		return
	}
	// Titulaire : un membre de la famille (vérifié), sinon le nom écrit.
	var membre sql.NullInt64
	if id, _ := strconv.ParseInt(r.PostFormValue("membre_id"), 10, 64); id > 0 {
		if _, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID}); err != nil {
			m.a.Echec(w, r, http.StatusBadRequest, "Membre inconnu.")
			return
		}
		membre, titulaire = sql.NullInt64{Int64: id, Valid: true}, ""
	}
	fin := r.PostFormValue("fin")
	if t, err := time.Parse("2006-01-02", fin); fin != "" && (err != nil || t.Year() < 1950 || t.Year() > 2100) {
		m.a.Echec(w, r, http.StatusBadRequest, "Date de fin invalide.")
		return
	}
	avance, err := strconv.ParseInt(r.PostFormValue("avance_mois"), 10, 64)
	if err != nil || avance < 0 || avance > avanceMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Rappel du renouvellement : 0 à %d mois avant la fin.", avanceMax))
		return
	}
	id := idDe(r)
	var ancien donnees.Papier
	if r.PathValue("id") == "" {
		if n, err := m.a.Q.CompterPapiers(ctx, c.Famille.ID); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		} else if n >= 300 {
			m.a.Echec(w, r, http.StatusBadRequest, "Trop de papiers (300 au plus).")
			return
		}
	} else if x, ok := m.papier(r, c); !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Papier introuvable.")
		return
	} else {
		ancien = x
	}
	// Le papier et ses deux échéances changent ensemble.
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if r.PathValue("id") == "" {
			x, err := q.CreerPapier(ctx, donnees.CreerPapierParams{FamilleID: c.Famille.ID, MembreID: membre, Titulaire: titulaire, Genre: genre,
				Numero: numero, Fin: fin, AvanceMois: avance, Rangement: rangement, Notes: notes, CreeLe: time.Now().Unix()})
			if err != nil {
				return err
			}
			id = x.ID
		} else if err := q.ModifierPapier(ctx, donnees.ModifierPapierParams{MembreID: membre, Titulaire: titulaire, Genre: genre, Numero: numero,
			Fin: fin, AvanceMois: avance, Rangement: rangement, Notes: notes, ID: id, FamilleID: c.Famille.ID}); err != nil {
			return err
		} else if ancien.Fin == fin && ancien.AvanceMois == avance {
			// Même date de fin, même délai : les échéances restent comme
			// elles sont (« C'est fait » ou un report ne sont pas perdus
			// quand on corrige le numéro ou le rangement).
			return nil
		}
		return echeancesPapier(ctx, q, c, id, fin, avance)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, modPapiers, "")
	m.a.Flash(w, "Papier enregistré 🛂")
	m.a.Rediriger(w, r, fmt.Sprintf("/papiers/%d", id))
}

// echeancesPapier : remet les deux échéances d'après la date de fin (une
// échéance déjà passée n'est pas créée : rien à rappeler).
func echeancesPapier(ctx context.Context, q *donnees.Queries, c *appli.Contexte, id int64, fin string, avance int64) error {
	for _, l := range []string{libelleRenouveler, libelleFinPapier} {
		if err := q.SupprimerEcheanceLibelle(ctx, donnees.SupprimerEcheanceLibelleParams{FamilleID: c.Famille.ID, Module: modPapiers,
			ObjetID: id, Libelle: l}); err != nil {
			return err
		}
	}
	f, err := time.Parse("2006-01-02", fin)
	if err != nil {
		return nil // sans date de fin : rien à rappeler
	}
	auj, _ := time.Parse("2006-01-02", c.Maintenant().Format("2006-01-02"))
	creer := func(libelle string, jour time.Time) error {
		if jour.Before(auj) {
			return nil
		}
		_, err := q.CreerEcheance(ctx, donnees.CreerEcheanceParams{FamilleID: c.Famille.ID, Module: modPapiers, ObjetID: id,
			Libelle: libelle, Jour: jour.Format("2006-01-02"), CreeLe: time.Now().Unix()})
		return err
	}
	if avance > 0 && !finie(f, c.Maintenant()) {
		// Date du renouvellement déjà passée, papier encore valable : c'est
		// pour aujourd'hui (il est temps).
		if err := creer(libelleRenouveler, maxDate(suivi.AjouterMois(f, -int(avance)), auj)); err != nil {
			return err
		}
	}
	return creer(libelleFinPapier, f)
}

func (m *Module) supprimerPapier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.papier(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Papier introuvable.")
		return
	}
	m.supprimerObjet(w, r, c, modPapiers, x.ID, m.nomPapier(r.Context(), c.Famille.ID, x), "/papiers", func(ctx context.Context, q *donnees.Queries) error {
		return q.SupprimerPapier(ctx, donnees.SupprimerPapierParams{ID: x.ID, FamilleID: c.Famille.ID})
	})
}

// chercherPapiers : recherche globale (genre, titulaire, numéro).
func (m *Module) chercherPapiers(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	if !c.EstParent() {
		return nil, nil
	}
	l, err := m.a.Q.PapiersFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		nom := m.nomPapier(ctx, c.Famille.ID, x)
		if txt.Contient(nom+" "+x.Numero, q) {
			out = append(out, appli.Resultat{Emoji: genrePapier(x.Genre).Emoji, Titre: nom, Detail: etatPapier(x, c.Maintenant()),
				URL: fmt.Sprintf("/papiers/%d", x.ID)})
		}
	}
	return out, nil
}

// maxDate : la plus tardive des deux dates.
func maxDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
