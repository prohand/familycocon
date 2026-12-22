// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"encoding/csv"
	"net/http"
	"strings"
)

// Tableur : prépare l'envoi d'un fichier CSV ouvert tel quel par Excel et
// LibreOffice en français : séparateur « ; », UTF-8 avec BOM (sinon Excel lit
// mal les accents), fins de ligne Windows. nom : sans « .csv » ni accents.
// Le module écrit ses lignes, puis appelle Flush.
func Tableur(w http.ResponseWriter, nom string) *csv.Writer {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+nom+`.csv"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\uFEFF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.UseCRLF = true
	return cw
}

// SansFormule : un texte qui commence par = + - @ (ou une tabulation) serait
// pris pour une formule par le tableur : une apostrophe devant le garde
// comme texte (« injection CSV »).
func SansFormule(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
