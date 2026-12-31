// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"database/sql/driver"

	"modernc.org/sqlite"

	"familycocon/internal/riche"
	"familycocon/internal/texte"
)

// Fonction SQL « plier(x) » : le texte en minuscules et sans accents
// (texte.Plier). lower() de SQLite ne change que les lettres sans accent :
// « ÉCOLE » ne trouvait pas « école », ni « noel » « Noël ».
//
// « sans_signes(x) » : pareil, sans les signes de l'éditeur (riche.Simple) :
// « la **clé** rouge » se trouve avec « la clé rouge », « REF\_12 » avec « ref_12 ».
func init() {
	ajouter("plier", texte.Plier)
	ajouter("sans_signes", func(s string) string { return texte.Plier(riche.Simple(s)) })
}

func ajouter(nom string, f func(string) string) {
	err := sqlite.RegisterDeterministicScalarFunction(nom, 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch v := args[0].(type) {
		case string:
			return f(v), nil
		case []byte:
			return f(string(v)), nil
		case nil:
			return nil, nil
		default:
			return v, nil
		}
	})
	if err != nil {
		panic(err)
	}
}
