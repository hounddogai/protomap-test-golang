package window

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacySettlementMetricStatus where a legacy settlement metric is in its life cycle.
type LegacySettlementMetricStatus string

const (
	LegacySettlementMetricStatusCreated   LegacySettlementMetricStatus = "created"
	LegacySettlementMetricStatusValidated LegacySettlementMetricStatus = "validated"
	LegacySettlementMetricStatusPublished LegacySettlementMetricStatus = "published"
	LegacySettlementMetricStatusRetired   LegacySettlementMetricStatus = "retired"
)

// LegacySettlementMetric is one legacy settlement metric, with what the planners need to act on it.
type LegacySettlementMetric struct {
	Code      string
	Title     string
	Ratio     float64
	ShelfCode string
	Tags      []string
	Name      string
	Status    LegacySettlementMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacySettlementMetric) IsTerminal() bool {
	switch l.Status {
	case LegacySettlementMetricStatusRetired:
		return true
	}
	return false
}

func (l *LegacySettlementMetric) CanMoveTo(next LegacySettlementMetricStatus) bool {
	switch l.Status {
	case LegacySettlementMetricStatusCreated:
		switch next {
		case LegacySettlementMetricStatusPublished:
			return true
		}
		return false
	case LegacySettlementMetricStatusValidated:
		switch next {
		case LegacySettlementMetricStatusPublished:
			return true
		}
		return false
	case LegacySettlementMetricStatusPublished:
		return next == LegacySettlementMetricStatusRetired
	}
	return false
}

func (l *LegacySettlementMetric) MoveTo(next LegacySettlementMetricStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy settlement metric %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacySettlementMetric) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LegacySettlementMetric) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LegacySettlementMetric) MeasuredValue() float64 {
	return l.Ratio
}

func (l *LegacySettlementMetric) Copy() *LegacySettlementMetric {
	return &LegacySettlementMetric{
		Code:      l.Code,
		Title:     l.Title,
		Ratio:     l.Ratio,
		ShelfCode: l.ShelfCode,
		Tags:      l.Tags,
		Name:      l.Name,
		Status:    l.Status,
	}
}

func (l *LegacySettlementMetric) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacySettlementMetric starts a legacy settlement metric in status created.
func NewLegacySettlementMetric(code string, title string) *LegacySettlementMetric {
	return &LegacySettlementMetric{
		Code:      code,
		Title:     title,
		Ratio:     0.0,
		ShelfCode: "",
		Tags:      []string{},
		Name:      "",
		Status:    LegacySettlementMetricStatusCreated,
	}
}

// LegacySettlementMetricRule is a rule a legacy settlement metric must pass. Check returns its problems, or
// none.
type LegacySettlementMetricRule interface {
	Check(item *LegacySettlementMetric) []string
}

type LegacySettlementMetricTitleLengthRule struct {
	MaxLength int
}

var _ LegacySettlementMetricRule = (*LegacySettlementMetricTitleLengthRule)(nil)

func (l *LegacySettlementMetricTitleLengthRule) Check(item *LegacySettlementMetric) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacySettlementMetricTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ LegacySettlementMetricRule = (*LegacySettlementMetricTagsLimitRule)(nil)

func (l *LegacySettlementMetricTagsLimitRule) Check(item *LegacySettlementMetric) []string {
	problems := []string{}
	if len(item.Tags) > l.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), l.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(l.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type LegacySettlementMetricRequiredShelfCodeRule struct {
	Message string
}

var _ LegacySettlementMetricRule = (*LegacySettlementMetricRequiredShelfCodeRule)(nil)

func (l *LegacySettlementMetricRequiredShelfCodeRule) Check(item *LegacySettlementMetric) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacySettlementMetricRatioRangeRule struct {
	Min float64
	Max float64
}

var _ LegacySettlementMetricRule = (*LegacySettlementMetricRatioRangeRule)(nil)

func (l *LegacySettlementMetricRatioRangeRule) Check(item *LegacySettlementMetric) []string {
	value := item.Ratio
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacySettlementMetricValidator runs every rule of a legacy settlement metric.
type LegacySettlementMetricValidator struct {
	Rules []LegacySettlementMetricRule
}

func (l *LegacySettlementMetricValidator) Validate(item *LegacySettlementMetric) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacySettlementMetricValidator) RequireValid(item *LegacySettlementMetric) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacySettlementMetricValidator) ValidateAll(items []*LegacySettlementMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacySettlementMetricValidator() *LegacySettlementMetricValidator {
	return &LegacySettlementMetricValidator{
		Rules: []LegacySettlementMetricRule{
			&LegacySettlementMetricTitleLengthRule{MaxLength: 16},
			&LegacySettlementMetricTagsLimitRule{MaxCount: 16, Banned: []string{"strict", "capped", "adaptive"}},
			&LegacySettlementMetricRequiredShelfCodeRule{Message: "legacy settlement metric needs a value"},
			&LegacySettlementMetricRatioRangeRule{Min: 5.6, Max: 808.8},
		},
	}
}

// LegacySettlementMetricStore keeps legacy settlement metrics by code.
type LegacySettlementMetricStore interface {
	Find(code string) (*LegacySettlementMetric, bool)
	Save(item *LegacySettlementMetric)
	Remove(code string) bool
	List() []*LegacySettlementMetric
}

// MemoryLegacySettlementMetricStore keeps records in memory, in the order they were first saved.
type MemoryLegacySettlementMetricStore struct {
	Items map[string]*LegacySettlementMetric
	Order []string
}

var _ LegacySettlementMetricStore = (*MemoryLegacySettlementMetricStore)(nil)

func (m *MemoryLegacySettlementMetricStore) Find(code string) (*LegacySettlementMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacySettlementMetricStore) Save(item *LegacySettlementMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacySettlementMetricStore) Remove(code string) bool {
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

func (m *MemoryLegacySettlementMetricStore) List() []*LegacySettlementMetric {
	out := []*LegacySettlementMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacySettlementMetricStore() LegacySettlementMetricStore {
	return &MemoryLegacySettlementMetricStore{Items: map[string]*LegacySettlementMetric{}, Order: []string{}}
}

// CachedLegacySettlementMetricStore serves reads from a short-lived cache in front of another store.
type CachedLegacySettlementMetricStore struct {
	Inner  LegacySettlementMetricStore
	Cache  *cache.TTLCache[*LegacySettlementMetric]
	Hits   int
	Misses int
}

var _ LegacySettlementMetricStore = (*CachedLegacySettlementMetricStore)(nil)

func (c *CachedLegacySettlementMetricStore) Find(code string) (*LegacySettlementMetric, bool) {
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

func (c *CachedLegacySettlementMetricStore) Save(item *LegacySettlementMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacySettlementMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacySettlementMetricStore) List() []*LegacySettlementMetric {
	return c.Inner.List()
}

func NewCachedLegacySettlementMetricStore(inner LegacySettlementMetricStore, ttl int, clockValue clock.Clock) LegacySettlementMetricStore {
	return &CachedLegacySettlementMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacySettlementMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacySettlementMetricQuery selects legacy settlement metrics. Empty fields match all.
type LegacySettlementMetricQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (l *LegacySettlementMetricQuery) Matches(item *LegacySettlementMetric) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Ratio < l.MinRatio {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacySettlementMetricQuery) Apply(items []*LegacySettlementMetric) []*LegacySettlementMetric {
	matched := collections.Filter(items, func(candidate *LegacySettlementMetric) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacySettlementMetrics(store LegacySettlementMetricStore, query *LegacySettlementMetricQuery) []*LegacySettlementMetric {
	return query.Apply(store.List())
}

// LegacySettlementMetricModifier is one step of the legacy settlement metric calculation.
type LegacySettlementMetricModifier interface {
	Describe() string
	Adjust(item *LegacySettlementMetric, value float64) float64
}

type FlaggedLegacySettlementMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacySettlementMetricModifier = (*FlaggedLegacySettlementMetricAdjuster)(nil)

func (f *FlaggedLegacySettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacySettlementMetricAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredLegacySettlementMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacySettlementMetricModifier = (*TieredLegacySettlementMetricAdjuster)(nil)

func (tlsma *TieredLegacySettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlsma.Bounds))
}

func (tlsma *TieredLegacySettlementMetricAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	for index := range len(tlsma.Bounds) {
		if value <= tlsma.Bounds[index] && index < len(tlsma.Rates) {
			return value * tlsma.Rates[index]
		}
	}
	return value
}

type MinimumLegacySettlementMetricAdjuster struct {
	Minimum float64
}

var _ LegacySettlementMetricModifier = (*MinimumLegacySettlementMetricAdjuster)(nil)

func (m *MinimumLegacySettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacySettlementMetricAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleLegacySettlementMetricAdjuster struct {
	Factors map[string]float64
}

var _ LegacySettlementMetricModifier = (*TitleLegacySettlementMetricAdjuster)(nil)

func (tlsma *TitleLegacySettlementMetricAdjuster) Describe() string {
	return "by title"
}

func (tlsma *TitleLegacySettlementMetricAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	factor, ok := tlsma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LegacySettlementMetricRatioOffsetAdjuster struct {
	Weight float64
}

var _ LegacySettlementMetricModifier = (*LegacySettlementMetricRatioOffsetAdjuster)(nil)

func (l *LegacySettlementMetricRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", l.Weight)
}

func (l *LegacySettlementMetricRatioOffsetAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	return value + item.Ratio*l.Weight
}

type CapLegacySettlementMetricAdjuster struct {
	Cap float64
}

var _ LegacySettlementMetricModifier = (*CapLegacySettlementMetricAdjuster)(nil)

func (c *CapLegacySettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacySettlementMetricAdjuster) Adjust(item *LegacySettlementMetric, value float64) float64 {
	return min(value, c.Cap)
}

// LegacySettlementMetricEngine runs the legacy settlement metric steps in order and keeps a trace of each.
type LegacySettlementMetricEngine struct {
	Steps   []LegacySettlementMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacySettlementMetricEngine) Evaluate(item *LegacySettlementMetric) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacySettlementMetricEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacySettlementMetricEngine) EvaluateAll(items []*LegacySettlementMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacySettlementMetricEngine(flagsValue *flags.Registry) *LegacySettlementMetricEngine {
	return &LegacySettlementMetricEngine{
		Steps: []LegacySettlementMetricModifier{
			&FlaggedLegacySettlementMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-settlement-metric-fallback",
				Percent: 3.7,
			},
			&TieredLegacySettlementMetricAdjuster{
				Bounds: []float64{4414.0, 7379.0, 7428.0, 8652.0},
				Rates:  []float64{0.99, 1.01, 0.86, 1.09},
			},
			&MinimumLegacySettlementMetricAdjuster{Minimum: 11.3},
			&TitleLegacySettlementMetricAdjuster{Factors: map[string]float64{"west": 1.16, "east": 0.75}},
			&LegacySettlementMetricRatioOffsetAdjuster{Weight: 1.17},
			&CapLegacySettlementMetricAdjuster{Cap: 47156.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 48474.1,
	}
}

func LegacySettlementMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LegacySettlementMetricBudgetFit counts how many amounts fit in a budget of 8822.0, in order.
func LegacySettlementMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8822.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacySettlementMetric runs the default retry policy against a probe that succeeds late.
func ProbeLegacySettlementMetric() int {
	policy := retry.DefaultPolicy("legacy-settlement-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLegacySettlementMetric names the band a legacy settlement metric score falls in.
func ClassifyLegacySettlementMetric(score float64) string {
	if score < 23.3 {
		return "high"
	}
	if score < 45.6 {
		return "minimal"
	}
	if score < 68.2 {
		return "critical"
	}
	return "low"
}
