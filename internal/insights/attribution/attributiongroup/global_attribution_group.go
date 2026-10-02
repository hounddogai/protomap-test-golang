// Package attributiongroup holds the global attribution group records of insights's attribution work, and the
// rules, stores, and calculations around them.
package attributiongroup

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

// GlobalAttributionGroupStatus where a global attribution group is in its life cycle.
type GlobalAttributionGroupStatus string

const (
	GlobalAttributionGroupStatusProposed  GlobalAttributionGroupStatus = "proposed"
	GlobalAttributionGroupStatusApproved  GlobalAttributionGroupStatus = "approved"
	GlobalAttributionGroupStatusRejected  GlobalAttributionGroupStatus = "rejected"
	GlobalAttributionGroupStatusWithdrawn GlobalAttributionGroupStatus = "withdrawn"
)

// GlobalAttributionGroup is a global attribution group. Its code is unique within a tenant.
type GlobalAttributionGroup struct {
	Code       string
	Name       string
	PackSize   int
	Currency   string
	Budget     float64
	Sequence   int
	FloorValue float64
	Version    int
	Ceiling    float64
	Status     GlobalAttributionGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAttributionGroup) IsTerminal() bool {
	switch g.Status {
	case GlobalAttributionGroupStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalAttributionGroup) CanMoveTo(next GlobalAttributionGroupStatus) bool {
	switch g.Status {
	case GlobalAttributionGroupStatusProposed:
		switch next {
		case GlobalAttributionGroupStatusWithdrawn:
			return true
		}
		return false
	case GlobalAttributionGroupStatusApproved:
		switch next {
		case GlobalAttributionGroupStatusWithdrawn:
			return true
		}
		return false
	case GlobalAttributionGroupStatusRejected:
		return next == GlobalAttributionGroupStatusWithdrawn
	}
	return false
}

func (g *GlobalAttributionGroup) MoveTo(next GlobalAttributionGroupStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global attribution group %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Version += 1
	return nil
}

func (g *GlobalAttributionGroup) Label() string {
	return fmt.Sprintf("%v %v", "global attribution group", g.Code)
}

func (g *GlobalAttributionGroup) EffectiveVolume() float64 {
	return math.Round((float64(g.PackSize)+g.Ceiling)*100) / 100
}

func (g *GlobalAttributionGroup) Copy() *GlobalAttributionGroup {
	return &GlobalAttributionGroup{
		Code:       g.Code,
		Name:       g.Name,
		PackSize:   g.PackSize,
		Currency:   g.Currency,
		Budget:     g.Budget,
		Sequence:   g.Sequence,
		FloorValue: g.FloorValue,
		Version:    g.Version,
		Ceiling:    g.Ceiling,
		Status:     g.Status,
	}
}

func (g *GlobalAttributionGroup) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalAttributionGroup starts a global attribution group in status proposed.
func NewGlobalAttributionGroup(code string, name string) *GlobalAttributionGroup {
	return &GlobalAttributionGroup{
		Code:       code,
		Name:       name,
		PackSize:   0,
		Currency:   "",
		Budget:     0.0,
		Sequence:   0,
		FloorValue: 0.0,
		Version:    0,
		Ceiling:    0.0,
		Status:     GlobalAttributionGroupStatusProposed,
	}
}

// GlobalAttributionGroupRule is a rule a global attribution group must pass. Check returns its problems, or
// none.
type GlobalAttributionGroupRule interface {
	Check(item *GlobalAttributionGroup) []string
}

type GlobalAttributionGroupCurrencyLengthRule struct {
	MaxLength int
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupCurrencyLengthRule)(nil)

func (g *GlobalAttributionGroupCurrencyLengthRule) Check(item *GlobalAttributionGroup) []string {
	size := len(item.Currency)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAttributionGroupSequenceRangeRule struct {
	Min int
	Max int
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupSequenceRangeRule)(nil)

func (g *GlobalAttributionGroupSequenceRangeRule) Check(item *GlobalAttributionGroup) []string {
	value := item.Sequence
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalAttributionGroupRequiredCodeRule struct {
	Message string
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupRequiredCodeRule)(nil)

func (g *GlobalAttributionGroupRequiredCodeRule) Check(item *GlobalAttributionGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAttributionGroupRequiredNameRule struct {
	Message string
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupRequiredNameRule)(nil)

func (g *GlobalAttributionGroupRequiredNameRule) Check(item *GlobalAttributionGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAttributionGroupNameLengthRule struct {
	MaxLength int
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupNameLengthRule)(nil)

func (g *GlobalAttributionGroupNameLengthRule) Check(item *GlobalAttributionGroup) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAttributionGroupCodePrefixRule struct {
	Prefix string
}

var _ GlobalAttributionGroupRule = (*GlobalAttributionGroupCodePrefixRule)(nil)

func (g *GlobalAttributionGroupCodePrefixRule) Check(item *GlobalAttributionGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalAttributionGroupValidator runs every rule of a global attribution group.
type GlobalAttributionGroupValidator struct {
	Rules []GlobalAttributionGroupRule
}

func (g *GlobalAttributionGroupValidator) Validate(item *GlobalAttributionGroup) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalAttributionGroupValidator) RequireValid(item *GlobalAttributionGroup) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAttributionGroupValidator) ValidateAll(items []*GlobalAttributionGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAttributionGroupValidator() *GlobalAttributionGroupValidator {
	return &GlobalAttributionGroupValidator{
		Rules: []GlobalAttributionGroupRule{
			&GlobalAttributionGroupCurrencyLengthRule{MaxLength: 80},
			&GlobalAttributionGroupSequenceRangeRule{Min: 86400, Max: 86400},
			&GlobalAttributionGroupRequiredCodeRule{Message: "global attribution group needs a value"},
			&GlobalAttributionGroupRequiredNameRule{Message: "global attribution group needs this field"},
			&GlobalAttributionGroupNameLengthRule{MaxLength: 1000},
			&GlobalAttributionGroupCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// GlobalAttributionGroupStore keeps global attribution groups by code.
type GlobalAttributionGroupStore interface {
	Find(code string) (*GlobalAttributionGroup, bool)
	Save(item *GlobalAttributionGroup)
	Remove(code string) bool
	List() []*GlobalAttributionGroup
}

// MemoryGlobalAttributionGroupStore keeps records in memory, in the order they were first saved.
type MemoryGlobalAttributionGroupStore struct {
	Items map[string]*GlobalAttributionGroup
	Order []string
}

var _ GlobalAttributionGroupStore = (*MemoryGlobalAttributionGroupStore)(nil)

func (m *MemoryGlobalAttributionGroupStore) Find(code string) (*GlobalAttributionGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalAttributionGroupStore) Save(item *GlobalAttributionGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalAttributionGroupStore) Remove(code string) bool {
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

func (m *MemoryGlobalAttributionGroupStore) List() []*GlobalAttributionGroup {
	out := []*GlobalAttributionGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalAttributionGroupStore() GlobalAttributionGroupStore {
	return &MemoryGlobalAttributionGroupStore{Items: map[string]*GlobalAttributionGroup{}, Order: []string{}}
}

// CachedGlobalAttributionGroupStore serves reads from a short-lived cache in front of another store.
type CachedGlobalAttributionGroupStore struct {
	Inner  GlobalAttributionGroupStore
	Cache  *cache.TTLCache[*GlobalAttributionGroup]
	Hits   int
	Misses int
}

var _ GlobalAttributionGroupStore = (*CachedGlobalAttributionGroupStore)(nil)

func (c *CachedGlobalAttributionGroupStore) Find(code string) (*GlobalAttributionGroup, bool) {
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

func (c *CachedGlobalAttributionGroupStore) Save(item *GlobalAttributionGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalAttributionGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalAttributionGroupStore) List() []*GlobalAttributionGroup {
	return c.Inner.List()
}

func NewCachedGlobalAttributionGroupStore(inner GlobalAttributionGroupStore, ttl int, clockValue clock.Clock) GlobalAttributionGroupStore {
	return &CachedGlobalAttributionGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalAttributionGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalAttributionGroupQuery selects global attribution groups. Empty fields match all.
type GlobalAttributionGroupQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (g *GlobalAttributionGroupQuery) Matches(item *GlobalAttributionGroup) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Ceiling < g.MinCeiling {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalAttributionGroupQuery) Apply(items []*GlobalAttributionGroup) []*GlobalAttributionGroup {
	matched := collections.Filter(items, func(candidate *GlobalAttributionGroup) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalAttributionGroups(store GlobalAttributionGroupStore, query *GlobalAttributionGroupQuery) []*GlobalAttributionGroup {
	return query.Apply(store.List())
}

// GlobalAttributionGroupFactor is one step of the global attribution group calculation.
type GlobalAttributionGroupFactor interface {
	Describe() string
	Adjust(item *GlobalAttributionGroup, value float64) float64
}

type PercentGlobalAttributionGroupAdjuster struct {
	Percent float64
}

var _ GlobalAttributionGroupFactor = (*PercentGlobalAttributionGroupAdjuster)(nil)

func (p *PercentGlobalAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalAttributionGroupAdjuster) Adjust(item *GlobalAttributionGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameGlobalAttributionGroupAdjuster struct {
	Factors map[string]float64
}

var _ GlobalAttributionGroupFactor = (*NameGlobalAttributionGroupAdjuster)(nil)

func (n *NameGlobalAttributionGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameGlobalAttributionGroupAdjuster) Adjust(item *GlobalAttributionGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumGlobalAttributionGroupAdjuster struct {
	Minimum float64
}

var _ GlobalAttributionGroupFactor = (*MinimumGlobalAttributionGroupAdjuster)(nil)

func (m *MinimumGlobalAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalAttributionGroupAdjuster) Adjust(item *GlobalAttributionGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedGlobalAttributionGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalAttributionGroupFactor = (*FlaggedGlobalAttributionGroupAdjuster)(nil)

func (f *FlaggedGlobalAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalAttributionGroupAdjuster) Adjust(item *GlobalAttributionGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingGlobalAttributionGroupAdjuster struct {
	Step float64
}

var _ GlobalAttributionGroupFactor = (*RoundingGlobalAttributionGroupAdjuster)(nil)

func (r *RoundingGlobalAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalAttributionGroupAdjuster) Adjust(item *GlobalAttributionGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalAttributionGroupEngine runs the global attribution group steps in order and keeps a trace of each.
type GlobalAttributionGroupEngine struct {
	Steps   []GlobalAttributionGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAttributionGroupEngine) Run(item *GlobalAttributionGroup) float64 {
	current := item.EffectiveVolume()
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

func (g *GlobalAttributionGroupEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAttributionGroupEngine) EvaluateAll(items []*GlobalAttributionGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalAttributionGroupEngine(flagsValue *flags.Registry) *GlobalAttributionGroupEngine {
	return &GlobalAttributionGroupEngine{
		Steps: []GlobalAttributionGroupFactor{
			&PercentGlobalAttributionGroupAdjuster{Percent: 20.5},
			&NameGlobalAttributionGroupAdjuster{Factors: map[string]float64{"north": 0.91}},
			&MinimumGlobalAttributionGroupAdjuster{Minimum: 34.4},
			&FlaggedGlobalAttributionGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "global-attribution-group-global",
				Percent: -8.3,
			},
			&RoundingGlobalAttributionGroupAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 12202.2,
	}
}

// GlobalAttributionGroupReport totals of global attribution groups by name.
type GlobalAttributionGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalAttributionGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalAttributionGroupReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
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

func BuildGlobalAttributionGroupReport(title string, items []*GlobalAttributionGroup, clockValue clock.Clock) *GlobalAttributionGroupReport {
	groups := collections.GroupBy(items, func(entry *GlobalAttributionGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalAttributionGroup) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalAttributionGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalAttributionGroupService moves global attribution groups through their life cycle and keeps a journal
// of what it did.
type GlobalAttributionGroupService struct {
	Store     GlobalAttributionGroupStore
	Validator *GlobalAttributionGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalAttributionGroupEngine
}

func (g *GlobalAttributionGroupService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalAttributionGroupService) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global attribution group %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalAttributionGroupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (g *GlobalAttributionGroupService) Retire(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global attribution group %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalAttributionGroupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (g *GlobalAttributionGroupService) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global attribution group %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalAttributionGroupService) Audit(cutoff int) int {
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

func NewGlobalAttributionGroupService(store GlobalAttributionGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalAttributionGroupService {
	return &GlobalAttributionGroupService{
		Store:     store,
		Validator: DefaultGlobalAttributionGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalAttributionGroupEngine(flagsValue),
	}
}

// ClassifyGlobalAttributionGroup names the band a global attribution group score falls in.
func ClassifyGlobalAttributionGroup(score float64) string {
	if score < 17.3 {
		return "ok"
	}
	if score < 33.8 {
		return "critical"
	}
	if score < 74.3 {
		return "medium"
	}
	if score < 79.2 {
		return "low"
	}
	return "minimal"
}

func GlobalAttributionGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeGlobalAttributionGroup runs the default retry policy against a probe that succeeds late.
func ProbeGlobalAttributionGroup() int {
	policy := retry.DefaultPolicy("global-attribution-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
