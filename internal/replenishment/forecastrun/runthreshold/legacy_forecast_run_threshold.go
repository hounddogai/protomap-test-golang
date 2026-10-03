// Package runthreshold holds the legacy forecast run threshold records of replenishment's forecast run work,
// and the rules, stores, and calculations around them.
package runthreshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyForecastRunThresholdStatus where a legacy forecast run threshold is in its life cycle.
type LegacyForecastRunThresholdStatus string

const (
	LegacyForecastRunThresholdStatusNew     LegacyForecastRunThresholdStatus = "new"
	LegacyForecastRunThresholdStatusQueued  LegacyForecastRunThresholdStatus = "queued"
	LegacyForecastRunThresholdStatusRunning LegacyForecastRunThresholdStatus = "running"
	LegacyForecastRunThresholdStatusDone    LegacyForecastRunThresholdStatus = "done"
	LegacyForecastRunThresholdStatusFailed  LegacyForecastRunThresholdStatus = "failed"
)

// LegacyForecastRunThreshold is a legacy forecast run threshold. Its code is unique within a tenant.
type LegacyForecastRunThreshold struct {
	Code      string
	Name      string
	GraceDays int
	Cost      float64
	Score     float64
	Ratio     float64
	Status    LegacyForecastRunThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyForecastRunThreshold) IsTerminal() bool {
	switch l.Status {
	case LegacyForecastRunThresholdStatusFailed:
		return true
	}
	return false
}

func (l *LegacyForecastRunThreshold) CanMoveTo(next LegacyForecastRunThresholdStatus) bool {
	switch l.Status {
	case LegacyForecastRunThresholdStatusNew:
		return next == LegacyForecastRunThresholdStatusFailed
	case LegacyForecastRunThresholdStatusQueued:
		switch next {
		case LegacyForecastRunThresholdStatusFailed:
			return true
		}
		return false
	case LegacyForecastRunThresholdStatusRunning:
		switch next {
		case LegacyForecastRunThresholdStatusDone:
			return true
		}
		return false
	case LegacyForecastRunThresholdStatusDone:
		switch next {
		case LegacyForecastRunThresholdStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyForecastRunThreshold) MoveTo(next LegacyForecastRunThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy forecast run threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyForecastRunThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LegacyForecastRunThreshold) AdjustedTotal() float64 {
	return math.Round(l.Ratio*l.Cost*100) / 100
}

func (l *LegacyForecastRunThreshold) Copy() *LegacyForecastRunThreshold {
	return &LegacyForecastRunThreshold{
		Code:      l.Code,
		Name:      l.Name,
		GraceDays: l.GraceDays,
		Cost:      l.Cost,
		Score:     l.Score,
		Ratio:     l.Ratio,
		Status:    l.Status,
	}
}

func (l *LegacyForecastRunThreshold) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyForecastRunThreshold starts a legacy forecast run threshold in status new.
func NewLegacyForecastRunThreshold(code string, name string) *LegacyForecastRunThreshold {
	return &LegacyForecastRunThreshold{
		Code:      code,
		Name:      name,
		GraceDays: 0,
		Cost:      0.0,
		Score:     0.0,
		Ratio:     0.0,
		Status:    LegacyForecastRunThresholdStatusNew,
	}
}

// LegacyForecastRunThresholdRule is a rule a legacy forecast run threshold must pass. Check returns its
// problems, or none.
type LegacyForecastRunThresholdRule interface {
	Check(item *LegacyForecastRunThreshold) []string
}

type LegacyForecastRunThresholdCostRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyForecastRunThresholdRule = (*LegacyForecastRunThresholdCostRangeRule)(nil)

func (l *LegacyForecastRunThresholdCostRangeRule) Check(item *LegacyForecastRunThreshold) []string {
	value := item.Cost
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyForecastRunThresholdRatioRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyForecastRunThresholdRule = (*LegacyForecastRunThresholdRatioRangeRule)(nil)

func (l *LegacyForecastRunThresholdRatioRangeRule) Check(item *LegacyForecastRunThreshold) []string {
	value := item.Ratio
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyForecastRunThresholdCodePrefixRule struct {
	Prefix string
}

var _ LegacyForecastRunThresholdRule = (*LegacyForecastRunThresholdCodePrefixRule)(nil)

func (l *LegacyForecastRunThresholdCodePrefixRule) Check(item *LegacyForecastRunThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LegacyForecastRunThresholdValidator runs every rule of a legacy forecast run threshold.
type LegacyForecastRunThresholdValidator struct {
	Rules []LegacyForecastRunThresholdRule
}

func (l *LegacyForecastRunThresholdValidator) Validate(item *LegacyForecastRunThreshold) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyForecastRunThresholdValidator) RequireValid(item *LegacyForecastRunThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyForecastRunThresholdValidator) ValidateAll(items []*LegacyForecastRunThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyForecastRunThresholdValidator() *LegacyForecastRunThresholdValidator {
	return &LegacyForecastRunThresholdValidator{
		Rules: []LegacyForecastRunThresholdRule{
			&LegacyForecastRunThresholdCostRangeRule{Min: 6.0, Max: 218.8},
			&LegacyForecastRunThresholdRatioRangeRule{Min: 7.6, Max: 1859.5},
			&LegacyForecastRunThresholdCodePrefixRule{Prefix: "X"},
		},
	}
}

// LegacyForecastRunThresholdStore keeps legacy forecast run thresholds by code.
type LegacyForecastRunThresholdStore interface {
	Find(code string) (*LegacyForecastRunThreshold, bool)
	Save(item *LegacyForecastRunThreshold)
	Remove(code string) bool
	List() []*LegacyForecastRunThreshold
}

// MemoryLegacyForecastRunThresholdStore keeps records in memory, in the order they were first saved.
type MemoryLegacyForecastRunThresholdStore struct {
	Items map[string]*LegacyForecastRunThreshold
	Order []string
}

var _ LegacyForecastRunThresholdStore = (*MemoryLegacyForecastRunThresholdStore)(nil)

func (m *MemoryLegacyForecastRunThresholdStore) Find(code string) (*LegacyForecastRunThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyForecastRunThresholdStore) Save(item *LegacyForecastRunThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyForecastRunThresholdStore) Remove(code string) bool {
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

func (m *MemoryLegacyForecastRunThresholdStore) List() []*LegacyForecastRunThreshold {
	out := []*LegacyForecastRunThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyForecastRunThresholdStore() LegacyForecastRunThresholdStore {
	return &MemoryLegacyForecastRunThresholdStore{
		Items: map[string]*LegacyForecastRunThreshold{},
		Order: []string{},
	}
}

// CachedLegacyForecastRunThresholdStore serves reads from a short-lived cache in front of another store.
type CachedLegacyForecastRunThresholdStore struct {
	Inner  LegacyForecastRunThresholdStore
	Cache  *cache.TTLCache[*LegacyForecastRunThreshold]
	Hits   int
	Misses int
}

var _ LegacyForecastRunThresholdStore = (*CachedLegacyForecastRunThresholdStore)(nil)

func (c *CachedLegacyForecastRunThresholdStore) Find(code string) (*LegacyForecastRunThreshold, bool) {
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

func (c *CachedLegacyForecastRunThresholdStore) Save(item *LegacyForecastRunThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyForecastRunThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyForecastRunThresholdStore) List() []*LegacyForecastRunThreshold {
	return c.Inner.List()
}

func NewCachedLegacyForecastRunThresholdStore(inner LegacyForecastRunThresholdStore, ttl int, clockValue clock.Clock) LegacyForecastRunThresholdStore {
	return &CachedLegacyForecastRunThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyForecastRunThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyForecastRunThresholdQuery selects legacy forecast run thresholds. Empty fields match all.
type LegacyForecastRunThresholdQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LegacyForecastRunThresholdQuery) Matches(item *LegacyForecastRunThreshold) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyForecastRunThresholdQuery) Apply(items []*LegacyForecastRunThreshold) []*LegacyForecastRunThreshold {
	matched := collections.Filter(items, func(candidate *LegacyForecastRunThreshold) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyForecastRunThresholds(store LegacyForecastRunThresholdStore, query *LegacyForecastRunThresholdQuery) []*LegacyForecastRunThreshold {
	return query.Apply(store.List())
}

// LegacyForecastRunThresholdFactor is one step of the legacy forecast run threshold calculation.
type LegacyForecastRunThresholdFactor interface {
	Describe() string
	Adjust(item *LegacyForecastRunThreshold, value float64) float64
}

type FlaggedLegacyForecastRunThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyForecastRunThresholdFactor = (*FlaggedLegacyForecastRunThresholdAdjuster)(nil)

func (f *FlaggedLegacyForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyForecastRunThresholdAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLegacyForecastRunThresholdAdjuster struct {
	Cap float64
}

var _ LegacyForecastRunThresholdFactor = (*CapLegacyForecastRunThresholdAdjuster)(nil)

func (c *CapLegacyForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyForecastRunThresholdAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLegacyForecastRunThresholdAdjuster struct {
	Minimum float64
}

var _ LegacyForecastRunThresholdFactor = (*MinimumLegacyForecastRunThresholdAdjuster)(nil)

func (m *MinimumLegacyForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyForecastRunThresholdAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingLegacyForecastRunThresholdAdjuster struct {
	Step float64
}

var _ LegacyForecastRunThresholdFactor = (*RoundingLegacyForecastRunThresholdAdjuster)(nil)

func (r *RoundingLegacyForecastRunThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyForecastRunThresholdAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameLegacyForecastRunThresholdAdjuster struct {
	Factors map[string]float64
}

var _ LegacyForecastRunThresholdFactor = (*NameLegacyForecastRunThresholdAdjuster)(nil)

func (n *NameLegacyForecastRunThresholdAdjuster) Describe() string {
	return "by name"
}

func (n *NameLegacyForecastRunThresholdAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LegacyForecastRunThresholdCostOffsetAdjuster struct {
	Weight float64
}

var _ LegacyForecastRunThresholdFactor = (*LegacyForecastRunThresholdCostOffsetAdjuster)(nil)

func (l *LegacyForecastRunThresholdCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", l.Weight)
}

func (l *LegacyForecastRunThresholdCostOffsetAdjuster) Adjust(item *LegacyForecastRunThreshold, value float64) float64 {
	return value + item.Cost*l.Weight
}

// LegacyForecastRunThresholdEngine runs the legacy forecast run threshold steps in order and keeps a trace of
// each.
type LegacyForecastRunThresholdEngine struct {
	Steps   []LegacyForecastRunThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyForecastRunThresholdEngine) Run(item *LegacyForecastRunThreshold) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyForecastRunThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyForecastRunThresholdEngine) EvaluateAll(items []*LegacyForecastRunThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyForecastRunThresholdEngine(flagsValue *flags.Registry) *LegacyForecastRunThresholdEngine {
	return &LegacyForecastRunThresholdEngine{
		Steps: []LegacyForecastRunThresholdFactor{
			&FlaggedLegacyForecastRunThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-forecast-run-threshold-rolling",
				Percent: -3.6,
			},
			&CapLegacyForecastRunThresholdAdjuster{Cap: 32663.0},
			&MinimumLegacyForecastRunThresholdAdjuster{Minimum: 19.5},
			&RoundingLegacyForecastRunThresholdAdjuster{Step: 1.0},
			&NameLegacyForecastRunThresholdAdjuster{Factors: map[string]float64{"north": 0.98, "central": 0.99}},
			&LegacyForecastRunThresholdCostOffsetAdjuster{Weight: 0.51},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 39065.2,
	}
}

// LegacyForecastRunThresholdView how screens and exports show a legacy forecast run threshold.
type LegacyForecastRunThresholdView struct {
	Code        string
	Name        string
	GraceDays   string
	Cost        string
	Score       string
	Ratio       string
	StatusLabel string
}

func ToLegacyForecastRunThresholdView(item *LegacyForecastRunThreshold) *LegacyForecastRunThresholdView {
	return &LegacyForecastRunThresholdView{
		Code:        text.Truncate(item.Code, 64),
		Name:        item.Name,
		GraceDays:   strconv.Itoa(item.GraceDays),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyForecastRunThresholdViews(items []*LegacyForecastRunThreshold) []*LegacyForecastRunThresholdView {
	views := []*LegacyForecastRunThresholdView{}
	for _, item := range items {
		views = append(views, ToLegacyForecastRunThresholdView(item))
	}
	return views
}

func SumLegacyForecastRunThresholdView(view *LegacyForecastRunThresholdView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedGraceDays) + parsedCost + parsedScore, nil
}

// LegacyForecastRunThresholdReport totals of legacy forecast run thresholds by name.
type LegacyForecastRunThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyForecastRunThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyForecastRunThresholdReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyForecastRunThresholdReport(title string, items []*LegacyForecastRunThreshold, clockValue clock.Clock) *LegacyForecastRunThresholdReport {
	groups := collections.GroupBy(items, func(entry *LegacyForecastRunThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyForecastRunThreshold) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyForecastRunThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyForecastRunThresholdDesk moves legacy forecast run thresholds through their life cycle and keeps a
// journal of what it did.
type LegacyForecastRunThresholdDesk struct {
	Store     LegacyForecastRunThresholdStore
	Validator *LegacyForecastRunThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyForecastRunThresholdEngine
}

func (l *LegacyForecastRunThresholdDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyForecastRunThresholdDesk) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run threshold %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyForecastRunThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LegacyForecastRunThresholdDesk) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy forecast run threshold %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyForecastRunThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LegacyForecastRunThresholdDesk) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy forecast run threshold %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyForecastRunThresholdDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyForecastRunThresholdDesk(store LegacyForecastRunThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyForecastRunThresholdDesk {
	return &LegacyForecastRunThresholdDesk{
		Store:     store,
		Validator: DefaultLegacyForecastRunThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyForecastRunThresholdEngine(flagsValue),
	}
}

// ClassifyLegacyForecastRunThreshold names the band a legacy forecast run threshold score falls in.
func ClassifyLegacyForecastRunThreshold(score float64) string {
	if score < 20.3 {
		return "high"
	}
	if score < 32.7 {
		return "elevated"
	}
	if score < 55.5 {
		return "minimal"
	}
	return "medium"
}

func LegacyForecastRunThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
