package scores

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Wednesday, so there are days on both sides within the week.
var wednesday = time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)

func testStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, now := NewStore(), wednesday
	s.now = func() time.Time { return now }
	return s, &now
}

func newPlayer(t *testing.T, s *Store) (string, Summary) {
	t.Helper()
	token, sum, err := s.Create(s.Suggest(1)[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	return token, sum
}

var gameNo int

func play(t *testing.T, s *Store, token, game string, points int) Outcome {
	t.Helper()
	gameNo++
	out, err := s.Record(token, Result{Game: game, Points: points, Keys: []string{"k" + strconv.Itoa(gameNo)}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNicknamesComeFromOurListsOnly(t *testing.T) {
	s, _ := testStore(t)
	for _, bad := range []string{"", "Tom Novak", "<script>", strings.Repeat("a", 5000)} {
		if _, _, err := s.Create(bad); !errors.Is(err, ErrBadName) {
			t.Errorf("name %q: got %v, want ErrBadName", bad, err)
		}
	}
	name := s.Suggest(1)[0].Name
	_, a, err := s.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := s.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name == b.Name || !strings.HasPrefix(b.Name, a.Name) {
		t.Errorf("taken nickname should get a number: %q, %q", a.Name, b.Name)
	}
}

func TestSameGameCountsOnce(t *testing.T) {
	s, _ := testStore(t)
	a, _ := newPlayer(t, s)
	b, _ := newPlayer(t, s)
	r := Result{Game: GameFlag, Points: 80, Keys: []string{"flag:1"}}
	if out, err := s.Record(a, r); err != nil || out.AlreadySaved || out.Player.Points != 80 {
		t.Fatalf("first save: %+v %v", out, err)
	}
	if out, err := s.Record(a, r); err != nil || !out.AlreadySaved || out.Player.Points != 80 {
		t.Fatalf("second save: %+v %v", out, err)
	}
	if _, err := s.Record(b, r); !errors.Is(err, ErrClaimed) {
		t.Fatalf("another player: got %v, want ErrClaimed", err)
	}
}

func TestChallengeCountsOncePerPlayer(t *testing.T) {
	s, _ := testStore(t)
	a, _ := newPlayer(t, s)
	b, _ := newPlayer(t, s)
	save := func(tok, seat string) Outcome {
		out, err := s.Record(tok, Result{Game: GameParty, Points: 50, Keys: []string{seat}, OnceKey: "party:ABCD"})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	save(a, "seat1")
	if out := save(a, "seat2"); !out.AlreadySaved || out.Player.Points != 50 {
		t.Errorf("same challenge from a second seat paid again: %+v", out)
	}
	if out := save(b, "seat3"); out.AlreadySaved || out.Player.Points != 50 {
		t.Errorf("a friend should get points for the same challenge: %+v", out)
	}
}

func TestWeekResetsAndTotalStays(t *testing.T) {
	s, now := testStore(t)
	a, sum := newPlayer(t, s)
	play(t, s, a, GameFlag, 100)
	*now = now.AddDate(0, 0, 7)
	if me, _ := s.Me(a); me.WeekPoints != 0 || me.WeekRank != 0 || me.Points != 100 {
		t.Errorf("after a week: %+v", me)
	}
	if b, _ := s.Board(PeriodWeek, "", sum.ID, 10); len(b.Rows) != 0 || b.Me != nil {
		t.Errorf("weekly board should be empty: %+v", b)
	}
	if b, _ := s.Board(PeriodAll, "", sum.ID, 10); len(b.Rows) != 1 || b.Me == nil || b.Me.Points != 100 {
		t.Errorf("all-time board: %+v", b)
	}
	if out := play(t, s, a, GameFlag, 30); out.Player.WeekPoints != 30 || out.Player.Points != 130 {
		t.Errorf("new week: %+v", out.Player)
	}
}

func TestNextWeekIsMonday(t *testing.T) {
	for d := 0; d < 14; d++ {
		at := wednesday.AddDate(0, 0, d)
		n := nextWeek(at)
		if n.Weekday() != time.Monday || !n.After(at) || n.Sub(at) > 7*24*time.Hour {
			t.Errorf("nextWeek(%s) = %s", at, n)
		}
		if weekKey(n) == weekKey(at) || weekKey(n.Add(-time.Second)) != weekKey(at) {
			t.Errorf("weekKey does not change exactly at %s", n)
		}
	}
}

func TestStreak(t *testing.T) {
	s, now := testStore(t)
	a, _ := newPlayer(t, s)
	for day := 1; day <= 3; day++ {
		play(t, s, a, GameFlag, 10)
		if out := play(t, s, a, GameFlag, 10); out.Player.Streak != day {
			t.Fatalf("day %d: streak %d", day, out.Player.Streak)
		}
		*now = now.AddDate(0, 0, 1)
	}
	if me, _ := s.Me(a); me.Streak != 3 || me.PlayedDay {
		t.Errorf("next morning: %+v", me)
	}
	*now = now.AddDate(0, 0, 1)
	if me, _ := s.Me(a); me.Streak != 0 {
		t.Errorf("after a missed day the streak is %d", me.Streak)
	}
	if out := play(t, s, a, GameFlag, 10); out.Player.Streak != 1 {
		t.Errorf("restart: streak %d", out.Player.Streak)
	}
}

func TestStreakFarFromUTC(t *testing.T) {
	s, now := testStore(t)
	a, _ := newPlayer(t, s)
	*now = time.Date(2026, 11, 9, 23, 30, 0, 0, time.UTC) // Monday 18:30 in New York
	play(t, s, a, GameFlag, 10)
	*now = time.Date(2026, 11, 11, 0, 30, 0, 0, time.UTC) // Tuesday 19:30 there
	if out := play(t, s, a, GameFlag, 10); out.Player.Streak != 2 {
		t.Errorf("streak %d, want 2", out.Player.Streak)
	}
}

func TestUnusedNicknamesAreFreed(t *testing.T) {
	s, now := testStore(t)
	idle, _ := newPlayer(t, s)
	active, _ := newPlayer(t, s)
	play(t, s, active, GameFlag, 10)
	*now = now.AddDate(0, 0, 3)
	s.prune(*now)
	if _, err := s.Me(idle); err != ErrNoPlayer {
		t.Error("an unused nickname stayed")
	}
	if _, err := s.Me(active); err != nil {
		t.Error("a real player was removed")
	}
}

func TestUnreadableStorageIsNotAnEmptyBoard(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("opened without a folder")
	}
	dir := t.TempDir()
	// A folder in place of the file: exists, but can't be read.
	if err := os.Mkdir(filepath.Join(dir, fileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Error("opened an unreadable file")
	}
	if _, err := os.Stat(filepath.Join(dir, fileName)); err != nil {
		t.Error("the file was moved away")
	}
}

func TestRankingAndToNext(t *testing.T) {
	s, now := testStore(t)
	a, _ := newPlayer(t, s)
	b, bs := newPlayer(t, s)
	c, _ := newPlayer(t, s)
	d, _ := newPlayer(t, s)
	play(t, s, a, GameFlag, 100)
	*now = now.Add(time.Minute)
	play(t, s, b, GameFlag, 60)
	*now = now.Add(time.Minute)
	play(t, s, c, GameShape, 60)
	play(t, s, d, GameShape, 10)

	board, _ := s.Board(PeriodWeek, "", bs.ID, 2)
	if len(board.Rows) != 2 || board.Players != 4 || board.Me == nil || board.Me.Rank != 2 {
		t.Fatalf("board: %+v", board)
	}
	want := []struct {
		token        string
		rank, toNext int
	}{{a, 1, 0}, {b, 2, 41}, {c, 2, 41}, {d, 4, 51}}
	for i, w := range want {
		if me, _ := s.Me(w.token); me.WeekRank != w.rank || me.ToNext != w.toNext {
			t.Errorf("player %d: rank %d toNext %d, want %d and %d", i, me.WeekRank, me.ToNext, w.rank, w.toNext)
		}
	}
	if g, _ := s.Board(PeriodWeek, GameShape, "", 10); len(g.Rows) != 2 {
		t.Errorf("shape board: %+v", g.Rows)
	}
	if _, err := s.Board(PeriodWeek, "nope", "", 10); !errors.Is(err, ErrBadGame) {
		t.Errorf("unknown game: %v", err)
	}
}

func TestBadges(t *testing.T) {
	s, _ := testStore(t)
	a, _ := newPlayer(t, s)
	if out := play(t, s, a, GameFlag, 0); strings.Join(out.NewBadges, ",") != BadgeFirstGame {
		t.Errorf("first game: %v", out.NewBadges)
	}
	play(t, s, a, GameShape, 10)
	play(t, s, a, GameCapital, 10)
	play(t, s, a, GameParty, 10)
	if out := play(t, s, a, GameFacts, 10); len(out.NewBadges) != 0 {
		t.Errorf("four solo games: %v", out.NewBadges)
	}
	if out := play(t, s, a, GameHangman, 10); strings.Join(out.NewBadges, ",") != BadgeExplorer {
		t.Errorf("five solo games: %v", out.NewBadges)
	}
	if out := play(t, s, a, GameFlag, 500); strings.Join(out.NewBadges, ",") != BadgePoints500 || !out.NewBest {
		t.Errorf("500 points: %+v", out)
	}
}

func TestDailyLimit(t *testing.T) {
	s, now := testStore(t)
	a, _ := newPlayer(t, s)
	for i := 0; i < maxGamesADay; i++ {
		play(t, s, a, GameFlag, 1)
	}
	if _, err := s.Record(a, Result{Game: GameFlag, Points: 1, Keys: []string{"extra"}}); !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("got %v, want ErrDailyLimit", err)
	}
	*now = now.AddDate(0, 0, 1)
	play(t, s, a, GameFlag, 1)
}

func TestDeleteRemovesPlayer(t *testing.T) {
	s, _ := testStore(t)
	a, sum := newPlayer(t, s)
	play(t, s, a, GameFlag, 10)
	if err := s.Delete(a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Me(a); !errors.Is(err, ErrNoPlayer) {
		t.Errorf("token still works: %v", err)
	}
	if b, _ := s.Board(PeriodAll, "", sum.ID, 10); b.Players != 0 || b.Me != nil {
		t.Errorf("still on the board: %+v", b)
	}
	if _, sum2, err := s.Create(sum.Name); err != nil || sum2.Name != sum.Name {
		t.Errorf("nickname not free again: %+v %v", sum2, err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := newPlayer(t, s)
	r := Result{Game: GameFlag, Points: 70, Keys: []string{"flag:x"}}
	if _, err := s.Record(a, r); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, fileName))
	if strings.Contains(string(raw), a) {
		t.Error("the secret token was written to disk")
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := s2.Record(a, r); err != nil || !out.AlreadySaved || out.Player.Points != 70 {
		t.Errorf("after a restart: %+v %v", out, err)
	}

	// A damaged file falls back to the daily backup and is kept aside.
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	s3, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if me, err := s3.Me(a); err != nil || me.Points != 70 {
		t.Errorf("from backup: %+v %v", me, err)
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "*.broken-*")); len(kept) != 1 {
		t.Errorf("damaged file was not kept: %v", kept)
	}
}
