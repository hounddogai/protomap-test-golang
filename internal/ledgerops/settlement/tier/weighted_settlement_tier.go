// Package tier holds the weighted settlement tier records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedSettlementTierStatus where a weighted settlement tier is in its life cycle.
type WeightedSettlementTierStatus string

const (
	WeightedSettlementTierStatusNew     WeightedSettlementTierStatus = "new"
	WeightedSettlementTierStatusQueued  WeightedSettlementTierStatus = "queued"
	WeightedSettlementTierStatusRunning WeightedSettlementTierStatus = "running"
	WeightedSettlementTierStatusDone    WeightedSettlementTierStatus = "done"
	WeightedSettlementTierStatusFailed  WeightedSettlementTierStatus = "failed"
)

// WeightedSettlementTier is one weighted settlement tier, with what the planners need to act on it.
type WeightedSettlementTier struct {
	Code       string
	Title      string
	Minimum    float64
	Revision   int
	FloorValue float64
	Channel    string
	TaxCode    string
	Limit      int
	Visible    bool
	Summary    string
	ListPrice  float64
	Status     WeightedSettlementTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedSettlementTier) IsTerminal() bool {
	switch w.Status {
	case WeightedSettlementTierStatusFailed:
		return true
	}
	return false
}

func (w *WeightedSettlementTier) CanMoveTo(next WeightedSettlementTierStatus) bool {
	switch w.Status {
	case WeightedSettlementTierStatusNew:
		return next == WeightedSettlementTierStatusDone
	case WeightedSettlementTierStatusQueued:
		return next == WeightedSettlementTierStatusRunning || next == WeightedSettlementTierStatusDone
	case WeightedSettlementTierStatusRunning:
		switch next {
		case WeightedSettlementTierStatusFailed:
			return true
		}
		return false
	case WeightedSettlementTierStatusDone:
		switch next {
		case WeightedSettlementTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedSettlementTier) MoveTo(next WeightedSettlementTierStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted settlement tier %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Revision += 1
	return nil
}

func (w *WeightedSettlementTier) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Title)
}

func (w *WeightedSettlementTier) EffectiveVolume() float64 {
	return math.Round(w.Minimum*float64(w.Revision)*100) / 100
}

func (w *WeightedSettlementTier) Copy() *WeightedSettlementTier {
	return &WeightedSettlementTier{
		Code:       w.Code,
		Title:      w.Title,
		Minimum:    w.Minimum,
		Revision:   w.Revision,
		FloorValue: w.FloorValue,
		Channel:    w.Channel,
		TaxCode:    w.TaxCode,
		Limit:      w.Limit,
		Visible:    w.Visible,
		Summary:    w.Summary,
		ListPrice:  w.ListPrice,
		Status:     w.Status,
	}
}

func (w *WeightedSettlementTier) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWeightedSettlementTier starts a weighted settlement tier in status new.
func NewWeightedSettlementTier(code string, title string) *WeightedSettlementTier {
	return &WeightedSettlementTier{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		Revision:   0,
		FloorValue: 0.0,
		Channel:    "",
		TaxCode:    "",
		Limit:      0,
		Visible:    false,
		Summary:    "",
		ListPrice:  0.0,
		Status:     WeightedSettlementTierStatusNew,
	}
}

// WeightedSettlementTierRule is a rule a weighted settlement tier must pass. Check returns its problems, or
// none.
type WeightedSettlementTierRule interface {
	Check(item *WeightedSettlementTier) []string
}

type WeightedSettlementTierLimitRangeRule struct {
	Min int
	Max int
}

var _ WeightedSettlementTierRule = (*WeightedSettlementTierLimitRangeRule)(nil)

func (w *WeightedSettlementTierLimitRangeRule) Check(item *WeightedSettlementTier) []string {
	value := item.Limit
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedSettlementTierVisibleGuardRule struct {
	Limit float64
}

var _ WeightedSettlementTierRule = (*WeightedSettlementTierVisibleGuardRule)(nil)

func (w *WeightedSettlementTierVisibleGuardRule) Check(item *WeightedSettlementTier) []string {
	if item.Visible && item.Minimum > w.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while visible", item.Minimum, w.Limit)}
	}
	return []string{}
}

type WeightedSettlementTierRequiredTaxCodeRule struct {
	Message string
}

var _ WeightedSettlementTierRule = (*WeightedSettlementTierRequiredTaxCodeRule)(nil)

func (w *WeightedSettlementTierRequiredTaxCodeRule) Check(item *WeightedSettlementTier) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedSettlementTierValidator runs every rule of a weighted settlement tier.
type WeightedSettlementTierValidator struct {
	Rules []WeightedSettlementTierRule
}

func (w *WeightedSettlementTierValidator) Validate(item *WeightedSettlementTier) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedSettlementTierValidator) RequireValid(item *WeightedSettlementTier) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedSettlementTierValidator) ValidateAll(items []*WeightedSettlementTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedSettlementTierValidator() *WeightedSettlementTierValidator {
	return &WeightedSettlementTierValidator{
		Rules: []WeightedSettlementTierRule{
			&WeightedSettlementTierLimitRangeRule{Min: 32, Max: 255},
			&WeightedSettlementTierVisibleGuardRule{Limit: 1.1},
			&WeightedSettlementTierRequiredTaxCodeRule{Message: "weighted settlement tier needs an entry"},
		},
	}
}

// WeightedSettlementTierStore keeps weighted settlement tiers by code.
type WeightedSettlementTierStore interface {
	Find(code string) (*WeightedSettlementTier, bool)
	Save(item *WeightedSettlementTier)
	Remove(code string) bool
	List() []*WeightedSettlementTier
}

// MemoryWeightedSettlementTierStore keeps records in memory, in the order they were first saved.
type MemoryWeightedSettlementTierStore struct {
	Items map[string]*WeightedSettlementTier
	Order []string
}

var _ WeightedSettlementTierStore = (*MemoryWeightedSettlementTierStore)(nil)

func (m *MemoryWeightedSettlementTierStore) Find(code string) (*WeightedSettlementTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedSettlementTierStore) Save(item *WeightedSettlementTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedSettlementTierStore) Remove(code string) bool {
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

func (m *MemoryWeightedSettlementTierStore) List() []*WeightedSettlementTier {
	out := []*WeightedSettlementTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedSettlementTierStore() WeightedSettlementTierStore {
	return &MemoryWeightedSettlementTierStore{Items: map[string]*WeightedSettlementTier{}, Order: []string{}}
}

// CachedWeightedSettlementTierStore serves reads from a short-lived cache in front of another store.
type CachedWeightedSettlementTierStore struct {
	Inner  WeightedSettlementTierStore
	Cache  *cache.TTLCache[*WeightedSettlementTier]
	Hits   int
	Misses int
}

var _ WeightedSettlementTierStore = (*CachedWeightedSettlementTierStore)(nil)

func (c *CachedWeightedSettlementTierStore) Find(code string) (*WeightedSettlementTier, bool) {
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

func (c *CachedWeightedSettlementTierStore) Save(item *WeightedSettlementTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedSettlementTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedSettlementTierStore) List() []*WeightedSettlementTier {
	return c.Inner.List()
}

func NewCachedWeightedSettlementTierStore(inner WeightedSettlementTierStore, ttl int, clockValue clock.Clock) WeightedSettlementTierStore {
	return &CachedWeightedSettlementTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedSettlementTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedSettlementTierQuery selects weighted settlement tiers. Empty fields match all.
type WeightedSettlementTierQuery struct {
	Channel       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (w *WeightedSettlementTierQuery) Matches(item *WeightedSettlementTier) bool {
	if w.Channel != "" && text.Normalize(item.Channel) != text.Normalize(w.Channel) {
		return false
	}
	if item.FloorValue < w.MinFloorValue {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedSettlementTierQuery) Apply(items []*WeightedSettlementTier) []*WeightedSettlementTier {
	matched := collections.Filter(items, func(candidate *WeightedSettlementTier) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedSettlementTiers(store WeightedSettlementTierStore, query *WeightedSettlementTierQuery) []*WeightedSettlementTier {
	return query.Apply(store.List())
}

// WeightedSettlementTierAdjuster is one step of the weighted settlement tier calculation.
type WeightedSettlementTierAdjuster interface {
	Describe() string
	Adjust(item *WeightedSettlementTier, value float64) float64
}

type TieredWeightedSettlementTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedSettlementTierAdjuster = (*TieredWeightedSettlementTierAdjuster)(nil)

func (twsta *TieredWeightedSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsta.Bounds))
}

func (twsta *TieredWeightedSettlementTierAdjuster) Adjust(item *WeightedSettlementTier, value float64) float64 {
	for index := range len(twsta.Bounds) {
		if value <= twsta.Bounds[index] && index < len(twsta.Rates) {
			return value * twsta.Rates[index]
		}
	}
	return value
}

type MinimumWeightedSettlementTierAdjuster struct {
	Minimum float64
}

var _ WeightedSettlementTierAdjuster = (*MinimumWeightedSettlementTierAdjuster)(nil)

func (m *MinimumWeightedSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedSettlementTierAdjuster) Adjust(item *WeightedSettlementTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelWeightedSettlementTierAdjuster struct {
	Factors map[string]float64
}

var _ WeightedSettlementTierAdjuster = (*ChannelWeightedSettlementTierAdjuster)(nil)

func (c *ChannelWeightedSettlementTierAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelWeightedSettlementTierAdjuster) Adjust(item *WeightedSettlementTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedSettlementTierListPriceOffsetAdjuster struct {
	Weight float64
}

var _ WeightedSettlementTierAdjuster = (*WeightedSettlementTierListPriceOffsetAdjuster)(nil)

func (w *WeightedSettlementTierListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", w.Weight)
}

func (w *WeightedSettlementTierListPriceOffsetAdjuster) Adjust(item *WeightedSettlementTier, value float64) float64 {
	return value + item.ListPrice*w.Weight
}

type PercentWeightedSettlementTierAdjuster struct {
	Percent float64
}

var _ WeightedSettlementTierAdjuster = (*PercentWeightedSettlementTierAdjuster)(nil)

func (p *PercentWeightedSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedSettlementTierAdjuster) Adjust(item *WeightedSettlementTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WeightedSettlementTierEngine runs the weighted settlement tier steps in order and keeps a trace of each.
type WeightedSettlementTierEngine struct {
	Steps   []WeightedSettlementTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedSettlementTierEngine) Price(item *WeightedSettlementTier) float64 {
	current := item.EffectiveVolume()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedSettlementTierEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedSettlementTierEngine) EvaluateAll(items []*WeightedSettlementTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedSettlementTierEngine() *WeightedSettlementTierEngine {
	return &WeightedSettlementTierEngine{
		Steps: []WeightedSettlementTierAdjuster{
			&TieredWeightedSettlementTierAdjuster{
				Bounds: []float64{938.0, 9561.0},
				Rates:  []float64{1.01, 0.95},
			},
			&MinimumWeightedSettlementTierAdjuster{Minimum: 4.5},
			&ChannelWeightedSettlementTierAdjuster{Factors: map[string]float64{"south": 1.26, "online": 0.8}},
			&WeightedSettlementTierListPriceOffsetAdjuster{Weight: 1.21},
			&PercentWeightedSettlementTierAdjuster{Percent: -22.7},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 30359.3,
	}
}

// WeightedSettlementTierReport totals of weighted settlement tiers by channel.
type WeightedSettlementTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedSettlementTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedSettlementTierReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedSettlementTierReport(title string, items []*WeightedSettlementTier, clockValue clock.Clock) *WeightedSettlementTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &WeightedSettlementTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedSettlementTierCoordinator moves weighted settlement tiers through their life cycle and keeps a
// journal of what it did.
type WeightedSettlementTierCoordinator struct {
	Store     WeightedSettlementTierStore
	Validator *WeightedSettlementTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedSettlementTierEngine
}

func (w *WeightedSettlementTierCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedSettlementTierCoordinator) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted settlement tier %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedSettlementTierStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (w *WeightedSettlementTierCoordinator) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted settlement tier %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedSettlementTierStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (w *WeightedSettlementTierCoordinator) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted settlement tier %v not found", code)
	}
	result := w.Engine.Price(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedSettlementTierCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedSettlementTierCoordinator(store WeightedSettlementTierStore, clockValue clock.Clock) *WeightedSettlementTierCoordinator {
	return &WeightedSettlementTierCoordinator{
		Store:     store,
		Validator: DefaultWeightedSettlementTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedSettlementTierEngine(),
	}
}

// WeightedSettlementTierBudgetFit counts how many amounts fit in a budget of 70329.0, in order.
func WeightedSettlementTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70329.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWeightedSettlementTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWeightedSettlementTier runs the default retry policy against a probe that succeeds late.
func ProbeWeightedSettlementTier() int {
	policy := retry.DefaultPolicy("weighted-settlement-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedSettlementTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
