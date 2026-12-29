// Package scores keeps players, their points and the leaderboard.
//
// Everything lives in memory and is written to one JSON file. Players have no
// account: they get a secret token that stays in their browser. We store only a
// hash of it, a picked nickname and points. No e-mail, no IP, no real name.
package scores

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"
)

// Game ids used for points. They match the ids used by the web app.
const (
	GameFlag        = "flag"
	GameFlagColor   = "flag-color"
	GameShape       = "shape"
	GameCapital     = "capital"
	GameHigherLower = "higher-lower"
	GameHangman     = "hangman"
	GameWorldle     = "worldle"
	GameFacts       = "facts"
	GameParty       = "party"
	GameDaily       = "daily"
)

var games = map[string]bool{
	GameFlag: true, GameFlagColor: true, GameShape: true, GameCapital: true,
	GameHigherLower: true, GameHangman: true, GameWorldle: true, GameFacts: true,
	GameParty: true, GameDaily: true,
}

// ValidGame reports whether id is a game that earns points.
func ValidGame(id string) bool { return games[id] }

// Badge ids. The order is the order they are shown in.
const (
	BadgeFirstGame = "first_game"
	BadgePerfect   = "perfect"
	BadgeExplorer  = "explorer"
	BadgeFriends   = "friends"
	BadgeStreak3   = "streak_3"
	BadgeStreak7   = "streak_7"
	BadgePoints500 = "points_500"
	BadgePoints2k  = "points_2000"
)

const (
	explorerGames = 5
	maxPlayers    = 50000
	maxFriends    = 200
	maxGamesADay  = 150 // far above real play; stops scripts from farming points
	claimTTL      = 8 * 24 * time.Hour
	inactiveTTL   = 400 * 24 * time.Hour
	unusedTTL     = 48 * time.Hour // nickname picked, nothing played
	pruneEvery    = 10 * time.Minute
	streakGap     = 36 * time.Hour
	dayFormat     = "2006-01-02"
)

var (
	ErrNoPlayer    = errors.New("player not found")
	ErrBadName     = errors.New("invalid nickname")
	ErrFull        = errors.New("too many players")
	ErrBadGame     = errors.New("unknown game")
	ErrClaimed     = errors.New("these points were already saved by someone else")
	ErrDailyLimit  = errors.New("too many games today")
	ErrUnavailable = errors.New("leaderboard is not available")
)

// GameStat is what a player did in one game.
type GameStat struct {
	Points int `json:"points"`
	Plays  int `json:"plays"`
	Best   int `json:"best"`
}

// Player as stored on disk.
type Player struct {
	ID         string               `json:"id"`
	TokenHash  string               `json:"tokenHash"`
	Name       string               `json:"name"`
	Avatar     string               `json:"avatar"`
	CreatedAt  time.Time            `json:"createdAt"`
	LastPlayed time.Time            `json:"lastPlayed"`
	Points     int                  `json:"points"`
	Games      map[string]*GameStat `json:"games"`
	Week       string               `json:"week"`       // week the two fields below belong to
	WeekPoints map[string]int       `json:"weekPoints"` // by game
	ReachedAt  time.Time            `json:"reachedAt"`  // last time points went up; breaks ties
	Day        string               `json:"day"`        // last day played
	DayGames   int                  `json:"dayGames"`
	Streak     int                  `json:"streak"`
	BestStreak int                  `json:"bestStreak"`
	Badges     []string             `json:"badges"`
	WeekDays   []int                `json:"weekDays,omitempty"` // points by day, Monday first
	Friends    []string             `json:"friends,omitempty"`  // ids; both sides have each other
}

type claim struct {
	PlayerID string    `json:"playerId"`
	At       time.Time `json:"at"`
}

// Store holds all players. Its methods are safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	players map[string]*Player // by id
	byToken map[string]*Player // by token hash
	names   map[string]bool
	claims  map[string]claim
	now     func() time.Time

	dir    string
	dirty  bool
	pruned time.Time // when prune last ran
	// saveMu keeps two saves from writing the same file at once.
	saveMu sync.Mutex
}

// NewStore returns an empty store that lives in memory only.
func NewStore() *Store {
	return &Store{
		players: map[string]*Player{}, byToken: map[string]*Player{},
		names: map[string]bool{}, claims: map[string]claim{}, now: time.Now,
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no secure randomness: never hand out guessable tokens
	}
	return hex.EncodeToString(b)
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Weeks run Monday to Sunday, in UTC.
func weekKey(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

func nextWeek(t time.Time) time.Time {
	t = t.UTC()
	days := (8 - int(t.Weekday())) % 7
	if days == 0 {
		days = 7
	}
	return time.Date(t.Year(), t.Month(), t.Day()+days, 0, 0, 0, 0, time.UTC)
}

// Suggest returns n different nicknames nobody has yet.
func (s *Store) Suggest(n int) []Nick {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Nick, 0, n)
	seen := map[string]bool{}
	for tries := 0; len(out) < n && tries < n*20; tries++ {
		k := s.freeNick(randomNick())
		if !seen[k.Name] {
			seen[k.Name] = true
			out = append(out, k)
		}
	}
	return out
}

// freeNick adds a number when the nickname is taken.
func (s *Store) freeNick(k Nick) Nick {
	base := k.Name
	for i := 2; s.names[k.Name]; i++ {
		k.Name = fmt.Sprintf("%s %d", base, i)
	}
	return k
}

// claimName checks name and returns a free version of it.
func (s *Store) claimName(name string) (Nick, error) {
	if _, ok := parseNick(name); !ok {
		return Nick{}, ErrBadName
	}
	// We pick the number, not the player: "Turbo Panda 69" can't be ordered.
	k, ok := parseNick(plainName(name))
	if !ok {
		return Nick{}, ErrBadName
	}
	return s.freeNick(k), nil
}

func plainName(name string) string {
	n := 0
	for i, r := range name {
		if r == ' ' {
			if n++; n == 2 {
				return name[:i]
			}
		}
	}
	return name
}

// Create adds a player and returns the secret token for their browser.
func (s *Store) Create(name string) (token string, sum Summary, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.players) >= maxPlayers {
		s.prune(s.now())
	}
	if len(s.players) >= maxPlayers {
		return "", Summary{}, ErrFull
	}
	k, err := s.claimName(name)
	if err != nil {
		return "", Summary{}, err
	}
	token = randomHex(24)
	p := &Player{
		ID: randomHex(6), TokenHash: hashToken(token), Name: k.Name, Avatar: k.Avatar,
		CreatedAt: s.now().UTC(), Games: map[string]*GameStat{}, WeekPoints: map[string]int{},
	}
	s.add(p)
	s.dirty = true
	return token, s.summary(p), nil
}

func (s *Store) add(p *Player) {
	s.players[p.ID] = p
	s.byToken[p.TokenHash] = p
	s.names[p.Name] = true
}

func (s *Store) remove(p *Player) {
	delete(s.players, p.ID)
	delete(s.byToken, p.TokenHash)
	delete(s.names, p.Name)
}

func (p *Player) neverPlayed(now time.Time) bool {
	return p.LastPlayed.IsZero() && now.Sub(p.CreatedAt) > unusedTTL
}

// prune frees nicknames that were picked but never used.
func (s *Store) prune(now time.Time) {
	if now.Sub(s.pruned) < pruneEvery {
		return
	}
	s.pruned = now
	for _, p := range s.players {
		if p.neverPlayed(now) {
			s.remove(p)
			s.dirty = true
		}
	}
}

func (s *Store) player(token string) (*Player, error) {
	if token == "" {
		return nil, ErrNoPlayer
	}
	p := s.byToken[hashToken(token)]
	if p == nil {
		return nil, ErrNoPlayer
	}
	return p, nil
}

// Rename gives the player another nickname from the lists.
func (s *Store) Rename(token, name string) (Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return Summary{}, err
	}
	if name == p.Name {
		return s.summary(p), nil
	}
	k, err := s.claimName(name)
	if err != nil {
		return Summary{}, err
	}
	delete(s.names, p.Name)
	p.Name, p.Avatar = k.Name, k.Avatar
	s.names[p.Name] = true
	s.dirty = true
	return s.summary(p), nil
}

// Delete removes the player and everything we know about them.
func (s *Store) Delete(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return err
	}
	s.remove(p)
	for _, id := range p.Friends {
		if f := s.players[id]; f != nil {
			f.Friends = slices.DeleteFunc(f.Friends, func(x string) bool { return x == p.ID })
		}
	}
	for k, c := range s.claims {
		if c.PlayerID == p.ID {
			c.PlayerID = "" // still used up, but no longer linked to anyone
			s.claims[k] = c
		}
	}
	s.dirty = true
	return nil
}

// Me returns the player's own summary.
func (s *Store) Me(token string) (Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return Summary{}, err
	}
	return s.summary(p), nil
}

// Result is one finished game.
type Result struct {
	Game    string
	Points  int
	Perfect bool
	// Keys identify the game that was played. If any of them was used before,
	// the points don't count again.
	Keys []string
	// OnceKey, if set, can be used once by each player (a shared challenge).
	OnceKey string
	// Friends is true when somebody else played too.
	Friends bool
}

// Outcome of saving a result.
type Outcome struct {
	AlreadySaved bool     `json:"alreadySaved"`
	NewBest      bool     `json:"newBest"`
	NewBadges    []string `json:"newBadges"`
	Player       Summary  `json:"player"`
}

// Record adds a finished game to the player. Sending the same game twice is
// harmless: the second call returns AlreadySaved.
func (s *Store) Record(token string, r Result) (Outcome, error) {
	if !ValidGame(r.Game) || r.Points < 0 || len(r.Keys) == 0 {
		return Outcome{}, ErrBadGame
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(token)
	if err != nil {
		return Outcome{}, err
	}
	if r.OnceKey != "" {
		r.Keys = append(append([]string{}, r.Keys...), r.OnceKey+":"+p.ID)
	}
	for _, k := range r.Keys {
		if c, used := s.claims[k]; used {
			if c.PlayerID != p.ID {
				return Outcome{}, ErrClaimed
			}
			return Outcome{AlreadySaved: true, NewBadges: []string{}, Player: s.summary(p)}, nil
		}
	}

	now := s.now().UTC()
	today := now.Format(dayFormat)
	if p.Day == today && p.DayGames >= maxGamesADay {
		return Outcome{}, ErrDailyLimit
	}
	for _, k := range r.Keys {
		s.claims[k] = claim{PlayerID: p.ID, At: now}
	}

	switch {
	case p.Day == today:
		p.DayGames++
	case p.streakAlive(now):
		p.Streak++
		p.DayGames = 1
	default:
		p.Streak = 1
		p.DayGames = 1
	}
	p.Day = today
	if p.Streak > p.BestStreak {
		p.BestStreak = p.Streak
	}

	if w := weekKey(now); p.Week != w {
		p.Week = w
		p.WeekPoints = map[string]int{}
		p.WeekDays = nil
	}
	if len(p.WeekDays) != 7 {
		p.WeekDays = make([]int, 7)
	}
	p.WeekDays[(int(now.Weekday())+6)%7] += r.Points
	g := p.Games[r.Game]
	if g == nil {
		g = &GameStat{}
		p.Games[r.Game] = g
	}
	out := Outcome{NewBest: g.Plays > 0 && r.Points > g.Best}
	g.Plays++
	g.Points += r.Points
	if r.Points > g.Best {
		g.Best = r.Points
	}
	p.Points += r.Points
	p.WeekPoints[r.Game] += r.Points
	p.LastPlayed = now
	if r.Points > 0 {
		p.ReachedAt = now
	}

	out.NewBadges = p.award(r)
	s.dirty = true
	out.Player = s.summary(p)
	return out, nil
}

// streakAlive reports whether playing now keeps the streak. Days are in UTC, so
// for evening players far from it one of their days can fall between two of
// ours; the hours since the last game cover that.
func (p *Player) streakAlive(now time.Time) bool {
	return p.Day == now.Format(dayFormat) || p.Day == now.AddDate(0, 0, -1).Format(dayFormat) ||
		(!p.LastPlayed.IsZero() && now.Sub(p.LastPlayed) < streakGap)
}

// award adds the badges the player has just earned and returns them.
func (p *Player) award(r Result) []string {
	solo := 0
	for id := range p.Games {
		if id != GameParty && id != GameDaily {
			solo++
		}
	}
	earned := []struct {
		id string
		ok bool
	}{
		{BadgeFirstGame, true},
		{BadgePerfect, r.Perfect},
		{BadgeExplorer, solo >= explorerGames},
		{BadgeFriends, r.Friends},
		{BadgeStreak3, p.Streak >= 3},
		{BadgeStreak7, p.Streak >= 7},
		{BadgePoints500, p.Points >= 500},
		{BadgePoints2k, p.Points >= 2000},
	}
	added := []string{}
	for _, b := range earned {
		if b.ok && !p.hasBadge(b.id) {
			p.Badges = append(p.Badges, b.id)
			added = append(added, b.id)
		}
	}
	return added
}

func (p *Player) hasBadge(id string) bool {
	for _, b := range p.Badges {
		if b == id {
			return true
		}
	}
	return false
}

// Summary is what a player sees about themselves.
type Summary struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Avatar     string              `json:"avatar"`
	Points     int                 `json:"points"`
	WeekPoints int                 `json:"weekPoints"`
	WeekRank   int                 `json:"weekRank"`  // 0 = no points this week
	ToNext     int                 `json:"toNext"`    // points needed to pass the next player this week
	Streak     int                 `json:"streak"`    // days in a row, 0 when broken
	PlayedDay  bool                `json:"playedDay"` // already played today
	Plays      int                 `json:"plays"`
	Games      map[string]GameStat `json:"games"`
	Badges     []string            `json:"badges"`
	WeekDays   []int               `json:"weekDays"` // points by day, Monday first
	Friends    int                 `json:"friends"`
}

func (s *Store) summary(p *Player) Summary {
	now := s.now().UTC()
	today := now.Format(dayFormat)
	sum := Summary{
		ID: p.ID, Name: p.Name, Avatar: p.Avatar, Points: p.Points,
		WeekPoints: p.points(PeriodWeek, "", weekKey(now)),
		PlayedDay:  p.Day == today,
		Games:      make(map[string]GameStat, len(p.Games)),
		Badges:     append([]string{}, p.Badges...),
		WeekDays:   make([]int, 7),
	}
	if p.Week == weekKey(now) {
		copy(sum.WeekDays, p.WeekDays)
	}
	for _, id := range p.Friends {
		if s.players[id] != nil {
			sum.Friends++
		}
	}
	if p.streakAlive(now) {
		sum.Streak = p.Streak
	}
	for id, g := range p.Games {
		sum.Games[id] = *g
		sum.Plays += g.Plays
	}
	if sum.WeekPoints > 0 {
		rows := s.ranked(PeriodWeek, "")
		for _, r := range rows {
			if r.ID == p.ID {
				sum.WeekRank = r.Rank
				break
			}
			if r.Points > sum.WeekPoints { // skip players with the same points
				sum.ToNext = r.Points - sum.WeekPoints + 1
			}
		}
		if sum.WeekRank == 1 {
			sum.ToNext = 0
		}
	}
	return sum
}

// Period of a leaderboard.
type Period string

const (
	PeriodWeek Period = "week"
	PeriodAll  Period = "all"
)

func (p *Player) points(period Period, game, week string) int {
	if period == PeriodAll {
		if game == "" {
			return p.Points
		}
		if g := p.Games[game]; g != nil {
			return g.Points
		}
		return 0
	}
	if p.Week != week {
		return 0
	}
	if game != "" {
		return p.WeekPoints[game]
	}
	sum := 0
	for _, n := range p.WeekPoints {
		sum += n
	}
	return sum
}

// Row of the leaderboard.
type Row struct {
	Rank   int    `json:"rank"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Points int    `json:"points"`

	reached time.Time
}

// ranked returns everyone with points, best first. Equal points share a rank;
// whoever got there first is listed first.
func (s *Store) ranked(period Period, game string) []Row {
	week := weekKey(s.now())
	rows := make([]Row, 0, len(s.players))
	for _, p := range s.players {
		if n := p.points(period, game, week); n > 0 {
			rows = append(rows, Row{ID: p.ID, Name: p.Name, Avatar: p.Avatar, Points: n, reached: p.ReachedAt})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Points != b.Points {
			return a.Points > b.Points
		}
		if !a.reached.Equal(b.reached) {
			return a.reached.Before(b.reached)
		}
		return a.ID < b.ID
	})
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].Points == rows[i-1].Points {
			rows[i].Rank = rows[i-1].Rank
		}
	}
	return rows
}

// Board is one leaderboard page.
type Board struct {
	Period   Period    `json:"period"`
	Game     string    `json:"game"`
	Rows     []Row     `json:"rows"`
	Me       *Row      `json:"me"` // set when the player has points, even outside Rows
	Players  int       `json:"players"`
	ResetsAt time.Time `json:"resetsAt"` // when the weekly board starts again
}

// Board returns the top rows, plus the row of player me (a public id).
func (s *Store) Board(period Period, game, me string, limit int) (Board, error) {
	if game != "" && !ValidGame(game) {
		return Board{}, ErrBadGame
	}
	if period != PeriodAll {
		period = PeriodWeek
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.ranked(period, game)
	b := Board{Period: period, Game: game, Players: len(rows), ResetsAt: nextWeek(s.now())}
	for i := range rows {
		if me != "" && rows[i].ID == me {
			r := rows[i]
			b.Me = &r
			break
		}
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	b.Rows = rows
	return b, nil
}
