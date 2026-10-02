// Package budget holds the global clearance budget records of pricingops's clearance work, and the rules,
// stores, and calculations around them.
package budget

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

// GlobalClearanceBudgetStatus where a global clearance budget is in its life cycle.
type GlobalClearanceBudgetStatus string

const (
	GlobalClearanceBudgetStatusOpen     GlobalClearanceBudgetStatus = "open"
	GlobalClearanceBudgetStatusInReview GlobalClearanceBudgetStatus = "in_review"
	GlobalClearanceBudgetStatusResolved GlobalClearanceBudgetStatus = "resolved"
	GlobalClearanceBudgetStatusReopened GlobalClearanceBudgetStatus = "reopened"
	GlobalClearanceBudgetStatusArchived GlobalClearanceBudgetStatus = "archived"
)

// GlobalClearanceBudget is the record of a global clearance budget and its current status.
type GlobalClearanceBudget struct {
	Code      string
	Name      string
	Archived  bool
	Threshold float64
	Currency  string
	Version   int
	EndsAt    int
	Maximum   float64
	Status    GlobalClearanceBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalClearanceBudget) IsTerminal() bool {
	switch g.Status {
	case GlobalClearanceBudgetStatusArchived:
		return true
	}
	return false
}

func (g *GlobalClearanceBudget) CanMoveTo(next GlobalClearanceBudgetStatus) bool {
	switch g.Status {
	case GlobalClearanceBudgetStatusOpen:
		switch next {
		case GlobalClearanceBudgetStatusResolved, GlobalClearanceBudgetStatusArchived:
			return true
		}
		return false
	case GlobalClearanceBudgetStatusInReview:
		switch next {
		case GlobalClearanceBudgetStatusReopened, GlobalClearanceBudgetStatusArchived:
			return true
		}
		return false
	case GlobalClearanceBudgetStatusResolved:
		return next == GlobalClearanceBudgetStatusArchived
	case GlobalClearanceBudgetStatusReopened:
		switch next {
		case GlobalClearanceBudgetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalClearanceBudget) MoveTo(next GlobalClearanceBudgetStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global clearance budget %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.EndsAt = int(time.Now().Unix())
	g.Version += 1
	return nil
}

func (g *GlobalClearanceBudget) Label() string {
	return fmt.Sprintf("%v %v", "global clearance budget", g.Code)
}

func (g *GlobalClearanceBudget) WeightedExposure() float64 {
	return math.Round((g.Maximum+float64(g.Version))*100) / 100
}

func (g *GlobalClearanceBudget) Copy() *GlobalClearanceBudget {
	return &GlobalClearanceBudget{
		Code:      g.Code,
		Name:      g.Name,
		Archived:  g.Archived,
		Threshold: g.Threshold,
		Currency:  g.Currency,
		Version:   g.Version,
		EndsAt:    g.EndsAt,
		Maximum:   g.Maximum,
		Status:    g.Status,
	}
}

func (g *GlobalClearanceBudget) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalClearanceBudget starts a global clearance budget in status open.
func NewGlobalClearanceBudget(code string, name string) *GlobalClearanceBudget {
	return &GlobalClearanceBudget{
		Code:      code,
		Name:      name,
		Archived:  false,
		Threshold: 0.0,
		Currency:  "",
		Version:   0,
		EndsAt:    0,
		Maximum:   0.0,
		Status:    GlobalClearanceBudgetStatusOpen,
	}
}

// GlobalClearanceBudgetRule is a rule a global clearance budget must pass. Check returns its problems, or
// none.
type GlobalClearanceBudgetRule interface {
	Check(item *GlobalClearanceBudget) []string
}

type GlobalClearanceBudgetCodePrefixRule struct {
	Prefix string
}

var _ GlobalClearanceBudgetRule = (*GlobalClearanceBudgetCodePrefixRule)(nil)

func (g *GlobalClearanceBudgetCodePrefixRule) Check(item *GlobalClearanceBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalClearanceBudgetNameLengthRule struct {
	MaxLength int
}

var _ GlobalClearanceBudgetRule = (*GlobalClearanceBudgetNameLengthRule)(nil)

func (g *GlobalClearanceBudgetNameLengthRule) Check(item *GlobalClearanceBudget) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalClearanceBudgetRequiredCodeRule struct {
	Message string
}

var _ GlobalClearanceBudgetRule = (*GlobalClearanceBudgetRequiredCodeRule)(nil)

func (g *GlobalClearanceBudgetRequiredCodeRule) Check(item *GlobalClearanceBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalClearanceBudgetCodeLengthRule struct {
	MaxLength int
}

var _ GlobalClearanceBudgetRule = (*GlobalClearanceBudgetCodeLengthRule)(nil)

func (g *GlobalClearanceBudgetCodeLengthRule) Check(item *GlobalClearanceBudget) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalClearanceBudgetRequiredNameRule struct {
	Message string
}

var _ GlobalClearanceBudgetRule = (*GlobalClearanceBudgetRequiredNameRule)(nil)

func (g *GlobalClearanceBudgetRequiredNameRule) Check(item *GlobalClearanceBudget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalClearanceBudgetValidator runs every rule of a global clearance budget.
type GlobalClearanceBudgetValidator struct {
	Rules []GlobalClearanceBudgetRule
}

func (g *GlobalClearanceBudgetValidator) Validate(item *GlobalClearanceBudget) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalClearanceBudgetValidator) RequireValid(item *GlobalClearanceBudget) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalClearanceBudgetValidator) ValidateAll(items []*GlobalClearanceBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalClearanceBudgetValidator() *GlobalClearanceBudgetValidator {
	return &GlobalClearanceBudgetValidator{
		Rules: []GlobalClearanceBudgetRule{
			&GlobalClearanceBudgetCodePrefixRule{Prefix: "OPS"},
			&GlobalClearanceBudgetNameLengthRule{MaxLength: 120},
			&GlobalClearanceBudgetRequiredCodeRule{Message: "global clearance budget needs this field"},
			&GlobalClearanceBudgetCodeLengthRule{MaxLength: 16},
			&GlobalClearanceBudgetRequiredNameRule{Message: "global clearance budget needs a value"},
		},
	}
}

// GlobalClearanceBudgetStore keeps global clearance budgets by code.
type GlobalClearanceBudgetStore interface {
	Find(code string) (*GlobalClearanceBudget, bool)
	Save(item *GlobalClearanceBudget)
	Remove(code string) bool
	List() []*GlobalClearanceBudget
}

// MemoryGlobalClearanceBudgetStore keeps records in memory, in the order they were first saved.
type MemoryGlobalClearanceBudgetStore struct {
	Items map[string]*GlobalClearanceBudget
	Order []string
}

var _ GlobalClearanceBudgetStore = (*MemoryGlobalClearanceBudgetStore)(nil)

func (m *MemoryGlobalClearanceBudgetStore) Find(code string) (*GlobalClearanceBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalClearanceBudgetStore) Save(item *GlobalClearanceBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalClearanceBudgetStore) Remove(code string) bool {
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

func (m *MemoryGlobalClearanceBudgetStore) List() []*GlobalClearanceBudget {
	out := []*GlobalClearanceBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalClearanceBudgetStore() GlobalClearanceBudgetStore {
	return &MemoryGlobalClearanceBudgetStore{Items: map[string]*GlobalClearanceBudget{}, Order: []string{}}
}

// CachedGlobalClearanceBudgetStore serves reads from a short-lived cache in front of another store.
type CachedGlobalClearanceBudgetStore struct {
	Inner  GlobalClearanceBudgetStore
	Cache  *cache.TTLCache[*GlobalClearanceBudget]
	Hits   int
	Misses int
}

var _ GlobalClearanceBudgetStore = (*CachedGlobalClearanceBudgetStore)(nil)

func (c *CachedGlobalClearanceBudgetStore) Find(code string) (*GlobalClearanceBudget, bool) {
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

func (c *CachedGlobalClearanceBudgetStore) Save(item *GlobalClearanceBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalClearanceBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalClearanceBudgetStore) List() []*GlobalClearanceBudget {
	return c.Inner.List()
}

func NewCachedGlobalClearanceBudgetStore(inner GlobalClearanceBudgetStore, ttl int, clockValue clock.Clock) GlobalClearanceBudgetStore {
	return &CachedGlobalClearanceBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalClearanceBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalClearanceBudgetQuery selects global clearance budgets. Empty fields match all.
type GlobalClearanceBudgetQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (g *GlobalClearanceBudgetQuery) Matches(item *GlobalClearanceBudget) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Threshold < g.MinThreshold {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalClearanceBudgetQuery) Apply(items []*GlobalClearanceBudget) []*GlobalClearanceBudget {
	matched := collections.Filter(items, func(candidate *GlobalClearanceBudget) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalClearanceBudgets(store GlobalClearanceBudgetStore, query *GlobalClearanceBudgetQuery) []*GlobalClearanceBudget {
	return query.Apply(store.List())
}

// GlobalClearanceBudgetStep is one step of the global clearance budget calculation.
type GlobalClearanceBudgetStep interface {
	Describe() string
	Adjust(item *GlobalClearanceBudget, value float64) float64
}

type FlaggedGlobalClearanceBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalClearanceBudgetStep = (*FlaggedGlobalClearanceBudgetAdjuster)(nil)

func (f *FlaggedGlobalClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalClearanceBudgetAdjuster) Adjust(item *GlobalClearanceBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentGlobalClearanceBudgetAdjuster struct {
	Percent float64
}

var _ GlobalClearanceBudgetStep = (*PercentGlobalClearanceBudgetAdjuster)(nil)

func (p *PercentGlobalClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalClearanceBudgetAdjuster) Adjust(item *GlobalClearanceBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapGlobalClearanceBudgetAdjuster struct {
	Cap float64
}

var _ GlobalClearanceBudgetStep = (*CapGlobalClearanceBudgetAdjuster)(nil)

func (c *CapGlobalClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalClearanceBudgetAdjuster) Adjust(item *GlobalClearanceBudget, value float64) float64 {
	return min(value, c.Cap)
}

type NameGlobalClearanceBudgetAdjuster struct {
	Factors map[string]float64
}

var _ GlobalClearanceBudgetStep = (*NameGlobalClearanceBudgetAdjuster)(nil)

func (n *NameGlobalClearanceBudgetAdjuster) Describe() string {
	return "by name"
}

func (n *NameGlobalClearanceBudgetAdjuster) Adjust(item *GlobalClearanceBudget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// GlobalClearanceBudgetEngine runs the global clearance budget steps in order and keeps a trace of each.
type GlobalClearanceBudgetEngine struct {
	Steps   []GlobalClearanceBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalClearanceBudgetEngine) Evaluate(item *GlobalClearanceBudget) float64 {
	current := item.WeightedExposure()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalClearanceBudgetEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalClearanceBudgetEngine) EvaluateAll(items []*GlobalClearanceBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalClearanceBudgetEngine(flagsValue *flags.Registry) *GlobalClearanceBudgetEngine {
	return &GlobalClearanceBudgetEngine{
		Steps: []GlobalClearanceBudgetStep{
			&FlaggedGlobalClearanceBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "global-clearance-budget-seasonal",
				Percent: 5.0,
			},
			&PercentGlobalClearanceBudgetAdjuster{Percent: -4.1},
			&CapGlobalClearanceBudgetAdjuster{Cap: 10783.0},
			&NameGlobalClearanceBudgetAdjuster{Factors: map[string]float64{"north": 0.84}},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 50961.8,
	}
}

// GlobalClearanceBudgetReport totals of global clearance budgets by name.
type GlobalClearanceBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalClearanceBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalClearanceBudgetReport) Render() string {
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

func BuildGlobalClearanceBudgetReport(title string, items []*GlobalClearanceBudget, clockValue clock.Clock) *GlobalClearanceBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &GlobalClearanceBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalClearanceBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeGlobalClearanceBudget runs the default retry policy against a probe that succeeds late.
func ProbeGlobalClearanceBudget() int {
	policy := retry.DefaultPolicy("global-clearance-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
