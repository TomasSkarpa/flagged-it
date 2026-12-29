package api

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"flagged-it/internal/datadir"
	"flagged-it/internal/games/flagcolor"
	"flagged-it/internal/party"
	"flagged-it/internal/scores"
)

// Players, points and the leaderboard. The web app never sends points: it says
// which game was finished and the server works them out from its own session.
// The player's secret token travels in POST bodies only, never in a URL.

const (
	boardRows    = 50
	suggestNames = 6
)

var (
	scoreStore *scores.Store
	// minPerAnswer is the fastest a person can really play. Anything quicker is
	// a script. Tests set it to 0.
	minPerAnswer = 600 * time.Millisecond
	// Per IP. The burst lets a whole class sign up at once.
	newPlayerLimiter = NewRateLimiter(5*time.Second, 60)
)

func setupScoreRoutes(mw func(http.HandlerFunc) http.HandlerFunc) {
	s, err := scores.Open(datadir.Find())
	if err != nil {
		log.Printf("scores: leaderboard is off: %v", err)
	} else {
		scoreStore = s
		go s.Run(nil)
	}
	http.HandleFunc("/api/player/suggest", mw(withScores(playerSuggest)))
	http.HandleFunc("/api/player", mw(withScores(playerCreate)))
	http.HandleFunc("/api/player/me", mw(withScores(playerMe)))
	http.HandleFunc("/api/player/rename", mw(withScores(playerRename)))
	http.HandleFunc("/api/player/delete", mw(withScores(playerDelete)))
	http.HandleFunc("/api/scores/claim", mw(withScores(scoresClaim)))
	http.HandleFunc("/api/scores/targets", mw(withScores(scoresTargets)))
	http.HandleFunc("/api/player/friends", mw(withScores(playerFriends)))
	http.HandleFunc("/api/daily", mw(withScores(dailyStatus)))
	http.HandleFunc("/api/daily/join", mw(withScores(dailyJoin)))
	http.HandleFunc("/api/leaderboard", mw(withScores(leaderboard)))
}

// SaveAll writes scores and party challenges to disk. Call it before exiting.
func SaveAll() {
	if scoreStore != nil {
		if err := scoreStore.Save(); err != nil {
			log.Print(err)
		}
	}
	if partyHub != nil {
		partyHub.Save()
	}
}

func withScores(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if scoreStore == nil {
			scoreError(w, scores.ErrUnavailable)
			return
		}
		h(w, r)
	}
}

// scoreError answers with a short code the web app can translate.
func scoreError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "error"
	switch {
	case errors.Is(err, scores.ErrNoPlayer):
		status, code = http.StatusNotFound, "no_player"
	case errors.Is(err, scores.ErrBadName):
		status, code = http.StatusBadRequest, "bad_name"
	case errors.Is(err, scores.ErrBadGame):
		status, code = http.StatusBadRequest, "bad_game"
	case errors.Is(err, scores.ErrClaimed):
		status, code = http.StatusConflict, "claimed"
	case errors.Is(err, scores.ErrDailyLimit):
		status, code = http.StatusTooManyRequests, "daily_limit"
	case errors.Is(err, scores.ErrFull), errors.Is(err, scores.ErrUnavailable):
		status, code = http.StatusServiceUnavailable, "unavailable"
	case errors.Is(err, errNoGame):
		status, code = http.StatusNotFound, "no_game"
	case errors.Is(err, errNotFinished):
		status, code = http.StatusConflict, "not_finished"
	case errors.Is(err, errTooFast):
		status, code = http.StatusConflict, "too_fast"
	}
	writeJSON(w, status, map[string]string{"error": code})
}

type playerRequest struct {
	Token string `json:"token"`
	Name  string `json:"name"`
}

func readPlayer(w http.ResponseWriter, r *http.Request) (playerRequest, bool) {
	var req playerRequest
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return req, false
	}
	return req, readJSON(w, r, &req)
}

func playerSuggest(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"names": scoreStore.Suggest(suggestNames)})
}

func playerCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := readPlayer(w, r)
	if !ok {
		return
	}
	if !newPlayerLimiter.Allow(getIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "slow_down"})
		return
	}
	token, player, err := scoreStore.Create(req.Name)
	if err != nil {
		scoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "player": player})
}

func playerMe(w http.ResponseWriter, r *http.Request) {
	if req, ok := readPlayer(w, r); ok {
		player, err := scoreStore.Me(req.Token)
		if err != nil {
			scoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, player)
	}
}

func playerRename(w http.ResponseWriter, r *http.Request) {
	if req, ok := readPlayer(w, r); ok {
		player, err := scoreStore.Rename(req.Token, req.Name)
		if err != nil {
			scoreError(w, err)
			return
		}
		renameDaily(player.ID, scores.Nick{Name: player.Name, Avatar: player.Avatar}, false)
		writeJSON(w, http.StatusOK, player)
	}
}

func playerDelete(w http.ResponseWriter, r *http.Request) {
	if req, ok := readPlayer(w, r); ok {
		player, _ := scoreStore.Me(req.Token)
		if err := scoreStore.Delete(req.Token); err != nil {
			scoreError(w, err)
			return
		}
		renameDaily(player.ID, scoreStore.Suggest(1)[0], true)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func leaderboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit < 1 || limit > boardRows {
		limit = boardRows
	}
	b, err := scoreStore.Board(scores.Period(q.Get("period")), q.Get("game"), q.Get("me"), limit)
	if err != nil {
		scoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

type claimRequest struct {
	Token     string `json:"token"` // empty: only tell what the game is worth
	Game      string `json:"game"`
	SessionID string `json:"sessionId"`
	// Party games.
	Code string `json:"code"`
	Seat string `json:"seat"` // the player's secret in the room
}

func scoresClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req claimRequest
	if !readJSON(w, r, &req) {
		return
	}
	res, err := finishedGame(req)
	if err != nil {
		scoreError(w, err)
		return
	}
	reply := map[string]any{"points": res.Points, "perfect": res.Perfect, "saved": false}
	if req.Token != "" {
		out, err := scoreStore.Record(req.Token, res)
		if err != nil {
			scoreError(w, err)
			return
		}
		if res.Game == scores.GameDaily {
			out.Player = linkDaily(req, out.Player)
		}
		reply["saved"] = true
		reply["alreadySaved"] = out.AlreadySaved
		reply["newBest"] = out.NewBest
		reply["newBadges"] = out.NewBadges
		reply["player"] = out.Player
	}
	writeJSON(w, http.StatusOK, reply)
}

var (
	errNoGame      = errors.New("game not found")
	errNotFinished = errors.New("the game is not finished")
	errTooFast     = errors.New("finished faster than a person can play")
)

// Points for each game. The web app explains these on the leaderboard page.
const (
	pointsChoice         = 10 // per right answer, four options
	pointsChoiceTyped    = 15 // per right answer, typed
	pointsCombo          = 5  // extra for every right answer from the third in a row
	comboFrom            = 3
	pointsHigherLower    = 10 // per right answer
	pointsHigherLowerMax = 200
	pointsRound          = 20 // per country in facts and hangman
	pointsWorldle        = 100
	pointsWorldleStep    = 10 // less for every extra guess
	pointsWorldleMin     = 10
)

func worldlePoints(guesses int) int {
	return max(pointsWorldleMin, pointsWorldle-pointsWorldleStep*(guesses-1))
}

func flagColorPoints(score int, hard bool) int {
	p := score * 100 / (flagColorRounds * flagcolor.PointsMaxPerRound)
	if hard {
		p = p * 3 / 2
	}
	return p
}

// finishedGame looks a game up in our own sessions and works out its points.
func finishedGame(req claimRequest) (scores.Result, error) {
	if req.Game == scores.GameParty || req.Game == scores.GameDaily {
		return finishedParty(req)
	}
	res := scores.Result{Game: req.Game, Keys: []string{req.Game + ":" + req.SessionID}}
	var (
		started time.Time
		answers int
		done    bool
	)
	switch req.Game {
	case scores.GameFlag, scores.GameShape, scores.GameCapital:
		g := map[string]*choiceGame{
			scores.GameFlag: flagGame, scores.GameShape: shapeGame, scores.GameCapital: capitalGame,
		}[req.Game]
		g.mu.Lock()
		defer g.mu.Unlock()
		s := g.sessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		started, answers, done = s.CreatedAt, s.Total, s.finished()
		res.Points = s.points()
		res.Perfect = s.Score == choiceRounds
	case scores.GameHigherLower:
		higherLowerGameLock.Lock()
		defer higherLowerGameLock.Unlock()
		s := higherLowerSessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		started, answers, done = s.CreatedAt, s.Score, s.GameOver
		res.Points = min(pointsHigherLowerMax, s.Score*pointsHigherLower)
	case scores.GameFlagColor:
		flagColorGameLock.Lock()
		defer flagColorGameLock.Unlock()
		s := flagColorSessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		started, answers, done = s.CreatedAt, s.Total, s.Total >= s.RoundLimit
		res.Points = flagColorPoints(s.Score, s.Difficulty == "hard")
		res.Perfect = s.Score == s.RoundLimit*flagcolor.PointsMaxPerRound
	case scores.GameWorldle:
		worldleGameLock.Lock()
		defer worldleGameLock.Unlock()
		s := worldleSessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		st := s.Logic.GetState()
		started, answers, done = s.CreatedAt, len(st.Guesses), st.IsComplete
		if !st.GaveUp {
			res.Points = worldlePoints(len(st.Guesses))
		}
	case scores.GameFacts:
		factsGameLock.Lock()
		defer factsGameLock.Unlock()
		s := factsGameSessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		st := s.Logic.GetState()
		started, answers, done = s.CreatedAt, st.Total, st.IsComplete
		res.Points = st.Score * pointsRound
		res.Perfect = st.Score == factsRounds
	case scores.GameHangman:
		hangmanGameLock.Lock()
		defer hangmanGameLock.Unlock()
		s := hangmanSessions[req.SessionID]
		if s == nil {
			return res, errNoGame
		}
		started, answers, done = s.CreatedAt, s.Logic.Total, s.Logic.Finished()
		res.Points = s.Logic.Score * pointsRound
		res.Perfect = s.Logic.Score == hangmanRounds
	default:
		return res, scores.ErrBadGame
	}
	if !done {
		return res, errNotFinished
	}
	if time.Since(started) < time.Duration(answers)*minPerAnswer {
		return res, errTooFast
	}
	return res, nil
}

func finishedParty(req claimRequest) (scores.Result, error) {
	room := partyHub.Get(req.Code)
	if room == nil {
		return scores.Result{}, errNoGame
	}
	room.Lock()
	defer room.Unlock()
	p := room.PlayerByToken(req.Seat)
	if p == nil {
		return scores.Result{}, errNoGame
	}
	f, ok := room.Result(p)
	if !ok {
		return scores.Result{}, errNotFinished
	}
	res := scores.Result{
		Game:    scores.GameParty,
		Points:  f.Score / 100, // 10 rounds of up to 1000
		Perfect: f.Correct == f.Rounds,
		Friends: f.Players > 1,
		Keys:    []string{"party:" + room.Code + ":" + p.ID + ":" + f.GameID},
	}
	if room.Mode == party.ModeDaily {
		res.Game = scores.GameDaily
		res.Points = f.Score
		res.Friends = p.InvitedBy != ""
	}
	if room.Mode.OwnPace() {
		// The questions stay the same, so playing it twice can't pay twice.
		res.OnceKey = "party:" + room.Code + ":" + f.GameID
	}
	return res, nil
}
