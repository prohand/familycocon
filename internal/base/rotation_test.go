// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Horloge du serveur un moment en avance (pile de la carte mère, machine sans
// horloge) : les sauvegardes datées de plus tard ne font pas effacer celle
// qui vient d'être faite, annoncée « faite » aux parents.
func TestRotationGardeLaNouvelleSauvegarde(t *testing.T) {
	ctx := context.Background()
	dossier := t.TempDir()
	db, err := Ouvrir(filepath.Join(dossier, NomFichier))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := Migrer(ctx, db, dossier); err != nil {
		t.Fatal(err)
	}
	sauv := filepath.Join(dossier, "sauvegardes")
	if err := os.MkdirAll(sauv, 0o700); err != nil {
		t.Fatal(err)
	}
	for j := 1; j <= 2; j++ {
		nom := "auto-" + time.Now().AddDate(1, 0, j).Format("20060102") + "-033000.db"
		if err := os.WriteFile(filepath.Join(sauv, nom), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	chemin, err := SauvegardeAuto(ctx, db, sauv, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(chemin); err != nil {
		t.Errorf("la sauvegarde qui vient d'être faite est déjà effacée : %v", err)
	}
	if l, _ := filepath.Glob(filepath.Join(sauv, "auto-*.db")); len(l) != 2 {
		t.Errorf("%d sauvegardes gardées, 2 attendues : %v", len(l), l)
	}
}
