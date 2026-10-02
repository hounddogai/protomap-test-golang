package batch

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneLedgerStatus where a price zone ledger is in its life cycle.
type PriceZoneLedgerStatus string

const (
	PriceZoneLedgerStatusDraft     PriceZoneLedgerStatus = "draft"
	PriceZoneLedgerStatusPending   PriceZoneLedgerStatus = "pending"
	PriceZoneLedgerStatusActive    PriceZoneLedgerStatus = "active"
	PriceZoneLedgerStatusSuspended PriceZoneLedgerStatus = "suspended"
	PriceZoneLedgerStatusClosed    PriceZoneLedgerStatus = "closed"
)

// PriceZoneLedger is a price zone ledger. Its code is unique within a tenant.
type PriceZoneLedger struct {
	Code      string
	Label     string
	EndsAt    int
	Budget    float64
	Reviewer  string
	Threshold float64
	Unit      string
	Maximum   float64
	Status    PriceZoneLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneLedger) IsTerminal() bool {
	switch p.Status {
	case PriceZoneLedgerStatusClosed:
		return true
	}
	return false
}

func (p *PriceZoneLedger) CanMoveTo(next PriceZoneLedgerStatus) bool {
	switch p.Status {
	case PriceZoneLedgerStatusDraft:
		return next == PriceZoneLedgerStatusActive
	case PriceZoneLedgerStatusPending:
		return next == PriceZoneLedgerStatusSuspended || next == PriceZoneLedgerStatusClosed
	case PriceZoneLedgerStatusActive:
		switch next {
		case PriceZoneLedgerStatusSuspended, PriceZoneLedgerStatusClosed:
			return true
		}
		return false
	case PriceZoneLedgerStatusSuspended:
		return next == PriceZoneLedgerStatusClosed
	}
	return false
}

func (p *PriceZoneLedger) MoveTo(next PriceZoneLedgerStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone ledger %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneLedger) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceZoneLedger) ProjectedVolume() float64 {
	return math.Round((p.Budget-float64(p.EndsAt))*100) / 100
}

func (p *PriceZoneLedger) Copy() *PriceZoneLedger {
	return &PriceZoneLedger{
		Code:      p.Code,
		Label:     p.Label,
		EndsAt:    p.EndsAt,
		Budget:    p.Budget,
		Reviewer:  p.Reviewer,
		Threshold: p.Threshold,
		Unit:      p.Unit,
		Maximum:   p.Maximum,
		Status:    p.Status,
	}
}

func (p *PriceZoneLedger) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPriceZoneLedger starts a price zone ledger in status draft.
func NewPriceZoneLedger(code string, label string) *PriceZoneLedger {
	return &PriceZoneLedger{
		Code:      code,
		Label:     label,
		EndsAt:    0,
		Budget:    0.0,
		Reviewer:  "",
		Threshold: 0.0,
		Unit:      "",
		Maximum:   0.0,
		Status:    PriceZoneLedgerStatusDraft,
	}
}

// PriceZoneLedgerStore keeps price zone ledgers by code.
type PriceZoneLedgerStore interface {
	Find(code string) (*PriceZoneLedger, bool)
	Save(item *PriceZoneLedger)
	Remove(code string) bool
	List() []*PriceZoneLedger
}

// MemoryPriceZoneLedgerStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneLedgerStore struct {
	Items map[string]*PriceZoneLedger
	Order []string
}

var _ PriceZoneLedgerStore = (*MemoryPriceZoneLedgerStore)(nil)

func (m *MemoryPriceZoneLedgerStore) Find(code string) (*PriceZoneLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneLedgerStore) Save(item *PriceZoneLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneLedgerStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneLedgerStore) List() []*PriceZoneLedger {
	out := []*PriceZoneLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneLedgerStore() PriceZoneLedgerStore {
	return &MemoryPriceZoneLedgerStore{Items: map[string]*PriceZoneLedger{}, Order: []string{}}
}

// CachedPriceZoneLedgerStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneLedgerStore struct {
	Inner  PriceZoneLedgerStore
	Cache  *cache.TTLCache[*PriceZoneLedger]
	Hits   int
	Misses int
}

var _ PriceZoneLedgerStore = (*CachedPriceZoneLedgerStore)(nil)

func (c *CachedPriceZoneLedgerStore) Find(code string) (*PriceZoneLedger, bool) {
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

func (c *CachedPriceZoneLedgerStore) Save(item *PriceZoneLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneLedgerStore) List() []*PriceZoneLedger {
	return c.Inner.List()
}

func NewCachedPriceZoneLedgerStore(inner PriceZoneLedgerStore, ttl int, clockValue clock.Clock) PriceZoneLedgerStore {
	return &CachedPriceZoneLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneLedgerQuery selects price zone ledgers. Empty fields match all.
type PriceZoneLedgerQuery struct {
	Unit      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (p *PriceZoneLedgerQuery) Matches(item *PriceZoneLedger) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Budget < p.MinBudget {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneLedgerQuery) Apply(items []*PriceZoneLedger) []*PriceZoneLedger {
	matched := collections.Filter(items, func(candidate *PriceZoneLedger) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneLedgers(store PriceZoneLedgerStore, query *PriceZoneLedgerQuery) []*PriceZoneLedger {
	return query.Apply(store.List())
}

// PriceZoneLedgerStep is one step of the price zone ledger calculation.
type PriceZoneLedgerStep interface {
	Describe() string
	Adjust(item *PriceZoneLedger, value float64) float64
}

type PriceZoneLedgerMaximumOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneLedgerStep = (*PriceZoneLedgerMaximumOffsetAdjuster)(nil)

func (p *PriceZoneLedgerMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", p.Weight)
}

func (p *PriceZoneLedgerMaximumOffsetAdjuster) Adjust(item *PriceZoneLedger, value float64) float64 {
	return value + item.Maximum*p.Weight
}

type RoundingPriceZoneLedgerAdjuster struct {
	Step float64
}

var _ PriceZoneLedgerStep = (*RoundingPriceZoneLedgerAdjuster)(nil)

func (r *RoundingPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneLedgerAdjuster) Adjust(item *PriceZoneLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitPriceZoneLedgerAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneLedgerStep = (*UnitPriceZoneLedgerAdjuster)(nil)

func (u *UnitPriceZoneLedgerAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitPriceZoneLedgerAdjuster) Adjust(item *PriceZoneLedger, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPriceZoneLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneLedgerStep = (*TieredPriceZoneLedgerAdjuster)(nil)

func (tpzla *TieredPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzla.Bounds))
}

func (tpzla *TieredPriceZoneLedgerAdjuster) Adjust(item *PriceZoneLedger, value float64) float64 {
	for index := range len(tpzla.Bounds) {
		if value <= tpzla.Bounds[index] && index < len(tpzla.Rates) {
			return value * tpzla.Rates[index]
		}
	}
	return value
}

type PercentPriceZoneLedgerAdjuster struct {
	Percent float64
}

var _ PriceZoneLedgerStep = (*PercentPriceZoneLedgerAdjuster)(nil)

func (p *PercentPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneLedgerAdjuster) Adjust(item *PriceZoneLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PriceZoneLedgerEngine runs the price zone ledger steps in order and keeps a trace of each.
type PriceZoneLedgerEngine struct {
	Steps   []PriceZoneLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneLedgerEngine) Price(item *PriceZoneLedger) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneLedgerEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneLedgerEngine) EvaluateAll(items []*PriceZoneLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneLedgerEngine() *PriceZoneLedgerEngine {
	return &PriceZoneLedgerEngine{
		Steps: []PriceZoneLedgerStep{
			&PriceZoneLedgerMaximumOffsetAdjuster{Weight: 0.16},
			&RoundingPriceZoneLedgerAdjuster{Step: 0.5},
			&UnitPriceZoneLedgerAdjuster{Factors: map[string]float64{"south": 0.98, "west": 1.18}},
			&TieredPriceZoneLedgerAdjuster{
				Bounds: []float64{4980.0, 5874.0, 8043.0},
				Rates:  []float64{0.96, 1.13, 0.93},
			},
			&PercentPriceZoneLedgerAdjuster{Percent: -21.6},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 76966.4,
	}
}

// PriceZoneLedgerView how screens and exports show a price zone ledger.
type PriceZoneLedgerView struct {
	Code          string
	LabelText     string
	EndsAt        string
	Budget        string
	Reviewer      string
	ThresholdText string
	Unit          string
	MaximumText   string
	StatusLabel   string
}

func ToPriceZoneLedgerView(item *PriceZoneLedger) *PriceZoneLedgerView {
	return &PriceZoneLedgerView{
		Code:          item.Code,
		LabelText:     item.Label,
		EndsAt:        strconv.Itoa(item.EndsAt),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Reviewer:      item.Reviewer,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Unit:          item.Unit,
		MaximumText:   strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneLedgerViews(items []*PriceZoneLedger) []*PriceZoneLedgerView {
	views := []*PriceZoneLedgerView{}
	for _, item := range items {
		views = append(views, ToPriceZoneLedgerView(item))
	}
	return views
}

func SumPriceZoneLedgerView(view *PriceZoneLedgerView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedEndsAt) + parsedBudget + parsedThreshold, nil
}

// PriceZoneLedgerReport totals of price zone ledgers by unit.
type PriceZoneLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneLedgerReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPriceZoneLedgerReport(title string, items []*PriceZoneLedger, clockValue clock.Clock) *PriceZoneLedgerReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneLedger) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PriceZoneLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergePriceZoneLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPriceZoneLedger names the band a price zone ledger score falls in.
func ClassifyPriceZoneLedger(score float64) string {
	if score < 33.5 {
		return "minimal"
	}
	if score < 36.5 {
		return "low"
	}
	if score < 54.0 {
		return "elevated"
	}
	return "medium"
}
