package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedShrinkSlotStatus where a batched shrink slot is in its life cycle.
type BatchedShrinkSlotStatus string

const (
	BatchedShrinkSlotStatusPlanned    BatchedShrinkSlotStatus = "planned"
	BatchedShrinkSlotStatusScheduled  BatchedShrinkSlotStatus = "scheduled"
	BatchedShrinkSlotStatusInProgress BatchedShrinkSlotStatus = "in_progress"
	BatchedShrinkSlotStatusCompleted  BatchedShrinkSlotStatus = "completed"
	BatchedShrinkSlotStatusCancelled  BatchedShrinkSlotStatus = "cancelled"
)

// BatchedShrinkSlot is a batched shrink slot. Its code is unique within a tenant.
type BatchedShrinkSlot struct {
	Code         string
	Name         string
	Limit        int
	ReorderPoint int
	Attributes   map[string]string
	Reviewer     string
	StartsAt     int
	Sequence     int
	Pinned       bool
	Retries      int
	Status       BatchedShrinkSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedShrinkSlot) IsTerminal() bool {
	switch b.Status {
	case BatchedShrinkSlotStatusCancelled:
		return true
	}
	return false
}

func (b *BatchedShrinkSlot) CanMoveTo(next BatchedShrinkSlotStatus) bool {
	switch b.Status {
	case BatchedShrinkSlotStatusPlanned:
		return next == BatchedShrinkSlotStatusScheduled || next == BatchedShrinkSlotStatusCancelled
	case BatchedShrinkSlotStatusScheduled:
		return next == BatchedShrinkSlotStatusCompleted
	case BatchedShrinkSlotStatusInProgress:
		switch next {
		case BatchedShrinkSlotStatusCancelled:
			return true
		}
		return false
	case BatchedShrinkSlotStatusCompleted:
		return next == BatchedShrinkSlotStatusCancelled
	}
	return false
}

func (b *BatchedShrinkSlot) MoveTo(next BatchedShrinkSlotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched shrink slot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedShrinkSlot) Label() string {
	return fmt.Sprintf("%v %v", "batched shrink slot", b.Code)
}

func (b *BatchedShrinkSlot) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedShrinkSlot) NetLoad() float64 {
	return math.Round((float64(b.Limit)-float64(b.ReorderPoint))*100) / 100
}

func (b *BatchedShrinkSlot) Copy() *BatchedShrinkSlot {
	return &BatchedShrinkSlot{
		Code:         b.Code,
		Name:         b.Name,
		Limit:        b.Limit,
		ReorderPoint: b.ReorderPoint,
		Attributes:   b.Attributes,
		Reviewer:     b.Reviewer,
		StartsAt:     b.StartsAt,
		Sequence:     b.Sequence,
		Pinned:       b.Pinned,
		Retries:      b.Retries,
		Status:       b.Status,
	}
}

func (b *BatchedShrinkSlot) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedShrinkSlot starts a batched shrink slot in status planned.
func NewBatchedShrinkSlot(code string, name string) *BatchedShrinkSlot {
	return &BatchedShrinkSlot{
		Code:         code,
		Name:         name,
		Limit:        0,
		ReorderPoint: 0,
		Attributes:   map[string]string{},
		Reviewer:     "",
		StartsAt:     0,
		Sequence:     0,
		Pinned:       false,
		Retries:      0,
		Status:       BatchedShrinkSlotStatusPlanned,
	}
}

// BatchedShrinkSlotRule is a rule a batched shrink slot must pass. Check returns its problems, or none.
type BatchedShrinkSlotRule interface {
	Check(item *BatchedShrinkSlot) []string
}

type BatchedShrinkSlotReorderPointRangeRule struct {
	Min int
	Max int
}

var _ BatchedShrinkSlotRule = (*BatchedShrinkSlotReorderPointRangeRule)(nil)

func (b *BatchedShrinkSlotReorderPointRangeRule) Check(item *BatchedShrinkSlot) []string {
	value := item.ReorderPoint
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedShrinkSlotLimitRangeRule struct {
	Min int
	Max int
}

var _ BatchedShrinkSlotRule = (*BatchedShrinkSlotLimitRangeRule)(nil)

func (b *BatchedShrinkSlotLimitRangeRule) Check(item *BatchedShrinkSlot) []string {
	value := item.Limit
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedShrinkSlotCodePrefixRule struct {
	Prefix string
}

var _ BatchedShrinkSlotRule = (*BatchedShrinkSlotCodePrefixRule)(nil)

func (b *BatchedShrinkSlotCodePrefixRule) Check(item *BatchedShrinkSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BatchedShrinkSlotSequenceRangeRule struct {
	Min int
	Max int
}

var _ BatchedShrinkSlotRule = (*BatchedShrinkSlotSequenceRangeRule)(nil)

func (b *BatchedShrinkSlotSequenceRangeRule) Check(item *BatchedShrinkSlot) []string {
	value := item.Sequence
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BatchedShrinkSlotValidator runs every rule of a batched shrink slot.
type BatchedShrinkSlotValidator struct {
	Rules []BatchedShrinkSlotRule
}

func (b *BatchedShrinkSlotValidator) Validate(item *BatchedShrinkSlot) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedShrinkSlotValidator) RequireValid(item *BatchedShrinkSlot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedShrinkSlotValidator) ValidateAll(items []*BatchedShrinkSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedShrinkSlotValidator() *BatchedShrinkSlotValidator {
	return &BatchedShrinkSlotValidator{
		Rules: []BatchedShrinkSlotRule{
			&BatchedShrinkSlotReorderPointRangeRule{Min: 80, Max: 80},
			&BatchedShrinkSlotLimitRangeRule{Min: 16, Max: 86400},
			&BatchedShrinkSlotCodePrefixRule{Prefix: "OPS"},
			&BatchedShrinkSlotSequenceRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// BatchedShrinkSlotStore keeps batched shrink slots by code.
type BatchedShrinkSlotStore interface {
	Find(code string) (*BatchedShrinkSlot, bool)
	Save(item *BatchedShrinkSlot)
	Remove(code string) bool
	List() []*BatchedShrinkSlot
}

// MemoryBatchedShrinkSlotStore keeps records in memory, in the order they were first saved.
type MemoryBatchedShrinkSlotStore struct {
	Items map[string]*BatchedShrinkSlot
	Order []string
}

var _ BatchedShrinkSlotStore = (*MemoryBatchedShrinkSlotStore)(nil)

func (m *MemoryBatchedShrinkSlotStore) Find(code string) (*BatchedShrinkSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedShrinkSlotStore) Save(item *BatchedShrinkSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedShrinkSlotStore) Remove(code string) bool {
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

func (m *MemoryBatchedShrinkSlotStore) List() []*BatchedShrinkSlot {
	out := []*BatchedShrinkSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedShrinkSlotStore() BatchedShrinkSlotStore {
	return &MemoryBatchedShrinkSlotStore{Items: map[string]*BatchedShrinkSlot{}, Order: []string{}}
}

// CachedBatchedShrinkSlotStore serves reads from a short-lived cache in front of another store.
type CachedBatchedShrinkSlotStore struct {
	Inner  BatchedShrinkSlotStore
	Cache  *cache.TTLCache[*BatchedShrinkSlot]
	Hits   int
	Misses int
}

var _ BatchedShrinkSlotStore = (*CachedBatchedShrinkSlotStore)(nil)

func (c *CachedBatchedShrinkSlotStore) Find(code string) (*BatchedShrinkSlot, bool) {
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

func (c *CachedBatchedShrinkSlotStore) Save(item *BatchedShrinkSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedShrinkSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedShrinkSlotStore) List() []*BatchedShrinkSlot {
	return c.Inner.List()
}

func NewCachedBatchedShrinkSlotStore(inner BatchedShrinkSlotStore, ttl int, clockValue clock.Clock) BatchedShrinkSlotStore {
	return &CachedBatchedShrinkSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedShrinkSlot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedShrinkSlotQuery selects batched shrink slots. Empty fields match all.
type BatchedShrinkSlotQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (b *BatchedShrinkSlotQuery) Matches(item *BatchedShrinkSlot) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.StartsAt < b.MinStartsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedShrinkSlotQuery) Apply(items []*BatchedShrinkSlot) []*BatchedShrinkSlot {
	matched := collections.Filter(items, func(candidate *BatchedShrinkSlot) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedShrinkSlots(store BatchedShrinkSlotStore, query *BatchedShrinkSlotQuery) []*BatchedShrinkSlot {
	return query.Apply(store.List())
}

// BatchedShrinkSlotView how screens and exports show a batched shrink slot.
type BatchedShrinkSlotView struct {
	Code             string
	Name             string
	Limit            string
	ReorderPointText string
	Reviewer         string
	StartsAtText     string
	Sequence         string
	Pinned           string
	RetriesText      string
	StatusLabel      string
}

func ToBatchedShrinkSlotView(item *BatchedShrinkSlot) *BatchedShrinkSlotView {
	return &BatchedShrinkSlotView{
		Code:             item.Code,
		Name:             item.Name,
		Limit:            strconv.Itoa(item.Limit),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Reviewer:         item.Reviewer,
		StartsAtText:     strconv.Itoa(item.StartsAt),
		Sequence:         strconv.Itoa(item.Sequence),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		RetriesText:      strconv.Itoa(item.Retries),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedShrinkSlotViews(items []*BatchedShrinkSlot) []*BatchedShrinkSlotView {
	views := []*BatchedShrinkSlotView{}
	for _, item := range items {
		views = append(views, ToBatchedShrinkSlotView(item))
	}
	return views
}

func SumBatchedShrinkSlotView(view *BatchedShrinkSlotView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedLimit) + float64(parsedReorderPoint) + float64(parsedStartsAt), nil
}

// BatchedShrinkSlotDesk moves batched shrink slots through their life cycle and keeps a journal of what it
// did.
type BatchedShrinkSlotDesk struct {
	Store     BatchedShrinkSlotStore
	Validator *BatchedShrinkSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedShrinkSlotDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedShrinkSlotDesk) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched shrink slot %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedShrinkSlotStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (b *BatchedShrinkSlotDesk) Complete(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched shrink slot %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedShrinkSlotStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (b *BatchedShrinkSlotDesk) Audit(cutoff int) int {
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

func NewBatchedShrinkSlotDesk(store BatchedShrinkSlotStore, clockValue clock.Clock) *BatchedShrinkSlotDesk {
	return &BatchedShrinkSlotDesk{
		Store:     store,
		Validator: DefaultBatchedShrinkSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeBatchedShrinkSlot runs the default retry policy against a probe that succeeds late.
func ProbeBatchedShrinkSlot() int {
	policy := retry.DefaultPolicy("batched-shrink-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// BatchedShrinkSlotBudgetFit counts how many amounts fit in a budget of 99474.0, in order.
func BatchedShrinkSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99474.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedShrinkSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
