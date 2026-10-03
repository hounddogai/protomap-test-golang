package item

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

// RangeReviewBudgetStatus where a range review budget is in its life cycle.
type RangeReviewBudgetStatus string

const (
	RangeReviewBudgetStatusPlanned    RangeReviewBudgetStatus = "planned"
	RangeReviewBudgetStatusScheduled  RangeReviewBudgetStatus = "scheduled"
	RangeReviewBudgetStatusInProgress RangeReviewBudgetStatus = "in_progress"
	RangeReviewBudgetStatusCompleted  RangeReviewBudgetStatus = "completed"
	RangeReviewBudgetStatusCancelled  RangeReviewBudgetStatus = "cancelled"
)

// RangeReviewBudget is a range review budget as the range review team keeps it.
type RangeReviewBudget struct {
	Code         string
	Title        string
	ReorderPoint int
	Attempts     int
	LeadTimeDays int
	Cost         float64
	Version      int
	Quantity     int
	Status       RangeReviewBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewBudget) IsTerminal() bool {
	switch r.Status {
	case RangeReviewBudgetStatusCancelled:
		return true
	}
	return false
}

func (r *RangeReviewBudget) CanMoveTo(next RangeReviewBudgetStatus) bool {
	switch r.Status {
	case RangeReviewBudgetStatusPlanned:
		return next == RangeReviewBudgetStatusInProgress || next == RangeReviewBudgetStatusCompleted
	case RangeReviewBudgetStatusScheduled:
		switch next {
		case RangeReviewBudgetStatusCompleted, RangeReviewBudgetStatusCancelled:
			return true
		}
		return false
	case RangeReviewBudgetStatusInProgress:
		switch next {
		case RangeReviewBudgetStatusCompleted:
			return true
		}
		return false
	case RangeReviewBudgetStatusCompleted:
		switch next {
		case RangeReviewBudgetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewBudget) MoveTo(next RangeReviewBudgetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review budget %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RangeReviewBudget) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RangeReviewBudget) NetLoad() float64 {
	return math.Round(float64(r.Quantity)*float64(r.ReorderPoint)*100) / 100
}

func (r *RangeReviewBudget) Copy() *RangeReviewBudget {
	return &RangeReviewBudget{
		Code:         r.Code,
		Title:        r.Title,
		ReorderPoint: r.ReorderPoint,
		Attempts:     r.Attempts,
		LeadTimeDays: r.LeadTimeDays,
		Cost:         r.Cost,
		Version:      r.Version,
		Quantity:     r.Quantity,
		Status:       r.Status,
	}
}

func (r *RangeReviewBudget) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewBudget starts a range review budget in status planned.
func NewRangeReviewBudget(code string, title string) *RangeReviewBudget {
	return &RangeReviewBudget{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Attempts:     0,
		LeadTimeDays: 0,
		Cost:         0.0,
		Version:      0,
		Quantity:     0,
		Status:       RangeReviewBudgetStatusPlanned,
	}
}

// RangeReviewBudgetRule is a rule a range review budget must pass. Check returns its problems, or none.
type RangeReviewBudgetRule interface {
	Check(itemValue *RangeReviewBudget) []string
}

type RangeReviewBudgetRequiredCodeRule struct {
	Message string
}

var _ RangeReviewBudgetRule = (*RangeReviewBudgetRequiredCodeRule)(nil)

func (r *RangeReviewBudgetRequiredCodeRule) Check(itemValue *RangeReviewBudget) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewBudgetTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewBudgetRule = (*RangeReviewBudgetTitleLengthRule)(nil)

func (r *RangeReviewBudgetTitleLengthRule) Check(itemValue *RangeReviewBudget) []string {
	size := len(itemValue.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewBudgetReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewBudgetRule = (*RangeReviewBudgetReorderPointRangeRule)(nil)

func (r *RangeReviewBudgetReorderPointRangeRule) Check(itemValue *RangeReviewBudget) []string {
	value := itemValue.ReorderPoint
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewBudgetCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewBudgetRule = (*RangeReviewBudgetCodePrefixRule)(nil)

func (r *RangeReviewBudgetCodePrefixRule) Check(itemValue *RangeReviewBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(itemValue.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RangeReviewBudgetValidator runs every rule of a range review budget.
type RangeReviewBudgetValidator struct {
	Rules []RangeReviewBudgetRule
}

func (r *RangeReviewBudgetValidator) Validate(itemValue *RangeReviewBudget) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(itemValue) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewBudgetValidator) RequireValid(itemValue *RangeReviewBudget) error {
	problems := r.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewBudgetValidator) ValidateAll(items []*RangeReviewBudget) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := r.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewBudgetValidator() *RangeReviewBudgetValidator {
	return &RangeReviewBudgetValidator{
		Rules: []RangeReviewBudgetRule{
			&RangeReviewBudgetRequiredCodeRule{Message: "range review budget needs this field"},
			&RangeReviewBudgetTitleLengthRule{MaxLength: 80},
			&RangeReviewBudgetReorderPointRangeRule{Min: 80, Max: 1000},
			&RangeReviewBudgetCodePrefixRule{Prefix: "Q"},
		},
	}
}

// RangeReviewBudgetStore keeps range review budgets by code.
type RangeReviewBudgetStore interface {
	Find(code string) (*RangeReviewBudget, bool)
	Save(itemValue *RangeReviewBudget)
	Remove(code string) bool
	List() []*RangeReviewBudget
}

// MemoryRangeReviewBudgetStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewBudgetStore struct {
	Items map[string]*RangeReviewBudget
	Order []string
}

var _ RangeReviewBudgetStore = (*MemoryRangeReviewBudgetStore)(nil)

func (m *MemoryRangeReviewBudgetStore) Find(code string) (*RangeReviewBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewBudgetStore) Save(itemValue *RangeReviewBudget) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryRangeReviewBudgetStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewBudgetStore) List() []*RangeReviewBudget {
	out := []*RangeReviewBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewBudgetStore() RangeReviewBudgetStore {
	return &MemoryRangeReviewBudgetStore{Items: map[string]*RangeReviewBudget{}, Order: []string{}}
}

// CachedRangeReviewBudgetStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewBudgetStore struct {
	Inner  RangeReviewBudgetStore
	Cache  *cache.TTLCache[*RangeReviewBudget]
	Hits   int
	Misses int
}

var _ RangeReviewBudgetStore = (*CachedRangeReviewBudgetStore)(nil)

func (c *CachedRangeReviewBudgetStore) Find(code string) (*RangeReviewBudget, bool) {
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

func (c *CachedRangeReviewBudgetStore) Save(itemValue *RangeReviewBudget) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedRangeReviewBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewBudgetStore) List() []*RangeReviewBudget {
	return c.Inner.List()
}

func NewCachedRangeReviewBudgetStore(inner RangeReviewBudgetStore, ttl int, clockValue clock.Clock) RangeReviewBudgetStore {
	return &CachedRangeReviewBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewBudgetQuery selects range review budgets. Empty fields match all.
type RangeReviewBudgetQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RangeReviewBudgetQuery) Matches(itemValue *RangeReviewBudget) bool {
	if r.Title != "" && text.Normalize(itemValue.Title) != text.Normalize(r.Title) {
		return false
	}
	if itemValue.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewBudgetQuery) Apply(items []*RangeReviewBudget) []*RangeReviewBudget {
	matched := collections.Filter(items, func(candidate *RangeReviewBudget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewBudgets(store RangeReviewBudgetStore, query *RangeReviewBudgetQuery) []*RangeReviewBudget {
	return query.Apply(store.List())
}

// RangeReviewBudgetModifier is one step of the range review budget calculation.
type RangeReviewBudgetModifier interface {
	Describe() string
	Adjust(itemValue *RangeReviewBudget, value float64) float64
}

type CapRangeReviewBudgetAdjuster struct {
	Cap float64
}

var _ RangeReviewBudgetModifier = (*CapRangeReviewBudgetAdjuster)(nil)

func (c *CapRangeReviewBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewBudgetAdjuster) Adjust(itemValue *RangeReviewBudget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRangeReviewBudgetAdjuster struct {
	Minimum float64
}

var _ RangeReviewBudgetModifier = (*MinimumRangeReviewBudgetAdjuster)(nil)

func (m *MinimumRangeReviewBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewBudgetAdjuster) Adjust(itemValue *RangeReviewBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RangeReviewBudgetCostOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewBudgetModifier = (*RangeReviewBudgetCostOffsetAdjuster)(nil)

func (r *RangeReviewBudgetCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RangeReviewBudgetCostOffsetAdjuster) Adjust(itemValue *RangeReviewBudget, value float64) float64 {
	return value + itemValue.Cost*r.Weight
}

type PercentRangeReviewBudgetAdjuster struct {
	Percent float64
}

var _ RangeReviewBudgetModifier = (*PercentRangeReviewBudgetAdjuster)(nil)

func (p *PercentRangeReviewBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewBudgetAdjuster) Adjust(itemValue *RangeReviewBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRangeReviewBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewBudgetModifier = (*FlaggedRangeReviewBudgetAdjuster)(nil)

func (f *FlaggedRangeReviewBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewBudgetAdjuster) Adjust(itemValue *RangeReviewBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, itemValue.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RangeReviewBudgetEngine runs the range review budget steps in order and keeps a trace of each.
type RangeReviewBudgetEngine struct {
	Steps   []RangeReviewBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewBudgetEngine) Run(itemValue *RangeReviewBudget) float64 {
	current := itemValue.NetLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(itemValue, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewBudgetEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewBudgetEngine) EvaluateAll(items []*RangeReviewBudget) map[string]float64 {
	results := map[string]float64{}
	for _, itemValue := range items {
		results[itemValue.Code] = r.Run(itemValue)
	}
	return results
}

func DefaultRangeReviewBudgetEngine(flagsValue *flags.Registry) *RangeReviewBudgetEngine {
	return &RangeReviewBudgetEngine{
		Steps: []RangeReviewBudgetModifier{
			&CapRangeReviewBudgetAdjuster{Cap: 6721.0},
			&MinimumRangeReviewBudgetAdjuster{Minimum: 43.8},
			&RangeReviewBudgetCostOffsetAdjuster{Weight: 1.61},
			&PercentRangeReviewBudgetAdjuster{Percent: 2.5},
			&FlaggedRangeReviewBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-budget-primary",
				Percent: 0.4,
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 81647.2,
	}
}

// RangeReviewBudgetView how screens and exports show a range review budget.
type RangeReviewBudgetView struct {
	Code         string
	Title        string
	ReorderPoint string
	Attempts     string
	LeadTimeDays string
	Cost         string
	Version      string
	Quantity     string
	StatusLabel  string
}

func ToRangeReviewBudgetView(itemValue *RangeReviewBudget) *RangeReviewBudgetView {
	return &RangeReviewBudgetView{
		Code:         itemValue.Code,
		Title:        itemValue.Title,
		ReorderPoint: strconv.Itoa(itemValue.ReorderPoint),
		Attempts:     strconv.Itoa(itemValue.Attempts),
		LeadTimeDays: strconv.Itoa(itemValue.LeadTimeDays),
		Cost:         strconv.FormatFloat(itemValue.Cost, 'f', 2, 64),
		Version:      strconv.Itoa(itemValue.Version),
		Quantity:     strconv.Itoa(itemValue.Quantity),
		StatusLabel:  strings.ToUpper(string(itemValue.Status)),
	}
}

func ToRangeReviewBudgetViews(items []*RangeReviewBudget) []*RangeReviewBudgetView {
	views := []*RangeReviewBudgetView{}
	for _, itemValue := range items {
		views = append(views, ToRangeReviewBudgetView(itemValue))
	}
	return views
}

func SumRangeReviewBudgetView(view *RangeReviewBudgetView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedAttempts) + float64(parsedLeadTimeDays), nil
}

// RangeReviewBudgetReport totals of range review budgets by title.
type RangeReviewBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewBudgetReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewBudgetReport(title string, items []*RangeReviewBudget, clockValue clock.Clock) *RangeReviewBudgetReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewBudget) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewBudgetBudgetFit counts how many amounts fit in a budget of 3220.0, in order.
func RangeReviewBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3220.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RangeReviewBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
