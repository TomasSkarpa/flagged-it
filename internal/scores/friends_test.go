package scores

import (
	"fmt"
	"testing"
)

func TestTargetsAndFriends(t *testing.T) {
	s := NewStore()
	add := func(best int) (string, Summary) {
		tok, sum, err := s.Create(s.Suggest(1)[0].Name)
		if err != nil {
			t.Fatal(err)
		}
		if best > 0 {
			if _, err := s.Record(tok, Result{Game: GameFlag, Points: best, Keys: []string{sum.ID}}); err != nil {
				t.Fatal(err)
			}
		}
		return tok, sum
	}
	names := func(token, game string) string {
		out := ""
		for _, g := range s.Targets(token, game) {
			out += fmt.Sprintf("%s %d, ", g.Kind, g.Points)
		}
		return out
	}
	want := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	me, my := add(50)
	want(names(me, GameFlag), "self 50, ")
	want(names(me, GameShape), "")
	add(40)
	add(50)
	add(90)
	want(names(me, GameFlag), "player 40, self 50, player 90, ")
	want(names("", GameFlag), "player 40, player 50, player 90, ")
	_, f := add(80)
	if err := s.Befriend(me, f.ID); err != nil {
		t.Fatal(err)
	}
	_ = s.Befriend(me, f.ID)
	_ = s.Befriend(me, my.ID)
	_ = s.Befriend(me, "nobody")
	want(names(me, GameFlag), "player 40, self 50, friend 80, player 90, ")
	for i := 1; i <= 30; i++ {
		add(100 + i)
	}
	ladder := s.Targets(me, GameFlag)
	if len(ladder) != maxTargets || ladder[len(ladder)-1].Points != 130 {
		t.Errorf("a long ladder: %+v", ladder)
	}
	rows, _ := s.Friends(me)
	if len(rows) != 2 || rows[0].ID != f.ID || rows[1].Rank != 2 {
		t.Errorf("friends: %+v", rows)
	}
	sum, _ := s.Me(me)
	total := 0
	for _, n := range sum.WeekDays {
		total += n
	}
	if total != 50 || sum.Friends != 1 {
		t.Errorf("summary: %+v", sum)
	}
}

func TestStrangersCannotPushFriendsOut(t *testing.T) {
	s := NewStore()
	me, my, _ := s.Create(s.Suggest(1)[0].Name)
	friend, _, _ := s.Create(s.Suggest(1)[0].Name)
	_ = s.Befriend(friend, my.ID)
	first := s.FriendIDs(me)
	for i := 0; i < maxFriends+5; i++ {
		tok, _, err := s.Create(s.Suggest(1)[0].Name)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.Befriend(tok, my.ID)
	}
	ids := s.FriendIDs(me)
	if len(ids) != maxFriends || ids[len(ids)-1] != first[0] {
		t.Errorf("%d friends, the first one is gone", len(ids))
	}
}
