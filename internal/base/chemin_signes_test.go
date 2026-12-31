// SPDX-License-Identifier: GPL-3.0-or-later

package base

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Une copie téléchargée s'appelle « copie%20du%20soir.db » ou « copie#2.db » :
// SQLite lisait ces signes comme ceux d'une adresse, et la restauration
// échouait (« unable to open database file »).
func TestRestaurerNomAvecSignes(t *testing.T) {
	ctx := context.Background()
	for _, nom := range []string{"copie%20du%20soir.db", "copie#2.db", "copie 100%.db", "copie?.db"} {
		dossier := t.TempDir()
		db, err := Ouvrir(filepath.Join(dossier, NomFichier))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Migrer(ctx, db, dossier); err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(dossier, nom)
		_, err = CopierVers(ctx, db, source)
		db.Close()
		if err != nil {
			t.Fatal(err)
		}
		neuf := t.TempDir()
		if _, err := Restaurer(ctx, source, neuf); err != nil {
			t.Errorf("%s : %v", nom, err)
			continue
		}
		if _, err := os.Stat(filepath.Join(neuf, NomFichier)); err != nil {
			t.Errorf("%s : base absente", nom)
		}
	}
}

// Le même « % » dans le dossier des données : la base est bien dans ce dossier.
func TestOuvrirDossierAvecPourcent(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "donnees%20famille", NomFichier)
	db, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(chemin); err != nil {
		t.Error("base créée ailleurs que dans le dossier demandé")
	}
}
