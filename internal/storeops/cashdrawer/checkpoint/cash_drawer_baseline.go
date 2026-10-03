package checkpoint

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

// CashDrawerBaselineStatus where a cash drawer baseline is in its life cycle.
type CashDrawerBaselineStatus string

const (
	CashDrawerBaselineStatusProposed  CashDrawerBaselineStatus = "proposed"
	CashDrawerBaselineStatusApproved  CashDrawerBaselineStatus = "approved"
	CashDrawerBaselineStatusRejected  CashDrawerBaselineStatus = "rejected"
	CashDrawerBaselineStatusWithdrawn CashDrawerBaselineStatus = "withdrawn"
)

// CashDrawerBaseline is a cash drawer baseline. Its code is unique within a tenant.
type CashDrawerBaseline struct {
	Code      string
	Title     string
	Capacity  int
	UnitPrice float64
	Label     string
	Status    CashDrawerBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerBaseline) IsTerminal() bool {
	switch c.Status {
	case CashDrawerBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (c *CashDrawerBaseline) CanMoveTo(next CashDrawerBaselineStatus) bool {
	switch c.Status {
	case CashDrawerBaselineStatusProposed:
		switch next {
		case CashDrawerBaselineStatusRejected, CashDrawerBaselineStatusWithdrawn:
			return true
		}
		return false
	case CashDrawerBaselineStatusApproved:
		return next == CashDrawerBaselineStatusRejected || next == CashDrawerBaselineStatusWithdrawn
	case CashDrawerBaselineStatusRejected:
		return next == CashDrawerBaselineStatusWithdrawn
	}
	return false
}

func (c *CashDrawerBaseline) MoveTo(next CashDrawerBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CashDrawerBaseline) AdjustedValue() float64 {
	return math.Round((c.UnitPrice+float64(c.Capacity))*100) / 100
}

func (c *CashDrawerBaseline) Copy() *CashDrawerBaseline {
	return &CashDrawerBaseline{
		Code:      c.Code,
		Title:     c.Title,
		Capacity:  c.Capacity,
		UnitPrice: c.UnitPrice,
		Label:     c.Label,
		Status:    c.Status,
	}
}

func (c *CashDrawerBaseline) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCashDrawerBaseline starts a cash drawer baseline in status proposed.
func NewCashDrawerBaseline(code string, title string) *CashDrawerBaseline {
	return &CashDrawerBaseline{
		Code:      code,
		Title:     title,
		Capacity:  0,
		UnitPrice: 0.0,
		Label:     "",
		Status:    CashDrawerBaselineStatusProposed,
	}
}

// CashDrawerBaselineRule is a rule a cash drawer baseline must pass. Check returns its problems, or none.
type CashDrawerBaselineRule interface {
	Check(item *CashDrawerBaseline) []string
}

type CashDrawerBaselineLabelLengthRule struct {
	MaxLength int
}

var _ CashDrawerBaselineRule = (*CashDrawerBaselineLabelLengthRule)(nil)

func (c *CashDrawerBaselineLabelLengthRule) Check(item *CashDrawerBaseline) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerBaselineCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerBaselineRule = (*CashDrawerBaselineCodePrefixRule)(nil)

func (c *CashDrawerBaselineCodePrefixRule) Check(item *CashDrawerBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerBaselineCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerBaselineRule = (*CashDrawerBaselineCodeLengthRule)(nil)

func (c *CashDrawerBaselineCodeLengthRule) Check(item *CashDrawerBaseline) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerBaselineUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerBaselineRule = (*CashDrawerBaselineUnitPriceRangeRule)(nil)

func (c *CashDrawerBaselineUnitPriceRangeRule) Check(item *CashDrawerBaseline) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerBaselineTitleLengthRule struct {
	MaxLength int
}

var _ CashDrawerBaselineRule = (*CashDrawerBaselineTitleLengthRule)(nil)

func (c *CashDrawerBaselineTitleLengthRule) Check(item *CashDrawerBaseline) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerBaselineValidator runs every rule of a cash drawer baseline.
type CashDrawerBaselineValidator struct {
	Rules []CashDrawerBaselineRule
}

func (c *CashDrawerBaselineValidator) Validate(item *CashDrawerBaseline) []string {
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

func (c *CashDrawerBaselineValidator) RequireValid(item *CashDrawerBaseline) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerBaselineValidator) ValidateAll(items []*CashDrawerBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerBaselineValidator() *CashDrawerBaselineValidator {
	return &CashDrawerBaselineValidator{
		Rules: []CashDrawerBaselineRule{
			&CashDrawerBaselineLabelLengthRule{MaxLength: 3600},
			&CashDrawerBaselineCodePrefixRule{Prefix: "OPS"},
			&CashDrawerBaselineCodeLengthRule{MaxLength: 64},
			&CashDrawerBaselineUnitPriceRangeRule{Min: 8.9, Max: 3056.7},
			&CashDrawerBaselineTitleLengthRule{MaxLength: 1000},
		},
	}
}

// CashDrawerBaselineStore keeps cash drawer baselines by code.
type CashDrawerBaselineStore interface {
	Find(code string) (*CashDrawerBaseline, bool)
	Save(item *CashDrawerBaseline)
	Remove(code string) bool
	List() []*CashDrawerBaseline
}

// MemoryCashDrawerBaselineStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerBaselineStore struct {
	Items map[string]*CashDrawerBaseline
	Order []string
}

var _ CashDrawerBaselineStore = (*MemoryCashDrawerBaselineStore)(nil)

func (m *MemoryCashDrawerBaselineStore) Find(code string) (*CashDrawerBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerBaselineStore) Save(item *CashDrawerBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerBaselineStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerBaselineStore) List() []*CashDrawerBaseline {
	out := []*CashDrawerBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerBaselineStore() CashDrawerBaselineStore {
	return &MemoryCashDrawerBaselineStore{Items: map[string]*CashDrawerBaseline{}, Order: []string{}}
}

// CachedCashDrawerBaselineStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerBaselineStore struct {
	Inner  CashDrawerBaselineStore
	Cache  *cache.TTLCache[*CashDrawerBaseline]
	Hits   int
	Misses int
}

var _ CashDrawerBaselineStore = (*CachedCashDrawerBaselineStore)(nil)

func (c *CachedCashDrawerBaselineStore) Find(code string) (*CashDrawerBaseline, bool) {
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

func (c *CachedCashDrawerBaselineStore) Save(item *CashDrawerBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerBaselineStore) List() []*CashDrawerBaseline {
	return c.Inner.List()
}

func NewCachedCashDrawerBaselineStore(inner CashDrawerBaselineStore, ttl int, clockValue clock.Clock) CashDrawerBaselineStore {
	return &CachedCashDrawerBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerBaselineQuery selects cash drawer baselines. Empty fields match all.
type CashDrawerBaselineQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CashDrawerBaselineQuery) Matches(item *CashDrawerBaseline) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerBaselineQuery) Apply(items []*CashDrawerBaseline) []*CashDrawerBaseline {
	matched := collections.Filter(items, func(candidate *CashDrawerBaseline) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerBaselines(store CashDrawerBaselineStore, query *CashDrawerBaselineQuery) []*CashDrawerBaseline {
	return query.Apply(store.List())
}

// CashDrawerBaselineView how screens and exports show a cash drawer baseline.
type CashDrawerBaselineView struct {
	CodeText    string
	Title       string
	Capacity    string
	UnitPrice   string
	Label       string
	StatusLabel string
}

func ToCashDrawerBaselineView(item *CashDrawerBaseline) *CashDrawerBaselineView {
	return &CashDrawerBaselineView{
		CodeText:    text.Truncate(item.Code, 40),
		Title:       item.Title,
		Capacity:    strconv.Itoa(item.Capacity),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Label:       text.Truncate(item.Label, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerBaselineViews(items []*CashDrawerBaseline) []*CashDrawerBaselineView {
	views := []*CashDrawerBaselineView{}
	for _, item := range items {
		views = append(views, ToCashDrawerBaselineView(item))
	}
	return views
}

func SumCashDrawerBaselineView(view *CashDrawerBaselineView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedCapacity) + parsedUnitPrice, nil
}

// CashDrawerBaselineReport totals of cash drawer baselines by title.
type CashDrawerBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerBaselineReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCashDrawerBaselineReport(title string, items []*CashDrawerBaseline, clockValue clock.Clock) *CashDrawerBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &CashDrawerBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CashDrawerBaselineCoordinator moves cash drawer baselines through their life cycle and keeps a journal of
// what it did.
type CashDrawerBaselineCoordinator struct {
	Store     CashDrawerBaselineStore
	Validator *CashDrawerBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CashDrawerBaselineCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerBaselineCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer baseline %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CashDrawerBaselineCoordinator) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer baseline %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CashDrawerBaselineCoordinator) Audit(cutoff int) int {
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

func NewCashDrawerBaselineCoordinator(store CashDrawerBaselineStore, clockValue clock.Clock) *CashDrawerBaselineCoordinator {
	return &CashDrawerBaselineCoordinator{
		Store:     store,
		Validator: DefaultCashDrawerBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CashDrawerBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CashDrawerBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
