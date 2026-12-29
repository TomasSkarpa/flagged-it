package api

import (
	"bytes"
	"encoding/json"
	"flagged-it/internal/data"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"flagged-it/internal/data/models"
	"flagged-it/internal/scores"
	"flagged-it/internal/utils"
)

// call runs a handler with a JSON body and decodes the JSON reply.
func call(t *testing.T, h http.HandlerFunc, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b)))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func withTestScores(t *testing.T) string {
	t.Helper()
	oldStore, oldPace := scoreStore, minPerAnswer
	scoreStore, minPerAnswer = scores.NewStore(), 0
	t.Cleanup(func() { scoreStore, minPerAnswer = oldStore, oldPace })
	token, _, err := scoreStore.Create(scoreStore.Suggest(1)[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func points(t *testing.T, token string) int {
	t.Helper()
	me, err := scoreStore.Me(token)
	if err != nil {
		t.Fatal(err)
	}
	return me.Points
}

func startChoice(t *testing.T, g *choiceGame, body map[string]any) (string, map[string]any) {
	t.Helper()
	code, out := call(t, serialize(g.mu, g.Start), body)
	if code != http.StatusOK {
		t.Fatalf("start: %d", code)
	}
	return out["sessionId"].(string), out["question"].(map[string]any)
}

func question(t *testing.T, g *choiceGame, sid string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	serialize(g.mu, g.Question)(rec, httptest.NewRequest(http.MethodGet, "/?sessionId="+sid+"&locale=cs", nil))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	out["status"] = rec.Code
	return out
}

func TestChoiceGameFromStartToPoints(t *testing.T) {
	for name, g := range map[string]*choiceGame{"flag": flagGame, "shape": shapeGame, "capital": capitalGame} {
		t.Run(name, func(t *testing.T) {
			token := withTestScores(t)
			sid, q := startChoice(t, g, map[string]any{"region": "Europe", "locale": "cs"})
			answer := serialize(g.mu, g.Answer)
			claim := map[string]any{"token": token, "game": name, "sessionId": sid}

			for i := 1; i <= choiceRounds; i++ {
				if n := len(q["options"].([]any)); n != 4 {
					t.Fatalf("question %d has %d options", i, n)
				}
				if again := question(t, g, sid); again["questionId"] != q["questionId"] {
					t.Fatal("asking again gave a different question")
				}
				if code, _ := call(t, scoresClaim, claim); code != http.StatusConflict {
					t.Fatalf("unfinished game was accepted: %d", code)
				}
				c := g.sessions[sid].Current.Country
				a := map[string]any{"sessionId": sid, "questionId": q["questionId"], "answerCca2": c.CCA2}
				if name == "capital" {
					a["answerCca2"], a["answer"] = "", c.TranslatedCapital("cs")
				}
				code, out := call(t, answer, a)
				if code != http.StatusOK || out["correct"] != true || out["finished"] != (i == choiceRounds) {
					t.Fatalf("answer %d: %d %v", i, code, out)
				}
				// Sent again after a lost reply: the same reply, counted once.
				if code, again := call(t, answer, a); code != http.StatusOK || again["total"] != float64(i) || again["score"] != float64(i) {
					t.Fatalf("the same answer again: %d %v", code, again)
				}
				if i < choiceRounds {
					q = question(t, g, sid)
				}
			}
			if after := question(t, g, sid); after["status"] != http.StatusConflict {
				t.Errorf("a question after the end: %v", after["status"])
			}

			// Without a player: only a preview.
			if code, out := call(t, scoresClaim, map[string]any{"game": name, "sessionId": sid}); code != 200 || out["saved"] != false || out["points"] != 140.0 {
				t.Errorf("preview: %d %v", code, out)
			}
			if code, out := call(t, scoresClaim, claim); code != 200 || out["saved"] != true || out["perfect"] != true {
				t.Errorf("claim: %d %v", code, out)
			}
			call(t, scoresClaim, claim)
			if p := points(t, token); p != 140 {
				t.Errorf("points %d, want 140", p)
			}
		})
	}
}

func TestTypedAnswers(t *testing.T) {
	token := withTestScores(t)
	sid, q := startChoice(t, capitalGame, map[string]any{"locale": "cs", "typed": true})
	if q["options"] != nil && len(q["options"].([]any)) != 0 {
		t.Fatalf("typed mode gives the options away: %v", q["options"])
	}
	answer := serialize(capitalGame.mu, capitalGame.Answer)
	for i := 0; i < choiceRounds; i++ {
		cur := capitalGame.sessions[sid].Current
		if _, out := call(t, answer, map[string]any{"sessionId": sid, "questionId": cur.ID, "answer": "Qwertz"}); out["unknown"] != true || out["total"] != float64(i) {
			t.Fatalf("a typo used up the question: %v", out)
		}
		text := strings.ToLower(cur.Country.TranslatedCapital("cs"))
		if i == 0 { // a real capital, but the wrong one
			text = "praha"
			if cur.Country.CCA2 == "CZ" {
				text = "paříž"
			}
		}
		if _, out := call(t, answer, map[string]any{"sessionId": sid, "questionId": cur.ID, "answer": text}); out["correct"] != (i > 0) {
			t.Fatalf("answer %d (%s): %v", i, text, out)
		}
		question(t, capitalGame, sid)
	}
	call(t, scoresClaim, map[string]any{"token": token, "game": "capital", "sessionId": sid})
	if p := points(t, token); p != 9*pointsChoiceTyped+7*pointsCombo {
		t.Errorf("points %d", p)
	}
}

func TestSmallRegionsStillWork(t *testing.T) {
	old := countries
	defer func() { countries = old }()
	countries = append([]models.Country{}, old[:2]...)
	for i := range countries {
		countries[i].Region = "Tiny"
	}
	sid, q := startChoice(t, flagGame, map[string]any{"region": "Tiny"})
	if len(q["options"].([]any)) != 2 {
		t.Errorf("options: %v", q["options"])
	}
	for i := 0; i < 5; i++ {
		s := flagGame.sessions[sid]
		if code, _ := call(t, flagGame.Answer, map[string]any{"sessionId": sid, "questionId": s.Current.ID, "answerCca2": "XX"}); code != 200 {
			t.Fatal(code)
		}
		question(t, flagGame, sid)
	}
}

func TestTooFastAndUnknownGames(t *testing.T) {
	token := withTestScores(t)
	minPerAnswer = time.Second
	sid, _ := startChoice(t, flagGame, map[string]any{})
	flagGame.sessions[sid].Total = choiceRounds
	for want, body := range map[string]map[string]any{
		"too_fast":  {"token": token, "game": "flag", "sessionId": sid},
		"no_game":   {"token": token, "game": "flag", "sessionId": "guess"},
		"bad_game":  {"token": token, "game": "chess", "sessionId": sid},
		"no_player": {"token": "nobody", "game": "flag", "sessionId": sid},
	} {
		if want == "no_player" {
			minPerAnswer = 0
		} else {
			minPerAnswer = time.Second
		}
		if _, out := call(t, scoresClaim, body); out["error"] != want {
			t.Errorf("got %v, want %s", out, want)
		}
	}
}

func TestHigherLowerLongRunAndPoints(t *testing.T) {
	token := withTestScores(t)
	h := &HigherLowerHandler{}
	for _, cat := range []string{"population", "area", "continents"} {
		_, out := call(t, h.StartGame, map[string]any{"category": cat, "locale": "cs"})
		sid := out["sessionId"].(string)
		s := higherLowerSessions[sid]
		for i := 0; i < 300; i++ {
			if s.CurrentLeft.key() == s.CurrentRight.key() || s.CurrentRight.Name == "" || s.CurrentLeft.Name == "" {
				t.Fatalf("%s: bad pair %+v %+v", cat, s.CurrentLeft, s.CurrentRight)
			}
			a := "higher"
			if s.CurrentRight.Value < s.CurrentLeft.Value {
				a = "lower"
			}
			if _, out := call(t, h.SubmitAnswer, map[string]any{"sessionId": sid, "answer": a}); out["correct"] != true {
				t.Fatalf("%s: %v", cat, out)
			}
		}
		s.GameOver = true
		if _, out := call(t, scoresClaim, map[string]any{"token": token, "game": "higher-lower", "sessionId": sid}); out["points"] != 200.0 {
			t.Errorf("points are capped at 200: %v", out)
		}
	}
}

func TestHigherLowerLostReply(t *testing.T) {
	withTestScores(t)
	h := &HigherLowerHandler{}
	_, out := call(t, h.StartGame, map[string]any{"category": "area", "locale": "cs"})
	s := higherLowerSessions[out["sessionId"].(string)]
	a := map[string]any{"sessionId": s.SessionID, "answer": "higher", "right": s.CurrentRight.CCA2}
	if s.CurrentRight.Value < s.CurrentLeft.Value {
		a["answer"] = "lower"
	}
	call(t, h.SubmitAnswer, a)
	next := s.CurrentRight
	if code, out := call(t, h.SubmitAnswer, a); code != http.StatusOK || out["score"] != 1.0 || s.CurrentRight != next {
		t.Errorf("the same answer again: %d %v", code, out)
	}
}

func TestWorldleGiveUpAndRepeat(t *testing.T) {
	token := withTestScores(t)
	h := &WorldleGameHandler{}
	_, out := call(t, h.StartGame, map[string]any{"locale": "cs"})
	sid := out["sessionId"].(string)
	target := worldleSessions[sid].Logic.GetState().CurrentCountry
	guess := "France"
	if target.CCA2 == "FR" {
		guess = "Germany"
	}
	call(t, h.SubmitGuess, map[string]any{"sessionId": sid, "countryName": guess, "locale": "en"})
	if _, out := call(t, h.SubmitGuess, map[string]any{"sessionId": sid, "countryName": guess, "locale": "en"}); out["repeated"] != true {
		t.Errorf("repeat: %v", out)
	}
	if _, out := call(t, h.GiveUp, map[string]any{"sessionId": sid, "locale": "cs"}); out["guessCount"] != 1.0 || out["correctCountry"].(map[string]any)["cca2"] != target.CCA2 {
		t.Errorf("give up: %v", out)
	}
	if _, out := call(t, scoresClaim, map[string]any{"token": token, "game": "worldle", "sessionId": sid}); out["points"] != 0.0 {
		t.Errorf("giving up earns nothing: %v", out)
	}
	for guesses, want := range map[int]int{1: 100, 2: 90, 10: 10, 30: 10} {
		if got := worldlePoints(guesses); got != want {
			t.Errorf("%d guesses: %d points, want %d", guesses, got, want)
		}
	}
}

func TestButtonsWinOverNames(t *testing.T) {
	// "AO" is Angola's code, but also Austria's Vietnamese name.
	for _, code := range []string{"AO", "BI"} {
		q := &choiceQuestion{Country: models.Country{CCA2: code}}
		if ok, known := checkCountry(q, code, "vi"); !ok || !known {
			t.Errorf("%s was marked wrong", code)
		}
	}
}

func TestEverydayNames(t *testing.T) {
	for name, want := range map[string]string{
		"Česká republika": "CZ", "Velká Británie": "GB", "anglie": "GB", "Holandsko": "NL", "Spojené státy": "US",
		"Amerika": "US", "Jižní Afrika": "ZA", "Barma": "MM", "Niger": "NE", "Korea": "KR", "Kongo": "CG",
	} {
		if c := utils.FindCountryByGuess(name, "cs", countries); c == nil || c.CCA2 != want {
			t.Errorf("%s: got %+v", name, c)
		}
	}
	for _, c := range countries {
		for alias, code := range map[string]string{"Guatemala": "GT", "Washington D.C.": "US", "Washington": "US", "Mexiko": "MX"} {
			if c.CCA2 == code && !isCapital(c, alias, "cs") {
				t.Errorf("%s is not accepted as a capital", alias)
			}
		}
	}
}

func TestShapeHasNoName(t *testing.T) {
	_, q := startChoice(t, shapeGame, map[string]any{"locale": "cs", "typed": true})
	f := q["geoJson"].(map[string]any)["features"].([]any)[0].(map[string]any)
	if f["id"] != "" || f["properties"].(map[string]any)["name"] != "" || f["geometry"] == nil {
		t.Errorf("the shape gives the answer away: %v %v", f["id"], f["properties"])
	}
}

func TestSlowConnectionDoesNotBlockOthers(t *testing.T) {
	var mu sync.Mutex
	h := serialize(&mu, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	body, slow := io.Pipe()
	done := make(chan struct{})
	go func() {
		h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", body))
		close(done)
	}()
	_, _ = slow.Write([]byte("{")) // the slow request is being read now
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")))
	if rec.Code != http.StatusTeapot {
		t.Errorf("status %d", rec.Code)
	}
	_ = slow.Close()
	<-done
}

func TestTooManySessions(t *testing.T) {
	m := map[string]int{}
	for i := 0; i < maxSessions+10; i++ {
		makeRoom(m)
		m[generateSessionID()] = i
	}
	if len(m) != maxSessions {
		t.Errorf("%d sessions", len(m))
	}
}

func TestFactsCannotBeSkippedForFree(t *testing.T) {
	token := withTestScores(t)
	h := &FactsGameHandler{}
	_, out := call(t, h.StartGame, map[string]any{"locale": "cs"})
	sid := out["sessionId"].(string)
	l := factsGameSessions[sid].Logic
	seen := map[string]bool{}
	for i := 1; i <= factsRounds; i++ {
		c, fact := l.GetState().CurrentCountry, l.GetState().CurrentFactText
		// Asking again gives the same fact, in the language of the page.
		for _, locale := range []string{"de", "cs"} {
			_, out := call(t, h.NextRound, map[string]any{"sessionId": sid, "locale": locale})
			if out["currentFact"] != data.FactIn(fact, locale) || out["currentFact"] == fact || l.GetState().CurrentCountry != c {
				t.Fatalf("round %d could be skipped: %v", i, out)
			}
		}
		if seen[c.CCA2] {
			t.Error("the same country twice")
		}
		seen[c.CCA2] = true
		g := map[string]any{"sessionId": sid, "countryName": c.GetTranslatedName("cs"), "locale": "cs"}
		if _, out := call(t, h.SubmitGuess, g); out["isCorrect"] != true || out["score"] != float64(i) {
			t.Fatalf("guess: %v", out)
		}
		if code, _ := call(t, h.SubmitGuess, g); code != http.StatusBadRequest {
			t.Fatal("a round scored twice")
		}
		call(t, h.NextRound, map[string]any{"sessionId": sid})
	}
	if _, out := call(t, scoresClaim, map[string]any{"token": token, "game": "facts", "sessionId": sid}); out["points"] != 100.0 {
		t.Errorf("claim: %v", out)
	}
}

func TestHangmanOverHTTP(t *testing.T) {
	token := withTestScores(t)
	_, out := call(t, hangmanStart, map[string]any{"locale": "cs", "keys": "ABCDEFGHIJKLMNOPQRSTUVWXYZ"})
	sid := out["sessionId"].(string)
	for r := 0; r < hangmanRounds; r++ {
		if out["word"] != "" {
			t.Fatal("the word leaks")
		}
		for _, l := range "QWXYZGPBJF" {
			if out["roundOver"] == true {
				break
			}
			_, out = call(t, hangmanGuess, map[string]any{"sessionId": sid, "letter": string(l)})
		}
		for _, l := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
			if out["roundOver"] == true {
				break
			}
			_, out = call(t, hangmanGuess, map[string]any{"sessionId": sid, "letter": string(l)})
		}
		if out["roundOver"] != true || out["word"] == "" {
			t.Fatalf("round did not end: %v", out)
		}
		if r < hangmanRounds-1 {
			_, out = call(t, hangmanNext, map[string]any{"sessionId": sid})
		}
	}
	if out["finished"] != true {
		t.Fatalf("not finished: %v", out)
	}
	if code, _ := call(t, scoresClaim, map[string]any{"token": token, "game": "hangman", "sessionId": sid}); code != 200 {
		t.Errorf("claim: %d", code)
	}
}

func TestRateLimiterRefillsUnderSteadyTraffic(t *testing.T) {
	rl := NewRateLimiter(20*time.Millisecond, 1)
	allowed := 0
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if rl.Allow("x") {
			allowed++
		}
	}
	if allowed < 5 {
		t.Errorf("only %d requests got through", allowed)
	}
}
