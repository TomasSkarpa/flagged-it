package hangman

import (
	"math/rand"
	"strings"
	"unicode"

	"flagged-it/internal/data/models"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxWrongGuesses = 6
	// maxGivenAway is the share of letters we may reveal up front because the
	// player's keyboard can't type them. Above it the English name is used.
	maxGivenAway = 0.4

	englishKeys = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// Logic is one game of hangman: a few rounds, one country name each.
type Logic struct {
	countries []models.Country
	locale    string
	keys      map[rune]bool // letters the player can type, folded
	rounds    int

	word     []rune
	shown    []bool
	guessed  map[rune]bool // folded
	used     map[string]bool
	Wrong    int
	Score    int
	Total    int
	roundEnd bool
	// English is true when the word fell back to its English name because the
	// player's keyboard can't type the local one.
	English bool
}

// NewLogic creates a game. keys are the letters on the player's keyboard.
func NewLogic(countries []models.Country, locale, keys string, rounds int) *Logic {
	l := &Logic{countries: countries, locale: locale, rounds: rounds, keys: map[rune]bool{}, used: map[string]bool{}, roundEnd: true}
	for _, r := range keys {
		if isLetter(r) {
			l.keys[fold(r)] = true
		}
	}
	return l
}

func isLetter(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) }

// fold makes C match Č, E match É and so on. Only alphabets where the mark is
// an accent are folded; in Thai or Arabic marks are letters of their own.
func fold(r rune) rune {
	switch r {
	case 'ı', 'İ':
		return 'I'
	}
	r = unicode.ToUpper(r)
	if !unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic) {
		return r
	}
	switch r {
	case 'Ł':
		return 'L'
	case 'Đ':
		return 'D'
	case 'Ø':
		return 'O'
	case 'Й', 'Ї': // their own letters, not accented И and І
		return r
	}
	for _, base := range norm.NFD.String(string(r)) {
		return base
	}
	return r
}

// Finished reports whether all rounds were played.
func (l *Logic) Finished() bool { return l.Total >= l.rounds }

// RoundOver reports whether the current word was guessed or lost.
func (l *Logic) RoundOver() bool { return l.roundEnd }

// NewRound picks the next word. It does nothing while a word is still in play.
func (l *Logic) NewRound() {
	if !l.roundEnd || l.Finished() || len(l.countries) == 0 {
		return
	}
	order := rand.Perm(len(l.countries))
	pick := l.countries[order[0]]
	for _, i := range order {
		if !l.used[l.countries[i].CCA2] {
			pick = l.countries[i]
			break
		}
	}
	l.used[pick.CCA2] = true
	l.English = !l.setWord(pick.GetTranslatedName(l.locale), l.keys)
	if l.English {
		english := map[rune]bool{}
		for _, r := range englishKeys {
			english[r] = true
		}
		l.setWord(pick.Name.Common, english)
	}
	l.guessed = map[rune]bool{}
	l.Wrong = 0
	l.roundEnd = false
}

// setWord prepares a name. Spaces, hyphens and letters missing on the keyboard
// are shown from the start. It returns false if too much would be given away.
func (l *Logic) setWord(name string, keys map[rune]bool) bool {
	l.word = []rune(strings.ToUpper(norm.NFC.String(name)))
	l.shown = make([]bool, len(l.word))
	letters, given := 0, 0
	for i, r := range l.word {
		if !isLetter(r) {
			l.shown[i] = true
			continue
		}
		letters++
		if !keys[fold(r)] {
			l.shown[i] = true
			given++
		}
	}
	return letters > given && float64(given) <= maxGivenAway*float64(letters)
}

// Guess is what one letter did.
type Guess struct {
	Repeated bool
	Hit      bool
	Won      bool
	Lost     bool
}

// MakeGuess plays one letter.
func (l *Logic) MakeGuess(letter rune) Guess {
	if l.roundEnd || !isLetter(letter) {
		return Guess{Repeated: true}
	}
	f := fold(letter)
	if l.guessed[f] {
		return Guess{Repeated: true}
	}
	l.guessed[f] = true
	g := Guess{}
	for i, r := range l.word {
		if !l.shown[i] && fold(r) == f {
			l.shown[i] = true
			g.Hit = true
		}
	}
	if !g.Hit {
		l.Wrong++
		g.Lost = l.Wrong >= MaxWrongGuesses
	} else {
		g.Won = true
		for _, s := range l.shown {
			g.Won = g.Won && s
		}
	}
	if g.Won {
		l.Score++
	}
	if g.Won || g.Lost {
		l.Total++
		l.roundEnd = true
	}
	return g
}

// Mask is the word as the player sees it, one string per character, "_" for
// letters still hidden.
func (l *Logic) Mask() []string {
	m := make([]string, len(l.word))
	for i, r := range l.word {
		if l.shown[i] {
			m[i] = string(r)
		} else {
			m[i] = "_"
		}
	}
	return m
}

// Word returns the full word, or "" while the player is still guessing it.
func (l *Logic) Word() string {
	if !l.roundEnd {
		return ""
	}
	return string(l.word)
}

// Letters and Words describe the length of the word.
func (l *Logic) Letters() int {
	n := 0
	for _, r := range l.word {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

func (l *Logic) Words() int { return len(strings.Fields(string(l.word))) }
