// Package baseline holds the competitor quote baseline records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package baseline

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteBaselineStatus where a competitor quote baseline is in its life cycle.
type CompetitorQuoteBaselineStatus string

const (
	CompetitorQuoteBaselineStatusNew     CompetitorQuoteBaselineStatus = "new"
	CompetitorQuoteBaselineStatusQueued  CompetitorQuoteBaselineStatus = "queued"
	CompetitorQuoteBaselineStatusRunning CompetitorQuoteBaselineStatus = "running"
	CompetitorQuoteBaselineStatusDone    CompetitorQuoteBaselineStatus = "done"
	CompetitorQuoteBaselineStatusFailed  CompetitorQuoteBaselineStatus = "failed"
)

// CompetitorQuoteBaseline is the record of a competitor quote baseline and its current status.
type CompetitorQuoteBaseline struct {
	Code       string
	Name       string
	Budget     float64
	OwnerID    string
	Attempts   int
	Threshold  float64
	Source     string
	UpdatedAt  int
	Region     string
	MarginRate float64
	Revision   int
	Status     CompetitorQuoteBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteBaseline) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteBaselineStatusFailed:
		return true
	}
	return false
}

func (c *CompetitorQuoteBaseline) CanMoveTo(next CompetitorQuoteBaselineStatus) bool {
	switch c.Status {
	case CompetitorQuoteBaselineStatusNew:
		return next == CompetitorQuoteBaselineStatusQueued || next == CompetitorQuoteBaselineStatusDone
	case CompetitorQuoteBaselineStatusQueued:
		switch next {
		case CompetitorQuoteBaselineStatusFailed:
			return true
		}
		return false
	case CompetitorQuoteBaselineStatusRunning:
		switch next {
		case CompetitorQuoteBaselineStatusDone, CompetitorQuoteBaselineStatusFailed:
			return true
		}
		return false
	case CompetitorQuoteBaselineStatusDone:
		return next == CompetitorQuoteBaselineStatusFailed
	}
	return false
}

func (c *CompetitorQuoteBaseline) MoveTo(next CompetitorQuoteBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CompetitorQuoteBaseline) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote baseline", c.Code)
}

func (c *CompetitorQuoteBaseline) EffectiveValue() float64 {
	return math.Round(float64(c.UpdatedAt)*float64(c.Revision)*100) / 100
}

func (c *CompetitorQuoteBaseline) Copy() *CompetitorQuoteBaseline {
	return &CompetitorQuoteBaseline{
		Code:       c.Code,
		Name:       c.Name,
		Budget:     c.Budget,
		OwnerID:    c.OwnerID,
		Attempts:   c.Attempts,
		Threshold:  c.Threshold,
		Source:     c.Source,
		UpdatedAt:  c.UpdatedAt,
		Region:     c.Region,
		MarginRate: c.MarginRate,
		Revision:   c.Revision,
		Status:     c.Status,
	}
}

func (c *CompetitorQuoteBaseline) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCompetitorQuoteBaseline starts a competitor quote baseline in status new.
func NewCompetitorQuoteBaseline(code string, name string) *CompetitorQuoteBaseline {
	return &CompetitorQuoteBaseline{
		Code:       code,
		Name:       name,
		Budget:     0.0,
		OwnerID:    "",
		Attempts:   0,
		Threshold:  0.0,
		Source:     "",
		UpdatedAt:  0,
		Region:     "",
		MarginRate: 0.0,
		Revision:   0,
		Status:     CompetitorQuoteBaselineStatusNew,
	}
}

// CompetitorQuoteBaselineRule is a rule a competitor quote baseline must pass. Check returns its problems, or
// none.
type CompetitorQuoteBaselineRule interface {
	Check(item *CompetitorQuoteBaseline) []string
}

type CompetitorQuoteBaselineRequiredNameRule struct {
	Message string
}

var _ CompetitorQuoteBaselineRule = (*CompetitorQuoteBaselineRequiredNameRule)(nil)

func (c *CompetitorQuoteBaselineRequiredNameRule) Check(item *CompetitorQuoteBaseline) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteBaselineRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteBaselineRule = (*CompetitorQuoteBaselineRequiredCodeRule)(nil)

func (c *CompetitorQuoteBaselineRequiredCodeRule) Check(item *CompetitorQuoteBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteBaselineBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteBaselineRule = (*CompetitorQuoteBaselineBudgetRangeRule)(nil)

func (c *CompetitorQuoteBaselineBudgetRangeRule) Check(item *CompetitorQuoteBaseline) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteBaselineUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteBaselineRule = (*CompetitorQuoteBaselineUpdatedAtRangeRule)(nil)

func (c *CompetitorQuoteBaselineUpdatedAtRangeRule) Check(item *CompetitorQuoteBaseline) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CompetitorQuoteBaselineValidator runs every rule of a competitor quote baseline.
type CompetitorQuoteBaselineValidator struct {
	Rules []CompetitorQuoteBaselineRule
}

func (c *CompetitorQuoteBaselineValidator) Validate(item *CompetitorQuoteBaseline) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteBaselineValidator) RequireValid(item *CompetitorQuoteBaseline) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteBaselineValidator) ValidateAll(items []*CompetitorQuoteBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteBaselineValidator() *CompetitorQuoteBaselineValidator {
	return &CompetitorQuoteBaselineValidator{
		Rules: []CompetitorQuoteBaselineRule{
			&CompetitorQuoteBaselineRequiredNameRule{Message: "competitor quote baseline needs this field"},
			&CompetitorQuoteBaselineRequiredCodeRule{Message: "competitor quote baseline needs this field"},
			&CompetitorQuoteBaselineBudgetRangeRule{Min: 8.5, Max: 91.9},
			&CompetitorQuoteBaselineUpdatedAtRangeRule{Min: 120, Max: 3600},
		},
	}
}

// CompetitorQuoteBaselineStore keeps competitor quote baselines by code.
type CompetitorQuoteBaselineStore interface {
	Find(code string) (*CompetitorQuoteBaseline, bool)
	Save(item *CompetitorQuoteBaseline)
	Remove(code string) bool
	List() []*CompetitorQuoteBaseline
}

// MemoryCompetitorQuoteBaselineStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteBaselineStore struct {
	Items map[string]*CompetitorQuoteBaseline
	Order []string
}

var _ CompetitorQuoteBaselineStore = (*MemoryCompetitorQuoteBaselineStore)(nil)

func (m *MemoryCompetitorQuoteBaselineStore) Find(code string) (*CompetitorQuoteBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteBaselineStore) Save(item *CompetitorQuoteBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteBaselineStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteBaselineStore) List() []*CompetitorQuoteBaseline {
	out := []*CompetitorQuoteBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteBaselineStore() CompetitorQuoteBaselineStore {
	return &MemoryCompetitorQuoteBaselineStore{Items: map[string]*CompetitorQuoteBaseline{}, Order: []string{}}
}

// CachedCompetitorQuoteBaselineStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteBaselineStore struct {
	Inner  CompetitorQuoteBaselineStore
	Cache  *cache.TTLCache[*CompetitorQuoteBaseline]
	Hits   int
	Misses int
}

var _ CompetitorQuoteBaselineStore = (*CachedCompetitorQuoteBaselineStore)(nil)

func (c *CachedCompetitorQuoteBaselineStore) Find(code string) (*CompetitorQuoteBaseline, bool) {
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

func (c *CachedCompetitorQuoteBaselineStore) Save(item *CompetitorQuoteBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteBaselineStore) List() []*CompetitorQuoteBaseline {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteBaselineStore(inner CompetitorQuoteBaselineStore, ttl int, clockValue clock.Clock) CompetitorQuoteBaselineStore {
	return &CachedCompetitorQuoteBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteBaselineQuery selects competitor quote baselines. Empty fields match all.
type CompetitorQuoteBaselineQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *CompetitorQuoteBaselineQuery) Matches(item *CompetitorQuoteBaseline) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteBaselineQuery) Apply(items []*CompetitorQuoteBaseline) []*CompetitorQuoteBaseline {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteBaseline) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteBaselines(store CompetitorQuoteBaselineStore, query *CompetitorQuoteBaselineQuery) []*CompetitorQuoteBaseline {
	return query.Apply(store.List())
}

// CompetitorQuoteBaselineFactor is one step of the competitor quote baseline calculation.
type CompetitorQuoteBaselineFactor interface {
	Describe() string
	Adjust(item *CompetitorQuoteBaseline, value float64) float64
}

type MinimumCompetitorQuoteBaselineAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteBaselineFactor = (*MinimumCompetitorQuoteBaselineAdjuster)(nil)

func (m *MinimumCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteBaselineAdjuster) Adjust(item *CompetitorQuoteBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCompetitorQuoteBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteBaselineFactor = (*FlaggedCompetitorQuoteBaselineAdjuster)(nil)

func (f *FlaggedCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteBaselineAdjuster) Adjust(item *CompetitorQuoteBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceCompetitorQuoteBaselineAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteBaselineFactor = (*SourceCompetitorQuoteBaselineAdjuster)(nil)

func (s *SourceCompetitorQuoteBaselineAdjuster) Describe() string {
	return "by source"
}

func (s *SourceCompetitorQuoteBaselineAdjuster) Adjust(item *CompetitorQuoteBaseline, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCompetitorQuoteBaselineAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteBaselineFactor = (*CapCompetitorQuoteBaselineAdjuster)(nil)

func (c *CapCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteBaselineAdjuster) Adjust(item *CompetitorQuoteBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCompetitorQuoteBaselineAdjuster struct {
	Step float64
}

var _ CompetitorQuoteBaselineFactor = (*RoundingCompetitorQuoteBaselineAdjuster)(nil)

func (r *RoundingCompetitorQuoteBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteBaselineAdjuster) Adjust(item *CompetitorQuoteBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CompetitorQuoteBaselineEngine runs the competitor quote baseline steps in order and keeps a trace of each.
type CompetitorQuoteBaselineEngine struct {
	Steps   []CompetitorQuoteBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteBaselineEngine) Compute(item *CompetitorQuoteBaseline) float64 {
	current := item.EffectiveValue()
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

func (c *CompetitorQuoteBaselineEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteBaselineEngine) EvaluateAll(items []*CompetitorQuoteBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteBaselineEngine(flagsValue *flags.Registry) *CompetitorQuoteBaselineEngine {
	return &CompetitorQuoteBaselineEngine{
		Steps: []CompetitorQuoteBaselineFactor{
			&MinimumCompetitorQuoteBaselineAdjuster{Minimum: 46.5},
			&FlaggedCompetitorQuoteBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-baseline-primary",
				Percent: -9.3,
			},
			&SourceCompetitorQuoteBaselineAdjuster{
				Factors: map[string]float64{"central": 1.23, "west": 1.1, "north": 1.11},
			},
			&CapCompetitorQuoteBaselineAdjuster{Cap: 14207.0},
			&RoundingCompetitorQuoteBaselineAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 50080.8,
	}
}

// CompetitorQuoteBaselineReport totals of competitor quote baselines by source.
type CompetitorQuoteBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteBaselineReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildCompetitorQuoteBaselineReport(title string, items []*CompetitorQuoteBaseline, clockValue clock.Clock) *CompetitorQuoteBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &CompetitorQuoteBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteBaselineCoordinator moves competitor quote baselines through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteBaselineCoordinator struct {
	Store     CompetitorQuoteBaselineStore
	Validator *CompetitorQuoteBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteBaselineEngine
}

func (c *CompetitorQuoteBaselineCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteBaselineCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote baseline %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteBaselineStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CompetitorQuoteBaselineCoordinator) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote baseline %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteBaselineStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteBaselineCoordinator) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote baseline %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteBaselineCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewCompetitorQuoteBaselineCoordinator(store CompetitorQuoteBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteBaselineCoordinator {
	return &CompetitorQuoteBaselineCoordinator{
		Store:     store,
		Validator: DefaultCompetitorQuoteBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteBaselineEngine(flagsValue),
	}
}

func CompetitorQuoteBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeCompetitorQuoteBaselineCode puts a competitor quote baseline code in its canonical CQB- form.
func NormalizeCompetitorQuoteBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQB-") {
		return clean
	}
	return fmt.Sprintf("CQB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCompetitorQuoteBaseline names the band a competitor quote baseline score falls in.
func ClassifyCompetitorQuoteBaseline(score float64) string {
	if score < 18.1 {
		return "low"
	}
	if score < 42.1 {
		return "high"
	}
	if score < 63.2 {
		return "elevated"
	}
	if score < 88.0 {
		return "medium"
	}
	return "minimal"
}

// CompetitorQuoteBaselineBudgetFit counts how many amounts fit in a budget of 97634.0, in order.
func CompetitorQuoteBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97634.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
