package api

import (
	"log"
	"net/http"
	"time"

	"flagged-it/internal/party"
	"flagged-it/internal/scores"
)

// The daily challenge. Playing goes through the party routes (state, answer,
// next); here is the way in and the result list.

// Per IP, for new seats only. A whole class can start at once.
var dailyLimiter = NewRateLimiter(5*time.Second, 60)

type dailyRequest struct {
	Token string `json:"token"` // leaderboard player, empty for guests
	Seat  string `json:"seat"`  // seat in today's room, empty before the first visit
	VS    string `json:"vs"`    // public id of the friend who sent the link
	Code  string `json:"code"`  // the challenge just played: at midnight it is yesterday's
}

// dailySeat finds the player's seat by its secret, or by the leaderboard
// player it belongs to. Hold the room lock.
func dailySeat(room *party.Room, seat, playerID string) *party.Player {
	if p := room.PlayerByToken(seat); p != nil {
		return p
	}
	return room.PlayerByID(playerID)
}

func readDaily(w http.ResponseWriter, r *http.Request) (req dailyRequest, room *party.Room, me scores.Summary, ok bool) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !readJSON(w, r, &req) {
		return
	}
	room, err := partyHub.Daily()
	if err != nil {
		log.Printf("daily: %v", err)
		partyError(w, err)
		return
	}
	if req.Token != "" {
		me, _ = scoreStore.Me(req.Token) // unknown player: go on as a guest
	}
	if _, ok := scoreStore.Nick(req.VS); !ok || req.VS == me.ID {
		req.VS = ""
	}
	return req, room, me, true
}

func dailyStatus(w http.ResponseWriter, r *http.Request) {
	req, room, me, ok := readDaily(w, r)
	if !ok {
		return
	}
	if old := partyHub.Get(req.Code); old != nil && old.Mode == party.ModeDaily {
		room = old
	}
	room.Lock()
	p := dailySeat(room, req.Seat, me.ID)
	played := p != nil && p.Phase == party.PhaseFinished
	if req.VS != "" && played {
		room.Invited(p, req.VS)
		partyHub.MarkDirty()
		if me.ID != "" {
			_ = scoreStore.Befriend(req.Token, req.VS)
		}
	}
	res := room.Daily(p, scoreStore.FriendIDs(req.Token))
	reply := map[string]any{"code": room.Code, "endsAt": partyHub.DailyEnds(), "result": res}
	if nick, ok := scoreStore.Nick(req.VS); ok {
		score := 0
		if q := room.PlayerByID(req.VS); q != nil && q.Phase == party.PhaseFinished {
			score = q.Score
		}
		reply["invite"] = map[string]any{"name": nick.Name, "avatar": nick.Avatar, "score": score}
	}
	room.Unlock()
	writeJSON(w, http.StatusOK, reply)
}

func dailyJoin(w http.ResponseWriter, r *http.Request) {
	req, room, me, ok := readDaily(w, r)
	if !ok {
		return
	}
	if me.ID != "" && req.VS != "" {
		_ = scoreStore.Befriend(req.Token, req.VS)
	}
	friends := scoreStore.FriendIDs(req.Token)
	nick := scores.Nick{Name: me.Name, Avatar: me.Avatar}
	if me.ID == "" {
		nick = scoreStore.Suggest(1)[0]
	}
	if req.VS != "" {
		friends = append([]string{req.VS}, friends...)
	}

	// Everybody shares this room: never write to a client while holding its lock.
	now := partyHub.Now()
	room.Lock()
	p := dailySeat(room, req.Seat, me.ID)
	if p == nil {
		var err error
		if !dailyLimiter.Allow(getIP(r)) {
			room.Unlock()
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "slow_down"})
			return
		}
		if p, err = room.JoinDaily(nick.Name, nick.Avatar, me.ID, req.VS, now); err != nil {
			room.Unlock()
			partyError(w, err)
			return
		}
		room.PickRival(p, friends)
	}
	if p.Phase == party.PhaseReady {
		_ = room.Start(p, now)
	}
	reply := partyJoinResponse{Token: p.Token, View: room.View(p, partyLocale(r), partyHub.Lookup(), now)}
	room.Unlock()
	partyHub.MarkDirty()
	writeJSON(w, http.StatusOK, reply)
}

// linkDaily ties a guest's result to the nickname they have just saved it
// under, and makes them friends with whoever invited them.
func linkDaily(req claimRequest, me scores.Summary) scores.Summary {
	room := partyHub.Get(req.Code)
	if room == nil {
		return me
	}
	invitedBy := ""
	room.Lock()
	if p := room.PlayerByToken(req.Seat); p != nil {
		if p.PlayerID == "" && room.PlayerByID(me.ID) == nil {
			p.PlayerID, p.Name, p.Avatar = me.ID, me.Name, me.Avatar
			partyHub.MarkDirty()
		}
		invitedBy = p.InvitedBy
	}
	room.Unlock()
	if invitedBy != "" {
		_ = scoreStore.Befriend(req.Token, invitedBy)
		if s, err := scoreStore.Me(req.Token); err == nil {
			return s
		}
	}
	return me
}

// renameDaily keeps today's list in step with a changed nickname. A deleted
// player's result gets a made-up name.
func renameDaily(playerID string, nick scores.Nick, deleted bool) {
	if playerID == "" || partyHub == nil {
		return
	}
	partyHub.UpdatePlayer(playerID, nick.Name, nick.Avatar, deleted)
}

func scoresTargets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Token string `json:"token"`
		Game  string `json:"game"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !scores.ValidGame(req.Game) {
		scoreError(w, scores.ErrBadGame)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": append([]scores.Target{}, scoreStore.Targets(req.Token, req.Game)...)})
}

func playerFriends(w http.ResponseWriter, r *http.Request) {
	if req, ok := readPlayer(w, r); ok {
		rows, err := scoreStore.Friends(req.Token)
		if err != nil {
			scoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
	}
}
