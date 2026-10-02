package threshold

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

// ForecastRunBatchStatus where a forecast run batch is in its life cycle.
type ForecastRunBatchStatus string

const (
	ForecastRunBatchStatusIdle     ForecastRunBatchStatus = "idle"
	ForecastRunBatchStatusWarming  ForecastRunBatchStatus = "warming"
	ForecastRunBatchStatusReady    ForecastRunBatchStatus = "ready"
	ForecastRunBatchStatusDraining ForecastRunBatchStatus = "draining"
	ForecastRunBatchStatusStopped  ForecastRunBatchStatus = "stopped"
)

// ForecastRunBatch is a forecast run batch. Its code is unique within a tenant.
type ForecastRunBatch struct {
	Code         string
	Title        string
	Visible      bool
	ShelfCode    string
	ReorderPoint int
	Revision     int
	Status       ForecastRunBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunBatch) IsTerminal() bool {
	switch f.Status {
	case ForecastRunBatchStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunBatch) CanMoveTo(next ForecastRunBatchStatus) bool {
	switch f.Status {
	case ForecastRunBatchStatusIdle:
		return next == ForecastRunBatchStatusDraining
	case ForecastRunBatchStatusWarming:
		switch next {
		case ForecastRunBatchStatusReady:
			return true
		}
		return false
	case ForecastRunBatchStatusReady:
		switch next {
		case ForecastRunBatchStatusDraining:
			return true
		}
		return false
	case ForecastRunBatchStatusDraining:
		switch next {
		case ForecastRunBatchStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunBatch) MoveTo(next ForecastRunBatchStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run batch %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *ForecastRunBatch) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *ForecastRunBatch) EffectiveValue() float64 {
	return math.Round((float64(f.ReorderPoint)+float64(f.Revision))*100) / 100
}

func (f *ForecastRunBatch) Copy() *ForecastRunBatch {
	return &ForecastRunBatch{
		Code:         f.Code,
		Title:        f.Title,
		Visible:      f.Visible,
		ShelfCode:    f.ShelfCode,
		ReorderPoint: f.ReorderPoint,
		Revision:     f.Revision,
		Status:       f.Status,
	}
}

func (f *ForecastRunBatch) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewForecastRunBatch starts a forecast run batch in status idle.
func NewForecastRunBatch(code string, title string) *ForecastRunBatch {
	return &ForecastRunBatch{
		Code:         code,
		Title:        title,
		Visible:      false,
		ShelfCode:    "",
		ReorderPoint: 0,
		Revision:     0,
		Status:       ForecastRunBatchStatusIdle,
	}
}

// ForecastRunBatchRule is a rule a forecast run batch must pass. Check returns its problems, or none.
type ForecastRunBatchRule interface {
	Check(item *ForecastRunBatch) []string
}

type ForecastRunBatchTitleLengthRule struct {
	MaxLength int
}

var _ ForecastRunBatchRule = (*ForecastRunBatchTitleLengthRule)(nil)

func (f *ForecastRunBatchTitleLengthRule) Check(item *ForecastRunBatch) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunBatchRequiredTitleRule struct {
	Message string
}

var _ ForecastRunBatchRule = (*ForecastRunBatchRequiredTitleRule)(nil)

func (f *ForecastRunBatchRequiredTitleRule) Check(item *ForecastRunBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunBatchShelfCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunBatchRule = (*ForecastRunBatchShelfCodeLengthRule)(nil)

func (f *ForecastRunBatchShelfCodeLengthRule) Check(item *ForecastRunBatch) []string {
	size := len(item.ShelfCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunBatchRequiredShelfCodeRule struct {
	Message string
}

var _ ForecastRunBatchRule = (*ForecastRunBatchRequiredShelfCodeRule)(nil)

func (f *ForecastRunBatchRequiredShelfCodeRule) Check(item *ForecastRunBatch) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// ForecastRunBatchValidator runs every rule of a forecast run batch.
type ForecastRunBatchValidator struct {
	Rules []ForecastRunBatchRule
}

func (f *ForecastRunBatchValidator) Validate(item *ForecastRunBatch) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunBatchValidator) RequireValid(item *ForecastRunBatch) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunBatchValidator) ValidateAll(items []*ForecastRunBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunBatchValidator() *ForecastRunBatchValidator {
	return &ForecastRunBatchValidator{
		Rules: []ForecastRunBatchRule{
			&ForecastRunBatchTitleLengthRule{MaxLength: 86400},
			&ForecastRunBatchRequiredTitleRule{Message: "forecast run batch needs an entry"},
			&ForecastRunBatchShelfCodeLengthRule{MaxLength: 3600},
			&ForecastRunBatchRequiredShelfCodeRule{Message: "forecast run batch needs a value"},
		},
	}
}

// ForecastRunBatchStore keeps forecast run batches by code.
type ForecastRunBatchStore interface {
	Find(code string) (*ForecastRunBatch, bool)
	Save(item *ForecastRunBatch)
	Remove(code string) bool
	List() []*ForecastRunBatch
}

// MemoryForecastRunBatchStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunBatchStore struct {
	Items map[string]*ForecastRunBatch
	Order []string
}

var _ ForecastRunBatchStore = (*MemoryForecastRunBatchStore)(nil)

func (m *MemoryForecastRunBatchStore) Find(code string) (*ForecastRunBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunBatchStore) Save(item *ForecastRunBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunBatchStore) Remove(code string) bool {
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

func (m *MemoryForecastRunBatchStore) List() []*ForecastRunBatch {
	out := []*ForecastRunBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunBatchStore() ForecastRunBatchStore {
	return &MemoryForecastRunBatchStore{Items: map[string]*ForecastRunBatch{}, Order: []string{}}
}

// CachedForecastRunBatchStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunBatchStore struct {
	Inner  ForecastRunBatchStore
	Cache  *cache.TTLCache[*ForecastRunBatch]
	Hits   int
	Misses int
}

var _ ForecastRunBatchStore = (*CachedForecastRunBatchStore)(nil)

func (c *CachedForecastRunBatchStore) Find(code string) (*ForecastRunBatch, bool) {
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

func (c *CachedForecastRunBatchStore) Save(item *ForecastRunBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunBatchStore) List() []*ForecastRunBatch {
	return c.Inner.List()
}

func NewCachedForecastRunBatchStore(inner ForecastRunBatchStore, ttl int, clockValue clock.Clock) ForecastRunBatchStore {
	return &CachedForecastRunBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunBatchQuery selects forecast run batches. Empty fields match all.
type ForecastRunBatchQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunBatchQuery) Matches(item *ForecastRunBatch) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Revision < f.MinRevision {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunBatchQuery) Apply(items []*ForecastRunBatch) []*ForecastRunBatch {
	matched := collections.Filter(items, func(candidate *ForecastRunBatch) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunBatches(store ForecastRunBatchStore, query *ForecastRunBatchQuery) []*ForecastRunBatch {
	return query.Apply(store.List())
}

// ForecastRunBatchAdjuster is one step of the forecast run batch calculation.
type ForecastRunBatchAdjuster interface {
	Describe() string
	Adjust(item *ForecastRunBatch, value float64) float64
}

type FlaggedForecastRunBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunBatchAdjuster = (*FlaggedForecastRunBatchAdjuster)(nil)

func (f *FlaggedForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunBatchAdjuster) Adjust(item *ForecastRunBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ForecastRunBatchReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunBatchAdjuster = (*ForecastRunBatchReorderPointOffsetAdjuster)(nil)

func (f *ForecastRunBatchReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", f.Weight)
}

func (f *ForecastRunBatchReorderPointOffsetAdjuster) Adjust(item *ForecastRunBatch, value float64) float64 {
	return value + float64(item.ReorderPoint)*f.Weight
}

type MinimumForecastRunBatchAdjuster struct {
	Minimum float64
}

var _ ForecastRunBatchAdjuster = (*MinimumForecastRunBatchAdjuster)(nil)

func (m *MinimumForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunBatchAdjuster) Adjust(item *ForecastRunBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingForecastRunBatchAdjuster struct {
	Step float64
}

var _ ForecastRunBatchAdjuster = (*RoundingForecastRunBatchAdjuster)(nil)

func (r *RoundingForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunBatchAdjuster) Adjust(item *ForecastRunBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentForecastRunBatchAdjuster struct {
	Percent float64
}

var _ ForecastRunBatchAdjuster = (*PercentForecastRunBatchAdjuster)(nil)

func (p *PercentForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunBatchAdjuster) Adjust(item *ForecastRunBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ForecastRunBatchEngine runs the forecast run batch steps in order and keeps a trace of each.
type ForecastRunBatchEngine struct {
	Steps   []ForecastRunBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunBatchEngine) Price(item *ForecastRunBatch) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunBatchEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunBatchEngine) EvaluateAll(items []*ForecastRunBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultForecastRunBatchEngine(flagsValue *flags.Registry) *ForecastRunBatchEngine {
	return &ForecastRunBatchEngine{
		Steps: []ForecastRunBatchAdjuster{
			&FlaggedForecastRunBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-batch-seasonal",
				Percent: -4.4,
			},
			&ForecastRunBatchReorderPointOffsetAdjuster{Weight: 1.56},
			&MinimumForecastRunBatchAdjuster{Minimum: 9.5},
			&RoundingForecastRunBatchAdjuster{Step: 0.5},
			&PercentForecastRunBatchAdjuster{Percent: 15.4},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 80771.2,
	}
}

func ForecastRunBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeForecastRunBatch runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunBatch() int {
	policy := retry.DefaultPolicy("forecast-run-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
