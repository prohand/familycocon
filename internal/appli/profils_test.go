// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"strings"
	"testing"
)

func TestProfils(t *testing.T) {
	for _, p := range Profils {
		for _, cle := range p.sans {
			if _, ok := ModuleParCle(cle); !ok {
				t.Errorf("%s : module inconnu %q", p.Cle, cle)
			}
		}
		if n := len(p.Modules()); n != len(Catalogue)-len(p.sans) || n == 0 {
			t.Errorf("%s : %d modules", p.Cle, n)
		}
	}
}

func TestChoisirProfil(t *testing.T) {
	a, _, marie := familleTest(t)
	marie.get("/famille")
	if _, p := marie.get("/famille"); !strings.Contains(p, `name="profil" value="essentiel"`) {
		t.Fatal("profils absents")
	}
	if code, _ := marie.post("/famille/modules", map[string]string{"profil": "inconnu"}); code != 400 {
		t.Errorf("inconnu : %d", code)
	}
	marie.post("/famille/modules", map[string]string{"profil": "essentiel"})
	f, err := a.Q.FamilleParID(t.Context(), 1)
	if err != nil || f.Modules != strings.Join(Profils[0].Modules(), ",") {
		t.Errorf("%q %v", f.Modules, err)
	}
}
