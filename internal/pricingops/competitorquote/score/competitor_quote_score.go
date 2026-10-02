// Package score holds the competitor quote score records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteScoreStatus where a competitor quote score is in its life cycle.
type CompetitorQuoteScoreStatus string

const (
	CompetitorQuoteScoreStatusOpen     CompetitorQuoteScoreStatus = "open"
	CompetitorQuoteScoreStatusInReview CompetitorQuoteScoreStatus = "in_review"
	CompetitorQuoteScoreStatusResolved CompetitorQuoteScoreStatus = "resolved"
	CompetitorQuoteScoreStatusReopened CompetitorQuoteScoreStatus = "reopened"
	CompetitorQuoteScoreStatusArchived CompetitorQuoteScoreStatus = "archived"
)

// CompetitorQuoteScore is the record of a competitor quote score and its current status.
type CompetitorQuoteScore struct {
	Code      string
	Label     string
	Aisle     string
	CreatedAt int
	Weight    float64
	Status    CompetitorQuoteScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteScore) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteScoreStatusArchived:
		return true
	}
	return false
}

func (c *CompetitorQuoteScore) CanMoveTo(next CompetitorQuoteScoreStatus) bool {
	switch c.Status {
	case CompetitorQuoteScoreStatusOpen:
		return next == CompetitorQuoteScoreStatusInReview || next == CompetitorQuoteScoreStatusResolved
	case CompetitorQuoteScoreStatusInReview:
		switch next {
		case CompetitorQuoteScoreStatusResolved, CompetitorQuoteScoreStatusReopened:
			return true
		}
		return false
	case CompetitorQuoteScoreStatusResolved:
		return next == CompetitorQuoteScoreStatusReopened
	case CompetitorQuoteScoreStatusReopened:
		return next == CompetitorQuoteScoreStatusArchived
	}
	return false
}

func (c *CompetitorQuoteScore) MoveTo(next CompetitorQuoteScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteScore) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CompetitorQuoteScore) AdjustedExposure() float64 {
	return math.Round((c.Weight+float64(c.CreatedAt))*100) / 100
}

func (c *CompetitorQuoteScore) Copy() *CompetitorQuoteScore {
	return &CompetitorQuoteScore{
		Code:      c.Code,
		Label:     c.Label,
		Aisle:     c.Aisle,
		CreatedAt: c.CreatedAt,
		Weight:    c.Weight,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteScore) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCompetitorQuoteScore starts a competitor quote score in status open.
func NewCompetitorQuoteScore(code string, label string) *CompetitorQuoteScore {
	return &CompetitorQuoteScore{
		Code:      code,
		Label:     label,
		Aisle:     "",
		CreatedAt: 0,
		Weight:    0.0,
		Status:    CompetitorQuoteScoreStatusOpen,
	}
}

// CompetitorQuoteScoreRule is a rule a competitor quote score must pass. Check returns its problems, or none.
type CompetitorQuoteScoreRule interface {
	Check(item *CompetitorQuoteScore) []string
}

type CompetitorQuoteScoreCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteScoreRule = (*CompetitorQuoteScoreCreatedAtRangeRule)(nil)

func (c *CompetitorQuoteScoreCreatedAtRangeRule) Check(item *CompetitorQuoteScore) []string {
	value := item.CreatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteScoreAllowedLabelRule struct {
	Allowed []string
}

var _ CompetitorQuoteScoreRule = (*CompetitorQuoteScoreAllowedLabelRule)(nil)

func (c *CompetitorQuoteScoreAllowedLabelRule) Check(item *CompetitorQuoteScore) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type CompetitorQuoteScoreRequiredLabelRule struct {
	Message string
}

var _ CompetitorQuoteScoreRule = (*CompetitorQuoteScoreRequiredLabelRule)(nil)

func (c *CompetitorQuoteScoreRequiredLabelRule) Check(item *CompetitorQuoteScore) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CompetitorQuoteScoreValidator runs every rule of a competitor quote score.
type CompetitorQuoteScoreValidator struct {
	Rules []CompetitorQuoteScoreRule
}

func (c *CompetitorQuoteScoreValidator) Validate(item *CompetitorQuoteScore) []string {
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

func (c *CompetitorQuoteScoreValidator) RequireValid(item *CompetitorQuoteScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteScoreValidator) ValidateAll(items []*CompetitorQuoteScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteScoreValidator() *CompetitorQuoteScoreValidator {
	return &CompetitorQuoteScoreValidator{
		Rules: []CompetitorQuoteScoreRule{
			&CompetitorQuoteScoreCreatedAtRangeRule{Min: 32, Max: 86400},
			&CompetitorQuoteScoreAllowedLabelRule{Allowed: []string{"batched"}},
			&CompetitorQuoteScoreRequiredLabelRule{Message: "competitor quote score needs an entry"},
		},
	}
}

// CompetitorQuoteScoreStore keeps competitor quote scores by code.
type CompetitorQuoteScoreStore interface {
	Find(code string) (*CompetitorQuoteScore, bool)
	Save(item *CompetitorQuoteScore)
	Remove(code string) bool
	List() []*CompetitorQuoteScore
}

// MemoryCompetitorQuoteScoreStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteScoreStore struct {
	Items map[string]*CompetitorQuoteScore
	Order []string
}

var _ CompetitorQuoteScoreStore = (*MemoryCompetitorQuoteScoreStore)(nil)

func (m *MemoryCompetitorQuoteScoreStore) Find(code string) (*CompetitorQuoteScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteScoreStore) Save(item *CompetitorQuoteScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteScoreStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteScoreStore) List() []*CompetitorQuoteScore {
	out := []*CompetitorQuoteScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteScoreStore() CompetitorQuoteScoreStore {
	return &MemoryCompetitorQuoteScoreStore{Items: map[string]*CompetitorQuoteScore{}, Order: []string{}}
}

// CachedCompetitorQuoteScoreStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteScoreStore struct {
	Inner  CompetitorQuoteScoreStore
	Cache  *cache.TTLCache[*CompetitorQuoteScore]
	Hits   int
	Misses int
}

var _ CompetitorQuoteScoreStore = (*CachedCompetitorQuoteScoreStore)(nil)

func (c *CachedCompetitorQuoteScoreStore) Find(code string) (*CompetitorQuoteScore, bool) {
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

func (c *CachedCompetitorQuoteScoreStore) Save(item *CompetitorQuoteScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteScoreStore) List() []*CompetitorQuoteScore {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteScoreStore(inner CompetitorQuoteScoreStore, ttl int, clockValue clock.Clock) CompetitorQuoteScoreStore {
	return &CachedCompetitorQuoteScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteScoreQuery selects competitor quote scores. Empty fields match all.
type CompetitorQuoteScoreQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteScoreQuery) Matches(item *CompetitorQuoteScore) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteScoreQuery) Apply(items []*CompetitorQuoteScore) []*CompetitorQuoteScore {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteScore) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteScores(store CompetitorQuoteScoreStore, query *CompetitorQuoteScoreQuery) []*CompetitorQuoteScore {
	return query.Apply(store.List())
}

// CompetitorQuoteScoreAdjuster is one step of the competitor quote score calculation.
type CompetitorQuoteScoreAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteScore, value float64) float64
}

type PercentCompetitorQuoteScoreAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteScoreAdjuster = (*PercentCompetitorQuoteScoreAdjuster)(nil)

func (p *PercentCompetitorQuoteScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteScoreAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelCompetitorQuoteScoreAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteScoreAdjuster = (*LabelCompetitorQuoteScoreAdjuster)(nil)

func (l *LabelCompetitorQuoteScoreAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCompetitorQuoteScoreAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CompetitorQuoteScoreCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteScoreAdjuster = (*CompetitorQuoteScoreCreatedAtOffsetAdjuster)(nil)

func (c *CompetitorQuoteScoreCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", c.Weight)
}

func (c *CompetitorQuoteScoreCreatedAtOffsetAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	return value + float64(item.CreatedAt)*c.Weight
}

type RoundingCompetitorQuoteScoreAdjuster struct {
	Step float64
}

var _ CompetitorQuoteScoreAdjuster = (*RoundingCompetitorQuoteScoreAdjuster)(nil)

func (r *RoundingCompetitorQuoteScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteScoreAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedCompetitorQuoteScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteScoreAdjuster = (*FlaggedCompetitorQuoteScoreAdjuster)(nil)

func (f *FlaggedCompetitorQuoteScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteScoreAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCompetitorQuoteScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteScoreAdjuster = (*TieredCompetitorQuoteScoreAdjuster)(nil)

func (tcqsa *TieredCompetitorQuoteScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqsa.Bounds))
}

func (tcqsa *TieredCompetitorQuoteScoreAdjuster) Adjust(item *CompetitorQuoteScore, value float64) float64 {
	for index := range len(tcqsa.Bounds) {
		if value <= tcqsa.Bounds[index] && index < len(tcqsa.Rates) {
			return value * tcqsa.Rates[index]
		}
	}
	return value
}

// CompetitorQuoteScoreEngine runs the competitor quote score steps in order and keeps a trace of each.
type CompetitorQuoteScoreEngine struct {
	Steps   []CompetitorQuoteScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteScoreEngine) Evaluate(item *CompetitorQuoteScore) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteScoreEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteScoreEngine) EvaluateAll(items []*CompetitorQuoteScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCompetitorQuoteScoreEngine(flagsValue *flags.Registry) *CompetitorQuoteScoreEngine {
	return &CompetitorQuoteScoreEngine{
		Steps: []CompetitorQuoteScoreAdjuster{
			&PercentCompetitorQuoteScoreAdjuster{Percent: -14.9},
			&LabelCompetitorQuoteScoreAdjuster{Factors: map[string]float64{"retail": 1.18, "east": 1.26}},
			&CompetitorQuoteScoreCreatedAtOffsetAdjuster{Weight: 1.77},
			&RoundingCompetitorQuoteScoreAdjuster{Step: 5.0},
			&FlaggedCompetitorQuoteScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-score-manual",
				Percent: 6.7,
			},
			&TieredCompetitorQuoteScoreAdjuster{
				Bounds: []float64{532.0, 2977.0, 3263.0, 3320.0},
				Rates:  []float64{0.81, 0.81, 1.18, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 70959.5,
	}
}

// CompetitorQuoteScoreReport totals of competitor quote scores by label.
type CompetitorQuoteScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteScoreReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCompetitorQuoteScoreReport(title string, items []*CompetitorQuoteScore, clockValue clock.Clock) *CompetitorQuoteScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &CompetitorQuoteScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteScoreWorkflow moves competitor quote scores through their life cycle and keeps a journal of
// what it did.
type CompetitorQuoteScoreWorkflow struct {
	Store     CompetitorQuoteScoreStore
	Validator *CompetitorQuoteScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteScoreEngine
}

func (c *CompetitorQuoteScoreWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteScoreWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote score %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteScoreStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CompetitorQuoteScoreWorkflow) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote score %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteScoreStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteScoreWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote score %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteScoreWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewCompetitorQuoteScoreWorkflow(store CompetitorQuoteScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteScoreWorkflow {
	return &CompetitorQuoteScoreWorkflow{
		Store:     store,
		Validator: DefaultCompetitorQuoteScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteScoreEngine(flagsValue),
	}
}

func MergeCompetitorQuoteScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCompetitorQuoteScore runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteScore() int {
	policy := retry.DefaultPolicy("competitor-quote-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// CompetitorQuoteScoreBudgetFit counts how many amounts fit in a budget of 69824.0, in order.
func CompetitorQuoteScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69824.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
