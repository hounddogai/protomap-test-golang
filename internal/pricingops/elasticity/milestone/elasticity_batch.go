package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityBatchStatus where a elasticity batch is in its life cycle.
type ElasticityBatchStatus string

const (
	ElasticityBatchStatusPlanned    ElasticityBatchStatus = "planned"
	ElasticityBatchStatusScheduled  ElasticityBatchStatus = "scheduled"
	ElasticityBatchStatusInProgress ElasticityBatchStatus = "in_progress"
	ElasticityBatchStatusCompleted  ElasticityBatchStatus = "completed"
	ElasticityBatchStatusCancelled  ElasticityBatchStatus = "cancelled"
)

// ElasticityBatch is one elasticity batch, with what the planners need to act on it.
type ElasticityBatch struct {
	Code     string
	Name     string
	Cost     float64
	VendorID string
	Maximum  float64
	Minimum  float64
	Status   ElasticityBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityBatch) IsTerminal() bool {
	switch e.Status {
	case ElasticityBatchStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityBatch) CanMoveTo(next ElasticityBatchStatus) bool {
	switch e.Status {
	case ElasticityBatchStatusPlanned:
		switch next {
		case ElasticityBatchStatusInProgress, ElasticityBatchStatusCompleted:
			return true
		}
		return false
	case ElasticityBatchStatusScheduled:
		return next == ElasticityBatchStatusInProgress
	case ElasticityBatchStatusInProgress:
		return next == ElasticityBatchStatusCompleted || next == ElasticityBatchStatusCancelled
	case ElasticityBatchStatusCompleted:
		return next == ElasticityBatchStatusCancelled
	}
	return false
}

func (e *ElasticityBatch) MoveTo(next ElasticityBatchStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity batch %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityBatch) Label() string {
	return fmt.Sprintf("%v %v", "elasticity batch", e.Code)
}

func (e *ElasticityBatch) EffectiveLoad() float64 {
	return math.Round((e.Maximum+e.Cost)*100) / 100
}

func (e *ElasticityBatch) Copy() *ElasticityBatch {
	return &ElasticityBatch{
		Code:     e.Code,
		Name:     e.Name,
		Cost:     e.Cost,
		VendorID: e.VendorID,
		Maximum:  e.Maximum,
		Minimum:  e.Minimum,
		Status:   e.Status,
	}
}

func (e *ElasticityBatch) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewElasticityBatch starts a elasticity batch in status planned.
func NewElasticityBatch(code string, name string) *ElasticityBatch {
	return &ElasticityBatch{
		Code:     code,
		Name:     name,
		Cost:     0.0,
		VendorID: "",
		Maximum:  0.0,
		Minimum:  0.0,
		Status:   ElasticityBatchStatusPlanned,
	}
}

// ElasticityBatchRule is a rule a elasticity batch must pass. Check returns its problems, or none.
type ElasticityBatchRule interface {
	Check(item *ElasticityBatch) []string
}

type ElasticityBatchMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityBatchRule = (*ElasticityBatchMaximumRangeRule)(nil)

func (e *ElasticityBatchMaximumRangeRule) Check(item *ElasticityBatch) []string {
	value := item.Maximum
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityBatchCostRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityBatchRule = (*ElasticityBatchCostRangeRule)(nil)

func (e *ElasticityBatchCostRangeRule) Check(item *ElasticityBatch) []string {
	value := item.Cost
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityBatchCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityBatchRule = (*ElasticityBatchCodeLengthRule)(nil)

func (e *ElasticityBatchCodeLengthRule) Check(item *ElasticityBatch) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityBatchValidator runs every rule of a elasticity batch.
type ElasticityBatchValidator struct {
	Rules []ElasticityBatchRule
}

func (e *ElasticityBatchValidator) Validate(item *ElasticityBatch) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityBatchValidator) RequireValid(item *ElasticityBatch) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityBatchValidator) ValidateAll(items []*ElasticityBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityBatchValidator() *ElasticityBatchValidator {
	return &ElasticityBatchValidator{
		Rules: []ElasticityBatchRule{
			&ElasticityBatchMaximumRangeRule{Min: 1.0, Max: 1276.8},
			&ElasticityBatchCostRangeRule{Min: 5.9, Max: 819.2},
			&ElasticityBatchCodeLengthRule{MaxLength: 32},
		},
	}
}

// ElasticityBatchStore keeps elasticity batches by code.
type ElasticityBatchStore interface {
	Find(code string) (*ElasticityBatch, bool)
	Save(item *ElasticityBatch)
	Remove(code string) bool
	List() []*ElasticityBatch
}

// MemoryElasticityBatchStore keeps records in memory, in the order they were first saved.
type MemoryElasticityBatchStore struct {
	Items map[string]*ElasticityBatch
	Order []string
}

var _ ElasticityBatchStore = (*MemoryElasticityBatchStore)(nil)

func (m *MemoryElasticityBatchStore) Find(code string) (*ElasticityBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityBatchStore) Save(item *ElasticityBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityBatchStore) Remove(code string) bool {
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

func (m *MemoryElasticityBatchStore) List() []*ElasticityBatch {
	out := []*ElasticityBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityBatchStore() ElasticityBatchStore {
	return &MemoryElasticityBatchStore{Items: map[string]*ElasticityBatch{}, Order: []string{}}
}

// CachedElasticityBatchStore serves reads from a short-lived cache in front of another store.
type CachedElasticityBatchStore struct {
	Inner  ElasticityBatchStore
	Cache  *cache.TTLCache[*ElasticityBatch]
	Hits   int
	Misses int
}

var _ ElasticityBatchStore = (*CachedElasticityBatchStore)(nil)

func (c *CachedElasticityBatchStore) Find(code string) (*ElasticityBatch, bool) {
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

func (c *CachedElasticityBatchStore) Save(item *ElasticityBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityBatchStore) List() []*ElasticityBatch {
	return c.Inner.List()
}

func NewCachedElasticityBatchStore(inner ElasticityBatchStore, ttl int, clockValue clock.Clock) ElasticityBatchStore {
	return &CachedElasticityBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityBatchQuery selects elasticity batches. Empty fields match all.
type ElasticityBatchQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (e *ElasticityBatchQuery) Matches(item *ElasticityBatch) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.Maximum < e.MinMaximum {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityBatchQuery) Apply(items []*ElasticityBatch) []*ElasticityBatch {
	matched := collections.Filter(items, func(candidate *ElasticityBatch) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityBatches(store ElasticityBatchStore, query *ElasticityBatchQuery) []*ElasticityBatch {
	return query.Apply(store.List())
}

// ElasticityBatchFactor is one step of the elasticity batch calculation.
type ElasticityBatchFactor interface {
	Describe() string
	Adjust(item *ElasticityBatch, value float64) float64
}

type CapElasticityBatchAdjuster struct {
	Cap float64
}

var _ ElasticityBatchFactor = (*CapElasticityBatchAdjuster)(nil)

func (c *CapElasticityBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityBatchAdjuster) Adjust(item *ElasticityBatch, value float64) float64 {
	return min(value, c.Cap)
}

type NameElasticityBatchAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityBatchFactor = (*NameElasticityBatchAdjuster)(nil)

func (n *NameElasticityBatchAdjuster) Describe() string {
	return "by name"
}

func (n *NameElasticityBatchAdjuster) Adjust(item *ElasticityBatch, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedElasticityBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityBatchFactor = (*FlaggedElasticityBatchAdjuster)(nil)

func (f *FlaggedElasticityBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityBatchAdjuster) Adjust(item *ElasticityBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ElasticityBatchEngine runs the elasticity batch steps in order and keeps a trace of each.
type ElasticityBatchEngine struct {
	Steps   []ElasticityBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityBatchEngine) Price(item *ElasticityBatch) float64 {
	current := item.EffectiveLoad()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityBatchEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityBatchEngine) EvaluateAll(items []*ElasticityBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityBatchEngine(flagsValue *flags.Registry) *ElasticityBatchEngine {
	return &ElasticityBatchEngine{
		Steps: []ElasticityBatchFactor{
			&CapElasticityBatchAdjuster{Cap: 43862.0},
			&NameElasticityBatchAdjuster{Factors: map[string]float64{"north": 1.08, "online": 0.76}},
			&FlaggedElasticityBatchAdjuster{Flags: flagsValue, Flag: "elasticity-batch-strict", Percent: -2.4},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 25118.7,
	}
}

func MergeElasticityBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ElasticityBatchBudgetFit counts how many amounts fit in a budget of 35793.0, in order.
func ElasticityBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35793.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ElasticityBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
