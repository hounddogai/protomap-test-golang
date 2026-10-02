package proposalbatch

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

// OrderProposalScoreStatus where a order proposal score is in its life cycle.
type OrderProposalScoreStatus string

const (
	OrderProposalScoreStatusCreated   OrderProposalScoreStatus = "created"
	OrderProposalScoreStatusValidated OrderProposalScoreStatus = "validated"
	OrderProposalScoreStatusPublished OrderProposalScoreStatus = "published"
	OrderProposalScoreStatusRetired   OrderProposalScoreStatus = "retired"
)

// OrderProposalScore is a order proposal score as the order proposal team keeps it.
type OrderProposalScore struct {
	Code      string
	Name      string
	Reviewer  string
	Brand     string
	UpdatedAt int
	ShelfCode string
	Limit     int
	Revision  int
	Maximum   float64
	Phone     string
	Status    OrderProposalScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalScore) IsTerminal() bool {
	switch o.Status {
	case OrderProposalScoreStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalScore) CanMoveTo(next OrderProposalScoreStatus) bool {
	switch o.Status {
	case OrderProposalScoreStatusCreated:
		return next == OrderProposalScoreStatusValidated
	case OrderProposalScoreStatusValidated:
		switch next {
		case OrderProposalScoreStatusPublished:
			return true
		}
		return false
	case OrderProposalScoreStatusPublished:
		switch next {
		case OrderProposalScoreStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalScore) MoveTo(next OrderProposalScoreStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal score %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	o.Revision += 1
	return nil
}

func (o *OrderProposalScore) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Name)
}

func (o *OrderProposalScore) AdjustedTotal() float64 {
	return math.Round(float64(o.Revision)*o.Maximum*100) / 100
}

func (o *OrderProposalScore) Copy() *OrderProposalScore {
	return &OrderProposalScore{
		Code:      o.Code,
		Name:      o.Name,
		Reviewer:  o.Reviewer,
		Brand:     o.Brand,
		UpdatedAt: o.UpdatedAt,
		ShelfCode: o.ShelfCode,
		Limit:     o.Limit,
		Revision:  o.Revision,
		Maximum:   o.Maximum,
		Phone:     o.Phone,
		Status:    o.Status,
	}
}

func (o *OrderProposalScore) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOrderProposalScore starts a order proposal score in status created.
func NewOrderProposalScore(code string, name string) *OrderProposalScore {
	return &OrderProposalScore{
		Code:      code,
		Name:      name,
		Reviewer:  "",
		Brand:     "",
		UpdatedAt: 0,
		ShelfCode: "",
		Limit:     0,
		Revision:  0,
		Maximum:   0.0,
		Phone:     "",
		Status:    OrderProposalScoreStatusCreated,
	}
}

// OrderProposalScoreRule is a rule a order proposal score must pass. Check returns its problems, or none.
type OrderProposalScoreRule interface {
	Check(item *OrderProposalScore) []string
}

type OrderProposalScoreRequiredNameRule struct {
	Message string
}

var _ OrderProposalScoreRule = (*OrderProposalScoreRequiredNameRule)(nil)

func (o *OrderProposalScoreRequiredNameRule) Check(item *OrderProposalScore) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalScoreReviewerLengthRule struct {
	MaxLength int
}

var _ OrderProposalScoreRule = (*OrderProposalScoreReviewerLengthRule)(nil)

func (o *OrderProposalScoreReviewerLengthRule) Check(item *OrderProposalScore) []string {
	size := len(item.Reviewer)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalScoreMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalScoreRule = (*OrderProposalScoreMaximumRangeRule)(nil)

func (o *OrderProposalScoreMaximumRangeRule) Check(item *OrderProposalScore) []string {
	value := item.Maximum
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalScoreAllowedCodeRule struct {
	Allowed []string
}

var _ OrderProposalScoreRule = (*OrderProposalScoreAllowedCodeRule)(nil)

func (o *OrderProposalScoreAllowedCodeRule) Check(item *OrderProposalScore) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type OrderProposalScoreRevisionRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalScoreRule = (*OrderProposalScoreRevisionRangeRule)(nil)

func (o *OrderProposalScoreRevisionRangeRule) Check(item *OrderProposalScore) []string {
	value := item.Revision
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, o.Max))
	}
	return problems
}

// OrderProposalScoreValidator runs every rule of a order proposal score.
type OrderProposalScoreValidator struct {
	Rules []OrderProposalScoreRule
}

func (o *OrderProposalScoreValidator) Validate(item *OrderProposalScore) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (o *OrderProposalScoreValidator) RequireValid(item *OrderProposalScore) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalScoreValidator) ValidateAll(items []*OrderProposalScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalScoreValidator() *OrderProposalScoreValidator {
	return &OrderProposalScoreValidator{
		Rules: []OrderProposalScoreRule{
			&OrderProposalScoreRequiredNameRule{Message: "order proposal score needs a value"},
			&OrderProposalScoreReviewerLengthRule{MaxLength: 64},
			&OrderProposalScoreMaximumRangeRule{Min: 4.6, Max: 4298.3},
			&OrderProposalScoreAllowedCodeRule{Allowed: []string{"regional", "regional", "rolling"}},
			&OrderProposalScoreRevisionRangeRule{Min: 32, Max: 120},
		},
	}
}

// OrderProposalScoreStore keeps order proposal scores by code.
type OrderProposalScoreStore interface {
	Find(code string) (*OrderProposalScore, bool)
	Save(item *OrderProposalScore)
	Remove(code string) bool
	List() []*OrderProposalScore
}

// MemoryOrderProposalScoreStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalScoreStore struct {
	Items map[string]*OrderProposalScore
	Order []string
}

var _ OrderProposalScoreStore = (*MemoryOrderProposalScoreStore)(nil)

func (m *MemoryOrderProposalScoreStore) Find(code string) (*OrderProposalScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalScoreStore) Save(item *OrderProposalScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalScoreStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalScoreStore) List() []*OrderProposalScore {
	out := []*OrderProposalScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalScoreStore() OrderProposalScoreStore {
	return &MemoryOrderProposalScoreStore{Items: map[string]*OrderProposalScore{}, Order: []string{}}
}

// CachedOrderProposalScoreStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalScoreStore struct {
	Inner  OrderProposalScoreStore
	Cache  *cache.TTLCache[*OrderProposalScore]
	Hits   int
	Misses int
}

var _ OrderProposalScoreStore = (*CachedOrderProposalScoreStore)(nil)

func (c *CachedOrderProposalScoreStore) Find(code string) (*OrderProposalScore, bool) {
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

func (c *CachedOrderProposalScoreStore) Save(item *OrderProposalScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalScoreStore) List() []*OrderProposalScore {
	return c.Inner.List()
}

func NewCachedOrderProposalScoreStore(inner OrderProposalScoreStore, ttl int, clockValue clock.Clock) OrderProposalScoreStore {
	return &CachedOrderProposalScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalScoreQuery selects order proposal scores. Empty fields match all.
type OrderProposalScoreQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (o *OrderProposalScoreQuery) Matches(item *OrderProposalScore) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.Revision < o.MinRevision {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalScoreQuery) Apply(items []*OrderProposalScore) []*OrderProposalScore {
	matched := collections.Filter(items, func(candidate *OrderProposalScore) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalScores(store OrderProposalScoreStore, query *OrderProposalScoreQuery) []*OrderProposalScore {
	return query.Apply(store.List())
}

// OrderProposalScoreAdjuster is one step of the order proposal score calculation.
type OrderProposalScoreAdjuster interface {
	Describe() string
	Adjust(item *OrderProposalScore, value float64) float64
}

type NameOrderProposalScoreAdjuster struct {
	Factors map[string]float64
}

var _ OrderProposalScoreAdjuster = (*NameOrderProposalScoreAdjuster)(nil)

func (n *NameOrderProposalScoreAdjuster) Describe() string {
	return "by name"
}

func (n *NameOrderProposalScoreAdjuster) Adjust(item *OrderProposalScore, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOrderProposalScoreAdjuster struct {
	Cap float64
}

var _ OrderProposalScoreAdjuster = (*CapOrderProposalScoreAdjuster)(nil)

func (c *CapOrderProposalScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalScoreAdjuster) Adjust(item *OrderProposalScore, value float64) float64 {
	return min(value, c.Cap)
}

type TieredOrderProposalScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OrderProposalScoreAdjuster = (*TieredOrderProposalScoreAdjuster)(nil)

func (topsa *TieredOrderProposalScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(topsa.Bounds))
}

func (topsa *TieredOrderProposalScoreAdjuster) Adjust(item *OrderProposalScore, value float64) float64 {
	for index := range len(topsa.Bounds) {
		if value <= topsa.Bounds[index] && index < len(topsa.Rates) {
			return value * topsa.Rates[index]
		}
	}
	return value
}

type PercentOrderProposalScoreAdjuster struct {
	Percent float64
}

var _ OrderProposalScoreAdjuster = (*PercentOrderProposalScoreAdjuster)(nil)

func (p *PercentOrderProposalScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalScoreAdjuster) Adjust(item *OrderProposalScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumOrderProposalScoreAdjuster struct {
	Minimum float64
}

var _ OrderProposalScoreAdjuster = (*MinimumOrderProposalScoreAdjuster)(nil)

func (m *MinimumOrderProposalScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalScoreAdjuster) Adjust(item *OrderProposalScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OrderProposalScoreEngine runs the order proposal score steps in order and keeps a trace of each.
type OrderProposalScoreEngine struct {
	Steps   []OrderProposalScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalScoreEngine) Compute(item *OrderProposalScore) float64 {
	current := item.AdjustedTotal()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalScoreEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalScoreEngine) EvaluateAll(items []*OrderProposalScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOrderProposalScoreEngine() *OrderProposalScoreEngine {
	return &OrderProposalScoreEngine{
		Steps: []OrderProposalScoreAdjuster{
			&NameOrderProposalScoreAdjuster{Factors: map[string]float64{"central": 1.25, "north": 0.83}},
			&CapOrderProposalScoreAdjuster{Cap: 46884.0},
			&TieredOrderProposalScoreAdjuster{
				Bounds: []float64{4144.0, 9206.0, 9639.0},
				Rates:  []float64{0.81, 1.07, 1.1},
			},
			&PercentOrderProposalScoreAdjuster{Percent: 7.5},
			&MinimumOrderProposalScoreAdjuster{Minimum: 9.2},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 39301.7,
	}
}

// OrderProposalScoreReport totals of order proposal scores by name.
type OrderProposalScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalScoreReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalScoreReport(title string, items []*OrderProposalScore, clockValue clock.Clock) *OrderProposalScoreReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalScore) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func OrderProposalScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OrderProposalScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
