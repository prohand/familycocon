// SPDX-License-Identifier: GPL-3.0-or-later

package frais

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Frais partagés avec quelqu'un qui n'est pas dans l'appli (l'autre parent,
// en garde alternée…) : qui a payé quoi, quelle part revient à l'autre, et
// donc qui doit combien. Le relevé (page à imprimer ou fichier CSV) est à lui
// envoyer soi-même : l'appli n'envoie rien.

// Bornes des partages.
const (
	partagesMax = 10
	lignesMax   = 2000 // par partage
	lignesVues  = 60
	nomMax      = 40
)

func (m *Module) brancherPartages() {
	a := m.a
	a.Route("GET /partages", mod, appli.Parent, m.pagePartages)
	a.Route("POST /partages", mod, appli.Parent, m.creerPartage)
	a.Route("POST /partages/{id}", mod, appli.Parent, m.modifierPartage)
	a.Route("POST /partages/{id}/supprimer", mod, appli.Parent, m.supprimerPartage)
	a.Route("POST /partages/{id}/lignes", mod, appli.Parent, m.ajouterLigne)
	a.Route("POST /partages/{id}/lignes/{ligne}/supprimer", mod, appli.Parent, m.supprimerLigne)
	a.Route("GET /partages/{id}/releve", mod, appli.Parent, m.releve)
	a.Route("GET /partages/{id}/csv", mod, appli.Parent, m.releveCSV)
}

func adressePartage(id int64) string { return "/partages?avec=" + strconv.FormatInt(id, 10) }

// effet : ce que la ligne change au solde. Positif : l'autre nous doit plus.
//   - nous avons payé : l'autre doit sa part ;
//   - l'autre a payé : nous devons la nôtre ;
//   - règlement : l'argent donné, en entier.
func effet(x donnees.PartageLigne) int64 {
	sienne := partDe(x)
	switch {
	case x.Reglement == 1 && x.ParNous == 1:
		return x.Montant
	case x.Reglement == 1:
		return -x.Montant
	case x.ParNous == 1:
		return sienne
	}
	return sienne - x.Montant
}

// partDe : la part de l'autre, au centime le plus proche (la nôtre est le
// reste : les deux font toujours le total).
func partDe(x donnees.PartageLigne) int64 { return (x.Montant*x.Part + 50) / 100 }

// lignePartage : une ligne affichée.
type lignePartage struct {
	donnees.PartageLigne
	Date    string
	Pour    string // l'enfant
	PayePar string
	Sienne  int64 // part de l'autre
	Notre   int64
}

// releveVue : les lignes, le solde et sa phrase.
type releveVue struct {
	P       donnees.Partage
	Lignes  []lignePartage
	Solde   int64 // positif : l'autre nous doit
	Du      int64 // le même, sans signe
	Avant   int64 // solde repris des années d'avant (relevé d'une année)
	Annee   string
	Annees  []string
	Famille string
	Date    string
}

// Phrase : « Papa de Léa vous doit », « Vous devez à Papa de Léa ».
func (v releveVue) Phrase() string {
	switch {
	case v.Solde > 0:
		return v.P.Nom + " vous doit"
	case v.Solde < 0:
		return "Vous devez à " + v.P.Nom
	}
	return "Vous êtes quittes"
}

// PhraseReleve : la même, lue par l'autre parent (« vous » serait faux).
func (v releveVue) PhraseReleve() string {
	switch {
	case v.Solde > 0:
		return v.P.Nom + " doit à " + v.Famille
	case v.Solde < 0:
		return v.Famille + " doit à " + v.P.Nom
	}
	return "Personne ne doit rien"
}

// AvantDu : le solde d'avant, sans signe.
func (v releveVue) AvantDu() int64 { return max(v.Avant, -v.Avant) }

// lireReleve : les lignes du partage ; annee : cette année-là seulement, avec
// le solde d'avant ("" : tout).
func (m *Module) lireReleve(ctx context.Context, c *appli.Contexte, p donnees.Partage, annee string) (releveVue, error) {
	maintenant := c.Maintenant()
	v := releveVue{P: p, Annee: annee, Famille: c.Famille.Nom, Date: appli.DateLongueAn(maintenant, maintenant)}
	l, err := m.a.Q.LignesPartage(ctx, p.ID)
	if err != nil {
		return v, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return v, err
	}
	parID := appli.MembresParID(membres)
	for _, x := range l {
		an := x.Jour[:4]
		if !slices.Contains(v.Annees, an) {
			v.Annees = append(v.Annees, an)
		}
		if annee != "" && an > annee {
			continue
		}
		v.Solde += effet(x)
		if annee != "" && an < annee {
			v.Avant += effet(x)
			continue
		}
		y := lignePartage{PartageLigne: x, PayePar: p.Nom, Sienne: partDe(x)}
		y.Notre = x.Montant - y.Sienne
		if x.ParNous == 1 {
			y.PayePar = c.Famille.Nom
		}
		if mb := parID[x.MembreID.Int64]; mb != nil {
			y.Pour = mb.Nom
		} else if x.MembreID.Valid {
			y.Pour = "Ancien membre"
		}
		if j, err := time.Parse(formatJour, x.Jour); err == nil {
			y.Date = j.Format("02/01/2006")
		}
		v.Lignes = append(v.Lignes, y)
	}
	slices.Reverse(v.Annees)
	v.Du = max(v.Solde, -v.Solde)
	return v, nil
}

type vuePartages struct {
	Partages   []donnees.Partage
	V          *releveVue // celui choisi (nil : aucun partage encore)
	Plus       int        // lignes plus anciennes, dans le relevé
	Membres    []donnees.Membre
	Aujourdhui string
	Solde      string // pour « Régler »
	NomMax     int
	TitreMax   int
	// Repris d'un frais de santé (« Partager le reste ») ou d'un règlement.
	Libelle, Montant string
	Membre           int64
}

func (m *Module) pagePartages(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.a.Q.PartagesFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vuePartages{Partages: l, Membres: membres, Aujourdhui: repetition.CleJour(c.Maintenant()), NomMax: nomMax, TitreMax: titreMax}
	if len(l) > 0 {
		choisi := l[0]
		voulu, _ := strconv.ParseInt(r.URL.Query().Get("avec"), 10, 64)
		for _, p := range l {
			if p.ID == voulu {
				choisi = p
			}
		}
		rv, err := m.lireReleve(ctx, c, choisi, "")
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		// À l'écran, les plus récentes d'abord.
		slices.Reverse(rv.Lignes)
		if len(rv.Lignes) > lignesVues {
			v.Plus = len(rv.Lignes) - lignesVues
			rv.Lignes = rv.Lignes[:lignesVues]
		}
		v.V, v.Solde = &rv, budget.MontantSaisie(rv.Du)
	}
	// « Partager le reste » d'un frais de santé.
	if id, err := strconv.ParseInt(r.URL.Query().Get("frais"), 10, 64); err == nil {
		if x, err := m.a.Q.FraisParID(ctx, donnees.FraisParIDParams{ID: id, FamilleID: c.Famille.ID}); err == nil {
			retours, err := m.a.Q.RetoursFrais(ctx, x.ID)
			if err != nil {
				m.a.ErreurInterne(w, r, err)
				return
			}
			v.Libelle, v.Membre = x.Titre, x.MembreID.Int64
			if s := etat(x, retours, c.Maintenant()); s.Reste > 0 {
				v.Montant = budget.MontantSaisie(s.Reste)
			}
		}
	}
	m.a.Afficher(w, r, c, "frais/partages", "Frais partagés", mod, v)
}

// partage : celui de l'adresse ({id}).
func (m *Module) partage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Partage, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p, err := m.a.Q.PartageParID(r.Context(), donnees.PartageParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce partage n'existe plus.")
		return p, false
	}
	return p, true
}

// lirePart : une part en pour cent, de 0 à 100.
func lirePart(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%")), 10, 64)
	return n, err == nil && n >= 0 && n <= 100
}

func lirePartage(r *http.Request) (nom string, part int64, msg string) {
	nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	if n := utf8.RuneCountInString(nom); n < 1 || n > nomMax {
		return nom, 0, "Avec qui ? (40 caractères au plus)"
	}
	part, ok := lirePart(r.PostFormValue("part"))
	if !ok {
		return nom, 0, "La part va de 0 à 100 %."
	}
	return nom, part, ""
}

func (m *Module) creerPartage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	nom, part, msg := lirePartage(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var id int64
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.PartagesFamille(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		if len(l) >= partagesMax {
			msg = "10 partages au plus."
			return nil
		}
		for _, p := range l {
			if strings.EqualFold(p.Nom, nom) {
				msg = "Ce partage existe déjà."
				return nil
			}
		}
		id, err = q.CreerPartage(ctx, donnees.CreerPartageParams{FamilleID: c.Famille.ID, Nom: nom, Part: part, CreeLe: time.Now().Unix()})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusConflict, msg)
		return
	}
	m.publier(c, false)
	m.a.Rediriger(w, r, adressePartage(id))
}

// modifierPartage : le nom et la part des prochains frais (ceux déjà notés
// gardent la leur).
func (m *Module) modifierPartage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	nom, part, msg := lirePartage(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierPartage(r.Context(), donnees.ModifierPartageParams{Nom: nom, Part: part, ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.publier(c, false)
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, adressePartage(p.ID))
}

func (m *Module) supprimerPartage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerPartage(r.Context(), donnees.SupprimerPartageParams{ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.publier(c, false)
	m.a.Flash(w, "Partage supprimé")
	m.a.Rediriger(w, r, "/partages")
}

// ajouterLigne : un frais, ou un règlement (« reglement » = 1).
func (m *Module) ajouterLigne(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	x := donnees.CreerLignePartageParams{PartageID: p.ID, Jour: r.PostFormValue("jour"), Part: p.Part,
		Libelle: strings.Join(strings.Fields(r.PostFormValue("libelle")), " "),
		CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()}
	if r.PostFormValue("paye") != "autre" {
		x.ParNous = 1
	}
	if r.PostFormValue("reglement") == "1" {
		x.Reglement = 1
		if x.Libelle == "" {
			x.Libelle = "Règlement"
		}
	}
	msg := ""
	montant, err := budget.LireMontant(r.PostFormValue("montant"))
	x.Montant = montant
	n := utf8.RuneCountInString(x.Libelle)
	switch {
	case n < 1 || n > titreMax:
		msg = "Dites ce que c'est, en 80 caractères au plus."
	case err != nil:
		msg = "Montant invalide (ex. : 80 ou 79,90)."
	case !jourPasse(x.Jour, repetition.CleJour(c.Maintenant())):
		msg = "Date invalide (pas dans le futur)."
	}
	if s := r.PostFormValue("part"); s != "" && x.Reglement == 0 && msg == "" {
		if x.Part, ok = lirePart(s); !ok {
			msg = "La part va de 0 à 100 %."
		}
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	x.MembreID = m.a.MembreChoisi(r, c, sql.NullInt64{})

	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.LignesPartage(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(l) >= lignesMax {
			msg = "2000 lignes au plus : supprimez les plus anciennes."
			return nil
		}
		for _, y := range l {
			// Double envoi : la même ligne, notée il y a quelques secondes.
			// (Pas la même personne ou pas la même part : une autre ligne.)
			if y.Libelle == x.Libelle && y.Montant == x.Montant && y.Jour == x.Jour && y.ParNous == x.ParNous && y.Reglement == x.Reglement &&
				y.MembreID == x.MembreID && y.Part == x.Part && y.CreeLe >= x.CreeLe-10 {
				return nil
			}
		}
		return q.CreerLignePartage(ctx, x)
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	m.publier(c, false)
	m.a.Flash(w, x.Libelle+" : c'est noté ✓")
	m.a.Rediriger(w, r, adressePartage(p.ID))
}

func (m *Module) supprimerLigne(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("ligne"), 10, 64)
	n, err := m.a.Q.SupprimerLignePartage(r.Context(), donnees.SupprimerLignePartageParams{ID: id, PartageID: p.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n == 0 {
		m.a.Echec(w, r, http.StatusNotFound, "Cette ligne n'existe plus.")
		return
	}
	m.publier(c, false)
	m.a.Flash(w, "Ligne supprimée")
	m.a.Rediriger(w, r, adressePartage(p.ID))
}

// anneeChoisie : « ?annee=2026 » (vide ou autre chose : tout).
func anneeChoisie(r *http.Request) string {
	a := r.URL.Query().Get("annee")
	if n, err := strconv.Atoi(a); err != nil || n < 2000 || n > 2100 {
		return ""
	}
	return a
}

// releve : la page à imprimer (ou à enregistrer en PDF) pour l'autre parent.
func (m *Module) releve(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	v, err := m.lireReleve(r.Context(), c, p, anneeChoisie(r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "frais/releve", "Relevé des frais partagés", mod, v)
}

// montantCSV : « -12,50 ».
func montantCSV(n int64) string {
	if n < 0 {
		return "-" + budget.MontantSaisie(-n)
	}
	return budget.MontantSaisie(n)
}

func (m *Module) releveCSV(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.partage(w, r, c)
	if !ok {
		return
	}
	v, err := m.lireReleve(r.Context(), c, p, anneeChoisie(r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	nom := "frais-partages"
	if v.Annee != "" {
		nom += "-" + v.Annee
	}
	cw := appli.Tableur(w, nom)
	_ = cw.Write([]string{"Date", "Libellé", "Pour", "Montant", "Payé par", appli.SansFormule("Part de " + p.Nom), appli.SansFormule("Part de " + v.Famille)})
	if v.Avant != 0 {
		_ = cw.Write([]string{"", appli.SansFormule("Solde d'avant (positif : dû par " + p.Nom + ")"), "", montantCSV(v.Avant)})
	}
	for _, x := range v.Lignes {
		l := []string{x.Date, appli.SansFormule(x.Libelle), appli.SansFormule(x.Pour), montantCSV(x.Montant), appli.SansFormule(x.PayePar), montantCSV(x.Sienne), montantCSV(x.Notre)}
		if x.Reglement == 1 {
			l[1], l[5], l[6] = appli.SansFormule(x.Libelle+" (règlement)"), "", ""
		}
		_ = cw.Write(l)
	}
	_ = cw.Write([]string{"", appli.SansFormule(v.PhraseReleve()), "", montantCSV(v.Du)})
	cw.Flush()
	if err := cw.Error(); err != nil {
		m.a.Journal.Warn("frais partagés : envoi interrompu", "erreur", err)
	}
}
