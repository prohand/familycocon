// SPDX-License-Identifier: GPL-3.0-or-later

// Package notes : notes de la famille, partagées ou privées.
//
// Droits :
//   - une note partagée est vue par toute la famille ; une note privée par
//     son auteur seulement (pas même par un parent) ;
//   - on modifie ses notes ; un parent modifie aussi les notes partagées ;
//   - seuls les parents suppriment (une note partagée, ou leur note privée).
package notes

import (
	"context"
	"database/sql"
	"familycocon/internal/riche"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Module : le module Notes.
type Module struct{ a *appli.App }

const mod = "notes"

// moduleRappels : l'interrupteur « Rappels » de Moi › Notifications.
const moduleRappels = "rappels"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /notes", mod, appli.Membre, m.page)
	a.Route("GET /notes/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /notes/nouvelle", mod, appli.Membre, m.formulaire)
	a.Route("POST /notes", mod, appli.Membre, m.creer)
	a.AccepterJointsCreation("/notes")
	a.Route("GET /notes/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /notes/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /notes/{id}/epingler", mod, appli.Membre, m.epingler)
	a.Route("POST /notes/{id}/cocher", mod, appli.Membre, m.cocher)
	a.Route("POST /notes/{id}/element", mod, appli.Membre, m.ajouterElement)
	a.Route("POST /notes/{id}/nettoyer", mod, appli.Membre, m.nettoyer)
	a.Route("POST /notes/{id}/photos", mod, appli.Membre, m.ajouterPhoto)
	a.Route("GET /notes/photos/{id}", mod, appli.Membre, m.photo)
	a.Route("POST /notes/photos/{id}/supprimer", mod, appli.Membre, m.supprimerPhoto)
	a.Route("POST /notes/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.Route("POST /notes/{id}/dupliquer", mod, appli.Membre, m.dupliquer)
	a.Route("POST /notes/{id}/modele", mod, appli.Membre, m.changerModele)
	m.routesRangement()
	a.AjouterCorbeille(appli.GenreCorbeille{Cle: mod, Emoji: "📝", Nom: "Note", Module: mod, Table: "notes", Max: notesMax,
		Parties: []appli.PartieCorbeille{
			{Table: "photos_notes", Colonne: "note_id", De: "notes"},
			{Table: "pieces_jointes", Colonne: "objet_id", De: "notes", Module: mod},
		},
		Voir:       func(c *appli.Contexte) bool { return c.Voit(mod) },
		URL:        func(id int64) string { return "/notes/" + strconv.FormatInt(id, 10) },
		Renumerote: renumeroterPhotos,
		// Un rappel passé pendant son séjour dans la corbeille ne part pas.
		Remis: func(ctx context.Context, q *donnees.Queries, famille, id int64) error {
			return q.PasserRappelNote(ctx, donnees.PasserRappelNoteParams{ID: id, FamilleID: famille, Maintenant: time.Now().Unix()})
		}})
	// Pièces jointes : vues par ceux qui voient la note, ajoutées par ceux
	// qui peuvent la modifier.
	a.AjouterJoints(mod, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		n, err := a.Q.NoteParID(ctx, donnees.NoteParIDParams{ID: id, FamilleID: c.Famille.ID})
		if err != nil || !m.visible(ctx, c, n) {
			return false, false
		}
		return true, modifiable(c, n)
	})
	a.Route("GET /notes/categories", mod, appli.Membre, m.pageCategories)
	a.Route("POST /notes/categories", mod, appli.Membre, m.categoriesPost)

	a.AjouterResume(mod, m.resume)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "📝", Texte: "Une note", URL: "/notes/nouvelle"})
	a.AjouterPartage(appli.Partage{Module: mod, Emoji: "📝", Texte: "En note", URL: "/notes/nouvelle"})
}

// Filtres de la liste (« voir ») ; la catégorie a son propre paramètre
// (« cat » : son numéro, ou « sans »).
const (
	toutes    = ""
	privees   = "privees"
	partagees = "partagees"
	enfants   = "enfants" // celles que les enfants voient (parents seulement)
	sansCat   = "sans"
)

type carteNote struct {
	donnees.Note
	Categorie  string // « 🚗 Voiture » (vide : sans catégorie)
	Photos     int64  // nombre de photos
	Joints     int    // nombre de pièces jointes
	Rappel     string // « 28/11 18:00 » (rappel à venir)
	Auteur     *donnees.Membre
	Date       string
	Modifiable bool
	Cachee     bool // réservée aux parents (la note ou sa catégorie)
}

type vueNotes struct {
	Filtre     string
	Categorie  int64 // filtre : 0 toutes, -1 sans catégorie, sinon son numéro
	Categories []Categorie
	Recherche  string
	Cat        string                      // la catégorie pour une adresse (« 3 », « sans », vide)
	Nombres    donnees.CompterNotesVoirRow // notes de chaque filtre « Voir »
	Params     string                      // filtre et recherche, encodés pour une adresse (« voir=…&q=… »)
	Epinglees  []carteNote
	Groupes    []groupe // les autres notes (classement.go)
	Tri        string   // parCategorie ou parDate
	Ouvert     bool     // réglages d'affichage dépliés (un choix vient d'être fait)
	Tronquee   bool     // la liste est coupée (notesListe)
	// Modeles : listes à réutiliser (valise, rentrée…), montrées en haut
	// de la page sans filtre ni recherche : un toucher crée une nouvelle
	// note depuis le modèle.
	Modeles []donnees.NotesModelesRow
}

// Bornes : notes par famille, notes montrées dans la liste, et longueur du
// début de texte montré sur chaque carte.
const (
	notesMax   = 5000
	notesListe = 300
	debutMax   = 300
)

// Bornes d'une note, pour la reprise d'une autre appli (voir internal/tududi).
const (
	NotesMax = notesMax
	TitreMax = 80
	TexteMax = 10000
)

func lireFiltre(r *http.Request) (filtre string, categorie int64, recherche string) {
	q := r.URL.Query()
	filtre = q.Get("voir")
	if filtre != privees && filtre != partagees && filtre != enfants {
		filtre = toutes
	}
	if q.Get("cat") == sansCat {
		categorie = -1
	} else if id, err := strconv.ParseInt(q.Get("cat"), 10, 64); err == nil && id > 0 {
		categorie = id
	}
	recherche = strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(recherche) > 60 {
		recherche = string([]rune(recherche)[:60])
	}
	return filtre, categorie, recherche
}

// modifiable : l'auteur, ou un parent pour une note partagée.
func modifiable(c *appli.Contexte, n donnees.Note) bool {
	auteur := n.AuteurID.Valid && n.AuteurID.Int64 == c.Membre.ID
	return auteur || (c.EstParent() && n.Privee == 0)
}

// supprimable : un parent supprime les notes partagées et les siennes ;
// chacun (même un enfant) supprime ses propres notes privées, que personne
// d'autre ne voit.
func supprimable(c *appli.Contexte, n donnees.Note) bool {
	auteur := n.AuteurID.Valid && n.AuteurID.Int64 == c.Membre.ID
	if n.Privee == 1 {
		return auteur
	}
	return c.EstParent()
}

// visible : une note privée n'est vue que par son auteur ; une note
// réservée aux parents (elle-même ou sa catégorie) est cachée aux enfants,
// sauf à son auteur.
func (m *Module) visible(ctx context.Context, c *appli.Contexte, n donnees.Note) bool {
	if n.AuteurID.Valid && n.AuteurID.Int64 == c.Membre.ID {
		return true
	}
	if n.Privee == 1 {
		return false
	}
	return c.EstParent() || !m.cachee(ctx, n)
}

// cachee : la note est réservée aux parents (elle-même ou sa catégorie).
func (m *Module) cachee(ctx context.Context, n donnees.Note) bool {
	return n.Parents == 1 || m.categorieParents(ctx, n.CategorieID)
}

// annoncer : « Marie a écrit la note … » à ceux qui la voient (rien pour
// une note privée, les parents seulement pour une note qui leur est réservée).
func (m *Module) annoncer(ctx context.Context, c *appli.Contexte, n donnees.Note) {
	if n.Privee == 1 {
		return
	}
	texte := fmt.Sprintf("%s a écrit la note « %s » 📝", c.Membre.Nom, apercu(n.Titre, n.Texte))
	lien := "/notes/" + strconv.FormatInt(n.ID, 10) // toucher la notification ouvre la note
	if m.cachee(ctx, n) {
		m.a.PublierLien(c, mod, texte, lien, m.a.Parents(ctx, c)) // les parents seulement
		return
	}
	m.a.PublierLien(c, mod, texte, lien, nil)
}

// reserverActivite : une note cachée : ses nouvelles déjà écrites (« Ce qui
// s'est passé ») ne sont plus montrées qu'à ceux qui la voient.
func (m *Module) reserverActivite(ctx context.Context, c *appli.Contexte, n donnees.Note) error {
	adresse := "/notes/" + strconv.FormatInt(n.ID, 10)
	switch {
	case n.Privee == 1:
		return m.a.ReserverActivite(ctx, c, mod, adresse, "", []int64{n.AuteurID.Int64}, true)
	case m.cachee(ctx, n):
		return m.a.ReserverActivite(ctx, c, mod, adresse, "", append(m.a.Parents(ctx, c), n.AuteurID.Int64), false)
	}
	return nil
}

// paramsListe : « voir=privees&q=pain+%26+beurre », pour les adresses de
// la liste (les attributs hx-* ne sont pas encodés par le gabarit).
func paramsListe(filtre string, categorie int64, recherche string) string {
	v := url.Values{}
	if filtre != toutes {
		v.Set("voir", filtre)
	}
	switch {
	case categorie == -1:
		v.Set("cat", sansCat)
	case categorie > 0:
		v.Set("cat", strconv.FormatInt(categorie, 10))
	}
	if recherche != "" {
		v.Set("q", recherche)
	}
	return v.Encode()
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, filtre string, categorie int64, recherche, tri string) (*vueNotes, error) {
	if filtre == enfants && !c.EstParent() {
		filtre = toutes
	}
	// Le filtre, la recherche (texte cherché tel quel, % et _ compris) et la
	// borne sont appliqués en SQL ; seul le début du texte est lu.
	lignes, err := m.a.Q.NotesVisibles(ctx, donnees.NotesVisiblesParams{
		FamilleID: c.Famille.ID, MembreID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Parent: estParent(c),
		Filtre: filtre, Categorie: categorie, Motif: recherche, Nombre: notesListe + 1})
	if err != nil {
		return nil, err
	}
	cats, err := m.categories(ctx, c)
	if err != nil {
		return nil, err
	}
	nomCat := map[int64]string{}
	for i := range cats {
		cats[i].Active = cats[i].ID == categorie
		nomCat[cats[i].ID] = cats[i].Etiquette()
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	joints, err := m.a.JointsParObjet(ctx, c, mod)
	if err != nil {
		return nil, err
	}
	v := &vueNotes{Filtre: filtre, Categorie: categorie, Categories: cats, Recherche: recherche, Tri: tri, Params: paramsListe(filtre, categorie, recherche)}
	if v.Nombres, err = m.a.Q.CompterNotesVoir(ctx, donnees.CompterNotesVoirParams{FamilleID: c.Famille.ID,
		MembreID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Parent: estParent(c), Categorie: categorie, Motif: recherche}); err != nil {
		return nil, err
	}
	switch {
	case categorie == -1:
		v.Cat = sansCat
	case categorie > 0:
		v.Cat = strconv.FormatInt(categorie, 10)
	}
	if len(lignes) > notesListe {
		lignes, v.Tronquee = lignes[:notesListe], true
	}
	if filtre == toutes && categorie == 0 && recherche == "" {
		if v.Modeles, err = m.a.Q.NotesModeles(ctx, donnees.NotesModelesParams{FamilleID: c.Famille.ID,
			MembreID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Parent: estParent(c)}); err != nil {
			return nil, err
		}
	}
	var autres []carteNote
	for _, l := range lignes {
		n := donnees.Note{ID: l.ID, FamilleID: c.Famille.ID, AuteurID: l.AuteurID, Titre: l.Titre, Texte: l.Debut,
			Couleur: l.Couleur, Epinglee: l.Epinglee, Privee: l.Privee, ModifieLe: l.ModifieLe, Modele: l.Modele, CategorieID: l.CategorieID}
		if utf8.RuneCountInString(n.Texte) >= debutMax {
			n.Texte += "…"
		}
		n.Texte = apercuCases(n.Texte)
		cn := carteNote{Note: n, Categorie: nomCat[l.CategorieID.Int64], Photos: l.Photos, Joints: len(joints[n.ID]), Date: dateCourte(c.Heure(n.ModifieLe), c.Maintenant()), Modifiable: modifiable(c, n),
			Cachee: l.Cachee == 1 && n.Privee == 0}
		if l.RappelLe > 0 && l.RappelEnvoye == 0 {
			quand := time.Unix(l.RappelLe, 0).In(c.Lieu)
			cn.Rappel = appli.DateCourte(quand, c.Maintenant()) + " " + quand.Format("15:04")
		}
		if n.AuteurID.Valid {
			cn.Auteur = parID[n.AuteurID.Int64]
		}
		if n.Epinglee == 1 {
			v.Epinglees = append(v.Epinglees, cn)
		} else {
			autres = append(autres, cn)
		}
	}
	v.grouper(autres, c.Maintenant())
	return v, nil
}

// dateCourte : « 14:32 » aujourd'hui, « 22 novembre » sinon ; une autre
// année, « 22 nov. 2025 » (en entier, la date passait sur deux lignes).
func dateCourte(t, maintenant time.Time) string {
	if t.Format("2006-01-02") == maintenant.Format("2006-01-02") {
		return t.Format("15:04")
	}
	if t.Year() != maintenant.Year() {
		return appli.QuantiemeFR(t) + " " + appli.MoisCourtFR(t.Month()) + " " + strconv.Itoa(t.Year())
	}
	return appli.QuantiemeFR(t) + " " + appli.MoisFR(t.Month())
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	filtre, categorie, recherche := lireFiltre(r)
	v, err := m.vue(r.Context(), c, filtre, categorie, recherche, m.lireTri(r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.garderTri(w, r)
	v.Ouvert = r.URL.Query().Has("tri") || r.URL.Query().Has("voir")
	m.a.Afficher(w, r, c, "notes/liste", "Notes", mod, v)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	filtre, categorie, recherche := lireFiltre(r)
	v, err := m.vue(r.Context(), c, filtre, categorie, recherche, m.lireTri(r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "notes/liste", "notes", v)
}

func (m *Module) note(r *http.Request, c *appli.Contexte) (donnees.Note, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Note{}, false
	}
	n, err := m.a.Q.NoteParID(r.Context(), donnees.NoteParIDParams{ID: id, FamilleID: c.Famille.ID})
	return n, err == nil && m.visible(r.Context(), c, n)
}

type formNote struct {
	Nouvelle    bool
	Note        donnees.Note
	Modifiable  bool
	Supprimable bool
	Cases       map[string]any // liste à cocher dans le texte (voir vueCases)
	Categories  []Categorie    // choix de la catégorie
	Photos      []donnees.PhotoNote
	Edition     template.HTML // contenu de l'éditeur (voir format.go)
	Ouvert      bool          // note avec des cases : éditeur déplié (« ?modifier=1 »)
	// Rappel : valeur du champ (« 2026-11-28T18:00 ») et texte
	// (« vendredi 28/11 à 18:00 ») ; vides : aucun rappel à venir.
	RappelValeur, RappelTexte string
	// RappelsCoupes : « Notifications non activées… » (vide : ce membre
	// recevra le rappel).
	RappelsCoupes string
	// PeutPriver : « Moi seul » est proposé dans « Qui la voit ? » (toujours
	// à la création et pour une note déjà privée ; pour une note partagée,
	// seulement à un parent qui en est l'auteur).
	PeutPriver bool
	// Joints : les pièces jointes (documents).
	Joints appli.VueJoints
	// PeutCacher : « Parents seulement » est proposé (parents).
	PeutCacher bool
	// Cachee : la note est cachée aux enfants par sa catégorie.
	CacheeParCategorie bool
}

// peutPriver : qui peut rendre privée une note déjà partagée ? Seulement
// un parent qui en est l'auteur : la note disparaît pour le reste de la
// famille, ce qui revient à la supprimer (réservé aux parents).
func peutPriver(c *appli.Contexte, n donnees.Note) bool {
	auteur := n.AuteurID.Valid && n.AuteurID.Int64 == c.Membre.ID
	return auteur && (n.Privee == 1 || c.EstParent())
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formNote{Nouvelle: r.PathValue("id") == "", Modifiable: true, PeutPriver: true, PeutCacher: c.EstParent()}
	if f.Nouvelle {
		f.Note = donnees.Note{Couleur: 1}
		// Venue de « Partager » : titre et texte préremplis.
		f.Note.Titre, f.Note.Texte = appli.LirePrerempli(r, 80, 10000)
		if r.URL.Query().Get("voir") == privees {
			f.Note.Privee = 1
		}
		// Venue d'une catégorie de la liste : la note y est rangée.
		if id, err := strconv.ParseInt(r.URL.Query().Get("cat"), 10, 64); err == nil && id > 0 {
			f.Note.CategorieID = sqlNul(m.categorieOuverte(r.Context(), c, id))
			f.CacheeParCategorie = m.categorieParents(r.Context(), f.Note.CategorieID)
		}
	} else {
		n, ok := m.note(r, c)
		if !ok {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Note introuvable", "Cette note n'existe plus.")
			return
		}
		f.Note, f.Modifiable, f.PeutPriver = n, modifiable(c, n), peutPriver(c, n)
		f.CacheeParCategorie = m.categorieParents(r.Context(), n.CategorieID)
		f.Supprimable = supprimable(c, n)
		if len(Cases(n.Texte)) > 0 {
			f.Cases = vueCases(c, n, false)
		}
		photos, err := m.a.Q.PhotosNote(r.Context(), donnees.PhotosNoteParams{NoteID: n.ID, FamilleID: c.Famille.ID})
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		f.Photos = enBas(n.Texte, photos) // celles du texte y sont montrées
		if f.Joints, err = m.a.Joints(r.Context(), c, mod, n.ID, f.Modifiable, "/notes/"+strconv.FormatInt(n.ID, 10)); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	}
	cats, err := m.categories(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.Categories = cats
	f.Edition = riche.HTML(f.Note.Texte, riche.Options{Mode: riche.Edition, Note: f.Note.ID})
	f.Ouvert = r.URL.Query().Get("modifier") == "1"
	if f.Note.RappelLe > 0 && f.Note.RappelEnvoye == 0 {
		t := time.Unix(f.Note.RappelLe, 0).In(c.Lieu)
		f.RappelValeur, f.RappelTexte = t.Format(formatRappel), quandRappel(t, c.Maintenant())
	}
	f.RappelsCoupes = m.a.RappelsCoupes(r.Context(), c, moduleRappels)
	titre := "Nouvelle note"
	if !f.Nouvelle {
		titre = f.Note.Titre
		if titre == "" {
			titre = "Note"
		}
	}
	m.a.Afficher(w, r, c, "notes/note", titre, mod, f)
}

type saisie struct {
	titre, texte     string
	couleur          int64
	privee, epinglee int64
	parents          int64 // cachée aux enfants (choisi par un parent)
}

func lire(r *http.Request) (saisie, string) {
	s := saisie{titre: strings.TrimSpace(r.PostFormValue("titre")),
		// Le navigateur envoie « \r\n » : un seul signe par fin de ligne.
		texte: strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("texte"), "\r\n", "\n"))}
	if utf8.RuneCountInString(s.titre) > TitreMax {
		return s, "Titre : 80 caractères au plus."
	}
	if utf8.RuneCountInString(s.texte) > TexteMax {
		return s, "Note trop longue (10 000 caractères au plus)."
	}
	// Une case laissée vide (« [ ] » seul, au bout d'une liste) ne compte pas.
	s.texte = strings.TrimSpace(sansCasesVides(s.texte))
	if s.titre == "" && s.texte == "" {
		return s, "La note est vide."
	}
	s.couleur, _ = strconv.ParseInt(r.PostFormValue("couleur"), 10, 64)
	if s.couleur < 1 || s.couleur > 6 {
		s.couleur = 1
	}
	if r.PostFormValue("epinglee") == "1" {
		s.epinglee = 1
	}
	return s, ""
}

// apercu : le titre, ou le début du texte.
func apercu(titre, texte string) string {
	if titre != "" {
		return titre
	}
	r := []rune(riche.LigneSimple(strings.SplitN(texte, "\n", 2)[0]))
	if len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return string(r)
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	// Fichiers joints dès la création : les champs sont lus d'abord (voir
	// appli.LireCreation), les fichiers une fois l'objet créé.
	j, err := m.a.LireCreation(r)
	if err != nil {
		m.a.EchecCreation(w, r, err)
		return
	}
	s, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// « Qui la voit ? » : toute la famille, parents seulement ou moi seul.
	s.privee, s.parents = appli.LireVisibilite(r, c)
	if nb, err := m.a.Q.CompterNotesFamille(r.Context(), c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if nb >= notesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d notes au plus : demandez à un parent d'en supprimer.", notesMax))
		return
	}
	s.texte = garderMarques(s.texte, nil) // pas encore de photo
	t := time.Now().Unix()
	categorie := sqlNul(m.lireCategorie(r, c))
	var n donnees.Note
	// La note et sa catégorie ensemble : une panne entre les deux laisserait
	// visible de tous une note rangée chez les parents.
	err = m.a.Transaction(r.Context(), func(q *donnees.Queries) (err error) {
		n, err = q.CreerNote(r.Context(), donnees.CreerNoteParams{
			FamilleID: c.Famille.ID, AuteurID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Titre: s.titre, Texte: s.texte,
			Couleur: s.couleur, Epinglee: s.epinglee, Privee: s.privee, Parents: s.parents, CreeLe: t, ModifieLe: t,
		})
		if err != nil {
			return err
		}
		n.CategorieID = categorie
		return ranger(r.Context(), q, c, n.ID, categorie.Int64)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.annoncer(r.Context(), c, n)
	// Les fichiers (avant de lire « suite » : htmx le met après eux).
	m.a.Flash(w, "Note enregistrée ✓"+j.Garder(r.Context(), c, mod, n.ID))
	// Une liste s'ouvre aussitôt (pour cocher, ajouter des éléments ou des
	// photos) ; une note simple ramène à la liste des notes.
	if r.PostFormValue("suite") == "ouvrir" {
		// « Enregistrer et ajouter des photos » : l'éditeur reste ouvert.
		m.a.Rediriger(w, r, "/notes/"+strconv.FormatInt(n.ID, 10)+"?modifier=1")
		return
	}
	if len(Cases(n.Texte)) > 0 {
		m.a.Rediriger(w, r, "/notes/"+strconv.FormatInt(n.ID, 10))
		return
	}
	m.a.Rediriger(w, r, "/notes")
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.note(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Note introuvable.")
		return
	}
	if !modifiable(c, n) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul son auteur (ou un parent) peut la modifier.")
		return
	}
	s, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// « Qui la voit ? » : toute la famille, parents seulement ou moi seul.
	s.privee, s.parents = appli.LireVisibilite(r, c)
	// Rendre privée une note partagée la fait disparaître pour les autres :
	// réservé à un parent qui en est l'auteur. Et seul l'auteur change ce
	// réglage (sinon la note disparaîtrait pour lui).
	if !(n.AuteurID.Valid && n.AuteurID.Int64 == c.Membre.ID) || (s.privee == 1 && !peutPriver(c, n)) {
		s.privee = n.Privee
	}
	// « Parents seulement » : choisi par un parent ; un enfant ne le change pas.
	if !c.EstParent() {
		s.parents = n.Parents
	}
	if appli.PasTouche(r, "epinglee") { // épinglée d'un doigt entre-temps
		s.epinglee = n.Epinglee
	}
	// Catégorie : un enfant ne voit pas les catégories des parents ; une note
	// qu'un parent y a rangée y reste.
	categorie := m.lireCategorie(r, c)
	if !c.EstParent() && m.categorieParents(r.Context(), n.CategorieID) {
		categorie = n.CategorieID.Int64
	}
	// Repères de photos : seulement celles de cette note.
	photos, err := m.a.Q.PhotosNote(r.Context(), donnees.PhotosNoteParams{NoteID: n.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	s.texte = garderMarques(s.texte, photos)
	// version : la note telle qu'elle était à l'ouverture du formulaire. Si
	// quelqu'un l'a changée entre-temps, rien n'est écrasé : on prévient
	// (la saisie reste à l'écran).
	avant, _ := strconv.ParseInt(r.PostFormValue("version"), 10, 64)
	var k int64
	err = m.a.Transaction(r.Context(), func(q *donnees.Queries) (err error) {
		k, err = q.ModifierNote(r.Context(), donnees.ModifierNoteParams{
			Titre: s.titre, Texte: s.texte, Couleur: s.couleur, Epinglee: s.epinglee, Privee: s.privee, Parents: s.parents,
			ModifieLe: max(time.Now().Unix(), n.ModifieLe+1), ID: n.ID, FamilleID: c.Famille.ID, Avant: avant,
		})
		if err != nil || k == 0 {
			return err
		}
		return ranger(r.Context(), q, c, n.ID, categorie)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if k == 0 {
		m.a.Echec(w, r, http.StatusConflict, "Quelqu'un vient de modifier cette note : copiez votre texte, puis rechargez la page.")
		return
	}
	// Note cachée après coup : « Léa a écrit la note… » l'est aussi (l'activité).
	if apres, ok := m.note(r, c); ok {
		if err := m.reserverActivite(r.Context(), c, apres); err != nil {
			m.a.Journal.Warn("notes : nouvelles pas cachées", "erreur", err)
		}
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Note enregistrée ✓")
	m.a.Rediriger(w, r, "/notes")
}

func (m *Module) epingler(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.note(r, c)
	if !ok || !modifiable(c, n) {
		m.a.Echec(w, r, http.StatusForbidden, "Note introuvable ou non modifiable.")
		return
	}
	// L'état voulu est envoyé (« 1 » : épinglée) : un double toucher ne
	// remet pas la note dans l'état d'avant.
	var voulu int64
	if r.PostFormValue("epinglee") == "1" {
		voulu = 1
	}
	if err := m.a.Q.EpinglerNote(r.Context(), donnees.EpinglerNoteParams{Epinglee: voulu, ID: n.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if !appli.EstFragment(r) {
		http.Redirect(w, r, "/notes", http.StatusSeeOther)
		return
	}
	filtre, categorie, recherche := lireFiltre(r)
	v, err := m.vue(r.Context(), c, filtre, categorie, recherche, m.lireTri(r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "notes/liste", "notes", v)
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	n, ok := m.note(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Note introuvable.")
		return
	}
	if !supprimable(c, n) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer une note partagée.")
		return
	}
	ctx := r.Context()
	j := appli.Jete{Genre: mod, ID: n.ID, Titre: titreCourt(n.Titre, n.Texte)}
	if j.Titre == "" {
		j.Titre = "Note sans titre"
	}
	if n.Privee == 1 {
		j.PriveDe = c.Membre.ID
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Sa catégorie « Parents seulement » peut disparaître d'ici la remise.
		if err := q.CacherNoteCategorie(ctx, donnees.CacherNoteCategorieParams{ID: n.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		return m.a.Jeter(ctx, q, c, j)
	}); err != nil {
		m.a.EchecJeter(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Note mise à la corbeille (30 jours)")
	m.a.Rediriger(w, r, "/notes")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	n, err := m.a.Q.CompterNotes(ctx, donnees.CompterNotesParams{FamilleID: c.Famille.ID, MembreID: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, Parent: estParent(c)})
	if err != nil || n == 0 {
		return appli.Resume{Info: "Aucune note", Vide: true}
	}
	return appli.Resume{Info: appli.Pluriel(n, "note", "notes")}
}
