// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// Formulaire de création : les noms des champs comptent dans la limite
// (des champs vides au nom de plusieurs Mo restaient en mémoire), et le
// nombre de champs est borné.
func TestLireCreationBornes(t *testing.T) {
	lire := func(champs [][2]string) error {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for _, c := range champs {
			_ = mw.WriteField(c[0], c[1])
		}
		_ = mw.Close()
		r := httptest.NewRequest("POST", "/notes", &b)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		_, err := (&App{}).LireCreation(r)
		return err
	}
	if err := lire([][2]string{{"titre", "Courses"}, {"texte", "lait"}}); err != nil {
		t.Fatalf("formulaire normal refusé : %v", err)
	}
	gros := strings.Repeat("n", TailleMaxCorps/2+1)
	if err := lire([][2]string{{gros + "1", ""}, {gros + "2", ""}}); !errors.Is(err, errChampsTrop) {
		t.Fatalf("noms géants : %v, voulu errChampsTrop", err)
	}
	var beaucoup [][2]string
	for i := 0; i <= champsMax; i++ {
		beaucoup = append(beaucoup, [2]string{"c" + strconv.Itoa(i), "x"})
	}
	if err := lire(beaucoup); !errors.Is(err, errChampsTrop) {
		t.Fatalf("%d champs : %v, voulu errChampsTrop", len(beaucoup), err)
	}
}
