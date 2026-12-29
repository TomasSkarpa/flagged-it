package scores

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	fileName     = "leaderboard.json"
	backupPrefix = "leaderboard-"
	keepBackups  = 14
	saveEvery    = 5 * time.Second
	backupEvery  = time.Hour // one file a day, refreshed this often
)

var errDamaged = errors.New("damaged file")

type fileData struct {
	Version int              `json:"version"`
	Players []*Player        `json:"players"`
	Claims  map[string]claim `json:"claims"`
}

// Open loads the leaderboard from dir. A damaged file is kept aside and the
// newest good daily backup is used instead. Without a folder, or when the file
// can't be read, it fails: an empty leaderboard would make browsers forget
// their players.
func Open(dir string) (*Store, error) {
	s := NewStore()
	if dir == "" {
		return nil, errors.New("scores: no writable data folder")
	}
	s.dir = dir
	path := filepath.Join(dir, fileName)
	d, err := readFile(path)
	switch {
	case err == nil:
		s.fill(d)
	case os.IsNotExist(err):
		// First start.
	case !errors.Is(err, errDamaged):
		return nil, err
	default:
		aside := fmt.Sprintf("%s.broken-%d", path, time.Now().Unix())
		log.Printf("scores: %s is damaged (%v), moving it to %s", path, err, aside)
		if err := os.Rename(path, aside); err != nil {
			return nil, fmt.Errorf("scores: could not set the damaged file aside: %w", err)
		}
		for _, b := range backups(dir) {
			if d, err := readFile(b); err == nil {
				log.Printf("scores: using backup %s", b)
				s.fill(d)
				s.dirty = true
				break
			}
		}
	}
	log.Printf("scores: %d players, saving to %s", len(s.players), path)
	return s, nil
}

func readFile(path string) (*fileData, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d fileData
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("%w: %v", errDamaged, err)
	}
	if d.Version != 1 {
		return nil, fmt.Errorf("%w: unknown version %d", errDamaged, d.Version)
	}
	return &d, nil
}

func (s *Store) fill(d *fileData) {
	now := s.now()
	for _, p := range d.Players {
		if p == nil || p.ID == "" || p.TokenHash == "" {
			continue
		}
		last := p.LastPlayed
		if last.IsZero() {
			last = p.CreatedAt
		}
		if now.Sub(last) > inactiveTTL || p.neverPlayed(now) {
			s.dirty = true
			continue
		}
		if p.Games == nil {
			p.Games = map[string]*GameStat{}
		}
		if p.WeekPoints == nil {
			p.WeekPoints = map[string]int{}
		}
		s.add(p)
	}
	for k, c := range d.Claims {
		s.claims[k] = c
	}
}

// backups lists daily backups, newest first.
func backups(dir string) []string {
	all, _ := filepath.Glob(filepath.Join(dir, backupPrefix+"*.json"))
	sort.Sort(sort.Reverse(sort.StringSlice(all)))
	return all
}

// Save writes the leaderboard to disk if anything changed.
func (s *Store) Save() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.Lock()
	if s.dir == "" || !s.dirty {
		s.mu.Unlock()
		return nil
	}
	now := s.now()
	s.prune(now)
	for k, c := range s.claims {
		if now.Sub(c.At) > claimTTL {
			delete(s.claims, k)
		}
	}
	d := fileData{Version: 1, Players: make([]*Player, 0, len(s.players)), Claims: s.claims}
	for _, p := range s.players {
		d.Players = append(d.Players, p)
	}
	b, err := json.Marshal(d)
	s.dirty = false
	s.mu.Unlock()

	if err == nil {
		err = s.write(b, now)
	}
	if err != nil {
		s.mu.Lock()
		s.dirty = true // try again next time
		s.mu.Unlock()
		return fmt.Errorf("scores: save failed: %w", err)
	}
	return nil
}

func (s *Store) write(b []byte, now time.Time) error {
	path := filepath.Join(s.dir, fileName)
	if err := writeAtomic(path, b); err != nil {
		return err
	}
	day := filepath.Join(s.dir, backupPrefix+now.UTC().Format(dayFormat)+".json")
	if st, err := os.Stat(day); err != nil || now.Sub(st.ModTime()) > backupEvery {
		if err := writeAtomic(day, b); err != nil {
			log.Printf("scores: daily backup failed: %v", err)
		}
		if old := backups(s.dir); len(old) > keepBackups {
			for _, f := range old[keepBackups:] {
				if strings.HasPrefix(filepath.Base(f), backupPrefix) {
					_ = os.Remove(f)
				}
			}
		}
	}
	return nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Run saves changes in the background until stop is closed.
func (s *Store) Run(stop <-chan struct{}) {
	t := time.NewTicker(saveEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if err := s.Save(); err != nil {
				log.Print(err)
			}
		}
	}
}
