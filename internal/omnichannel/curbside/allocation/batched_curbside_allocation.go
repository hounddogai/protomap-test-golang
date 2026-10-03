// Package allocation holds the batched curbside allocation records of omnichannel's curbside work, and the
// rules, stores, and calculations around them.
package allocation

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

// BatchedCurbsideAllocationStatus where a batched curbside allocation is in its life cycle.
type BatchedCurbsideAllocationStatus string

const (
	BatchedCurbsideAllocationStatusPlanned    BatchedCurbsideAllocationStatus = "planned"
	BatchedCurbsideAllocationStatusScheduled  BatchedCurbsideAllocationStatus = "scheduled"
	BatchedCurbsideAllocationStatusInProgress BatchedCurbsideAllocationStatus = "in_progress"
	BatchedCurbsideAllocationStatusCompleted  BatchedCurbsideAllocationStatus = "completed"
	BatchedCurbsideAllocationStatusCancelled  BatchedCurbsideAllocationStatus = "cancelled"
)

// BatchedCurbsideAllocation is one batched curbside allocation, with what the planners need to act on it.
type BatchedCurbsideAllocation struct {
	Code       string
	Name       string
	Attributes map[string]string
	Rate       float64
	Revision   int
	Status     BatchedCurbsideAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedCurbsideAllocation) IsTerminal() bool {
	switch b.Status {
	case BatchedCurbsideAllocationStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedCurbsideAllocation) CanMoveTo(next BatchedCurbsideAllocationStatus) bool {
	switch b.Status {
	case BatchedCurbsideAllocationStatusPlanned:
		return next == BatchedCurbsideAllocationStatusCompleted
	case BatchedCurbsideAllocationStatusScheduled:
		switch next {
		case BatchedCurbsideAllocationStatusInProgress, BatchedCurbsideAllocationStatusCancelled:
			return true
		}
		return false
	case BatchedCurbsideAllocationStatusInProgress:
		switch next {
		case BatchedCurbsideAllocationStatusCompleted, BatchedCurbsideAllocationStatusCancelled:
			return true
		}
		return false
	case BatchedCurbsideAllocationStatusCompleted:
		return next == BatchedCurbsideAllocationStatusCancelled
	}
	return false
}

func (b *BatchedCurbsideAllocation) MoveTo(next BatchedCurbsideAllocationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched curbside allocation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Revision += 1
	return nil
}

func (b *BatchedCurbsideAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BatchedCurbsideAllocation) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedCurbsideAllocation) AdjustedVolume() float64 {
	return math.Round(float64(b.Revision)*b.Rate*100) / 100
}

func (b *BatchedCurbsideAllocation) Copy() *BatchedCurbsideAllocation {
	return &BatchedCurbsideAllocation{
		Code:       b.Code,
		Name:       b.Name,
		Attributes: b.Attributes,
		Rate:       b.Rate,
		Revision:   b.Revision,
		Status:     b.Status,
	}
}

func (b *BatchedCurbsideAllocation) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedCurbsideAllocation starts a batched curbside allocation in status planned.
func NewBatchedCurbsideAllocation(code string, name string) *BatchedCurbsideAllocation {
	return &BatchedCurbsideAllocation{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		Rate:       0.0,
		Revision:   0,
		Status:     BatchedCurbsideAllocationStatusPlanned,
	}
}

// BatchedCurbsideAllocationRule is a rule a batched curbside allocation must pass. Check returns its
// problems, or none.
type BatchedCurbsideAllocationRule interface {
	Check(item *BatchedCurbsideAllocation) []string
}

type BatchedCurbsideAllocationRevisionRangeRule struct {
	Min int
	Max int
}

var _ BatchedCurbsideAllocationRule = (*BatchedCurbsideAllocationRevisionRangeRule)(nil)

func (b *BatchedCurbsideAllocationRevisionRangeRule) Check(item *BatchedCurbsideAllocation) []string {
	value := item.Revision
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedCurbsideAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ BatchedCurbsideAllocationRule = (*BatchedCurbsideAllocationAllowedCodeRule)(nil)

func (b *BatchedCurbsideAllocationAllowedCodeRule) Check(item *BatchedCurbsideAllocation) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type BatchedCurbsideAllocationRequiredCodeRule struct {
	Message string
}

var _ BatchedCurbsideAllocationRule = (*BatchedCurbsideAllocationRequiredCodeRule)(nil)

func (b *BatchedCurbsideAllocationRequiredCodeRule) Check(item *BatchedCurbsideAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedCurbsideAllocationValidator runs every rule of a batched curbside allocation.
type BatchedCurbsideAllocationValidator struct {
	Rules []BatchedCurbsideAllocationRule
}

func (b *BatchedCurbsideAllocationValidator) Validate(item *BatchedCurbsideAllocation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedCurbsideAllocationValidator) RequireValid(item *BatchedCurbsideAllocation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedCurbsideAllocationValidator) ValidateAll(items []*BatchedCurbsideAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedCurbsideAllocationValidator() *BatchedCurbsideAllocationValidator {
	return &BatchedCurbsideAllocationValidator{
		Rules: []BatchedCurbsideAllocationRule{
			&BatchedCurbsideAllocationRevisionRangeRule{Min: 255, Max: 1000},
			&BatchedCurbsideAllocationAllowedCodeRule{Allowed: []string{"fallback", "regional"}},
			&BatchedCurbsideAllocationRequiredCodeRule{Message: "batched curbside allocation needs a value"},
		},
	}
}

// BatchedCurbsideAllocationStore keeps batched curbside allocations by code.
type BatchedCurbsideAllocationStore interface {
	Find(code string) (*BatchedCurbsideAllocation, bool)
	Save(item *BatchedCurbsideAllocation)
	Remove(code string) bool
	List() []*BatchedCurbsideAllocation
}

// MemoryBatchedCurbsideAllocationStore keeps records in memory, in the order they were first saved.
type MemoryBatchedCurbsideAllocationStore struct {
	Items map[string]*BatchedCurbsideAllocation
	Order []string
}

var _ BatchedCurbsideAllocationStore = (*MemoryBatchedCurbsideAllocationStore)(nil)

func (m *MemoryBatchedCurbsideAllocationStore) Find(code string) (*BatchedCurbsideAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedCurbsideAllocationStore) Save(item *BatchedCurbsideAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedCurbsideAllocationStore) Remove(code string) bool {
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

func (m *MemoryBatchedCurbsideAllocationStore) List() []*BatchedCurbsideAllocation {
	out := []*BatchedCurbsideAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedCurbsideAllocationStore() BatchedCurbsideAllocationStore {
	return &MemoryBatchedCurbsideAllocationStore{
		Items: map[string]*BatchedCurbsideAllocation{},
		Order: []string{},
	}
}

// CachedBatchedCurbsideAllocationStore serves reads from a short-lived cache in front of another store.
type CachedBatchedCurbsideAllocationStore struct {
	Inner  BatchedCurbsideAllocationStore
	Cache  *cache.TTLCache[*BatchedCurbsideAllocation]
	Hits   int
	Misses int
}

var _ BatchedCurbsideAllocationStore = (*CachedBatchedCurbsideAllocationStore)(nil)

func (c *CachedBatchedCurbsideAllocationStore) Find(code string) (*BatchedCurbsideAllocation, bool) {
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

func (c *CachedBatchedCurbsideAllocationStore) Save(item *BatchedCurbsideAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedCurbsideAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedCurbsideAllocationStore) List() []*BatchedCurbsideAllocation {
	return c.Inner.List()
}

func NewCachedBatchedCurbsideAllocationStore(inner BatchedCurbsideAllocationStore, ttl int, clockValue clock.Clock) BatchedCurbsideAllocationStore {
	return &CachedBatchedCurbsideAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedCurbsideAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedCurbsideAllocationQuery selects batched curbside allocations. Empty fields match all.
type BatchedCurbsideAllocationQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (b *BatchedCurbsideAllocationQuery) Matches(item *BatchedCurbsideAllocation) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Rate < b.MinRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedCurbsideAllocationQuery) Apply(items []*BatchedCurbsideAllocation) []*BatchedCurbsideAllocation {
	matched := collections.Filter(items, func(candidate *BatchedCurbsideAllocation) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedCurbsideAllocations(store BatchedCurbsideAllocationStore, query *BatchedCurbsideAllocationQuery) []*BatchedCurbsideAllocation {
	return query.Apply(store.List())
}

// BatchedCurbsideAllocationFactor is one step of the batched curbside allocation calculation.
type BatchedCurbsideAllocationFactor interface {
	Describe() string
	Adjust(item *BatchedCurbsideAllocation, value float64) float64
}

type BatchedCurbsideAllocationRateOffsetAdjuster struct {
	Weight float64
}

var _ BatchedCurbsideAllocationFactor = (*BatchedCurbsideAllocationRateOffsetAdjuster)(nil)

func (b *BatchedCurbsideAllocationRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", b.Weight)
}

func (b *BatchedCurbsideAllocationRateOffsetAdjuster) Adjust(item *BatchedCurbsideAllocation, value float64) float64 {
	return value + item.Rate*b.Weight
}

type FlaggedBatchedCurbsideAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedCurbsideAllocationFactor = (*FlaggedBatchedCurbsideAllocationAdjuster)(nil)

func (f *FlaggedBatchedCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedCurbsideAllocationAdjuster) Adjust(item *BatchedCurbsideAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredBatchedCurbsideAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedCurbsideAllocationFactor = (*TieredBatchedCurbsideAllocationAdjuster)(nil)

func (tbcaa *TieredBatchedCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbcaa.Bounds))
}

func (tbcaa *TieredBatchedCurbsideAllocationAdjuster) Adjust(item *BatchedCurbsideAllocation, value float64) float64 {
	for index := range len(tbcaa.Bounds) {
		if value <= tbcaa.Bounds[index] && index < len(tbcaa.Rates) {
			return value * tbcaa.Rates[index]
		}
	}
	return value
}

// BatchedCurbsideAllocationEngine runs the batched curbside allocation steps in order and keeps a trace of
// each.
type BatchedCurbsideAllocationEngine struct {
	Steps   []BatchedCurbsideAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedCurbsideAllocationEngine) Run(item *BatchedCurbsideAllocation) float64 {
	current := item.AdjustedVolume()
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

func (b *BatchedCurbsideAllocationEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedCurbsideAllocationEngine) EvaluateAll(items []*BatchedCurbsideAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedCurbsideAllocationEngine(flagsValue *flags.Registry) *BatchedCurbsideAllocationEngine {
	return &BatchedCurbsideAllocationEngine{
		Steps: []BatchedCurbsideAllocationFactor{
			&BatchedCurbsideAllocationRateOffsetAdjuster{Weight: 0.24},
			&FlaggedBatchedCurbsideAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-curbside-allocation-pending",
				Percent: 9.0,
			},
			&TieredBatchedCurbsideAllocationAdjuster{
				Bounds: []float64{2345.0, 2349.0, 6517.0, 6562.0},
				Rates:  []float64{0.85, 1.02, 0.83, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 41790.0,
	}
}

// BatchedCurbsideAllocationWorkflow moves batched curbside allocations through their life cycle and keeps a
// journal of what it did.
type BatchedCurbsideAllocationWorkflow struct {
	Store     BatchedCurbsideAllocationStore
	Validator *BatchedCurbsideAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedCurbsideAllocationEngine
}

func (b *BatchedCurbsideAllocationWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedCurbsideAllocationWorkflow) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched curbside allocation %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedCurbsideAllocationStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (b *BatchedCurbsideAllocationWorkflow) Complete(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched curbside allocation %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedCurbsideAllocationStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (b *BatchedCurbsideAllocationWorkflow) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched curbside allocation %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedCurbsideAllocationWorkflow) ReviewStale(cutoff int) int {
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

func NewBatchedCurbsideAllocationWorkflow(store BatchedCurbsideAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedCurbsideAllocationWorkflow {
	return &BatchedCurbsideAllocationWorkflow{
		Store:     store,
		Validator: DefaultBatchedCurbsideAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedCurbsideAllocationEngine(flagsValue),
	}
}

// NormalizeBatchedCurbsideAllocationCode puts a batched curbside allocation code in its canonical BCA- form.
func NormalizeBatchedCurbsideAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BCA-") {
		return clean
	}
	return fmt.Sprintf("BCA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeBatchedCurbsideAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BatchedCurbsideAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
