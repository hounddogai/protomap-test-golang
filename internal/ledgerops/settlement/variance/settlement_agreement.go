package variance

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementAgreementStatus where a settlement agreement is in its life cycle.
type SettlementAgreementStatus string

const (
	SettlementAgreementStatusOpen     SettlementAgreementStatus = "open"
	SettlementAgreementStatusInReview SettlementAgreementStatus = "in_review"
	SettlementAgreementStatusResolved SettlementAgreementStatus = "resolved"
	SettlementAgreementStatusReopened SettlementAgreementStatus = "reopened"
	SettlementAgreementStatusArchived SettlementAgreementStatus = "archived"
)

// SettlementAgreement is a settlement agreement. Its code is unique within a tenant.
type SettlementAgreement struct {
	Code        string
	Label       string
	Summary     string
	Retries     int
	BatchSize   int
	ExternalRef string
	Approved    bool
	Visible     bool
	Budget      float64
	Title       string
	Status      SettlementAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementAgreement) IsTerminal() bool {
	switch s.Status {
	case SettlementAgreementStatusArchived:
		return true
	}
	return false
}

func (s *SettlementAgreement) CanMoveTo(next SettlementAgreementStatus) bool {
	switch s.Status {
	case SettlementAgreementStatusOpen:
		switch next {
		case SettlementAgreementStatusInReview, SettlementAgreementStatusReopened:
			return true
		}
		return false
	case SettlementAgreementStatusInReview:
		switch next {
		case SettlementAgreementStatusResolved, SettlementAgreementStatusReopened:
			return true
		}
		return false
	case SettlementAgreementStatusResolved:
		switch next {
		case SettlementAgreementStatusReopened, SettlementAgreementStatusArchived:
			return true
		}
		return false
	case SettlementAgreementStatusReopened:
		return next == SettlementAgreementStatusArchived
	}
	return false
}

func (s *SettlementAgreement) MoveTo(next SettlementAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "settlement agreement", s.Code)
}

func (s *SettlementAgreement) AdjustedVolume() float64 {
	return math.Round((float64(s.BatchSize)-s.Budget)*100) / 100
}

func (s *SettlementAgreement) Copy() *SettlementAgreement {
	return &SettlementAgreement{
		Code:        s.Code,
		Label:       s.Label,
		Summary:     s.Summary,
		Retries:     s.Retries,
		BatchSize:   s.BatchSize,
		ExternalRef: s.ExternalRef,
		Approved:    s.Approved,
		Visible:     s.Visible,
		Budget:      s.Budget,
		Title:       s.Title,
		Status:      s.Status,
	}
}

func (s *SettlementAgreement) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementAgreement starts a settlement agreement in status open.
func NewSettlementAgreement(code string, label string) *SettlementAgreement {
	return &SettlementAgreement{
		Code:        code,
		Label:       label,
		Summary:     "",
		Retries:     0,
		BatchSize:   0,
		ExternalRef: "",
		Approved:    false,
		Visible:     false,
		Budget:      0.0,
		Title:       "",
		Status:      SettlementAgreementStatusOpen,
	}
}

// SettlementAgreementStore keeps settlement agreements by code.
type SettlementAgreementStore interface {
	Find(code string) (*SettlementAgreement, bool)
	Save(item *SettlementAgreement)
	Remove(code string) bool
	List() []*SettlementAgreement
}

// MemorySettlementAgreementStore keeps records in memory, in the order they were first saved.
type MemorySettlementAgreementStore struct {
	Items map[string]*SettlementAgreement
	Order []string
}

var _ SettlementAgreementStore = (*MemorySettlementAgreementStore)(nil)

func (m *MemorySettlementAgreementStore) Find(code string) (*SettlementAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementAgreementStore) Save(item *SettlementAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementAgreementStore) Remove(code string) bool {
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

func (m *MemorySettlementAgreementStore) List() []*SettlementAgreement {
	out := []*SettlementAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementAgreementStore() SettlementAgreementStore {
	return &MemorySettlementAgreementStore{Items: map[string]*SettlementAgreement{}, Order: []string{}}
}

// CachedSettlementAgreementStore serves reads from a short-lived cache in front of another store.
type CachedSettlementAgreementStore struct {
	Inner  SettlementAgreementStore
	Cache  *cache.TTLCache[*SettlementAgreement]
	Hits   int
	Misses int
}

var _ SettlementAgreementStore = (*CachedSettlementAgreementStore)(nil)

func (c *CachedSettlementAgreementStore) Find(code string) (*SettlementAgreement, bool) {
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

func (c *CachedSettlementAgreementStore) Save(item *SettlementAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementAgreementStore) List() []*SettlementAgreement {
	return c.Inner.List()
}

func NewCachedSettlementAgreementStore(inner SettlementAgreementStore, ttl int, clockValue clock.Clock) SettlementAgreementStore {
	return &CachedSettlementAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementAgreementQuery selects settlement agreements. Empty fields match all.
type SettlementAgreementQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *SettlementAgreementQuery) Matches(item *SettlementAgreement) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementAgreementQuery) Apply(items []*SettlementAgreement) []*SettlementAgreement {
	matched := collections.Filter(items, func(candidate *SettlementAgreement) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementAgreements(store SettlementAgreementStore, query *SettlementAgreementQuery) []*SettlementAgreement {
	return query.Apply(store.List())
}

// SettlementAgreementReport totals of settlement agreements by label.
type SettlementAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementAgreementReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSettlementAgreementReport(title string, items []*SettlementAgreement, clockValue clock.Clock) *SettlementAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &SettlementAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeSettlementAgreementCode puts a settlement agreement code in its canonical SA- form.
func NormalizeSettlementAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SA-") {
		return clean
	}
	return fmt.Sprintf("SA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SettlementAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func SettlementAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeSettlementAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
