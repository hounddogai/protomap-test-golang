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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientUpliftPreferenceStatus where a lenient uplift preference is in its life cycle.
type LenientUpliftPreferenceStatus string

const (
	LenientUpliftPreferenceStatusNew     LenientUpliftPreferenceStatus = "new"
	LenientUpliftPreferenceStatusQueued  LenientUpliftPreferenceStatus = "queued"
	LenientUpliftPreferenceStatusRunning LenientUpliftPreferenceStatus = "running"
	LenientUpliftPreferenceStatusDone    LenientUpliftPreferenceStatus = "done"
	LenientUpliftPreferenceStatusFailed  LenientUpliftPreferenceStatus = "failed"
)

// LenientUpliftPreference is one lenient uplift preference, with what the planners need to act on it.
type LenientUpliftPreference struct {
	Code      string
	Label     string
	Timezone  string
	Sequence  int
	UpdatedAt int
	ListPrice float64
	Status    LenientUpliftPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientUpliftPreference) IsTerminal() bool {
	switch l.Status {
	case LenientUpliftPreferenceStatusFailed:
		return true
	}
	return false
}

func (l *LenientUpliftPreference) CanMoveTo(next LenientUpliftPreferenceStatus) bool {
	switch l.Status {
	case LenientUpliftPreferenceStatusNew:
		return next == LenientUpliftPreferenceStatusDone
	case LenientUpliftPreferenceStatusQueued:
		switch next {
		case LenientUpliftPreferenceStatusRunning, LenientUpliftPreferenceStatusDone:
			return true
		}
		return false
	case LenientUpliftPreferenceStatusRunning:
		switch next {
		case LenientUpliftPreferenceStatusDone:
			return true
		}
		return false
	case LenientUpliftPreferenceStatusDone:
		switch next {
		case LenientUpliftPreferenceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientUpliftPreference) MoveTo(next LenientUpliftPreferenceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient uplift preference %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientUpliftPreference) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LenientUpliftPreference) EffectiveValue() float64 {
	return math.Round((l.ListPrice-float64(l.UpdatedAt))*100) / 100
}

func (l *LenientUpliftPreference) Copy() *LenientUpliftPreference {
	return &LenientUpliftPreference{
		Code:      l.Code,
		Label:     l.Label,
		Timezone:  l.Timezone,
		Sequence:  l.Sequence,
		UpdatedAt: l.UpdatedAt,
		ListPrice: l.ListPrice,
		Status:    l.Status,
	}
}

func (l *LenientUpliftPreference) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientUpliftPreference starts a lenient uplift preference in status new.
func NewLenientUpliftPreference(code string, label string) *LenientUpliftPreference {
	return &LenientUpliftPreference{
		Code:      code,
		Label:     label,
		Timezone:  "",
		Sequence:  0,
		UpdatedAt: 0,
		ListPrice: 0.0,
		Status:    LenientUpliftPreferenceStatusNew,
	}
}

// LenientUpliftPreferenceRule is a rule a lenient uplift preference must pass. Check returns its problems, or
// none.
type LenientUpliftPreferenceRule interface {
	Check(item *LenientUpliftPreference) []string
}

type LenientUpliftPreferenceUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ LenientUpliftPreferenceRule = (*LenientUpliftPreferenceUpdatedAtRangeRule)(nil)

func (l *LenientUpliftPreferenceUpdatedAtRangeRule) Check(item *LenientUpliftPreference) []string {
	value := item.UpdatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientUpliftPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ LenientUpliftPreferenceRule = (*LenientUpliftPreferenceCodeLengthRule)(nil)

func (l *LenientUpliftPreferenceCodeLengthRule) Check(item *LenientUpliftPreference) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientUpliftPreferenceTimezoneLengthRule struct {
	MaxLength int
}

var _ LenientUpliftPreferenceRule = (*LenientUpliftPreferenceTimezoneLengthRule)(nil)

func (l *LenientUpliftPreferenceTimezoneLengthRule) Check(item *LenientUpliftPreference) []string {
	size := len(item.Timezone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientUpliftPreferenceListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LenientUpliftPreferenceRule = (*LenientUpliftPreferenceListPriceRangeRule)(nil)

func (l *LenientUpliftPreferenceListPriceRangeRule) Check(item *LenientUpliftPreference) []string {
	value := item.ListPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientUpliftPreferenceValidator runs every rule of a lenient uplift preference.
type LenientUpliftPreferenceValidator struct {
	Rules []LenientUpliftPreferenceRule
}

func (l *LenientUpliftPreferenceValidator) Validate(item *LenientUpliftPreference) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientUpliftPreferenceValidator) RequireValid(item *LenientUpliftPreference) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientUpliftPreferenceValidator) ValidateAll(items []*LenientUpliftPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientUpliftPreferenceValidator() *LenientUpliftPreferenceValidator {
	return &LenientUpliftPreferenceValidator{
		Rules: []LenientUpliftPreferenceRule{
			&LenientUpliftPreferenceUpdatedAtRangeRule{Min: 32, Max: 3600},
			&LenientUpliftPreferenceCodeLengthRule{MaxLength: 32},
			&LenientUpliftPreferenceTimezoneLengthRule{MaxLength: 86400},
			&LenientUpliftPreferenceListPriceRangeRule{Min: 8.8, Max: 1072.3},
		},
	}
}

// LenientUpliftPreferenceStore keeps lenient uplift preferences by code.
type LenientUpliftPreferenceStore interface {
	Find(code string) (*LenientUpliftPreference, bool)
	Save(item *LenientUpliftPreference)
	Remove(code string) bool
	List() []*LenientUpliftPreference
}

// MemoryLenientUpliftPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryLenientUpliftPreferenceStore struct {
	Items map[string]*LenientUpliftPreference
	Order []string
}

var _ LenientUpliftPreferenceStore = (*MemoryLenientUpliftPreferenceStore)(nil)

func (m *MemoryLenientUpliftPreferenceStore) Find(code string) (*LenientUpliftPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientUpliftPreferenceStore) Save(item *LenientUpliftPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientUpliftPreferenceStore) Remove(code string) bool {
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

func (m *MemoryLenientUpliftPreferenceStore) List() []*LenientUpliftPreference {
	out := []*LenientUpliftPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientUpliftPreferenceStore() LenientUpliftPreferenceStore {
	return &MemoryLenientUpliftPreferenceStore{Items: map[string]*LenientUpliftPreference{}, Order: []string{}}
}

// CachedLenientUpliftPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedLenientUpliftPreferenceStore struct {
	Inner  LenientUpliftPreferenceStore
	Cache  *cache.TTLCache[*LenientUpliftPreference]
	Hits   int
	Misses int
}

var _ LenientUpliftPreferenceStore = (*CachedLenientUpliftPreferenceStore)(nil)

func (c *CachedLenientUpliftPreferenceStore) Find(code string) (*LenientUpliftPreference, bool) {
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

func (c *CachedLenientUpliftPreferenceStore) Save(item *LenientUpliftPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientUpliftPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientUpliftPreferenceStore) List() []*LenientUpliftPreference {
	return c.Inner.List()
}

func NewCachedLenientUpliftPreferenceStore(inner LenientUpliftPreferenceStore, ttl int, clockValue clock.Clock) LenientUpliftPreferenceStore {
	return &CachedLenientUpliftPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientUpliftPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientUpliftPreferenceQuery selects lenient uplift preferences. Empty fields match all.
type LenientUpliftPreferenceQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LenientUpliftPreferenceQuery) Matches(item *LenientUpliftPreference) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientUpliftPreferenceQuery) Apply(items []*LenientUpliftPreference) []*LenientUpliftPreference {
	matched := collections.Filter(items, func(candidate *LenientUpliftPreference) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientUpliftPreferences(store LenientUpliftPreferenceStore, query *LenientUpliftPreferenceQuery) []*LenientUpliftPreference {
	return query.Apply(store.List())
}

// LenientUpliftPreferenceStep is one step of the lenient uplift preference calculation.
type LenientUpliftPreferenceStep interface {
	Describe() string
	Adjust(item *LenientUpliftPreference, value float64) float64
}

type PercentLenientUpliftPreferenceAdjuster struct {
	Percent float64
}

var _ LenientUpliftPreferenceStep = (*PercentLenientUpliftPreferenceAdjuster)(nil)

func (p *PercentLenientUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientUpliftPreferenceAdjuster) Adjust(item *LenientUpliftPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapLenientUpliftPreferenceAdjuster struct {
	Cap float64
}

var _ LenientUpliftPreferenceStep = (*CapLenientUpliftPreferenceAdjuster)(nil)

func (c *CapLenientUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientUpliftPreferenceAdjuster) Adjust(item *LenientUpliftPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLenientUpliftPreferenceAdjuster struct {
	Minimum float64
}

var _ LenientUpliftPreferenceStep = (*MinimumLenientUpliftPreferenceAdjuster)(nil)

func (m *MinimumLenientUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientUpliftPreferenceAdjuster) Adjust(item *LenientUpliftPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelLenientUpliftPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ LenientUpliftPreferenceStep = (*LabelLenientUpliftPreferenceAdjuster)(nil)

func (l *LabelLenientUpliftPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLenientUpliftPreferenceAdjuster) Adjust(item *LenientUpliftPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLenientUpliftPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientUpliftPreferenceStep = (*TieredLenientUpliftPreferenceAdjuster)(nil)

func (tlupa *TieredLenientUpliftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlupa.Bounds))
}

func (tlupa *TieredLenientUpliftPreferenceAdjuster) Adjust(item *LenientUpliftPreference, value float64) float64 {
	for index := range len(tlupa.Bounds) {
		if value <= tlupa.Bounds[index] && index < len(tlupa.Rates) {
			return value * tlupa.Rates[index]
		}
	}
	return value
}

// LenientUpliftPreferenceEngine runs the lenient uplift preference steps in order and keeps a trace of each.
type LenientUpliftPreferenceEngine struct {
	Steps   []LenientUpliftPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientUpliftPreferenceEngine) Run(item *LenientUpliftPreference) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientUpliftPreferenceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientUpliftPreferenceEngine) EvaluateAll(items []*LenientUpliftPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientUpliftPreferenceEngine() *LenientUpliftPreferenceEngine {
	return &LenientUpliftPreferenceEngine{
		Steps: []LenientUpliftPreferenceStep{
			&PercentLenientUpliftPreferenceAdjuster{Percent: -19.5},
			&CapLenientUpliftPreferenceAdjuster{Cap: 36300.0},
			&MinimumLenientUpliftPreferenceAdjuster{Minimum: 2.8},
			&LabelLenientUpliftPreferenceAdjuster{Factors: map[string]float64{"north": 1.19, "retail": 0.93}},
			&TieredLenientUpliftPreferenceAdjuster{
				Bounds: []float64{484.0, 4701.0, 4781.0, 9860.0},
				Rates:  []float64{1.12, 0.89, 0.83, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 34665.7,
	}
}

// LenientUpliftPreferenceReport totals of lenient uplift preferences by label.
type LenientUpliftPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientUpliftPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientUpliftPreferenceReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientUpliftPreferenceReport(title string, items []*LenientUpliftPreference, clockValue clock.Clock) *LenientUpliftPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &LenientUpliftPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLenientUpliftPreference runs the default retry policy against a probe that succeeds late.
func ProbeLenientUpliftPreference() int {
	policyValue := retry.DefaultPolicy("lenient-uplift-preference")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLenientUpliftPreference names the band a lenient uplift preference score falls in.
func ClassifyLenientUpliftPreference(score float64) string {
	if score < 10.5 {
		return "watch"
	}
	if score < 11.7 {
		return "low"
	}
	if score < 80.3 {
		return "high"
	}
	return "minimal"
}

func LenientUpliftPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
