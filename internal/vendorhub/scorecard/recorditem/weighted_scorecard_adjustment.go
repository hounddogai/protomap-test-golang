package recorditem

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

// WeightedScorecardAdjustmentStatus where a weighted scorecard adjustment is in its life cycle.
type WeightedScorecardAdjustmentStatus string

const (
	WeightedScorecardAdjustmentStatusDraft     WeightedScorecardAdjustmentStatus = "draft"
	WeightedScorecardAdjustmentStatusPending   WeightedScorecardAdjustmentStatus = "pending"
	WeightedScorecardAdjustmentStatusActive    WeightedScorecardAdjustmentStatus = "active"
	WeightedScorecardAdjustmentStatusSuspended WeightedScorecardAdjustmentStatus = "suspended"
	WeightedScorecardAdjustmentStatusClosed    WeightedScorecardAdjustmentStatus = "closed"
)

// WeightedScorecardAdjustment is one weighted scorecard adjustment, with what the planners need to act on it.
type WeightedScorecardAdjustment struct {
	Code      string
	Title     string
	SKU       string
	PromoCode string
	Timezone  string
	Discount  float64
	Active    bool
	OwnerID   string
	Locale    string
	Status    WeightedScorecardAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedScorecardAdjustment) IsTerminal() bool {
	switch w.Status {
	case WeightedScorecardAdjustmentStatusClosed:
		return true
	}
	return false
}

func (w *WeightedScorecardAdjustment) CanMoveTo(next WeightedScorecardAdjustmentStatus) bool {
	switch w.Status {
	case WeightedScorecardAdjustmentStatusDraft:
		return next == WeightedScorecardAdjustmentStatusActive || next == WeightedScorecardAdjustmentStatusClosed
	case WeightedScorecardAdjustmentStatusPending:
		switch next {
		case WeightedScorecardAdjustmentStatusActive, WeightedScorecardAdjustmentStatusSuspended:
			return true
		}
		return false
	case WeightedScorecardAdjustmentStatusActive:
		return next == WeightedScorecardAdjustmentStatusClosed
	case WeightedScorecardAdjustmentStatusSuspended:
		switch next {
		case WeightedScorecardAdjustmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedScorecardAdjustment) MoveTo(next WeightedScorecardAdjustmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted scorecard adjustment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedScorecardAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "weighted scorecard adjustment", w.Code)
}

func (w *WeightedScorecardAdjustment) MeasuredValue() float64 {
	return w.Discount
}

func (w *WeightedScorecardAdjustment) Copy() *WeightedScorecardAdjustment {
	return &WeightedScorecardAdjustment{
		Code:      w.Code,
		Title:     w.Title,
		SKU:       w.SKU,
		PromoCode: w.PromoCode,
		Timezone:  w.Timezone,
		Discount:  w.Discount,
		Active:    w.Active,
		OwnerID:   w.OwnerID,
		Locale:    w.Locale,
		Status:    w.Status,
	}
}

func (w *WeightedScorecardAdjustment) GroupKey() string {
	return text.Normalize(w.Locale)
}

// NewWeightedScorecardAdjustment starts a weighted scorecard adjustment in status draft.
func NewWeightedScorecardAdjustment(code string, title string) *WeightedScorecardAdjustment {
	return &WeightedScorecardAdjustment{
		Code:      code,
		Title:     title,
		SKU:       "",
		PromoCode: "",
		Timezone:  "",
		Discount:  0.0,
		Active:    false,
		OwnerID:   "",
		Locale:    "",
		Status:    WeightedScorecardAdjustmentStatusDraft,
	}
}

// WeightedScorecardAdjustmentRule is a rule a weighted scorecard adjustment must pass. Check returns its
// problems, or none.
type WeightedScorecardAdjustmentRule interface {
	Check(item *WeightedScorecardAdjustment) []string
}

type WeightedScorecardAdjustmentRequiredPromoCodeRule struct {
	Message string
}

var _ WeightedScorecardAdjustmentRule = (*WeightedScorecardAdjustmentRequiredPromoCodeRule)(nil)

func (w *WeightedScorecardAdjustmentRequiredPromoCodeRule) Check(item *WeightedScorecardAdjustment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedScorecardAdjustmentRequiredSKURule struct {
	Message string
}

var _ WeightedScorecardAdjustmentRule = (*WeightedScorecardAdjustmentRequiredSKURule)(nil)

func (w *WeightedScorecardAdjustmentRequiredSKURule) Check(item *WeightedScorecardAdjustment) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedScorecardAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ WeightedScorecardAdjustmentRule = (*WeightedScorecardAdjustmentTitleLengthRule)(nil)

func (w *WeightedScorecardAdjustmentTitleLengthRule) Check(item *WeightedScorecardAdjustment) []string {
	size := len(item.Title)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedScorecardAdjustmentAllowedTimezoneRule struct {
	Allowed []string
}

var _ WeightedScorecardAdjustmentRule = (*WeightedScorecardAdjustmentAllowedTimezoneRule)(nil)

func (w *WeightedScorecardAdjustmentAllowedTimezoneRule) Check(item *WeightedScorecardAdjustment) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is blocked", item.Timezone)}
	}
	return []string{}
}

// WeightedScorecardAdjustmentValidator runs every rule of a weighted scorecard adjustment.
type WeightedScorecardAdjustmentValidator struct {
	Rules []WeightedScorecardAdjustmentRule
}

func (w *WeightedScorecardAdjustmentValidator) Validate(item *WeightedScorecardAdjustment) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedScorecardAdjustmentValidator) RequireValid(item *WeightedScorecardAdjustment) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedScorecardAdjustmentValidator) ValidateAll(items []*WeightedScorecardAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedScorecardAdjustmentValidator() *WeightedScorecardAdjustmentValidator {
	return &WeightedScorecardAdjustmentValidator{
		Rules: []WeightedScorecardAdjustmentRule{
			&WeightedScorecardAdjustmentRequiredPromoCodeRule{
				Message: "weighted scorecard adjustment needs this field",
			},
			&WeightedScorecardAdjustmentRequiredSKURule{
				Message: "weighted scorecard adjustment needs this field",
			},
			&WeightedScorecardAdjustmentTitleLengthRule{MaxLength: 32},
			&WeightedScorecardAdjustmentAllowedTimezoneRule{Allowed: []string{"capped", "adaptive", "tiered"}},
		},
	}
}

// WeightedScorecardAdjustmentStore keeps weighted scorecard adjustments by code.
type WeightedScorecardAdjustmentStore interface {
	Find(code string) (*WeightedScorecardAdjustment, bool)
	Save(item *WeightedScorecardAdjustment)
	Remove(code string) bool
	List() []*WeightedScorecardAdjustment
}

// MemoryWeightedScorecardAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryWeightedScorecardAdjustmentStore struct {
	Items map[string]*WeightedScorecardAdjustment
	Order []string
}

var _ WeightedScorecardAdjustmentStore = (*MemoryWeightedScorecardAdjustmentStore)(nil)

func (m *MemoryWeightedScorecardAdjustmentStore) Find(code string) (*WeightedScorecardAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedScorecardAdjustmentStore) Save(item *WeightedScorecardAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedScorecardAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryWeightedScorecardAdjustmentStore) List() []*WeightedScorecardAdjustment {
	out := []*WeightedScorecardAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedScorecardAdjustmentStore() WeightedScorecardAdjustmentStore {
	return &MemoryWeightedScorecardAdjustmentStore{
		Items: map[string]*WeightedScorecardAdjustment{},
		Order: []string{},
	}
}

// CachedWeightedScorecardAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedWeightedScorecardAdjustmentStore struct {
	Inner  WeightedScorecardAdjustmentStore
	Cache  *cache.TTLCache[*WeightedScorecardAdjustment]
	Hits   int
	Misses int
}

var _ WeightedScorecardAdjustmentStore = (*CachedWeightedScorecardAdjustmentStore)(nil)

func (c *CachedWeightedScorecardAdjustmentStore) Find(code string) (*WeightedScorecardAdjustment, bool) {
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

func (c *CachedWeightedScorecardAdjustmentStore) Save(item *WeightedScorecardAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedScorecardAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedScorecardAdjustmentStore) List() []*WeightedScorecardAdjustment {
	return c.Inner.List()
}

func NewCachedWeightedScorecardAdjustmentStore(inner WeightedScorecardAdjustmentStore, ttl int, clockValue clock.Clock) WeightedScorecardAdjustmentStore {
	return &CachedWeightedScorecardAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedScorecardAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedScorecardAdjustmentQuery selects weighted scorecard adjustments. Empty fields match all.
type WeightedScorecardAdjustmentQuery struct {
	Locale      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (w *WeightedScorecardAdjustmentQuery) Matches(item *WeightedScorecardAdjustment) bool {
	if w.Locale != "" && text.Normalize(item.Locale) != text.Normalize(w.Locale) {
		return false
	}
	if item.Discount < w.MinDiscount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedScorecardAdjustmentQuery) Apply(items []*WeightedScorecardAdjustment) []*WeightedScorecardAdjustment {
	matched := collections.Filter(items, func(candidate *WeightedScorecardAdjustment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedScorecardAdjustments(store WeightedScorecardAdjustmentStore, query *WeightedScorecardAdjustmentQuery) []*WeightedScorecardAdjustment {
	return query.Apply(store.List())
}

// WeightedScorecardAdjustmentStep is one step of the weighted scorecard adjustment calculation.
type WeightedScorecardAdjustmentStep interface {
	Describe() string
	Adjust(item *WeightedScorecardAdjustment, value float64) float64
}

type RoundingWeightedScorecardAdjustmentAdjuster struct {
	Step float64
}

var _ WeightedScorecardAdjustmentStep = (*RoundingWeightedScorecardAdjustmentAdjuster)(nil)

func (r *RoundingWeightedScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedScorecardAdjustmentAdjuster) Adjust(item *WeightedScorecardAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedScorecardAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedScorecardAdjustmentStep = (*FlaggedWeightedScorecardAdjustmentAdjuster)(nil)

func (f *FlaggedWeightedScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedScorecardAdjustmentAdjuster) Adjust(item *WeightedScorecardAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentWeightedScorecardAdjustmentAdjuster struct {
	Percent float64
}

var _ WeightedScorecardAdjustmentStep = (*PercentWeightedScorecardAdjustmentAdjuster)(nil)

func (p *PercentWeightedScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedScorecardAdjustmentAdjuster) Adjust(item *WeightedScorecardAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredWeightedScorecardAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedScorecardAdjustmentStep = (*TieredWeightedScorecardAdjustmentAdjuster)(nil)

func (twsaa *TieredWeightedScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsaa.Bounds))
}

func (twsaa *TieredWeightedScorecardAdjustmentAdjuster) Adjust(item *WeightedScorecardAdjustment, value float64) float64 {
	for index := range len(twsaa.Bounds) {
		if value <= twsaa.Bounds[index] && index < len(twsaa.Rates) {
			return value * twsaa.Rates[index]
		}
	}
	return value
}

type LocaleWeightedScorecardAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ WeightedScorecardAdjustmentStep = (*LocaleWeightedScorecardAdjustmentAdjuster)(nil)

func (l *LocaleWeightedScorecardAdjustmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleWeightedScorecardAdjustmentAdjuster) Adjust(item *WeightedScorecardAdjustment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedScorecardAdjustmentEngine runs the weighted scorecard adjustment steps in order and keeps a trace
// of each.
type WeightedScorecardAdjustmentEngine struct {
	Steps   []WeightedScorecardAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedScorecardAdjustmentEngine) Price(item *WeightedScorecardAdjustment) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedScorecardAdjustmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedScorecardAdjustmentEngine) EvaluateAll(items []*WeightedScorecardAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedScorecardAdjustmentEngine(flagsValue *flags.Registry) *WeightedScorecardAdjustmentEngine {
	return &WeightedScorecardAdjustmentEngine{
		Steps: []WeightedScorecardAdjustmentStep{
			&RoundingWeightedScorecardAdjustmentAdjuster{Step: 1.0},
			&FlaggedWeightedScorecardAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-scorecard-adjustment-batched",
				Percent: 4.5,
			},
			&PercentWeightedScorecardAdjustmentAdjuster{Percent: -0.3},
			&TieredWeightedScorecardAdjustmentAdjuster{
				Bounds: []float64{1738.0, 3999.0, 7005.0, 9476.0},
				Rates:  []float64{0.92, 0.86, 0.96, 0.88},
			},
			&LocaleWeightedScorecardAdjustmentAdjuster{
				Factors: map[string]float64{"central": 1.09, "online": 1.03, "north": 0.76},
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 53052.7,
	}
}

// WeightedScorecardAdjustmentReport totals of weighted scorecard adjustments by locale.
type WeightedScorecardAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedScorecardAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedScorecardAdjustmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"locale", "count", "total", "share"})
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

func BuildWeightedScorecardAdjustmentReport(title string, items []*WeightedScorecardAdjustment, clockValue clock.Clock) *WeightedScorecardAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *WeightedScorecardAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedScorecardAdjustment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedScorecardAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedScorecardAdjustmentService moves weighted scorecard adjustments through their life cycle and keeps
// a journal of what it did.
type WeightedScorecardAdjustmentService struct {
	Store     WeightedScorecardAdjustmentStore
	Validator *WeightedScorecardAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedScorecardAdjustmentEngine
}

func (w *WeightedScorecardAdjustmentService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedScorecardAdjustmentService) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted scorecard adjustment %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedScorecardAdjustmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WeightedScorecardAdjustmentService) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted scorecard adjustment %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedScorecardAdjustmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WeightedScorecardAdjustmentService) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted scorecard adjustment %v not found", code)
	}
	result := w.Engine.Price(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedScorecardAdjustmentService) Audit(cutoff int) int {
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

func NewWeightedScorecardAdjustmentService(store WeightedScorecardAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedScorecardAdjustmentService {
	return &WeightedScorecardAdjustmentService{
		Store:     store,
		Validator: DefaultWeightedScorecardAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedScorecardAdjustmentEngine(flagsValue),
	}
}

func WeightedScorecardAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeWeightedScorecardAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedScorecardAdjustment() int {
	policy := retry.DefaultPolicy("weighted-scorecard-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeWeightedScorecardAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyWeightedScorecardAdjustment names the band a weighted scorecard adjustment score falls in.
func ClassifyWeightedScorecardAdjustment(score float64) string {
	if score < 31.1 {
		return "elevated"
	}
	if score < 56.7 {
		return "high"
	}
	if score < 63.4 {
		return "critical"
	}
	return "low"
}
