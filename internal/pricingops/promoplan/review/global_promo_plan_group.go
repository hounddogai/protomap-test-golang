package review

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

// GlobalPromoPlanGroupStatus where a global promo plan group is in its life cycle.
type GlobalPromoPlanGroupStatus string

const (
	GlobalPromoPlanGroupStatusOpen     GlobalPromoPlanGroupStatus = "open"
	GlobalPromoPlanGroupStatusInReview GlobalPromoPlanGroupStatus = "in_review"
	GlobalPromoPlanGroupStatusResolved GlobalPromoPlanGroupStatus = "resolved"
	GlobalPromoPlanGroupStatusReopened GlobalPromoPlanGroupStatus = "reopened"
	GlobalPromoPlanGroupStatusArchived GlobalPromoPlanGroupStatus = "archived"
)

// GlobalPromoPlanGroup is one global promo plan group, with what the planners need to act on it.
type GlobalPromoPlanGroup struct {
	Code         string
	Label        string
	LeadTimeDays int
	Checksum     string
	Quantity     int
	Source       string
	Locale       string
	Channel      string
	Title        string
	UnitPrice    float64
	Ceiling      float64
	Status       GlobalPromoPlanGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPromoPlanGroup) IsTerminal() bool {
	switch g.Status {
	case GlobalPromoPlanGroupStatusArchived:
		return true
	}
	return false
}

func (g *GlobalPromoPlanGroup) CanMoveTo(next GlobalPromoPlanGroupStatus) bool {
	switch g.Status {
	case GlobalPromoPlanGroupStatusOpen:
		switch next {
		case GlobalPromoPlanGroupStatusResolved, GlobalPromoPlanGroupStatusReopened:
			return true
		}
		return false
	case GlobalPromoPlanGroupStatusInReview:
		return next == GlobalPromoPlanGroupStatusArchived
	case GlobalPromoPlanGroupStatusResolved:
		switch next {
		case GlobalPromoPlanGroupStatusReopened, GlobalPromoPlanGroupStatusArchived:
			return true
		}
		return false
	case GlobalPromoPlanGroupStatusReopened:
		return next == GlobalPromoPlanGroupStatusArchived
	}
	return false
}

func (g *GlobalPromoPlanGroup) MoveTo(next GlobalPromoPlanGroupStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global promo plan group %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalPromoPlanGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global promo plan group", g.Code)
}

func (g *GlobalPromoPlanGroup) EffectiveLoad() float64 {
	return math.Round((g.UnitPrice-float64(g.Quantity))*100) / 100
}

func (g *GlobalPromoPlanGroup) Copy() *GlobalPromoPlanGroup {
	return &GlobalPromoPlanGroup{
		Code:         g.Code,
		Label:        g.Label,
		LeadTimeDays: g.LeadTimeDays,
		Checksum:     g.Checksum,
		Quantity:     g.Quantity,
		Source:       g.Source,
		Locale:       g.Locale,
		Channel:      g.Channel,
		Title:        g.Title,
		UnitPrice:    g.UnitPrice,
		Ceiling:      g.Ceiling,
		Status:       g.Status,
	}
}

func (g *GlobalPromoPlanGroup) GroupKey() string {
	return text.Normalize(g.Source)
}

// NewGlobalPromoPlanGroup starts a global promo plan group in status open.
func NewGlobalPromoPlanGroup(code string, label string) *GlobalPromoPlanGroup {
	return &GlobalPromoPlanGroup{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Checksum:     "",
		Quantity:     0,
		Source:       "",
		Locale:       "",
		Channel:      "",
		Title:        "",
		UnitPrice:    0.0,
		Ceiling:      0.0,
		Status:       GlobalPromoPlanGroupStatusOpen,
	}
}

// GlobalPromoPlanGroupRule is a rule a global promo plan group must pass. Check returns its problems, or
// none.
type GlobalPromoPlanGroupRule interface {
	Check(item *GlobalPromoPlanGroup) []string
}

type GlobalPromoPlanGroupUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupUnitPriceRangeRule)(nil)

func (g *GlobalPromoPlanGroupUnitPriceRangeRule) Check(item *GlobalPromoPlanGroup) []string {
	value := item.UnitPrice
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalPromoPlanGroupRequiredSourceRule struct {
	Message string
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupRequiredSourceRule)(nil)

func (g *GlobalPromoPlanGroupRequiredSourceRule) Check(item *GlobalPromoPlanGroup) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPromoPlanGroupChecksumLengthRule struct {
	MaxLength int
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupChecksumLengthRule)(nil)

func (g *GlobalPromoPlanGroupChecksumLengthRule) Check(item *GlobalPromoPlanGroup) []string {
	size := len(item.Checksum)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalPromoPlanGroupRequiredLabelRule struct {
	Message string
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupRequiredLabelRule)(nil)

func (g *GlobalPromoPlanGroupRequiredLabelRule) Check(item *GlobalPromoPlanGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPromoPlanGroupQuantityRangeRule struct {
	Min int
	Max int
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupQuantityRangeRule)(nil)

func (g *GlobalPromoPlanGroupQuantityRangeRule) Check(item *GlobalPromoPlanGroup) []string {
	value := item.Quantity
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalPromoPlanGroupLabelLengthRule struct {
	MaxLength int
}

var _ GlobalPromoPlanGroupRule = (*GlobalPromoPlanGroupLabelLengthRule)(nil)

func (g *GlobalPromoPlanGroupLabelLengthRule) Check(item *GlobalPromoPlanGroup) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalPromoPlanGroupValidator runs every rule of a global promo plan group.
type GlobalPromoPlanGroupValidator struct {
	Rules []GlobalPromoPlanGroupRule
}

func (g *GlobalPromoPlanGroupValidator) Validate(item *GlobalPromoPlanGroup) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalPromoPlanGroupValidator) RequireValid(item *GlobalPromoPlanGroup) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalPromoPlanGroupValidator) ValidateAll(items []*GlobalPromoPlanGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalPromoPlanGroupValidator() *GlobalPromoPlanGroupValidator {
	return &GlobalPromoPlanGroupValidator{
		Rules: []GlobalPromoPlanGroupRule{
			&GlobalPromoPlanGroupUnitPriceRangeRule{Min: 6.6, Max: 4848.9},
			&GlobalPromoPlanGroupRequiredSourceRule{Message: "global promo plan group needs this field"},
			&GlobalPromoPlanGroupChecksumLengthRule{MaxLength: 3600},
			&GlobalPromoPlanGroupRequiredLabelRule{Message: "global promo plan group needs this field"},
			&GlobalPromoPlanGroupQuantityRangeRule{Min: 16, Max: 120},
			&GlobalPromoPlanGroupLabelLengthRule{MaxLength: 86400},
		},
	}
}

// GlobalPromoPlanGroupStore keeps global promo plan groups by code.
type GlobalPromoPlanGroupStore interface {
	Find(code string) (*GlobalPromoPlanGroup, bool)
	Save(item *GlobalPromoPlanGroup)
	Remove(code string) bool
	List() []*GlobalPromoPlanGroup
}

// MemoryGlobalPromoPlanGroupStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPromoPlanGroupStore struct {
	Items map[string]*GlobalPromoPlanGroup
	Order []string
}

var _ GlobalPromoPlanGroupStore = (*MemoryGlobalPromoPlanGroupStore)(nil)

func (m *MemoryGlobalPromoPlanGroupStore) Find(code string) (*GlobalPromoPlanGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPromoPlanGroupStore) Save(item *GlobalPromoPlanGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPromoPlanGroupStore) Remove(code string) bool {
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

func (m *MemoryGlobalPromoPlanGroupStore) List() []*GlobalPromoPlanGroup {
	out := []*GlobalPromoPlanGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPromoPlanGroupStore() GlobalPromoPlanGroupStore {
	return &MemoryGlobalPromoPlanGroupStore{Items: map[string]*GlobalPromoPlanGroup{}, Order: []string{}}
}

// CachedGlobalPromoPlanGroupStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPromoPlanGroupStore struct {
	Inner  GlobalPromoPlanGroupStore
	Cache  *cache.TTLCache[*GlobalPromoPlanGroup]
	Hits   int
	Misses int
}

var _ GlobalPromoPlanGroupStore = (*CachedGlobalPromoPlanGroupStore)(nil)

func (c *CachedGlobalPromoPlanGroupStore) Find(code string) (*GlobalPromoPlanGroup, bool) {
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

func (c *CachedGlobalPromoPlanGroupStore) Save(item *GlobalPromoPlanGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPromoPlanGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPromoPlanGroupStore) List() []*GlobalPromoPlanGroup {
	return c.Inner.List()
}

func NewCachedGlobalPromoPlanGroupStore(inner GlobalPromoPlanGroupStore, ttl int, clockValue clock.Clock) GlobalPromoPlanGroupStore {
	return &CachedGlobalPromoPlanGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPromoPlanGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPromoPlanGroupQuery selects global promo plan groups. Empty fields match all.
type GlobalPromoPlanGroupQuery struct {
	Source       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (g *GlobalPromoPlanGroupQuery) Matches(item *GlobalPromoPlanGroup) bool {
	if g.Source != "" && text.Normalize(item.Source) != text.Normalize(g.Source) {
		return false
	}
	if item.UnitPrice < g.MinUnitPrice {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPromoPlanGroupQuery) Apply(items []*GlobalPromoPlanGroup) []*GlobalPromoPlanGroup {
	matched := collections.Filter(items, func(candidate *GlobalPromoPlanGroup) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPromoPlanGroups(store GlobalPromoPlanGroupStore, query *GlobalPromoPlanGroupQuery) []*GlobalPromoPlanGroup {
	return query.Apply(store.List())
}

// GlobalPromoPlanGroupAdjuster is one step of the global promo plan group calculation.
type GlobalPromoPlanGroupAdjuster interface {
	Describe() string
	Adjust(item *GlobalPromoPlanGroup, value float64) float64
}

type TieredGlobalPromoPlanGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalPromoPlanGroupAdjuster = (*TieredGlobalPromoPlanGroupAdjuster)(nil)

func (tgppga *TieredGlobalPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgppga.Bounds))
}

func (tgppga *TieredGlobalPromoPlanGroupAdjuster) Adjust(item *GlobalPromoPlanGroup, value float64) float64 {
	for index := range len(tgppga.Bounds) {
		if value <= tgppga.Bounds[index] && index < len(tgppga.Rates) {
			return value * tgppga.Rates[index]
		}
	}
	return value
}

type FlaggedGlobalPromoPlanGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalPromoPlanGroupAdjuster = (*FlaggedGlobalPromoPlanGroupAdjuster)(nil)

func (f *FlaggedGlobalPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalPromoPlanGroupAdjuster) Adjust(item *GlobalPromoPlanGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceGlobalPromoPlanGroupAdjuster struct {
	Factors map[string]float64
}

var _ GlobalPromoPlanGroupAdjuster = (*SourceGlobalPromoPlanGroupAdjuster)(nil)

func (s *SourceGlobalPromoPlanGroupAdjuster) Describe() string {
	return "by source"
}

func (s *SourceGlobalPromoPlanGroupAdjuster) Adjust(item *GlobalPromoPlanGroup, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentGlobalPromoPlanGroupAdjuster struct {
	Percent float64
}

var _ GlobalPromoPlanGroupAdjuster = (*PercentGlobalPromoPlanGroupAdjuster)(nil)

func (p *PercentGlobalPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalPromoPlanGroupAdjuster) Adjust(item *GlobalPromoPlanGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingGlobalPromoPlanGroupAdjuster struct {
	Step float64
}

var _ GlobalPromoPlanGroupAdjuster = (*RoundingGlobalPromoPlanGroupAdjuster)(nil)

func (r *RoundingGlobalPromoPlanGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalPromoPlanGroupAdjuster) Adjust(item *GlobalPromoPlanGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalPromoPlanGroupEngine runs the global promo plan group steps in order and keeps a trace of each.
type GlobalPromoPlanGroupEngine struct {
	Steps   []GlobalPromoPlanGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalPromoPlanGroupEngine) Evaluate(item *GlobalPromoPlanGroup) float64 {
	current := item.EffectiveLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalPromoPlanGroupEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalPromoPlanGroupEngine) EvaluateAll(items []*GlobalPromoPlanGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalPromoPlanGroupEngine(flagsValue *flags.Registry) *GlobalPromoPlanGroupEngine {
	return &GlobalPromoPlanGroupEngine{
		Steps: []GlobalPromoPlanGroupAdjuster{
			&TieredGlobalPromoPlanGroupAdjuster{Bounds: []float64{2550.0, 7826.0}, Rates: []float64{1.12, 0.96}},
			&FlaggedGlobalPromoPlanGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "global-promo-plan-group-fallback",
				Percent: 6.2,
			},
			&SourceGlobalPromoPlanGroupAdjuster{Factors: map[string]float64{"central": 1.26}},
			&PercentGlobalPromoPlanGroupAdjuster{Percent: -9.1},
			&RoundingGlobalPromoPlanGroupAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 50666.0,
	}
}

// GlobalPromoPlanGroupReport totals of global promo plan groups by source.
type GlobalPromoPlanGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalPromoPlanGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalPromoPlanGroupReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalPromoPlanGroupReport(title string, items []*GlobalPromoPlanGroup, clockValue clock.Clock) *GlobalPromoPlanGroupReport {
	groups := collections.GroupBy(items, func(entry *GlobalPromoPlanGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalPromoPlanGroup) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalPromoPlanGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalPromoPlanGroupCoordinator moves global promo plan groups through their life cycle and keeps a journal
// of what it did.
type GlobalPromoPlanGroupCoordinator struct {
	Store     GlobalPromoPlanGroupStore
	Validator *GlobalPromoPlanGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalPromoPlanGroupEngine
}

func (g *GlobalPromoPlanGroupCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalPromoPlanGroupCoordinator) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global promo plan group %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalPromoPlanGroupStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (g *GlobalPromoPlanGroupCoordinator) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global promo plan group %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalPromoPlanGroupStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (g *GlobalPromoPlanGroupCoordinator) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global promo plan group %v not found", code)
	}
	result := g.Engine.Evaluate(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalPromoPlanGroupCoordinator) Sweep(cutoff int) int {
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

func NewGlobalPromoPlanGroupCoordinator(store GlobalPromoPlanGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalPromoPlanGroupCoordinator {
	return &GlobalPromoPlanGroupCoordinator{
		Store:     store,
		Validator: DefaultGlobalPromoPlanGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalPromoPlanGroupEngine(flagsValue),
	}
}

func GlobalPromoPlanGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeGlobalPromoPlanGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeGlobalPromoPlanGroup runs the default retry policy against a probe that succeeds late.
func ProbeGlobalPromoPlanGroup() int {
	policy := retry.DefaultPolicy("global-promo-plan-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
