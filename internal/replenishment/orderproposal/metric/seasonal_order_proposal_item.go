package metric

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

// SeasonalOrderProposalItemStatus where a seasonal order proposal item is in its life cycle.
type SeasonalOrderProposalItemStatus string

const (
	SeasonalOrderProposalItemStatusPlanned    SeasonalOrderProposalItemStatus = "planned"
	SeasonalOrderProposalItemStatusScheduled  SeasonalOrderProposalItemStatus = "scheduled"
	SeasonalOrderProposalItemStatusInProgress SeasonalOrderProposalItemStatus = "in_progress"
	SeasonalOrderProposalItemStatusCompleted  SeasonalOrderProposalItemStatus = "completed"
	SeasonalOrderProposalItemStatusCancelled  SeasonalOrderProposalItemStatus = "cancelled"
)

// SeasonalOrderProposalItem is a seasonal order proposal item. Its code is unique within a tenant.
type SeasonalOrderProposalItem struct {
	Code     string
	Title    string
	Rate     float64
	Ceiling  float64
	Limit    int
	Discount float64
	Status   SeasonalOrderProposalItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalOrderProposalItem) IsTerminal() bool {
	switch s.Status {
	case SeasonalOrderProposalItemStatusCancelled:
		return true
	}
	return false
}

func (s *SeasonalOrderProposalItem) CanMoveTo(next SeasonalOrderProposalItemStatus) bool {
	switch s.Status {
	case SeasonalOrderProposalItemStatusPlanned:
		switch next {
		case SeasonalOrderProposalItemStatusScheduled:
			return true
		}
		return false
	case SeasonalOrderProposalItemStatusScheduled:
		return next == SeasonalOrderProposalItemStatusInProgress || next == SeasonalOrderProposalItemStatusCompleted
	case SeasonalOrderProposalItemStatusInProgress:
		return next == SeasonalOrderProposalItemStatusCompleted || next == SeasonalOrderProposalItemStatusCancelled
	case SeasonalOrderProposalItemStatusCompleted:
		return next == SeasonalOrderProposalItemStatusCancelled
	}
	return false
}

func (s *SeasonalOrderProposalItem) MoveTo(next SeasonalOrderProposalItemStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal order proposal item %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalOrderProposalItem) Label() string {
	return fmt.Sprintf("%v %v", "seasonal order proposal item", s.Code)
}

func (s *SeasonalOrderProposalItem) WeightedValue() float64 {
	return math.Round(s.Ceiling*s.Discount*100) / 100
}

func (s *SeasonalOrderProposalItem) Copy() *SeasonalOrderProposalItem {
	return &SeasonalOrderProposalItem{
		Code:     s.Code,
		Title:    s.Title,
		Rate:     s.Rate,
		Ceiling:  s.Ceiling,
		Limit:    s.Limit,
		Discount: s.Discount,
		Status:   s.Status,
	}
}

func (s *SeasonalOrderProposalItem) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSeasonalOrderProposalItem starts a seasonal order proposal item in status planned.
func NewSeasonalOrderProposalItem(code string, title string) *SeasonalOrderProposalItem {
	return &SeasonalOrderProposalItem{
		Code:     code,
		Title:    title,
		Rate:     0.0,
		Ceiling:  0.0,
		Limit:    0,
		Discount: 0.0,
		Status:   SeasonalOrderProposalItemStatusPlanned,
	}
}

// SeasonalOrderProposalItemRule is a rule a seasonal order proposal item must pass. Check returns its
// problems, or none.
type SeasonalOrderProposalItemRule interface {
	Check(item *SeasonalOrderProposalItem) []string
}

type SeasonalOrderProposalItemRequiredTitleRule struct {
	Message string
}

var _ SeasonalOrderProposalItemRule = (*SeasonalOrderProposalItemRequiredTitleRule)(nil)

func (s *SeasonalOrderProposalItemRequiredTitleRule) Check(item *SeasonalOrderProposalItem) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalOrderProposalItemCodePrefixRule struct {
	Prefix string
}

var _ SeasonalOrderProposalItemRule = (*SeasonalOrderProposalItemCodePrefixRule)(nil)

func (s *SeasonalOrderProposalItemCodePrefixRule) Check(item *SeasonalOrderProposalItem) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalOrderProposalItemLimitRangeRule struct {
	Min int
	Max int
}

var _ SeasonalOrderProposalItemRule = (*SeasonalOrderProposalItemLimitRangeRule)(nil)

func (s *SeasonalOrderProposalItemLimitRangeRule) Check(item *SeasonalOrderProposalItem) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalOrderProposalItemDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalOrderProposalItemRule = (*SeasonalOrderProposalItemDiscountRangeRule)(nil)

func (s *SeasonalOrderProposalItemDiscountRangeRule) Check(item *SeasonalOrderProposalItem) []string {
	value := item.Discount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalOrderProposalItemCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalOrderProposalItemRule = (*SeasonalOrderProposalItemCodeLengthRule)(nil)

func (s *SeasonalOrderProposalItemCodeLengthRule) Check(item *SeasonalOrderProposalItem) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalOrderProposalItemValidator runs every rule of a seasonal order proposal item.
type SeasonalOrderProposalItemValidator struct {
	Rules []SeasonalOrderProposalItemRule
}

func (s *SeasonalOrderProposalItemValidator) Validate(item *SeasonalOrderProposalItem) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SeasonalOrderProposalItemValidator) RequireValid(item *SeasonalOrderProposalItem) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalOrderProposalItemValidator) ValidateAll(items []*SeasonalOrderProposalItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalOrderProposalItemValidator() *SeasonalOrderProposalItemValidator {
	return &SeasonalOrderProposalItemValidator{
		Rules: []SeasonalOrderProposalItemRule{
			&SeasonalOrderProposalItemRequiredTitleRule{
				Message: "seasonal order proposal item needs this field",
			},
			&SeasonalOrderProposalItemCodePrefixRule{Prefix: "X"},
			&SeasonalOrderProposalItemLimitRangeRule{Min: 80, Max: 120},
			&SeasonalOrderProposalItemDiscountRangeRule{Min: 5.8, Max: 4776.8},
			&SeasonalOrderProposalItemCodeLengthRule{MaxLength: 86400},
		},
	}
}

// SeasonalOrderProposalItemStore keeps seasonal order proposal items by code.
type SeasonalOrderProposalItemStore interface {
	Find(code string) (*SeasonalOrderProposalItem, bool)
	Save(item *SeasonalOrderProposalItem)
	Remove(code string) bool
	List() []*SeasonalOrderProposalItem
}

// MemorySeasonalOrderProposalItemStore keeps records in memory, in the order they were first saved.
type MemorySeasonalOrderProposalItemStore struct {
	Items map[string]*SeasonalOrderProposalItem
	Order []string
}

var _ SeasonalOrderProposalItemStore = (*MemorySeasonalOrderProposalItemStore)(nil)

func (m *MemorySeasonalOrderProposalItemStore) Find(code string) (*SeasonalOrderProposalItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalOrderProposalItemStore) Save(item *SeasonalOrderProposalItem) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalOrderProposalItemStore) Remove(code string) bool {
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

func (m *MemorySeasonalOrderProposalItemStore) List() []*SeasonalOrderProposalItem {
	out := []*SeasonalOrderProposalItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalOrderProposalItemStore() SeasonalOrderProposalItemStore {
	return &MemorySeasonalOrderProposalItemStore{
		Items: map[string]*SeasonalOrderProposalItem{},
		Order: []string{},
	}
}

// CachedSeasonalOrderProposalItemStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalOrderProposalItemStore struct {
	Inner  SeasonalOrderProposalItemStore
	Cache  *cache.TTLCache[*SeasonalOrderProposalItem]
	Hits   int
	Misses int
}

var _ SeasonalOrderProposalItemStore = (*CachedSeasonalOrderProposalItemStore)(nil)

func (c *CachedSeasonalOrderProposalItemStore) Find(code string) (*SeasonalOrderProposalItem, bool) {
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

func (c *CachedSeasonalOrderProposalItemStore) Save(item *SeasonalOrderProposalItem) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalOrderProposalItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalOrderProposalItemStore) List() []*SeasonalOrderProposalItem {
	return c.Inner.List()
}

func NewCachedSeasonalOrderProposalItemStore(inner SeasonalOrderProposalItemStore, ttl int, clockValue clock.Clock) SeasonalOrderProposalItemStore {
	return &CachedSeasonalOrderProposalItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalOrderProposalItem](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalOrderProposalItemQuery selects seasonal order proposal items. Empty fields match all.
type SeasonalOrderProposalItemQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SeasonalOrderProposalItemQuery) Matches(item *SeasonalOrderProposalItem) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalOrderProposalItemQuery) Apply(items []*SeasonalOrderProposalItem) []*SeasonalOrderProposalItem {
	matched := collections.Filter(items, func(candidate *SeasonalOrderProposalItem) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalOrderProposalItems(store SeasonalOrderProposalItemStore, query *SeasonalOrderProposalItemQuery) []*SeasonalOrderProposalItem {
	return query.Apply(store.List())
}

// SeasonalOrderProposalItemFactor is one step of the seasonal order proposal item calculation.
type SeasonalOrderProposalItemFactor interface {
	Describe() string
	Adjust(item *SeasonalOrderProposalItem, value float64) float64
}

type FlaggedSeasonalOrderProposalItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalOrderProposalItemFactor = (*FlaggedSeasonalOrderProposalItemAdjuster)(nil)

func (f *FlaggedSeasonalOrderProposalItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalOrderProposalItemAdjuster) Adjust(item *SeasonalOrderProposalItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredSeasonalOrderProposalItemAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalOrderProposalItemFactor = (*TieredSeasonalOrderProposalItemAdjuster)(nil)

func (tsopia *TieredSeasonalOrderProposalItemAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsopia.Bounds))
}

func (tsopia *TieredSeasonalOrderProposalItemAdjuster) Adjust(item *SeasonalOrderProposalItem, value float64) float64 {
	for index := range len(tsopia.Bounds) {
		if value <= tsopia.Bounds[index] && index < len(tsopia.Rates) {
			return value * tsopia.Rates[index]
		}
	}
	return value
}

type SeasonalOrderProposalItemCeilingOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalOrderProposalItemFactor = (*SeasonalOrderProposalItemCeilingOffsetAdjuster)(nil)

func (s *SeasonalOrderProposalItemCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", s.Weight)
}

func (s *SeasonalOrderProposalItemCeilingOffsetAdjuster) Adjust(item *SeasonalOrderProposalItem, value float64) float64 {
	return value + item.Ceiling*s.Weight
}

type MinimumSeasonalOrderProposalItemAdjuster struct {
	Minimum float64
}

var _ SeasonalOrderProposalItemFactor = (*MinimumSeasonalOrderProposalItemAdjuster)(nil)

func (m *MinimumSeasonalOrderProposalItemAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalOrderProposalItemAdjuster) Adjust(item *SeasonalOrderProposalItem, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SeasonalOrderProposalItemEngine runs the seasonal order proposal item steps in order and keeps a trace of
// each.
type SeasonalOrderProposalItemEngine struct {
	Steps   []SeasonalOrderProposalItemFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalOrderProposalItemEngine) Evaluate(item *SeasonalOrderProposalItem) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalOrderProposalItemEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalOrderProposalItemEngine) EvaluateAll(items []*SeasonalOrderProposalItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalOrderProposalItemEngine(flagsValue *flags.Registry) *SeasonalOrderProposalItemEngine {
	return &SeasonalOrderProposalItemEngine{
		Steps: []SeasonalOrderProposalItemFactor{
			&FlaggedSeasonalOrderProposalItemAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-order-proposal-item-adaptive",
				Percent: 1.3,
			},
			&TieredSeasonalOrderProposalItemAdjuster{
				Bounds: []float64{4852.0, 6048.0},
				Rates:  []float64{1.01, 1.12},
			},
			&SeasonalOrderProposalItemCeilingOffsetAdjuster{Weight: 0.57},
			&MinimumSeasonalOrderProposalItemAdjuster{Minimum: 24.3},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 77716.2,
	}
}

// SeasonalOrderProposalItemWorkflow moves seasonal order proposal items through their life cycle and keeps a
// journal of what it did.
type SeasonalOrderProposalItemWorkflow struct {
	Store     SeasonalOrderProposalItemStore
	Validator *SeasonalOrderProposalItemValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalOrderProposalItemEngine
}

func (s *SeasonalOrderProposalItemWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalOrderProposalItemWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal order proposal item %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalOrderProposalItemStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SeasonalOrderProposalItemWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal order proposal item %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalOrderProposalItemStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SeasonalOrderProposalItemWorkflow) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal order proposal item %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalOrderProposalItemWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSeasonalOrderProposalItemWorkflow(store SeasonalOrderProposalItemStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalOrderProposalItemWorkflow {
	return &SeasonalOrderProposalItemWorkflow{
		Store:     store,
		Validator: DefaultSeasonalOrderProposalItemValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalOrderProposalItemEngine(flagsValue),
	}
}

// ClassifySeasonalOrderProposalItem names the band a seasonal order proposal item score falls in.
func ClassifySeasonalOrderProposalItem(score float64) string {
	if score < 52.3 {
		return "watch"
	}
	if score < 55.6 {
		return "ok"
	}
	if score < 72.0 {
		return "minimal"
	}
	if score < 77.1 {
		return "medium"
	}
	return "elevated"
}

func SeasonalOrderProposalItemWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalOrderProposalItemBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
