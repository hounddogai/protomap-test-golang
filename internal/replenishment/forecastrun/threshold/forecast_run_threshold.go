// Package threshold holds the forecast run threshold records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package threshold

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

// ForecastRunThresholdStatus where a forecast run threshold is in its life cycle.
type ForecastRunThresholdStatus string

const (
	ForecastRunThresholdStatusPlanned    ForecastRunThresholdStatus = "planned"
	ForecastRunThresholdStatusScheduled  ForecastRunThresholdStatus = "scheduled"
	ForecastRunThresholdStatusInProgress ForecastRunThresholdStatus = "in_progress"
	ForecastRunThresholdStatusCompleted  ForecastRunThresholdStatus = "completed"
	ForecastRunThresholdStatusCancelled  ForecastRunThresholdStatus = "cancelled"
)

// ForecastRunThreshold is a forecast run threshold. Its code is unique within a tenant.
type ForecastRunThreshold struct {
	Code            string
	Name            string
	Maximum         float64
	DiscountRate    float64
	DurationMinutes int
	Rate            float64
	Status          ForecastRunThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunThreshold) IsTerminal() bool {
	switch f.Status {
	case ForecastRunThresholdStatusCancelled:
		return true
	}
	return false
}

func (f *ForecastRunThreshold) CanMoveTo(next ForecastRunThresholdStatus) bool {
	switch f.Status {
	case ForecastRunThresholdStatusPlanned:
		return next == ForecastRunThresholdStatusScheduled || next == ForecastRunThresholdStatusCancelled
	case ForecastRunThresholdStatusScheduled:
		return next == ForecastRunThresholdStatusInProgress || next == ForecastRunThresholdStatusCancelled
	case ForecastRunThresholdStatusInProgress:
		switch next {
		case ForecastRunThresholdStatusCompleted:
			return true
		}
		return false
	case ForecastRunThresholdStatusCompleted:
		return next == ForecastRunThresholdStatusCancelled
	}
	return false
}

func (f *ForecastRunThreshold) MoveTo(next ForecastRunThresholdStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run threshold %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunThreshold) Label() string {
	return fmt.Sprintf("%v %v", "forecast run threshold", f.Code)
}

func (f *ForecastRunThreshold) EffectiveTotal() float64 {
	return math.Round(f.Maximum*float64(f.DurationMinutes)*100) / 100
}

func (f *ForecastRunThreshold) Copy() *ForecastRunThreshold {
	return &ForecastRunThreshold{
		Code:            f.Code,
		Name:            f.Name,
		Maximum:         f.Maximum,
		DiscountRate:    f.DiscountRate,
		DurationMinutes: f.DurationMinutes,
		Rate:            f.Rate,
		Status:          f.Status,
	}
}

func (f *ForecastRunThreshold) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunThreshold starts a forecast run threshold in status planned.
func NewForecastRunThreshold(code string, name string) *ForecastRunThreshold {
	return &ForecastRunThreshold{
		Code:            code,
		Name:            name,
		Maximum:         0.0,
		DiscountRate:    0.0,
		DurationMinutes: 0,
		Rate:            0.0,
		Status:          ForecastRunThresholdStatusPlanned,
	}
}

// ForecastRunThresholdRule is a rule a forecast run threshold must pass. Check returns its problems, or none.
type ForecastRunThresholdRule interface {
	Check(item *ForecastRunThreshold) []string
}

type ForecastRunThresholdRequiredNameRule struct {
	Message string
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdRequiredNameRule)(nil)

func (f *ForecastRunThresholdRequiredNameRule) Check(item *ForecastRunThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunThresholdDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdDiscountRateRangeRule)(nil)

func (f *ForecastRunThresholdDiscountRateRangeRule) Check(item *ForecastRunThreshold) []string {
	value := item.DiscountRate
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunThresholdCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdCodeLengthRule)(nil)

func (f *ForecastRunThresholdCodeLengthRule) Check(item *ForecastRunThreshold) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunThresholdNameLengthRule struct {
	MaxLength int
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdNameLengthRule)(nil)

func (f *ForecastRunThresholdNameLengthRule) Check(item *ForecastRunThreshold) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunThresholdRequiredCodeRule struct {
	Message string
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdRequiredCodeRule)(nil)

func (f *ForecastRunThresholdRequiredCodeRule) Check(item *ForecastRunThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ ForecastRunThresholdRule = (*ForecastRunThresholdAllowedCodeRule)(nil)

func (f *ForecastRunThresholdAllowedCodeRule) Check(item *ForecastRunThreshold) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

// ForecastRunThresholdValidator runs every rule of a forecast run threshold.
type ForecastRunThresholdValidator struct {
	Rules []ForecastRunThresholdRule
}

func (f *ForecastRunThresholdValidator) Validate(item *ForecastRunThreshold) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunThresholdValidator) RequireValid(item *ForecastRunThreshold) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunThresholdValidator) ValidateAll(items []*ForecastRunThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunThresholdValidator() *ForecastRunThresholdValidator {
	return &ForecastRunThresholdValidator{
		Rules: []ForecastRunThresholdRule{
			&ForecastRunThresholdRequiredNameRule{Message: "forecast run threshold needs this field"},
			&ForecastRunThresholdDiscountRateRangeRule{Min: 1.8, Max: 4157.1},
			&ForecastRunThresholdCodeLengthRule{MaxLength: 3600},
			&ForecastRunThresholdNameLengthRule{MaxLength: 80},
			&ForecastRunThresholdRequiredCodeRule{Message: "forecast run threshold needs this field"},
			&ForecastRunThresholdAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// ForecastRunThresholdStore keeps forecast run thresholds by code.
type ForecastRunThresholdStore interface {
	Find(code string) (*ForecastRunThreshold, bool)
	Save(item *ForecastRunThreshold)
	Remove(code string) bool
	List() []*ForecastRunThreshold
}

// MemoryForecastRunThresholdStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunThresholdStore struct {
	Items map[string]*ForecastRunThreshold
	Order []string
}

var _ ForecastRunThresholdStore = (*MemoryForecastRunThresholdStore)(nil)

func (m *MemoryForecastRunThresholdStore) Find(code string) (*ForecastRunThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunThresholdStore) Save(item *ForecastRunThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunThresholdStore) Remove(code string) bool {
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

func (m *MemoryForecastRunThresholdStore) List() []*ForecastRunThreshold {
	out := []*ForecastRunThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunThresholdStore() ForecastRunThresholdStore {
	return &MemoryForecastRunThresholdStore{Items: map[string]*ForecastRunThreshold{}, Order: []string{}}
}

// CachedForecastRunThresholdStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunThresholdStore struct {
	Inner  ForecastRunThresholdStore
	Cache  *cache.TTLCache[*ForecastRunThreshold]
	Hits   int
	Misses int
}

var _ ForecastRunThresholdStore = (*CachedForecastRunThresholdStore)(nil)

func (c *CachedForecastRunThresholdStore) Find(code string) (*ForecastRunThreshold, bool) {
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

func (c *CachedForecastRunThresholdStore) Save(item *ForecastRunThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunThresholdStore) List() []*ForecastRunThreshold {
	return c.Inner.List()
}

func NewCachedForecastRunThresholdStore(inner ForecastRunThresholdStore, ttl int, clockValue clock.Clock) ForecastRunThresholdStore {
	return &CachedForecastRunThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunThresholdQuery selects forecast run thresholds. Empty fields match all.
type ForecastRunThresholdQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *ForecastRunThresholdQuery) Matches(item *ForecastRunThreshold) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunThresholdQuery) Apply(items []*ForecastRunThreshold) []*ForecastRunThreshold {
	matched := collections.Filter(items, func(candidate *ForecastRunThreshold) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunThresholds(store ForecastRunThresholdStore, query *ForecastRunThresholdQuery) []*ForecastRunThreshold {
	return query.Apply(store.List())
}

// ForecastRunThresholdFactor is one step of the forecast run threshold calculation.
type ForecastRunThresholdFactor interface {
	Describe() string
	Adjust(item *ForecastRunThreshold, value float64) float64
}

type FlaggedForecastRunThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunThresholdFactor = (*FlaggedForecastRunThresholdAdjuster)(nil)

func (f *FlaggedForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapForecastRunThresholdAdjuster struct {
	Cap float64
}

var _ ForecastRunThresholdFactor = (*CapForecastRunThresholdAdjuster)(nil)

func (c *CapForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type NameForecastRunThresholdAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunThresholdFactor = (*NameForecastRunThresholdAdjuster)(nil)

func (n *NameForecastRunThresholdAdjuster) Describe() string {
	return "by name"
}

func (n *NameForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingForecastRunThresholdAdjuster struct {
	Step float64
}

var _ ForecastRunThresholdFactor = (*RoundingForecastRunThresholdAdjuster)(nil)

func (r *RoundingForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentForecastRunThresholdAdjuster struct {
	Percent float64
}

var _ ForecastRunThresholdFactor = (*PercentForecastRunThresholdAdjuster)(nil)

func (p *PercentForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumForecastRunThresholdAdjuster struct {
	Minimum float64
}

var _ ForecastRunThresholdFactor = (*MinimumForecastRunThresholdAdjuster)(nil)

func (m *MinimumForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunThresholdAdjuster) Adjust(item *ForecastRunThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ForecastRunThresholdEngine runs the forecast run threshold steps in order and keeps a trace of each.
type ForecastRunThresholdEngine struct {
	Steps   []ForecastRunThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunThresholdEngine) Price(item *ForecastRunThreshold) float64 {
	current := item.EffectiveTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunThresholdEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunThresholdEngine) EvaluateAll(items []*ForecastRunThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultForecastRunThresholdEngine(flagsValue *flags.Registry) *ForecastRunThresholdEngine {
	return &ForecastRunThresholdEngine{
		Steps: []ForecastRunThresholdFactor{
			&FlaggedForecastRunThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-threshold-strict",
				Percent: -0.9,
			},
			&CapForecastRunThresholdAdjuster{Cap: 36271.0},
			&NameForecastRunThresholdAdjuster{Factors: map[string]float64{"north": 0.95, "east": 1.38}},
			&RoundingForecastRunThresholdAdjuster{Step: 5.0},
			&PercentForecastRunThresholdAdjuster{Percent: 2.6},
			&MinimumForecastRunThresholdAdjuster{Minimum: 43.6},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 93088.1,
	}
}

// ForecastRunThresholdReport totals of forecast run thresholds by name.
type ForecastRunThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunThresholdReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunThresholdReport(title string, items []*ForecastRunThreshold, clockValue clock.Clock) *ForecastRunThresholdReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunThreshold) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunThresholdCoordinator moves forecast run thresholds through their life cycle and keeps a journal
// of what it did.
type ForecastRunThresholdCoordinator struct {
	Store     ForecastRunThresholdStore
	Validator *ForecastRunThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunThresholdEngine
}

func (f *ForecastRunThresholdCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunThresholdCoordinator) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run threshold %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunThresholdStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *ForecastRunThresholdCoordinator) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run threshold %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunThresholdStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *ForecastRunThresholdCoordinator) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run threshold %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunThresholdCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewForecastRunThresholdCoordinator(store ForecastRunThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *ForecastRunThresholdCoordinator {
	return &ForecastRunThresholdCoordinator{
		Store:     store,
		Validator: DefaultForecastRunThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunThresholdEngine(flagsValue),
	}
}

// ClassifyForecastRunThreshold names the band a forecast run threshold score falls in.
func ClassifyForecastRunThreshold(score float64) string {
	if score < 15.7 {
		return "high"
	}
	if score < 50.0 {
		return "critical"
	}
	if score < 80.0 {
		return "medium"
	}
	return "low"
}

// ProbeForecastRunThreshold runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunThreshold() int {
	policy := retry.DefaultPolicy("forecast-run-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
