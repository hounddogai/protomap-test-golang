// Package adjustment holds the basket adjustment records of insights's basket work, and the rules, stores,
// and calculations around them.
package adjustment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketAdjustmentStatus where a basket adjustment is in its life cycle.
type BasketAdjustmentStatus string

const (
	BasketAdjustmentStatusRequested BasketAdjustmentStatus = "requested"
	BasketAdjustmentStatusGranted   BasketAdjustmentStatus = "granted"
	BasketAdjustmentStatusRevoked   BasketAdjustmentStatus = "revoked"
	BasketAdjustmentStatusExpired   BasketAdjustmentStatus = "expired"
)

// BasketAdjustment is one basket adjustment, with what the planners need to act on it.
type BasketAdjustment struct {
	Code       string
	Name       string
	UnitPrice  float64
	Attributes map[string]string
	Summary    string
	Status     BasketAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketAdjustment) IsTerminal() bool {
	switch b.Status {
	case BasketAdjustmentStatusExpired:
		return true
	}
	return false
}

func (b *BasketAdjustment) CanMoveTo(next BasketAdjustmentStatus) bool {
	switch b.Status {
	case BasketAdjustmentStatusRequested:
		switch next {
		case BasketAdjustmentStatusRevoked, BasketAdjustmentStatusExpired:
			return true
		}
		return false
	case BasketAdjustmentStatusGranted:
		switch next {
		case BasketAdjustmentStatusRevoked, BasketAdjustmentStatusExpired:
			return true
		}
		return false
	case BasketAdjustmentStatusRevoked:
		return next == BasketAdjustmentStatusExpired
	}
	return false
}

func (b *BasketAdjustment) MoveTo(next BasketAdjustmentStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket adjustment %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "basket adjustment", b.Code)
}

func (b *BasketAdjustment) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BasketAdjustment) MeasuredValue() float64 {
	return b.UnitPrice
}

func (b *BasketAdjustment) Copy() *BasketAdjustment {
	return &BasketAdjustment{
		Code:       b.Code,
		Name:       b.Name,
		UnitPrice:  b.UnitPrice,
		Attributes: b.Attributes,
		Summary:    b.Summary,
		Status:     b.Status,
	}
}

func (b *BasketAdjustment) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketAdjustment starts a basket adjustment in status requested.
func NewBasketAdjustment(code string, name string) *BasketAdjustment {
	return &BasketAdjustment{
		Code:       code,
		Name:       name,
		UnitPrice:  0.0,
		Attributes: map[string]string{},
		Summary:    "",
		Status:     BasketAdjustmentStatusRequested,
	}
}

// BasketAdjustmentRule is a rule a basket adjustment must pass. Check returns its problems, or none.
type BasketAdjustmentRule interface {
	Check(item *BasketAdjustment) []string
}

type BasketAdjustmentRequiredCodeRule struct {
	Message string
}

var _ BasketAdjustmentRule = (*BasketAdjustmentRequiredCodeRule)(nil)

func (b *BasketAdjustmentRequiredCodeRule) Check(item *BasketAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketAdjustmentRequiredNameRule struct {
	Message string
}

var _ BasketAdjustmentRule = (*BasketAdjustmentRequiredNameRule)(nil)

func (b *BasketAdjustmentRequiredNameRule) Check(item *BasketAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketAdjustmentSummaryLengthRule struct {
	MaxLength int
}

var _ BasketAdjustmentRule = (*BasketAdjustmentSummaryLengthRule)(nil)

func (b *BasketAdjustmentSummaryLengthRule) Check(item *BasketAdjustment) []string {
	size := len(item.Summary)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ BasketAdjustmentRule = (*BasketAdjustmentNameLengthRule)(nil)

func (b *BasketAdjustmentNameLengthRule) Check(item *BasketAdjustment) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketAdjustmentUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ BasketAdjustmentRule = (*BasketAdjustmentUnitPriceRangeRule)(nil)

func (b *BasketAdjustmentUnitPriceRangeRule) Check(item *BasketAdjustment) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, b.Max))
	}
	return problems
}

// BasketAdjustmentValidator runs every rule of a basket adjustment.
type BasketAdjustmentValidator struct {
	Rules []BasketAdjustmentRule
}

func (b *BasketAdjustmentValidator) Validate(item *BasketAdjustment) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketAdjustmentValidator) RequireValid(item *BasketAdjustment) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketAdjustmentValidator) ValidateAll(items []*BasketAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketAdjustmentValidator() *BasketAdjustmentValidator {
	return &BasketAdjustmentValidator{
		Rules: []BasketAdjustmentRule{
			&BasketAdjustmentRequiredCodeRule{Message: "basket adjustment needs an entry"},
			&BasketAdjustmentRequiredNameRule{Message: "basket adjustment needs a value"},
			&BasketAdjustmentSummaryLengthRule{MaxLength: 120},
			&BasketAdjustmentNameLengthRule{MaxLength: 120},
			&BasketAdjustmentUnitPriceRangeRule{Min: 10.0, Max: 1530.5},
		},
	}
}

// BasketAdjustmentStore keeps basket adjustments by code.
type BasketAdjustmentStore interface {
	Find(code string) (*BasketAdjustment, bool)
	Save(item *BasketAdjustment)
	Remove(code string) bool
	List() []*BasketAdjustment
}

// MemoryBasketAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryBasketAdjustmentStore struct {
	Items map[string]*BasketAdjustment
	Order []string
}

var _ BasketAdjustmentStore = (*MemoryBasketAdjustmentStore)(nil)

func (m *MemoryBasketAdjustmentStore) Find(code string) (*BasketAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketAdjustmentStore) Save(item *BasketAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryBasketAdjustmentStore) List() []*BasketAdjustment {
	out := []*BasketAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketAdjustmentStore() BasketAdjustmentStore {
	return &MemoryBasketAdjustmentStore{Items: map[string]*BasketAdjustment{}, Order: []string{}}
}

// CachedBasketAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedBasketAdjustmentStore struct {
	Inner  BasketAdjustmentStore
	Cache  *cache.TTLCache[*BasketAdjustment]
	Hits   int
	Misses int
}

var _ BasketAdjustmentStore = (*CachedBasketAdjustmentStore)(nil)

func (c *CachedBasketAdjustmentStore) Find(code string) (*BasketAdjustment, bool) {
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

func (c *CachedBasketAdjustmentStore) Save(item *BasketAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketAdjustmentStore) List() []*BasketAdjustment {
	return c.Inner.List()
}

func NewCachedBasketAdjustmentStore(inner BasketAdjustmentStore, ttl int, clockValue clock.Clock) BasketAdjustmentStore {
	return &CachedBasketAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketAdjustmentQuery selects basket adjustments. Empty fields match all.
type BasketAdjustmentQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (b *BasketAdjustmentQuery) Matches(item *BasketAdjustment) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.UnitPrice < b.MinUnitPrice {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketAdjustmentQuery) Apply(items []*BasketAdjustment) []*BasketAdjustment {
	matched := collections.Filter(items, func(candidate *BasketAdjustment) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketAdjustments(store BasketAdjustmentStore, query *BasketAdjustmentQuery) []*BasketAdjustment {
	return query.Apply(store.List())
}

// BasketAdjustmentFactor is one step of the basket adjustment calculation.
type BasketAdjustmentFactor interface {
	Describe() string
	Adjust(item *BasketAdjustment, value float64) float64
}

type TieredBasketAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketAdjustmentFactor = (*TieredBasketAdjustmentAdjuster)(nil)

func (tbaa *TieredBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbaa.Bounds))
}

func (tbaa *TieredBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	for index := range len(tbaa.Bounds) {
		if value <= tbaa.Bounds[index] && index < len(tbaa.Rates) {
			return value * tbaa.Rates[index]
		}
	}
	return value
}

type PercentBasketAdjustmentAdjuster struct {
	Percent float64
}

var _ BasketAdjustmentFactor = (*PercentBasketAdjustmentAdjuster)(nil)

func (p *PercentBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameBasketAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ BasketAdjustmentFactor = (*NameBasketAdjustmentAdjuster)(nil)

func (n *NameBasketAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumBasketAdjustmentAdjuster struct {
	Minimum float64
}

var _ BasketAdjustmentFactor = (*MinimumBasketAdjustmentAdjuster)(nil)

func (m *MinimumBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBasketAdjustmentAdjuster struct {
	Step float64
}

var _ BasketAdjustmentFactor = (*RoundingBasketAdjustmentAdjuster)(nil)

func (r *RoundingBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBasketAdjustmentAdjuster struct {
	Cap float64
}

var _ BasketAdjustmentFactor = (*CapBasketAdjustmentAdjuster)(nil)

func (c *CapBasketAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketAdjustmentAdjuster) Adjust(item *BasketAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// BasketAdjustmentEngine runs the basket adjustment steps in order and keeps a trace of each.
type BasketAdjustmentEngine struct {
	Steps   []BasketAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketAdjustmentEngine) Evaluate(item *BasketAdjustment) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketAdjustmentEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketAdjustmentEngine) EvaluateAll(items []*BasketAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketAdjustmentEngine() *BasketAdjustmentEngine {
	return &BasketAdjustmentEngine{
		Steps: []BasketAdjustmentFactor{
			&TieredBasketAdjustmentAdjuster{
				Bounds: []float64{707.0, 3487.0, 6930.0},
				Rates:  []float64{0.92, 1.11, 0.93},
			},
			&PercentBasketAdjustmentAdjuster{Percent: -24.6},
			&NameBasketAdjustmentAdjuster{Factors: map[string]float64{"retail": 1.22, "central": 1.12}},
			&MinimumBasketAdjustmentAdjuster{Minimum: 9.9},
			&RoundingBasketAdjustmentAdjuster{Step: 1.0},
			&CapBasketAdjustmentAdjuster{Cap: 11554.0},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 75187.5,
	}
}

// BasketAdjustmentWorkflow moves basket adjustments through their life cycle and keeps a journal of what it
// did.
type BasketAdjustmentWorkflow struct {
	Store     BasketAdjustmentStore
	Validator *BasketAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketAdjustmentEngine
}

func (b *BasketAdjustmentWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketAdjustmentWorkflow) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket adjustment %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketAdjustmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (b *BasketAdjustmentWorkflow) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket adjustment %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketAdjustmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (b *BasketAdjustmentWorkflow) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket adjustment %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketAdjustmentWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketAdjustmentWorkflow(store BasketAdjustmentStore, clockValue clock.Clock) *BasketAdjustmentWorkflow {
	return &BasketAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultBasketAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketAdjustmentEngine(),
	}
}

func BasketAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeBasketAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
