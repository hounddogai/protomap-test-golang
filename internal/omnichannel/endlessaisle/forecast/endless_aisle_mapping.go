package forecast

import (
	"fmt"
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

// EndlessAisleMappingStatus where a endless aisle mapping is in its life cycle.
type EndlessAisleMappingStatus string

const (
	EndlessAisleMappingStatusNew     EndlessAisleMappingStatus = "new"
	EndlessAisleMappingStatusQueued  EndlessAisleMappingStatus = "queued"
	EndlessAisleMappingStatusRunning EndlessAisleMappingStatus = "running"
	EndlessAisleMappingStatusDone    EndlessAisleMappingStatus = "done"
	EndlessAisleMappingStatusFailed  EndlessAisleMappingStatus = "failed"
)

// EndlessAisleMapping is a endless aisle mapping as the endless aisle team keeps it.
type EndlessAisleMapping struct {
	Code   string
	Name   string
	Weight float64
	Label  string
	SKU    string
	Notes  string
	Status EndlessAisleMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleMapping) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleMappingStatusFailed:
		return true
	}
	return false
}

func (e *EndlessAisleMapping) CanMoveTo(next EndlessAisleMappingStatus) bool {
	switch e.Status {
	case EndlessAisleMappingStatusNew:
		switch next {
		case EndlessAisleMappingStatusDone:
			return true
		}
		return false
	case EndlessAisleMappingStatusQueued:
		switch next {
		case EndlessAisleMappingStatusRunning, EndlessAisleMappingStatusDone:
			return true
		}
		return false
	case EndlessAisleMappingStatusRunning:
		return next == EndlessAisleMappingStatusDone || next == EndlessAisleMappingStatusFailed
	case EndlessAisleMappingStatusDone:
		switch next {
		case EndlessAisleMappingStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleMapping) MoveTo(next EndlessAisleMappingStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle mapping %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Name)
}

func (e *EndlessAisleMapping) MeasuredValue() float64 {
	return e.Weight
}

func (e *EndlessAisleMapping) Copy() *EndlessAisleMapping {
	return &EndlessAisleMapping{
		Code:   e.Code,
		Name:   e.Name,
		Weight: e.Weight,
		Label:  e.Label,
		SKU:    e.SKU,
		Notes:  e.Notes,
		Status: e.Status,
	}
}

func (e *EndlessAisleMapping) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleMapping starts a endless aisle mapping in status new.
func NewEndlessAisleMapping(code string, name string) *EndlessAisleMapping {
	return &EndlessAisleMapping{
		Code:   code,
		Name:   name,
		Weight: 0.0,
		Label:  "",
		SKU:    "",
		Notes:  "",
		Status: EndlessAisleMappingStatusNew,
	}
}

// EndlessAisleMappingRule is a rule a endless aisle mapping must pass. Check returns its problems, or none.
type EndlessAisleMappingRule interface {
	Check(item *EndlessAisleMapping) []string
}

type EndlessAisleMappingLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleMappingRule = (*EndlessAisleMappingLabelLengthRule)(nil)

func (e *EndlessAisleMappingLabelLengthRule) Check(item *EndlessAisleMapping) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleMappingCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleMappingRule = (*EndlessAisleMappingCodePrefixRule)(nil)

func (e *EndlessAisleMappingCodePrefixRule) Check(item *EndlessAisleMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleMappingRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleMappingRule = (*EndlessAisleMappingRequiredCodeRule)(nil)

func (e *EndlessAisleMappingRequiredCodeRule) Check(item *EndlessAisleMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAisleMappingValidator runs every rule of a endless aisle mapping.
type EndlessAisleMappingValidator struct {
	Rules []EndlessAisleMappingRule
}

func (e *EndlessAisleMappingValidator) Validate(item *EndlessAisleMapping) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleMappingValidator) RequireValid(item *EndlessAisleMapping) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleMappingValidator) ValidateAll(items []*EndlessAisleMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleMappingValidator() *EndlessAisleMappingValidator {
	return &EndlessAisleMappingValidator{
		Rules: []EndlessAisleMappingRule{
			&EndlessAisleMappingLabelLengthRule{MaxLength: 32},
			&EndlessAisleMappingCodePrefixRule{Prefix: "Q"},
			&EndlessAisleMappingRequiredCodeRule{Message: "endless aisle mapping needs an entry"},
		},
	}
}

// EndlessAisleMappingStore keeps endless aisle mappings by code.
type EndlessAisleMappingStore interface {
	Find(code string) (*EndlessAisleMapping, bool)
	Save(item *EndlessAisleMapping)
	Remove(code string) bool
	List() []*EndlessAisleMapping
}

// MemoryEndlessAisleMappingStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleMappingStore struct {
	Items map[string]*EndlessAisleMapping
	Order []string
}

var _ EndlessAisleMappingStore = (*MemoryEndlessAisleMappingStore)(nil)

func (m *MemoryEndlessAisleMappingStore) Find(code string) (*EndlessAisleMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleMappingStore) Save(item *EndlessAisleMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleMappingStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleMappingStore) List() []*EndlessAisleMapping {
	out := []*EndlessAisleMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleMappingStore() EndlessAisleMappingStore {
	return &MemoryEndlessAisleMappingStore{Items: map[string]*EndlessAisleMapping{}, Order: []string{}}
}

// CachedEndlessAisleMappingStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleMappingStore struct {
	Inner  EndlessAisleMappingStore
	Cache  *cache.TTLCache[*EndlessAisleMapping]
	Hits   int
	Misses int
}

var _ EndlessAisleMappingStore = (*CachedEndlessAisleMappingStore)(nil)

func (c *CachedEndlessAisleMappingStore) Find(code string) (*EndlessAisleMapping, bool) {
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

func (c *CachedEndlessAisleMappingStore) Save(item *EndlessAisleMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleMappingStore) List() []*EndlessAisleMapping {
	return c.Inner.List()
}

func NewCachedEndlessAisleMappingStore(inner EndlessAisleMappingStore, ttl int, clockValue clock.Clock) EndlessAisleMappingStore {
	return &CachedEndlessAisleMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleMappingQuery selects endless aisle mappings. Empty fields match all.
type EndlessAisleMappingQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleMappingQuery) Matches(item *EndlessAisleMapping) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.Weight < e.MinWeight {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleMappingQuery) Apply(items []*EndlessAisleMapping) []*EndlessAisleMapping {
	matched := collections.Filter(items, func(candidate *EndlessAisleMapping) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleMappings(store EndlessAisleMappingStore, query *EndlessAisleMappingQuery) []*EndlessAisleMapping {
	return query.Apply(store.List())
}

// EndlessAisleMappingStep is one step of the endless aisle mapping calculation.
type EndlessAisleMappingStep interface {
	Describe() string
	Adjust(item *EndlessAisleMapping, value float64) float64
}

type TieredEndlessAisleMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleMappingStep = (*TieredEndlessAisleMappingAdjuster)(nil)

func (teama *TieredEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teama.Bounds))
}

func (teama *TieredEndlessAisleMappingAdjuster) Adjust(item *EndlessAisleMapping, value float64) float64 {
	for index := range len(teama.Bounds) {
		if value <= teama.Bounds[index] && index < len(teama.Rates) {
			return value * teama.Rates[index]
		}
	}
	return value
}

type RoundingEndlessAisleMappingAdjuster struct {
	Step float64
}

var _ EndlessAisleMappingStep = (*RoundingEndlessAisleMappingAdjuster)(nil)

func (r *RoundingEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleMappingAdjuster) Adjust(item *EndlessAisleMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedEndlessAisleMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleMappingStep = (*FlaggedEndlessAisleMappingAdjuster)(nil)

func (f *FlaggedEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleMappingAdjuster) Adjust(item *EndlessAisleMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapEndlessAisleMappingAdjuster struct {
	Cap float64
}

var _ EndlessAisleMappingStep = (*CapEndlessAisleMappingAdjuster)(nil)

func (c *CapEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleMappingAdjuster) Adjust(item *EndlessAisleMapping, value float64) float64 {
	return min(value, c.Cap)
}

// EndlessAisleMappingEngine runs the endless aisle mapping steps in order and keeps a trace of each.
type EndlessAisleMappingEngine struct {
	Steps   []EndlessAisleMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleMappingEngine) Evaluate(item *EndlessAisleMapping) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleMappingEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleMappingEngine) EvaluateAll(items []*EndlessAisleMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultEndlessAisleMappingEngine(flagsValue *flags.Registry) *EndlessAisleMappingEngine {
	return &EndlessAisleMappingEngine{
		Steps: []EndlessAisleMappingStep{
			&TieredEndlessAisleMappingAdjuster{Bounds: []float64{1236.0, 9403.0}, Rates: []float64{1.16, 1.13}},
			&RoundingEndlessAisleMappingAdjuster{Step: 0.05},
			&FlaggedEndlessAisleMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-mapping-seasonal",
				Percent: 6.1,
			},
			&CapEndlessAisleMappingAdjuster{Cap: 34623.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 56865.9,
	}
}

// EndlessAisleMappingWorkflow moves endless aisle mappings through their life cycle and keeps a journal of
// what it did.
type EndlessAisleMappingWorkflow struct {
	Store     EndlessAisleMappingStore
	Validator *EndlessAisleMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleMappingEngine
}

func (e *EndlessAisleMappingWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleMappingWorkflow) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle mapping %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleMappingStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (e *EndlessAisleMappingWorkflow) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle mapping %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleMappingStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (e *EndlessAisleMappingWorkflow) Evaluate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle mapping %v not found", code)
	}
	result := e.Engine.Evaluate(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleMappingWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleMappingWorkflow(store EndlessAisleMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAisleMappingWorkflow {
	return &EndlessAisleMappingWorkflow{
		Store:     store,
		Validator: DefaultEndlessAisleMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleMappingEngine(flagsValue),
	}
}

func MergeEndlessAisleMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeEndlessAisleMapping runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleMapping() int {
	policy := retry.DefaultPolicy("endless-aisle-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
