package variance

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

// CommissionBudgetStatus where a commission budget is in its life cycle.
type CommissionBudgetStatus string

const (
	CommissionBudgetStatusOpen     CommissionBudgetStatus = "open"
	CommissionBudgetStatusInReview CommissionBudgetStatus = "in_review"
	CommissionBudgetStatusResolved CommissionBudgetStatus = "resolved"
	CommissionBudgetStatusReopened CommissionBudgetStatus = "reopened"
	CommissionBudgetStatusArchived CommissionBudgetStatus = "archived"
)

// CommissionBudget is one commission budget, with what the planners need to act on it.
type CommissionBudget struct {
	Code      string
	Name      string
	Discount  float64
	ShelfCode string
	Ceiling   float64
	UnitPrice float64
	Approved  bool
	Minimum   float64
	ListPrice float64
	Status    CommissionBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionBudget) IsTerminal() bool {
	switch c.Status {
	case CommissionBudgetStatusArchived:
		return true
	}
	return false
}

func (c *CommissionBudget) CanMoveTo(next CommissionBudgetStatus) bool {
	switch c.Status {
	case CommissionBudgetStatusOpen:
		switch next {
		case CommissionBudgetStatusReopened:
			return true
		}
		return false
	case CommissionBudgetStatusInReview:
		return next == CommissionBudgetStatusResolved || next == CommissionBudgetStatusArchived
	case CommissionBudgetStatusResolved:
		return next == CommissionBudgetStatusReopened
	case CommissionBudgetStatusReopened:
		return next == CommissionBudgetStatusArchived
	}
	return false
}

func (c *CommissionBudget) MoveTo(next CommissionBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionBudget) Label() string {
	return fmt.Sprintf("%v %v", "commission budget", c.Code)
}

func (c *CommissionBudget) EffectiveVolume() float64 {
	return math.Round((c.Minimum-c.Discount)*100) / 100
}

func (c *CommissionBudget) Copy() *CommissionBudget {
	return &CommissionBudget{
		Code:      c.Code,
		Name:      c.Name,
		Discount:  c.Discount,
		ShelfCode: c.ShelfCode,
		Ceiling:   c.Ceiling,
		UnitPrice: c.UnitPrice,
		Approved:  c.Approved,
		Minimum:   c.Minimum,
		ListPrice: c.ListPrice,
		Status:    c.Status,
	}
}

func (c *CommissionBudget) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionBudget starts a commission budget in status open.
func NewCommissionBudget(code string, name string) *CommissionBudget {
	return &CommissionBudget{
		Code:      code,
		Name:      name,
		Discount:  0.0,
		ShelfCode: "",
		Ceiling:   0.0,
		UnitPrice: 0.0,
		Approved:  false,
		Minimum:   0.0,
		ListPrice: 0.0,
		Status:    CommissionBudgetStatusOpen,
	}
}

// CommissionBudgetRule is a rule a commission budget must pass. Check returns its problems, or none.
type CommissionBudgetRule interface {
	Check(item *CommissionBudget) []string
}

type CommissionBudgetMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionBudgetRule = (*CommissionBudgetMinimumRangeRule)(nil)

func (c *CommissionBudgetMinimumRangeRule) Check(item *CommissionBudget) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionBudgetShelfCodeLengthRule struct {
	MaxLength int
}

var _ CommissionBudgetRule = (*CommissionBudgetShelfCodeLengthRule)(nil)

func (c *CommissionBudgetShelfCodeLengthRule) Check(item *CommissionBudget) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionBudgetRequiredCodeRule struct {
	Message string
}

var _ CommissionBudgetRule = (*CommissionBudgetRequiredCodeRule)(nil)

func (c *CommissionBudgetRequiredCodeRule) Check(item *CommissionBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionBudgetCodeLengthRule struct {
	MaxLength int
}

var _ CommissionBudgetRule = (*CommissionBudgetCodeLengthRule)(nil)

func (c *CommissionBudgetCodeLengthRule) Check(item *CommissionBudget) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionBudgetValidator runs every rule of a commission budget.
type CommissionBudgetValidator struct {
	Rules []CommissionBudgetRule
}

func (c *CommissionBudgetValidator) Validate(item *CommissionBudget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionBudgetValidator) RequireValid(item *CommissionBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionBudgetValidator) ValidateAll(items []*CommissionBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionBudgetValidator() *CommissionBudgetValidator {
	return &CommissionBudgetValidator{
		Rules: []CommissionBudgetRule{
			&CommissionBudgetMinimumRangeRule{Min: 1.3, Max: 3588.7},
			&CommissionBudgetShelfCodeLengthRule{MaxLength: 16},
			&CommissionBudgetRequiredCodeRule{Message: "commission budget needs an entry"},
			&CommissionBudgetCodeLengthRule{MaxLength: 3600},
		},
	}
}

// CommissionBudgetStore keeps commission budgets by code.
type CommissionBudgetStore interface {
	Find(code string) (*CommissionBudget, bool)
	Save(item *CommissionBudget)
	Remove(code string) bool
	List() []*CommissionBudget
}

// MemoryCommissionBudgetStore keeps records in memory, in the order they were first saved.
type MemoryCommissionBudgetStore struct {
	Items map[string]*CommissionBudget
	Order []string
}

var _ CommissionBudgetStore = (*MemoryCommissionBudgetStore)(nil)

func (m *MemoryCommissionBudgetStore) Find(code string) (*CommissionBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionBudgetStore) Save(item *CommissionBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionBudgetStore) Remove(code string) bool {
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

func (m *MemoryCommissionBudgetStore) List() []*CommissionBudget {
	out := []*CommissionBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionBudgetStore() CommissionBudgetStore {
	return &MemoryCommissionBudgetStore{Items: map[string]*CommissionBudget{}, Order: []string{}}
}

// CachedCommissionBudgetStore serves reads from a short-lived cache in front of another store.
type CachedCommissionBudgetStore struct {
	Inner  CommissionBudgetStore
	Cache  *cache.TTLCache[*CommissionBudget]
	Hits   int
	Misses int
}

var _ CommissionBudgetStore = (*CachedCommissionBudgetStore)(nil)

func (c *CachedCommissionBudgetStore) Find(code string) (*CommissionBudget, bool) {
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

func (c *CachedCommissionBudgetStore) Save(item *CommissionBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionBudgetStore) List() []*CommissionBudget {
	return c.Inner.List()
}

func NewCachedCommissionBudgetStore(inner CommissionBudgetStore, ttl int, clockValue clock.Clock) CommissionBudgetStore {
	return &CachedCommissionBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionBudgetQuery selects commission budgets. Empty fields match all.
type CommissionBudgetQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CommissionBudgetQuery) Matches(item *CommissionBudget) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionBudgetQuery) Apply(items []*CommissionBudget) []*CommissionBudget {
	matched := collections.Filter(items, func(candidate *CommissionBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionBudgets(store CommissionBudgetStore, query *CommissionBudgetQuery) []*CommissionBudget {
	return query.Apply(store.List())
}

// CommissionBudgetReport totals of commission budgets by name.
type CommissionBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionBudgetReport) Render() string {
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

func BuildCommissionBudgetReport(title string, items []*CommissionBudget, clockValue clock.Clock) *CommissionBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &CommissionBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CommissionBudgetService moves commission budgets through their life cycle and keeps a journal of what it
// did.
type CommissionBudgetService struct {
	Store     CommissionBudgetStore
	Validator *CommissionBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionBudgetService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionBudgetService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission budget %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionBudgetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CommissionBudgetService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission budget %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionBudgetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CommissionBudgetService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCommissionBudgetService(store CommissionBudgetStore, clockValue clock.Clock) *CommissionBudgetService {
	return &CommissionBudgetService{
		Store:     store,
		Validator: DefaultCommissionBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// CommissionBudgetBudgetFit counts how many amounts fit in a budget of 42969.0, in order.
func CommissionBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42969.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCommissionBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
