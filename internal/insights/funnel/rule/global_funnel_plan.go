package rule

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalFunnelPlanStatus where a global funnel plan is in its life cycle.
type GlobalFunnelPlanStatus string

const (
	GlobalFunnelPlanStatusPlanned    GlobalFunnelPlanStatus = "planned"
	GlobalFunnelPlanStatusScheduled  GlobalFunnelPlanStatus = "scheduled"
	GlobalFunnelPlanStatusInProgress GlobalFunnelPlanStatus = "in_progress"
	GlobalFunnelPlanStatusCompleted  GlobalFunnelPlanStatus = "completed"
	GlobalFunnelPlanStatusCancelled  GlobalFunnelPlanStatus = "cancelled"
)

// GlobalFunnelPlan is a global funnel plan. Its code is unique within a tenant.
type GlobalFunnelPlan struct {
	Code     string
	Label    string
	Discount float64
	Timezone string
	StoreID  string
	Status   GlobalFunnelPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalFunnelPlan) IsTerminal() bool {
	switch g.Status {
	case GlobalFunnelPlanStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalFunnelPlan) CanMoveTo(next GlobalFunnelPlanStatus) bool {
	switch g.Status {
	case GlobalFunnelPlanStatusPlanned:
		switch next {
		case GlobalFunnelPlanStatusCancelled:
			return true
		}
		return false
	case GlobalFunnelPlanStatusScheduled:
		return next == GlobalFunnelPlanStatusCompleted || next == GlobalFunnelPlanStatusCancelled
	case GlobalFunnelPlanStatusInProgress:
		switch next {
		case GlobalFunnelPlanStatusCancelled:
			return true
		}
		return false
	case GlobalFunnelPlanStatusCompleted:
		switch next {
		case GlobalFunnelPlanStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalFunnelPlan) MoveTo(next GlobalFunnelPlanStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global funnel plan %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalFunnelPlan) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global funnel plan", g.Code)
}

func (g *GlobalFunnelPlan) MeasuredValue() float64 {
	return g.Discount
}

func (g *GlobalFunnelPlan) Copy() *GlobalFunnelPlan {
	return &GlobalFunnelPlan{
		Code:     g.Code,
		Label:    g.Label,
		Discount: g.Discount,
		Timezone: g.Timezone,
		StoreID:  g.StoreID,
		Status:   g.Status,
	}
}

func (g *GlobalFunnelPlan) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalFunnelPlan starts a global funnel plan in status planned.
func NewGlobalFunnelPlan(code string, label string) *GlobalFunnelPlan {
	return &GlobalFunnelPlan{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		Timezone: "",
		StoreID:  "",
		Status:   GlobalFunnelPlanStatusPlanned,
	}
}

// GlobalFunnelPlanRule is a rule a global funnel plan must pass. Check returns its problems, or none.
type GlobalFunnelPlanRule interface {
	Check(item *GlobalFunnelPlan) []string
}

type GlobalFunnelPlanRequiredStoreIDRule struct {
	Message string
}

var _ GlobalFunnelPlanRule = (*GlobalFunnelPlanRequiredStoreIDRule)(nil)

func (g *GlobalFunnelPlanRequiredStoreIDRule) Check(item *GlobalFunnelPlan) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalFunnelPlanLabelLengthRule struct {
	MaxLength int
}

var _ GlobalFunnelPlanRule = (*GlobalFunnelPlanLabelLengthRule)(nil)

func (g *GlobalFunnelPlanLabelLengthRule) Check(item *GlobalFunnelPlan) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalFunnelPlanDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalFunnelPlanRule = (*GlobalFunnelPlanDiscountRangeRule)(nil)

func (g *GlobalFunnelPlanDiscountRangeRule) Check(item *GlobalFunnelPlan) []string {
	value := item.Discount
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalFunnelPlanCodeLengthRule struct {
	MaxLength int
}

var _ GlobalFunnelPlanRule = (*GlobalFunnelPlanCodeLengthRule)(nil)

func (g *GlobalFunnelPlanCodeLengthRule) Check(item *GlobalFunnelPlan) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalFunnelPlanRequiredTimezoneRule struct {
	Message string
}

var _ GlobalFunnelPlanRule = (*GlobalFunnelPlanRequiredTimezoneRule)(nil)

func (g *GlobalFunnelPlanRequiredTimezoneRule) Check(item *GlobalFunnelPlan) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalFunnelPlanValidator runs every rule of a global funnel plan.
type GlobalFunnelPlanValidator struct {
	Rules []GlobalFunnelPlanRule
}

func (g *GlobalFunnelPlanValidator) Validate(item *GlobalFunnelPlan) []string {
	problems := []string{}
	for _, ruleValue := range g.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalFunnelPlanValidator) RequireValid(item *GlobalFunnelPlan) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalFunnelPlanValidator) ValidateAll(items []*GlobalFunnelPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalFunnelPlanValidator() *GlobalFunnelPlanValidator {
	return &GlobalFunnelPlanValidator{
		Rules: []GlobalFunnelPlanRule{
			&GlobalFunnelPlanRequiredStoreIDRule{Message: "global funnel plan needs this field"},
			&GlobalFunnelPlanLabelLengthRule{MaxLength: 1000},
			&GlobalFunnelPlanDiscountRangeRule{Min: 6.8, Max: 3604.8},
			&GlobalFunnelPlanCodeLengthRule{MaxLength: 16},
			&GlobalFunnelPlanRequiredTimezoneRule{Message: "global funnel plan needs a value"},
		},
	}
}

// GlobalFunnelPlanStore keeps global funnel plans by code.
type GlobalFunnelPlanStore interface {
	Find(code string) (*GlobalFunnelPlan, bool)
	Save(item *GlobalFunnelPlan)
	Remove(code string) bool
	List() []*GlobalFunnelPlan
}

// MemoryGlobalFunnelPlanStore keeps records in memory, in the order they were first saved.
type MemoryGlobalFunnelPlanStore struct {
	Items map[string]*GlobalFunnelPlan
	Order []string
}

var _ GlobalFunnelPlanStore = (*MemoryGlobalFunnelPlanStore)(nil)

func (m *MemoryGlobalFunnelPlanStore) Find(code string) (*GlobalFunnelPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalFunnelPlanStore) Save(item *GlobalFunnelPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalFunnelPlanStore) Remove(code string) bool {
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

func (m *MemoryGlobalFunnelPlanStore) List() []*GlobalFunnelPlan {
	out := []*GlobalFunnelPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalFunnelPlanStore() GlobalFunnelPlanStore {
	return &MemoryGlobalFunnelPlanStore{Items: map[string]*GlobalFunnelPlan{}, Order: []string{}}
}

// CachedGlobalFunnelPlanStore serves reads from a short-lived cache in front of another store.
type CachedGlobalFunnelPlanStore struct {
	Inner  GlobalFunnelPlanStore
	Cache  *cache.TTLCache[*GlobalFunnelPlan]
	Hits   int
	Misses int
}

var _ GlobalFunnelPlanStore = (*CachedGlobalFunnelPlanStore)(nil)

func (c *CachedGlobalFunnelPlanStore) Find(code string) (*GlobalFunnelPlan, bool) {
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

func (c *CachedGlobalFunnelPlanStore) Save(item *GlobalFunnelPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalFunnelPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalFunnelPlanStore) List() []*GlobalFunnelPlan {
	return c.Inner.List()
}

func NewCachedGlobalFunnelPlanStore(inner GlobalFunnelPlanStore, ttl int, clockValue clock.Clock) GlobalFunnelPlanStore {
	return &CachedGlobalFunnelPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalFunnelPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalFunnelPlanQuery selects global funnel plans. Empty fields match all.
type GlobalFunnelPlanQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (g *GlobalFunnelPlanQuery) Matches(item *GlobalFunnelPlan) bool {
	if g.Label != "" && text.Normalize(item.Label) != text.Normalize(g.Label) {
		return false
	}
	if item.Discount < g.MinDiscount {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalFunnelPlanQuery) Apply(items []*GlobalFunnelPlan) []*GlobalFunnelPlan {
	matched := collections.Filter(items, func(candidate *GlobalFunnelPlan) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalFunnelPlans(store GlobalFunnelPlanStore, query *GlobalFunnelPlanQuery) []*GlobalFunnelPlan {
	return query.Apply(store.List())
}

// GlobalFunnelPlanView how screens and exports show a global funnel plan.
type GlobalFunnelPlanView struct {
	CodeText     string
	Label        string
	Discount     string
	TimezoneText string
	StoreID      string
	StatusLabel  string
}

func ToGlobalFunnelPlanView(item *GlobalFunnelPlan) *GlobalFunnelPlanView {
	return &GlobalFunnelPlanView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        item.Label,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		TimezoneText: item.Timezone,
		StoreID:      text.Truncate(item.StoreID, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalFunnelPlanViews(items []*GlobalFunnelPlan) []*GlobalFunnelPlanView {
	views := []*GlobalFunnelPlanView{}
	for _, item := range items {
		views = append(views, ToGlobalFunnelPlanView(item))
	}
	return views
}

func SumGlobalFunnelPlanView(view *GlobalFunnelPlanView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// GlobalFunnelPlanReport totals of global funnel plans by label.
type GlobalFunnelPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalFunnelPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalFunnelPlanReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"label", "count", "total", "share"})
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

func BuildGlobalFunnelPlanReport(title string, items []*GlobalFunnelPlan, clockValue clock.Clock) *GlobalFunnelPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &GlobalFunnelPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeGlobalFunnelPlan runs the default retry policy against a probe that succeeds late.
func ProbeGlobalFunnelPlan() int {
	policy := retry.DefaultPolicy("global-funnel-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalFunnelPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
