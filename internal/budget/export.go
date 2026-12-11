// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Export CSV des opérations : le mois affiché (GET /budget/csv) ou la
// recherche (GET /budget/chercher/csv), avec les mêmes filtres et les mêmes
// droits que la page (parents ; le budget perso n'est que le sien).
// Format ouvert tel quel par Excel et LibreOffice en français : séparateur
// « ; », virgule décimale, dates JJ/MM/AAAA, UTF-8 avec BOM (sinon Excel
// lit mal les accents).

// maxExport : lignes écrites au plus (les plus récentes) ; au-delà, une
// dernière ligne le dit.
const maxExport = 10000

// exportMois : GET /budget/csv?compte=&mois=&cat= : les opérations
// enregistrées du mois (pas celles à venir), filtrées comme la page.
func (m *Module) exportMois(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	compte := m.compteDe(w, r, c)
	premier, dernier := mois(lireMois(r, c))
	cat := ""
	if x, ok := CategorieParCle(r.URL.Query().Get("cat")); ok {
		cat = x.Cle
	}
	// Comme la page : les opérations qui reviennent sont d'abord écrites.
	if err := GenererSiBesoin(r.Context(), m.a, c.Famille.ID, c.Maintenant()); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	nom := "budget-" + nomCompte(compte) + "-" + premier.Format("2006-01")
	m.exporter(w, r, c, compte, repetition.CleJour(premier), repetition.CleJour(dernier), cat, "", nom)
}

// exportRecherche : GET /budget/chercher/csv : la recherche de la page
// Chercher (texte, catégorie, période), sans la limite des 300 lignes.
func (m *Module) exportRecherche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	compte := m.compteDe(w, r, c)
	q := r.URL.Query()
	motif := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(motif) > 60 {
		motif = string([]rune(motif)[:60])
	}
	cat := ""
	if x, ok := CategorieParCle(q.Get("cat")); ok {
		cat = x.Cle
	}
	du, au, _ := periodeRecherche(q.Get("periode"), c.Maintenant())
	nom := "budget-" + nomCompte(compte) + "-recherche-" + c.Maintenant().Format("2006-01-02")
	m.exporter(w, r, c, compte, du, au, cat, motif, nom)
}

// exporter : écrit le fichier CSV des opérations trouvées.
func (m *Module) exporter(w http.ResponseWriter, r *http.Request, c *appli.Contexte, compte int64, du, au, cat, motif, nom string) {
	ctx := r.Context()
	// Une ligne de plus que le maximum : pour savoir s'il en manque.
	ops, err := m.a.Q.ExporterOperations(ctx, donnees.ExporterOperationsParams{FamilleID: c.Famille.ID, Compte: compte,
		Du: du, Au: au, Categorie: cat, Motif: motif, Limite: maxExport + 1})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	noms := map[int64]string{}
	for _, mb := range membres {
		noms[mb.ID] = mb.Nom
	}
	coupe := len(ops) > maxExport
	if coupe {
		ops = ops[:maxExport]
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+nom+`.csv"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\uFEFF")) // BOM : Excel reconnaît l'UTF-8
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.UseCRLF = true // fin de ligne Windows, attendue par Excel
	_ = cw.Write([]string{"Date", "Libellé", "Catégorie", "Montant", "Qui", "Compte"})
	nomCpt := "Commun"
	if compte > 0 {
		nomCpt = "Perso"
	}
	// La requête donne les plus récentes d'abord : le fichier va dans
	// l'ordre des dates (du plus ancien au plus récent).
	for i := len(ops) - 1; i >= 0; i-- {
		_ = cw.Write(ligneCSV(ops[i], noms, nomCpt))
	}
	if coupe {
		_ = cw.Write([]string{"", fmt.Sprintf("Export limité aux %d opérations les plus récentes", maxExport)})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		m.a.Journal.Warn("budget : export CSV interrompu", "erreur", err)
	}
}

// ligneCSV : une opération : date, libellé, catégorie, montant (négatif
// pour une dépense, « -12,50 »), qui, compte.
func ligneCSV(o donnees.Operation, noms map[int64]string, compte string) []string {
	date := o.Jour
	if d, err := time.Parse("2006-01-02", o.Jour); err == nil {
		date = d.Format("02/01/2006")
	}
	cat, ok := CategorieParCle(o.Categorie)
	if !ok {
		cat, _ = CategorieParCle("autre")
	}
	montant := MontantSaisie(o.Montant)
	if o.Sens == "depense" {
		montant = "-" + montant
	}
	qui := ""
	if o.MembreID.Valid {
		qui = noms[o.MembreID.Int64]
	}
	return []string{date, sansFormule(o.Libelle), cat.Nom, montant, sansFormule(qui), compte}
}

// sansFormule : un texte qui commence par = + - @ (ou une tabulation) serait
// pris pour une formule par le tableur : une apostrophe devant le garde
// comme texte (« injection CSV »).
func sansFormule(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
