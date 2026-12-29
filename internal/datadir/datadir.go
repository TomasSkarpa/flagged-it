// Package datadir finds the folder where the server keeps files that must
// survive a restart (challenge rooms, leaderboard).
package datadir

import (
	"os"
	"path/filepath"
)

// Env overrides the folder. Tests and local runs use it.
const Env = "FLAGGED_IT_DATA_DIR"

const defaultDir = "/opt/flagged-it/data"

// Find returns the first writable data folder, or "" when there is none. On
// the server it never picks another folder: players would seem to be gone.
func Find() string {
	dirs := []string{os.Getenv(Env), defaultDir}
	if d, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, "flagged-it"))
	}
	_, err := os.Stat(filepath.Dir(defaultDir))
	onServer := err == nil
	for i, d := range dirs {
		if d == "" {
			continue
		}
		if i > 1 && onServer {
			break
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			continue
		}
		f, err := os.CreateTemp(d, ".write-test-*")
		if err != nil {
			continue
		}
		_ = f.Close()
		_ = os.Remove(f.Name())
		return d
	}
	return ""
}
