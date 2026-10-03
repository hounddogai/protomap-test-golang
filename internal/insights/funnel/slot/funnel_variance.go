package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelVarianceStatus where a funnel variance is in its life cycle.
type FunnelVarianceStatus string

const (
	FunnelVarianceStatusPlanned    FunnelVarianceStatus = "planned"
	FunnelVarianceStatusScheduled  FunnelVarianceStatus = "scheduled"
	FunnelVarianceStatusInProgress FunnelVarianceStatus = "in_progress"
	FunnelVarianceStatusCompleted  FunnelVarianceStatus = "completed"
	FunnelVarianceStatusCancelled  FunnelVarianceStatus = "cancelled"
)

// FunnelVariance is the record of a funnel variance and its current status.
type FunnelVariance struct {
	Code            string
	Label           string
	Minimum         float64
	Priority        int
	DurationMinutes int
	Sequence        int
	WindowDays      int
	Status          FunnelVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelVariance) IsTerminal() bool {
	switch f.Status {
	case FunnelVarianceStatusCancelled:
		return true
	}
	return false
}

func (f *FunnelVariance) CanMoveTo(next FunnelVarianceStatus) bool {
	switch f.Status {
	case FunnelVarianceStatusPlanned:
		switch next {
		case FunnelVarianceStatusScheduled, FunnelVarianceStatusInProgress:
			return true
		}
		return false
	case FunnelVarianceStatusScheduled:
		switch next {
		case FunnelVarianceStatusCompleted:
			return true
		}
		return false
	case FunnelVarianceStatusInProgress:
		return next == FunnelVarianceStatusCompleted || next == FunnelVarianceStatusCancelled
	case FunnelVarianceStatusCompleted:
		return next == FunnelVarianceStatusCancelled
	}
	return false
}

func (f *FunnelVariance) MoveTo(next FunnelVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "funnel variance", f.Code)
}

func (f *FunnelVariance) NetTotal() float64 {
	return math.Round((f.Minimum+float64(f.WindowDays))*100) / 100
}

func (f *FunnelVariance) Copy() *FunnelVariance {
	return &FunnelVariance{
		Code:            f.Code,
		Label:           f.Label,
		Minimum:         f.Minimum,
		Priority:        f.Priority,
		DurationMinutes: f.DurationMinutes,
		Sequence:        f.Sequence,
		WindowDays:      f.WindowDays,
		Status:          f.Status,
	}
}

func (f *FunnelVariance) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelVariance starts a funnel variance in status planned.
func NewFunnelVariance(code string, label string) *FunnelVariance {
	return &FunnelVariance{
		Code:            code,
		Label:           label,
		Minimum:         0.0,
		Priority:        0,
		DurationMinutes: 0,
		Sequence:        0,
		WindowDays:      0,
		Status:          FunnelVarianceStatusPlanned,
	}
}

// FunnelVarianceRule is a rule a funnel variance must pass. Check returns its problems, or none.
type FunnelVarianceRule interface {
	Check(item *FunnelVariance) []string
}

type FunnelVarianceCodeLengthRule struct {
	MaxLength int
}

var _ FunnelVarianceRule = (*FunnelVarianceCodeLengthRule)(nil)

func (f *FunnelVarianceCodeLengthRule) Check(item *FunnelVariance) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelVarianceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ FunnelVarianceRule = (*FunnelVarianceDurationMinutesRangeRule)(nil)

func (f *FunnelVarianceDurationMinutesRangeRule) Check(item *FunnelVariance) []string {
	value := item.DurationMinutes
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelVarianceMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelVarianceRule = (*FunnelVarianceMinimumRangeRule)(nil)

func (f *FunnelVarianceMinimumRangeRule) Check(item *FunnelVariance) []string {
	value := item.Minimum
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelVarianceRequiredCodeRule struct {
	Message string
}

var _ FunnelVarianceRule = (*FunnelVarianceRequiredCodeRule)(nil)

func (f *FunnelVarianceRequiredCodeRule) Check(item *FunnelVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelVarianceRequiredLabelRule struct {
	Message string
}

var _ FunnelVarianceRule = (*FunnelVarianceRequiredLabelRule)(nil)

func (f *FunnelVarianceRequiredLabelRule) Check(item *FunnelVariance) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelVarianceSequenceRangeRule struct {
	Min int
	Max int
}

var _ FunnelVarianceRule = (*FunnelVarianceSequenceRangeRule)(nil)

func (f *FunnelVarianceSequenceRangeRule) Check(item *FunnelVariance) []string {
	value := item.Sequence
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelVarianceValidator runs every rule of a funnel variance.
type FunnelVarianceValidator struct {
	Rules []FunnelVarianceRule
}

func (f *FunnelVarianceValidator) Validate(item *FunnelVariance) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelVarianceValidator) RequireValid(item *FunnelVariance) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelVarianceValidator) ValidateAll(items []*FunnelVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelVarianceValidator() *FunnelVarianceValidator {
	return &FunnelVarianceValidator{
		Rules: []FunnelVarianceRule{
			&FunnelVarianceCodeLengthRule{MaxLength: 255},
			&FunnelVarianceDurationMinutesRangeRule{Min: 16, Max: 64},
			&FunnelVarianceMinimumRangeRule{Min: 0.2, Max: 2180.7},
			&FunnelVarianceRequiredCodeRule{Message: "funnel variance needs a value"},
			&FunnelVarianceRequiredLabelRule{Message: "funnel variance needs an entry"},
			&FunnelVarianceSequenceRangeRule{Min: 120, Max: 120},
		},
	}
}

// FunnelVarianceStore keeps funnel variances by code.
type FunnelVarianceStore interface {
	Find(code string) (*FunnelVariance, bool)
	Save(item *FunnelVariance)
	Remove(code string) bool
	List() []*FunnelVariance
}

// MemoryFunnelVarianceStore keeps records in memory, in the order they were first saved.
type MemoryFunnelVarianceStore struct {
	Items map[string]*FunnelVariance
	Order []string
}

var _ FunnelVarianceStore = (*MemoryFunnelVarianceStore)(nil)

func (m *MemoryFunnelVarianceStore) Find(code string) (*FunnelVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelVarianceStore) Save(item *FunnelVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelVarianceStore) Remove(code string) bool {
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

func (m *MemoryFunnelVarianceStore) List() []*FunnelVariance {
	out := []*FunnelVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelVarianceStore() FunnelVarianceStore {
	return &MemoryFunnelVarianceStore{Items: map[string]*FunnelVariance{}, Order: []string{}}
}

// CachedFunnelVarianceStore serves reads from a short-lived cache in front of another store.
type CachedFunnelVarianceStore struct {
	Inner  FunnelVarianceStore
	Cache  *cache.TTLCache[*FunnelVariance]
	Hits   int
	Misses int
}

var _ FunnelVarianceStore = (*CachedFunnelVarianceStore)(nil)

func (c *CachedFunnelVarianceStore) Find(code string) (*FunnelVariance, bool) {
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

func (c *CachedFunnelVarianceStore) Save(item *FunnelVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelVarianceStore) List() []*FunnelVariance {
	return c.Inner.List()
}

func NewCachedFunnelVarianceStore(inner FunnelVarianceStore, ttl int, clockValue clock.Clock) FunnelVarianceStore {
	return &CachedFunnelVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelVarianceQuery selects funnel variances. Empty fields match all.
type FunnelVarianceQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FunnelVarianceQuery) Matches(item *FunnelVariance) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelVarianceQuery) Apply(items []*FunnelVariance) []*FunnelVariance {
	matched := collections.Filter(items, func(candidate *FunnelVariance) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelVariances(store FunnelVarianceStore, query *FunnelVarianceQuery) []*FunnelVariance {
	return query.Apply(store.List())
}

// FunnelVarianceModifier is one step of the funnel variance calculation.
type FunnelVarianceModifier interface {
	Describe() string
	Adjust(item *FunnelVariance, value float64) float64
}

type FlaggedFunnelVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelVarianceModifier = (*FlaggedFunnelVarianceAdjuster)(nil)

func (f *FlaggedFunnelVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelVarianceAdjuster) Adjust(item *FunnelVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelFunnelVarianceAdjuster struct {
	Factors map[string]float64
}

var _ FunnelVarianceModifier = (*LabelFunnelVarianceAdjuster)(nil)

func (l *LabelFunnelVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFunnelVarianceAdjuster) Adjust(item *FunnelVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentFunnelVarianceAdjuster struct {
	Percent float64
}

var _ FunnelVarianceModifier = (*PercentFunnelVarianceAdjuster)(nil)

func (p *PercentFunnelVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelVarianceAdjuster) Adjust(item *FunnelVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFunnelVarianceAdjuster struct {
	Minimum float64
}

var _ FunnelVarianceModifier = (*MinimumFunnelVarianceAdjuster)(nil)

func (m *MinimumFunnelVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelVarianceAdjuster) Adjust(item *FunnelVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingFunnelVarianceAdjuster struct {
	Step float64
}

var _ FunnelVarianceModifier = (*RoundingFunnelVarianceAdjuster)(nil)

func (r *RoundingFunnelVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelVarianceAdjuster) Adjust(item *FunnelVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FunnelVarianceEngine runs the funnel variance steps in order and keeps a trace of each.
type FunnelVarianceEngine struct {
	Steps   []FunnelVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelVarianceEngine) Price(item *FunnelVariance) float64 {
	current := item.NetTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelVarianceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelVarianceEngine) EvaluateAll(items []*FunnelVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFunnelVarianceEngine(flagsValue *flags.Registry) *FunnelVarianceEngine {
	return &FunnelVarianceEngine{
		Steps: []FunnelVarianceModifier{
			&FlaggedFunnelVarianceAdjuster{Flags: flagsValue, Flag: "funnel-variance-manual", Percent: -8.3},
			&LabelFunnelVarianceAdjuster{Factors: map[string]float64{"east": 1.16}},
			&PercentFunnelVarianceAdjuster{Percent: 13.7},
			&MinimumFunnelVarianceAdjuster{Minimum: 0.1},
			&RoundingFunnelVarianceAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 56370.0,
	}
}

// FunnelVarianceView how screens and exports show a funnel variance.
type FunnelVarianceView struct {
	Code            string
	LabelText       string
	Minimum         string
	Priority        string
	DurationMinutes string
	Sequence        string
	WindowDays      string
	StatusLabel     string
}

func ToFunnelVarianceView(item *FunnelVariance) *FunnelVarianceView {
	return &FunnelVarianceView{
		Code:            item.Code,
		LabelText:       item.Label,
		Minimum:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Priority:        strconv.Itoa(item.Priority),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Sequence:        strconv.Itoa(item.Sequence),
		WindowDays:      strconv.Itoa(item.WindowDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelVarianceViews(items []*FunnelVariance) []*FunnelVarianceView {
	views := []*FunnelVarianceView{}
	for _, item := range items {
		views = append(views, ToFunnelVarianceView(item))
	}
	return views
}

func SumFunnelVarianceView(view *FunnelVarianceView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedMinimum + float64(parsedPriority) + float64(parsedDurationMinutes), nil
}

func FunnelVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeFunnelVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ProbeFunnelVariance runs the default retry policy against a probe that succeeds late.
func ProbeFunnelVariance() int {
	policy := retry.DefaultPolicy("funnel-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
