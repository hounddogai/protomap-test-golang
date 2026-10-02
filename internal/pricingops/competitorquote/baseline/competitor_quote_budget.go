package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteBudgetStatus where a competitor quote budget is in its life cycle.
type CompetitorQuoteBudgetStatus string

const (
	CompetitorQuoteBudgetStatusIdle     CompetitorQuoteBudgetStatus = "idle"
	CompetitorQuoteBudgetStatusWarming  CompetitorQuoteBudgetStatus = "warming"
	CompetitorQuoteBudgetStatusReady    CompetitorQuoteBudgetStatus = "ready"
	CompetitorQuoteBudgetStatusDraining CompetitorQuoteBudgetStatus = "draining"
	CompetitorQuoteBudgetStatusStopped  CompetitorQuoteBudgetStatus = "stopped"
)

// CompetitorQuoteBudget is a competitor quote budget. Its code is unique within a tenant.
type CompetitorQuoteBudget struct {
	Code            string
	Name            string
	Archived        bool
	BasketSize      int
	Amount          float64
	Limit           int
	Maximum         float64
	Sequence        int
	BatchSize       int
	DurationMinutes int
	Weight          float64
	Status          CompetitorQuoteBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteBudget) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteBudgetStatusStopped:
		return true
	}
	return false
}

func (c *CompetitorQuoteBudget) CanMoveTo(next CompetitorQuoteBudgetStatus) bool {
	switch c.Status {
	case CompetitorQuoteBudgetStatusIdle:
		return next == CompetitorQuoteBudgetStatusWarming || next == CompetitorQuoteBudgetStatusReady
	case CompetitorQuoteBudgetStatusWarming:
		switch next {
		case CompetitorQuoteBudgetStatusStopped:
			return true
		}
		return false
	case CompetitorQuoteBudgetStatusReady:
		switch next {
		case CompetitorQuoteBudgetStatusDraining, CompetitorQuoteBudgetStatusStopped:
			return true
		}
		return false
	case CompetitorQuoteBudgetStatusDraining:
		return next == CompetitorQuoteBudgetStatusStopped
	}
	return false
}

func (c *CompetitorQuoteBudget) MoveTo(next CompetitorQuoteBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteBudget) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote budget", c.Code)
}

func (c *CompetitorQuoteBudget) AdjustedValue() float64 {
	return math.Round((float64(c.BatchSize)+c.Weight)*100) / 100
}

func (c *CompetitorQuoteBudget) Copy() *CompetitorQuoteBudget {
	return &CompetitorQuoteBudget{
		Code:            c.Code,
		Name:            c.Name,
		Archived:        c.Archived,
		BasketSize:      c.BasketSize,
		Amount:          c.Amount,
		Limit:           c.Limit,
		Maximum:         c.Maximum,
		Sequence:        c.Sequence,
		BatchSize:       c.BatchSize,
		DurationMinutes: c.DurationMinutes,
		Weight:          c.Weight,
		Status:          c.Status,
	}
}

func (c *CompetitorQuoteBudget) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCompetitorQuoteBudget starts a competitor quote budget in status idle.
func NewCompetitorQuoteBudget(code string, name string) *CompetitorQuoteBudget {
	return &CompetitorQuoteBudget{
		Code:            code,
		Name:            name,
		Archived:        false,
		BasketSize:      0,
		Amount:          0.0,
		Limit:           0,
		Maximum:         0.0,
		Sequence:        0,
		BatchSize:       0,
		DurationMinutes: 0,
		Weight:          0.0,
		Status:          CompetitorQuoteBudgetStatusIdle,
	}
}

// CompetitorQuoteBudgetRule is a rule a competitor quote budget must pass. Check returns its problems, or
// none.
type CompetitorQuoteBudgetRule interface {
	Check(item *CompetitorQuoteBudget) []string
}

type CompetitorQuoteBudgetCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetCodePrefixRule)(nil)

func (c *CompetitorQuoteBudgetCodePrefixRule) Check(item *CompetitorQuoteBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteBudgetNameLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetNameLengthRule)(nil)

func (c *CompetitorQuoteBudgetNameLengthRule) Check(item *CompetitorQuoteBudget) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteBudgetMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetMaximumRangeRule)(nil)

func (c *CompetitorQuoteBudgetMaximumRangeRule) Check(item *CompetitorQuoteBudget) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteBudgetLimitRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetLimitRangeRule)(nil)

func (c *CompetitorQuoteBudgetLimitRangeRule) Check(item *CompetitorQuoteBudget) []string {
	value := item.Limit
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteBudgetAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetAmountRangeRule)(nil)

func (c *CompetitorQuoteBudgetAmountRangeRule) Check(item *CompetitorQuoteBudget) []string {
	value := item.Amount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteBudgetAllowedNameRule struct {
	Allowed []string
}

var _ CompetitorQuoteBudgetRule = (*CompetitorQuoteBudgetAllowedNameRule)(nil)

func (c *CompetitorQuoteBudgetAllowedNameRule) Check(item *CompetitorQuoteBudget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

// CompetitorQuoteBudgetValidator runs every rule of a competitor quote budget.
type CompetitorQuoteBudgetValidator struct {
	Rules []CompetitorQuoteBudgetRule
}

func (c *CompetitorQuoteBudgetValidator) Validate(item *CompetitorQuoteBudget) []string {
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

func (c *CompetitorQuoteBudgetValidator) RequireValid(item *CompetitorQuoteBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteBudgetValidator) ValidateAll(items []*CompetitorQuoteBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteBudgetValidator() *CompetitorQuoteBudgetValidator {
	return &CompetitorQuoteBudgetValidator{
		Rules: []CompetitorQuoteBudgetRule{
			&CompetitorQuoteBudgetCodePrefixRule{Prefix: "X"},
			&CompetitorQuoteBudgetNameLengthRule{MaxLength: 120},
			&CompetitorQuoteBudgetMaximumRangeRule{Min: 8.3, Max: 2522.7},
			&CompetitorQuoteBudgetLimitRangeRule{Min: 16, Max: 120},
			&CompetitorQuoteBudgetAmountRangeRule{Min: 9.8, Max: 3259.4},
			&CompetitorQuoteBudgetAllowedNameRule{Allowed: []string{"rolling", "fallback", "manual"}},
		},
	}
}

// CompetitorQuoteBudgetStore keeps competitor quote budgets by code.
type CompetitorQuoteBudgetStore interface {
	Find(code string) (*CompetitorQuoteBudget, bool)
	Save(item *CompetitorQuoteBudget)
	Remove(code string) bool
	List() []*CompetitorQuoteBudget
}

// MemoryCompetitorQuoteBudgetStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteBudgetStore struct {
	Items map[string]*CompetitorQuoteBudget
	Order []string
}

var _ CompetitorQuoteBudgetStore = (*MemoryCompetitorQuoteBudgetStore)(nil)

func (m *MemoryCompetitorQuoteBudgetStore) Find(code string) (*CompetitorQuoteBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteBudgetStore) Save(item *CompetitorQuoteBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteBudgetStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteBudgetStore) List() []*CompetitorQuoteBudget {
	out := []*CompetitorQuoteBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteBudgetStore() CompetitorQuoteBudgetStore {
	return &MemoryCompetitorQuoteBudgetStore{Items: map[string]*CompetitorQuoteBudget{}, Order: []string{}}
}

// CachedCompetitorQuoteBudgetStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteBudgetStore struct {
	Inner  CompetitorQuoteBudgetStore
	Cache  *cache.TTLCache[*CompetitorQuoteBudget]
	Hits   int
	Misses int
}

var _ CompetitorQuoteBudgetStore = (*CachedCompetitorQuoteBudgetStore)(nil)

func (c *CachedCompetitorQuoteBudgetStore) Find(code string) (*CompetitorQuoteBudget, bool) {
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

func (c *CachedCompetitorQuoteBudgetStore) Save(item *CompetitorQuoteBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteBudgetStore) List() []*CompetitorQuoteBudget {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteBudgetStore(inner CompetitorQuoteBudgetStore, ttl int, clockValue clock.Clock) CompetitorQuoteBudgetStore {
	return &CachedCompetitorQuoteBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteBudgetQuery selects competitor quote budgets. Empty fields match all.
type CompetitorQuoteBudgetQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (c *CompetitorQuoteBudgetQuery) Matches(item *CompetitorQuoteBudget) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Maximum < c.MinMaximum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteBudgetQuery) Apply(items []*CompetitorQuoteBudget) []*CompetitorQuoteBudget {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteBudgets(store CompetitorQuoteBudgetStore, query *CompetitorQuoteBudgetQuery) []*CompetitorQuoteBudget {
	return query.Apply(store.List())
}

// CompetitorQuoteBudgetView how screens and exports show a competitor quote budget.
type CompetitorQuoteBudgetView struct {
	CodeText        string
	NameText        string
	ArchivedText    string
	BasketSize      string
	Amount          string
	LimitText       string
	Maximum         string
	Sequence        string
	BatchSize       string
	DurationMinutes string
	Weight          string
	StatusLabel     string
}

func ToCompetitorQuoteBudgetView(item *CompetitorQuoteBudget) *CompetitorQuoteBudgetView {
	return &CompetitorQuoteBudgetView{
		CodeText:        item.Code,
		NameText:        text.Truncate(item.Name, 40),
		ArchivedText:    fmt.Sprintf("%v", item.Archived),
		BasketSize:      strconv.Itoa(item.BasketSize),
		Amount:          strconv.FormatFloat(item.Amount, 'f', 2, 64),
		LimitText:       strconv.Itoa(item.Limit),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Sequence:        strconv.Itoa(item.Sequence),
		BatchSize:       strconv.Itoa(item.BatchSize),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteBudgetViews(items []*CompetitorQuoteBudget) []*CompetitorQuoteBudgetView {
	views := []*CompetitorQuoteBudgetView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteBudgetView(item))
	}
	return views
}

func SumCompetitorQuoteBudgetView(view *CompetitorQuoteBudgetView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedBasketSize) + parsedAmount + float64(parsedLimit), nil
}

// CompetitorQuoteBudgetReport totals of competitor quote budgets by name.
type CompetitorQuoteBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteBudgetReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCompetitorQuoteBudgetReport(title string, items []*CompetitorQuoteBudget, clockValue clock.Clock) *CompetitorQuoteBudgetReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteBudget) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CompetitorQuoteBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func CompetitorQuoteBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
