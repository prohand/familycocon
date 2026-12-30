// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/donnees"
)

// Corbeille : une note, une tâche, un événement, un contact ou un véhicule supprimé
// peut être remis pendant 30 jours.
//
//   - Jeter copie les lignes (l'objet et tout ce qui lui appartient : photos,
//     participants, carnet, échéances…) en JSON dans la table corbeille, puis
//     les supprime vraiment. Aucune page n'a donc à « cacher les supprimés ».
//   - Les fichiers restent sur le disque : corbeille_fichiers les cite.
//   - Remettre réinsère les lignes. L'ancien numéro (id) est repris s'il est
//     libre, sinon un nouveau est donné et les lignes liées suivent.
//   - Un lien vers autre chose (un membre, une catégorie, une opération du
//     budget) n'est remis que si c'est toujours la même : SQLite redonne le
//     numéro d'une ligne supprimée, on vérifie donc aussi sa date de création.
//
// Qui voit quoi : une note privée, seulement son auteur ; le reste, les
// parents (seuls à pouvoir supprimer ce qui est partagé).

const (
	// JoursCorbeille : durée de conservation.
	JoursCorbeille = 30
	// corbeilleMax : éléments gardés par membre ; au-delà, ses plus anciens partent.
	corbeilleMax = 300
)

// GenreCorbeille : un genre d'objet qui passe par la corbeille.
type GenreCorbeille struct {
	Cle, Emoji, Nom string // « notes », « 📝 », « Note »
	Module          string // module prévenu (temps réel)
	Table           string // table de l'objet
	Parties         []PartieCorbeille
	Citations       []CitationCorbeille
	Max             int                    // objets de ce genre par famille
	Voir            func(c *Contexte) bool // module ouvert à ce membre ?
	URL             func(id int64) string  // page de l'objet remis
	// Douce : l'objet reste dans sa table, seulement caché (colonne active à
	// 0) : une tâche, dont l'historique « Qui a fait quoi » a besoin. Rien
	// n'est copié ; Parties et Citations ne servent pas.
	Douce bool
	// Efface : objet « doux » parti de la corbeille pour de bon.
	Efface func(ctx context.Context, q *donnees.Queries, famille, id int64) error
	// Recaler : la famille a changé de fuseau horaire depuis la suppression
	// (facultatif ; pas pour un genre « doux », resté dans sa table).
	Recaler func(ctx context.Context, q *donnees.Queries, famille, id int64, avant, apres *time.Location) error
	// Remis : dernière retouche après la remise (facultatif).
	Remis func(ctx context.Context, q *donnees.Queries, famille, id int64) error
	// Renumerote : des lignes ont pu changer de numéro à la remise (table →
	// ancien numéro → nouveau) : pour un genre dont le texte en cite (les
	// photos d'une note). Appelé avant Remis (facultatif).
	Renumerote func(ctx context.Context, q *donnees.Queries, famille, id int64, nouveaux map[string]map[int64]int64) error
}

// PartieCorbeille : une table dont des lignes appartiennent à l'objet.
// Colonne désigne une ligne de la table De (l'objet, ou une partie déjà
// décrite). Module : pour les tables communes (colonne « module »).
type PartieCorbeille struct{ Table, Colonne, De, Module string }

// CitationCorbeille : une autre fiche qui cite l'objet (« garage » d'un
// véhicule) : le lien, vidé à la suppression, est refait à la remise.
type CitationCorbeille struct{ Table, Colonne string }

// Jete : ce qu'on met à la corbeille.
type Jete struct {
	Genre   string
	ID      int64
	Titre   string
	PriveDe int64 // seul ce membre le verra (0 : les parents)
}

// AjouterCorbeille : le module déclare un genre d'objet.
func (a *App) AjouterCorbeille(g GenreCorbeille) { a.corbeille[g.Cle] = g }

// Ce qui est écrit dans corbeille.contenu.
type contenuCorbeille struct {
	// Fuseau de la famille à la suppression (vide : élément d'avant la revue
	// du 25/12/2026, remis tel quel).
	Fuseau    string          `json:"fuseau,omitempty"`
	Tables    []lignesTable   `json:"tables"`
	Citations []lienCorbeille `json:"citations,omitempty"`
}

type lignesTable struct {
	Table  string       `json:"table"`
	Lignes []ligneTable `json:"lignes"`
}

type ligneTable struct {
	Valeurs map[string]any `json:"v"`
	// Temoins : pour chaque lien vers une autre table, la date de création
	// de la ligne citée (voir temoin).
	Temoins map[string]string `json:"t,omitempty"`
}

type lienCorbeille struct {
	Table   string `json:"table"`
	Colonne string `json:"colonne"`
	ID      int64  `json:"id"`
	Temoin  string `json:"temoin"`
}

// colonneTable : une colonne, et la table qu'elle cite s'il y en a une.
type colonneTable struct {
	obligatoire bool
	cite        string
}

// tables : lecture des colonnes d'une table, une seule fois par opération.
type tables struct {
	bd  donnees.DBTX
	vus map[string]map[string]colonneTable
}

func nouvellesTables(bd donnees.DBTX) *tables {
	return &tables{bd: bd, vus: map[string]map[string]colonneTable{}}
}

func (t *tables) colonnes(ctx context.Context, table string) (map[string]colonneTable, error) {
	if x, ok := t.vus[table]; ok {
		return x, nil
	}
	out := map[string]colonneTable{}
	l, err := lireLignes(ctx, t.bd, `SELECT name, "notnull" AS obligatoire FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		out[texteDe(x["name"])] = colonneTable{obligatoire: entier(x["obligatoire"]) == 1}
	}
	if l, err = lireLignes(ctx, t.bd, `SELECT "from" AS col, "table" AS cite FROM pragma_foreign_key_list(?)`, table); err != nil {
		return nil, err
	}
	for _, x := range l {
		c := out[texteDe(x["col"])]
		c.cite = texteDe(x["cite"])
		out[texteDe(x["col"])] = c
	}
	t.vus[table] = out
	return out, nil
}

// temoin : la date de création de cette ligne (« oui » si la table n'en a
// pas) ; vide si la ligne n'existe pas.
func (t *tables) temoin(ctx context.Context, table string, id int64) (string, error) {
	cols, err := t.colonnes(ctx, table)
	if err != nil {
		return "", err
	}
	quoi := "'oui'"
	if _, ok := cols["cree_le"]; ok {
		quoi = "CAST(cree_le AS TEXT)"
	}
	var s string
	err = t.bd.QueryRowContext(ctx, `SELECT `+quoi+` FROM "`+table+`" WHERE id = ?`, id).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return s, err
}

// lireLignes : des lignes entières, colonne par colonne.
func lireLignes(ctx context.Context, bd donnees.DBTX, requete string, args ...any) ([]map[string]any, error) {
	rows, err := bd.QueryContext(ctx, requete, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	noms, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		vals, refs := make([]any, len(noms)), make([]any, len(noms))
		for i := range vals {
			refs[i] = &vals[i]
		}
		if err := rows.Scan(refs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(noms))
		for i, n := range noms {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			m[n] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// entier : un nombre lu en base (int64) ou dans le JSON (json.Number).
func entier(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case json.Number:
		n, _ := x.Int64()
		return n
	}
	return 0
}

func texteDe(v any) string { s, _ := v.(string); return s }

// condition : quelles lignes de cette partie appartiennent à la ligne id.
func (p PartieCorbeille) condition(cols map[string]colonneTable, famille, id int64) (string, []any) {
	w, args := `"`+p.Colonne+`" = ?`, []any{id}
	if p.Module != "" {
		w, args = w+` AND module = ?`, append(args, p.Module)
	}
	if _, ok := cols["famille_id"]; ok {
		w, args = w+` AND famille_id = ?`, append(args, famille)
	}
	return w, args
}

// Jeter met l'objet à la corbeille et le supprime, avec ce qui lui
// appartient, dans la transaction de q. Le module a déjà vérifié les droits.
// sql.ErrNoRows : quelqu'un vient de le supprimer (voir EchecJeter).
func (a *App) Jeter(ctx context.Context, q *donnees.Queries, c *Contexte, j Jete) error {
	g, ok := a.corbeille[j.Genre]
	if !ok {
		return fmt.Errorf("corbeille : genre inconnu %q", j.Genre)
	}
	bd, famille := q.Brut(), c.Famille.ID
	if g.Douce {
		return a.jeterDouce(ctx, q, c, g, j) // garde son numéro
	}
	if err := DetacherActivite(ctx, q, famille, g.Module, fmt.Sprintf("/%s/%d", g.Module, j.ID)); err != nil {
		return err
	}
	t := nouvellesTables(bd)
	objet, err := lireLignes(ctx, bd, `SELECT * FROM "`+g.Table+`" WHERE id = ? AND famille_id = ?`, j.ID, famille)
	if err != nil {
		return err
	}
	if len(objet) == 0 {
		return sql.ErrNoRows
	}

	// 1. Lire l'objet et ses parties.
	contenu := contenuCorbeille{Fuseau: c.Famille.Fuseau}
	pris := map[string]bool{g.Table: true} // tables dont les lignes partent aussi
	ids := map[string][]int64{g.Table: {j.ID}}
	lots := [][]map[string]any{objet}
	noms := []string{g.Table}
	for _, p := range g.Parties {
		cols, err := t.colonnes(ctx, p.Table)
		if err != nil {
			return err
		}
		var lot []map[string]any
		for _, id := range ids[p.De] {
			w, args := p.condition(cols, famille, id)
			l, err := lireLignes(ctx, bd, `SELECT * FROM "`+p.Table+`" WHERE `+w, args...)
			if err != nil {
				return err
			}
			lot = append(lot, l...)
		}
		for _, x := range lot {
			if id := entier(x["id"]); id != 0 {
				ids[p.Table] = append(ids[p.Table], id)
			}
		}
		pris[p.Table] = true
		lots, noms = append(lots, lot), append(noms, p.Table)
	}
	type fichier struct {
		nom    string
		taille int64
	}
	var fichiers []fichier
	for i, lot := range lots {
		cols, err := t.colonnes(ctx, noms[i])
		if err != nil {
			return err
		}
		lt := lignesTable{Table: noms[i]}
		for _, x := range lot {
			l := ligneTable{Valeurs: x, Temoins: map[string]string{}}
			for col, def := range cols {
				if def.cite == "" || col == "famille_id" || pris[def.cite] || entier(x[col]) == 0 {
					continue
				}
				if l.Temoins[col], err = t.temoin(ctx, def.cite, entier(x[col])); err != nil {
					return err
				}
			}
			if f := texteDe(x["fichier"]); f != "" {
				fichiers = append(fichiers, fichier{f, entier(x["taille"])})
			}
			lt.Lignes = append(lt.Lignes, l)
		}
		contenu.Tables = append(contenu.Tables, lt)
	}
	for _, ci := range g.Citations {
		l, err := lireLignes(ctx, bd, `SELECT id FROM "`+ci.Table+`" WHERE "`+ci.Colonne+`" = ? AND famille_id = ?`, j.ID, famille)
		if err != nil {
			return err
		}
		for _, x := range l {
			lien := lienCorbeille{Table: ci.Table, Colonne: ci.Colonne, ID: entier(x["id"])}
			if lien.Temoin, err = t.temoin(ctx, ci.Table, lien.ID); err != nil {
				return err
			}
			contenu.Citations = append(contenu.Citations, lien)
		}
	}

	// 2. L'écrire dans la corbeille.
	b, err := json.Marshal(contenu)
	if err != nil {
		return err
	}
	moi := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	cb, err := q.AjouterCorbeille(ctx, donnees.AjouterCorbeilleParams{FamilleID: famille, Genre: g.Cle, Titre: raccourci(j.Titre, 100),
		PriveDe: j.PriveDe, SupprimePar: moi, SupprimeLe: time.Now().Unix(), Contenu: string(b)})
	if err != nil {
		return err
	}
	for _, f := range fichiers {
		if err := q.AjouterFichierCorbeille(ctx, donnees.AjouterFichierCorbeilleParams{CorbeilleID: cb, FamilleID: famille, Fichier: f.nom, Taille: f.taille}); err != nil {
			return err
		}
	}

	// 3. Supprimer, les parties d'abord (dans l'ordre inverse).
	for i := len(g.Parties) - 1; i >= 0; i-- {
		p := g.Parties[i]
		cols, err := t.colonnes(ctx, p.Table)
		if err != nil {
			return err
		}
		for _, id := range ids[p.De] {
			w, args := p.condition(cols, famille, id)
			if _, err := bd.ExecContext(ctx, `DELETE FROM "`+p.Table+`" WHERE `+w, args...); err != nil {
				return err
			}
		}
	}
	if _, err := bd.ExecContext(ctx, `DELETE FROM "`+g.Table+`" WHERE id = ? AND famille_id = ?`, j.ID, famille); err != nil {
		return err
	}
	return a.viderEnTrop(ctx, q, famille, moi)
}

// EchecJeter répond quand Jeter a échoué : l'objet vient d'être supprimé par
// quelqu'un d'autre (ou un double toucher), ou une vraie erreur.
func (a *App) EchecJeter(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		a.Echec(w, r, http.StatusNotFound, "Déjà supprimé.")
		return
	}
	a.ErreurInterne(w, r, err)
}

// jeterDouce : l'objet reste dans sa table, caché ; la corbeille ne garde
// que son numéro.
func (a *App) jeterDouce(ctx context.Context, q *donnees.Queries, c *Contexte, g GenreCorbeille, j Jete) error {
	res, err := q.Brut().ExecContext(ctx, `UPDATE "`+g.Table+`" SET active = 0 WHERE id = ? AND famille_id = ? AND active = 1`, j.ID, c.Famille.ID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return sql.ErrNoRows
	}
	moi := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	if _, err := q.AjouterCorbeille(ctx, donnees.AjouterCorbeilleParams{FamilleID: c.Famille.ID, Genre: g.Cle, Titre: raccourci(j.Titre, 100),
		PriveDe: j.PriveDe, SupprimePar: moi, SupprimeLe: time.Now().Unix(), Contenu: "{}", ObjetID: j.ID}); err != nil {
		return err
	}
	return a.viderEnTrop(ctx, q, c.Famille.ID, moi)
}

// viderEnTrop : au-delà de corbeilleMax, les plus anciens de ce membre partent.
func (a *App) viderEnTrop(ctx context.Context, q *donnees.Queries, famille int64, membre sql.NullInt64) error {
	trop, err := q.CorbeilleEnTrop(ctx, donnees.CorbeilleEnTropParams{FamilleID: famille, Membre: membre, Garder: corbeilleMax})
	if err != nil {
		return err
	}
	for _, x := range trop {
		if err := a.viderUn(ctx, q, x.FamilleID, x.ID); err != nil {
			return err
		}
	}
	return nil
}

// raccourci : n caractères au plus, sur une ligne.
func raccourci(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
	}
	return s
}

// errCorbeillePleine : la famille a déjà le maximum d'objets de ce genre.
var errCorbeillePleine = errors.New("corbeille : maximum atteint")

// errCorbeilleParti : l'élément vient d'être remis ou effacé.
var errCorbeilleParti = errors.New("corbeille : élément parti")

// remettre réinsère ce que la corbeille a gardé ; renvoie le numéro de
// l'objet remis (l'ancien, s'il était libre).
func (a *App) remettre(ctx context.Context, q *donnees.Queries, k donnees.Corbeille) (int64, error) {
	g, ok := a.corbeille[k.Genre]
	if !ok {
		return 0, fmt.Errorf("corbeille : genre inconnu %q", k.Genre)
	}
	// Relu dans la transaction : un autre « Remettre » (deux touchers, deux
	// parents) a pu passer juste avant, l'objet reviendrait en double.
	if _, err := q.CorbeilleParID(ctx, donnees.CorbeilleParIDParams{ID: k.ID, FamilleID: k.FamilleID, SupprimeLe: k.SupprimeLe}); errors.Is(err, sql.ErrNoRows) {
		return 0, errCorbeilleParti
	} else if err != nil {
		return 0, err
	}
	if g.Douce {
		return a.remettreDouce(ctx, q, g, k)
	}
	var contenu contenuCorbeille
	dec := json.NewDecoder(bytes.NewReader([]byte(k.Contenu)))
	dec.UseNumber()
	if err := dec.Decode(&contenu); err != nil {
		return 0, err
	}
	bd := q.Brut()
	t := nouvellesTables(bd)
	var n int
	if err := bd.QueryRowContext(ctx, `SELECT count(*) FROM "`+g.Table+`" WHERE famille_id = ?`, k.FamilleID).Scan(&n); err != nil {
		return 0, err
	} else if n >= g.Max {
		return 0, errCorbeillePleine
	}

	nouveaux := map[string]map[int64]int64{} // table → ancien numéro → nouveau
	partie := 0
	for i, lt := range contenu.Tables {
		// Les tables sont écrites dans l'ordre du genre : l'objet, puis ses
		// parties. Une version plus récente peut en avoir ajouté.
		col, de := "", ""
		if i > 0 {
			for partie < len(g.Parties) && g.Parties[partie].Table != lt.Table {
				partie++
			}
			if partie == len(g.Parties) {
				return 0, fmt.Errorf("corbeille : table inattendue %q", lt.Table)
			}
			col, de = g.Parties[partie].Colonne, g.Parties[partie].De
			partie++
		} else if lt.Table != g.Table || len(lt.Lignes) != 1 {
			return 0, errors.New("corbeille : objet illisible")
		}
		for _, l := range lt.Lignes {
			if col != "" {
				id, ok := nouveaux[de][entier(l.Valeurs[col])]
				if !ok {
					continue
				}
				l.Valeurs[col] = id
			}
			ancien := entier(l.Valeurs["id"])
			id, ok, err := t.inserer(ctx, lt.Table, col, k.FamilleID, l)
			if err != nil {
				return 0, err
			}
			if ok && ancien != 0 {
				if nouveaux[lt.Table] == nil {
					nouveaux[lt.Table] = map[int64]int64{}
				}
				nouveaux[lt.Table][ancien] = id
			}
		}
	}
	var id int64
	for _, x := range nouveaux[g.Table] {
		id = x
	}
	if id == 0 {
		return 0, errors.New("corbeille : objet non remis")
	}

	// Les fiches qui le citaient, si elles n'ont pas choisi autre chose.
	for _, ci := range contenu.Citations {
		connue := false
		for _, x := range g.Citations {
			connue = connue || (x.Table == ci.Table && x.Colonne == ci.Colonne)
		}
		if !connue {
			continue
		}
		if s, err := t.temoin(ctx, ci.Table, ci.ID); err != nil {
			return 0, err
		} else if s == "" || s != ci.Temoin {
			continue
		}
		if _, err := bd.ExecContext(ctx, `UPDATE "`+ci.Table+`" SET "`+ci.Colonne+`" = ? WHERE id = ? AND famille_id = ? AND "`+ci.Colonne+`" IS NULL`,
			id, ci.ID, k.FamilleID); err != nil {
			return 0, err
		}
	}
	if g.Recaler != nil && contenu.Fuseau != "" {
		f, err := q.FamilleParID(ctx, k.FamilleID)
		if err != nil {
			return 0, err
		}
		if f.Fuseau != contenu.Fuseau {
			avant, err := time.LoadLocation(contenu.Fuseau)
			if err != nil {
				return 0, err
			}
			apres, err := time.LoadLocation(f.Fuseau)
			if err != nil {
				return 0, err
			}
			if err := g.Recaler(ctx, q, k.FamilleID, id, avant, apres); err != nil {
				return 0, err
			}
		}
	}
	if g.Renumerote != nil {
		if err := g.Renumerote(ctx, q, k.FamilleID, id, nouveaux); err != nil {
			return 0, err
		}
	}
	if g.Remis != nil {
		if err := g.Remis(ctx, q, k.FamilleID, id); err != nil {
			return 0, err
		}
	}
	return id, q.SupprimerCorbeille(ctx, donnees.SupprimerCorbeilleParams{ID: k.ID, FamilleID: k.FamilleID})
}

// remettreDouce : l'objet caché redevient visible.
func (a *App) remettreDouce(ctx context.Context, q *donnees.Queries, g GenreCorbeille, k donnees.Corbeille) (int64, error) {
	bd := q.Brut()
	var n int
	if err := bd.QueryRowContext(ctx, `SELECT count(*) FROM "`+g.Table+`" WHERE famille_id = ? AND active = 1`, k.FamilleID).Scan(&n); err != nil {
		return 0, err
	} else if n >= g.Max {
		return 0, errCorbeillePleine
	}
	res, err := bd.ExecContext(ctx, `UPDATE "`+g.Table+`" SET active = 1 WHERE id = ? AND famille_id = ? AND active = 0`, k.ObjetID, k.FamilleID)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, errors.New("corbeille : objet non remis")
	}
	if g.Remis != nil {
		if err := g.Remis(ctx, q, k.FamilleID, k.ObjetID); err != nil {
			return 0, err
		}
	}
	return k.ObjetID, q.SupprimerCorbeille(ctx, donnees.SupprimerCorbeilleParams{ID: k.ID, FamilleID: k.FamilleID})
}

// inserer remet une ligne. ok = faux : elle cite obligatoirement quelque
// chose qui n'existe plus (un participant…), elle est laissée de côté.
// deja : la colonne du lien vers l'objet, déjà à jour.
func (t *tables) inserer(ctx context.Context, table, deja string, famille int64, l ligneTable) (int64, bool, error) {
	cols, err := t.colonnes(ctx, table)
	if err != nil {
		return 0, false, err
	}
	var noms, trous []string
	var vals []any
	for col, v := range l.Valeurs {
		def, ok := cols[col]
		if !ok {
			continue // colonne disparue depuis
		}
		if n, ok := v.(json.Number); ok {
			if e, err := n.Int64(); err == nil {
				v = e
			} else if v, err = n.Float64(); err != nil {
				return 0, false, err
			}
		}
		switch {
		case col == "famille_id":
			v = famille
		case col == "id":
			var pris int
			if err := t.bd.QueryRowContext(ctx, `SELECT count(*) FROM "`+table+`" WHERE id = ?`, v).Scan(&pris); err != nil {
				return 0, false, err
			}
			if pris > 0 {
				continue // SQLite donnera un nouveau numéro
			}
		case def.cite != "" && col != deja && entier(v) != 0:
			s, err := t.temoin(ctx, def.cite, entier(v))
			if err != nil {
				return 0, false, err
			}
			if s == "" || s != l.Temoins[col] {
				if def.obligatoire {
					return 0, false, nil
				}
				v = nil
			}
		}
		noms, trous, vals = append(noms, `"`+col+`"`), append(trous, "?"), append(vals, v)
	}
	res, err := t.bd.ExecContext(ctx, `INSERT INTO "`+table+`" (`+strings.Join(noms, ", ")+`) VALUES (`+strings.Join(trous, ", ")+`)`, vals...)
	if err != nil {
		return 0, false, err
	}
	id, err := res.LastInsertId()
	return id, true, err
}

// viderUn supprime pour de bon : la ligne, puis (transaction réussie) ses fichiers.
func (a *App) viderUn(ctx context.Context, q *donnees.Queries, famille, id int64) error {
	fichiers, err := q.FichiersCorbeille(ctx, id)
	if err != nil {
		return err
	}
	if o, err := q.ObjetCorbeille(ctx, donnees.ObjetCorbeilleParams{ID: id, FamilleID: famille}); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	} else if g := a.corbeille[o.Genre]; o.ObjetID != 0 && g.Efface != nil {
		if err := g.Efface(ctx, q, famille, o.ObjetID); err != nil {
			return err
		}
	}
	if err := q.SupprimerCorbeille(ctx, donnees.SupprimerCorbeilleParams{ID: id, FamilleID: famille}); err != nil {
		return err
	}
	if len(fichiers) > 0 {
		a.ApresTransaction(q, func() {
			for _, f := range fichiers {
				chemin := filepath.Join(a.DossierPieces(), strconv.FormatInt(f.FamilleID, 10), filepath.Base(f.Fichier))
				if err := os.Remove(chemin); err != nil && !errors.Is(err, os.ErrNotExist) {
					a.Journal.Warn("corbeille : fichier non effacé", "fichier", f.Fichier, "erreur", err)
				}
			}
		})
	}
	return nil
}

// ViderCorbeillePerimee : ce qui a plus de 30 jours part pour de bon
// (ménage de chaque heure).
func (a *App) ViderCorbeillePerimee(ctx context.Context, maintenant time.Time) {
	l, err := a.Q.CorbeillePerimee(ctx, limiteCorbeille(maintenant))
	if err == nil && len(l) > 0 {
		err = a.Transaction(ctx, func(q *donnees.Queries) error {
			for _, x := range l {
				if err := a.viderUn(ctx, q, x.FamilleID, x.ID); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err != nil && ctx.Err() == nil {
		a.Journal.Error("ménage de la corbeille", "erreur", err)
	} else if len(l) > 0 {
		a.Journal.Info("corbeille : éléments de plus de 30 jours effacés", "nombre", len(l))
	}
}

func limiteCorbeille(t time.Time) int64 { return t.Unix() - JoursCorbeille*24*3600 }

func (a *App) routesCorbeille() {
	a.Route("GET /corbeille", "", Membre, a.pageCorbeille)
	a.Route("POST /corbeille/{id}/remettre", "", Membre, a.corbeilleRemettre)
	a.Route("POST /corbeille/{id}/effacer", "", Membre, a.corbeilleEffacer)
	// Notes privées jetées par un membre qui quitte la famille : personne
	// d'autre ne peut les voir.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		l, err := q.CorbeillePriveeMembre(ctx, donnees.CorbeillePriveeMembreParams{FamilleID: famille, PriveDe: membre})
		if err != nil {
			return err
		}
		for _, x := range l {
			if err := a.viderUn(ctx, q, x.FamilleID, x.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// LigneCorbeille : un élément de la page.
type LigneCorbeille struct {
	ID, Le          int64
	Emoji, Nom      string
	Titre           string
	Quand           string
	Auteur          *donnees.Membre
	Privee, Bientot bool
	Reste           string // « encore 12 jours »
	Fichiers        int64
}

func (a *App) pageCorbeille(w http.ResponseWriter, r *http.Request, c *Contexte) {
	ctx := r.Context()
	parent := int64(0)
	if c.EstParent() {
		parent = 1
	}
	maintenant := c.Maintenant()
	l, err := a.Q.ListerCorbeille(ctx, donnees.ListerCorbeilleParams{FamilleID: c.Famille.ID, Depuis: limiteCorbeille(maintenant), Membre: c.Membre.ID, Parent: parent})
	if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	membres, err := a.Membres(ctx, c)
	if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	parID := MembresParID(membres)
	var v []LigneCorbeille
	for _, x := range l {
		g, ok := a.corbeille[x.Genre]
		if !ok || !g.Voir(c) {
			continue
		}
		// Arrondi au-dessus : « encore 30 jours » juste après la suppression.
		jours := (x.SupprimeLe - limiteCorbeille(maintenant) + 24*3600 - 1) / (24 * 3600)
		ligne := LigneCorbeille{ID: x.ID, Le: x.SupprimeLe, Emoji: g.Emoji, Nom: g.Nom, Titre: x.Titre, Privee: x.PriveDe != 0,
			Quand: DateLongueAn(c.Heure(x.SupprimeLe), maintenant), Reste: "encore " + Pluriel(jours, "jour", "jours"), Bientot: jours <= 3, Fichiers: x.Fichiers}
		if jours <= 1 {
			ligne.Reste = "dernier jour"
		}
		if x.SupprimePar.Valid {
			ligne.Auteur = parID[x.SupprimePar.Int64]
		}
		v = append(v, ligne)
	}
	a.Afficher(w, r, c, "corbeille", "Corbeille", "", v)
}

// jeteVu : l'élément de l'adresse, si ce membre a le droit de le voir.
func (a *App) jeteVu(r *http.Request, c *Contexte) (donnees.Corbeille, GenreCorbeille, bool) {
	id, err1 := strconv.ParseInt(r.PathValue("id"), 10, 64)
	le, err2 := strconv.ParseInt(r.PostFormValue("le"), 10, 64)
	if err1 != nil || err2 != nil {
		return donnees.Corbeille{}, GenreCorbeille{}, false
	}
	k, err := a.Q.CorbeilleParID(r.Context(), donnees.CorbeilleParIDParams{ID: id, FamilleID: c.Famille.ID, SupprimeLe: le})
	if err != nil {
		return donnees.Corbeille{}, GenreCorbeille{}, false
	}
	g, ok := a.corbeille[k.Genre]
	permis := k.PriveDe == c.Membre.ID || (k.PriveDe == 0 && c.EstParent())
	return k, g, ok && permis && g.Voir(c)
}

func (a *App) corbeilleRemettre(w http.ResponseWriter, r *http.Request, c *Contexte) {
	k, g, ok := a.jeteVu(r, c)
	if !ok {
		a.Echec(w, r, http.StatusNotFound, "Cet élément n'est plus dans la corbeille.")
		return
	}
	ctx := r.Context()
	var id int64
	err := a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		id, err = a.remettre(ctx, q, k)
		return err
	})
	if errors.Is(err, errCorbeillePleine) {
		a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Il y en a déjà %d : supprimez-en un d'abord.", g.Max))
		return
	} else if errors.Is(err, errCorbeilleParti) {
		a.Echec(w, r, http.StatusNotFound, "Cet élément n'est plus dans la corbeille.")
		return
	} else if err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Publier(c, g.Module, "")
	a.Flash(w, "« "+k.Titre+" » est de retour ✓")
	a.Rediriger(w, r, g.URL(id))
}

func (a *App) corbeilleEffacer(w http.ResponseWriter, r *http.Request, c *Contexte) {
	k, _, ok := a.jeteVu(r, c)
	if !ok {
		a.Echec(w, r, http.StatusNotFound, "Cet élément n'est plus dans la corbeille.")
		return
	}
	ctx := r.Context()
	if err := a.Transaction(ctx, func(q *donnees.Queries) error { return a.viderUn(ctx, q, k.FamilleID, k.ID) }); err != nil {
		a.ErreurInterne(w, r, err)
		return
	}
	a.Flash(w, "« "+k.Titre+" » effacé pour de bon")
	a.Rediriger(w, r, "/corbeille")
}
