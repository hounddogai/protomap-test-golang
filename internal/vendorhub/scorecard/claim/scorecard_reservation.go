package claim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardReservationStatus where a scorecard reservation is in its life cycle.
type ScorecardReservationStatus string

const (
	ScorecardReservationStatusDraft     ScorecardReservationStatus = "draft"
	ScorecardReservationStatusPending   ScorecardReservationStatus = "pending"
	ScorecardReservationStatusActive    ScorecardReservationStatus = "active"
	ScorecardReservationStatusSuspended ScorecardReservationStatus = "suspended"
	ScorecardReservationStatusClosed    ScorecardReservationStatus = "closed"
)

// ScorecardReservation is a scorecard reservation as the scorecard team keeps it.
type ScorecardReservation struct {
	Code     string
	Name     string
	StartsAt int
	Version  int
	OwnerID  string
	Status   ScorecardReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardReservation) IsTerminal() bool {
	switch s.Status {
	case ScorecardReservationStatusClosed:
		return true
	}
	return false
}

func (s *ScorecardReservation) CanMoveTo(next ScorecardReservationStatus) bool {
	switch s.Status {
	case ScorecardReservationStatusDraft:
		return next == ScorecardReservationStatusActive
	case ScorecardReservationStatusPending:
		return next == ScorecardReservationStatusActive || next == ScorecardReservationStatusSuspended
	case ScorecardReservationStatusActive:
		return next == ScorecardReservationStatusSuspended
	case ScorecardReservationStatusSuspended:
		return next == ScorecardReservationStatusClosed
	}
	return false
}

func (s *ScorecardReservation) MoveTo(next ScorecardReservationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard reservation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *ScorecardReservation) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ScorecardReservation) ProjectedTotal() float64 {
	return math.Round((float64(s.StartsAt)-float64(s.Version))*100) / 100
}

func (s *ScorecardReservation) Copy() *ScorecardReservation {
	return &ScorecardReservation{
		Code:     s.Code,
		Name:     s.Name,
		StartsAt: s.StartsAt,
		Version:  s.Version,
		OwnerID:  s.OwnerID,
		Status:   s.Status,
	}
}

func (s *ScorecardReservation) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScorecardReservation starts a scorecard reservation in status draft.
func NewScorecardReservation(code string, name string) *ScorecardReservation {
	return &ScorecardReservation{
		Code:     code,
		Name:     name,
		StartsAt: 0,
		Version:  0,
		OwnerID:  "",
		Status:   ScorecardReservationStatusDraft,
	}
}

// ScorecardReservationStore keeps scorecard reservations by code.
type ScorecardReservationStore interface {
	Find(code string) (*ScorecardReservation, bool)
	Save(item *ScorecardReservation)
	Remove(code string) bool
	List() []*ScorecardReservation
}

// MemoryScorecardReservationStore keeps records in memory, in the order they were first saved.
type MemoryScorecardReservationStore struct {
	Items map[string]*ScorecardReservation
	Order []string
}

var _ ScorecardReservationStore = (*MemoryScorecardReservationStore)(nil)

func (m *MemoryScorecardReservationStore) Find(code string) (*ScorecardReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardReservationStore) Save(item *ScorecardReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardReservationStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryScorecardReservationStore) List() []*ScorecardReservation {
	out := []*ScorecardReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardReservationStore() ScorecardReservationStore {
	return &MemoryScorecardReservationStore{Items: map[string]*ScorecardReservation{}, Order: []string{}}
}

// CachedScorecardReservationStore serves reads from a short-lived cache in front of another store.
type CachedScorecardReservationStore struct {
	Inner  ScorecardReservationStore
	Cache  *cache.TTLCache[*ScorecardReservation]
	Hits   int
	Misses int
}

var _ ScorecardReservationStore = (*CachedScorecardReservationStore)(nil)

func (c *CachedScorecardReservationStore) Find(code string) (*ScorecardReservation, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedScorecardReservationStore) Save(item *ScorecardReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardReservationStore) List() []*ScorecardReservation {
	return c.Inner.List()
}

func NewCachedScorecardReservationStore(inner ScorecardReservationStore, ttl int, clockValue clock.Clock) ScorecardReservationStore {
	return &CachedScorecardReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardReservationQuery selects scorecard reservations. Empty fields match all.
type ScorecardReservationQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *ScorecardReservationQuery) Matches(item *ScorecardReservation) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardReservationQuery) Apply(items []*ScorecardReservation) []*ScorecardReservation {
	matched := collections.Filter(items, func(candidate *ScorecardReservation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardReservations(store ScorecardReservationStore, query *ScorecardReservationQuery) []*ScorecardReservation {
	return query.Apply(store.List())
}

func MergeScorecardReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScorecardReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeScorecardReservation runs the default retry policy against a probe that succeeds late.
func ProbeScorecardReservation() int {
	policy := retry.DefaultPolicy("scorecard-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeScorecardReservationCode puts a scorecard reservation code in its canonical SR- form.
func NormalizeScorecardReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SR-") {
		return clean
	}
	return fmt.Sprintf("SR-%v", strings.ReplaceAll(clean, " ", "-"))
}
