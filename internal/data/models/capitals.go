package models

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed capitals.json
var capitalsData []byte

// capitalNames has the local names of capitals: locale → name in our data →
// local name. Anything missing falls back to the name in our data.
var capitalNames = sync.OnceValue(func() map[string]map[string]string {
	var out map[string]map[string]string
	if err := json.Unmarshal(capitalsData, &out); err != nil {
		panic("capitals.json: " + err.Error())
	}
	return out
})

// CapitalName returns the name of a capital (as written in the data) in locale.
func CapitalName(capital, locale string) string {
	if n, ok := capitalNames()[locale][capital]; ok {
		return n
	}
	return capital
}

// TranslatedCapital returns the country's main capital in locale, or "".
func (c *Country) TranslatedCapital(locale string) string {
	if len(c.Capital) == 0 {
		return ""
	}
	return CapitalName(c.Capital[0], locale)
}
