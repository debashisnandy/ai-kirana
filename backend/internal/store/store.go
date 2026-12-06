// Package store: in-memory store abstraction (Postgres-ready: implement same interface with pgx/sql, see README).
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Shop struct {
	ID, Name, OwnerName, PreferredLanguage, Timezone string
	CreatedAt                                        time.Time
}
type Device struct {
	ID, ShopID, Label string
	LastSeenAt        *time.Time
	ChunkCount        int
}
type Chunk struct {
	ID, DeviceID, ShopID, Checksum, Codec, Path string
	ChunkSeq                                    int
	StartedAt                                   time.Time
	DurationSec                                 float64
	SampleRate                                  int
	Status, Date                                string
	CreatedAt                                   time.Time
}
type Session struct {
	ID, ShopID                                     string
	DeviceID                                       *string
	Date                                           string
	StartedAt                                      *time.Time
	AudioChunkIds                                  []string
	Transcript, Language, Status, ExcerptAudioPath *string
}
type Customer struct {
	ID, ShopID, Name string
	Phone            *string
}
type Khata struct {
	ID, ShopID, CustomerID, CustomerName, SessionID, Type string
	Items                                                 []map[string]any
	Amount, PaidAmount                                    *float64
	DueHint                                               *string
	Excerpt                                               string
	Confidence                                            float64
	NeedsReview, Confirmed, Dismissed                     bool
	CreatedAt                                             time.Time
}
type Demand struct {
	ID, ShopID, ItemName, SessionID, Status, Excerpt string
	Count                                            int
	Confidence                                       float64
	NeedsReview, Dismissed                           bool
	FirstSeenAt, LastSeenAt                          time.Time
}
type Feedback struct {
	ID, ShopID, Category, Sentiment, Text, Excerpt, SessionID string
	Confidence                                                float64
	NeedsReview, Dismissed                                    bool
	CreatedAt                                                 time.Time
}
type Report struct {
	ID, ShopID, Period, PeriodStart, PeriodEnd string
	Payload                                    map[string]any
	ImprovementScore                           float64
	Breakdown                                  []map[string]any
	GeneratedAt                                time.Time
}
type Job struct {
	ID, ShopID, Date, State string
	Stage, Message          *string
	Processed, Total        int
	StartedAt, FinishedAt   *time.Time
}
type Chat struct {
	ID, ShopID, Role, Content string
	Language                  *string
	Cited                     []string
	CreatedAt                 time.Time
}

// User is a person or service that can sign in.
//
// Owners use an Identity Platform UID bound to their sign-in provider. The agent service
// account has a PassHash. Role is "OWNER" or "AGENT";
// empty means owner (stores written before v3).
type User struct {
	ID, Email, ShopID, PassHash string
	GoogleUID                   string `json:",omitempty"`
	PasswordUID                 string `json:",omitempty"`
	Role                        string `json:",omitempty"`
}

// Store is the persistence interface; MemStore is MVP impl, PostgresStore would implement it against Postgres (tables shops/devices/audio_chunks/sessions/customers/khata_entries/demand_signals/feedback_entries/reports/chat_messages).
type Store interface {
	ShopByID(id string) *Shop
	UserByEmail(e string) *User
}

type MemStore struct {
	Mu        sync.RWMutex
	Shops     map[string]*Shop
	Devices   map[string]*Device
	Chunks    map[string]*Chunk
	Sessions  map[string]*Session
	Customers map[string]*Customer
	Khata     map[string]*Khata
	Demand    map[string]*Demand
	Feedback  map[string]*Feedback
	Reports   []*Report
	Jobs      map[string]*Job
	Chats     []*Chat
	Users     map[string]*User
	Seq       int
}

func New() *MemStore {
	return &MemStore{Shops: map[string]*Shop{}, Devices: map[string]*Device{}, Chunks: map[string]*Chunk{}, Sessions: map[string]*Session{}, Customers: map[string]*Customer{}, Khata: map[string]*Khata{}, Demand: map[string]*Demand{}, Feedback: map[string]*Feedback{}, Jobs: map[string]*Job{}, Users: map[string]*User{}}
}
func (m *MemStore) ShopByID(id string) *Shop { return m.Shops[id] }

// UserByEmail returns the user with email e (exact match), or nil. Caller holds Mu.
func (m *MemStore) UserByEmail(e string) *User {
	for _, u := range m.Users {
		if u.Email == e {
			return u
		}
	}
	return nil
}

// UserByGoogleUID returns the owner with Identity Platform uid, or nil. Accounts are found by
// uid, never by email alone (an email can move between Google accounts). Caller holds Mu.
func (m *MemStore) UserByGoogleUID(uid string) *User {
	if uid == "" {
		return nil
	}
	for _, u := range m.Users {
		if u.GoogleUID == uid {
			return u
		}
	}
	return nil
}

// UserByPasswordUID returns the provisioned owner with this Identity Platform uid. Caller holds Mu.
func (m *MemStore) UserByPasswordUID(uid string) *User {
	if uid == "" {
		return nil
	}
	for _, u := range m.Users {
		if u.PasswordUID == uid {
			return u
		}
	}
	return nil
}

// Save persists the whole store as JSON (P1-4: survive container recreate via data volume).
// Caller must hold Mu (or guarantee no concurrent access); Save itself does not lock.
func (m *MemStore) Save(path string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a store previously written by Save.
func Load(path string) (*MemStore, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := New()
	if err := json.Unmarshal(b, m); err != nil {
		return nil, err
	}
	// Unmarshal may leave nil maps for fields absent in older files.
	if m.Shops == nil {
		m.Shops = map[string]*Shop{}
	}
	if m.Devices == nil {
		m.Devices = map[string]*Device{}
	}
	if m.Chunks == nil {
		m.Chunks = map[string]*Chunk{}
	}
	if m.Sessions == nil {
		m.Sessions = map[string]*Session{}
	}
	if m.Customers == nil {
		m.Customers = map[string]*Customer{}
	}
	if m.Khata == nil {
		m.Khata = map[string]*Khata{}
	}
	if m.Demand == nil {
		m.Demand = map[string]*Demand{}
	}
	if m.Feedback == nil {
		m.Feedback = map[string]*Feedback{}
	}
	if m.Jobs == nil {
		m.Jobs = map[string]*Job{}
	}
	if m.Users == nil {
		m.Users = map[string]*User{}
	}
	return m, nil
}

func (m *MemStore) NextID(p string) string { m.Seq++; return p + "-" + itoa(m.Seq) }
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
