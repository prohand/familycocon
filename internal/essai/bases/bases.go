// SPDX-License-Identifier: GPL-3.0-or-later

// Package bases : une base neuve pour chaque test. À part d'essai, pour que
// les tests de l'intérieur d'appli s'en servent aussi (essai importe appli).
// N'est importé que par des tests : rien n'entre dans le binaire.
package bases

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"familycocon/internal/base"
)

// neuve : le contenu d'une base vide, à jour. Les migrations ne sont
// jouées qu'une fois par paquet de tests (une demi-seconde à plusieurs
// secondes à chaque fois avec -race) ; elles ont leurs propres tests dans
// internal/base.
var neuve = sync.OnceValues(func() ([]byte, error) {
	dossier, err := os.MkdirTemp("", "familycocon-essai-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dossier)
	chemin := filepath.Join(dossier, base.NomFichier)
	db, err := base.Ouvrir(chemin)
	if err != nil {
		return nil, err
	}
	_, err = base.Migrer(context.Background(), db, dossier)
	// Fermer vide le journal (-wal) dans le fichier : lui seul est à copier.
	if err = errors.Join(err, db.Close()); err != nil {
		return nil, err
	}
	return os.ReadFile(chemin)
})

// Nouvelle : une base vide, à jour, propre à ce test, dans ce dossier.
func Nouvelle(t *testing.T, dossier string) *sql.DB {
	t.Helper()
	contenu, err := neuve()
	if err != nil {
		t.Fatal(err)
	}
	chemin := filepath.Join(dossier, base.NomFichier)
	if err := os.WriteFile(chemin, contenu, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := base.Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
