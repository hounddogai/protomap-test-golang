// Package adjustment holds the churn adjustment records of insights's churn work, and the rules, stores, and
// calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnAdjustmentStatus where a churn adjustment is in its life cycle.
type ChurnAdjustmentStatus string

const (
	ChurnAdjustmentStatusNew     ChurnAdjustmentStatus = "new"
	ChurnAdjustmentStatusQueued  ChurnAdjustmentStatus = "queued"
	ChurnAdjustmentStatusRunning ChurnAdjustmentStatus = "running"
	ChurnAdjustmentStatusDone    ChurnAdjustmentStatus = "done"
	ChurnAdjustmentStatusFailed  ChurnAdjustmentStatus = "failed"
)

// ChurnAdjustment is the record of a churn adjustment and its current status.
type ChurnAdjustment struct {
	Code      string
	Label     string
	Region    string
	Revision  int
	Title     string
	Threshold float64
	Status    ChurnAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnAdjustment) IsTerminal() bool {
	switch c.Status {
	case ChurnAdjustmentStatusFailed:
		return true
	}
	return false
}

func (c *ChurnAdjustment) CanMoveTo(next ChurnAdjustmentStatus) bool {
	switch c.Status {
	case ChurnAdjustmentStatusNew:
		switch next {
		case ChurnAdjustmentStatusRunning, ChurnAdjustmentStatusDone:
			return true
		}
		return false
	case ChurnAdjustmentStatusQueued:
		return next == ChurnAdjustmentStatusDone
	case ChurnAdjustmentStatusRunning:
		return next == ChurnAdjustmentStatusDone || next == ChurnAdjustmentStatusFailed
	case ChurnAdjustmentStatusDone:
		return next == ChurnAdjustmentStatusFailed
	}
	return false
}

func (c *ChurnAdjustment) MoveTo(next ChurnAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ChurnAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "churn adjustment", c.Code)
}

func (c *ChurnAdjustment) EffectiveExposure() float64 {
	return math.Round((float64(c.Revision)-c.Threshold)*100) / 100
}

func (c *ChurnAdjustment) Copy() *ChurnAdjustment {
	return &ChurnAdjustment{
		Code:      c.Code,
		Label:     c.Label,
		Region:    c.Region,
		Revision:  c.Revision,
		Title:     c.Title,
		Threshold: c.Threshold,
		Status:    c.Status,
	}
}

func (c *ChurnAdjustment) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewChurnAdjustment starts a churn adjustment in status new.
func NewChurnAdjustment(code string, label string) *ChurnAdjustment {
	return &ChurnAdjustment{
		Code:      code,
		Label:     label,
		Region:    "",
		Revision:  0,
		Title:     "",
		Threshold: 0.0,
		Status:    ChurnAdjustmentStatusNew,
	}
}

// ChurnAdjustmentRule is a rule a churn adjustment must pass. Check returns its problems, or none.
type ChurnAdjustmentRule interface {
	Check(item *ChurnAdjustment) []string
}

type ChurnAdjustmentRequiredTitleRule struct {
	Message string
}

var _ ChurnAdjustmentRule = (*ChurnAdjustmentRequiredTitleRule)(nil)

func (c *ChurnAdjustmentRequiredTitleRule) Check(item *ChurnAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnAdjustmentRequiredLabelRule struct {
	Message string
}

var _ ChurnAdjustmentRule = (*ChurnAdjustmentRequiredLabelRule)(nil)

func (c *ChurnAdjustmentRequiredLabelRule) Check(item *ChurnAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnAdjustmentRequiredRegionRule struct {
	Message string
}

var _ ChurnAdjustmentRule = (*ChurnAdjustmentRequiredRegionRule)(nil)

func (c *ChurnAdjustmentRequiredRegionRule) Check(item *ChurnAdjustment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ ChurnAdjustmentRule = (*ChurnAdjustmentCodePrefixRule)(nil)

func (c *ChurnAdjustmentCodePrefixRule) Check(item *ChurnAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChurnAdjustmentValidator runs every rule of a churn adjustment.
type ChurnAdjustmentValidator struct {
	Rules []ChurnAdjustmentRule
}

func (c *ChurnAdjustmentValidator) Validate(item *ChurnAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChurnAdjustmentValidator) RequireValid(item *ChurnAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnAdjustmentValidator) ValidateAll(items []*ChurnAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnAdjustmentValidator() *ChurnAdjustmentValidator {
	return &ChurnAdjustmentValidator{
		Rules: []ChurnAdjustmentRule{
			&ChurnAdjustmentRequiredTitleRule{Message: "churn adjustment needs a value"},
			&ChurnAdjustmentRequiredLabelRule{Message: "churn adjustment needs a value"},
			&ChurnAdjustmentRequiredRegionRule{Message: "churn adjustment needs a value"},
			&ChurnAdjustmentCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ChurnAdjustmentStore keeps churn adjustments by code.
type ChurnAdjustmentStore interface {
	Find(code string) (*ChurnAdjustment, bool)
	Save(item *ChurnAdjustment)
	Remove(code string) bool
	List() []*ChurnAdjustment
}

// MemoryChurnAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryChurnAdjustmentStore struct {
	Items map[string]*ChurnAdjustment
	Order []string
}

var _ ChurnAdjustmentStore = (*MemoryChurnAdjustmentStore)(nil)

func (m *MemoryChurnAdjustmentStore) Find(code string) (*ChurnAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnAdjustmentStore) Save(item *ChurnAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryChurnAdjustmentStore) List() []*ChurnAdjustment {
	out := []*ChurnAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnAdjustmentStore() ChurnAdjustmentStore {
	return &MemoryChurnAdjustmentStore{Items: map[string]*ChurnAdjustment{}, Order: []string{}}
}

// CachedChurnAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedChurnAdjustmentStore struct {
	Inner  ChurnAdjustmentStore
	Cache  *cache.TTLCache[*ChurnAdjustment]
	Hits   int
	Misses int
}

var _ ChurnAdjustmentStore = (*CachedChurnAdjustmentStore)(nil)

func (c *CachedChurnAdjustmentStore) Find(code string) (*ChurnAdjustment, bool) {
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

func (c *CachedChurnAdjustmentStore) Save(item *ChurnAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnAdjustmentStore) List() []*ChurnAdjustment {
	return c.Inner.List()
}

func NewCachedChurnAdjustmentStore(inner ChurnAdjustmentStore, ttl int, clockValue clock.Clock) ChurnAdjustmentStore {
	return &CachedChurnAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnAdjustmentQuery selects churn adjustments. Empty fields match all.
type ChurnAdjustmentQuery struct {
	Region       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *ChurnAdjustmentQuery) Matches(item *ChurnAdjustment) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnAdjustmentQuery) Apply(items []*ChurnAdjustment) []*ChurnAdjustment {
	matched := collections.Filter(items, func(candidate *ChurnAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnAdjustments(store ChurnAdjustmentStore, query *ChurnAdjustmentQuery) []*ChurnAdjustment {
	return query.Apply(store.List())
}

// ChurnAdjustmentModifier is one step of the churn adjustment calculation.
type ChurnAdjustmentModifier interface {
	Describe() string
	Adjust(item *ChurnAdjustment, value float64) float64
}

type RoundingChurnAdjustmentAdjuster struct {
	Step float64
}

var _ ChurnAdjustmentModifier = (*RoundingChurnAdjustmentAdjuster)(nil)

func (r *RoundingChurnAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnAdjustmentAdjuster) Adjust(item *ChurnAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChurnAdjustmentAdjuster struct {
	Minimum float64
}

var _ ChurnAdjustmentModifier = (*MinimumChurnAdjustmentAdjuster)(nil)

func (m *MinimumChurnAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnAdjustmentAdjuster) Adjust(item *ChurnAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionChurnAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ ChurnAdjustmentModifier = (*RegionChurnAdjustmentAdjuster)(nil)

func (r *RegionChurnAdjustmentAdjuster) Describe() string {
	return "by region"
}

func (r *RegionChurnAdjustmentAdjuster) Adjust(item *ChurnAdjustment, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnAdjustmentEngine runs the churn adjustment steps in order and keeps a trace of each.
type ChurnAdjustmentEngine struct {
	Steps   []ChurnAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnAdjustmentEngine) Evaluate(item *ChurnAdjustment) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnAdjustmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnAdjustmentEngine) EvaluateAll(items []*ChurnAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChurnAdjustmentEngine() *ChurnAdjustmentEngine {
	return &ChurnAdjustmentEngine{
		Steps: []ChurnAdjustmentModifier{
			&RoundingChurnAdjustmentAdjuster{Step: 1.0},
			&MinimumChurnAdjustmentAdjuster{Minimum: 39.5},
			&RegionChurnAdjustmentAdjuster{
				Factors: map[string]float64{"online": 1.16, "central": 0.85, "north": 0.92},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 28507.1,
	}
}

// ChurnAdjustmentBudgetFit counts how many amounts fit in a budget of 38649.0, in order.
func ChurnAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38649.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChurnAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeChurnAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeChurnAdjustment() int {
	policy := retry.DefaultPolicy("churn-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
