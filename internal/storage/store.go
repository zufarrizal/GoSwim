package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Settings stores global browser and Shields preferences.
type Settings struct {
	ShieldsEnabled    bool     `json:"shieldsEnabled"`
	HTTPSUpgrade      bool     `json:"httpsUpgrade"`
	StripTracking     bool     `json:"stripTracking"`
	FingerprintShield bool     `json:"fingerprintShield"`
	ShowBookmarksBar  bool     `json:"showBookmarksBar"`
	AutoHibernate     bool     `json:"autoHibernate"`
	FilterLists       []string `json:"filterLists"`
	DNSProvider       string   `json:"dnsProvider"`
	SearchEngine      string   `json:"searchEngine"`
	HomeURL           string   `json:"homeUrl"`
	CustomRules       []string `json:"customRules"`
}

// Bookmark represents a saved bookmark entry.
type Bookmark struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Favicon   string    `json:"favicon,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryEntry represents a visited page in normal browsing mode.
type HistoryEntry struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	VisitedAt time.Time `json:"visitedAt"`
}

// Store manages atomic JSON persistence for settings, bookmarks, and history.
type Store struct {
	mu        sync.RWMutex
	dir       string
	settings  Settings
	bookmarks []Bookmark
	history   []HistoryEntry
}

// DefaultSettings returns privacy-first defaults.
func DefaultSettings() Settings {
	return Settings{
		ShieldsEnabled:    true,
		HTTPSUpgrade:      true,
		StripTracking:     true,
		FingerprintShield: true,
		ShowBookmarksBar:  true,
		AutoHibernate:     true,
		FilterLists:       []string{"easylist", "easyprivacy", "easylist_cookie", "fanboy_annoyances"},
		DNSProvider:       "system",
		SearchEngine:      "duckduckgo",
		HomeURL:           "https://duckduckgo.com",
		CustomRules:       []string{},
	}
}

// NewStore initializes the store in dir (or %AppData%/GoSwim if dir is empty).
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			cfgDir = "."
		}
		dir = filepath.Join(cfgDir, "GoSwim")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, settings: DefaultSettings()}
	s.load()
	return s, nil
}

func (s *Store) load() {
	s.readJSON("settings.json", &s.settings)
	if s.settings.SearchEngine == "" || s.settings.SearchEngine == "brave" {
		s.settings.SearchEngine = "duckduckgo"
	}
	if s.settings.HomeURL == "" || s.settings.HomeURL == "https://search.brave.com" {
		s.settings.HomeURL = "https://duckduckgo.com"
	}
	if len(s.settings.FilterLists) == 0 {
		s.settings.FilterLists = []string{"easylist", "easyprivacy", "easylist_cookie", "fanboy_annoyances"}
	}
	if s.settings.DNSProvider == "" {
		s.settings.DNSProvider = "system"
	}
	s.readJSON("bookmarks.json", &s.bookmarks)
	s.readJSON("history.json", &s.history)
}

func (s *Store) readJSON(name string, target any) {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, target)
}

func (s *Store) writeJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.dir, name)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.settings
	cp.CustomRules = append([]string(nil), s.settings.CustomRules...)
	return cp
}

func (s *Store) SaveSettings(next Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = next
	return s.writeJSON("settings.json", s.settings)
}

func (s *Store) ListBookmarks() []Bookmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Bookmark, len(s.bookmarks))
	copy(out, s.bookmarks)
	return out
}

// Dir returns the store's base directory.
func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) AddBookmark(id, title, rawURL, favicon string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.bookmarks {
		if s.bookmarks[i].URL == rawURL {
			s.bookmarks[i].Title = title
			if favicon != "" {
				s.bookmarks[i].Favicon = favicon
			}
			return s.writeJSON("bookmarks.json", s.bookmarks)
		}
	}
	s.bookmarks = append([]Bookmark{{ID: id, Title: title, URL: rawURL, Favicon: favicon, CreatedAt: time.Now().UTC()}}, s.bookmarks...)
	return s.writeJSON("bookmarks.json", s.bookmarks)
}

func (s *Store) RemoveBookmark(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.bookmarks[:0]
	for _, b := range s.bookmarks {
		if b.ID != id {
			filtered = append(filtered, b)
		}
	}
	s.bookmarks = filtered
	return s.writeJSON("bookmarks.json", s.bookmarks)
}

func (s *Store) ListHistory(limit int) []HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.history) {
		limit = len(s.history)
	}
	out := make([]HistoryEntry, limit)
	copy(out, s.history[:limit])
	return out
}

func (s *Store) AddHistory(id, title, rawURL string) error {
	if rawURL == "" || rawURL == "about:blank" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.history) > 0 && s.history[0].URL == rawURL {
		if title != "" {
			s.history[0].Title = title
			s.history[0].VisitedAt = time.Now().UTC()
			return s.writeJSON("history.json", s.history)
		}
		return nil
	}
	s.history = append([]HistoryEntry{{ID: id, Title: title, URL: rawURL, VisitedAt: time.Now().UTC()}}, s.history...)
	if len(s.history) > 500 {
		s.history = s.history[:500]
	}
	return s.writeJSON("history.json", s.history)
}

func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = nil
	return s.writeJSON("history.json", []HistoryEntry{})
}
