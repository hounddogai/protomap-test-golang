// Package summary holds the planogram summary records of assortment's planogram work, and the rules, stores,
// and calculations around them.
package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramSummaryStatus where a planogram summary is in its life cycle.
type PlanogramSummaryStatus string

const (
	PlanogramSummaryStatusNew     PlanogramSummaryStatus = "new"
	PlanogramSummaryStatusQueued  PlanogramSummaryStatus = "queued"
	PlanogramSummaryStatusRunning PlanogramSummaryStatus = "running"
	PlanogramSummaryStatusDone    PlanogramSummaryStatus = "done"
	PlanogramSummaryStatusFailed  PlanogramSummaryStatus = "failed"
)

// PlanogramSummary is a planogram summary. Its code is unique within a tenant.
type PlanogramSummary struct {
	Code      string
	Label     string
	Maximum   float64
	CreatedAt int
	Discount  float64
	Cost      float64
	PackSize  int
	Status    PlanogramSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramSummary) IsTerminal() bool {
	switch p.Status {
	case PlanogramSummaryStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramSummary) CanMoveTo(next PlanogramSummaryStatus) bool {
	switch p.Status {
	case PlanogramSummaryStatusNew:
		switch next {
		case PlanogramSummaryStatusQueued:
			return true
		}
		return false
	case PlanogramSummaryStatusQueued:
		return next == PlanogramSummaryStatusRunning || next == PlanogramSummaryStatusFailed
	case PlanogramSummaryStatusRunning:
		return next == PlanogramSummaryStatusDone || next == PlanogramSummaryStatusFailed
	case PlanogramSummaryStatusDone:
		return next == PlanogramSummaryStatusFailed
	}
	return false
}

func (p *PlanogramSummary) MoveTo(next PlanogramSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "planogram summary", p.Code)
}

func (p *PlanogramSummary) WeightedLoad() float64 {
	return math.Round(float64(p.CreatedAt)*p.Cost*100) / 100
}

func (p *PlanogramSummary) Copy() *PlanogramSummary {
	return &PlanogramSummary{
		Code:      p.Code,
		Label:     p.Label,
		Maximum:   p.Maximum,
		CreatedAt: p.CreatedAt,
		Discount:  p.Discount,
		Cost:      p.Cost,
		PackSize:  p.PackSize,
		Status:    p.Status,
	}
}

func (p *PlanogramSummary) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPlanogramSummary starts a planogram summary in status new.
func NewPlanogramSummary(code string, label string) *PlanogramSummary {
	return &PlanogramSummary{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		CreatedAt: 0,
		Discount:  0.0,
		Cost:      0.0,
		PackSize:  0,
		Status:    PlanogramSummaryStatusNew,
	}
}

// PlanogramSummaryRule is a rule a planogram summary must pass. Check returns its problems, or none.
type PlanogramSummaryRule interface {
	Check(item *PlanogramSummary) []string
}

type PlanogramSummaryCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ PlanogramSummaryRule = (*PlanogramSummaryCreatedAtRangeRule)(nil)

func (p *PlanogramSummaryCreatedAtRangeRule) Check(item *PlanogramSummary) []string {
	value := item.CreatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramSummaryDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramSummaryRule = (*PlanogramSummaryDiscountRangeRule)(nil)

func (p *PlanogramSummaryDiscountRangeRule) Check(item *PlanogramSummary) []string {
	value := item.Discount
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramSummaryRequiredLabelRule struct {
	Message string
}

var _ PlanogramSummaryRule = (*PlanogramSummaryRequiredLabelRule)(nil)

func (p *PlanogramSummaryRequiredLabelRule) Check(item *PlanogramSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramSummaryAllowedCodeRule struct {
	Allowed []string
}

var _ PlanogramSummaryRule = (*PlanogramSummaryAllowedCodeRule)(nil)

func (p *PlanogramSummaryAllowedCodeRule) Check(item *PlanogramSummary) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

// PlanogramSummaryValidator runs every rule of a planogram summary.
type PlanogramSummaryValidator struct {
	Rules []PlanogramSummaryRule
}

func (p *PlanogramSummaryValidator) Validate(item *PlanogramSummary) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramSummaryValidator) RequireValid(item *PlanogramSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramSummaryValidator) ValidateAll(items []*PlanogramSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramSummaryValidator() *PlanogramSummaryValidator {
	return &PlanogramSummaryValidator{
		Rules: []PlanogramSummaryRule{
			&PlanogramSummaryCreatedAtRangeRule{Min: 80, Max: 3600},
			&PlanogramSummaryDiscountRangeRule{Min: 6.5, Max: 2271.9},
			&PlanogramSummaryRequiredLabelRule{Message: "planogram summary needs a value"},
			&PlanogramSummaryAllowedCodeRule{Allowed: []string{"lenient"}},
		},
	}
}

// PlanogramSummaryStore keeps planogram summaries by code.
type PlanogramSummaryStore interface {
	Find(code string) (*PlanogramSummary, bool)
	Save(item *PlanogramSummary)
	Remove(code string) bool
	List() []*PlanogramSummary
}

// MemoryPlanogramSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramSummaryStore struct {
	Items map[string]*PlanogramSummary
	Order []string
}

var _ PlanogramSummaryStore = (*MemoryPlanogramSummaryStore)(nil)

func (m *MemoryPlanogramSummaryStore) Find(code string) (*PlanogramSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramSummaryStore) Save(item *PlanogramSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramSummaryStore) Remove(code string) bool {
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

func (m *MemoryPlanogramSummaryStore) List() []*PlanogramSummary {
	out := []*PlanogramSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramSummaryStore() PlanogramSummaryStore {
	return &MemoryPlanogramSummaryStore{Items: map[string]*PlanogramSummary{}, Order: []string{}}
}

// CachedPlanogramSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramSummaryStore struct {
	Inner  PlanogramSummaryStore
	Cache  *cache.TTLCache[*PlanogramSummary]
	Hits   int
	Misses int
}

var _ PlanogramSummaryStore = (*CachedPlanogramSummaryStore)(nil)

func (c *CachedPlanogramSummaryStore) Find(code string) (*PlanogramSummary, bool) {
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

func (c *CachedPlanogramSummaryStore) Save(item *PlanogramSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramSummaryStore) List() []*PlanogramSummary {
	return c.Inner.List()
}

func NewCachedPlanogramSummaryStore(inner PlanogramSummaryStore, ttl int, clockValue clock.Clock) PlanogramSummaryStore {
	return &CachedPlanogramSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramSummaryQuery selects planogram summaries. Empty fields match all.
type PlanogramSummaryQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (p *PlanogramSummaryQuery) Matches(item *PlanogramSummary) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.CreatedAt < p.MinCreatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramSummaryQuery) Apply(items []*PlanogramSummary) []*PlanogramSummary {
	matched := collections.Filter(items, func(candidate *PlanogramSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramSummaries(store PlanogramSummaryStore, query *PlanogramSummaryQuery) []*PlanogramSummary {
	return query.Apply(store.List())
}

// PlanogramSummaryFactor is one step of the planogram summary calculation.
type PlanogramSummaryFactor interface {
	Describe() string
	Adjust(item *PlanogramSummary, value float64) float64
}

type RoundingPlanogramSummaryAdjuster struct {
	Step float64
}

var _ PlanogramSummaryFactor = (*RoundingPlanogramSummaryAdjuster)(nil)

func (r *RoundingPlanogramSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramSummaryAdjuster) Adjust(item *PlanogramSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPlanogramSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramSummaryFactor = (*TieredPlanogramSummaryAdjuster)(nil)

func (tpsa *TieredPlanogramSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsa.Bounds))
}

func (tpsa *TieredPlanogramSummaryAdjuster) Adjust(item *PlanogramSummary, value float64) float64 {
	for index := range len(tpsa.Bounds) {
		if value <= tpsa.Bounds[index] && index < len(tpsa.Rates) {
			return value * tpsa.Rates[index]
		}
	}
	return value
}

type LabelPlanogramSummaryAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramSummaryFactor = (*LabelPlanogramSummaryAdjuster)(nil)

func (l *LabelPlanogramSummaryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPlanogramSummaryAdjuster) Adjust(item *PlanogramSummary, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPlanogramSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramSummaryFactor = (*FlaggedPlanogramSummaryAdjuster)(nil)

func (f *FlaggedPlanogramSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramSummaryAdjuster) Adjust(item *PlanogramSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPlanogramSummaryAdjuster struct {
	Minimum float64
}

var _ PlanogramSummaryFactor = (*MinimumPlanogramSummaryAdjuster)(nil)

func (m *MinimumPlanogramSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramSummaryAdjuster) Adjust(item *PlanogramSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PlanogramSummaryEngine runs the planogram summary steps in order and keeps a trace of each.
type PlanogramSummaryEngine struct {
	Steps   []PlanogramSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramSummaryEngine) Run(item *PlanogramSummary) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramSummaryEngine) EvaluateAll(items []*PlanogramSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramSummaryEngine(flagsValue *flags.Registry) *PlanogramSummaryEngine {
	return &PlanogramSummaryEngine{
		Steps: []PlanogramSummaryFactor{
			&RoundingPlanogramSummaryAdjuster{Step: 1.0},
			&TieredPlanogramSummaryAdjuster{
				Bounds: []float64{259.0, 961.0, 4023.0},
				Rates:  []float64{0.93, 1.15, 1.04},
			},
			&LabelPlanogramSummaryAdjuster{Factors: map[string]float64{"central": 1.39}},
			&FlaggedPlanogramSummaryAdjuster{Flags: flagsValue, Flag: "planogram-summary-tiered", Percent: 2.3},
			&MinimumPlanogramSummaryAdjuster{Minimum: 47.1},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 5365.0,
	}
}

// PlanogramSummaryView how screens and exports show a planogram summary.
type PlanogramSummaryView struct {
	CodeText    string
	Label       string
	MaximumText string
	CreatedAt   string
	Discount    string
	CostText    string
	PackSize    string
	StatusLabel string
}

func ToPlanogramSummaryView(item *PlanogramSummary) *PlanogramSummaryView {
	return &PlanogramSummaryView{
		CodeText:    item.Code,
		Label:       item.Label,
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramSummaryViews(items []*PlanogramSummary) []*PlanogramSummaryView {
	views := []*PlanogramSummaryView{}
	for _, item := range items {
		views = append(views, ToPlanogramSummaryView(item))
	}
	return views
}

func SumPlanogramSummaryView(view *PlanogramSummaryView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedMaximum + float64(parsedCreatedAt) + parsedDiscount, nil
}

// PlanogramSummaryReport totals of planogram summaries by label.
type PlanogramSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramSummaryReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPlanogramSummaryReport(title string, items []*PlanogramSummary, clockValue clock.Clock) *PlanogramSummaryReport {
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
	return &PlanogramSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PlanogramSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PlanogramSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbePlanogramSummary runs the default retry policy against a probe that succeeds late.
func ProbePlanogramSummary() int {
	policy := retry.DefaultPolicy("planogram-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
