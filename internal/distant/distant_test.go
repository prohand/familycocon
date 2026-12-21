// SPDX-License-Identifier: GPL-3.0-or-later

package distant

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"familycocon/internal/config"
)

// Exemple de la documentation AWS (« GET Object », signature d'en-tête) :
// la signature attendue y est publiée.
func TestSignatureExempleAWS(t *testing.T) {
	s := &config.S3{Region: "us-east-1", CleAcces: "AKIAIOSFODNN7EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	req, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	req.Header.Set("Range", "bytes=0-9")
	vide := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	signer(req, s, vide, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	attendu := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, " +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != attendu {
		t.Fatalf("signature :\n%s\nattendu :\n%s", got, attendu)
	}
}

func TestChiffrement(t *testing.T) {
	cle := make([]byte, 32)
	rand.Read(cle)
	for _, taille := range []int{0, 10, tailleSegment, tailleSegment + 1, 3*tailleSegment + 7} {
		clair := make([]byte, taille)
		rand.Read(clair)
		var b bytes.Buffer
		e, _ := NouvelEcrivain(&b, cle)
		e.Write(clair)
		e.Close()
		chiffre := b.Bytes()
		l, err := NouveauLecteur(bytes.NewReader(chiffre), cle)
		if err != nil {
			t.Fatal(err)
		}
		relu, err := io.ReadAll(l)
		if err != nil || !bytes.Equal(relu, clair) {
			t.Fatalf("taille %d : aller-retour raté (%v)", taille, err)
		}
		// Fichier coupé ou modifié : refusé.
		if taille > tailleSegment {
			coupe := chiffre[:len(chiffre)-20]
			l, _ := NouveauLecteur(bytes.NewReader(coupe), cle)
			if _, err := io.ReadAll(l); !errors.Is(err, ErrFichier) {
				t.Fatalf("fichier coupé accepté : %v", err)
			}
		}
		modifie := bytes.Clone(chiffre)
		modifie[len(modifie)-1] ^= 1
		l, _ = NouveauLecteur(bytes.NewReader(modifie), cle)
		if _, err := io.ReadAll(l); !errors.Is(err, ErrFichier) {
			t.Fatalf("fichier modifié accepté : %v", err)
		}
	}
	// Mauvaise clé.
	var b bytes.Buffer
	e, _ := NouvelEcrivain(&b, cle)
	e.Write([]byte("secret de famille"))
	e.Close()
	autre := make([]byte, 32)
	l, _ := NouveauLecteur(&b, autre)
	if _, err := io.ReadAll(l); !errors.Is(err, ErrFichier) {
		t.Fatal("mauvaise clé acceptée")
	}
}

// Envoi vers un faux service S3, puis restauration du fichier reçu.
func TestEnvoyerPuisDechiffrer(t *testing.T) {
	dossier := t.TempDir()
	base := filepath.Join(dossier, "base.db")
	contenu := bytes.Repeat([]byte("SQLite format 3\x00 famille Martin "), 5000)
	os.WriteFile(base, contenu, 0o600)
	cle := make([]byte, 32)
	rand.Read(cle)

	var recu []byte
	var chemin, auth, empreinte string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chemin, auth, empreinte = r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("x-amz-content-sha256")
		recu, _ = io.ReadAll(r.Body)
	}))
	defer srv.Close()
	s := &config.S3{Adresse: srv.URL, Region: "fr-par", Seau: "cocon", Prefixe: "maison/", CleAcces: "AK", Secret: "SECRET-NE-PAS-ENVOYER"}
	nom, err := Envoyer(t.Context(), s, cle, base, filepath.Join(dossier, "tmp"), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(chemin, "/cocon/maison/familycocon-") || !strings.HasSuffix(chemin, Extension) || !strings.HasSuffix(chemin, nom) {
		t.Fatalf("chemin : %s", chemin)
	}
	h := sha256.Sum256(recu)
	if empreinte != hex.EncodeToString(h[:]) || !strings.Contains(auth, "Credential=AK/") || strings.Contains(auth, "SECRET") {
		t.Fatalf("en-têtes : %s / %s", auth, empreinte)
	}
	if bytes.Contains(recu, []byte("famille Martin")) || len(recu) > len(contenu)/5 {
		t.Fatalf("envoi en clair ou non compressé : %d octets", len(recu))
	}
	if l, _ := os.ReadDir(filepath.Join(dossier, "tmp")); len(l) != 0 {
		t.Fatal("fichier provisoire resté")
	}
	f := filepath.Join(dossier, "recu"+Extension)
	os.WriteFile(f, recu, 0o600)
	sortie := filepath.Join(dossier, "restauree.db")
	if err := Dechiffrer(f, sortie, cle); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sortie); !bytes.Equal(b, contenu) {
		t.Fatal("base restaurée différente")
	}
	if err := Dechiffrer(f, sortie, cle); err == nil {
		t.Fatal("un fichier existant ne doit pas être écrasé")
	}

	// Refus du service : le code S3 est rapporté, sans la réponse entière.
	refus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte("<?xml version=\"1.0\"?>\n<Error><Code>AccessDenied</Code><Message>long</Message></Error>"))
	}))
	defer refus.Close()
	s.Adresse = refus.URL
	if _, err := Envoyer(t.Context(), s, cle, base, filepath.Join(dossier, "tmp"), refus.Client()); err == nil ||
		err.Error() != "S3 a répondu 403 : AccessDenied" {
		t.Fatalf("erreur : %v", err)
	}
}

// Relire : aller-retour avec un faux service ; mauvaise clé et lecture
// interdite sont reconnues ; rien ne reste sur le disque.
func TestRelire(t *testing.T) {
	dossier := t.TempDir()
	base := filepath.Join(dossier, "base.db")
	contenu := bytes.Repeat([]byte("SQLite format 3\x00 famille Martin "), 5000)
	os.WriteFile(base, contenu, 0o600)
	cle := make([]byte, 32)
	rand.Read(cle)
	objets := map[string][]byte{}
	interdit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut:
			objets[r.URL.Path], _ = io.ReadAll(r.Body)
		case interdit:
			w.WriteHeader(http.StatusForbidden)
		case objets[r.URL.Path] == nil:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Write(objets[r.URL.Path])
		}
	}))
	defer srv.Close()
	s := &config.S3{Adresse: srv.URL, Region: "fr-par", Seau: "cocon", Prefixe: "maison/", CleAcces: "AK", Secret: "essai"}
	tmp := filepath.Join(dossier, "tmp")
	nom, err := Envoyer(t.Context(), s, cle, base, tmp, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	sortie := filepath.Join(dossier, "relue.db")
	if err := Relire(t.Context(), s, cle, nom, sortie, tmp, 1<<20); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sortie); !bytes.Equal(b, contenu) {
		t.Fatal("copie relue différente")
	}
	if err := Relire(t.Context(), s, make([]byte, 32), nom, filepath.Join(dossier, "b"), tmp, 1<<20); !errors.Is(err, ErrFichier) {
		t.Errorf("mauvaise clé : %v", err)
	}
	if err := Relire(t.Context(), s, cle, nom, filepath.Join(dossier, "c"), tmp, 100); err == nil {
		t.Error("fichier coupé accepté")
	}
	if err := Relire(t.Context(), s, cle, "absent", filepath.Join(dossier, "d"), tmp, 1<<20); err == nil {
		t.Error("fichier absent accepté")
	}
	interdit = true
	if err := Relire(t.Context(), s, cle, nom, filepath.Join(dossier, "e"), tmp, 1<<20); !errors.Is(err, ErrLectureInterdite) {
		t.Errorf("lecture interdite : %v", err)
	}
	if l, _ := os.ReadDir(tmp); len(l) != 0 {
		t.Error("fichier provisoire resté")
	}
}
