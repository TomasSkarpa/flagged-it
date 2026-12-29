package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"flagged-it/internal/party"
	"flagged-it/internal/scores"
)

func withTestParty(t *testing.T) {
	t.Helper()
	oldHub, oldData := partyHub, partyData
	partyData = party.NewDataSource()
	partyHub = party.NewHub(partyData, partyData)
	t.Cleanup(func() { partyHub, partyData = oldHub, oldData })
}

func act(t *testing.T, h http.HandlerFunc, code, seat, body string) party.View {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/?code=%s&t=%s&locale=cs", code, seat), strings.NewReader(body)))
	var v party.View
	if err := json.Unmarshal(rec.Body.Bytes(), &v); rec.Code != 200 || err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return v
}

var partyNext = partyAction(func(r *party.Room, p *party.Player, _ *http.Request, now time.Time) error { return r.Next(p, now) })

// playDaily plays today's challenge and returns the code, the seat and the last view.
func playDaily(t *testing.T, token, vs string, right bool) (string, string, party.View) {
	t.Helper()
	code, out := call(t, dailyJoin, map[string]any{"token": token, "vs": vs})
	if code != 200 {
		t.Fatalf("join: %d %v", code, out)
	}
	b, _ := json.Marshal(out["view"])
	var v party.View
	_ = json.Unmarshal(b, &v)
	seat := out["token"].(string)
	room, _ := partyHub.Daily()
	for v.Phase != party.PhaseFinished {
		q := room.Questions[v.Round-1]
		body := fmt.Sprintf(`{"round":%d,"r":0,"g":0,"b":0}`, v.Round)
		if q.Kind != party.KindColor {
			pick := q.Answer
			if !right {
				for _, o := range q.Options {
					if o != q.Answer {
						pick = o
					}
				}
			}
			body = fmt.Sprintf(`{"round":%d,"optionId":%q}`, v.Round, pick)
		}
		if v.Reveal != nil {
			t.Fatal("the answer is visible before answering")
		}
		act(t, partyAnswer, v.Code, seat, body)
		v = act(t, partyNext, v.Code, seat, "")
	}
	return v.Code, seat, v
}

func daily(t *testing.T, token, seat string) party.DailyResult {
	t.Helper()
	code, out := call(t, dailyStatus, map[string]any{"token": token, "seat": seat})
	if code != 200 {
		t.Fatalf("status: %d %v", code, out)
	}
	b, _ := json.Marshal(out["result"])
	var r party.DailyResult
	_ = json.Unmarshal(b, &r)
	return r
}

func TestDailyWithFriend(t *testing.T) {
	anna := withTestScores(t)
	withTestParty(t)
	me, _ := scoreStore.Me(anna)

	if r := daily(t, anna, ""); r.You != nil || r.Started || r.Players != 0 || r.Rounds != party.DailyRounds {
		t.Fatalf("before playing: %+v", r)
	}
	code, seat, _ := playDaily(t, anna, "", true)
	claim := map[string]any{"token": anna, "game": "daily", "code": code, "seat": seat}
	_, out := call(t, scoresClaim, claim)
	if out["saved"] != true || out["points"].(float64) < 50 || out["points"].(float64) > 100 {
		t.Fatalf("claim: %v", out)
	}
	if _, out = call(t, scoresClaim, claim); out["alreadySaved"] != true {
		t.Errorf("counted twice: %v", out)
	}

	// A guest opens her link, plays, and saves only then.
	_, joined := call(t, dailyJoin, map[string]any{"vs": me.ID})
	view := joined["view"].(map[string]any)
	rival, _ := view["rival"].(map[string]any)
	if rival == nil || rival["name"] != me.Name || rival["score"] != float64(0) {
		t.Fatalf("rival: %v", view["rival"])
	}
	code, seat, _ = playDaily(t, "", me.ID, false)
	r := daily(t, "", seat)
	if r.You == nil || r.You.Rank != 2 || r.Players != 2 || len(r.You.Marks) != party.DailyRounds {
		t.Fatalf("guest result: %+v", r)
	}
	ben, _, err := scoreStore.Create(r.You.Name)
	if err != nil {
		t.Fatalf("the guest's nickname can't be kept: %v", err)
	}
	_, out = call(t, scoresClaim, map[string]any{"token": ben, "game": "daily", "code": code, "seat": seat})
	if out["saved"] != true || !strings.Contains(fmt.Sprint(out["newBadges"]), scores.BadgeFriends) {
		t.Errorf("guest claim: %v", out)
	}
	for _, tok := range []string{anna, ben} {
		if r := daily(t, tok, ""); len(r.Friends) != 2 || r.You == nil {
			t.Errorf("friends today: %+v", r)
		}
		if _, out := call(t, playerFriends, map[string]any{"token": tok}); len(out["rows"].([]any)) != 2 {
			t.Errorf("friends: %v", out)
		}
	}

	// One try a day, also from another browser.
	if _, out := call(t, dailyJoin, map[string]any{"token": ben}); out["view"].(map[string]any)["phase"] != "finished" {
		t.Errorf("played twice: %v", out)
	}
	// Nobody gets in with a typed name.
	if code, _ := call(t, partyJoin, map[string]any{"code": code, "name": "Rude"}); code != http.StatusNotFound {
		t.Errorf("party join: %d", code)
	}

	// The end of a game at midnight still finds the room it was played in.
	if code, out := call(t, dailyStatus, map[string]any{"token": ben, "code": code}); code != 200 || out["code"] != view["code"] {
		t.Errorf("by code: %d %v", code, out["code"])
	}
	renamed := scoreStore.Suggest(1)[0].Name
	call(t, playerRename, map[string]any{"token": anna, "name": renamed})
	if r := daily(t, ben, ""); r.Top[0].Name != renamed {
		t.Errorf("old nickname in the list: %+v", r.Top[0])
	}

	call(t, playerDelete, map[string]any{"token": anna})
	if r := daily(t, ben, ""); len(r.Friends) != 1 || r.Players != 2 || r.Top[0].ID != "" || r.Top[0].Name == renamed {
		t.Errorf("after delete: %+v", r)
	}
	if ids := scoreStore.FriendIDs(ben); len(ids) != 0 {
		t.Errorf("still friends: %v", ids)
	}
}

func TestCombos(t *testing.T) {
	withTestScores(t)
	_, out := call(t, flagGame.Start, map[string]any{"locale": "en"})
	s := flagGame.sessions[out["sessionId"].(string)]
	// right ×4, wrong, right ×5: bonus for the 3rd and 4th, then the 3rd to 5th.
	want := []int{10, 20, 35, 50, 50, 60, 70, 85, 100, 115}
	for i, w := range want {
		answer := s.Current.Country.CCA2
		if i == 4 {
			for _, o := range s.Current.Options {
				if o.CCA2 != s.Current.Country.CCA2 {
					answer = o.CCA2
				}
			}
		}
		_, out := call(t, flagGame.Answer, map[string]any{"sessionId": s.SessionID, "questionId": s.Current.ID, "answerCca2": answer})
		if out["points"] != float64(w) {
			t.Errorf("after %d answers: %v points, want %d", i+1, out["points"], w)
		}
		if i < 9 {
			flagGame.newQuestion(s)
		}
	}
	res, err := finishedGame(claimRequest{Game: "flag", SessionID: s.SessionID})
	if err != nil || res.Points != 115 {
		t.Errorf("%+v %v", res, err)
	}
}

func TestDailyBadLinks(t *testing.T) {
	anna := withTestScores(t)
	withTestParty(t)
	me, _ := scoreStore.Me(anna)
	for _, vs := range []string{me.ID, "nobody", strings.Repeat("x", 4000)} {
		call(t, dailyJoin, map[string]any{"token": anna, "vs": vs})
	}
	room, _ := partyHub.Daily()
	if p := room.PlayerByID(me.ID); p == nil || p.InvitedBy != "" {
		t.Errorf("invited by nobody: %+v", p)
	}
}
