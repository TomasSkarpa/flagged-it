package api

import (
	"encoding/json"
	"flagged-it/internal/data"
	"flagged-it/internal/data/models"
	"flagged-it/internal/utils"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

// Flag, shape and capital games are the same game with a different picture:
// 10 questions, four options or a typed answer. They share this code.

const choiceRounds = 10

// choiceQuestion is the question the player is looking at.
type choiceQuestion struct {
	ID      string
	Country models.Country
	Options []models.Country // nil when the player types the answer
}

// ChoiceSession is one player's run through a choice game.
type ChoiceSession struct {
	CreatedAt     time.Time // used by the session sweeper
	SessionID     string
	Score         int
	Total         int
	Run           int // right answers in a row
	Bonus         int // points for combos
	Region        string
	Locale        string
	Typed         bool // the player types answers instead of picking one of four
	UsedCountries map[string]bool
	Current       *choiceQuestion // nil between an answer and the next question
	LastID        string          // the question answered last, and what we replied
	LastReply     map[string]any
}

func (s *ChoiceSession) finished() bool { return s.Total >= choiceRounds }

// points is what the game is worth so far.
func (s *ChoiceSession) points() int {
	if s.Typed {
		return s.Score*pointsChoiceTyped + s.Bonus
	}
	return s.Score*pointsChoice + s.Bonus
}

type choiceGame struct {
	mu       *sync.Mutex
	sessions map[string]*ChoiceSession
	// pool returns the countries that can be asked in a region ("" = world).
	pool func(region string) []models.Country
	// distinct is a value that must differ between options; nil skips the check.
	distinct func(models.Country) string
	// question builds what the client gets. It must not give the answer away.
	question func(q *choiceQuestion, locale string) map[string]any
	// check judges an answer. known is false when the text means nothing.
	check func(q *choiceQuestion, answer, locale string) (correct, known bool)
	// reveal is added to the reply once the question is answered.
	reveal func(q *choiceQuestion, locale string) map[string]any
}

func inRegion(c models.Country, region string) bool {
	return region == "" || region == "World" || c.Region == region
}

func countriesIn(region string, ok func(models.Country) bool) []models.Country {
	out := []models.Country{}
	for _, c := range countries {
		if inRegion(c, region) && ok(c) {
			out = append(out, c)
		}
	}
	return out
}

func flagURL(cca2 string) string { return "/assets/twemoji_flags_cca2/" + cca2 + ".svg" }

func checkCountry(q *choiceQuestion, answer, locale string) (bool, bool) {
	// Buttons send a code. Look for it before names: in Vietnamese "AO" would
	// match Áo (Austria) instead of Angola.
	for _, c := range countries {
		if c.CCA2 == answer {
			return c.CCA2 == q.Country.CCA2, true
		}
	}
	c := utils.FindCountryByGuess(answer, locale, countries)
	if c == nil {
		return false, false
	}
	return c.CCA2 == q.Country.CCA2, true
}

func revealCountry(q *choiceQuestion, locale string) map[string]any {
	return map[string]any{
		"correctCca2": q.Country.CCA2,
		"correctName": q.Country.GetTranslatedName(locale),
	}
}

func hasCapital(c models.Country) bool { return len(c.Capital) > 0 && c.Capital[0] != "" }

// capitalAliases are everyday names of capitals, by the name in our data.
var capitalAliases = map[string][]string{
	"Guatemala City":   {"Guatemala"},
	"Kuwait City":      {"Kuwait", "Kuvajt"},
	"Mexico City":      {"Mexico", "Ciudad de México"},
	"Panama City":      {"Panama"},
	"Washington, D.C.": {"Washington", "Washington DC", "Washington D.C."},
}

// isCapital reports whether answer is a capital of c, in English or in locale.
func isCapital(c models.Country, answer, locale string) bool {
	guess := utils.NormalizeAnswerForCompare(answer)
	for _, name := range c.Capital {
		if guess == utils.NormalizeAnswerForCompare(name) ||
			guess == utils.NormalizeAnswerForCompare(models.CapitalName(name, locale)) {
			return true
		}
		for _, alias := range capitalAliases[name] {
			if guess == utils.NormalizeAnswerForCompare(alias) {
				return true
			}
		}
	}
	return false
}

// anonymousShape removes the country's name and code from the outline.
func anonymousShape(cca3 string) *models.GeoJSON {
	geo, err := data.LoadGeoData(cca3)
	if err != nil {
		return nil
	}
	out := &models.GeoJSON{Type: geo.Type}
	for _, f := range geo.Features {
		out.Features = append(out.Features, models.Feature{Type: f.Type, Geometry: f.Geometry})
	}
	return out
}

var flagGame = &choiceGame{
	mu:       &flagGameLock,
	sessions: map[string]*ChoiceSession{},
	pool: func(region string) []models.Country {
		return countriesIn(region, func(models.Country) bool { return true })
	},
	question: func(q *choiceQuestion, locale string) map[string]any {
		return map[string]any{
			"flagUrl": flagURL(q.Country.CCA2),
			"options": getTranslatedCountries(q.Options, locale),
		}
	},
	check:  checkCountry,
	reveal: revealCountry,
}

var shapeGame = &choiceGame{
	mu:       &shapeGameLock,
	sessions: map[string]*ChoiceSession{},
	pool:     countriesWithGeo,
	question: func(q *choiceQuestion, locale string) map[string]any {
		return map[string]any{
			"geoJson": anonymousShape(q.Country.CCA3),
			"options": getTranslatedCountries(q.Options, locale),
		}
	},
	check:  checkCountry,
	reveal: revealCountry,
}

var capitalGame = &choiceGame{
	mu:       &capitalGameLock,
	sessions: map[string]*ChoiceSession{},
	pool:     func(region string) []models.Country { return countriesIn(region, hasCapital) },
	distinct: func(c models.Country) string { return c.Capital[0] },
	question: func(q *choiceQuestion, locale string) map[string]any {
		options := make([]string, len(q.Options))
		for i := range q.Options {
			options[i] = q.Options[i].TranslatedCapital(locale)
		}
		return map[string]any{
			"countryName": q.Country.GetTranslatedName(locale),
			"countryCca2": q.Country.CCA2,
			"options":     options,
		}
	},
	check: func(q *choiceQuestion, answer, locale string) (bool, bool) {
		if isCapital(q.Country, answer, locale) {
			return true, true
		}
		for _, c := range countries {
			if isCapital(c, answer, locale) {
				return false, true
			}
		}
		return false, false
	},
	reveal: func(q *choiceQuestion, locale string) map[string]any {
		return map[string]any{
			"correctCapital": q.Country.TranslatedCapital(locale),
			"correctCountry": q.Country.GetTranslatedName(locale),
		}
	},
}

// newQuestion picks a country the player hasn't had yet, and its options.
func (g *choiceGame) newQuestion(s *ChoiceSession) bool {
	pool := g.pool(s.Region)
	if len(pool) == 0 {
		return false
	}
	order := rand.Perm(len(pool))
	pick := -1
	for _, i := range order {
		if !s.UsedCountries[pool[i].CCA2] {
			pick = i
			break
		}
	}
	if pick < 0 { // everything was used: start over
		s.UsedCountries = map[string]bool{}
		pick = order[0]
	}
	c := pool[pick]
	s.UsedCountries[c.CCA2] = true
	q := &choiceQuestion{ID: generateQuestionID(), Country: c}
	if !s.Typed {
		q.Options = g.pickOptions(pool, c)
	}
	s.Current = q
	return true
}

// pickOptions returns c and up to three others, shuffled.
func (g *choiceGame) pickOptions(pool []models.Country, c models.Country) []models.Country {
	opts := []models.Country{c}
	seen := map[string]bool{}
	if g.distinct != nil {
		seen[g.distinct(c)] = true
	}
	for _, i := range rand.Perm(len(pool)) {
		if len(opts) == 4 {
			break
		}
		o := pool[i]
		if o.CCA2 == c.CCA2 {
			continue
		}
		if g.distinct != nil {
			if seen[g.distinct(o)] {
				continue
			}
			seen[g.distinct(o)] = true
		}
		opts = append(opts, o)
	}
	rand.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	return opts
}

func (g *choiceGame) view(s *ChoiceSession) map[string]any {
	v := g.question(s.Current, s.Locale)
	v["questionId"] = s.Current.ID
	return v
}

func (g *choiceGame) Start(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Region string `json:"region"`
		Locale string `json:"locale"`
		Typed  bool   `json:"typed"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s := &ChoiceSession{
		CreatedAt: time.Now(), SessionID: generateSessionID(), Region: req.Region,
		Locale: orEnglish(req.Locale), Typed: req.Typed, UsedCountries: map[string]bool{},
	}
	if !g.newQuestion(s) {
		http.Error(w, "No countries available", http.StatusBadRequest)
		return
	}
	makeRoom(g.sessions)
	g.sessions[s.SessionID] = s
	writeJSON(w, http.StatusOK, map[string]any{"sessionId": s.SessionID, "question": g.view(s)})
}

// Question returns the current question. Asking again returns the same one (in
// a new language if it changed), so nobody can skip a hard question.
func (g *choiceGame) Question(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s := g.sessions[r.URL.Query().Get("sessionId")]
	if s == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	if l := r.URL.Query().Get("locale"); l != "" {
		s.Locale = l
	}
	if s.finished() {
		http.Error(w, "Game is over", http.StatusConflict)
		return
	}
	if s.Current == nil && !g.newQuestion(s) {
		http.Error(w, "No countries available", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, g.view(s))
}

func (g *choiceGame) Answer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID  string `json:"sessionId"`
		QuestionID string `json:"questionId"`
		AnswerCCA2 string `json:"answerCca2"` // flag and shape
		Answer     string `json:"answer"`     // capital
		Locale     string `json:"locale"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s := g.sessions[req.SessionID]
	if s == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	if req.Locale != "" {
		s.Locale = req.Locale
	}
	if s.LastReply != nil && req.QuestionID == s.LastID {
		// Sent again because the first reply got lost. It doesn't count twice.
		writeJSON(w, http.StatusOK, s.LastReply)
		return
	}
	q := s.Current
	if q == nil || req.QuestionID != q.ID {
		http.Error(w, "This question was already answered", http.StatusConflict)
		return
	}
	answer := req.AnswerCCA2
	if answer == "" {
		answer = req.Answer
	}
	correct, known := g.check(q, answer, s.Locale)
	if s.Typed && !known {
		// A typo, not an answer: let the player fix it.
		writeJSON(w, http.StatusOK, map[string]any{
			"unknown": true, "correct": false, "score": s.Score, "total": s.Total, "finished": false,
		})
		return
	}
	s.Total++
	bonus := 0
	if correct {
		s.Score++
		if s.Run++; s.Run >= comboFrom {
			bonus = pointsCombo
		}
	} else {
		s.Run = 0
	}
	s.Bonus += bonus
	s.Current = nil

	reply := g.reveal(q, s.Locale)
	reply["correct"] = correct
	reply["score"] = s.Score
	reply["total"] = s.Total
	reply["finished"] = s.finished()
	reply["run"] = s.Run
	reply["bonus"] = bonus
	reply["points"] = s.points()
	s.LastID, s.LastReply = q.ID, reply
	writeJSON(w, http.StatusOK, reply)
}

func (g *choiceGame) GetScore(w http.ResponseWriter, r *http.Request) {
	s := g.sessions[r.URL.Query().Get("sessionId")]
	if s == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"score": s.Score, "total": s.Total})
}

func orEnglish(locale string) string {
	if locale == "" {
		return "en"
	}
	return locale
}

// readJSON decodes a small JSON body into v, or answers 400 and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(v); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return false
	}
	return true
}
