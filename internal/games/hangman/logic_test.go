package hangman

import (
	"strings"
	"testing"

	"flagged-it/internal/data"
	"flagged-it/internal/data/models"
)

func country(cca2, name string) models.Country {
	c := models.Country{CCA2: cca2}
	c.Name.Common = name
	return c
}

func TestAccentsAndPunctuation(t *testing.T) {
	l := NewLogic([]models.Country{country("XX", "Côte d'Ivoire")}, "en", englishKeys, 1)
	l.NewRound()
	if got := strings.Join(l.Mask(), ""); got != "____ _'______" {
		t.Fatalf("mask %q", got)
	}
	if l.Word() != "" {
		t.Error("the word is visible during the round")
	}
	for _, r := range "coted" {
		if g := l.MakeGuess(r); !g.Hit {
			t.Errorf("%c should hit", r)
		}
	}
	if g := l.MakeGuess('C'); !g.Repeated {
		t.Error("the same letter twice should not count")
	}
	for _, r := range "ivr" {
		l.MakeGuess(r)
	}
	if !l.RoundOver() || l.Score != 1 || !l.Finished() || l.Word() != "CÔTE D'IVOIRE" {
		t.Errorf("not won: over=%v score=%d word=%q", l.RoundOver(), l.Score, l.Word())
	}
}

func TestLosing(t *testing.T) {
	l := NewLogic([]models.Country{country("XX", "Peru"), country("YY", "Peru")}, "en", englishKeys, 2)
	l.NewRound()
	for i, r := range "ABCDFG" {
		if g := l.MakeGuess(r); g.Lost != (i == MaxWrongGuesses-1) {
			t.Errorf("guess %d: lost=%v", i, g.Lost)
		}
	}
	if l.Score != 0 || l.Total != 1 || l.Finished() {
		t.Errorf("score %d total %d", l.Score, l.Total)
	}
	l.NewRound()
	l.NewRound() // must not skip the word in play
	if len(l.used) != 2 || l.RoundOver() {
		t.Errorf("used %d, over %v", len(l.used), l.RoundOver())
	}
}

// Every country must be winnable with the keys the player has.
func TestEveryNameCanBeGuessed(t *testing.T) {
	all := data.LoadCountries()
	for _, locale := range []string{"en", "cs", "de", "fr", "es", "pl", "ja", "ar", "ru"} {
		keys := englishKeys
		if locale == "ru" {
			keys = "АБВГДЕЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ"
		}
		for _, c := range all {
			l := NewLogic([]models.Country{c}, locale, keys, 1)
			l.NewRound()
			for _, r := range keys + englishKeys {
				if !l.RoundOver() && strings.ContainsRune(foldAll(l), fold(r)) {
					l.MakeGuess(r)
				}
			}
			if l.Score != 1 {
				t.Errorf("%s %s: %q can't be guessed", locale, c.CCA2, string(l.word))
			}
		}
	}
}

func foldAll(l *Logic) string {
	var b strings.Builder
	for i, r := range l.word {
		if !l.shown[i] {
			b.WriteRune(fold(r))
		}
	}
	return b.String()
}
