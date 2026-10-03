package request

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementEntryStatus where a settlement entry is in its life cycle.
type SettlementEntryStatus string

const (
	SettlementEntryStatusOpen     SettlementEntryStatus = "open"
	SettlementEntryStatusInReview SettlementEntryStatus = "in_review"
	SettlementEntryStatusResolved SettlementEntryStatus = "resolved"
	SettlementEntryStatusReopened SettlementEntryStatus = "reopened"
	SettlementEntryStatusArchived SettlementEntryStatus = "archived"
)

// SettlementEntry is a settlement entry. Its code is unique within a tenant.
type SettlementEntry struct {
	Code      string
	Name      string
	Margin    float64
	Revision  int
	Rate      float64
	BatchSize int
	Tags      []string
	Status    SettlementEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementEntry) IsTerminal() bool {
	switch s.Status {
	case SettlementEntryStatusArchived:
		return true
	}
	return false
}

func (s *SettlementEntry) CanMoveTo(next SettlementEntryStatus) bool {
	switch s.Status {
	case SettlementEntryStatusOpen:
		return next == SettlementEntryStatusResolved || next == SettlementEntryStatusReopened
	case SettlementEntryStatusInReview:
		return next == SettlementEntryStatusReopened
	case SettlementEntryStatusResolved:
		return next == SettlementEntryStatusReopened || next == SettlementEntryStatusArchived
	case SettlementEntryStatusReopened:
		return next == SettlementEntryStatusArchived
	}
	return false
}

func (s *SettlementEntry) MoveTo(next SettlementEntryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement entry %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SettlementEntry) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SettlementEntry) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SettlementEntry) NetLoad() float64 {
	return math.Round((s.Rate-float64(s.Revision))*100) / 100
}

func (s *SettlementEntry) Copy() *SettlementEntry {
	return &SettlementEntry{
		Code:      s.Code,
		Name:      s.Name,
		Margin:    s.Margin,
		Revision:  s.Revision,
		Rate:      s.Rate,
		BatchSize: s.BatchSize,
		Tags:      s.Tags,
		Status:    s.Status,
	}
}

func (s *SettlementEntry) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementEntry starts a settlement entry in status open.
func NewSettlementEntry(code string, name string) *SettlementEntry {
	return &SettlementEntry{
		Code:      code,
		Name:      name,
		Margin:    0.0,
		Revision:  0,
		Rate:      0.0,
		BatchSize: 0,
		Tags:      []string{},
		Status:    SettlementEntryStatusOpen,
	}
}

// SettlementEntryStore keeps settlement entries by code.
type SettlementEntryStore interface {
	Find(code string) (*SettlementEntry, bool)
	Save(item *SettlementEntry)
	Remove(code string) bool
	List() []*SettlementEntry
}

// MemorySettlementEntryStore keeps records in memory, in the order they were first saved.
type MemorySettlementEntryStore struct {
	Items map[string]*SettlementEntry
	Order []string
}

var _ SettlementEntryStore = (*MemorySettlementEntryStore)(nil)

func (m *MemorySettlementEntryStore) Find(code string) (*SettlementEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementEntryStore) Save(item *SettlementEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementEntryStore) Remove(code string) bool {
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

func (m *MemorySettlementEntryStore) List() []*SettlementEntry {
	out := []*SettlementEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementEntryStore() SettlementEntryStore {
	return &MemorySettlementEntryStore{Items: map[string]*SettlementEntry{}, Order: []string{}}
}

// CachedSettlementEntryStore serves reads from a short-lived cache in front of another store.
type CachedSettlementEntryStore struct {
	Inner  SettlementEntryStore
	Cache  *cache.TTLCache[*SettlementEntry]
	Hits   int
	Misses int
}

var _ SettlementEntryStore = (*CachedSettlementEntryStore)(nil)

func (c *CachedSettlementEntryStore) Find(code string) (*SettlementEntry, bool) {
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

func (c *CachedSettlementEntryStore) Save(item *SettlementEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementEntryStore) List() []*SettlementEntry {
	return c.Inner.List()
}

func NewCachedSettlementEntryStore(inner SettlementEntryStore, ttl int, clockValue clock.Clock) SettlementEntryStore {
	return &CachedSettlementEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementEntryQuery selects settlement entries. Empty fields match all.
type SettlementEntryQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *SettlementEntryQuery) Matches(item *SettlementEntry) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementEntryQuery) Apply(items []*SettlementEntry) []*SettlementEntry {
	matched := collections.Filter(items, func(candidate *SettlementEntry) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementEntries(store SettlementEntryStore, query *SettlementEntryQuery) []*SettlementEntry {
	return query.Apply(store.List())
}

// SettlementEntryView how screens and exports show a settlement entry.
type SettlementEntryView struct {
	Code        string
	Name        string
	MarginText  string
	Revision    string
	Rate        string
	BatchSize   string
	StatusLabel string
}

func ToSettlementEntryView(item *SettlementEntry) *SettlementEntryView {
	return &SettlementEntryView{
		Code:        text.Truncate(item.Code, 80),
		Name:        text.Truncate(item.Name, 40),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementEntryViews(items []*SettlementEntry) []*SettlementEntryView {
	views := []*SettlementEntryView{}
	for _, item := range items {
		views = append(views, ToSettlementEntryView(item))
	}
	return views
}

func SumSettlementEntryView(view *SettlementEntryView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMargin + float64(parsedRevision) + parsedRate, nil
}

func SettlementEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// SettlementEntryBudgetFit counts how many amounts fit in a budget of 93687.0, in order.
func SettlementEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93687.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySettlementEntry names the band a settlement entry score falls in.
func ClassifySettlementEntry(score float64) string {
	if score < 27.1 {
		return "low"
	}
	if score < 73.0 {
		return "watch"
	}
	if score < 83.9 {
		return "critical"
	}
	return "high"
}
