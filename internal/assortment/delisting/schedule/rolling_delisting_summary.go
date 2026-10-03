package schedule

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

// RollingDelistingSummaryStatus where a rolling delisting summary is in its life cycle.
type RollingDelistingSummaryStatus string

const (
	RollingDelistingSummaryStatusDraft     RollingDelistingSummaryStatus = "draft"
	RollingDelistingSummaryStatusPending   RollingDelistingSummaryStatus = "pending"
	RollingDelistingSummaryStatusActive    RollingDelistingSummaryStatus = "active"
	RollingDelistingSummaryStatusSuspended RollingDelistingSummaryStatus = "suspended"
	RollingDelistingSummaryStatusClosed    RollingDelistingSummaryStatus = "closed"
)

// RollingDelistingSummary is the record of a rolling delisting summary and its current status.
type RollingDelistingSummary struct {
	Code      string
	Title     string
	Minimum   float64
	Active    bool
	CreatedAt int
	Status    RollingDelistingSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingDelistingSummary) IsTerminal() bool {
	switch r.Status {
	case RollingDelistingSummaryStatusClosed:
		return true
	}
	return false
}

func (r *RollingDelistingSummary) CanMoveTo(next RollingDelistingSummaryStatus) bool {
	switch r.Status {
	case RollingDelistingSummaryStatusDraft:
		switch next {
		case RollingDelistingSummaryStatusClosed:
			return true
		}
		return false
	case RollingDelistingSummaryStatusPending:
		switch next {
		case RollingDelistingSummaryStatusActive:
			return true
		}
		return false
	case RollingDelistingSummaryStatusActive:
		switch next {
		case RollingDelistingSummaryStatusClosed:
			return true
		}
		return false
	case RollingDelistingSummaryStatusSuspended:
		switch next {
		case RollingDelistingSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingDelistingSummary) MoveTo(next RollingDelistingSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling delisting summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RollingDelistingSummary) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RollingDelistingSummary) AdjustedTotal() float64 {
	return math.Round(float64(r.CreatedAt)*r.Minimum*100) / 100
}

func (r *RollingDelistingSummary) Copy() *RollingDelistingSummary {
	return &RollingDelistingSummary{
		Code:      r.Code,
		Title:     r.Title,
		Minimum:   r.Minimum,
		Active:    r.Active,
		CreatedAt: r.CreatedAt,
		Status:    r.Status,
	}
}

func (r *RollingDelistingSummary) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingDelistingSummary starts a rolling delisting summary in status draft.
func NewRollingDelistingSummary(code string, title string) *RollingDelistingSummary {
	return &RollingDelistingSummary{
		Code:      code,
		Title:     title,
		Minimum:   0.0,
		Active:    false,
		CreatedAt: 0,
		Status:    RollingDelistingSummaryStatusDraft,
	}
}

// RollingDelistingSummaryStore keeps rolling delisting summaries by code.
type RollingDelistingSummaryStore interface {
	Find(code string) (*RollingDelistingSummary, bool)
	Save(item *RollingDelistingSummary)
	Remove(code string) bool
	List() []*RollingDelistingSummary
}

// MemoryRollingDelistingSummaryStore keeps records in memory, in the order they were first saved.
type MemoryRollingDelistingSummaryStore struct {
	Items map[string]*RollingDelistingSummary
	Order []string
}

var _ RollingDelistingSummaryStore = (*MemoryRollingDelistingSummaryStore)(nil)

func (m *MemoryRollingDelistingSummaryStore) Find(code string) (*RollingDelistingSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingDelistingSummaryStore) Save(item *RollingDelistingSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingDelistingSummaryStore) Remove(code string) bool {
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

func (m *MemoryRollingDelistingSummaryStore) List() []*RollingDelistingSummary {
	out := []*RollingDelistingSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingDelistingSummaryStore() RollingDelistingSummaryStore {
	return &MemoryRollingDelistingSummaryStore{Items: map[string]*RollingDelistingSummary{}, Order: []string{}}
}

// CachedRollingDelistingSummaryStore serves reads from a short-lived cache in front of another store.
type CachedRollingDelistingSummaryStore struct {
	Inner  RollingDelistingSummaryStore
	Cache  *cache.TTLCache[*RollingDelistingSummary]
	Hits   int
	Misses int
}

var _ RollingDelistingSummaryStore = (*CachedRollingDelistingSummaryStore)(nil)

func (c *CachedRollingDelistingSummaryStore) Find(code string) (*RollingDelistingSummary, bool) {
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

func (c *CachedRollingDelistingSummaryStore) Save(item *RollingDelistingSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingDelistingSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingDelistingSummaryStore) List() []*RollingDelistingSummary {
	return c.Inner.List()
}

func NewCachedRollingDelistingSummaryStore(inner RollingDelistingSummaryStore, ttl int, clockValue clock.Clock) RollingDelistingSummaryStore {
	return &CachedRollingDelistingSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingDelistingSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingDelistingSummaryQuery selects rolling delisting summaries. Empty fields match all.
type RollingDelistingSummaryQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (r *RollingDelistingSummaryQuery) Matches(item *RollingDelistingSummary) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Minimum < r.MinMinimum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingDelistingSummaryQuery) Apply(items []*RollingDelistingSummary) []*RollingDelistingSummary {
	matched := collections.Filter(items, func(candidate *RollingDelistingSummary) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingDelistingSummaries(store RollingDelistingSummaryStore, query *RollingDelistingSummaryQuery) []*RollingDelistingSummary {
	return query.Apply(store.List())
}

// ProbeRollingDelistingSummary runs the default retry policy against a probe that succeeds late.
func ProbeRollingDelistingSummary() int {
	policy := retry.DefaultPolicy("rolling-delisting-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeRollingDelistingSummaryCode puts a rolling delisting summary code in its canonical RDS- form.
func NormalizeRollingDelistingSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RDS-") {
		return clean
	}
	return fmt.Sprintf("RDS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeRollingDelistingSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
