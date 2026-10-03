package score

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteLedgerStatus where a competitor quote ledger is in its life cycle.
type CompetitorQuoteLedgerStatus string

const (
	CompetitorQuoteLedgerStatusOpen     CompetitorQuoteLedgerStatus = "open"
	CompetitorQuoteLedgerStatusInReview CompetitorQuoteLedgerStatus = "in_review"
	CompetitorQuoteLedgerStatusResolved CompetitorQuoteLedgerStatus = "resolved"
	CompetitorQuoteLedgerStatusReopened CompetitorQuoteLedgerStatus = "reopened"
	CompetitorQuoteLedgerStatusArchived CompetitorQuoteLedgerStatus = "archived"
)

// CompetitorQuoteLedger is one competitor quote ledger, with what the planners need to act on it.
type CompetitorQuoteLedger struct {
	Code            string
	Title           string
	Discount        float64
	DurationMinutes int
	Maximum         float64
	ContactEmail    string
	Threshold       float64
	Country         string
	Status          CompetitorQuoteLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteLedger) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteLedgerStatusArchived:
		return true
	}
	return false
}

func (c *CompetitorQuoteLedger) CanMoveTo(next CompetitorQuoteLedgerStatus) bool {
	switch c.Status {
	case CompetitorQuoteLedgerStatusOpen:
		return next == CompetitorQuoteLedgerStatusArchived
	case CompetitorQuoteLedgerStatusInReview:
		switch next {
		case CompetitorQuoteLedgerStatusReopened:
			return true
		}
		return false
	case CompetitorQuoteLedgerStatusResolved:
		switch next {
		case CompetitorQuoteLedgerStatusArchived:
			return true
		}
		return false
	case CompetitorQuoteLedgerStatusReopened:
		switch next {
		case CompetitorQuoteLedgerStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteLedger) MoveTo(next CompetitorQuoteLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteLedger) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CompetitorQuoteLedger) NetVolume() float64 {
	return math.Round((c.Maximum-float64(c.DurationMinutes))*100) / 100
}

func (c *CompetitorQuoteLedger) Copy() *CompetitorQuoteLedger {
	return &CompetitorQuoteLedger{
		Code:            c.Code,
		Title:           c.Title,
		Discount:        c.Discount,
		DurationMinutes: c.DurationMinutes,
		Maximum:         c.Maximum,
		ContactEmail:    c.ContactEmail,
		Threshold:       c.Threshold,
		Country:         c.Country,
		Status:          c.Status,
	}
}

func (c *CompetitorQuoteLedger) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCompetitorQuoteLedger starts a competitor quote ledger in status open.
func NewCompetitorQuoteLedger(code string, title string) *CompetitorQuoteLedger {
	return &CompetitorQuoteLedger{
		Code:            code,
		Title:           title,
		Discount:        0.0,
		DurationMinutes: 0,
		Maximum:         0.0,
		ContactEmail:    "",
		Threshold:       0.0,
		Country:         "",
		Status:          CompetitorQuoteLedgerStatusOpen,
	}
}

// CompetitorQuoteLedgerStore keeps competitor quote ledgers by code.
type CompetitorQuoteLedgerStore interface {
	Find(code string) (*CompetitorQuoteLedger, bool)
	Save(item *CompetitorQuoteLedger)
	Remove(code string) bool
	List() []*CompetitorQuoteLedger
}

// MemoryCompetitorQuoteLedgerStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteLedgerStore struct {
	Items map[string]*CompetitorQuoteLedger
	Order []string
}

var _ CompetitorQuoteLedgerStore = (*MemoryCompetitorQuoteLedgerStore)(nil)

func (m *MemoryCompetitorQuoteLedgerStore) Find(code string) (*CompetitorQuoteLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteLedgerStore) Save(item *CompetitorQuoteLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteLedgerStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteLedgerStore) List() []*CompetitorQuoteLedger {
	out := []*CompetitorQuoteLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteLedgerStore() CompetitorQuoteLedgerStore {
	return &MemoryCompetitorQuoteLedgerStore{Items: map[string]*CompetitorQuoteLedger{}, Order: []string{}}
}

// CachedCompetitorQuoteLedgerStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteLedgerStore struct {
	Inner  CompetitorQuoteLedgerStore
	Cache  *cache.TTLCache[*CompetitorQuoteLedger]
	Hits   int
	Misses int
}

var _ CompetitorQuoteLedgerStore = (*CachedCompetitorQuoteLedgerStore)(nil)

func (c *CachedCompetitorQuoteLedgerStore) Find(code string) (*CompetitorQuoteLedger, bool) {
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

func (c *CachedCompetitorQuoteLedgerStore) Save(item *CompetitorQuoteLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteLedgerStore) List() []*CompetitorQuoteLedger {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteLedgerStore(inner CompetitorQuoteLedgerStore, ttl int, clockValue clock.Clock) CompetitorQuoteLedgerStore {
	return &CachedCompetitorQuoteLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteLedgerQuery selects competitor quote ledgers. Empty fields match all.
type CompetitorQuoteLedgerQuery struct {
	Country      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteLedgerQuery) Matches(item *CompetitorQuoteLedger) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteLedgerQuery) Apply(items []*CompetitorQuoteLedger) []*CompetitorQuoteLedger {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteLedgers(store CompetitorQuoteLedgerStore, query *CompetitorQuoteLedgerQuery) []*CompetitorQuoteLedger {
	return query.Apply(store.List())
}

// CompetitorQuoteLedgerAdjuster is one step of the competitor quote ledger calculation.
type CompetitorQuoteLedgerAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteLedger, value float64) float64
}

type CountryCompetitorQuoteLedgerAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteLedgerAdjuster = (*CountryCompetitorQuoteLedgerAdjuster)(nil)

func (c *CountryCompetitorQuoteLedgerAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCompetitorQuoteLedgerAdjuster) Adjust(item *CompetitorQuoteLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingCompetitorQuoteLedgerAdjuster struct {
	Step float64
}

var _ CompetitorQuoteLedgerAdjuster = (*RoundingCompetitorQuoteLedgerAdjuster)(nil)

func (r *RoundingCompetitorQuoteLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteLedgerAdjuster) Adjust(item *CompetitorQuoteLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCompetitorQuoteLedgerAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteLedgerAdjuster = (*MinimumCompetitorQuoteLedgerAdjuster)(nil)

func (m *MinimumCompetitorQuoteLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteLedgerAdjuster) Adjust(item *CompetitorQuoteLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCompetitorQuoteLedgerAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteLedgerAdjuster = (*PercentCompetitorQuoteLedgerAdjuster)(nil)

func (p *PercentCompetitorQuoteLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteLedgerAdjuster) Adjust(item *CompetitorQuoteLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CompetitorQuoteLedgerEngine runs the competitor quote ledger steps in order and keeps a trace of each.
type CompetitorQuoteLedgerEngine struct {
	Steps   []CompetitorQuoteLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteLedgerEngine) Run(item *CompetitorQuoteLedger) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteLedgerEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteLedgerEngine) EvaluateAll(items []*CompetitorQuoteLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteLedgerEngine() *CompetitorQuoteLedgerEngine {
	return &CompetitorQuoteLedgerEngine{
		Steps: []CompetitorQuoteLedgerAdjuster{
			&CountryCompetitorQuoteLedgerAdjuster{Factors: map[string]float64{"retail": 1.3}},
			&RoundingCompetitorQuoteLedgerAdjuster{Step: 5.0},
			&MinimumCompetitorQuoteLedgerAdjuster{Minimum: 36.2},
			&PercentCompetitorQuoteLedgerAdjuster{Percent: -14.8},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 99123.4,
	}
}

func MergeCompetitorQuoteLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeCompetitorQuoteLedgerCode puts a competitor quote ledger code in its canonical CQL- form.
func NormalizeCompetitorQuoteLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQL-") {
		return clean
	}
	return fmt.Sprintf("CQL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeCompetitorQuoteLedger runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteLedger() int {
	policy := retry.DefaultPolicy("competitor-quote-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
