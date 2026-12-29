// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestRevueRestaurerAvecWal(t *testing.T) {
	ctx := context.Background()
	// Une base dont le serveur a été coupé net : les dernières écritures
	// sont encore dans familycocon.db-wal.
	d1 := t.TempDir()
	db, err := Ouvrir(filepath.Join(d1, NomFichier))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := Migrer(ctx, db, d1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO familles (nom, modules, cree_le) VALUES ('Nid', '', 1)`); err != nil {
		t.Fatal(err)
	}
	coupee := filepath.Join(t.TempDir(), NomFichier+".avant-restauration-20261229-080000")
	for _, s := range []string{"", "-wal"} {
		b, err := os.ReadFile(filepath.Join(d1, NomFichier+s))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(coupee+s, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// « familycocon -restaurer » sur cette base (retour en arrière).
	d2 := t.TempDir()
	if _, err := Restaurer(ctx, coupee, d2); err != nil {
		t.Fatal(err)
	}
	r, err := sql.Open("sqlite", filepath.Join(d2, NomFichier))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var n int
	if err := r.QueryRow(`SELECT count(*) FROM familles`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("base restaurée : %d famille, 1 attendue (écritures du -wal perdues sans erreur)", n)
	}
}
