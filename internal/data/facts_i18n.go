package data

import (
	"embed"
	"encoding/json"
	"log"
	"sync"
)

// sources/facts/<locale>.json: English fact → translation. The English text is
// the key, so a fact that gets changed shows in English until it is translated
// again, never with an outdated text.
//
//go:embed sources/facts/*.json
var factsI18nFS embed.FS

var (
	factsI18n   = map[string]map[string]string{}
	factsI18nMu sync.Mutex
)

// FactIn returns a fact in locale, or as it is when there is no translation.
func FactIn(fact, locale string) string {
	if t := factTranslations(locale)[fact]; t != "" {
		return t
	}
	return fact
}

func factTranslations(locale string) map[string]string {
	if locale == "" || locale == "en" {
		return nil
	}
	factsI18nMu.Lock()
	defer factsI18nMu.Unlock()
	if m, ok := factsI18n[locale]; ok {
		return m
	}
	raw, err := factsI18nFS.ReadFile("sources/facts/" + locale + ".json")
	if err != nil {
		return nil // not one of our languages; don't remember it
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		log.Printf("facts: %s.json: %v", locale, err)
	}
	factsI18n[locale] = m
	return m
}
