// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

// Requêtes gardées prêtes : bons résultats à plusieurs en même temps, même
// quand il y en a plus que de places, et après une requête interrompue.
func TestPreparees(t *testing.T) {
	db, err := Ouvrir(filepath.Join(t.TempDir(), NomFichier))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, ctx := Garder(db), t.Context()
	if _, err := p.ExecContext(ctx, "CREATE TABLE t (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		if _, err := p.ExecContext(ctx, "INSERT INTO t VALUES (?)", i); err != nil {
			t.Fatal(err)
		}
	}
	var attente sync.WaitGroup
	for g := range 8 {
		attente.Go(func() {
			for i := range preparesMax / 2 {
				plus := (i*7 + g*37) % (2 * preparesMax)
				var n int
				if err := p.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) + %d FROM t WHERE n < ?", plus), 5).Scan(&n); err != nil || n != 5+plus {
					t.Errorf("%d au lieu de %d : %v", n, 5+plus, err)
				}
				lignes, err := p.QueryContext(ctx, "SELECT n FROM t ORDER BY n")
				if err != nil {
					t.Error(err)
					return
				}
				lus := 0
				for lignes.Next() {
					lus++
				}
				if err := errors.Join(lignes.Err(), lignes.Close()); err != nil || lus != 10 {
					t.Errorf("%d lignes : %v", lus, err)
				}
			}
		})
	}
	attente.Wait()
	if len(p.gardees) > preparesMax {
		t.Errorf("%d requêtes gardées", len(p.gardees))
	}
	for r, x := range p.gardees {
		if x.encours != 0 {
			t.Errorf("jamais rendue : %s", r)
		}
	}

	// Requête fausse : la même erreur que sans le cache, rien de gardé.
	var n int
	if err := p.QueryRowContext(ctx, "SELECT x FROM absente").Scan(&n); err == nil || p.gardees["SELECT x FROM absente"] != nil {
		t.Errorf("requête fausse : %v", err)
	}
	if err := p.QueryRowContext(ctx, "SELECT n FROM t WHERE n = ?", 99).Scan(&n); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("aucune ligne : %v", err)
	}
	// Page abandonnée au milieu : la requête suivante marche.
	court, arret := context.WithCancel(ctx)
	arret()
	if err := p.QueryRowContext(court, "SELECT count(*) FROM t").Scan(&n); err == nil {
		t.Error("requête abandonnée faite quand même")
	}
	if err := p.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&n); err != nil || n != 10 {
		t.Errorf("après une page abandonnée : %d %v", n, err)
	}
	// Colonne ajoutée : la requête gardée la voit.
	var d sql.NullString
	if _, err := db.Exec("ALTER TABLE t ADD COLUMN d TEXT DEFAULT 'x'"); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRowContext(ctx, "SELECT max(d) FROM t").Scan(&d); err != nil || d.String != "x" {
		t.Errorf("colonne ajoutée : %q %v", d.String, err)
	}
}
