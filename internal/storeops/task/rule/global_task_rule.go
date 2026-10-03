// Package rule holds the global task rule records of storeops's task work, and the rules, stores, and
// calculations around them.
package rule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalTaskRuleStatus where a global task rule is in its life cycle.
type GlobalTaskRuleStatus string

const (
	GlobalTaskRuleStatusNew     GlobalTaskRuleStatus = "new"
	GlobalTaskRuleStatusQueued  GlobalTaskRuleStatus = "queued"
	GlobalTaskRuleStatusRunning GlobalTaskRuleStatus = "running"
	GlobalTaskRuleStatusDone    GlobalTaskRuleStatus = "done"
	GlobalTaskRuleStatusFailed  GlobalTaskRuleStatus = "failed"
)

// GlobalTaskRule is a global task rule as the task team keeps it.
type GlobalTaskRule struct {
	Code      string
	Label     string
	Checksum  string
	Pinned    bool
	Rate      float64
	GraceDays int
	Margin    float64
	Approved  bool
	Status    GlobalTaskRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalTaskRule) IsTerminal() bool {
	switch g.Status {
	case GlobalTaskRuleStatusFailed:
		return true
	}
	return false
}

func (g *GlobalTaskRule) CanMoveTo(next GlobalTaskRuleStatus) bool {
	switch g.Status {
	case GlobalTaskRuleStatusNew:
		return next == GlobalTaskRuleStatusQueued || next == GlobalTaskRuleStatusDone
	case GlobalTaskRuleStatusQueued:
		return next == GlobalTaskRuleStatusRunning || next == GlobalTaskRuleStatusFailed
	case GlobalTaskRuleStatusRunning:
		switch next {
		case GlobalTaskRuleStatusDone, GlobalTaskRuleStatusFailed:
			return true
		}
		return false
	case GlobalTaskRuleStatusDone:
		return next == GlobalTaskRuleStatusFailed
	}
	return false
}

func (g *GlobalTaskRule) MoveTo(next GlobalTaskRuleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global task rule %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalTaskRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Label)
}

func (g *GlobalTaskRule) AdjustedExposure() float64 {
	return math.Round((g.Margin-g.Rate)*100) / 100
}

func (g *GlobalTaskRule) Copy() *GlobalTaskRule {
	return &GlobalTaskRule{
		Code:      g.Code,
		Label:     g.Label,
		Checksum:  g.Checksum,
		Pinned:    g.Pinned,
		Rate:      g.Rate,
		GraceDays: g.GraceDays,
		Margin:    g.Margin,
		Approved:  g.Approved,
		Status:    g.Status,
	}
}

func (g *GlobalTaskRule) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalTaskRule starts a global task rule in status new.
func NewGlobalTaskRule(code string, label string) *GlobalTaskRule {
	return &GlobalTaskRule{
		Code:      code,
		Label:     label,
		Checksum:  "",
		Pinned:    false,
		Rate:      0.0,
		GraceDays: 0,
		Margin:    0.0,
		Approved:  false,
		Status:    GlobalTaskRuleStatusNew,
	}
}

// GlobalTaskRuleRule is a rule a global task rule must pass. Check returns its problems, or none.
type GlobalTaskRuleRule interface {
	Check(item *GlobalTaskRule) []string
}

type GlobalTaskRuleGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ GlobalTaskRuleRule = (*GlobalTaskRuleGraceDaysRangeRule)(nil)

func (g *GlobalTaskRuleGraceDaysRangeRule) Check(item *GlobalTaskRule) []string {
	value := item.GraceDays
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalTaskRuleRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalTaskRuleRule = (*GlobalTaskRuleRateRangeRule)(nil)

func (g *GlobalTaskRuleRateRangeRule) Check(item *GlobalTaskRule) []string {
	value := item.Rate
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalTaskRuleCodePrefixRule struct {
	Prefix string
}

var _ GlobalTaskRuleRule = (*GlobalTaskRuleCodePrefixRule)(nil)

func (g *GlobalTaskRuleCodePrefixRule) Check(item *GlobalTaskRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalTaskRuleValidator runs every rule of a global task rule.
type GlobalTaskRuleValidator struct {
	Rules []GlobalTaskRuleRule
}

func (g *GlobalTaskRuleValidator) Validate(item *GlobalTaskRule) []string {
	problems := []string{}
	for _, ruleValue := range g.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (g *GlobalTaskRuleValidator) RequireValid(item *GlobalTaskRule) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalTaskRuleValidator) ValidateAll(items []*GlobalTaskRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalTaskRuleValidator() *GlobalTaskRuleValidator {
	return &GlobalTaskRuleValidator{
		Rules: []GlobalTaskRuleRule{
			&GlobalTaskRuleGraceDaysRangeRule{Min: 16, Max: 16},
			&GlobalTaskRuleRateRangeRule{Min: 4.6, Max: 4073.4},
			&GlobalTaskRuleCodePrefixRule{Prefix: "Q"},
		},
	}
}

// GlobalTaskRuleStore keeps global task rules by code.
type GlobalTaskRuleStore interface {
	Find(code string) (*GlobalTaskRule, bool)
	Save(item *GlobalTaskRule)
	Remove(code string) bool
	List() []*GlobalTaskRule
}

// MemoryGlobalTaskRuleStore keeps records in memory, in the order they were first saved.
type MemoryGlobalTaskRuleStore struct {
	Items map[string]*GlobalTaskRule
	Order []string
}

var _ GlobalTaskRuleStore = (*MemoryGlobalTaskRuleStore)(nil)

func (m *MemoryGlobalTaskRuleStore) Find(code string) (*GlobalTaskRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalTaskRuleStore) Save(item *GlobalTaskRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalTaskRuleStore) Remove(code string) bool {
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

func (m *MemoryGlobalTaskRuleStore) List() []*GlobalTaskRule {
	out := []*GlobalTaskRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalTaskRuleStore() GlobalTaskRuleStore {
	return &MemoryGlobalTaskRuleStore{Items: map[string]*GlobalTaskRule{}, Order: []string{}}
}

// CachedGlobalTaskRuleStore serves reads from a short-lived cache in front of another store.
type CachedGlobalTaskRuleStore struct {
	Inner  GlobalTaskRuleStore
	Cache  *cache.TTLCache[*GlobalTaskRule]
	Hits   int
	Misses int
}

var _ GlobalTaskRuleStore = (*CachedGlobalTaskRuleStore)(nil)

func (c *CachedGlobalTaskRuleStore) Find(code string) (*GlobalTaskRule, bool) {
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

func (c *CachedGlobalTaskRuleStore) Save(item *GlobalTaskRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalTaskRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalTaskRuleStore) List() []*GlobalTaskRule {
	return c.Inner.List()
}

func NewCachedGlobalTaskRuleStore(inner GlobalTaskRuleStore, ttl int, clockValue clock.Clock) GlobalTaskRuleStore {
	return &CachedGlobalTaskRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalTaskRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalTaskRuleQuery selects global task rules. Empty fields match all.
type GlobalTaskRuleQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (g *GlobalTaskRuleQuery) Matches(item *GlobalTaskRule) bool {
	if g.Label != "" && text.Normalize(item.Label) != text.Normalize(g.Label) {
		return false
	}
	if item.Rate < g.MinRate {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalTaskRuleQuery) Apply(items []*GlobalTaskRule) []*GlobalTaskRule {
	matched := collections.Filter(items, func(candidate *GlobalTaskRule) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalTaskRules(store GlobalTaskRuleStore, query *GlobalTaskRuleQuery) []*GlobalTaskRule {
	return query.Apply(store.List())
}

// GlobalTaskRuleFactor is one step of the global task rule calculation.
type GlobalTaskRuleFactor interface {
	Describe() string
	Adjust(item *GlobalTaskRule, value float64) float64
}

type GlobalTaskRuleRateOffsetAdjuster struct {
	Weight float64
}

var _ GlobalTaskRuleFactor = (*GlobalTaskRuleRateOffsetAdjuster)(nil)

func (g *GlobalTaskRuleRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", g.Weight)
}

func (g *GlobalTaskRuleRateOffsetAdjuster) Adjust(item *GlobalTaskRule, value float64) float64 {
	return value + item.Rate*g.Weight
}

type MinimumGlobalTaskRuleAdjuster struct {
	Minimum float64
}

var _ GlobalTaskRuleFactor = (*MinimumGlobalTaskRuleAdjuster)(nil)

func (m *MinimumGlobalTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalTaskRuleAdjuster) Adjust(item *GlobalTaskRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredGlobalTaskRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalTaskRuleFactor = (*TieredGlobalTaskRuleAdjuster)(nil)

func (tgtra *TieredGlobalTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgtra.Bounds))
}

func (tgtra *TieredGlobalTaskRuleAdjuster) Adjust(item *GlobalTaskRule, value float64) float64 {
	for index := range len(tgtra.Bounds) {
		if value <= tgtra.Bounds[index] && index < len(tgtra.Rates) {
			return value * tgtra.Rates[index]
		}
	}
	return value
}

type FlaggedGlobalTaskRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalTaskRuleFactor = (*FlaggedGlobalTaskRuleAdjuster)(nil)

func (f *FlaggedGlobalTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalTaskRuleAdjuster) Adjust(item *GlobalTaskRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalTaskRuleEngine runs the global task rule steps in order and keeps a trace of each.
type GlobalTaskRuleEngine struct {
	Steps   []GlobalTaskRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalTaskRuleEngine) Price(item *GlobalTaskRule) float64 {
	current := item.AdjustedExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalTaskRuleEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalTaskRuleEngine) EvaluateAll(items []*GlobalTaskRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalTaskRuleEngine(flagsValue *flags.Registry) *GlobalTaskRuleEngine {
	return &GlobalTaskRuleEngine{
		Steps: []GlobalTaskRuleFactor{
			&GlobalTaskRuleRateOffsetAdjuster{Weight: 1.65},
			&MinimumGlobalTaskRuleAdjuster{Minimum: 49.7},
			&TieredGlobalTaskRuleAdjuster{
				Bounds: []float64{4633.0, 4830.0, 6187.0, 8179.0},
				Rates:  []float64{0.96, 1.08, 0.83, 0.82},
			},
			&FlaggedGlobalTaskRuleAdjuster{Flags: flagsValue, Flag: "global-task-rule-seasonal", Percent: -4.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 76167.9,
	}
}

// GlobalTaskRuleView how screens and exports show a global task rule.
type GlobalTaskRuleView struct {
	CodeText     string
	Label        string
	ChecksumText string
	Pinned       string
	RateText     string
	GraceDays    string
	Margin       string
	ApprovedText string
	StatusLabel  string
}

func ToGlobalTaskRuleView(item *GlobalTaskRule) *GlobalTaskRuleView {
	return &GlobalTaskRuleView{
		CodeText:     text.Truncate(item.Code, 40),
		Label:        item.Label,
		ChecksumText: item.Checksum,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalTaskRuleViews(items []*GlobalTaskRule) []*GlobalTaskRuleView {
	views := []*GlobalTaskRuleView{}
	for _, item := range items {
		views = append(views, ToGlobalTaskRuleView(item))
	}
	return views
}

func SumGlobalTaskRuleView(view *GlobalTaskRuleView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedRate + float64(parsedGraceDays) + parsedMargin, nil
}

// GlobalTaskRuleCoordinator moves global task rules through their life cycle and keeps a journal of what it
// did.
type GlobalTaskRuleCoordinator struct {
	Store     GlobalTaskRuleStore
	Validator *GlobalTaskRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalTaskRuleEngine
}

func (g *GlobalTaskRuleCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalTaskRuleCoordinator) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global task rule %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalTaskRuleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalTaskRuleCoordinator) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global task rule %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalTaskRuleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalTaskRuleCoordinator) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global task rule %v not found", code)
	}
	result := g.Engine.Price(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalTaskRuleCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalTaskRuleCoordinator(store GlobalTaskRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalTaskRuleCoordinator {
	return &GlobalTaskRuleCoordinator{
		Store:     store,
		Validator: DefaultGlobalTaskRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalTaskRuleEngine(flagsValue),
	}
}

func GlobalTaskRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// GlobalTaskRuleBudgetFit counts how many amounts fit in a budget of 15741.0, in order.
func GlobalTaskRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15741.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeGlobalTaskRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
