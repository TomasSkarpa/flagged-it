package data

import (
	"strings"
	"testing"
)

// Languages with translated facts.
var locales = strings.Fields("ar cs da de el es fi fil fr he hi hr hu id it ja ko ms nb nl pl pt ro ru sk sv sw th tr uk vi zh")

// Every fact the games can show has a translation, and none names its country.
func TestFactsInEveryLanguage(t *testing.T) {
	countries, facts := LoadCountries(), LoadCountryFacts()
	for _, l := range locales {
		missing, checked := 0, 0
		for _, c := range countries {
			name := strings.ToLower(c.GetTranslatedName(l))
			for _, f := range facts[c.CCA2].Facts {
				if strings.Contains(strings.ToLower(f), strings.ToLower(c.Name.Common)) {
					continue // the games never show it
				}
				checked++
				got := FactIn(f, l)
				if got == f {
					missing++
					continue
				}
				if strings.Contains(" "+strings.ToLower(got)+" ", " "+name+" ") {
					t.Errorf("%s: the fact names %s: %s", l, name, got)
				}
				if strings.Count(got, "**") != strings.Count(f, "**") {
					t.Errorf("%s: different bold marks: %s", l, got)
				}
			}
		}
		if checked == 0 || missing > 0 {
			t.Errorf("%s: %d of %d facts are not translated", l, missing, checked)
		}
	}
	if f := FactIn("No such fact", "cs"); f != "No such fact" {
		t.Errorf("unknown fact = %q", f)
	}
}
