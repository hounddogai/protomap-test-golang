package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedAllocationTierStatus where a batched allocation tier is in its life cycle.
type BatchedAllocationTierStatus string

const (
	BatchedAllocationTierStatusIdle     BatchedAllocationTierStatus = "idle"
	BatchedAllocationTierStatusWarming  BatchedAllocationTierStatus = "warming"
	BatchedAllocationTierStatusReady    BatchedAllocationTierStatus = "ready"
	BatchedAllocationTierStatusDraining BatchedAllocationTierStatus = "draining"
	BatchedAllocationTierStatusStopped  BatchedAllocationTierStatus = "stopped"
)

// BatchedAllocationTier is one batched allocation tier, with what the planners need to act on it.
type BatchedAllocationTier struct {
	Code         string
	Title        string
	Sequence     int
	Unit         string
	Checksum     string
	Attempts     int
	Category     string
	ReorderPoint int
	Active       bool
	Status       BatchedAllocationTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAllocationTier) IsTerminal() bool {
	switch b.Status {
	case BatchedAllocationTierStatusStopped:
		return true
	}
	return false
}

func (b *BatchedAllocationTier) CanMoveTo(next BatchedAllocationTierStatus) bool {
	switch b.Status {
	case BatchedAllocationTierStatusIdle:
		return next == BatchedAllocationTierStatusReady || next == BatchedAllocationTierStatusDraining
	case BatchedAllocationTierStatusWarming:
		switch next {
		case BatchedAllocationTierStatusReady:
			return true
		}
		return false
	case BatchedAllocationTierStatusReady:
		switch next {
		case BatchedAllocationTierStatusDraining:
			return true
		}
		return false
	case BatchedAllocationTierStatusDraining:
		switch next {
		case BatchedAllocationTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedAllocationTier) MoveTo(next BatchedAllocationTierStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched allocation tier %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedAllocationTier) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BatchedAllocationTier) ProjectedValue() float64 {
	return math.Round((float64(b.Sequence)-float64(b.ReorderPoint))*100) / 100
}

func (b *BatchedAllocationTier) Copy() *BatchedAllocationTier {
	return &BatchedAllocationTier{
		Code:         b.Code,
		Title:        b.Title,
		Sequence:     b.Sequence,
		Unit:         b.Unit,
		Checksum:     b.Checksum,
		Attempts:     b.Attempts,
		Category:     b.Category,
		ReorderPoint: b.ReorderPoint,
		Active:       b.Active,
		Status:       b.Status,
	}
}

func (b *BatchedAllocationTier) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBatchedAllocationTier starts a batched allocation tier in status idle.
func NewBatchedAllocationTier(code string, title string) *BatchedAllocationTier {
	return &BatchedAllocationTier{
		Code:         code,
		Title:        title,
		Sequence:     0,
		Unit:         "",
		Checksum:     "",
		Attempts:     0,
		Category:     "",
		ReorderPoint: 0,
		Active:       false,
		Status:       BatchedAllocationTierStatusIdle,
	}
}

// BatchedAllocationTierRule is a rule a batched allocation tier must pass. Check returns its problems, or
// none.
type BatchedAllocationTierRule interface {
	Check(item *BatchedAllocationTier) []string
}

type BatchedAllocationTierChecksumLengthRule struct {
	MaxLength int
}

var _ BatchedAllocationTierRule = (*BatchedAllocationTierChecksumLengthRule)(nil)

func (b *BatchedAllocationTierChecksumLengthRule) Check(item *BatchedAllocationTier) []string {
	size := len(item.Checksum)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedAllocationTierActiveGuardRule struct {
	Limit int
}

var _ BatchedAllocationTierRule = (*BatchedAllocationTierActiveGuardRule)(nil)

func (b *BatchedAllocationTierActiveGuardRule) Check(item *BatchedAllocationTier) []string {
	if item.Active && item.Sequence > b.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while active", item.Sequence, b.Limit)}
	}
	return []string{}
}

type BatchedAllocationTierRequiredTitleRule struct {
	Message string
}

var _ BatchedAllocationTierRule = (*BatchedAllocationTierRequiredTitleRule)(nil)

func (b *BatchedAllocationTierRequiredTitleRule) Check(item *BatchedAllocationTier) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedAllocationTierReorderPointRangeRule struct {
	Min int
	Max int
}

var _ BatchedAllocationTierRule = (*BatchedAllocationTierReorderPointRangeRule)(nil)

func (b *BatchedAllocationTierReorderPointRangeRule) Check(item *BatchedAllocationTier) []string {
	value := item.ReorderPoint
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedAllocationTierRequiredUnitRule struct {
	Message string
}

var _ BatchedAllocationTierRule = (*BatchedAllocationTierRequiredUnitRule)(nil)

func (b *BatchedAllocationTierRequiredUnitRule) Check(item *BatchedAllocationTier) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BatchedAllocationTierValidator runs every rule of a batched allocation tier.
type BatchedAllocationTierValidator struct {
	Rules []BatchedAllocationTierRule
}

func (b *BatchedAllocationTierValidator) Validate(item *BatchedAllocationTier) []string {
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

func (b *BatchedAllocationTierValidator) RequireValid(item *BatchedAllocationTier) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedAllocationTierValidator) ValidateAll(items []*BatchedAllocationTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedAllocationTierValidator() *BatchedAllocationTierValidator {
	return &BatchedAllocationTierValidator{
		Rules: []BatchedAllocationTierRule{
			&BatchedAllocationTierChecksumLengthRule{MaxLength: 120},
			&BatchedAllocationTierActiveGuardRule{Limit: 1000},
			&BatchedAllocationTierRequiredTitleRule{Message: "batched allocation tier needs an entry"},
			&BatchedAllocationTierReorderPointRangeRule{Min: 120, Max: 3600},
			&BatchedAllocationTierRequiredUnitRule{Message: "batched allocation tier needs an entry"},
		},
	}
}

// BatchedAllocationTierStore keeps batched allocation tiers by code.
type BatchedAllocationTierStore interface {
	Find(code string) (*BatchedAllocationTier, bool)
	Save(item *BatchedAllocationTier)
	Remove(code string) bool
	List() []*BatchedAllocationTier
}

// MemoryBatchedAllocationTierStore keeps records in memory, in the order they were first saved.
type MemoryBatchedAllocationTierStore struct {
	Items map[string]*BatchedAllocationTier
	Order []string
}

var _ BatchedAllocationTierStore = (*MemoryBatchedAllocationTierStore)(nil)

func (m *MemoryBatchedAllocationTierStore) Find(code string) (*BatchedAllocationTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedAllocationTierStore) Save(item *BatchedAllocationTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedAllocationTierStore) Remove(code string) bool {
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

func (m *MemoryBatchedAllocationTierStore) List() []*BatchedAllocationTier {
	out := []*BatchedAllocationTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedAllocationTierStore() BatchedAllocationTierStore {
	return &MemoryBatchedAllocationTierStore{Items: map[string]*BatchedAllocationTier{}, Order: []string{}}
}

// CachedBatchedAllocationTierStore serves reads from a short-lived cache in front of another store.
type CachedBatchedAllocationTierStore struct {
	Inner  BatchedAllocationTierStore
	Cache  *cache.TTLCache[*BatchedAllocationTier]
	Hits   int
	Misses int
}

var _ BatchedAllocationTierStore = (*CachedBatchedAllocationTierStore)(nil)

func (c *CachedBatchedAllocationTierStore) Find(code string) (*BatchedAllocationTier, bool) {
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

func (c *CachedBatchedAllocationTierStore) Save(item *BatchedAllocationTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedAllocationTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedAllocationTierStore) List() []*BatchedAllocationTier {
	return c.Inner.List()
}

func NewCachedBatchedAllocationTierStore(inner BatchedAllocationTierStore, ttl int, clockValue clock.Clock) BatchedAllocationTierStore {
	return &CachedBatchedAllocationTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedAllocationTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedAllocationTierQuery selects batched allocation tiers. Empty fields match all.
type BatchedAllocationTierQuery struct {
	Unit        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (b *BatchedAllocationTierQuery) Matches(item *BatchedAllocationTier) bool {
	if b.Unit != "" && text.Normalize(item.Unit) != text.Normalize(b.Unit) {
		return false
	}
	if item.Attempts < b.MinAttempts {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedAllocationTierQuery) Apply(items []*BatchedAllocationTier) []*BatchedAllocationTier {
	matched := collections.Filter(items, func(candidate *BatchedAllocationTier) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedAllocationTiers(store BatchedAllocationTierStore, query *BatchedAllocationTierQuery) []*BatchedAllocationTier {
	return query.Apply(store.List())
}

// BatchedAllocationTierAdjuster is one step of the batched allocation tier calculation.
type BatchedAllocationTierAdjuster interface {
	Describe() string
	Adjust(item *BatchedAllocationTier, value float64) float64
}

type FlaggedBatchedAllocationTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedAllocationTierAdjuster = (*FlaggedBatchedAllocationTierAdjuster)(nil)

func (f *FlaggedBatchedAllocationTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedAllocationTierAdjuster) Adjust(item *BatchedAllocationTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type BatchedAllocationTierSequenceOffsetAdjuster struct {
	Weight float64
}

var _ BatchedAllocationTierAdjuster = (*BatchedAllocationTierSequenceOffsetAdjuster)(nil)

func (b *BatchedAllocationTierSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", b.Weight)
}

func (b *BatchedAllocationTierSequenceOffsetAdjuster) Adjust(item *BatchedAllocationTier, value float64) float64 {
	return value + float64(item.Sequence)*b.Weight
}

type MinimumBatchedAllocationTierAdjuster struct {
	Minimum float64
}

var _ BatchedAllocationTierAdjuster = (*MinimumBatchedAllocationTierAdjuster)(nil)

func (m *MinimumBatchedAllocationTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedAllocationTierAdjuster) Adjust(item *BatchedAllocationTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapBatchedAllocationTierAdjuster struct {
	Cap float64
}

var _ BatchedAllocationTierAdjuster = (*CapBatchedAllocationTierAdjuster)(nil)

func (c *CapBatchedAllocationTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedAllocationTierAdjuster) Adjust(item *BatchedAllocationTier, value float64) float64 {
	return min(value, c.Cap)
}

// BatchedAllocationTierEngine runs the batched allocation tier steps in order and keeps a trace of each.
type BatchedAllocationTierEngine struct {
	Steps   []BatchedAllocationTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedAllocationTierEngine) Compute(item *BatchedAllocationTier) float64 {
	current := item.ProjectedValue()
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

func (b *BatchedAllocationTierEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedAllocationTierEngine) EvaluateAll(items []*BatchedAllocationTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedAllocationTierEngine(flagsValue *flags.Registry) *BatchedAllocationTierEngine {
	return &BatchedAllocationTierEngine{
		Steps: []BatchedAllocationTierAdjuster{
			&FlaggedBatchedAllocationTierAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-allocation-tier-fallback",
				Percent: 5.5,
			},
			&BatchedAllocationTierSequenceOffsetAdjuster{Weight: 1.92},
			&MinimumBatchedAllocationTierAdjuster{Minimum: 38.1},
			&CapBatchedAllocationTierAdjuster{Cap: 40488.0},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 49875.7,
	}
}

// BatchedAllocationTierView how screens and exports show a batched allocation tier.
type BatchedAllocationTierView struct {
	Code         string
	Title        string
	SequenceText string
	UnitText     string
	Checksum     string
	Attempts     string
	Category     string
	ReorderPoint string
	Active       string
	StatusLabel  string
}

func ToBatchedAllocationTierView(item *BatchedAllocationTier) *BatchedAllocationTierView {
	return &BatchedAllocationTierView{
		Code:         item.Code,
		Title:        item.Title,
		SequenceText: strconv.Itoa(item.Sequence),
		UnitText:     item.Unit,
		Checksum:     text.Truncate(item.Checksum, 120),
		Attempts:     strconv.Itoa(item.Attempts),
		Category:     item.Category,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Active:       fmt.Sprintf("%v", item.Active),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedAllocationTierViews(items []*BatchedAllocationTier) []*BatchedAllocationTierView {
	views := []*BatchedAllocationTierView{}
	for _, item := range items {
		views = append(views, ToBatchedAllocationTierView(item))
	}
	return views
}

func SumBatchedAllocationTierView(view *BatchedAllocationTierView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedSequence) + float64(parsedAttempts) + float64(parsedReorderPoint), nil
}

// BatchedAllocationTierManager moves batched allocation tiers through their life cycle and keeps a journal of
// what it did.
type BatchedAllocationTierManager struct {
	Store     BatchedAllocationTierStore
	Validator *BatchedAllocationTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedAllocationTierEngine
}

func (b *BatchedAllocationTierManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedAllocationTierManager) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched allocation tier %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedAllocationTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (b *BatchedAllocationTierManager) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched allocation tier %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedAllocationTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (b *BatchedAllocationTierManager) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched allocation tier %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedAllocationTierManager) Audit(cutoff int) int {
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

func NewBatchedAllocationTierManager(store BatchedAllocationTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedAllocationTierManager {
	return &BatchedAllocationTierManager{
		Store:     store,
		Validator: DefaultBatchedAllocationTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedAllocationTierEngine(flagsValue),
	}
}

func MergeBatchedAllocationTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// BatchedAllocationTierBudgetFit counts how many amounts fit in a budget of 26679.0, in order.
func BatchedAllocationTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26679.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
