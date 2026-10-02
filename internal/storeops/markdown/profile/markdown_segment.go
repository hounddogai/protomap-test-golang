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

// MarkdownSegmentStatus where a markdown segment is in its life cycle.
type MarkdownSegmentStatus string

const (
	MarkdownSegmentStatusDraft     MarkdownSegmentStatus = "draft"
	MarkdownSegmentStatusPending   MarkdownSegmentStatus = "pending"
	MarkdownSegmentStatusActive    MarkdownSegmentStatus = "active"
	MarkdownSegmentStatusSuspended MarkdownSegmentStatus = "suspended"
	MarkdownSegmentStatusClosed    MarkdownSegmentStatus = "closed"
)

// MarkdownSegment is one markdown segment, with what the planners need to act on it.
type MarkdownSegment struct {
	Code       string
	Label      string
	UpdatedAt  int
	Threshold  float64
	Version    int
	StartsAt   int
	Quantity   int
	BasketSize int
	Status     MarkdownSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownSegment) IsTerminal() bool {
	switch m.Status {
	case MarkdownSegmentStatusClosed:
		return true
	}
	return false
}

func (m *MarkdownSegment) CanMoveTo(next MarkdownSegmentStatus) bool {
	switch m.Status {
	case MarkdownSegmentStatusDraft:
		switch next {
		case MarkdownSegmentStatusActive, MarkdownSegmentStatusSuspended:
			return true
		}
		return false
	case MarkdownSegmentStatusPending:
		switch next {
		case MarkdownSegmentStatusSuspended, MarkdownSegmentStatusClosed:
			return true
		}
		return false
	case MarkdownSegmentStatusActive:
		return next == MarkdownSegmentStatusSuspended || next == MarkdownSegmentStatusClosed
	case MarkdownSegmentStatusSuspended:
		return next == MarkdownSegmentStatusClosed
	}
	return false
}

func (m *MarkdownSegment) MoveTo(next MarkdownSegmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown segment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	m.Version += 1
	return nil
}

func (m *MarkdownSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "markdown segment", m.Code)
}

func (m *MarkdownSegment) ProjectedExposure() float64 {
	return math.Round(m.Threshold*float64(m.UpdatedAt)*100) / 100
}

func (m *MarkdownSegment) Copy() *MarkdownSegment {
	return &MarkdownSegment{
		Code:       m.Code,
		Label:      m.Label,
		UpdatedAt:  m.UpdatedAt,
		Threshold:  m.Threshold,
		Version:    m.Version,
		StartsAt:   m.StartsAt,
		Quantity:   m.Quantity,
		BasketSize: m.BasketSize,
		Status:     m.Status,
	}
}

func (m *MarkdownSegment) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownSegment starts a markdown segment in status draft.
func NewMarkdownSegment(code string, label string) *MarkdownSegment {
	return &MarkdownSegment{
		Code:       code,
		Label:      label,
		UpdatedAt:  0,
		Threshold:  0.0,
		Version:    0,
		StartsAt:   0,
		Quantity:   0,
		BasketSize: 0,
		Status:     MarkdownSegmentStatusDraft,
	}
}

// MarkdownSegmentRule is a rule a markdown segment must pass. Check returns its problems, or none.
type MarkdownSegmentRule interface {
	Check(item *MarkdownSegment) []string
}

type MarkdownSegmentRequiredLabelRule struct {
	Message string
}

var _ MarkdownSegmentRule = (*MarkdownSegmentRequiredLabelRule)(nil)

func (m *MarkdownSegmentRequiredLabelRule) Check(item *MarkdownSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownSegmentRequiredCodeRule struct {
	Message string
}

var _ MarkdownSegmentRule = (*MarkdownSegmentRequiredCodeRule)(nil)

func (m *MarkdownSegmentRequiredCodeRule) Check(item *MarkdownSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownSegmentVersionRangeRule struct {
	Min int
	Max int
}

var _ MarkdownSegmentRule = (*MarkdownSegmentVersionRangeRule)(nil)

func (m *MarkdownSegmentVersionRangeRule) Check(item *MarkdownSegment) []string {
	value := item.Version
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownSegmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ MarkdownSegmentRule = (*MarkdownSegmentStartsAtRangeRule)(nil)

func (m *MarkdownSegmentStartsAtRangeRule) Check(item *MarkdownSegment) []string {
	value := item.StartsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownSegmentUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ MarkdownSegmentRule = (*MarkdownSegmentUpdatedAtRangeRule)(nil)

func (m *MarkdownSegmentUpdatedAtRangeRule) Check(item *MarkdownSegment) []string {
	value := item.UpdatedAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownSegmentCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownSegmentRule = (*MarkdownSegmentCodeLengthRule)(nil)

func (m *MarkdownSegmentCodeLengthRule) Check(item *MarkdownSegment) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownSegmentValidator runs every rule of a markdown segment.
type MarkdownSegmentValidator struct {
	Rules []MarkdownSegmentRule
}

func (m *MarkdownSegmentValidator) Validate(item *MarkdownSegment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownSegmentValidator) RequireValid(item *MarkdownSegment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownSegmentValidator) ValidateAll(items []*MarkdownSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownSegmentValidator() *MarkdownSegmentValidator {
	return &MarkdownSegmentValidator{
		Rules: []MarkdownSegmentRule{
			&MarkdownSegmentRequiredLabelRule{Message: "markdown segment needs a value"},
			&MarkdownSegmentRequiredCodeRule{Message: "markdown segment needs this field"},
			&MarkdownSegmentVersionRangeRule{Min: 80, Max: 120},
			&MarkdownSegmentStartsAtRangeRule{Min: 16, Max: 80},
			&MarkdownSegmentUpdatedAtRangeRule{Min: 1000, Max: 3600},
			&MarkdownSegmentCodeLengthRule{MaxLength: 120},
		},
	}
}

// MarkdownSegmentStore keeps markdown segments by code.
type MarkdownSegmentStore interface {
	Find(code string) (*MarkdownSegment, bool)
	Save(item *MarkdownSegment)
	Remove(code string) bool
	List() []*MarkdownSegment
}

// MemoryMarkdownSegmentStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownSegmentStore struct {
	Items map[string]*MarkdownSegment
	Order []string
}

var _ MarkdownSegmentStore = (*MemoryMarkdownSegmentStore)(nil)

func (m *MemoryMarkdownSegmentStore) Find(code string) (*MarkdownSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownSegmentStore) Save(item *MarkdownSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownSegmentStore) Remove(code string) bool {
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

func (m *MemoryMarkdownSegmentStore) List() []*MarkdownSegment {
	out := []*MarkdownSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownSegmentStore() MarkdownSegmentStore {
	return &MemoryMarkdownSegmentStore{Items: map[string]*MarkdownSegment{}, Order: []string{}}
}

// CachedMarkdownSegmentStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownSegmentStore struct {
	Inner  MarkdownSegmentStore
	Cache  *cache.TTLCache[*MarkdownSegment]
	Hits   int
	Misses int
}

var _ MarkdownSegmentStore = (*CachedMarkdownSegmentStore)(nil)

func (c *CachedMarkdownSegmentStore) Find(code string) (*MarkdownSegment, bool) {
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

func (c *CachedMarkdownSegmentStore) Save(item *MarkdownSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownSegmentStore) List() []*MarkdownSegment {
	return c.Inner.List()
}

func NewCachedMarkdownSegmentStore(inner MarkdownSegmentStore, ttl int, clockValue clock.Clock) MarkdownSegmentStore {
	return &CachedMarkdownSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownSegmentQuery selects markdown segments. Empty fields match all.
type MarkdownSegmentQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (m *MarkdownSegmentQuery) Matches(item *MarkdownSegment) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.UpdatedAt < m.MinUpdatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownSegmentQuery) Apply(items []*MarkdownSegment) []*MarkdownSegment {
	matched := collections.Filter(items, func(candidate *MarkdownSegment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownSegments(store MarkdownSegmentStore, query *MarkdownSegmentQuery) []*MarkdownSegment {
	return query.Apply(store.List())
}

// MarkdownSegmentStep is one step of the markdown segment calculation.
type MarkdownSegmentStep interface {
	Describe() string
	Adjust(item *MarkdownSegment, value float64) float64
}

type CapMarkdownSegmentAdjuster struct {
	Cap float64
}

var _ MarkdownSegmentStep = (*CapMarkdownSegmentAdjuster)(nil)

func (c *CapMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownSegmentAdjuster) Adjust(item *MarkdownSegment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredMarkdownSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownSegmentStep = (*TieredMarkdownSegmentAdjuster)(nil)

func (tmsa *TieredMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmsa.Bounds))
}

func (tmsa *TieredMarkdownSegmentAdjuster) Adjust(item *MarkdownSegment, value float64) float64 {
	for index := range len(tmsa.Bounds) {
		if value <= tmsa.Bounds[index] && index < len(tmsa.Rates) {
			return value * tmsa.Rates[index]
		}
	}
	return value
}

type RoundingMarkdownSegmentAdjuster struct {
	Step float64
}

var _ MarkdownSegmentStep = (*RoundingMarkdownSegmentAdjuster)(nil)

func (r *RoundingMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownSegmentAdjuster) Adjust(item *MarkdownSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumMarkdownSegmentAdjuster struct {
	Minimum float64
}

var _ MarkdownSegmentStep = (*MinimumMarkdownSegmentAdjuster)(nil)

func (m *MinimumMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownSegmentAdjuster) Adjust(item *MarkdownSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownSegmentEngine runs the markdown segment steps in order and keeps a trace of each.
type MarkdownSegmentEngine struct {
	Steps   []MarkdownSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownSegmentEngine) Run(item *MarkdownSegment) float64 {
	current := item.ProjectedExposure()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownSegmentEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownSegmentEngine) EvaluateAll(items []*MarkdownSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownSegmentEngine() *MarkdownSegmentEngine {
	return &MarkdownSegmentEngine{
		Steps: []MarkdownSegmentStep{
			&CapMarkdownSegmentAdjuster{Cap: 24548.0},
			&TieredMarkdownSegmentAdjuster{
				Bounds: []float64{78.0, 1671.0, 7661.0, 9631.0},
				Rates:  []float64{1.14, 0.94, 1.14, 1.07},
			},
			&RoundingMarkdownSegmentAdjuster{Step: 0.05},
			&MinimumMarkdownSegmentAdjuster{Minimum: 7.7},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 34865.6,
	}
}

// MarkdownSegmentCoordinator moves markdown segments through their life cycle and keeps a journal of what it
// did.
type MarkdownSegmentCoordinator struct {
	Store     MarkdownSegmentStore
	Validator *MarkdownSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownSegmentEngine
}

func (m *MarkdownSegmentCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownSegmentCoordinator) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown segment %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownSegmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (m *MarkdownSegmentCoordinator) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown segment %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownSegmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (m *MarkdownSegmentCoordinator) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown segment %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownSegmentCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewMarkdownSegmentCoordinator(store MarkdownSegmentStore, clockValue clock.Clock) *MarkdownSegmentCoordinator {
	return &MarkdownSegmentCoordinator{
		Store:     store,
		Validator: DefaultMarkdownSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownSegmentEngine(),
	}
}

// MarkdownSegmentBudgetFit counts how many amounts fit in a budget of 80511.0, in order.
func MarkdownSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80511.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeMarkdownSegmentCode puts a markdown segment code in its canonical MS- form.
func NormalizeMarkdownSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MS-") {
		return clean
	}
	return fmt.Sprintf("MS-%v", strings.ReplaceAll(clean, " ", "-"))
}
