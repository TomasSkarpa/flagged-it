package party

import (
	"math/rand"
	"slices"
	"time"
)

// The daily challenge is one room for everybody: the same few questions, at
// everyone's own pace, new at midnight UTC.

const (
	dailyCode    = "DAY-"
	dailyTop     = 10
	closePoints  = 6 // of 20: a colour this close shows as "almost"
	dailyDateFmt = "2006-01-02"
	dailyIdle    = time.Hour
)

// Marks in a result row.
const (
	MarkRight = "right"
	MarkClose = "close"
	MarkWrong = "wrong"
)

func (r *Room) expired(now time.Time) bool {
	ttl := challengeTTL
	if r.Mode == ModeDaily {
		ttl = dailyTTL
	}
	return now.Sub(r.CreatedAt) > ttl
}

// dailyPoints turns a round's points into leaderboard points, 100 for a perfect
// challenge. Children see one number everywhere.
func dailyPoints(points int) int {
	const max = 100 / DailyRounds
	return (points*max + pointsMax/2) / pointsMax
}

// Daily returns today's room and makes it when it doesn't exist yet.
func (h *Hub) Daily() (*Room, error) {
	now := h.now().UTC()
	code := dailyCode + now.Format(dailyDateFmt)
	if r := h.Get(code); r != nil {
		return r, nil
	}
	qs, err := h.src.Generate(GameMix, "", DailyRounds)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.rooms[code]; r != nil { // somebody else was faster
		return r, nil
	}
	r := newRoom(code, ModeDaily, GameMix, "", qs, now)
	h.rooms[code] = r
	h.dirty = true
	return r, nil
}

// JoinDaily seats a player. The name comes from our own lists, never from the
// player: everybody can see it.
func (r *Room) JoinDaily(name, avatar, playerID, invitedBy string, now time.Time) (*Player, error) {
	if len(r.Players) >= MaxDailyPlayers {
		// Make room: people who left in the middle a while ago.
		r.Players = slices.DeleteFunc(r.Players, func(p *Player) bool {
			return p.Phase != PhaseFinished && now.Sub(p.lastSeen) > dailyIdle
		})
		if len(r.Players) >= MaxDailyPlayers {
			return nil, ErrFull
		}
	}
	p := &Player{
		ID: randomHex(4), Token: randomHex(16), Name: name, Avatar: avatar,
		PlayerID: playerID, InvitedBy: invitedBy,
		JoinedAt: now, Answers: map[int]*Answer{}, Phase: PhaseReady, lastSeen: now,
	}
	r.Players = append(r.Players, p)
	r.notify(now)
	return p, nil
}

// DailyEnds is when the next challenge starts.
func (h *Hub) DailyEnds() time.Time {
	return h.now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
}

// PlayerByID finds the seat of a leaderboard player.
func (r *Room) PlayerByID(id string) *Player {
	if id == "" {
		return nil
	}
	for _, p := range r.Players {
		if p.PlayerID == id {
			return p
		}
	}
	return nil
}

func (r *Room) seat(id string) *Player {
	for _, p := range r.Players {
		if id != "" && p.ID == id {
			return p
		}
	}
	return nil
}

// PickRival chooses who p plays against: the first of ids (friends, best one
// first) who has finished, or anybody who has. Nobody yet: no rival.
func (r *Room) PickRival(p *Player, ids []string) {
	for _, id := range ids {
		if q := r.PlayerByID(id); q != nil && q != p && q.Phase == PhaseFinished {
			p.Rival = q.ID
			return
		}
	}
	var done []*Player
	for _, q := range r.Players {
		if q != p && q.Phase == PhaseFinished && q.Score > 0 {
			done = append(done, q)
		}
	}
	if len(done) > 0 {
		p.Rival = done[rand.Intn(len(done))].ID
	}
}

// Invited remembers who sent the link. Somebody who has already played gets the
// sender as the rival to compare with.
func (r *Room) Invited(p *Player, id string) {
	q := r.PlayerByID(id)
	if id == "" || q == p {
		return
	}
	if p.InvitedBy == "" {
		p.InvitedBy = id
	}
	if q != nil && q.Phase == PhaseFinished {
		p.Rival = q.ID
	}
}

// RivalView is the player to beat, as far as p has got: it never tells how the
// rival did in a round p hasn't answered.
type RivalView struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Score  int    `json:"score"`
}

func (r *Room) rivalView(p *Player) *RivalView {
	q := r.seat(p.Rival)
	if q == nil {
		return nil
	}
	v := &RivalView{Name: q.Name, Avatar: q.Avatar}
	for i, a := range q.Answers {
		if _, answered := p.Answers[i]; answered {
			v.Score += a.Points
		}
	}
	return v
}

// DailyRow is one finished player.
type DailyRow struct {
	Rank   int      `json:"rank"`
	ID     string   `json:"id"` // leaderboard id, empty for guests
	Name   string   `json:"name"`
	Avatar string   `json:"avatar"`
	Score  int      `json:"score"`
	Marks  []string `json:"marks"`
	IsYou  bool     `json:"isYou"`
}

// DailyResult is the state of today's challenge for one player.
type DailyResult struct {
	Rounds  int        `json:"rounds"`
	Players int        `json:"players"` // who finished
	Started bool       `json:"started"` // p has begun but not finished
	You     *DailyRow  `json:"you"`     // once p has finished
	Rival   *RivalView `json:"rival"`   // who p played against, once p has finished
	Friends []DailyRow `json:"friends"`
	Top     []DailyRow `json:"top"`
}

func (r *Room) marks(p *Player) []string {
	out := make([]string, len(r.Questions))
	for i := range out {
		out[i] = MarkWrong
		if a := p.Answers[i]; a != nil {
			switch {
			case a.Correct:
				out[i] = MarkRight
			case a.Points >= closePoints:
				out[i] = MarkClose
			}
		}
	}
	return out
}

// Daily builds the result list. p may be nil. Hold the lock.
func (r *Room) Daily(p *Player, friends []string) DailyResult {
	isFriend := map[string]bool{}
	for _, id := range friends {
		isFriend[id] = true
	}
	res := DailyResult{Rounds: len(r.Questions), Friends: []DailyRow{}, Top: []DailyRow{}}
	res.Started = p != nil && p.Phase != PhaseReady && p.Phase != PhaseFinished
	rank, last := 0, -1
	for _, q := range r.ranked() {
		if q.Phase != PhaseFinished {
			continue
		}
		res.Players++
		if q.Score != last {
			rank, last = res.Players, q.Score
		}
		you, friend := q == p, q.PlayerID != "" && isFriend[q.PlayerID]
		if !you && !friend && len(res.Top) >= dailyTop {
			continue
		}
		row := DailyRow{Rank: rank, ID: q.PlayerID, Name: q.Name, Avatar: q.Avatar, Score: q.Score, Marks: r.marks(q), IsYou: you}
		if len(res.Top) < dailyTop {
			res.Top = append(res.Top, row)
		}
		if you {
			mine := row
			res.You, res.Rival = &mine, r.rivalView(p)
		}
		if you || friend {
			// Among friends the place counts from the best of them.
			row.Rank = len(res.Friends) + 1
			if n := len(res.Friends); n > 0 && res.Friends[n-1].Score == row.Score {
				row.Rank = res.Friends[n-1].Rank
			}
			res.Friends = append(res.Friends, row)
		}
	}
	return res
}

// UpdatePlayer shows a leaderboard player's new nickname in the daily rooms. With
// forget the player is deleted: the result stays under a made-up name and
// nothing links to them any more.
func (h *Hub) UpdatePlayer(id, name, avatar string, forget bool) {
	for _, r := range h.snapshot() {
		if r.Mode != ModeDaily {
			continue
		}
		r.Lock()
		for _, p := range r.Players {
			if p.PlayerID == id {
				p.Name, p.Avatar = name, avatar
				if forget {
					p.PlayerID = ""
				}
			}
			if forget && p.InvitedBy == id {
				p.InvitedBy = ""
			}
		}
		r.Unlock()
	}
	h.MarkDirty()
}
