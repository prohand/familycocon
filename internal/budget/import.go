// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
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
	Coupees    int // opérations au-delà de releveMax, pas montrées
	Max        int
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
	// Trop d'opérations : les plus récentes seulement, et on le dit.
	if len(ops) > releveMax {
		v.Coupees, v.Max = len(ops)-releveMax, releveMax
		ops = ops[:releveMax]
	}
	// Catégorie : celle du même libellé la dernière fois, sinon devinée.
	connus := map[string]string{}
	if l, err := m.a.Q.LibellesRecents(ctx, donnees.LibellesRecentsParams{FamilleID: c.Famille.ID, PersoDe: compte}); err == nil {
		for _, x := range l {
			connus[x.Libelle] = x.Categorie
		}
	}
	existantes, err := comptesOperations(ctx, m.a.Q, c, compte, ops)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	deja := dejaNotees(existantes)
	for i := range ops {
		o := &ops[i]
		if cat, ok := CategorieFormulaire(connus[o.Libelle]); ok && cat.Sens == o.Sens {
			o.Categorie = cat.Cle
		} else if d := DevinerCategorie(o.Libelle, o.Sens); d != "" {
			o.Categorie = d
		} else {
			o.Categorie = map[string]string{"depense": "autre", "revenu": "autre-revenu"}[o.Sens]
		}
		o.Avant = existantes[cleOperation(o.Jour, o.Sens, o.Montant)]
		o.Deja = deja(o.Jour, o.Sens, o.Montant)
		if o.Deja {
			v.Deja++
		}
	}
	v.Ops, v.Ignorees = ops, ignorees
	m.a.Afficher(w, r, c, "budget/import", "Importer un relevé", mod, v)
}

// cleOperation : « 2026-11-22|depense|1250 ».
func cleOperation(jour, sens string, montant int64) string {
	return jour + "|" + sens + "|" + strconv.FormatInt(montant, 10)
}

// comptesOperations : le nombre d'opérations déjà notées pour chaque
// (jour, sens, montant) de la période des opérations du relevé.
func comptesOperations(ctx context.Context, q *donnees.Queries, c *appli.Contexte, compte int64, ops []ligneReleve) (map[string]int, error) {
	du, au := ops[0].Jour, ops[0].Jour
	for _, o := range ops {
		du, au = min(du, o.Jour), max(au, o.Jour)
	}
	l, err := q.OperationsPourDoublons(ctx, donnees.OperationsPourDoublonsParams{FamilleID: c.Famille.ID, PersoDe: compte,
		Jour: du, Jour_2: au})
	if err != nil {
		return nil, err
	}
	n := map[string]int{}
	for _, x := range l {
		n[cleOperation(x.Jour, x.Sens, x.Montant)]++
	}
	return n, nil
}

// dejaNotees : une fonction qui dit si une opération (jour, sens, montant)
// est déjà dans le budget. Chaque opération existante ne répond « oui »
// qu'une fois : deux cafés identiques le même jour, un seul noté → le
// second est proposé.
func dejaNotees(existantes map[string]int) func(jour, sens string, montant int64) bool {
	reste := maps.Clone(existantes)
	return func(jour, sens string, montant int64) bool {
		k := cleOperation(jour, sens, montant)
		if reste[k] > 0 {
			reste[k]--
			return true
		}
		return false
	}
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
	jours, sens, montants, libelles, cats, avant := f["jour"], f["sens"], f["montant"], f["libelle"], f["categorie"], f["avant"]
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
		o := ligneReleve{Jour: jour, Sens: sens[i], Montant: montant, Libelle: libelleReleve(libelles[i]), Categorie: cat.Cle}
		if len(avant) == n {
			o.Avant, _ = strconv.Atoi(avant[i])
		}
		ops = append(ops, o)
	}
	if len(ops) == 0 {
		m.a.Flash(w, "Aucune opération cochée : rien d'importé")
		m.a.Rediriger(w, r, "/budget?compte="+nomCompte(compte))
		return
	}
	auteur := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	maintenant := time.Now().Unix()
	// Double envoi (retour arrière puis « Enregistrer » encore, double
	// toucher) : les opérations notées depuis l'aperçu (plus qu'« Avant »)
	// sont celles du premier envoi ; autant de lignes identiques sont
	// sautées. Une ligne « déjà notée ? » cochée exprès reste importée.
	sautees := 0
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		existantes, err := comptesOperations(ctx, q, c, compte, ops)
		if err != nil {
			return err
		}
		ajoutees := map[string]int{}
		for _, o := range ops {
			k := cleOperation(o.Jour, o.Sens, o.Montant)
			if _, vu := ajoutees[k]; !vu {
				ajoutees[k] = max(0, existantes[k]-o.Avant)
			}
			if ajoutees[k] > 0 {
				ajoutees[k]--
				sautees++
				continue
			}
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
	m.a.Journal.Info("relevé importé", "membre", c.Membre.ID, "operations", len(ops)-sautees)
	m.a.Publier(c, mod, "")
	switch {
	case sautees == len(ops):
		m.a.Flash(w, "Ces opérations sont déjà importées : rien de nouveau")
	case sautees > 0:
		m.a.Flash(w, fmt.Sprintf("%s ✓ (%s juste avant)", appli.Pluriel(len(ops)-sautees, "opération importée", "opérations importées"),
			appli.Pluriel(sautees, "déjà importée", "déjà importées")))
	default:
		m.a.Flash(w, fmt.Sprintf("%s ✓", appli.Pluriel(len(ops), "opération importée", "opérations importées")))
	}
	m.a.Rediriger(w, r, "/budget?compte="+nomCompte(compte)+"&mois="+ops[0].Jour[:7])
}
