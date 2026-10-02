package mapping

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

// BatchedVarianceAdjustmentStatus where a batched variance adjustment is in its life cycle.
type BatchedVarianceAdjustmentStatus string

const (
	BatchedVarianceAdjustmentStatusNew     BatchedVarianceAdjustmentStatus = "new"
	BatchedVarianceAdjustmentStatusQueued  BatchedVarianceAdjustmentStatus = "queued"
	BatchedVarianceAdjustmentStatusRunning BatchedVarianceAdjustmentStatus = "running"
	BatchedVarianceAdjustmentStatusDone    BatchedVarianceAdjustmentStatus = "done"
	BatchedVarianceAdjustmentStatusFailed  BatchedVarianceAdjustmentStatus = "failed"
)

// BatchedVarianceAdjustment is one batched variance adjustment, with what the planners need to act on it.
type BatchedVarianceAdjustment struct {
	Code       string
	Label      string
	Threshold  float64
	StartsAt   int
	Category   string
	UpdatedAt  int
	BasketSize int
	Title      string
	Status     BatchedVarianceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedVarianceAdjustment) IsTerminal() bool {
	switch b.Status {
	case BatchedVarianceAdjustmentStatusFailed:
		return true
	}
	return false
}

func (b *BatchedVarianceAdjustment) CanMoveTo(next BatchedVarianceAdjustmentStatus) bool {
	switch b.Status {
	case BatchedVarianceAdjustmentStatusNew:
		return next == BatchedVarianceAdjustmentStatusQueued || next == BatchedVarianceAdjustmentStatusDone
	case BatchedVarianceAdjustmentStatusQueued:
		return next == BatchedVarianceAdjustmentStatusRunning
	case BatchedVarianceAdjustmentStatusRunning:
		return next == BatchedVarianceAdjustmentStatusDone || next == BatchedVarianceAdjustmentStatusFailed
	case BatchedVarianceAdjustmentStatusDone:
		return next == BatchedVarianceAdjustmentStatusFailed
	}
	return false
}

func (b *BatchedVarianceAdjustment) MoveTo(next BatchedVarianceAdjustmentStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched variance adjustment %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedVarianceAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BatchedVarianceAdjustment) NetVolume() float64 {
	return math.Round((float64(b.UpdatedAt)-float64(b.BasketSize))*100) / 100
}

func (b *BatchedVarianceAdjustment) Copy() *BatchedVarianceAdjustment {
	return &BatchedVarianceAdjustment{
		Code:       b.Code,
		Label:      b.Label,
		Threshold:  b.Threshold,
		StartsAt:   b.StartsAt,
		Category:   b.Category,
		UpdatedAt:  b.UpdatedAt,
		BasketSize: b.BasketSize,
		Title:      b.Title,
		Status:     b.Status,
	}
}

func (b *BatchedVarianceAdjustment) GroupKey() string {
	return text.Normalize(b.Category)
}

// NewBatchedVarianceAdjustment starts a batched variance adjustment in status new.
func NewBatchedVarianceAdjustment(code string, label string) *BatchedVarianceAdjustment {
	return &BatchedVarianceAdjustment{
		Code:       code,
		Label:      label,
		Threshold:  0.0,
		StartsAt:   0,
		Category:   "",
		UpdatedAt:  0,
		BasketSize: 0,
		Title:      "",
		Status:     BatchedVarianceAdjustmentStatusNew,
	}
}

// BatchedVarianceAdjustmentRule is a rule a batched variance adjustment must pass. Check returns its
// problems, or none.
type BatchedVarianceAdjustmentRule interface {
	Check(item *BatchedVarianceAdjustment) []string
}

type BatchedVarianceAdjustmentRequiredCategoryRule struct {
	Message string
}

var _ BatchedVarianceAdjustmentRule = (*BatchedVarianceAdjustmentRequiredCategoryRule)(nil)

func (b *BatchedVarianceAdjustmentRequiredCategoryRule) Check(item *BatchedVarianceAdjustment) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedVarianceAdjustmentRequiredTitleRule struct {
	Message string
}

var _ BatchedVarianceAdjustmentRule = (*BatchedVarianceAdjustmentRequiredTitleRule)(nil)

func (b *BatchedVarianceAdjustmentRequiredTitleRule) Check(item *BatchedVarianceAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedVarianceAdjustmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ BatchedVarianceAdjustmentRule = (*BatchedVarianceAdjustmentStartsAtRangeRule)(nil)

func (b *BatchedVarianceAdjustmentStartsAtRangeRule) Check(item *BatchedVarianceAdjustment) []string {
	value := item.StartsAt
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, b.Max))
	}
	return problems
}

// BatchedVarianceAdjustmentValidator runs every rule of a batched variance adjustment.
type BatchedVarianceAdjustmentValidator struct {
	Rules []BatchedVarianceAdjustmentRule
}

func (b *BatchedVarianceAdjustmentValidator) Validate(item *BatchedVarianceAdjustment) []string {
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

func (b *BatchedVarianceAdjustmentValidator) RequireValid(item *BatchedVarianceAdjustment) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedVarianceAdjustmentValidator) ValidateAll(items []*BatchedVarianceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedVarianceAdjustmentValidator() *BatchedVarianceAdjustmentValidator {
	return &BatchedVarianceAdjustmentValidator{
		Rules: []BatchedVarianceAdjustmentRule{
			&BatchedVarianceAdjustmentRequiredCategoryRule{
				Message: "batched variance adjustment needs this field",
			},
			&BatchedVarianceAdjustmentRequiredTitleRule{Message: "batched variance adjustment needs an entry"},
			&BatchedVarianceAdjustmentStartsAtRangeRule{Min: 255, Max: 255},
		},
	}
}

// BatchedVarianceAdjustmentStore keeps batched variance adjustments by code.
type BatchedVarianceAdjustmentStore interface {
	Find(code string) (*BatchedVarianceAdjustment, bool)
	Save(item *BatchedVarianceAdjustment)
	Remove(code string) bool
	List() []*BatchedVarianceAdjustment
}

// MemoryBatchedVarianceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryBatchedVarianceAdjustmentStore struct {
	Items map[string]*BatchedVarianceAdjustment
	Order []string
}

var _ BatchedVarianceAdjustmentStore = (*MemoryBatchedVarianceAdjustmentStore)(nil)

func (m *MemoryBatchedVarianceAdjustmentStore) Find(code string) (*BatchedVarianceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedVarianceAdjustmentStore) Save(item *BatchedVarianceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedVarianceAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryBatchedVarianceAdjustmentStore) List() []*BatchedVarianceAdjustment {
	out := []*BatchedVarianceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedVarianceAdjustmentStore() BatchedVarianceAdjustmentStore {
	return &MemoryBatchedVarianceAdjustmentStore{
		Items: map[string]*BatchedVarianceAdjustment{},
		Order: []string{},
	}
}

// CachedBatchedVarianceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedBatchedVarianceAdjustmentStore struct {
	Inner  BatchedVarianceAdjustmentStore
	Cache  *cache.TTLCache[*BatchedVarianceAdjustment]
	Hits   int
	Misses int
}

var _ BatchedVarianceAdjustmentStore = (*CachedBatchedVarianceAdjustmentStore)(nil)

func (c *CachedBatchedVarianceAdjustmentStore) Find(code string) (*BatchedVarianceAdjustment, bool) {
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

func (c *CachedBatchedVarianceAdjustmentStore) Save(item *BatchedVarianceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedVarianceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedVarianceAdjustmentStore) List() []*BatchedVarianceAdjustment {
	return c.Inner.List()
}

func NewCachedBatchedVarianceAdjustmentStore(inner BatchedVarianceAdjustmentStore, ttl int, clockValue clock.Clock) BatchedVarianceAdjustmentStore {
	return &CachedBatchedVarianceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedVarianceAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedVarianceAdjustmentQuery selects batched variance adjustments. Empty fields match all.
type BatchedVarianceAdjustmentQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (b *BatchedVarianceAdjustmentQuery) Matches(item *BatchedVarianceAdjustment) bool {
	if b.Category != "" && text.Normalize(item.Category) != text.Normalize(b.Category) {
		return false
	}
	if item.UpdatedAt < b.MinUpdatedAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedVarianceAdjustmentQuery) Apply(items []*BatchedVarianceAdjustment) []*BatchedVarianceAdjustment {
	matched := collections.Filter(items, func(candidate *BatchedVarianceAdjustment) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedVarianceAdjustments(store BatchedVarianceAdjustmentStore, query *BatchedVarianceAdjustmentQuery) []*BatchedVarianceAdjustment {
	return query.Apply(store.List())
}

// BatchedVarianceAdjustmentStep is one step of the batched variance adjustment calculation.
type BatchedVarianceAdjustmentStep interface {
	Describe() string
	Adjust(item *BatchedVarianceAdjustment, value float64) float64
}

type TieredBatchedVarianceAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedVarianceAdjustmentStep = (*TieredBatchedVarianceAdjustmentAdjuster)(nil)

func (tbvaa *TieredBatchedVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbvaa.Bounds))
}

func (tbvaa *TieredBatchedVarianceAdjustmentAdjuster) Adjust(item *BatchedVarianceAdjustment, value float64) float64 {
	for index := range len(tbvaa.Bounds) {
		if value <= tbvaa.Bounds[index] && index < len(tbvaa.Rates) {
			return value * tbvaa.Rates[index]
		}
	}
	return value
}

type BatchedVarianceAdjustmentStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ BatchedVarianceAdjustmentStep = (*BatchedVarianceAdjustmentStartsAtOffsetAdjuster)(nil)

func (b *BatchedVarianceAdjustmentStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", b.Weight)
}

func (b *BatchedVarianceAdjustmentStartsAtOffsetAdjuster) Adjust(item *BatchedVarianceAdjustment, value float64) float64 {
	return value + float64(item.StartsAt)*b.Weight
}

type CapBatchedVarianceAdjustmentAdjuster struct {
	Cap float64
}

var _ BatchedVarianceAdjustmentStep = (*CapBatchedVarianceAdjustmentAdjuster)(nil)

func (c *CapBatchedVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedVarianceAdjustmentAdjuster) Adjust(item *BatchedVarianceAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// BatchedVarianceAdjustmentEngine runs the batched variance adjustment steps in order and keeps a trace of
// each.
type BatchedVarianceAdjustmentEngine struct {
	Steps   []BatchedVarianceAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedVarianceAdjustmentEngine) Evaluate(item *BatchedVarianceAdjustment) float64 {
	current := item.NetVolume()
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

func (b *BatchedVarianceAdjustmentEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedVarianceAdjustmentEngine) EvaluateAll(items []*BatchedVarianceAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedVarianceAdjustmentEngine() *BatchedVarianceAdjustmentEngine {
	return &BatchedVarianceAdjustmentEngine{
		Steps: []BatchedVarianceAdjustmentStep{
			&TieredBatchedVarianceAdjustmentAdjuster{
				Bounds: []float64{2141.0, 2859.0, 4133.0, 6968.0},
				Rates:  []float64{1.13, 1.04, 0.94, 0.81},
			},
			&BatchedVarianceAdjustmentStartsAtOffsetAdjuster{Weight: 1.55},
			&CapBatchedVarianceAdjustmentAdjuster{Cap: 7167.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 2960.6,
	}
}

// BatchedVarianceAdjustmentCoordinator moves batched variance adjustments through their life cycle and keeps
// a journal of what it did.
type BatchedVarianceAdjustmentCoordinator struct {
	Store     BatchedVarianceAdjustmentStore
	Validator *BatchedVarianceAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedVarianceAdjustmentEngine
}

func (b *BatchedVarianceAdjustmentCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedVarianceAdjustmentCoordinator) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched variance adjustment %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedVarianceAdjustmentStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BatchedVarianceAdjustmentCoordinator) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched variance adjustment %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedVarianceAdjustmentStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BatchedVarianceAdjustmentCoordinator) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched variance adjustment %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedVarianceAdjustmentCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewBatchedVarianceAdjustmentCoordinator(store BatchedVarianceAdjustmentStore, clockValue clock.Clock) *BatchedVarianceAdjustmentCoordinator {
	return &BatchedVarianceAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultBatchedVarianceAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedVarianceAdjustmentEngine(),
	}
}

func BatchedVarianceAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedVarianceAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
