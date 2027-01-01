// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/tar"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fauxDocker : une commande « docker » qui note ses appels (fichier journal)
// et garde ce que « docker cp - » reçoit (fichier recu.tar).
const fauxDocker = `#!/bin/sh
echo "$*" >> "$ESSAI/journal"
case "$1 $2" in
"exec familycocon") printf base ;;
"cp -") cat > "$ESSAI/recu.tar" ;;
"cp "*) if [ -n "$CP_ERREUR" ]; then echo "$CP_ERREUR" >&2; exit 1; fi ;;
"compose ps") echo conteneur1 ;;
esac
`

// lancerScript lance un script du dossier scripts/ avec le faux docker.
func lancerScript(t *testing.T, essai, nom, arg, cpErreur string) (sortie string, ok bool) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(essai, "docker"), []byte(fauxDocker), 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", filepath.Join("..", "..", "scripts", nom), arg)
	c.Env = append(os.Environ(), "PATH="+essai+":"+os.Getenv("PATH"), "ESSAI="+essai, "CP_ERREUR="+cpErreur)
	b, err := c.CombinedOutput()
	var fin *exec.ExitError
	if err != nil && !errors.As(err, &fin) {
		t.Fatal(err)
	}
	return string(b), err == nil
}

// Photos pas copiées (disque plein…) : la sauvegarde le dit et finit en
// erreur. Pas encore de photo : tout va bien. Avant, silence dans les deux cas.
func TestScriptSauvegardePhotos(t *testing.T) {
	for _, x := range []struct {
		erreur string
		ok     bool
	}{
		{"", true},
		{"Error response from daemon: Could not find the file /donnees/pieces/. in container familycocon", true},
		{"write /srv/pieces/1/a.jpg: no space left on device", false},
	} {
		dossier := filepath.Join(t.TempDir(), "sauv")
		sortie, ok := lancerScript(t, t.TempDir(), "sauvegarde.sh", dossier, x.erreur)
		if ok != x.ok || strings.Contains(sortie, "NON sauvegardées") == x.ok {
			t.Errorf("%q : réussi %v, attendu %v\n%s", x.erreur, ok, x.ok, sortie)
		}
		if l, _ := filepath.Glob(filepath.Join(dossier, "familycocon-*.db")); len(l) != 1 {
			t.Errorf("%q : la base doit être gardée dans tous les cas", x.erreur)
		}
	}
}

// Serveur neuf : les photos à côté de la sauvegarde retournent dans le volume,
// au nom de l'utilisateur du conteneur, avant le démarrage.
func TestScriptRestaurationPhotos(t *testing.T) {
	essai, sauv := t.TempDir(), t.TempDir()
	base := filepath.Join(sauv, "familycocon-1.db")
	if err := errors.Join(os.MkdirAll(filepath.Join(sauv, "pieces", "1"), 0o750),
		os.WriteFile(base, []byte("base"), 0o600),
		os.WriteFile(filepath.Join(sauv, "pieces", "1", "a.jpg"), []byte("photo"), 0o640)); err != nil {
		t.Fatal(err)
	}
	if sortie, ok := lancerScript(t, essai, "restauration.sh", base, ""); !ok {
		t.Fatal(sortie)
	}
	f, err := os.Open(filepath.Join(essai, "recu.tar"))
	if err != nil {
		t.Fatal("photos pas envoyées au conteneur : ", err)
	}
	defer f.Close()
	vu := false
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 65532 || h.Gid != 65532 {
			t.Errorf("%s : propriétaire %d:%d, illisible par l'appli", h.Name, h.Uid, h.Gid)
		}
		vu = vu || h.Name == "pieces/1/a.jpg"
	}
	if !vu {
		t.Error("la photo n'est pas dans l'envoi")
	}
	j, _ := os.ReadFile(filepath.Join(essai, "journal"))
	if cp, up := strings.Index(string(j), "cp - conteneur1:/donnees/sauvegardes/"), strings.Index(string(j), "compose up -d"); cp < 0 || up < cp {
		t.Errorf("ordre des commandes :\n%s", j)
	}
}
