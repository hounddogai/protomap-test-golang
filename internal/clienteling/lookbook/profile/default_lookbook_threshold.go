package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultLookbookThresholdStatus where a default lookbook threshold is in its life cycle.
type DefaultLookbookThresholdStatus string

const (
	DefaultLookbookThresholdStatusProposed  DefaultLookbookThresholdStatus = "proposed"
	DefaultLookbookThresholdStatusApproved  DefaultLookbookThresholdStatus = "approved"
	DefaultLookbookThresholdStatusRejected  DefaultLookbookThresholdStatus = "rejected"
	DefaultLookbookThresholdStatusWithdrawn DefaultLookbookThresholdStatus = "withdrawn"
)

// DefaultLookbookThreshold is a default lookbook threshold. Its code is unique within a tenant.
type DefaultLookbookThreshold struct {
	Code        string
	Title       string
	Sequence    int
	WindowDays  int
	Segment     string
	EndsAt      int
	Quantity    int
	Rate        float64
	Description string
	Minimum     float64
	Status      DefaultLookbookThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultLookbookThreshold) IsTerminal() bool {
	switch d.Status {
	case DefaultLookbookThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultLookbookThreshold) CanMoveTo(next DefaultLookbookThresholdStatus) bool {
	switch d.Status {
	case DefaultLookbookThresholdStatusProposed:
		switch next {
		case DefaultLookbookThresholdStatusRejected:
			return true
		}
		return false
	case DefaultLookbookThresholdStatusApproved:
		switch next {
		case DefaultLookbookThresholdStatusRejected, DefaultLookbookThresholdStatusWithdrawn:
			return true
		}
		return false
	case DefaultLookbookThresholdStatusRejected:
		return next == DefaultLookbookThresholdStatusWithdrawn
	}
	return false
}

func (d *DefaultLookbookThreshold) MoveTo(next DefaultLookbookThresholdStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default lookbook threshold %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultLookbookThreshold) Label() string {
	return fmt.Sprintf("%v %v", "default lookbook threshold", d.Code)
}

func (d *DefaultLookbookThreshold) ProjectedTotal() float64 {
	return math.Round((d.Minimum-float64(d.Sequence))*100) / 100
}

func (d *DefaultLookbookThreshold) Copy() *DefaultLookbookThreshold {
	return &DefaultLookbookThreshold{
		Code:        d.Code,
		Title:       d.Title,
		Sequence:    d.Sequence,
		WindowDays:  d.WindowDays,
		Segment:     d.Segment,
		EndsAt:      d.EndsAt,
		Quantity:    d.Quantity,
		Rate:        d.Rate,
		Description: d.Description,
		Minimum:     d.Minimum,
		Status:      d.Status,
	}
}

func (d *DefaultLookbookThreshold) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDefaultLookbookThreshold starts a default lookbook threshold in status proposed.
func NewDefaultLookbookThreshold(code string, title string) *DefaultLookbookThreshold {
	return &DefaultLookbookThreshold{
		Code:        code,
		Title:       title,
		Sequence:    0,
		WindowDays:  0,
		Segment:     "",
		EndsAt:      0,
		Quantity:    0,
		Rate:        0.0,
		Description: "",
		Minimum:     0.0,
		Status:      DefaultLookbookThresholdStatusProposed,
	}
}

// DefaultLookbookThresholdRule is a rule a default lookbook threshold must pass. Check returns its problems,
// or none.
type DefaultLookbookThresholdRule interface {
	Check(item *DefaultLookbookThreshold) []string
}

type DefaultLookbookThresholdEndsAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultLookbookThresholdRule = (*DefaultLookbookThresholdEndsAtRangeRule)(nil)

func (d *DefaultLookbookThresholdEndsAtRangeRule) Check(item *DefaultLookbookThreshold) []string {
	value := item.EndsAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultLookbookThresholdDescriptionLengthRule struct {
	MaxLength int
}

var _ DefaultLookbookThresholdRule = (*DefaultLookbookThresholdDescriptionLengthRule)(nil)

func (d *DefaultLookbookThresholdDescriptionLengthRule) Check(item *DefaultLookbookThreshold) []string {
	size := len(item.Description)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultLookbookThresholdSegmentLengthRule struct {
	MaxLength int
}

var _ DefaultLookbookThresholdRule = (*DefaultLookbookThresholdSegmentLengthRule)(nil)

func (d *DefaultLookbookThresholdSegmentLengthRule) Check(item *DefaultLookbookThreshold) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultLookbookThresholdValidator runs every rule of a default lookbook threshold.
type DefaultLookbookThresholdValidator struct {
	Rules []DefaultLookbookThresholdRule
}

func (d *DefaultLookbookThresholdValidator) Validate(item *DefaultLookbookThreshold) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultLookbookThresholdValidator) RequireValid(item *DefaultLookbookThreshold) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultLookbookThresholdValidator) ValidateAll(items []*DefaultLookbookThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultLookbookThresholdValidator() *DefaultLookbookThresholdValidator {
	return &DefaultLookbookThresholdValidator{
		Rules: []DefaultLookbookThresholdRule{
			&DefaultLookbookThresholdEndsAtRangeRule{Min: 32, Max: 80},
			&DefaultLookbookThresholdDescriptionLengthRule{MaxLength: 64},
			&DefaultLookbookThresholdSegmentLengthRule{MaxLength: 86400},
		},
	}
}

// DefaultLookbookThresholdStore keeps default lookbook thresholds by code.
type DefaultLookbookThresholdStore interface {
	Find(code string) (*DefaultLookbookThreshold, bool)
	Save(item *DefaultLookbookThreshold)
	Remove(code string) bool
	List() []*DefaultLookbookThreshold
}

// MemoryDefaultLookbookThresholdStore keeps records in memory, in the order they were first saved.
type MemoryDefaultLookbookThresholdStore struct {
	Items map[string]*DefaultLookbookThreshold
	Order []string
}

var _ DefaultLookbookThresholdStore = (*MemoryDefaultLookbookThresholdStore)(nil)

func (m *MemoryDefaultLookbookThresholdStore) Find(code string) (*DefaultLookbookThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultLookbookThresholdStore) Save(item *DefaultLookbookThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultLookbookThresholdStore) Remove(code string) bool {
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

func (m *MemoryDefaultLookbookThresholdStore) List() []*DefaultLookbookThreshold {
	out := []*DefaultLookbookThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultLookbookThresholdStore() DefaultLookbookThresholdStore {
	return &MemoryDefaultLookbookThresholdStore{
		Items: map[string]*DefaultLookbookThreshold{},
		Order: []string{},
	}
}

// CachedDefaultLookbookThresholdStore serves reads from a short-lived cache in front of another store.
type CachedDefaultLookbookThresholdStore struct {
	Inner  DefaultLookbookThresholdStore
	Cache  *cache.TTLCache[*DefaultLookbookThreshold]
	Hits   int
	Misses int
}

var _ DefaultLookbookThresholdStore = (*CachedDefaultLookbookThresholdStore)(nil)

func (c *CachedDefaultLookbookThresholdStore) Find(code string) (*DefaultLookbookThreshold, bool) {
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

func (c *CachedDefaultLookbookThresholdStore) Save(item *DefaultLookbookThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultLookbookThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultLookbookThresholdStore) List() []*DefaultLookbookThreshold {
	return c.Inner.List()
}

func NewCachedDefaultLookbookThresholdStore(inner DefaultLookbookThresholdStore, ttl int, clockValue clock.Clock) DefaultLookbookThresholdStore {
	return &CachedDefaultLookbookThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultLookbookThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultLookbookThresholdQuery selects default lookbook thresholds. Empty fields match all.
type DefaultLookbookThresholdQuery struct {
	Segment    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (d *DefaultLookbookThresholdQuery) Matches(item *DefaultLookbookThreshold) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Minimum < d.MinMinimum {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultLookbookThresholdQuery) Apply(items []*DefaultLookbookThreshold) []*DefaultLookbookThreshold {
	matched := collections.Filter(items, func(candidate *DefaultLookbookThreshold) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultLookbookThresholds(store DefaultLookbookThresholdStore, query *DefaultLookbookThresholdQuery) []*DefaultLookbookThreshold {
	return query.Apply(store.List())
}

// DefaultLookbookThresholdStep is one step of the default lookbook threshold calculation.
type DefaultLookbookThresholdStep interface {
	Describe() string
	Adjust(item *DefaultLookbookThreshold, value float64) float64
}

type PercentDefaultLookbookThresholdAdjuster struct {
	Percent float64
}

var _ DefaultLookbookThresholdStep = (*PercentDefaultLookbookThresholdAdjuster)(nil)

func (p *PercentDefaultLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultLookbookThresholdAdjuster) Adjust(item *DefaultLookbookThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDefaultLookbookThresholdAdjuster struct {
	Minimum float64
}

var _ DefaultLookbookThresholdStep = (*MinimumDefaultLookbookThresholdAdjuster)(nil)

func (m *MinimumDefaultLookbookThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultLookbookThresholdAdjuster) Adjust(item *DefaultLookbookThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentDefaultLookbookThresholdAdjuster struct {
	Factors map[string]float64
}

var _ DefaultLookbookThresholdStep = (*SegmentDefaultLookbookThresholdAdjuster)(nil)

func (s *SegmentDefaultLookbookThresholdAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDefaultLookbookThresholdAdjuster) Adjust(item *DefaultLookbookThreshold, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DefaultLookbookThresholdEngine runs the default lookbook threshold steps in order and keeps a trace of
// each.
type DefaultLookbookThresholdEngine struct {
	Steps   []DefaultLookbookThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultLookbookThresholdEngine) Price(item *DefaultLookbookThreshold) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultLookbookThresholdEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultLookbookThresholdEngine) EvaluateAll(items []*DefaultLookbookThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultLookbookThresholdEngine() *DefaultLookbookThresholdEngine {
	return &DefaultLookbookThresholdEngine{
		Steps: []DefaultLookbookThresholdStep{
			&PercentDefaultLookbookThresholdAdjuster{Percent: 10.1},
			&MinimumDefaultLookbookThresholdAdjuster{Minimum: 24.1},
			&SegmentDefaultLookbookThresholdAdjuster{Factors: map[string]float64{"south": 0.71, "west": 1.31}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 51884.3,
	}
}

// DefaultLookbookThresholdWorkflow moves default lookbook thresholds through their life cycle and keeps a
// journal of what it did.
type DefaultLookbookThresholdWorkflow struct {
	Store     DefaultLookbookThresholdStore
	Validator *DefaultLookbookThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultLookbookThresholdEngine
}

func (d *DefaultLookbookThresholdWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultLookbookThresholdWorkflow) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default lookbook threshold %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultLookbookThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DefaultLookbookThresholdWorkflow) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default lookbook threshold %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultLookbookThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DefaultLookbookThresholdWorkflow) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default lookbook threshold %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultLookbookThresholdWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultLookbookThresholdWorkflow(store DefaultLookbookThresholdStore, clockValue clock.Clock) *DefaultLookbookThresholdWorkflow {
	return &DefaultLookbookThresholdWorkflow{
		Store:     store,
		Validator: DefaultDefaultLookbookThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultLookbookThresholdEngine(),
	}
}

// ClassifyDefaultLookbookThreshold names the band a default lookbook threshold score falls in.
func ClassifyDefaultLookbookThreshold(score float64) string {
	if score < 30.3 {
		return "elevated"
	}
	if score < 62.4 {
		return "low"
	}
	if score < 97.9 {
		return "medium"
	}
	if score < 99.9 {
		return "critical"
	}
	return "high"
}

func DefaultLookbookThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
