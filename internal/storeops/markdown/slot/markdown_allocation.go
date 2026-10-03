package slot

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

// MarkdownAllocationStatus where a markdown allocation is in its life cycle.
type MarkdownAllocationStatus string

const (
	MarkdownAllocationStatusCreated   MarkdownAllocationStatus = "created"
	MarkdownAllocationStatusValidated MarkdownAllocationStatus = "validated"
	MarkdownAllocationStatusPublished MarkdownAllocationStatus = "published"
	MarkdownAllocationStatusRetired   MarkdownAllocationStatus = "retired"
)

// MarkdownAllocation is the record of a markdown allocation and its current status.
type MarkdownAllocation struct {
	Code       string
	Title      string
	Cost       float64
	MarginRate float64
	Segment    string
	UnitPrice  float64
	Threshold  float64
	Status     MarkdownAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownAllocation) IsTerminal() bool {
	switch m.Status {
	case MarkdownAllocationStatusRetired:
		return true
	}
	return false
}

func (m *MarkdownAllocation) CanMoveTo(next MarkdownAllocationStatus) bool {
	switch m.Status {
	case MarkdownAllocationStatusCreated:
		switch next {
		case MarkdownAllocationStatusPublished, MarkdownAllocationStatusRetired:
			return true
		}
		return false
	case MarkdownAllocationStatusValidated:
		return next == MarkdownAllocationStatusRetired
	case MarkdownAllocationStatusPublished:
		switch next {
		case MarkdownAllocationStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownAllocation) MoveTo(next MarkdownAllocationStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown allocation %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownAllocation) Label() string {
	return fmt.Sprintf("%v %v", "markdown allocation", m.Code)
}

func (m *MarkdownAllocation) EffectiveExposure() float64 {
	return math.Round(m.MarginRate*m.Threshold*100) / 100
}

func (m *MarkdownAllocation) Copy() *MarkdownAllocation {
	return &MarkdownAllocation{
		Code:       m.Code,
		Title:      m.Title,
		Cost:       m.Cost,
		MarginRate: m.MarginRate,
		Segment:    m.Segment,
		UnitPrice:  m.UnitPrice,
		Threshold:  m.Threshold,
		Status:     m.Status,
	}
}

func (m *MarkdownAllocation) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewMarkdownAllocation starts a markdown allocation in status created.
func NewMarkdownAllocation(code string, title string) *MarkdownAllocation {
	return &MarkdownAllocation{
		Code:       code,
		Title:      title,
		Cost:       0.0,
		MarginRate: 0.0,
		Segment:    "",
		UnitPrice:  0.0,
		Threshold:  0.0,
		Status:     MarkdownAllocationStatusCreated,
	}
}

// MarkdownAllocationRule is a rule a markdown allocation must pass. Check returns its problems, or none.
type MarkdownAllocationRule interface {
	Check(item *MarkdownAllocation) []string
}

type MarkdownAllocationSegmentLengthRule struct {
	MaxLength int
}

var _ MarkdownAllocationRule = (*MarkdownAllocationSegmentLengthRule)(nil)

func (m *MarkdownAllocationSegmentLengthRule) Check(item *MarkdownAllocation) []string {
	size := len(item.Segment)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownAllocationCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownAllocationRule = (*MarkdownAllocationCodeLengthRule)(nil)

func (m *MarkdownAllocationCodeLengthRule) Check(item *MarkdownAllocation) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownAllocationTitleLengthRule struct {
	MaxLength int
}

var _ MarkdownAllocationRule = (*MarkdownAllocationTitleLengthRule)(nil)

func (m *MarkdownAllocationTitleLengthRule) Check(item *MarkdownAllocation) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownAllocationValidator runs every rule of a markdown allocation.
type MarkdownAllocationValidator struct {
	Rules []MarkdownAllocationRule
}

func (m *MarkdownAllocationValidator) Validate(item *MarkdownAllocation) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownAllocationValidator) RequireValid(item *MarkdownAllocation) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownAllocationValidator) ValidateAll(items []*MarkdownAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownAllocationValidator() *MarkdownAllocationValidator {
	return &MarkdownAllocationValidator{
		Rules: []MarkdownAllocationRule{
			&MarkdownAllocationSegmentLengthRule{MaxLength: 16},
			&MarkdownAllocationCodeLengthRule{MaxLength: 255},
			&MarkdownAllocationTitleLengthRule{MaxLength: 255},
		},
	}
}

// MarkdownAllocationStore keeps markdown allocations by code.
type MarkdownAllocationStore interface {
	Find(code string) (*MarkdownAllocation, bool)
	Save(item *MarkdownAllocation)
	Remove(code string) bool
	List() []*MarkdownAllocation
}

// MemoryMarkdownAllocationStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownAllocationStore struct {
	Items map[string]*MarkdownAllocation
	Order []string
}

var _ MarkdownAllocationStore = (*MemoryMarkdownAllocationStore)(nil)

func (m *MemoryMarkdownAllocationStore) Find(code string) (*MarkdownAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownAllocationStore) Save(item *MarkdownAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownAllocationStore) Remove(code string) bool {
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

func (m *MemoryMarkdownAllocationStore) List() []*MarkdownAllocation {
	out := []*MarkdownAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownAllocationStore() MarkdownAllocationStore {
	return &MemoryMarkdownAllocationStore{Items: map[string]*MarkdownAllocation{}, Order: []string{}}
}

// CachedMarkdownAllocationStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownAllocationStore struct {
	Inner  MarkdownAllocationStore
	Cache  *cache.TTLCache[*MarkdownAllocation]
	Hits   int
	Misses int
}

var _ MarkdownAllocationStore = (*CachedMarkdownAllocationStore)(nil)

func (c *CachedMarkdownAllocationStore) Find(code string) (*MarkdownAllocation, bool) {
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

func (c *CachedMarkdownAllocationStore) Save(item *MarkdownAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownAllocationStore) List() []*MarkdownAllocation {
	return c.Inner.List()
}

func NewCachedMarkdownAllocationStore(inner MarkdownAllocationStore, ttl int, clockValue clock.Clock) MarkdownAllocationStore {
	return &CachedMarkdownAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownAllocationQuery selects markdown allocations. Empty fields match all.
type MarkdownAllocationQuery struct {
	Segment       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (m *MarkdownAllocationQuery) Matches(item *MarkdownAllocation) bool {
	if m.Segment != "" && text.Normalize(item.Segment) != text.Normalize(m.Segment) {
		return false
	}
	if item.MarginRate < m.MinMarginRate {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownAllocationQuery) Apply(items []*MarkdownAllocation) []*MarkdownAllocation {
	matched := collections.Filter(items, func(candidate *MarkdownAllocation) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownAllocations(store MarkdownAllocationStore, query *MarkdownAllocationQuery) []*MarkdownAllocation {
	return query.Apply(store.List())
}

// MarkdownAllocationStep is one step of the markdown allocation calculation.
type MarkdownAllocationStep interface {
	Describe() string
	Adjust(item *MarkdownAllocation, value float64) float64
}

type MinimumMarkdownAllocationAdjuster struct {
	Minimum float64
}

var _ MarkdownAllocationStep = (*MinimumMarkdownAllocationAdjuster)(nil)

func (m *MinimumMarkdownAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownAllocationAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingMarkdownAllocationAdjuster struct {
	Step float64
}

var _ MarkdownAllocationStep = (*RoundingMarkdownAllocationAdjuster)(nil)

func (r *RoundingMarkdownAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownAllocationAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapMarkdownAllocationAdjuster struct {
	Cap float64
}

var _ MarkdownAllocationStep = (*CapMarkdownAllocationAdjuster)(nil)

func (c *CapMarkdownAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownAllocationAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type MarkdownAllocationCostOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownAllocationStep = (*MarkdownAllocationCostOffsetAdjuster)(nil)

func (m *MarkdownAllocationCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", m.Weight)
}

func (m *MarkdownAllocationCostOffsetAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	return value + item.Cost*m.Weight
}

type SegmentMarkdownAllocationAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownAllocationStep = (*SegmentMarkdownAllocationAdjuster)(nil)

func (s *SegmentMarkdownAllocationAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentMarkdownAllocationAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedMarkdownAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownAllocationStep = (*FlaggedMarkdownAllocationAdjuster)(nil)

func (f *FlaggedMarkdownAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownAllocationAdjuster) Adjust(item *MarkdownAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// MarkdownAllocationEngine runs the markdown allocation steps in order and keeps a trace of each.
type MarkdownAllocationEngine struct {
	Steps   []MarkdownAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownAllocationEngine) Evaluate(item *MarkdownAllocation) float64 {
	current := item.EffectiveExposure()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownAllocationEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownAllocationEngine) EvaluateAll(items []*MarkdownAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownAllocationEngine(flagsValue *flags.Registry) *MarkdownAllocationEngine {
	return &MarkdownAllocationEngine{
		Steps: []MarkdownAllocationStep{
			&MinimumMarkdownAllocationAdjuster{Minimum: 29.3},
			&RoundingMarkdownAllocationAdjuster{Step: 0.1},
			&CapMarkdownAllocationAdjuster{Cap: 38328.0},
			&MarkdownAllocationCostOffsetAdjuster{Weight: 1.03},
			&SegmentMarkdownAllocationAdjuster{Factors: map[string]float64{"north": 0.73, "west": 1.05}},
			&FlaggedMarkdownAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-allocation-global",
				Percent: -7.1,
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 26478.7,
	}
}

// MarkdownAllocationWorkflow moves markdown allocations through their life cycle and keeps a journal of what
// it did.
type MarkdownAllocationWorkflow struct {
	Store     MarkdownAllocationStore
	Validator *MarkdownAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownAllocationEngine
}

func (m *MarkdownAllocationWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownAllocationWorkflow) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown allocation %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *MarkdownAllocationWorkflow) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown allocation %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *MarkdownAllocationWorkflow) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown allocation %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownAllocationWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownAllocationWorkflow(store MarkdownAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownAllocationWorkflow {
	return &MarkdownAllocationWorkflow{
		Store:     store,
		Validator: DefaultMarkdownAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownAllocationEngine(flagsValue),
	}
}

func MarkdownAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeMarkdownAllocation runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownAllocation() int {
	policy := retry.DefaultPolicy("markdown-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
