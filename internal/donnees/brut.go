// SPDX-License-Identifier: GPL-3.0-or-later

package donnees

// Brut : la connexion (ou la transaction) derrière ces requêtes, pour la
// corbeille (internal/appli/corbeille.go) : elle copie et remet des lignes
// entières de tables différentes, ce que sqlc ne sait pas écrire. Partout
// ailleurs : une requête dans requetes/*.sql.
func (q *Queries) Brut() DBTX { return q.db }
