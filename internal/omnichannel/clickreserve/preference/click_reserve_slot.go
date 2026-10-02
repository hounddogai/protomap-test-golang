package preference

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveSlotStatus where a click reserve slot is in its life cycle.
type ClickReserveSlotStatus string

const (
	ClickReserveSlotStatusPlanned    ClickReserveSlotStatus = "planned"
	ClickReserveSlotStatusScheduled  ClickReserveSlotStatus = "scheduled"
	ClickReserveSlotStatusInProgress ClickReserveSlotStatus = "in_progress"
	ClickReserveSlotStatusCompleted  ClickReserveSlotStatus = "completed"
	ClickReserveSlotStatusCancelled  ClickReserveSlotStatus = "cancelled"
)

// ClickReserveSlot is a click reserve slot. Its code is unique within a tenant.
type ClickReserveSlot struct {
	Code     string
	Name     string
	Currency string
	StoreID  string
	SKU      string
	Score    float64
	Status   ClickReserveSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveSlot) IsTerminal() bool {
	switch c.Status {
	case ClickReserveSlotStatusCancelled:
		return true
	}
	return false
}

func (c *ClickReserveSlot) CanMoveTo(next ClickReserveSlotStatus) bool {
	switch c.Status {
	case ClickReserveSlotStatusPlanned:
		switch next {
		case ClickReserveSlotStatusInProgress:
			return true
		}
		return false
	case ClickReserveSlotStatusScheduled:
		return next == ClickReserveSlotStatusCancelled
	case ClickReserveSlotStatusInProgress:
		switch next {
		case ClickReserveSlotStatusCompleted, ClickReserveSlotStatusCancelled:
			return true
		}
		return false
	case ClickReserveSlotStatusCompleted:
		return next == ClickReserveSlotStatusCancelled
	}
	return false
}

func (c *ClickReserveSlot) MoveTo(next ClickReserveSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveSlot) Label() string {
	return fmt.Sprintf("%v %v", "click reserve slot", c.Code)
}

func (c *ClickReserveSlot) MeasuredValue() float64 {
	return c.Score
}

func (c *ClickReserveSlot) Copy() *ClickReserveSlot {
	return &ClickReserveSlot{
		Code:     c.Code,
		Name:     c.Name,
		Currency: c.Currency,
		StoreID:  c.StoreID,
		SKU:      c.SKU,
		Score:    c.Score,
		Status:   c.Status,
	}
}

func (c *ClickReserveSlot) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveSlot starts a click reserve slot in status planned.
func NewClickReserveSlot(code string, name string) *ClickReserveSlot {
	return &ClickReserveSlot{
		Code:     code,
		Name:     name,
		Currency: "",
		StoreID:  "",
		SKU:      "",
		Score:    0.0,
		Status:   ClickReserveSlotStatusPlanned,
	}
}

// ClickReserveSlotRule is a rule a click reserve slot must pass. Check returns its problems, or none.
type ClickReserveSlotRule interface {
	Check(item *ClickReserveSlot) []string
}

type ClickReserveSlotRequiredCurrencyRule struct {
	Message string
}

var _ ClickReserveSlotRule = (*ClickReserveSlotRequiredCurrencyRule)(nil)

func (c *ClickReserveSlotRequiredCurrencyRule) Check(item *ClickReserveSlot) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveSlotAllowedNameRule struct {
	Allowed []string
}

var _ ClickReserveSlotRule = (*ClickReserveSlotAllowedNameRule)(nil)

func (c *ClickReserveSlotAllowedNameRule) Check(item *ClickReserveSlot) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type ClickReserveSlotRequiredCodeRule struct {
	Message string
}

var _ ClickReserveSlotRule = (*ClickReserveSlotRequiredCodeRule)(nil)

func (c *ClickReserveSlotRequiredCodeRule) Check(item *ClickReserveSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveSlotCurrencyLengthRule struct {
	MaxLength int
}

var _ ClickReserveSlotRule = (*ClickReserveSlotCurrencyLengthRule)(nil)

func (c *ClickReserveSlotCurrencyLengthRule) Check(item *ClickReserveSlot) []string {
	size := len(item.Currency)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveSlotRequiredNameRule struct {
	Message string
}

var _ ClickReserveSlotRule = (*ClickReserveSlotRequiredNameRule)(nil)

func (c *ClickReserveSlotRequiredNameRule) Check(item *ClickReserveSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveSlotScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveSlotRule = (*ClickReserveSlotScoreRangeRule)(nil)

func (c *ClickReserveSlotScoreRangeRule) Check(item *ClickReserveSlot) []string {
	value := item.Score
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, c.Max))
	}
	return problems
}

// ClickReserveSlotValidator runs every rule of a click reserve slot.
type ClickReserveSlotValidator struct {
	Rules []ClickReserveSlotRule
}

func (c *ClickReserveSlotValidator) Validate(item *ClickReserveSlot) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveSlotValidator) RequireValid(item *ClickReserveSlot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveSlotValidator) ValidateAll(items []*ClickReserveSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveSlotValidator() *ClickReserveSlotValidator {
	return &ClickReserveSlotValidator{
		Rules: []ClickReserveSlotRule{
			&ClickReserveSlotRequiredCurrencyRule{Message: "click reserve slot needs this field"},
			&ClickReserveSlotAllowedNameRule{Allowed: []string{"capped", "global"}},
			&ClickReserveSlotRequiredCodeRule{Message: "click reserve slot needs a value"},
			&ClickReserveSlotCurrencyLengthRule{MaxLength: 16},
			&ClickReserveSlotRequiredNameRule{Message: "click reserve slot needs this field"},
			&ClickReserveSlotScoreRangeRule{Min: 3.1, Max: 4176.9},
		},
	}
}

// ClickReserveSlotStore keeps click reserve slots by code.
type ClickReserveSlotStore interface {
	Find(code string) (*ClickReserveSlot, bool)
	Save(item *ClickReserveSlot)
	Remove(code string) bool
	List() []*ClickReserveSlot
}

// MemoryClickReserveSlotStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveSlotStore struct {
	Items map[string]*ClickReserveSlot
	Order []string
}

var _ ClickReserveSlotStore = (*MemoryClickReserveSlotStore)(nil)

func (m *MemoryClickReserveSlotStore) Find(code string) (*ClickReserveSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveSlotStore) Save(item *ClickReserveSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveSlotStore) Remove(code string) bool {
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

func (m *MemoryClickReserveSlotStore) List() []*ClickReserveSlot {
	out := []*ClickReserveSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveSlotStore() ClickReserveSlotStore {
	return &MemoryClickReserveSlotStore{Items: map[string]*ClickReserveSlot{}, Order: []string{}}
}

// CachedClickReserveSlotStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveSlotStore struct {
	Inner  ClickReserveSlotStore
	Cache  *cache.TTLCache[*ClickReserveSlot]
	Hits   int
	Misses int
}

var _ ClickReserveSlotStore = (*CachedClickReserveSlotStore)(nil)

func (c *CachedClickReserveSlotStore) Find(code string) (*ClickReserveSlot, bool) {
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

func (c *CachedClickReserveSlotStore) Save(item *ClickReserveSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveSlotStore) List() []*ClickReserveSlot {
	return c.Inner.List()
}

func NewCachedClickReserveSlotStore(inner ClickReserveSlotStore, ttl int, clockValue clock.Clock) ClickReserveSlotStore {
	return &CachedClickReserveSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveSlotQuery selects click reserve slots. Empty fields match all.
type ClickReserveSlotQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ClickReserveSlotQuery) Matches(item *ClickReserveSlot) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveSlotQuery) Apply(items []*ClickReserveSlot) []*ClickReserveSlot {
	matched := collections.Filter(items, func(candidate *ClickReserveSlot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveSlots(store ClickReserveSlotStore, query *ClickReserveSlotQuery) []*ClickReserveSlot {
	return query.Apply(store.List())
}

// ClickReserveSlotModifier is one step of the click reserve slot calculation.
type ClickReserveSlotModifier interface {
	Describe() string
	Adjust(item *ClickReserveSlot, value float64) float64
}

type FlaggedClickReserveSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveSlotModifier = (*FlaggedClickReserveSlotAdjuster)(nil)

func (f *FlaggedClickReserveSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveSlotAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredClickReserveSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveSlotModifier = (*TieredClickReserveSlotAdjuster)(nil)

func (tcrsa *TieredClickReserveSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrsa.Bounds))
}

func (tcrsa *TieredClickReserveSlotAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	for index := range len(tcrsa.Bounds) {
		if value <= tcrsa.Bounds[index] && index < len(tcrsa.Rates) {
			return value * tcrsa.Rates[index]
		}
	}
	return value
}

type PercentClickReserveSlotAdjuster struct {
	Percent float64
}

var _ ClickReserveSlotModifier = (*PercentClickReserveSlotAdjuster)(nil)

func (p *PercentClickReserveSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveSlotAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClickReserveSlotAdjuster struct {
	Minimum float64
}

var _ ClickReserveSlotModifier = (*MinimumClickReserveSlotAdjuster)(nil)

func (m *MinimumClickReserveSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveSlotAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ClickReserveSlotScoreOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveSlotModifier = (*ClickReserveSlotScoreOffsetAdjuster)(nil)

func (c *ClickReserveSlotScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", c.Weight)
}

func (c *ClickReserveSlotScoreOffsetAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	return value + item.Score*c.Weight
}

type CapClickReserveSlotAdjuster struct {
	Cap float64
}

var _ ClickReserveSlotModifier = (*CapClickReserveSlotAdjuster)(nil)

func (c *CapClickReserveSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveSlotAdjuster) Adjust(item *ClickReserveSlot, value float64) float64 {
	return min(value, c.Cap)
}

// ClickReserveSlotEngine runs the click reserve slot steps in order and keeps a trace of each.
type ClickReserveSlotEngine struct {
	Steps   []ClickReserveSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveSlotEngine) Compute(item *ClickReserveSlot) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClickReserveSlotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveSlotEngine) EvaluateAll(items []*ClickReserveSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveSlotEngine(flagsValue *flags.Registry) *ClickReserveSlotEngine {
	return &ClickReserveSlotEngine{
		Steps: []ClickReserveSlotModifier{
			&FlaggedClickReserveSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-slot-regional",
				Percent: 7.5,
			},
			&TieredClickReserveSlotAdjuster{
				Bounds: []float64{178.0, 4722.0, 4959.0, 7043.0},
				Rates:  []float64{0.95, 1.03, 0.88, 0.97},
			},
			&PercentClickReserveSlotAdjuster{Percent: -8.6},
			&MinimumClickReserveSlotAdjuster{Minimum: 29.6},
			&ClickReserveSlotScoreOffsetAdjuster{Weight: 0.41},
			&CapClickReserveSlotAdjuster{Cap: 27099.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 46538.5,
	}
}

// ClickReserveSlotReport totals of click reserve slots by name.
type ClickReserveSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveSlotReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReserveSlotReport(title string, items []*ClickReserveSlot, clockValue clock.Clock) *ClickReserveSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ClickReserveSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClickReserveSlotCoordinator moves click reserve slots through their life cycle and keeps a journal of what
// it did.
type ClickReserveSlotCoordinator struct {
	Store     ClickReserveSlotStore
	Validator *ClickReserveSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveSlotEngine
}

func (c *ClickReserveSlotCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveSlotCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve slot %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveSlotStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ClickReserveSlotCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve slot %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveSlotStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ClickReserveSlotCoordinator) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve slot %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveSlotCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClickReserveSlotCoordinator(store ClickReserveSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClickReserveSlotCoordinator {
	return &ClickReserveSlotCoordinator{
		Store:     store,
		Validator: DefaultClickReserveSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveSlotEngine(flagsValue),
	}
}

func ClickReserveSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeClickReserveSlot runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveSlot() int {
	policy := retry.DefaultPolicy("click-reserve-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
