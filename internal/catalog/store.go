package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

var releaseName = regexp.MustCompile(`^[a-f0-9]{64}$`)

func currentName(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	b, err := readLimited(root, "current")
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(b))
	if !releaseName.MatchString(name) {
		return "", fmt.Errorf("invalid current release pointer")
	}
	return name, nil
}
func LoadPublished(dir string) (*Snapshot, error) {
	name, err := currentName(dir)
	if err != nil {
		return nil, err
	}
	return loadRelease(dir, name)
}

func loadRelease(dir, name string) (*Snapshot, error) {
	// os.Root prevents a release symlink escaping the content directory.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	release, err := root.OpenRoot("releases/" + name)
	if err != nil {
		return nil, err
	}
	defer release.Close()
	s, err := loadFromRoot(release)
	if err != nil {
		return nil, err
	}
	if s.Release != name {
		return nil, fmt.Errorf("release %s does not match its content digest", name)
	}
	return s, nil
}

type Store struct {
	mu     sync.Mutex
	dir    string
	active *Snapshot
}

func NewStore(dir string) (*Store, error) {
	s, err := LoadPublished(dir)
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, active: s}, nil
}

// Current returns the last good catalog alongside any refresh error.
// A broken candidate never replaces an already loaded snapshot.
func (s *Store) Current() (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := currentName(s.dir)
	if err != nil {
		return s.active, err
	}
	if s.active != nil && name == s.active.Release {
		return s.active, nil
	}
	next, err := LoadPublished(s.dir)
	if err != nil {
		return s.active, err
	}
	if err := Compatible(s.active, next); err != nil {
		return s.active, err
	}
	s.active = next
	return next, nil
}

// Publish validates a whole bundle, preserves old levels, stages an immutable
// release and atomically replaces the current pointer on the target Linux host.
func Publish(source, dir string) (string, error) {
	candidate, err := Load(source)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, "releases"), 0755); err != nil {
		return "", err
	}
	lock := filepath.Join(dir, ".publish-lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return "", fmt.Errorf("cannot acquire publication lock (another publisher or stale .publish-lock): %w", err)
	}
	defer os.Remove(lock)
	var previous *Snapshot
	_, err = os.Stat(filepath.Join(dir, "current"))
	if err == nil {
		previous, err = LoadPublished(dir)
	} else if os.IsNotExist(err) {
		err = nil
	}
	if err != nil {
		return "", err
	}
	if err := Compatible(previous, candidate); err != nil {
		return "", err
	}
	if previous != nil && previous.Release == candidate.Release {
		return candidate.Release, nil
	}
	destination := filepath.Join(dir, "releases", candidate.Release)
	if _, err := os.Stat(destination); os.IsNotExist(err) {
		stage, err := os.MkdirTemp(filepath.Join(dir, "releases"), ".stage-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(stage)
		if err := os.Chmod(stage, 0755); err != nil {
			return "", err
		}
		if err := os.Mkdir(filepath.Join(stage, "images"), 0755); err != nil {
			return "", err
		}
		if err := writeSync(filepath.Join(stage, "levels.json"), candidate.Manifest, 0644); err != nil {
			return "", err
		}
		for name, b := range candidate.Files {
			if err := writeSync(filepath.Join(stage, filepath.FromSlash(name)), b, 0644); err != nil {
				return "", err
			}
		}
		staged, err := Load(stage)
		if err != nil {
			return "", err
		}
		if staged.Release != candidate.Release {
			return "", fmt.Errorf("staged release changed")
		}
		if err := syncDir(filepath.Join(stage, "images")); err != nil {
			return "", err
		}
		if err := syncDir(stage); err != nil {
			return "", err
		}
		if err := os.Rename(stage, destination); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	} else {
		existing, err := loadRelease(dir, candidate.Release)
		if err != nil {
			return "", err
		}
		if existing.Release != candidate.Release {
			return "", fmt.Errorf("existing release directory is corrupt")
		}
	}
	if err := syncDir(filepath.Join(dir, "releases")); err != nil {
		return "", err
	}
	pointer, err := os.CreateTemp(dir, ".current-")
	if err != nil {
		return "", err
	}
	temporary := pointer.Name()
	defer os.Remove(temporary)
	if _, err := pointer.WriteString(candidate.Release + "\n"); err != nil {
		pointer.Close()
		return "", err
	}
	if err := pointer.Chmod(0644); err != nil {
		pointer.Close()
		return "", err
	}
	if err := pointer.Sync(); err != nil {
		pointer.Close()
		return "", err
	}
	if err := pointer.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, filepath.Join(dir, "current")); err != nil {
		return "", err
	}
	if err := syncDir(dir); err != nil {
		return "", err
	}
	return candidate.Release, nil
}

func syncDir(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync directory %s: %w", path, err)
	}
	return nil
}

func writeSync(path string, b []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
