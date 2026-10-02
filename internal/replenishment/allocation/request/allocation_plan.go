package request

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationPlanStatus where a allocation plan is in its life cycle.
type AllocationPlanStatus string

const (
	AllocationPlanStatusNew     AllocationPlanStatus = "new"
	AllocationPlanStatusQueued  AllocationPlanStatus = "queued"
	AllocationPlanStatusRunning AllocationPlanStatus = "running"
	AllocationPlanStatusDone    AllocationPlanStatus = "done"
	AllocationPlanStatusFailed  AllocationPlanStatus = "failed"
)

// AllocationPlan is the record of a allocation plan and its current status.
type AllocationPlan struct {
	Code      string
	Name      string
	TaxCode   string
	Minimum   float64
	PackSize  int
	Segment   string
	Revision  int
	Checksum  string
	CreatedAt int
	Status    AllocationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationPlan) IsTerminal() bool {
	switch a.Status {
	case AllocationPlanStatusFailed:
		return true
	}
	return false
}

func (a *AllocationPlan) CanMoveTo(next AllocationPlanStatus) bool {
	switch a.Status {
	case AllocationPlanStatusNew:
		switch next {
		case AllocationPlanStatusQueued:
			return true
		}
		return false
	case AllocationPlanStatusQueued:
		return next == AllocationPlanStatusRunning || next == AllocationPlanStatusDone
	case AllocationPlanStatusRunning:
		switch next {
		case AllocationPlanStatusFailed:
			return true
		}
		return false
	case AllocationPlanStatusDone:
		switch next {
		case AllocationPlanStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationPlan) MoveTo(next AllocationPlanStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation plan %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	a.Revision += 1
	return nil
}

func (a *AllocationPlan) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AllocationPlan) WeightedValue() float64 {
	return math.Round((float64(a.CreatedAt)-float64(a.Revision))*100) / 100
}

func (a *AllocationPlan) Copy() *AllocationPlan {
	return &AllocationPlan{
		Code:      a.Code,
		Name:      a.Name,
		TaxCode:   a.TaxCode,
		Minimum:   a.Minimum,
		PackSize:  a.PackSize,
		Segment:   a.Segment,
		Revision:  a.Revision,
		Checksum:  a.Checksum,
		CreatedAt: a.CreatedAt,
		Status:    a.Status,
	}
}

func (a *AllocationPlan) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAllocationPlan starts a allocation plan in status new.
func NewAllocationPlan(code string, name string) *AllocationPlan {
	return &AllocationPlan{
		Code:      code,
		Name:      name,
		TaxCode:   "",
		Minimum:   0.0,
		PackSize:  0,
		Segment:   "",
		Revision:  0,
		Checksum:  "",
		CreatedAt: 0,
		Status:    AllocationPlanStatusNew,
	}
}

// AllocationPlanRule is a rule a allocation plan must pass. Check returns its problems, or none.
type AllocationPlanRule interface {
	Check(item *AllocationPlan) []string
}

type AllocationPlanCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ AllocationPlanRule = (*AllocationPlanCreatedAtRangeRule)(nil)

func (a *AllocationPlanCreatedAtRangeRule) Check(item *AllocationPlan) []string {
	value := item.CreatedAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationPlanCodePrefixRule struct {
	Prefix string
}

var _ AllocationPlanRule = (*AllocationPlanCodePrefixRule)(nil)

func (a *AllocationPlanCodePrefixRule) Check(item *AllocationPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationPlanSegmentLengthRule struct {
	MaxLength int
}

var _ AllocationPlanRule = (*AllocationPlanSegmentLengthRule)(nil)

func (a *AllocationPlanSegmentLengthRule) Check(item *AllocationPlan) []string {
	size := len(item.Segment)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationPlanValidator runs every rule of a allocation plan.
type AllocationPlanValidator struct {
	Rules []AllocationPlanRule
}

func (a *AllocationPlanValidator) Validate(item *AllocationPlan) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationPlanValidator) RequireValid(item *AllocationPlan) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationPlanValidator) ValidateAll(items []*AllocationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationPlanValidator() *AllocationPlanValidator {
	return &AllocationPlanValidator{
		Rules: []AllocationPlanRule{
			&AllocationPlanCreatedAtRangeRule{Min: 32, Max: 255},
			&AllocationPlanCodePrefixRule{Prefix: "Q"},
			&AllocationPlanSegmentLengthRule{MaxLength: 16},
		},
	}
}

// AllocationPlanStore keeps allocation plans by code.
type AllocationPlanStore interface {
	Find(code string) (*AllocationPlan, bool)
	Save(item *AllocationPlan)
	Remove(code string) bool
	List() []*AllocationPlan
}

// MemoryAllocationPlanStore keeps records in memory, in the order they were first saved.
type MemoryAllocationPlanStore struct {
	Items map[string]*AllocationPlan
	Order []string
}

var _ AllocationPlanStore = (*MemoryAllocationPlanStore)(nil)

func (m *MemoryAllocationPlanStore) Find(code string) (*AllocationPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationPlanStore) Save(item *AllocationPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationPlanStore) Remove(code string) bool {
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

func (m *MemoryAllocationPlanStore) List() []*AllocationPlan {
	out := []*AllocationPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationPlanStore() AllocationPlanStore {
	return &MemoryAllocationPlanStore{Items: map[string]*AllocationPlan{}, Order: []string{}}
}

// CachedAllocationPlanStore serves reads from a short-lived cache in front of another store.
type CachedAllocationPlanStore struct {
	Inner  AllocationPlanStore
	Cache  *cache.TTLCache[*AllocationPlan]
	Hits   int
	Misses int
}

var _ AllocationPlanStore = (*CachedAllocationPlanStore)(nil)

func (c *CachedAllocationPlanStore) Find(code string) (*AllocationPlan, bool) {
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

func (c *CachedAllocationPlanStore) Save(item *AllocationPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationPlanStore) List() []*AllocationPlan {
	return c.Inner.List()
}

func NewCachedAllocationPlanStore(inner AllocationPlanStore, ttl int, clockValue clock.Clock) AllocationPlanStore {
	return &CachedAllocationPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationPlanQuery selects allocation plans. Empty fields match all.
type AllocationPlanQuery struct {
	Segment     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (a *AllocationPlanQuery) Matches(item *AllocationPlan) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.Revision < a.MinRevision {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationPlanQuery) Apply(items []*AllocationPlan) []*AllocationPlan {
	matched := collections.Filter(items, func(candidate *AllocationPlan) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationPlans(store AllocationPlanStore, query *AllocationPlanQuery) []*AllocationPlan {
	return query.Apply(store.List())
}

// AllocationPlanAdjuster is one step of the allocation plan calculation.
type AllocationPlanAdjuster interface {
	Describe() string
	Adjust(item *AllocationPlan, value float64) float64
}

type PercentAllocationPlanAdjuster struct {
	Percent float64
}

var _ AllocationPlanAdjuster = (*PercentAllocationPlanAdjuster)(nil)

func (p *PercentAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationPlanAdjuster) Adjust(item *AllocationPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAllocationPlanAdjuster struct {
	Cap float64
}

var _ AllocationPlanAdjuster = (*CapAllocationPlanAdjuster)(nil)

func (c *CapAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationPlanAdjuster) Adjust(item *AllocationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAllocationPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationPlanAdjuster = (*FlaggedAllocationPlanAdjuster)(nil)

func (f *FlaggedAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationPlanAdjuster) Adjust(item *AllocationPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAllocationPlanAdjuster struct {
	Step float64
}

var _ AllocationPlanAdjuster = (*RoundingAllocationPlanAdjuster)(nil)

func (r *RoundingAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationPlanAdjuster) Adjust(item *AllocationPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AllocationPlanEngine runs the allocation plan steps in order and keeps a trace of each.
type AllocationPlanEngine struct {
	Steps   []AllocationPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationPlanEngine) Price(item *AllocationPlan) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationPlanEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationPlanEngine) EvaluateAll(items []*AllocationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationPlanEngine(flagsValue *flags.Registry) *AllocationPlanEngine {
	return &AllocationPlanEngine{
		Steps: []AllocationPlanAdjuster{
			&PercentAllocationPlanAdjuster{Percent: -1.2},
			&CapAllocationPlanAdjuster{Cap: 25101.0},
			&FlaggedAllocationPlanAdjuster{Flags: flagsValue, Flag: "allocation-plan-batched", Percent: 8.4},
			&RoundingAllocationPlanAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 18719.7,
	}
}

// ProbeAllocationPlan runs the default retry policy against a probe that succeeds late.
func ProbeAllocationPlan() int {
	policy := retry.DefaultPolicy("allocation-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AllocationPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AllocationPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
