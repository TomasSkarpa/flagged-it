package scores

import (
	"slices"
	"sort"
)

// Friends are made by playing through somebody's link: both sides get each
// other. All they see is the nickname and points, which are public anyway.

// Befriend links the player with friendID, both ways. Unknown ids are ignored.
func (s *Store) Befriend(token, friendID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return err
	}
	f := s.players[friendID]
	if f == nil || f == p || slices.Contains(p.Friends, f.ID) {
		return nil
	}
	p.addFriend(f.ID)
	f.addFriend(p.ID)
	s.dirty = true
	return nil
}

// addFriend forgets the oldest friend when the list is full.
func (p *Player) addFriend(id string) {
	if slices.Contains(p.Friends, id) {
		return
	}
	p.Friends = append(p.Friends, id)
	if len(p.Friends) > maxFriends {
		p.Friends = p.Friends[len(p.Friends)-maxFriends:]
	}
}

// FriendIDs returns the public ids of the player's friends, latest first.
func (s *Store) FriendIDs(token string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return nil
	}
	ids := slices.Clone(p.Friends)
	slices.Reverse(ids)
	return ids
}

// Friends returns the player and their friends by points this week, also those
// who haven't played yet.
func (s *Store) Friends(token string) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return nil, err
	}
	week := weekKey(s.now())
	rows := []Row{}
	for _, id := range append([]string{p.ID}, p.Friends...) {
		if f := s.players[id]; f != nil {
			rows = append(rows, Row{ID: f.ID, Name: f.Name, Avatar: f.Avatar, Points: f.points(PeriodWeek, "", week), reached: f.ReachedAt})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Points != rows[j].Points {
			return rows[i].Points > rows[j].Points
		}
		return rows[i].reached.Before(rows[j].reached)
	})
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].Points == rows[i-1].Points {
			rows[i].Rank = rows[i-1].Rank
		}
	}
	return rows, nil
}

// Target is a score to beat in one game.
type Target struct {
	Kind   string `json:"kind"` // friend, self or player
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Points int    `json:"points"`
}

// Kinds of targets, the most interesting first.
const (
	TargetFriend = "friend"
	TargetSelf   = "self"
	TargetPlayer = "player"

	maxTargets = 8
)

// Targets is the ladder a player climbs during a game: best scores of others,
// lowest first, one name for each score. Friends and the player's own best are
// always in it; of the rest only a few, spread evenly.
func (s *Store) Targets(token, game string) []Target {
	s.mu.Lock()
	defer s.mu.Unlock()
	me, _ := s.player(token)
	byPoints := map[int]Target{}
	rank := map[string]int{TargetFriend: 0, TargetSelf: 1, TargetPlayer: 2}
	for _, p := range s.players {
		g := p.Games[game]
		if g == nil || g.Best <= 0 {
			continue
		}
		t := Target{Kind: TargetPlayer, Name: p.Name, Avatar: p.Avatar, Points: g.Best}
		if p == me {
			t.Kind = TargetSelf
		} else if me != nil && slices.Contains(me.Friends, p.ID) {
			t.Kind = TargetFriend
		}
		old, taken := byPoints[t.Points]
		if !taken || rank[t.Kind] < rank[old.Kind] || (t.Kind == old.Kind && t.Name < old.Name) {
			byPoints[t.Points] = t
		}
	}
	var keep, rest []Target
	for _, t := range byPoints {
		if t.Kind == TargetPlayer {
			rest = append(rest, t)
		} else {
			keep = append(keep, t)
		}
	}
	lowFirst := func(a, b Target) int { return a.Points - b.Points }
	slices.SortFunc(rest, lowFirst)
	n := min(len(rest), max(2, maxTargets-len(keep)))
	for i := range n {
		// The last one is always the best score of all.
		keep = append(keep, rest[(i+1)*len(rest)/n-1])
	}
	slices.SortFunc(keep, lowFirst)
	return keep
}

// Nick returns the nickname behind a public id.
func (s *Store) Nick(id string) (Nick, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[id]
	if p == nil {
		return Nick{}, false
	}
	return Nick{Name: p.Name, Avatar: p.Avatar}, true
}
