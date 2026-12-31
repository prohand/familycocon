// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Export : ce qu'a fait quelqu'un qui a quitté la famille cite son numéro ;
// son nom doit donc être dans « membres ».
func TestExportAncienMembre(t *testing.T) {
	b, _ := bancRiche(t)
	paul := b.parID["Paul"]
	b.marie.Get("/famille")
	b.marie.Post(fmt.Sprintf("/famille/membres/%d/retirer", paul), nil)
	_, p := b.marie.Get("/famille/export.json")
	var x map[string]json.RawMessage
	if err := json.Unmarshal([]byte(p), &x); err != nil {
		t.Fatal(err)
	}
	cite := regexp.MustCompile(fmt.Sprintf(`"(MembreID|AuteurID|PayePar|CreePar|FaitPar|Par|PayeurID)":(\{"Int64":)?%d[,}]`, paul))
	var sections []string
	for nom, brut := range x {
		if cite.Match(brut) {
			sections = append(sections, nom)
		}
	}
	sort.Strings(sections)
	if len(sections) > 0 && !strings.Contains(string(x["membres"]), `"Nom":"Paul"`) {
		t.Errorf("membre %d cité par %v, mais absent de « membres »", paul, sections)
	}
}
