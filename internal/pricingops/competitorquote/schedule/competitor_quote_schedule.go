// Package schedule holds the competitor quote schedule records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package schedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteScheduleStatus where a competitor quote schedule is in its life cycle.
type CompetitorQuoteScheduleStatus string

const (
	CompetitorQuoteScheduleStatusRequested CompetitorQuoteScheduleStatus = "requested"
	CompetitorQuoteScheduleStatusGranted   CompetitorQuoteScheduleStatus = "granted"
	CompetitorQuoteScheduleStatusRevoked   CompetitorQuoteScheduleStatus = "revoked"
	CompetitorQuoteScheduleStatusExpired   CompetitorQuoteScheduleStatus = "expired"
)

// CompetitorQuoteSchedule is a competitor quote schedule as the competitor quote team keeps it.
type CompetitorQuoteSchedule struct {
	Code         string
	Label        string
	Aisle        string
	LeadTimeDays int
	Category     string
	Weight       float64
	Cost         float64
	Name         string
	MarginRate   float64
	PackSize     int
	Title        string
	Status       CompetitorQuoteScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteSchedule) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteScheduleStatusExpired:
		return true
	}
	return false
}

func (c *CompetitorQuoteSchedule) CanMoveTo(next CompetitorQuoteScheduleStatus) bool {
	switch c.Status {
	case CompetitorQuoteScheduleStatusRequested:
		switch next {
		case CompetitorQuoteScheduleStatusRevoked, CompetitorQuoteScheduleStatusExpired:
			return true
		}
		return false
	case CompetitorQuoteScheduleStatusGranted:
		return next == CompetitorQuoteScheduleStatusRevoked || next == CompetitorQuoteScheduleStatusExpired
	case CompetitorQuoteScheduleStatusRevoked:
		return next == CompetitorQuoteScheduleStatusExpired
	}
	return false
}

func (c *CompetitorQuoteSchedule) MoveTo(next CompetitorQuoteScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "competitor quote schedule", c.Code)
}

func (c *CompetitorQuoteSchedule) ProjectedVolume() float64 {
	return math.Round(float64(c.LeadTimeDays)*c.Cost*100) / 100
}

func (c *CompetitorQuoteSchedule) Copy() *CompetitorQuoteSchedule {
	return &CompetitorQuoteSchedule{
		Code:         c.Code,
		Label:        c.Label,
		Aisle:        c.Aisle,
		LeadTimeDays: c.LeadTimeDays,
		Category:     c.Category,
		Weight:       c.Weight,
		Cost:         c.Cost,
		Name:         c.Name,
		MarginRate:   c.MarginRate,
		PackSize:     c.PackSize,
		Title:        c.Title,
		Status:       c.Status,
	}
}

func (c *CompetitorQuoteSchedule) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCompetitorQuoteSchedule starts a competitor quote schedule in status requested.
func NewCompetitorQuoteSchedule(code string, label string) *CompetitorQuoteSchedule {
	return &CompetitorQuoteSchedule{
		Code:         code,
		Label:        label,
		Aisle:        "",
		LeadTimeDays: 0,
		Category:     "",
		Weight:       0.0,
		Cost:         0.0,
		Name:         "",
		MarginRate:   0.0,
		PackSize:     0,
		Title:        "",
		Status:       CompetitorQuoteScheduleStatusRequested,
	}
}

// CompetitorQuoteScheduleRule is a rule a competitor quote schedule must pass. Check returns its problems, or
// none.
type CompetitorQuoteScheduleRule interface {
	Check(item *CompetitorQuoteSchedule) []string
}

type CompetitorQuoteScheduleAisleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteScheduleRule = (*CompetitorQuoteScheduleAisleLengthRule)(nil)

func (c *CompetitorQuoteScheduleAisleLengthRule) Check(item *CompetitorQuoteSchedule) []string {
	size := len(item.Aisle)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteScheduleLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteScheduleRule = (*CompetitorQuoteScheduleLeadTimeDaysRangeRule)(nil)

func (c *CompetitorQuoteScheduleLeadTimeDaysRangeRule) Check(item *CompetitorQuoteSchedule) []string {
	value := item.LeadTimeDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteScheduleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteScheduleRule = (*CompetitorQuoteScheduleMarginRateRangeRule)(nil)

func (c *CompetitorQuoteScheduleMarginRateRangeRule) Check(item *CompetitorQuoteSchedule) []string {
	value := item.MarginRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteScheduleRequiredAisleRule struct {
	Message string
}

var _ CompetitorQuoteScheduleRule = (*CompetitorQuoteScheduleRequiredAisleRule)(nil)

func (c *CompetitorQuoteScheduleRequiredAisleRule) Check(item *CompetitorQuoteSchedule) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteScheduleCostRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteScheduleRule = (*CompetitorQuoteScheduleCostRangeRule)(nil)

func (c *CompetitorQuoteScheduleCostRangeRule) Check(item *CompetitorQuoteSchedule) []string {
	value := item.Cost
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, c.Max))
	}
	return problems
}

// CompetitorQuoteScheduleValidator runs every rule of a competitor quote schedule.
type CompetitorQuoteScheduleValidator struct {
	Rules []CompetitorQuoteScheduleRule
}

func (c *CompetitorQuoteScheduleValidator) Validate(item *CompetitorQuoteSchedule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteScheduleValidator) RequireValid(item *CompetitorQuoteSchedule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteScheduleValidator) ValidateAll(items []*CompetitorQuoteSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteScheduleValidator() *CompetitorQuoteScheduleValidator {
	return &CompetitorQuoteScheduleValidator{
		Rules: []CompetitorQuoteScheduleRule{
			&CompetitorQuoteScheduleAisleLengthRule{MaxLength: 86400},
			&CompetitorQuoteScheduleLeadTimeDaysRangeRule{Min: 16, Max: 64},
			&CompetitorQuoteScheduleMarginRateRangeRule{Min: 8.6, Max: 2995.9},
			&CompetitorQuoteScheduleRequiredAisleRule{Message: "competitor quote schedule needs a value"},
			&CompetitorQuoteScheduleCostRangeRule{Min: 4.9, Max: 2153.4},
		},
	}
}

// CompetitorQuoteScheduleStore keeps competitor quote schedules by code.
type CompetitorQuoteScheduleStore interface {
	Find(code string) (*CompetitorQuoteSchedule, bool)
	Save(item *CompetitorQuoteSchedule)
	Remove(code string) bool
	List() []*CompetitorQuoteSchedule
}

// MemoryCompetitorQuoteScheduleStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteScheduleStore struct {
	Items map[string]*CompetitorQuoteSchedule
	Order []string
}

var _ CompetitorQuoteScheduleStore = (*MemoryCompetitorQuoteScheduleStore)(nil)

func (m *MemoryCompetitorQuoteScheduleStore) Find(code string) (*CompetitorQuoteSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteScheduleStore) Save(item *CompetitorQuoteSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteScheduleStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteScheduleStore) List() []*CompetitorQuoteSchedule {
	out := []*CompetitorQuoteSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteScheduleStore() CompetitorQuoteScheduleStore {
	return &MemoryCompetitorQuoteScheduleStore{Items: map[string]*CompetitorQuoteSchedule{}, Order: []string{}}
}

// CachedCompetitorQuoteScheduleStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteScheduleStore struct {
	Inner  CompetitorQuoteScheduleStore
	Cache  *cache.TTLCache[*CompetitorQuoteSchedule]
	Hits   int
	Misses int
}

var _ CompetitorQuoteScheduleStore = (*CachedCompetitorQuoteScheduleStore)(nil)

func (c *CachedCompetitorQuoteScheduleStore) Find(code string) (*CompetitorQuoteSchedule, bool) {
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

func (c *CachedCompetitorQuoteScheduleStore) Save(item *CompetitorQuoteSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteScheduleStore) List() []*CompetitorQuoteSchedule {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteScheduleStore(inner CompetitorQuoteScheduleStore, ttl int, clockValue clock.Clock) CompetitorQuoteScheduleStore {
	return &CachedCompetitorQuoteScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteScheduleQuery selects competitor quote schedules. Empty fields match all.
type CompetitorQuoteScheduleQuery struct {
	Category  string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteScheduleQuery) Matches(item *CompetitorQuoteSchedule) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Weight < c.MinWeight {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteScheduleQuery) Apply(items []*CompetitorQuoteSchedule) []*CompetitorQuoteSchedule {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteSchedule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteSchedules(store CompetitorQuoteScheduleStore, query *CompetitorQuoteScheduleQuery) []*CompetitorQuoteSchedule {
	return query.Apply(store.List())
}

// CompetitorQuoteScheduleAdjuster is one step of the competitor quote schedule calculation.
type CompetitorQuoteScheduleAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteSchedule, value float64) float64
}

type FlaggedCompetitorQuoteScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteScheduleAdjuster = (*FlaggedCompetitorQuoteScheduleAdjuster)(nil)

func (f *FlaggedCompetitorQuoteScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteScheduleAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCompetitorQuoteScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteScheduleAdjuster = (*TieredCompetitorQuoteScheduleAdjuster)(nil)

func (tcqsa *TieredCompetitorQuoteScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqsa.Bounds))
}

func (tcqsa *TieredCompetitorQuoteScheduleAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	for index := range len(tcqsa.Bounds) {
		if value <= tcqsa.Bounds[index] && index < len(tcqsa.Rates) {
			return value * tcqsa.Rates[index]
		}
	}
	return value
}

type CategoryCompetitorQuoteScheduleAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteScheduleAdjuster = (*CategoryCompetitorQuoteScheduleAdjuster)(nil)

func (c *CategoryCompetitorQuoteScheduleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryCompetitorQuoteScheduleAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCompetitorQuoteScheduleAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteScheduleAdjuster = (*PercentCompetitorQuoteScheduleAdjuster)(nil)

func (p *PercentCompetitorQuoteScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteScheduleAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CompetitorQuoteScheduleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteScheduleAdjuster = (*CompetitorQuoteScheduleMarginRateOffsetAdjuster)(nil)

func (c *CompetitorQuoteScheduleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", c.Weight)
}

func (c *CompetitorQuoteScheduleMarginRateOffsetAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	return value + item.MarginRate*c.Weight
}

type MinimumCompetitorQuoteScheduleAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteScheduleAdjuster = (*MinimumCompetitorQuoteScheduleAdjuster)(nil)

func (m *MinimumCompetitorQuoteScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteScheduleAdjuster) Adjust(item *CompetitorQuoteSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CompetitorQuoteScheduleEngine runs the competitor quote schedule steps in order and keeps a trace of each.
type CompetitorQuoteScheduleEngine struct {
	Steps   []CompetitorQuoteScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteScheduleEngine) Compute(item *CompetitorQuoteSchedule) float64 {
	current := item.ProjectedVolume()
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

func (c *CompetitorQuoteScheduleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteScheduleEngine) EvaluateAll(items []*CompetitorQuoteSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteScheduleEngine(flagsValue *flags.Registry) *CompetitorQuoteScheduleEngine {
	return &CompetitorQuoteScheduleEngine{
		Steps: []CompetitorQuoteScheduleAdjuster{
			&FlaggedCompetitorQuoteScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-schedule-pending",
				Percent: -7.9,
			},
			&TieredCompetitorQuoteScheduleAdjuster{
				Bounds: []float64{926.0, 7466.0},
				Rates:  []float64{1.0, 0.99},
			},
			&CategoryCompetitorQuoteScheduleAdjuster{Factors: map[string]float64{"north": 1.35, "east": 1.02}},
			&PercentCompetitorQuoteScheduleAdjuster{Percent: -15.0},
			&CompetitorQuoteScheduleMarginRateOffsetAdjuster{Weight: 1.21},
			&MinimumCompetitorQuoteScheduleAdjuster{Minimum: 33.4},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 43696.2,
	}
}

// CompetitorQuoteScheduleDesk moves competitor quote schedules through their life cycle and keeps a journal
// of what it did.
type CompetitorQuoteScheduleDesk struct {
	Store     CompetitorQuoteScheduleStore
	Validator *CompetitorQuoteScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteScheduleEngine
}

func (c *CompetitorQuoteScheduleDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteScheduleDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote schedule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteScheduleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CompetitorQuoteScheduleDesk) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote schedule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteScheduleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteScheduleDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote schedule %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteScheduleDesk) ReviewStale(cutoff int) int {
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

func NewCompetitorQuoteScheduleDesk(store CompetitorQuoteScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteScheduleDesk {
	return &CompetitorQuoteScheduleDesk{
		Store:     store,
		Validator: DefaultCompetitorQuoteScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteScheduleEngine(flagsValue),
	}
}

// ProbeCompetitorQuoteSchedule runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteSchedule() int {
	policy := retry.DefaultPolicy("competitor-quote-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// CompetitorQuoteScheduleBudgetFit counts how many amounts fit in a budget of 32401.0, in order.
func CompetitorQuoteScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32401.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCompetitorQuoteScheduleCode puts a competitor quote schedule code in its canonical CQS- form.
func NormalizeCompetitorQuoteScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQS-") {
		return clean
	}
	return fmt.Sprintf("CQS-%v", strings.ReplaceAll(clean, " ", "-"))
}
