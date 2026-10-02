// Package milestone holds the batched cohort milestone records of insights's cohort work, and the rules,
// stores, and calculations around them.
package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedCohortMilestoneStatus where a batched cohort milestone is in its life cycle.
type BatchedCohortMilestoneStatus string

const (
	BatchedCohortMilestoneStatusNew     BatchedCohortMilestoneStatus = "new"
	BatchedCohortMilestoneStatusQueued  BatchedCohortMilestoneStatus = "queued"
	BatchedCohortMilestoneStatusRunning BatchedCohortMilestoneStatus = "running"
	BatchedCohortMilestoneStatusDone    BatchedCohortMilestoneStatus = "done"
	BatchedCohortMilestoneStatusFailed  BatchedCohortMilestoneStatus = "failed"
)

// BatchedCohortMilestone is a batched cohort milestone. Its code is unique within a tenant.
type BatchedCohortMilestone struct {
	Code         string
	Title        string
	WindowDays   int
	DiscountRate float64
	Version      int
	ReorderPoint int
	CreatedAt    int
	Ratio        float64
	PromoCode    string
	Status       BatchedCohortMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedCohortMilestone) IsTerminal() bool {
	switch b.Status {
	case BatchedCohortMilestoneStatusFailed:
		return true
	}
	return false
}

func (b *BatchedCohortMilestone) CanMoveTo(next BatchedCohortMilestoneStatus) bool {
	switch b.Status {
	case BatchedCohortMilestoneStatusNew:
		return next == BatchedCohortMilestoneStatusFailed
	case BatchedCohortMilestoneStatusQueued:
		switch next {
		case BatchedCohortMilestoneStatusRunning:
			return true
		}
		return false
	case BatchedCohortMilestoneStatusRunning:
		return next == BatchedCohortMilestoneStatusDone
	case BatchedCohortMilestoneStatusDone:
		switch next {
		case BatchedCohortMilestoneStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedCohortMilestone) MoveTo(next BatchedCohortMilestoneStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched cohort milestone %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	b.Version += 1
	return nil
}

func (b *BatchedCohortMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BatchedCohortMilestone) AdjustedExposure() float64 {
	return math.Round((float64(b.ReorderPoint)+b.DiscountRate)*100) / 100
}

func (b *BatchedCohortMilestone) Copy() *BatchedCohortMilestone {
	return &BatchedCohortMilestone{
		Code:         b.Code,
		Title:        b.Title,
		WindowDays:   b.WindowDays,
		DiscountRate: b.DiscountRate,
		Version:      b.Version,
		ReorderPoint: b.ReorderPoint,
		CreatedAt:    b.CreatedAt,
		Ratio:        b.Ratio,
		PromoCode:    b.PromoCode,
		Status:       b.Status,
	}
}

func (b *BatchedCohortMilestone) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedCohortMilestone starts a batched cohort milestone in status new.
func NewBatchedCohortMilestone(code string, title string) *BatchedCohortMilestone {
	return &BatchedCohortMilestone{
		Code:         code,
		Title:        title,
		WindowDays:   0,
		DiscountRate: 0.0,
		Version:      0,
		ReorderPoint: 0,
		CreatedAt:    0,
		Ratio:        0.0,
		PromoCode:    "",
		Status:       BatchedCohortMilestoneStatusNew,
	}
}

// BatchedCohortMilestoneRule is a rule a batched cohort milestone must pass. Check returns its problems, or
// none.
type BatchedCohortMilestoneRule interface {
	Check(item *BatchedCohortMilestone) []string
}

type BatchedCohortMilestonePromoCodeLengthRule struct {
	MaxLength int
}

var _ BatchedCohortMilestoneRule = (*BatchedCohortMilestonePromoCodeLengthRule)(nil)

func (b *BatchedCohortMilestonePromoCodeLengthRule) Check(item *BatchedCohortMilestone) []string {
	size := len(item.PromoCode)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedCohortMilestoneRequiredCodeRule struct {
	Message string
}

var _ BatchedCohortMilestoneRule = (*BatchedCohortMilestoneRequiredCodeRule)(nil)

func (b *BatchedCohortMilestoneRequiredCodeRule) Check(item *BatchedCohortMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedCohortMilestoneCodePrefixRule struct {
	Prefix string
}

var _ BatchedCohortMilestoneRule = (*BatchedCohortMilestoneCodePrefixRule)(nil)

func (b *BatchedCohortMilestoneCodePrefixRule) Check(item *BatchedCohortMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedCohortMilestoneDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedCohortMilestoneRule = (*BatchedCohortMilestoneDiscountRateRangeRule)(nil)

func (b *BatchedCohortMilestoneDiscountRateRangeRule) Check(item *BatchedCohortMilestone) []string {
	value := item.DiscountRate
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedCohortMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ BatchedCohortMilestoneRule = (*BatchedCohortMilestoneCodeLengthRule)(nil)

func (b *BatchedCohortMilestoneCodeLengthRule) Check(item *BatchedCohortMilestone) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedCohortMilestoneValidator runs every rule of a batched cohort milestone.
type BatchedCohortMilestoneValidator struct {
	Rules []BatchedCohortMilestoneRule
}

func (b *BatchedCohortMilestoneValidator) Validate(item *BatchedCohortMilestone) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedCohortMilestoneValidator) RequireValid(item *BatchedCohortMilestone) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedCohortMilestoneValidator) ValidateAll(items []*BatchedCohortMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedCohortMilestoneValidator() *BatchedCohortMilestoneValidator {
	return &BatchedCohortMilestoneValidator{
		Rules: []BatchedCohortMilestoneRule{
			&BatchedCohortMilestonePromoCodeLengthRule{MaxLength: 1000},
			&BatchedCohortMilestoneRequiredCodeRule{Message: "batched cohort milestone needs this field"},
			&BatchedCohortMilestoneCodePrefixRule{Prefix: "X"},
			&BatchedCohortMilestoneDiscountRateRangeRule{Min: 1.3, Max: 720.8},
			&BatchedCohortMilestoneCodeLengthRule{MaxLength: 64},
		},
	}
}

// BatchedCohortMilestoneStore keeps batched cohort milestones by code.
type BatchedCohortMilestoneStore interface {
	Find(code string) (*BatchedCohortMilestone, bool)
	Save(item *BatchedCohortMilestone)
	Remove(code string) bool
	List() []*BatchedCohortMilestone
}

// MemoryBatchedCohortMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryBatchedCohortMilestoneStore struct {
	Items map[string]*BatchedCohortMilestone
	Order []string
}

var _ BatchedCohortMilestoneStore = (*MemoryBatchedCohortMilestoneStore)(nil)

func (m *MemoryBatchedCohortMilestoneStore) Find(code string) (*BatchedCohortMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedCohortMilestoneStore) Save(item *BatchedCohortMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedCohortMilestoneStore) Remove(code string) bool {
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

func (m *MemoryBatchedCohortMilestoneStore) List() []*BatchedCohortMilestone {
	out := []*BatchedCohortMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedCohortMilestoneStore() BatchedCohortMilestoneStore {
	return &MemoryBatchedCohortMilestoneStore{Items: map[string]*BatchedCohortMilestone{}, Order: []string{}}
}

// CachedBatchedCohortMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedBatchedCohortMilestoneStore struct {
	Inner  BatchedCohortMilestoneStore
	Cache  *cache.TTLCache[*BatchedCohortMilestone]
	Hits   int
	Misses int
}

var _ BatchedCohortMilestoneStore = (*CachedBatchedCohortMilestoneStore)(nil)

func (c *CachedBatchedCohortMilestoneStore) Find(code string) (*BatchedCohortMilestone, bool) {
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

func (c *CachedBatchedCohortMilestoneStore) Save(item *BatchedCohortMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedCohortMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedCohortMilestoneStore) List() []*BatchedCohortMilestone {
	return c.Inner.List()
}

func NewCachedBatchedCohortMilestoneStore(inner BatchedCohortMilestoneStore, ttl int, clockValue clock.Clock) BatchedCohortMilestoneStore {
	return &CachedBatchedCohortMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedCohortMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedCohortMilestoneQuery selects batched cohort milestones. Empty fields match all.
type BatchedCohortMilestoneQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (b *BatchedCohortMilestoneQuery) Matches(item *BatchedCohortMilestone) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.ReorderPoint < b.MinReorderPoint {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedCohortMilestoneQuery) Apply(items []*BatchedCohortMilestone) []*BatchedCohortMilestone {
	matched := collections.Filter(items, func(candidate *BatchedCohortMilestone) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedCohortMilestones(store BatchedCohortMilestoneStore, query *BatchedCohortMilestoneQuery) []*BatchedCohortMilestone {
	return query.Apply(store.List())
}

// BatchedCohortMilestoneFactor is one step of the batched cohort milestone calculation.
type BatchedCohortMilestoneFactor interface {
	Describe() string
	Adjust(item *BatchedCohortMilestone, value float64) float64
}

type RoundingBatchedCohortMilestoneAdjuster struct {
	Step float64
}

var _ BatchedCohortMilestoneFactor = (*RoundingBatchedCohortMilestoneAdjuster)(nil)

func (r *RoundingBatchedCohortMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedCohortMilestoneAdjuster) Adjust(item *BatchedCohortMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentBatchedCohortMilestoneAdjuster struct {
	Percent float64
}

var _ BatchedCohortMilestoneFactor = (*PercentBatchedCohortMilestoneAdjuster)(nil)

func (p *PercentBatchedCohortMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedCohortMilestoneAdjuster) Adjust(item *BatchedCohortMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleBatchedCohortMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ BatchedCohortMilestoneFactor = (*TitleBatchedCohortMilestoneAdjuster)(nil)

func (tbcma *TitleBatchedCohortMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tbcma *TitleBatchedCohortMilestoneAdjuster) Adjust(item *BatchedCohortMilestone, value float64) float64 {
	factor, ok := tbcma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BatchedCohortMilestoneEngine runs the batched cohort milestone steps in order and keeps a trace of each.
type BatchedCohortMilestoneEngine struct {
	Steps   []BatchedCohortMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedCohortMilestoneEngine) Compute(item *BatchedCohortMilestone) float64 {
	current := item.AdjustedExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedCohortMilestoneEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedCohortMilestoneEngine) EvaluateAll(items []*BatchedCohortMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedCohortMilestoneEngine() *BatchedCohortMilestoneEngine {
	return &BatchedCohortMilestoneEngine{
		Steps: []BatchedCohortMilestoneFactor{
			&RoundingBatchedCohortMilestoneAdjuster{Step: 0.05},
			&PercentBatchedCohortMilestoneAdjuster{Percent: 22.7},
			&TitleBatchedCohortMilestoneAdjuster{
				Factors: map[string]float64{"central": 1.22, "retail": 0.75, "north": 0.85},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 36294.1,
	}
}

// BatchedCohortMilestoneDesk moves batched cohort milestones through their life cycle and keeps a journal of
// what it did.
type BatchedCohortMilestoneDesk struct {
	Store     BatchedCohortMilestoneStore
	Validator *BatchedCohortMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedCohortMilestoneEngine
}

func (b *BatchedCohortMilestoneDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedCohortMilestoneDesk) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched cohort milestone %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedCohortMilestoneStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BatchedCohortMilestoneDesk) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched cohort milestone %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedCohortMilestoneStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BatchedCohortMilestoneDesk) Estimate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched cohort milestone %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedCohortMilestoneDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewBatchedCohortMilestoneDesk(store BatchedCohortMilestoneStore, clockValue clock.Clock) *BatchedCohortMilestoneDesk {
	return &BatchedCohortMilestoneDesk{
		Store:     store,
		Validator: DefaultBatchedCohortMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedCohortMilestoneEngine(),
	}
}

// ClassifyBatchedCohortMilestone names the band a batched cohort milestone score falls in.
func ClassifyBatchedCohortMilestone(score float64) string {
	if score < 5.9 {
		return "critical"
	}
	if score < 8.0 {
		return "elevated"
	}
	if score < 65.7 {
		return "watch"
	}
	if score < 66.2 {
		return "low"
	}
	return "minimal"
}

func MergeBatchedCohortMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeBatchedCohortMilestone runs the default retry policy against a probe that succeeds late.
func ProbeBatchedCohortMilestone() int {
	policy := retry.DefaultPolicy("batched-cohort-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
