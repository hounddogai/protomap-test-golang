// Package entry holds the primary listing quality entry records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package entry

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

// PrimaryListingQualityEntryStatus where a primary listing quality entry is in its life cycle.
type PrimaryListingQualityEntryStatus string

const (
	PrimaryListingQualityEntryStatusDraft     PrimaryListingQualityEntryStatus = "draft"
	PrimaryListingQualityEntryStatusPending   PrimaryListingQualityEntryStatus = "pending"
	PrimaryListingQualityEntryStatusActive    PrimaryListingQualityEntryStatus = "active"
	PrimaryListingQualityEntryStatusSuspended PrimaryListingQualityEntryStatus = "suspended"
	PrimaryListingQualityEntryStatusClosed    PrimaryListingQualityEntryStatus = "closed"
)

// PrimaryListingQualityEntry is a primary listing quality entry. Its code is unique within a tenant.
type PrimaryListingQualityEntry struct {
	Code         string
	Title        string
	UnitPrice    float64
	Priority     int
	Ceiling      float64
	Revision     int
	Retries      int
	ContactEmail string
	Status       PrimaryListingQualityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryListingQualityEntry) IsTerminal() bool {
	switch p.Status {
	case PrimaryListingQualityEntryStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryListingQualityEntry) CanMoveTo(next PrimaryListingQualityEntryStatus) bool {
	switch p.Status {
	case PrimaryListingQualityEntryStatusDraft:
		switch next {
		case PrimaryListingQualityEntryStatusActive, PrimaryListingQualityEntryStatusClosed:
			return true
		}
		return false
	case PrimaryListingQualityEntryStatusPending:
		switch next {
		case PrimaryListingQualityEntryStatusActive, PrimaryListingQualityEntryStatusClosed:
			return true
		}
		return false
	case PrimaryListingQualityEntryStatusActive:
		switch next {
		case PrimaryListingQualityEntryStatusSuspended, PrimaryListingQualityEntryStatusClosed:
			return true
		}
		return false
	case PrimaryListingQualityEntryStatusSuspended:
		return next == PrimaryListingQualityEntryStatusClosed
	}
	return false
}

func (p *PrimaryListingQualityEntry) MoveTo(next PrimaryListingQualityEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary listing quality entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PrimaryListingQualityEntry) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PrimaryListingQualityEntry) WeightedLoad() float64 {
	return math.Round(float64(p.Revision)*p.UnitPrice*100) / 100
}

func (p *PrimaryListingQualityEntry) Copy() *PrimaryListingQualityEntry {
	return &PrimaryListingQualityEntry{
		Code:         p.Code,
		Title:        p.Title,
		UnitPrice:    p.UnitPrice,
		Priority:     p.Priority,
		Ceiling:      p.Ceiling,
		Revision:     p.Revision,
		Retries:      p.Retries,
		ContactEmail: p.ContactEmail,
		Status:       p.Status,
	}
}

func (p *PrimaryListingQualityEntry) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryListingQualityEntry starts a primary listing quality entry in status draft.
func NewPrimaryListingQualityEntry(code string, title string) *PrimaryListingQualityEntry {
	return &PrimaryListingQualityEntry{
		Code:         code,
		Title:        title,
		UnitPrice:    0.0,
		Priority:     0,
		Ceiling:      0.0,
		Revision:     0,
		Retries:      0,
		ContactEmail: "",
		Status:       PrimaryListingQualityEntryStatusDraft,
	}
}

// PrimaryListingQualityEntryStore keeps primary listing quality entries by code.
type PrimaryListingQualityEntryStore interface {
	Find(code string) (*PrimaryListingQualityEntry, bool)
	Save(item *PrimaryListingQualityEntry)
	Remove(code string) bool
	List() []*PrimaryListingQualityEntry
}

// MemoryPrimaryListingQualityEntryStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryListingQualityEntryStore struct {
	Items map[string]*PrimaryListingQualityEntry
	Order []string
}

var _ PrimaryListingQualityEntryStore = (*MemoryPrimaryListingQualityEntryStore)(nil)

func (m *MemoryPrimaryListingQualityEntryStore) Find(code string) (*PrimaryListingQualityEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryListingQualityEntryStore) Save(item *PrimaryListingQualityEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryListingQualityEntryStore) Remove(code string) bool {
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

func (m *MemoryPrimaryListingQualityEntryStore) List() []*PrimaryListingQualityEntry {
	out := []*PrimaryListingQualityEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryListingQualityEntryStore() PrimaryListingQualityEntryStore {
	return &MemoryPrimaryListingQualityEntryStore{
		Items: map[string]*PrimaryListingQualityEntry{},
		Order: []string{},
	}
}

// CachedPrimaryListingQualityEntryStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryListingQualityEntryStore struct {
	Inner  PrimaryListingQualityEntryStore
	Cache  *cache.TTLCache[*PrimaryListingQualityEntry]
	Hits   int
	Misses int
}

var _ PrimaryListingQualityEntryStore = (*CachedPrimaryListingQualityEntryStore)(nil)

func (c *CachedPrimaryListingQualityEntryStore) Find(code string) (*PrimaryListingQualityEntry, bool) {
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

func (c *CachedPrimaryListingQualityEntryStore) Save(item *PrimaryListingQualityEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryListingQualityEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryListingQualityEntryStore) List() []*PrimaryListingQualityEntry {
	return c.Inner.List()
}

func NewCachedPrimaryListingQualityEntryStore(inner PrimaryListingQualityEntryStore, ttl int, clockValue clock.Clock) PrimaryListingQualityEntryStore {
	return &CachedPrimaryListingQualityEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryListingQualityEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryListingQualityEntryQuery selects primary listing quality entries. Empty fields match all.
type PrimaryListingQualityEntryQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (p *PrimaryListingQualityEntryQuery) Matches(item *PrimaryListingQualityEntry) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Retries < p.MinRetries {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryListingQualityEntryQuery) Apply(items []*PrimaryListingQualityEntry) []*PrimaryListingQualityEntry {
	matched := collections.Filter(items, func(candidate *PrimaryListingQualityEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryListingQualityEntries(store PrimaryListingQualityEntryStore, query *PrimaryListingQualityEntryQuery) []*PrimaryListingQualityEntry {
	return query.Apply(store.List())
}

// PrimaryListingQualityEntryFactor is one step of the primary listing quality entry calculation.
type PrimaryListingQualityEntryFactor interface {
	Describe() string
	Adjust(item *PrimaryListingQualityEntry, value float64) float64
}

type CapPrimaryListingQualityEntryAdjuster struct {
	Cap float64
}

var _ PrimaryListingQualityEntryFactor = (*CapPrimaryListingQualityEntryAdjuster)(nil)

func (c *CapPrimaryListingQualityEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryListingQualityEntryAdjuster) Adjust(item *PrimaryListingQualityEntry, value float64) float64 {
	return min(value, c.Cap)
}

type TitlePrimaryListingQualityEntryAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryListingQualityEntryFactor = (*TitlePrimaryListingQualityEntryAdjuster)(nil)

func (tplqea *TitlePrimaryListingQualityEntryAdjuster) Describe() string {
	return "by title"
}

func (tplqea *TitlePrimaryListingQualityEntryAdjuster) Adjust(item *PrimaryListingQualityEntry, value float64) float64 {
	factor, ok := tplqea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PrimaryListingQualityEntryCeilingOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryListingQualityEntryFactor = (*PrimaryListingQualityEntryCeilingOffsetAdjuster)(nil)

func (p *PrimaryListingQualityEntryCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", p.Weight)
}

func (p *PrimaryListingQualityEntryCeilingOffsetAdjuster) Adjust(item *PrimaryListingQualityEntry, value float64) float64 {
	return value + item.Ceiling*p.Weight
}

// PrimaryListingQualityEntryEngine runs the primary listing quality entry steps in order and keeps a trace of
// each.
type PrimaryListingQualityEntryEngine struct {
	Steps   []PrimaryListingQualityEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryListingQualityEntryEngine) Evaluate(item *PrimaryListingQualityEntry) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryListingQualityEntryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryListingQualityEntryEngine) EvaluateAll(items []*PrimaryListingQualityEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryListingQualityEntryEngine() *PrimaryListingQualityEntryEngine {
	return &PrimaryListingQualityEntryEngine{
		Steps: []PrimaryListingQualityEntryFactor{
			&CapPrimaryListingQualityEntryAdjuster{Cap: 47081.0},
			&TitlePrimaryListingQualityEntryAdjuster{Factors: map[string]float64{"retail": 0.83, "south": 0.79}},
			&PrimaryListingQualityEntryCeilingOffsetAdjuster{Weight: 0.99},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 26503.4,
	}
}

// PrimaryListingQualityEntryReport totals of primary listing quality entries by title.
type PrimaryListingQualityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryListingQualityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryListingQualityEntryReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryListingQualityEntryReport(title string, items []*PrimaryListingQualityEntry, clockValue clock.Clock) *PrimaryListingQualityEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PrimaryListingQualityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryListingQualityEntryBudgetFit counts how many amounts fit in a budget of 5644.0, in order.
func PrimaryListingQualityEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5644.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryListingQualityEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergePrimaryListingQualityEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
