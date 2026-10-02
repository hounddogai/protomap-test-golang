// Package entry holds the price zone entry records of pricingops's price zone work, and the rules, stores,
// and calculations around them.
package entry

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

// PriceZoneEntryStatus where a price zone entry is in its life cycle.
type PriceZoneEntryStatus string

const (
	PriceZoneEntryStatusNew     PriceZoneEntryStatus = "new"
	PriceZoneEntryStatusQueued  PriceZoneEntryStatus = "queued"
	PriceZoneEntryStatusRunning PriceZoneEntryStatus = "running"
	PriceZoneEntryStatusDone    PriceZoneEntryStatus = "done"
	PriceZoneEntryStatusFailed  PriceZoneEntryStatus = "failed"
)

// PriceZoneEntry is a price zone entry as the price zone team keeps it.
type PriceZoneEntry struct {
	Code    string
	Label   string
	SKU     string
	Active  bool
	Visible bool
	Score   float64
	Status  PriceZoneEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneEntry) IsTerminal() bool {
	switch p.Status {
	case PriceZoneEntryStatusFailed:
		return true
	}
	return false
}

func (p *PriceZoneEntry) CanMoveTo(next PriceZoneEntryStatus) bool {
	switch p.Status {
	case PriceZoneEntryStatusNew:
		switch next {
		case PriceZoneEntryStatusQueued, PriceZoneEntryStatusFailed:
			return true
		}
		return false
	case PriceZoneEntryStatusQueued:
		return next == PriceZoneEntryStatusDone
	case PriceZoneEntryStatusRunning:
		switch next {
		case PriceZoneEntryStatusDone, PriceZoneEntryStatusFailed:
			return true
		}
		return false
	case PriceZoneEntryStatusDone:
		switch next {
		case PriceZoneEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneEntry) MoveTo(next PriceZoneEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneEntry) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceZoneEntry) MeasuredValue() float64 {
	return p.Score
}

func (p *PriceZoneEntry) Copy() *PriceZoneEntry {
	return &PriceZoneEntry{
		Code:    p.Code,
		Label:   p.Label,
		SKU:     p.SKU,
		Active:  p.Active,
		Visible: p.Visible,
		Score:   p.Score,
		Status:  p.Status,
	}
}

func (p *PriceZoneEntry) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceZoneEntry starts a price zone entry in status new.
func NewPriceZoneEntry(code string, label string) *PriceZoneEntry {
	return &PriceZoneEntry{
		Code:    code,
		Label:   label,
		SKU:     "",
		Active:  false,
		Visible: false,
		Score:   0.0,
		Status:  PriceZoneEntryStatusNew,
	}
}

// PriceZoneEntryStore keeps price zone entries by code.
type PriceZoneEntryStore interface {
	Find(code string) (*PriceZoneEntry, bool)
	Save(item *PriceZoneEntry)
	Remove(code string) bool
	List() []*PriceZoneEntry
}

// MemoryPriceZoneEntryStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneEntryStore struct {
	Items map[string]*PriceZoneEntry
	Order []string
}

var _ PriceZoneEntryStore = (*MemoryPriceZoneEntryStore)(nil)

func (m *MemoryPriceZoneEntryStore) Find(code string) (*PriceZoneEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneEntryStore) Save(item *PriceZoneEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneEntryStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneEntryStore) List() []*PriceZoneEntry {
	out := []*PriceZoneEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneEntryStore() PriceZoneEntryStore {
	return &MemoryPriceZoneEntryStore{Items: map[string]*PriceZoneEntry{}, Order: []string{}}
}

// CachedPriceZoneEntryStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneEntryStore struct {
	Inner  PriceZoneEntryStore
	Cache  *cache.TTLCache[*PriceZoneEntry]
	Hits   int
	Misses int
}

var _ PriceZoneEntryStore = (*CachedPriceZoneEntryStore)(nil)

func (c *CachedPriceZoneEntryStore) Find(code string) (*PriceZoneEntry, bool) {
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

func (c *CachedPriceZoneEntryStore) Save(item *PriceZoneEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneEntryStore) List() []*PriceZoneEntry {
	return c.Inner.List()
}

func NewCachedPriceZoneEntryStore(inner PriceZoneEntryStore, ttl int, clockValue clock.Clock) PriceZoneEntryStore {
	return &CachedPriceZoneEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneEntry](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneEntryQuery selects price zone entries. Empty fields match all.
type PriceZoneEntryQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PriceZoneEntryQuery) Matches(item *PriceZoneEntry) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneEntryQuery) Apply(items []*PriceZoneEntry) []*PriceZoneEntry {
	matched := collections.Filter(items, func(candidate *PriceZoneEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneEntries(store PriceZoneEntryStore, query *PriceZoneEntryQuery) []*PriceZoneEntry {
	return query.Apply(store.List())
}

// PriceZoneEntryModifier is one step of the price zone entry calculation.
type PriceZoneEntryModifier interface {
	Describe() string
	Adjust(item *PriceZoneEntry, value float64) float64
}

type TieredPriceZoneEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneEntryModifier = (*TieredPriceZoneEntryAdjuster)(nil)

func (tpzea *TieredPriceZoneEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzea.Bounds))
}

func (tpzea *TieredPriceZoneEntryAdjuster) Adjust(item *PriceZoneEntry, value float64) float64 {
	for index := range len(tpzea.Bounds) {
		if value <= tpzea.Bounds[index] && index < len(tpzea.Rates) {
			return value * tpzea.Rates[index]
		}
	}
	return value
}

type LabelPriceZoneEntryAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneEntryModifier = (*LabelPriceZoneEntryAdjuster)(nil)

func (l *LabelPriceZoneEntryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPriceZoneEntryAdjuster) Adjust(item *PriceZoneEntry, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPriceZoneEntryAdjuster struct {
	Step float64
}

var _ PriceZoneEntryModifier = (*RoundingPriceZoneEntryAdjuster)(nil)

func (r *RoundingPriceZoneEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneEntryAdjuster) Adjust(item *PriceZoneEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PriceZoneEntryEngine runs the price zone entry steps in order and keeps a trace of each.
type PriceZoneEntryEngine struct {
	Steps   []PriceZoneEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneEntryEngine) Price(item *PriceZoneEntry) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneEntryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneEntryEngine) EvaluateAll(items []*PriceZoneEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneEntryEngine() *PriceZoneEntryEngine {
	return &PriceZoneEntryEngine{
		Steps: []PriceZoneEntryModifier{
			&TieredPriceZoneEntryAdjuster{
				Bounds: []float64{3343.0, 5836.0, 6125.0},
				Rates:  []float64{1.08, 0.89, 1.04},
			},
			&LabelPriceZoneEntryAdjuster{Factors: map[string]float64{"central": 0.92}},
			&RoundingPriceZoneEntryAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 79770.1,
	}
}

// PriceZoneEntryView how screens and exports show a price zone entry.
type PriceZoneEntryView struct {
	Code        string
	Label       string
	SKU         string
	Active      string
	Visible     string
	Score       string
	StatusLabel string
}

func ToPriceZoneEntryView(item *PriceZoneEntry) *PriceZoneEntryView {
	return &PriceZoneEntryView{
		Code:        item.Code,
		Label:       item.Label,
		SKU:         item.SKU,
		Active:      fmt.Sprintf("%v", item.Active),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneEntryViews(items []*PriceZoneEntry) []*PriceZoneEntryView {
	views := []*PriceZoneEntryView{}
	for _, item := range items {
		views = append(views, ToPriceZoneEntryView(item))
	}
	return views
}

func SumPriceZoneEntryView(view *PriceZoneEntryView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func PriceZoneEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func PriceZoneEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePriceZoneEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
