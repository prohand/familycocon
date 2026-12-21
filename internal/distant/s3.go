// SPDX-License-Identifier: GPL-3.0-or-later

// Paquet distant : copie des sauvegardes hors de la maison, chiffrées, dans
// un stockage compatible S3. Bibliothèque standard seule : la signature
// AWS (SigV4) est écrite ici plutôt que d'ajouter le SDK AWS (plusieurs Mo
// de binaire pour une seule requête PUT).
package distant

import (
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"familycocon/internal/config"
)

// Extension des fichiers envoyés : base SQLite, compressée puis chiffrée.
const Extension = ".db.gz.fcsav"

// Envoyer compresse et chiffre la sauvegarde de la base (cheminBase), puis
// la dépose dans le compartiment. Le fichier provisoire est écrit dans
// dossier puis effacé. Renvoie le nom du fichier déposé.
func Envoyer(ctx context.Context, s *config.S3, cle []byte, cheminBase, dossier string, client *http.Client) (string, error) {
	tmp, empreinte, taille, err := preparer(cheminBase, dossier, cle)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	f, err := os.Open(tmp) // #nosec G304 -- fichier écrit juste avant
	if err != nil {
		return "", err
	}
	defer f.Close()
	nom := "familycocon-" + time.Now().UTC().Format("2006-01-02-1504") + Extension
	u, err := adresseObjet(s, strings.TrimPrefix(s.Prefixe+nom, "/"))
	if err != nil {
		return "", err
	}
	ctx, fin := context.WithTimeout(ctx, 30*time.Minute)
	defer fin()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u.String(), f)
	if err != nil {
		return "", err
	}
	req.ContentLength = taille
	req.Header.Set("Content-Type", "application/octet-stream")
	signer(req, s, empreinte, time.Now())
	if client == nil {
		// Redirections refusées : un envoi (PUT) redirigé devient une simple
		// lecture (GET). Une page de connexion devant le service S3 passait
		// pour une sauvegarde réussie, sans rien de stocké.
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	rep, err := client.Do(req)
	if err != nil {
		return "", errors.New("service S3 injoignable")
	}
	defer rep.Body.Close()
	extrait, _ := io.ReadAll(io.LimitReader(rep.Body, 2048))
	if rep.StatusCode != http.StatusOK {
		if l := ligneCourte(extrait); l != "" {
			return "", fmt.Errorf("S3 a répondu %d : %s", rep.StatusCode, l)
		}
		return "", fmt.Errorf("S3 a répondu %d", rep.StatusCode)
	}
	return nom, nil
}

// ErrLectureInterdite : la clé d'accès a le droit d'écrire, pas de relire
// (réglage prudent et courant : l'essai de relecture est alors impossible).
var ErrLectureInterdite = errors.New("lecture interdite par le service S3")

// Relire télécharge une sauvegarde déposée (nom rendu par Envoyer) et la
// déchiffre dans sortie. Le fichier provisoire est écrit dans dossier puis
// effacé. tailleMax : octets lus au plus.
func Relire(ctx context.Context, s *config.S3, cle []byte, nom, sortie, dossier string, tailleMax int64) error {
	u, err := adresseObjet(s, strings.TrimPrefix(s.Prefixe+nom, "/"))
	if err != nil {
		return err
	}
	ctx, fin := context.WithTimeout(ctx, 30*time.Minute)
	defer fin()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	vide := sha256.Sum256(nil)
	signer(req, s, hex.EncodeToString(vide[:]), time.Now())
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	rep, err := client.Do(req)
	if err != nil {
		return errors.New("service S3 injoignable")
	}
	defer rep.Body.Close()
	switch rep.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		return ErrLectureInterdite
	default:
		return fmt.Errorf("S3 a répondu %d", rep.StatusCode)
	}
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dossier, "envoi-*.tmp") // même nom que les envois : effacé au démarrage s'il reste
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, io.LimitReader(rep.Body, tailleMax))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return errors.New("lecture coupée")
	}
	return Dechiffrer(tmp.Name(), sortie, cle)
}

// preparer : base → gzip → chiffrement → fichier provisoire, avec
// l'empreinte SHA-256 de ce qui sera envoyé (demandée par la signature).
func preparer(cheminBase, dossier string, cle []byte) (chemin, empreinte string, taille int64, err error) {
	src, err := os.Open(cheminBase) // #nosec G304 -- sauvegarde écrite par le serveur
	if err != nil {
		return "", "", 0, err
	}
	defer src.Close()
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return "", "", 0, err
	}
	dst, err := os.CreateTemp(dossier, "envoi-*.tmp")
	if err != nil {
		return "", "", 0, err
	}
	echec := func(e error) (string, string, int64, error) {
		_ = dst.Close()
		_ = os.Remove(dst.Name())
		return "", "", 0, e
	}
	h := sha256.New()
	chiffre, err := NouvelEcrivain(io.MultiWriter(dst, h), cle)
	if err != nil {
		return echec(err)
	}
	gz, _ := gzip.NewWriterLevel(chiffre, gzip.BestSpeed) // la base se compresse bien, même vite
	if _, err := io.Copy(gz, src); err != nil {
		return echec(err)
	}
	if err := gz.Close(); err != nil {
		return echec(err)
	}
	if err := chiffre.Close(); err != nil {
		return echec(err)
	}
	info, err := dst.Stat()
	if err != nil {
		return echec(err)
	}
	if err := dst.Close(); err != nil {
		return echec(err)
	}
	return dst.Name(), hex.EncodeToString(h.Sum(nil)), info.Size(), nil
}

// Dechiffrer : le contraire de preparer, pour restaurer. Écrit la base dans
// sortie (qui ne doit pas exister).
func Dechiffrer(entree, sortie string, cle []byte) error {
	src, err := os.Open(entree) // #nosec G304 -- fichier donné par l'administrateur
	if err != nil {
		return err
	}
	defer src.Close()
	clair, err := NouveauLecteur(src, cle)
	if err != nil {
		return err
	}
	gz, err := gzip.NewReader(clair)
	if err != nil {
		if errors.Is(err, ErrFichier) {
			return err
		}
		return ErrFichier
	}
	dst, err := os.OpenFile(sortie, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, gz); err != nil {
		_ = dst.Close()
		_ = os.Remove(sortie)
		return err
	}
	return dst.Close()
}

// adresseObjet : https://adresse/seau/cle ou https://seau.adresse/cle.
func adresseObjet(s *config.S3, cle string) (*url.URL, error) {
	u, err := url.Parse(s.Adresse)
	if err != nil {
		return nil, err
	}
	if s.StyleHote {
		u.Host = s.Seau + "." + u.Host
		u.Path = "/" + cle
	} else {
		u.Path = "/" + s.Seau + "/" + cle
	}
	return u, nil
}

// signer : signature AWS Signature Version 4 (en-têtes host,
// x-amz-content-sha256 et x-amz-date, plus ceux déjà posés en x-amz-*).
// Référence : docs.aws.amazon.com, « Authenticating Requests (AWS Signature
// Version 4) ». Le secret ne quitte jamais le serveur : seule une
// empreinte HMAC est envoyée.
func signer(req *http.Request, s *config.S3, empreinte string, t time.Time) {
	t = t.UTC()
	date, quand := t.Format("20060102"), t.Format("20060102T150405Z")
	req.Header.Set("x-amz-date", quand)
	req.Header.Set("x-amz-content-sha256", empreinte)
	entetes := map[string]string{"host": req.URL.Host}
	for k, v := range req.Header {
		k = strings.ToLower(k)
		if strings.HasPrefix(k, "x-amz-") || k == "range" || k == "content-md5" {
			entetes[k] = strings.TrimSpace(strings.Join(v, ","))
		}
	}
	noms := make([]string, 0, len(entetes))
	for k := range entetes {
		noms = append(noms, k)
	}
	sort.Strings(noms)
	var canon strings.Builder
	for _, k := range noms {
		canon.WriteString(k + ":" + entetes[k] + "\n")
	}
	signes := strings.Join(noms, ";")
	requete := strings.Join([]string{req.Method, encoderChemin(req.URL.Path), req.URL.Query().Encode(), canon.String(), signes, empreinte}, "\n")
	portee := date + "/" + s.Region + "/s3/aws4_request"
	aSigner := "AWS4-HMAC-SHA256\n" + quand + "\n" + portee + "\n" + hexSHA256(requete)
	k := hmacSHA256([]byte("AWS4"+s.Secret), date)
	for _, x := range []string{s.Region, "s3", "aws4_request"} {
		k = hmacSHA256(k, x)
	}
	signature := hex.EncodeToString(hmacSHA256(k, aSigner))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.CleAcces+"/"+portee+", SignedHeaders="+signes+", Signature="+signature)
}

func hmacSHA256(cle []byte, s string) []byte {
	h := hmac.New(sha256.New, cle)
	h.Write([]byte(s))
	return h.Sum(nil)
}

func hexSHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// encoderChemin : chaque octet hors A-Z a-z 0-9 - _ . ~ et / en %XX (règle
// de SigV4 pour S3).
func encoderChemin(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ligneCourte : le code d'erreur S3 (« AccessDenied ») ou la première ligne
// de la réponse, nettoyée et bornée à 120 caractères.
// Repris de mirador-stack, internal/server/sauvegarde/destinations.go.
func ligneCourte(b []byte) string {
	s := strings.ToValidUTF8(string(b), "")
	if i := strings.Index(s, "<Code>"); i >= 0 {
		if j := strings.Index(s[i:], "</Code>"); j > 0 {
			s = s[i+len("<Code>") : i+j]
		}
	}
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "…"
	}
	return strings.TrimSpace(s)
}
