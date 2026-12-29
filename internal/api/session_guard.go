package api

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// Solo game sessions live in plain maps. Every request for one game runs under
// that game's lock, so map access and session updates never race. The sweeper
// takes the same lock to drop sessions older than sessionMaxAge.

const (
	sessionMaxAge     = 2 * time.Hour
	sessionSweepEvery = 5 * time.Minute
	maxSessions       = 20000 // per game
)

var (
	flagGameLock        sync.Mutex
	shapeGameLock       sync.Mutex
	capitalGameLock     sync.Mutex
	higherLowerGameLock sync.Mutex
	worldleGameLock     sync.Mutex
	factsGameLock       sync.Mutex
	flagColorGameLock   sync.Mutex
)

const maxBody = 64 << 10

// serialize runs h while holding mu. The body is read before and the reply is
// sent after, so one slow connection can't hold up everybody else's game.
func serialize(mu *sync.Mutex, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		reply := &bufferedReply{header: w.Header(), status: http.StatusOK}
		func() {
			mu.Lock()
			defer mu.Unlock()
			h(reply, r)
		}()
		w.WriteHeader(reply.status)
		_, _ = w.Write(reply.body.Bytes())
	}
}

type bufferedReply struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedReply) Header() http.Header         { return b.header }
func (b *bufferedReply) WriteHeader(status int)      { b.status = status }
func (b *bufferedReply) Write(p []byte) (int, error) { return b.body.Write(p) }

// expireOld deletes entries created before cutoff and returns how many it removed.
func expireOld[T any](m map[string]T, createdAt func(T) time.Time, cutoff time.Time) int {
	removed := 0
	for id, s := range m {
		if createdAt(s).Before(cutoff) {
			delete(m, id)
			removed++
		}
	}
	return removed
}

// makeRoom drops a random session when a game has too many, so a script can't
// fill the memory. Call it under the game's lock.
func makeRoom[T any](m map[string]T) {
	for id := range m {
		if len(m) < maxSessions {
			return
		}
		delete(m, id)
	}
}

func withLock(mu *sync.Mutex, fn func() int) int {
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

// sweepSessions removes solo sessions older than sessionMaxAge.
func sweepSessions(now time.Time) int {
	cutoff := now.Add(-sessionMaxAge)
	n := 0
	for _, g := range []*choiceGame{flagGame, shapeGame, capitalGame} {
		g := g
		n += withLock(g.mu, func() int {
			return expireOld(g.sessions, func(s *ChoiceSession) time.Time { return s.CreatedAt }, cutoff)
		})
	}
	n += withLock(&hangmanGameLock, func() int {
		return expireOld(hangmanSessions, func(s *hangmanSession) time.Time { return s.CreatedAt }, cutoff)
	})
	n += withLock(&higherLowerGameLock, func() int {
		return expireOld(higherLowerSessions, func(s *HigherLowerSession) time.Time { return s.CreatedAt }, cutoff)
	})
	n += withLock(&worldleGameLock, func() int {
		return expireOld(worldleSessions, func(s *WorldleSession) time.Time { return s.CreatedAt }, cutoff)
	})
	n += withLock(&factsGameLock, func() int {
		return expireOld(factsGameSessions, func(s *FactsGameSession) time.Time { return s.CreatedAt }, cutoff)
	})
	n += withLock(&flagColorGameLock, func() int {
		return expireOld(flagColorSessions, func(s *flagColorSession) time.Time { return s.CreatedAt }, cutoff)
	})
	return n
}

var startSweeperOnce sync.Once

func startSessionSweeper() {
	startSweeperOnce.Do(func() {
		go func() {
			t := time.NewTicker(sessionSweepEvery)
			defer t.Stop()
			for now := range t.C {
				if n := sweepSessions(now); n > 0 {
					log.Printf("session sweeper: removed %d expired sessions", n)
				}
			}
		}()
	})
}
