package baseline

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

// CohortSegmentStatus where a cohort segment is in its life cycle.
type CohortSegmentStatus string

const (
	CohortSegmentStatusIdle     CohortSegmentStatus = "idle"
	CohortSegmentStatusWarming  CohortSegmentStatus = "warming"
	CohortSegmentStatusReady    CohortSegmentStatus = "ready"
	CohortSegmentStatusDraining CohortSegmentStatus = "draining"
	CohortSegmentStatusStopped  CohortSegmentStatus = "stopped"
)

// CohortSegment is one cohort segment, with what the planners need to act on it.
type CohortSegment struct {
	Code         string
	Label        string
	ListPrice    float64
	ReorderPoint int
	Discount     float64
	Rate         float64
	UnitPrice    float64
	Status       CohortSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortSegment) IsTerminal() bool {
	switch c.Status {
	case CohortSegmentStatusStopped:
		return true
	}
	return false
}

func (c *CohortSegment) CanMoveTo(next CohortSegmentStatus) bool {
	switch c.Status {
	case CohortSegmentStatusIdle:
		return next == CohortSegmentStatusDraining
	case CohortSegmentStatusWarming:
		switch next {
		case CohortSegmentStatusDraining, CohortSegmentStatusStopped:
			return true
		}
		return false
	case CohortSegmentStatusReady:
		return next == CohortSegmentStatusDraining || next == CohortSegmentStatusStopped
	case CohortSegmentStatusDraining:
		return next == CohortSegmentStatusStopped
	}
	return false
}

func (c *CohortSegment) MoveTo(next CohortSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cohort segment", c.Code)
}

func (c *CohortSegment) WeightedVolume() float64 {
	return math.Round((float64(c.ReorderPoint)+c.Discount)*100) / 100
}

func (c *CohortSegment) Copy() *CohortSegment {
	return &CohortSegment{
		Code:         c.Code,
		Label:        c.Label,
		ListPrice:    c.ListPrice,
		ReorderPoint: c.ReorderPoint,
		Discount:     c.Discount,
		Rate:         c.Rate,
		UnitPrice:    c.UnitPrice,
		Status:       c.Status,
	}
}

func (c *CohortSegment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortSegment starts a cohort segment in status idle.
func NewCohortSegment(code string, label string) *CohortSegment {
	return &CohortSegment{
		Code:         code,
		Label:        label,
		ListPrice:    0.0,
		ReorderPoint: 0,
		Discount:     0.0,
		Rate:         0.0,
		UnitPrice:    0.0,
		Status:       CohortSegmentStatusIdle,
	}
}

// CohortSegmentRule is a rule a cohort segment must pass. Check returns its problems, or none.
type CohortSegmentRule interface {
	Check(item *CohortSegment) []string
}

type CohortSegmentRateRangeRule struct {
	Min float64
	Max float64
}

var _ CohortSegmentRule = (*CohortSegmentRateRangeRule)(nil)

func (c *CohortSegmentRateRangeRule) Check(item *CohortSegment) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortSegmentRequiredLabelRule struct {
	Message string
}

var _ CohortSegmentRule = (*CohortSegmentRequiredLabelRule)(nil)

func (c *CohortSegmentRequiredLabelRule) Check(item *CohortSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortSegmentListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CohortSegmentRule = (*CohortSegmentListPriceRangeRule)(nil)

func (c *CohortSegmentListPriceRangeRule) Check(item *CohortSegment) []string {
	value := item.ListPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CohortSegmentValidator runs every rule of a cohort segment.
type CohortSegmentValidator struct {
	Rules []CohortSegmentRule
}

func (c *CohortSegmentValidator) Validate(item *CohortSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortSegmentValidator) RequireValid(item *CohortSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortSegmentValidator) ValidateAll(items []*CohortSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortSegmentValidator() *CohortSegmentValidator {
	return &CohortSegmentValidator{
		Rules: []CohortSegmentRule{
			&CohortSegmentRateRangeRule{Min: 6.7, Max: 4416.0},
			&CohortSegmentRequiredLabelRule{Message: "cohort segment needs this field"},
			&CohortSegmentListPriceRangeRule{Min: 2.2, Max: 792.6},
		},
	}
}

// CohortSegmentStore keeps cohort segments by code.
type CohortSegmentStore interface {
	Find(code string) (*CohortSegment, bool)
	Save(item *CohortSegment)
	Remove(code string) bool
	List() []*CohortSegment
}

// MemoryCohortSegmentStore keeps records in memory, in the order they were first saved.
type MemoryCohortSegmentStore struct {
	Items map[string]*CohortSegment
	Order []string
}

var _ CohortSegmentStore = (*MemoryCohortSegmentStore)(nil)

func (m *MemoryCohortSegmentStore) Find(code string) (*CohortSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortSegmentStore) Save(item *CohortSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortSegmentStore) Remove(code string) bool {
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

func (m *MemoryCohortSegmentStore) List() []*CohortSegment {
	out := []*CohortSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortSegmentStore() CohortSegmentStore {
	return &MemoryCohortSegmentStore{Items: map[string]*CohortSegment{}, Order: []string{}}
}

// CachedCohortSegmentStore serves reads from a short-lived cache in front of another store.
type CachedCohortSegmentStore struct {
	Inner  CohortSegmentStore
	Cache  *cache.TTLCache[*CohortSegment]
	Hits   int
	Misses int
}

var _ CohortSegmentStore = (*CachedCohortSegmentStore)(nil)

func (c *CachedCohortSegmentStore) Find(code string) (*CohortSegment, bool) {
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

func (c *CachedCohortSegmentStore) Save(item *CohortSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortSegmentStore) List() []*CohortSegment {
	return c.Inner.List()
}

func NewCachedCohortSegmentStore(inner CohortSegmentStore, ttl int, clockValue clock.Clock) CohortSegmentStore {
	return &CachedCohortSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortSegmentQuery selects cohort segments. Empty fields match all.
type CohortSegmentQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CohortSegmentQuery) Matches(item *CohortSegment) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortSegmentQuery) Apply(items []*CohortSegment) []*CohortSegment {
	matched := collections.Filter(items, func(candidate *CohortSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortSegments(store CohortSegmentStore, query *CohortSegmentQuery) []*CohortSegment {
	return query.Apply(store.List())
}

// CohortSegmentFactor is one step of the cohort segment calculation.
type CohortSegmentFactor interface {
	Describe() string
	Adjust(item *CohortSegment, value float64) float64
}

type LabelCohortSegmentAdjuster struct {
	Factors map[string]float64
}

var _ CohortSegmentFactor = (*LabelCohortSegmentAdjuster)(nil)

func (l *LabelCohortSegmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCohortSegmentAdjuster) Adjust(item *CohortSegment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCohortSegmentAdjuster struct {
	Cap float64
}

var _ CohortSegmentFactor = (*CapCohortSegmentAdjuster)(nil)

func (c *CapCohortSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortSegmentAdjuster) Adjust(item *CohortSegment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCohortSegmentAdjuster struct {
	Percent float64
}

var _ CohortSegmentFactor = (*PercentCohortSegmentAdjuster)(nil)

func (p *PercentCohortSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortSegmentAdjuster) Adjust(item *CohortSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCohortSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortSegmentFactor = (*TieredCohortSegmentAdjuster)(nil)

func (tcsa *TieredCohortSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredCohortSegmentAdjuster) Adjust(item *CohortSegment, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

// CohortSegmentEngine runs the cohort segment steps in order and keeps a trace of each.
type CohortSegmentEngine struct {
	Steps   []CohortSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortSegmentEngine) Evaluate(item *CohortSegment) float64 {
	current := item.WeightedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortSegmentEngine) EvaluateAll(items []*CohortSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCohortSegmentEngine() *CohortSegmentEngine {
	return &CohortSegmentEngine{
		Steps: []CohortSegmentFactor{
			&LabelCohortSegmentAdjuster{
				Factors: map[string]float64{"central": 0.82, "east": 0.76, "south": 1.06},
			},
			&CapCohortSegmentAdjuster{Cap: 36915.0},
			&PercentCohortSegmentAdjuster{Percent: -1.0},
			&TieredCohortSegmentAdjuster{
				Bounds: []float64{126.0, 3895.0, 6604.0, 9446.0},
				Rates:  []float64{1.0, 1.08, 0.8, 0.98},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 93162.5,
	}
}

// CohortSegmentView how screens and exports show a cohort segment.
type CohortSegmentView struct {
	Code          string
	Label         string
	ListPrice     string
	ReorderPoint  string
	Discount      string
	RateText      string
	UnitPriceText string
	StatusLabel   string
}

func ToCohortSegmentView(item *CohortSegment) *CohortSegmentView {
	return &CohortSegmentView{
		Code:          text.Truncate(item.Code, 64),
		Label:         item.Label,
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		RateText:      strconv.FormatFloat(item.Rate, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCohortSegmentViews(items []*CohortSegment) []*CohortSegmentView {
	views := []*CohortSegmentView{}
	for _, item := range items {
		views = append(views, ToCohortSegmentView(item))
	}
	return views
}

func SumCohortSegmentView(view *CohortSegmentView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedListPrice + float64(parsedReorderPoint) + parsedDiscount, nil
}

// CohortSegmentReport totals of cohort segments by label.
type CohortSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortSegmentReport(title string, items []*CohortSegment, clockValue clock.Clock) *CohortSegmentReport {
	groups := collections.GroupBy(items, func(entry *CohortSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortSegment) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CohortSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func CohortSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
