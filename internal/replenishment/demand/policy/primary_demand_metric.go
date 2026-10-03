package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryDemandMetricStatus where a primary demand metric is in its life cycle.
type PrimaryDemandMetricStatus string

const (
	PrimaryDemandMetricStatusDraft     PrimaryDemandMetricStatus = "draft"
	PrimaryDemandMetricStatusPending   PrimaryDemandMetricStatus = "pending"
	PrimaryDemandMetricStatusActive    PrimaryDemandMetricStatus = "active"
	PrimaryDemandMetricStatusSuspended PrimaryDemandMetricStatus = "suspended"
	PrimaryDemandMetricStatusClosed    PrimaryDemandMetricStatus = "closed"
)

// PrimaryDemandMetric is the record of a primary demand metric and its current status.
type PrimaryDemandMetric struct {
	Code       string
	Name       string
	FloorValue float64
	Active     bool
	Cost       float64
	Region     string
	Title      string
	Amount     float64
	MarginRate float64
	UpdatedAt  int
	Revision   int
	Status     PrimaryDemandMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryDemandMetric) IsTerminal() bool {
	switch p.Status {
	case PrimaryDemandMetricStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryDemandMetric) CanMoveTo(next PrimaryDemandMetricStatus) bool {
	switch p.Status {
	case PrimaryDemandMetricStatusDraft:
		switch next {
		case PrimaryDemandMetricStatusClosed:
			return true
		}
		return false
	case PrimaryDemandMetricStatusPending:
		switch next {
		case PrimaryDemandMetricStatusSuspended:
			return true
		}
		return false
	case PrimaryDemandMetricStatusActive:
		return next == PrimaryDemandMetricStatusSuspended || next == PrimaryDemandMetricStatusClosed
	case PrimaryDemandMetricStatusSuspended:
		return next == PrimaryDemandMetricStatusClosed
	}
	return false
}

func (p *PrimaryDemandMetric) MoveTo(next PrimaryDemandMetricStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary demand metric %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PrimaryDemandMetric) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryDemandMetric) AdjustedLoad() float64 {
	return math.Round(p.MarginRate*p.Cost*100) / 100
}

func (p *PrimaryDemandMetric) Copy() *PrimaryDemandMetric {
	return &PrimaryDemandMetric{
		Code:       p.Code,
		Name:       p.Name,
		FloorValue: p.FloorValue,
		Active:     p.Active,
		Cost:       p.Cost,
		Region:     p.Region,
		Title:      p.Title,
		Amount:     p.Amount,
		MarginRate: p.MarginRate,
		UpdatedAt:  p.UpdatedAt,
		Revision:   p.Revision,
		Status:     p.Status,
	}
}

func (p *PrimaryDemandMetric) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryDemandMetric starts a primary demand metric in status draft.
func NewPrimaryDemandMetric(code string, name string) *PrimaryDemandMetric {
	return &PrimaryDemandMetric{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		Active:     false,
		Cost:       0.0,
		Region:     "",
		Title:      "",
		Amount:     0.0,
		MarginRate: 0.0,
		UpdatedAt:  0,
		Revision:   0,
		Status:     PrimaryDemandMetricStatusDraft,
	}
}

// PrimaryDemandMetricRule is a rule a primary demand metric must pass. Check returns its problems, or none.
type PrimaryDemandMetricRule interface {
	Check(item *PrimaryDemandMetric) []string
}

type PrimaryDemandMetricCostRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryDemandMetricRule = (*PrimaryDemandMetricCostRangeRule)(nil)

func (p *PrimaryDemandMetricCostRangeRule) Check(item *PrimaryDemandMetric) []string {
	value := item.Cost
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryDemandMetricActiveGuardRule struct {
	Limit float64
}

var _ PrimaryDemandMetricRule = (*PrimaryDemandMetricActiveGuardRule)(nil)

func (p *PrimaryDemandMetricActiveGuardRule) Check(item *PrimaryDemandMetric) []string {
	if item.Active && item.FloorValue > p.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while active", item.FloorValue, p.Limit)}
	}
	return []string{}
}

type PrimaryDemandMetricRequiredNameRule struct {
	Message string
}

var _ PrimaryDemandMetricRule = (*PrimaryDemandMetricRequiredNameRule)(nil)

func (p *PrimaryDemandMetricRequiredNameRule) Check(item *PrimaryDemandMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryDemandMetricRequiredRegionRule struct {
	Message string
}

var _ PrimaryDemandMetricRule = (*PrimaryDemandMetricRequiredRegionRule)(nil)

func (p *PrimaryDemandMetricRequiredRegionRule) Check(item *PrimaryDemandMetric) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryDemandMetricRequiredCodeRule struct {
	Message string
}

var _ PrimaryDemandMetricRule = (*PrimaryDemandMetricRequiredCodeRule)(nil)

func (p *PrimaryDemandMetricRequiredCodeRule) Check(item *PrimaryDemandMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryDemandMetricValidator runs every rule of a primary demand metric.
type PrimaryDemandMetricValidator struct {
	Rules []PrimaryDemandMetricRule
}

func (p *PrimaryDemandMetricValidator) Validate(item *PrimaryDemandMetric) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryDemandMetricValidator) RequireValid(item *PrimaryDemandMetric) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryDemandMetricValidator) ValidateAll(items []*PrimaryDemandMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryDemandMetricValidator() *PrimaryDemandMetricValidator {
	return &PrimaryDemandMetricValidator{
		Rules: []PrimaryDemandMetricRule{
			&PrimaryDemandMetricCostRangeRule{Min: 1.6, Max: 869.5},
			&PrimaryDemandMetricActiveGuardRule{Limit: 0.1},
			&PrimaryDemandMetricRequiredNameRule{Message: "primary demand metric needs this field"},
			&PrimaryDemandMetricRequiredRegionRule{Message: "primary demand metric needs a value"},
			&PrimaryDemandMetricRequiredCodeRule{Message: "primary demand metric needs an entry"},
		},
	}
}

// PrimaryDemandMetricStore keeps primary demand metrics by code.
type PrimaryDemandMetricStore interface {
	Find(code string) (*PrimaryDemandMetric, bool)
	Save(item *PrimaryDemandMetric)
	Remove(code string) bool
	List() []*PrimaryDemandMetric
}

// MemoryPrimaryDemandMetricStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryDemandMetricStore struct {
	Items map[string]*PrimaryDemandMetric
	Order []string
}

var _ PrimaryDemandMetricStore = (*MemoryPrimaryDemandMetricStore)(nil)

func (m *MemoryPrimaryDemandMetricStore) Find(code string) (*PrimaryDemandMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryDemandMetricStore) Save(item *PrimaryDemandMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryDemandMetricStore) Remove(code string) bool {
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

func (m *MemoryPrimaryDemandMetricStore) List() []*PrimaryDemandMetric {
	out := []*PrimaryDemandMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryDemandMetricStore() PrimaryDemandMetricStore {
	return &MemoryPrimaryDemandMetricStore{Items: map[string]*PrimaryDemandMetric{}, Order: []string{}}
}

// CachedPrimaryDemandMetricStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryDemandMetricStore struct {
	Inner  PrimaryDemandMetricStore
	Cache  *cache.TTLCache[*PrimaryDemandMetric]
	Hits   int
	Misses int
}

var _ PrimaryDemandMetricStore = (*CachedPrimaryDemandMetricStore)(nil)

func (c *CachedPrimaryDemandMetricStore) Find(code string) (*PrimaryDemandMetric, bool) {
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

func (c *CachedPrimaryDemandMetricStore) Save(item *PrimaryDemandMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryDemandMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryDemandMetricStore) List() []*PrimaryDemandMetric {
	return c.Inner.List()
}

func NewCachedPrimaryDemandMetricStore(inner PrimaryDemandMetricStore, ttl int, clockValue clock.Clock) PrimaryDemandMetricStore {
	return &CachedPrimaryDemandMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryDemandMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryDemandMetricQuery selects primary demand metrics. Empty fields match all.
type PrimaryDemandMetricQuery struct {
	Region      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (p *PrimaryDemandMetricQuery) Matches(item *PrimaryDemandMetric) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Revision < p.MinRevision {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryDemandMetricQuery) Apply(items []*PrimaryDemandMetric) []*PrimaryDemandMetric {
	matched := collections.Filter(items, func(candidate *PrimaryDemandMetric) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryDemandMetrics(store PrimaryDemandMetricStore, query *PrimaryDemandMetricQuery) []*PrimaryDemandMetric {
	return query.Apply(store.List())
}

// PrimaryDemandMetricAdjuster is one step of the primary demand metric calculation.
type PrimaryDemandMetricAdjuster interface {
	Describe() string
	Adjust(item *PrimaryDemandMetric, value float64) float64
}

type FlaggedPrimaryDemandMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryDemandMetricAdjuster = (*FlaggedPrimaryDemandMetricAdjuster)(nil)

func (f *FlaggedPrimaryDemandMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryDemandMetricAdjuster) Adjust(item *PrimaryDemandMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPrimaryDemandMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryDemandMetricAdjuster = (*TieredPrimaryDemandMetricAdjuster)(nil)

func (tpdma *TieredPrimaryDemandMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpdma.Bounds))
}

func (tpdma *TieredPrimaryDemandMetricAdjuster) Adjust(item *PrimaryDemandMetric, value float64) float64 {
	for index := range len(tpdma.Bounds) {
		if value <= tpdma.Bounds[index] && index < len(tpdma.Rates) {
			return value * tpdma.Rates[index]
		}
	}
	return value
}

type PrimaryDemandMetricAmountOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryDemandMetricAdjuster = (*PrimaryDemandMetricAmountOffsetAdjuster)(nil)

func (p *PrimaryDemandMetricAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", p.Weight)
}

func (p *PrimaryDemandMetricAmountOffsetAdjuster) Adjust(item *PrimaryDemandMetric, value float64) float64 {
	return value + item.Amount*p.Weight
}

// PrimaryDemandMetricEngine runs the primary demand metric steps in order and keeps a trace of each.
type PrimaryDemandMetricEngine struct {
	Steps   []PrimaryDemandMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryDemandMetricEngine) Evaluate(item *PrimaryDemandMetric) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryDemandMetricEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryDemandMetricEngine) EvaluateAll(items []*PrimaryDemandMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryDemandMetricEngine(flagsValue *flags.Registry) *PrimaryDemandMetricEngine {
	return &PrimaryDemandMetricEngine{
		Steps: []PrimaryDemandMetricAdjuster{
			&FlaggedPrimaryDemandMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-demand-metric-rolling",
				Percent: -3.0,
			},
			&TieredPrimaryDemandMetricAdjuster{
				Bounds: []float64{1585.0, 5236.0, 6062.0, 8835.0},
				Rates:  []float64{0.93, 0.94, 0.88, 1.04},
			},
			&PrimaryDemandMetricAmountOffsetAdjuster{Weight: 0.13},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 36470.9,
	}
}

// PrimaryDemandMetricReport totals of primary demand metrics by region.
type PrimaryDemandMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryDemandMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryDemandMetricReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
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

func BuildPrimaryDemandMetricReport(title string, items []*PrimaryDemandMetric, clockValue clock.Clock) *PrimaryDemandMetricReport {
	groups := collections.GroupBy(items, func(entry *PrimaryDemandMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryDemandMetric) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryDemandMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePrimaryDemandMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryDemandMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PrimaryDemandMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
