// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Import d'un relevé bancaire CSV, en deux temps :
//  1. le fichier est lu et montré : chaque opération avec la catégorie
//     devinée, cochée sauf si elle semble déjà notée ;
//  2. le parent corrige, décoche, puis enregistre.
//
// Le fichier n'est gardé nulle part : l'aperçu porte les opérations dans
// ses champs, revérifiées à l'enregistrement.

type vueImport struct {
	Compte     string
	Ops        []ligneReleve
	Ignorees   int
	Deja       int
	Categories []Categorie
	Erreur     string
}

func (m *Module) pageImport(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.a.Afficher(w, r, c, "budget/import", "Importer un relevé", mod, vueImport{Compte: nomCompte(m.compteDe(w, r, c))})
}

// fichierImport : le champ « fichier » du formulaire (corps limité à 1 Mio
// par le serveur, un an de relevé en fait moins de 200 Ko).
func fichierImport(r *http.Request) (io.ReadCloser, error) {
	if r.MultipartForm != nil {
		f, _, err := r.FormFile("fichier")
		return f, err
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		p, err := mr.NextPart()
		if err != nil {
			return nil, err
		}
		if p.FormName() == "fichier" {
			return p, nil
		}
		_ = p.Close()
	}
}

// lireImport : étape 1, aperçu du relevé.
func (m *Module) lireImport(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	compte := m.compteDe(w, r, c) // par l'adresse (?compte=), le fichier vient ensuite
	v := vueImport{Compte: nomCompte(compte), Categories: Categories}
	f, err := fichierImport(r)
	if err != nil {
		var trop *http.MaxBytesError
		if errors.As(err, &trop) {
			v.Erreur = "Fichier trop gros (1 Mo au plus) : exportez une période plus courte."
		} else {
			v.Erreur = "Choisissez le fichier CSV du relevé."
		}
		m.a.Afficher(w, r, c, "budget/import", "Importer un relevé", mod, v)
		return
	}
	ops, ignorees, msg := lireReleve(f)
	_ = f.Close()
	if msg != "" {
		v.Erreur = msg
		m.a.Afficher(w, r, c, "budget/import", "Importer un relevé", mod, v)
		return
	}
	// Catégorie : celle du même libellé la dernière fois, sinon devinée.
	connus := map[string]string{}
	if l, err := m.a.Q.LibellesRecents(ctx, donnees.LibellesRecentsParams{FamilleID: c.Famille.ID, PersoDe: compte}); err == nil {
		for _, x := range l {
			connus[x.Libelle] = x.Categorie
		}
	}
	deja, err := m.dejaNotees(r, c, compte, ops)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for i := range ops {
		o := &ops[i]
		if cat, ok := CategorieFormulaire(connus[o.Libelle]); ok && cat.Sens == o.Sens {
			o.Categorie = cat.Cle
		} else if d := DevinerCategorie(o.Libelle, o.Sens); d != "" {
			o.Categorie = d
		} else {
			o.Categorie = map[string]string{"depense": "autre", "revenu": "autre-revenu"}[o.Sens]
		}
		o.Deja = deja(o.Jour, o.Sens, o.Montant)
		if o.Deja {
			v.Deja++
		}
	}
	v.Ops, v.Ignorees = ops, ignorees
	m.a.Afficher(w, r, c, "budget/import", "Importer un relevé", mod, v)
}

// dejaNotees : une fonction qui dit si une opération (jour, sens, montant)
// est déjà dans le budget. Chaque opération existante ne répond « oui »
// qu'une fois : deux cafés identiques le même jour, un seul noté → le
// second est proposé.
func (m *Module) dejaNotees(r *http.Request, c *appli.Contexte, compte int64, ops []ligneReleve) (func(jour, sens string, montant int64) bool, error) {
	du, au := ops[0].Jour, ops[0].Jour
	for _, o := range ops {
		du, au = min(du, o.Jour), max(au, o.Jour)
	}
	l, err := m.a.Q.OperationsPourDoublons(r.Context(), donnees.OperationsPourDoublonsParams{FamilleID: c.Famille.ID, PersoDe: compte,
		Jour: du, Jour_2: au})
	if err != nil {
		return nil, err
	}
	cle := func(jour, sens string, montant int64) string {
		return jour + "|" + sens + "|" + strconv.FormatInt(montant, 10)
	}
	reste := map[string]int{}
	for _, x := range l {
		reste[cle(x.Jour, x.Sens, x.Montant)]++
	}
	return func(jour, sens string, montant int64) bool {
		k := cle(jour, sens, montant)
		if reste[k] > 0 {
			reste[k]--
			return true
		}
		return false
	}, nil
}

// enregistrerImport : étape 2, les opérations cochées.
func (m *Module) enregistrerImport(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, "Aperçu abîmé : renvoyez le fichier.")
		return
	}
	compte := m.compteDe(w, r, c)
	f := r.PostForm
	jours, sens, montants, libelles, cats := f["jour"], f["sens"], f["montant"], f["libelle"], f["categorie"]
	n := len(jours)
	if n == 0 || n > releveMax || len(sens) != n || len(montants) != n || len(libelles) != n || len(cats) != n {
		m.a.Echec(w, r, http.StatusBadRequest, "Aperçu abîmé : renvoyez le fichier.")
		return
	}
	gardees := map[int]bool{}
	for _, g := range f["garder"] {
		if i, err := strconv.Atoi(g); err == nil && i >= 0 && i < n {
			gardees[i] = true
		}
	}
	var ops []ligneReleve
	for i := range n {
		if !gardees[i] {
			continue
		}
		jour, ok := dateReleve(jours[i])
		montant, err := strconv.ParseInt(montants[i], 10, 64)
		if !ok || jours[i] != jour || err != nil || montant <= 0 || montant > 1_000_000_000 ||
			(sens[i] != "depense" && sens[i] != "revenu") {
			m.a.Echec(w, r, http.StatusBadRequest, "Aperçu abîmé : renvoyez le fichier.")
			return
		}
		cat, ok := CategorieFormulaire(cats[i])
		if !ok || cat.Sens != sens[i] {
			cat, _ = CategorieParCle(map[string]string{"depense": "autre", "revenu": "autre-revenu"}[sens[i]])
		}
		ops = append(ops, ligneReleve{Jour: jour, Sens: sens[i], Montant: montant, Libelle: libelleReleve(libelles[i]), Categorie: cat.Cle})
	}
	if len(ops) == 0 {
		m.a.Flash(w, "Aucune opération cochée : rien d'importé")
		m.a.Rediriger(w, r, "/budget?compte="+nomCompte(compte))
		return
	}
	auteur := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	maintenant := time.Now().Unix()
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		for _, o := range ops {
			if _, err := q.CreerOperation(ctx, donnees.CreerOperationParams{FamilleID: c.Famille.ID, PersoDe: compte, Sens: o.Sens,
				Montant: o.Montant, Categorie: o.Categorie, Libelle: o.Libelle, Jour: o.Jour, CreePar: auteur, CreeLe: maintenant}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Journal.Info("relevé importé", "membre", c.Membre.ID, "operations", len(ops))
	m.a.Publier(c, mod, "")
	m.a.Flash(w, fmt.Sprintf("%s ✓", appli.Pluriel(len(ops), "opération importée", "opérations importées")))
	m.a.Rediriger(w, r, "/budget?compte="+nomCompte(compte)+"&mois="+ops[0].Jour[:7])
}
