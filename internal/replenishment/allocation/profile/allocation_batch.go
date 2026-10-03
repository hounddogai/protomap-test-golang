package profile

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

// AllocationBatchStatus where a allocation batch is in its life cycle.
type AllocationBatchStatus string

const (
	AllocationBatchStatusRequested AllocationBatchStatus = "requested"
	AllocationBatchStatusGranted   AllocationBatchStatus = "granted"
	AllocationBatchStatusRevoked   AllocationBatchStatus = "revoked"
	AllocationBatchStatusExpired   AllocationBatchStatus = "expired"
)

// AllocationBatch is a allocation batch. Its code is unique within a tenant.
type AllocationBatch struct {
	Code     string
	Label    string
	Summary  string
	PackSize int
	StoreID  string
	Budget   float64
	Approved bool
	Capacity int
	Tags     []string
	Status   AllocationBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationBatch) IsTerminal() bool {
	switch a.Status {
	case AllocationBatchStatusExpired:
		return true
	}
	return false
}

func (a *AllocationBatch) CanMoveTo(next AllocationBatchStatus) bool {
	switch a.Status {
	case AllocationBatchStatusRequested:
		return next == AllocationBatchStatusRevoked
	case AllocationBatchStatusGranted:
		switch next {
		case AllocationBatchStatusRevoked, AllocationBatchStatusExpired:
			return true
		}
		return false
	case AllocationBatchStatusRevoked:
		switch next {
		case AllocationBatchStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationBatch) MoveTo(next AllocationBatchStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation batch %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationBatch) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AllocationBatch) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AllocationBatch) WeightedValue() float64 {
	return math.Round((float64(a.Capacity)+a.Budget)*100) / 100
}

func (a *AllocationBatch) Copy() *AllocationBatch {
	return &AllocationBatch{
		Code:     a.Code,
		Label:    a.Label,
		Summary:  a.Summary,
		PackSize: a.PackSize,
		StoreID:  a.StoreID,
		Budget:   a.Budget,
		Approved: a.Approved,
		Capacity: a.Capacity,
		Tags:     a.Tags,
		Status:   a.Status,
	}
}

func (a *AllocationBatch) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationBatch starts a allocation batch in status requested.
func NewAllocationBatch(code string, label string) *AllocationBatch {
	return &AllocationBatch{
		Code:     code,
		Label:    label,
		Summary:  "",
		PackSize: 0,
		StoreID:  "",
		Budget:   0.0,
		Approved: false,
		Capacity: 0,
		Tags:     []string{},
		Status:   AllocationBatchStatusRequested,
	}
}

// AllocationBatchRule is a rule a allocation batch must pass. Check returns its problems, or none.
type AllocationBatchRule interface {
	Check(item *AllocationBatch) []string
}

type AllocationBatchPackSizeRangeRule struct {
	Min int
	Max int
}

var _ AllocationBatchRule = (*AllocationBatchPackSizeRangeRule)(nil)

func (a *AllocationBatchPackSizeRangeRule) Check(item *AllocationBatch) []string {
	value := item.PackSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationBatchRequiredCodeRule struct {
	Message string
}

var _ AllocationBatchRule = (*AllocationBatchRequiredCodeRule)(nil)

func (a *AllocationBatchRequiredCodeRule) Check(item *AllocationBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationBatchTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ AllocationBatchRule = (*AllocationBatchTagsLimitRule)(nil)

func (a *AllocationBatchTagsLimitRule) Check(item *AllocationBatch) []string {
	problems := []string{}
	if len(item.Tags) > a.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), a.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(a.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type AllocationBatchCodeLengthRule struct {
	MaxLength int
}

var _ AllocationBatchRule = (*AllocationBatchCodeLengthRule)(nil)

func (a *AllocationBatchCodeLengthRule) Check(item *AllocationBatch) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationBatchValidator runs every rule of a allocation batch.
type AllocationBatchValidator struct {
	Rules []AllocationBatchRule
}

func (a *AllocationBatchValidator) Validate(item *AllocationBatch) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationBatchValidator) RequireValid(item *AllocationBatch) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationBatchValidator) ValidateAll(items []*AllocationBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationBatchValidator() *AllocationBatchValidator {
	return &AllocationBatchValidator{
		Rules: []AllocationBatchRule{
			&AllocationBatchPackSizeRangeRule{Min: 120, Max: 120},
			&AllocationBatchRequiredCodeRule{Message: "allocation batch needs a value"},
			&AllocationBatchTagsLimitRule{MaxCount: 120, Banned: []string{"scheduled", "scheduled", "seasonal"}},
			&AllocationBatchCodeLengthRule{MaxLength: 32},
		},
	}
}

// AllocationBatchStore keeps allocation batches by code.
type AllocationBatchStore interface {
	Find(code string) (*AllocationBatch, bool)
	Save(item *AllocationBatch)
	Remove(code string) bool
	List() []*AllocationBatch
}

// MemoryAllocationBatchStore keeps records in memory, in the order they were first saved.
type MemoryAllocationBatchStore struct {
	Items map[string]*AllocationBatch
	Order []string
}

var _ AllocationBatchStore = (*MemoryAllocationBatchStore)(nil)

func (m *MemoryAllocationBatchStore) Find(code string) (*AllocationBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationBatchStore) Save(item *AllocationBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationBatchStore) Remove(code string) bool {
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

func (m *MemoryAllocationBatchStore) List() []*AllocationBatch {
	out := []*AllocationBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationBatchStore() AllocationBatchStore {
	return &MemoryAllocationBatchStore{Items: map[string]*AllocationBatch{}, Order: []string{}}
}

// CachedAllocationBatchStore serves reads from a short-lived cache in front of another store.
type CachedAllocationBatchStore struct {
	Inner  AllocationBatchStore
	Cache  *cache.TTLCache[*AllocationBatch]
	Hits   int
	Misses int
}

var _ AllocationBatchStore = (*CachedAllocationBatchStore)(nil)

func (c *CachedAllocationBatchStore) Find(code string) (*AllocationBatch, bool) {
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

func (c *CachedAllocationBatchStore) Save(item *AllocationBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationBatchStore) List() []*AllocationBatch {
	return c.Inner.List()
}

func NewCachedAllocationBatchStore(inner AllocationBatchStore, ttl int, clockValue clock.Clock) AllocationBatchStore {
	return &CachedAllocationBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationBatchQuery selects allocation batches. Empty fields match all.
type AllocationBatchQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (a *AllocationBatchQuery) Matches(item *AllocationBatch) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.PackSize < a.MinPackSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationBatchQuery) Apply(items []*AllocationBatch) []*AllocationBatch {
	matched := collections.Filter(items, func(candidate *AllocationBatch) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationBatches(store AllocationBatchStore, query *AllocationBatchQuery) []*AllocationBatch {
	return query.Apply(store.List())
}

// AllocationBatchModifier is one step of the allocation batch calculation.
type AllocationBatchModifier interface {
	Describe() string
	Adjust(item *AllocationBatch, value float64) float64
}

type RoundingAllocationBatchAdjuster struct {
	Step float64
}

var _ AllocationBatchModifier = (*RoundingAllocationBatchAdjuster)(nil)

func (r *RoundingAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationBatchAdjuster) Adjust(item *AllocationBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAllocationBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationBatchModifier = (*TieredAllocationBatchAdjuster)(nil)

func (taba *TieredAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taba.Bounds))
}

func (taba *TieredAllocationBatchAdjuster) Adjust(item *AllocationBatch, value float64) float64 {
	for index := range len(taba.Bounds) {
		if value <= taba.Bounds[index] && index < len(taba.Rates) {
			return value * taba.Rates[index]
		}
	}
	return value
}

type FlaggedAllocationBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationBatchModifier = (*FlaggedAllocationBatchAdjuster)(nil)

func (f *FlaggedAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationBatchAdjuster) Adjust(item *AllocationBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelAllocationBatchAdjuster struct {
	Factors map[string]float64
}

var _ AllocationBatchModifier = (*LabelAllocationBatchAdjuster)(nil)

func (l *LabelAllocationBatchAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAllocationBatchAdjuster) Adjust(item *AllocationBatch, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AllocationBatchEngine runs the allocation batch steps in order and keeps a trace of each.
type AllocationBatchEngine struct {
	Steps   []AllocationBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationBatchEngine) Evaluate(item *AllocationBatch) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationBatchEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationBatchEngine) EvaluateAll(items []*AllocationBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAllocationBatchEngine(flagsValue *flags.Registry) *AllocationBatchEngine {
	return &AllocationBatchEngine{
		Steps: []AllocationBatchModifier{
			&RoundingAllocationBatchAdjuster{Step: 0.25},
			&TieredAllocationBatchAdjuster{Bounds: []float64{3294.0, 3418.0}, Rates: []float64{0.91, 0.95}},
			&FlaggedAllocationBatchAdjuster{Flags: flagsValue, Flag: "allocation-batch-weighted", Percent: 5.6},
			&LabelAllocationBatchAdjuster{Factors: map[string]float64{"east": 1.1, "west": 1.1}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 90269.3,
	}
}

// AllocationBatchDesk moves allocation batches through their life cycle and keeps a journal of what it did.
type AllocationBatchDesk struct {
	Store     AllocationBatchStore
	Validator *AllocationBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationBatchEngine
}

func (a *AllocationBatchDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationBatchDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation batch %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationBatchStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AllocationBatchDesk) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation batch %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationBatchStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AllocationBatchDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation batch %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationBatchDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationBatchDesk(store AllocationBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *AllocationBatchDesk {
	return &AllocationBatchDesk{
		Store:     store,
		Validator: DefaultAllocationBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationBatchEngine(flagsValue),
	}
}

// ClassifyAllocationBatch names the band a allocation batch score falls in.
func ClassifyAllocationBatch(score float64) string {
	if score < 3.2 {
		return "watch"
	}
	if score < 22.8 {
		return "high"
	}
	return "critical"
}

func AllocationBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeAllocationBatch runs the default retry policy against a probe that succeeds late.
func ProbeAllocationBatch() int {
	policy := retry.DefaultPolicy("allocation-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAllocationBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
