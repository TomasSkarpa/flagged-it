package api

import (
	"flagged-it/internal/data/models"
	"flagged-it/internal/games/hangman"
	"net/http"
	"sync"
	"time"
)

const hangmanRounds = 5

type hangmanSession struct {
	CreatedAt time.Time // used by the session sweeper
	SessionID string
	Logic     *hangman.Logic
}

var (
	hangmanGameLock sync.Mutex
	hangmanSessions = map[string]*hangmanSession{}
	// Sessions share these lists; a copy for each would take 50 KB.
	hangmanPools = map[string][]models.Country{}
)

func hangmanView(s *hangmanSession) map[string]any {
	l := s.Logic
	return map[string]any{
		"sessionId":       s.SessionID,
		"mask":            l.Mask(),
		"english":         l.English, // the client shows A-Z
		"letters":         l.Letters(),
		"words":           l.Words(),
		"wrongGuesses":    l.Wrong,
		"maxWrongGuesses": hangman.MaxWrongGuesses,
		"score":           l.Score,
		"total":           l.Total,
		"rounds":          hangmanRounds,
		"roundOver":       l.RoundOver(),
		"finished":        l.Finished(),
		"word":            l.Word(), // empty until the round is over
	}
}

func hangmanStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Region string `json:"region"`
		Locale string `json:"locale"`
		Keys   string `json:"keys"` // letters on the player's keyboard
	}
	if !readJSON(w, r, &req) {
		return
	}
	pool := hangmanPools[req.Region]
	if pool == nil {
		pool = countriesIn(req.Region, func(models.Country) bool { return true })
		if len(pool) == 0 {
			http.Error(w, "No countries available", http.StatusBadRequest)
			return
		}
		hangmanPools[req.Region] = pool
	}
	s := &hangmanSession{
		CreatedAt: time.Now(), SessionID: generateSessionID(),
		Logic: hangman.NewLogic(pool, orEnglish(req.Locale), req.Keys, hangmanRounds),
	}
	s.Logic.NewRound()
	makeRoom(hangmanSessions)
	hangmanSessions[s.SessionID] = s
	writeJSON(w, http.StatusOK, hangmanView(s))
}

func hangmanGuess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Letter    string `json:"letter"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s := hangmanSessions[req.SessionID]
	if s == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	var g hangman.Guess
	// Some keys are two characters (Arabic lam-alef): play each of them. The
	// key is a hit when any of its letters is.
	repeated := true
	for i, letter := range []rune(req.Letter) {
		if i == 2 || s.Logic.RoundOver() {
			break
		}
		one := s.Logic.MakeGuess(letter)
		repeated = repeated && one.Repeated
		g.Hit = g.Hit || one.Hit
		g.Won, g.Lost = one.Won, one.Lost
	}
	v := hangmanView(s)
	v["repeated"], v["hit"], v["won"], v["lost"] = repeated, g.Hit, g.Won, g.Lost
	writeJSON(w, http.StatusOK, v)
}

func hangmanNext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s := hangmanSessions[req.SessionID]
	if s == nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}
	s.Logic.NewRound()
	writeJSON(w, http.StatusOK, hangmanView(s))
}
