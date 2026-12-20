// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"context"
	"database/sql"
	"time"

	"familycocon/internal/donnees"
)

// depart : un enfant quitte la famille (dans la transaction du départ). Ses
// missions cochées ne restent pas « à valider », ses demandes de récompense
// sont refusées (les étoiles réservées sont rendues) et ses missions sont
// retirées. Pour un parent qui part, ces requêtes ne touchent rien.
func depart(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
	if err := q.RetirerCochesEnfant(ctx, donnees.RetirerCochesEnfantParams{FamilleID: famille, EnfantID: membre}); err != nil {
		return err
	}
	if err := q.RefuserEchangesEnfant(ctx, donnees.RefuserEchangesEnfantParams{
		DecideLe: sql.NullInt64{Int64: time.Now().Unix(), Valid: true}, EnfantID: membre, FamilleID: famille}); err != nil {
		return err
	}
	// Plus de versement automatique d'argent de poche (la tirelire reste,
	// dans l'export).
	if err := q.SupprimerReglePoche(ctx, donnees.SupprimerReglePocheParams{EnfantID: membre, FamilleID: famille}); err != nil {
		return err
	}
	return q.RetirerMissionsEnfant(ctx, donnees.RetirerMissionsEnfantParams{FamilleID: famille, EnfantID: membre})
}
