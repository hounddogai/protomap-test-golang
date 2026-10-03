package proposalbatch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalOverrideStatus where a order proposal override is in its life cycle.
type OrderProposalOverrideStatus string

const (
	OrderProposalOverrideStatusPlanned    OrderProposalOverrideStatus = "planned"
	OrderProposalOverrideStatusScheduled  OrderProposalOverrideStatus = "scheduled"
	OrderProposalOverrideStatusInProgress OrderProposalOverrideStatus = "in_progress"
	OrderProposalOverrideStatusCompleted  OrderProposalOverrideStatus = "completed"
	OrderProposalOverrideStatusCancelled  OrderProposalOverrideStatus = "cancelled"
)

// OrderProposalOverride is a order proposal override as the order proposal team keeps it.
type OrderProposalOverride struct {
	Code       string
	Title      string
	Attempts   int
	MarginRate float64
	Revision   int
	Currency   string
	Maximum    float64
	Status     OrderProposalOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalOverride) IsTerminal() bool {
	switch o.Status {
	case OrderProposalOverrideStatusCancelled:
		return true
	}
	return false
}

func (o *OrderProposalOverride) CanMoveTo(next OrderProposalOverrideStatus) bool {
	switch o.Status {
	case OrderProposalOverrideStatusPlanned:
		switch next {
		case OrderProposalOverrideStatusInProgress, OrderProposalOverrideStatusCompleted:
			return true
		}
		return false
	case OrderProposalOverrideStatusScheduled:
		return next == OrderProposalOverrideStatusInProgress || next == OrderProposalOverrideStatusCancelled
	case OrderProposalOverrideStatusInProgress:
		return next == OrderProposalOverrideStatusCompleted || next == OrderProposalOverrideStatusCancelled
	case OrderProposalOverrideStatusCompleted:
		return next == OrderProposalOverrideStatusCancelled
	}
	return false
}

func (o *OrderProposalOverride) MoveTo(next OrderProposalOverrideStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal override %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Revision += 1
	return nil
}

func (o *OrderProposalOverride) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OrderProposalOverride) ProjectedTotal() float64 {
	return math.Round(o.Maximum*float64(o.Attempts)*100) / 100
}

func (o *OrderProposalOverride) Copy() *OrderProposalOverride {
	return &OrderProposalOverride{
		Code:       o.Code,
		Title:      o.Title,
		Attempts:   o.Attempts,
		MarginRate: o.MarginRate,
		Revision:   o.Revision,
		Currency:   o.Currency,
		Maximum:    o.Maximum,
		Status:     o.Status,
	}
}

func (o *OrderProposalOverride) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOrderProposalOverride starts a order proposal override in status planned.
func NewOrderProposalOverride(code string, title string) *OrderProposalOverride {
	return &OrderProposalOverride{
		Code:       code,
		Title:      title,
		Attempts:   0,
		MarginRate: 0.0,
		Revision:   0,
		Currency:   "",
		Maximum:    0.0,
		Status:     OrderProposalOverrideStatusPlanned,
	}
}

// OrderProposalOverrideRule is a rule a order proposal override must pass. Check returns its problems, or
// none.
type OrderProposalOverrideRule interface {
	Check(item *OrderProposalOverride) []string
}

type OrderProposalOverrideRequiredCurrencyRule struct {
	Message string
}

var _ OrderProposalOverrideRule = (*OrderProposalOverrideRequiredCurrencyRule)(nil)

func (o *OrderProposalOverrideRequiredCurrencyRule) Check(item *OrderProposalOverride) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalOverrideRevisionRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalOverrideRule = (*OrderProposalOverrideRevisionRangeRule)(nil)

func (o *OrderProposalOverrideRevisionRangeRule) Check(item *OrderProposalOverride) []string {
	value := item.Revision
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalOverrideRequiredCodeRule struct {
	Message string
}

var _ OrderProposalOverrideRule = (*OrderProposalOverrideRequiredCodeRule)(nil)

func (o *OrderProposalOverrideRequiredCodeRule) Check(item *OrderProposalOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalOverrideCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalOverrideRule = (*OrderProposalOverrideCodeLengthRule)(nil)

func (o *OrderProposalOverrideCodeLengthRule) Check(item *OrderProposalOverride) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalOverrideCodePrefixRule struct {
	Prefix string
}

var _ OrderProposalOverrideRule = (*OrderProposalOverrideCodePrefixRule)(nil)

func (o *OrderProposalOverrideCodePrefixRule) Check(item *OrderProposalOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OrderProposalOverrideValidator runs every rule of a order proposal override.
type OrderProposalOverrideValidator struct {
	Rules []OrderProposalOverrideRule
}

func (o *OrderProposalOverrideValidator) Validate(item *OrderProposalOverride) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalOverrideValidator) RequireValid(item *OrderProposalOverride) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalOverrideValidator) ValidateAll(items []*OrderProposalOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalOverrideValidator() *OrderProposalOverrideValidator {
	return &OrderProposalOverrideValidator{
		Rules: []OrderProposalOverrideRule{
			&OrderProposalOverrideRequiredCurrencyRule{Message: "order proposal override needs this field"},
			&OrderProposalOverrideRevisionRangeRule{Min: 16, Max: 1000},
			&OrderProposalOverrideRequiredCodeRule{Message: "order proposal override needs a value"},
			&OrderProposalOverrideCodeLengthRule{MaxLength: 255},
			&OrderProposalOverrideCodePrefixRule{Prefix: "X"},
		},
	}
}

// OrderProposalOverrideStore keeps order proposal overrides by code.
type OrderProposalOverrideStore interface {
	Find(code string) (*OrderProposalOverride, bool)
	Save(item *OrderProposalOverride)
	Remove(code string) bool
	List() []*OrderProposalOverride
}

// MemoryOrderProposalOverrideStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalOverrideStore struct {
	Items map[string]*OrderProposalOverride
	Order []string
}

var _ OrderProposalOverrideStore = (*MemoryOrderProposalOverrideStore)(nil)

func (m *MemoryOrderProposalOverrideStore) Find(code string) (*OrderProposalOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalOverrideStore) Save(item *OrderProposalOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalOverrideStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalOverrideStore) List() []*OrderProposalOverride {
	out := []*OrderProposalOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalOverrideStore() OrderProposalOverrideStore {
	return &MemoryOrderProposalOverrideStore{Items: map[string]*OrderProposalOverride{}, Order: []string{}}
}

// CachedOrderProposalOverrideStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalOverrideStore struct {
	Inner  OrderProposalOverrideStore
	Cache  *cache.TTLCache[*OrderProposalOverride]
	Hits   int
	Misses int
}

var _ OrderProposalOverrideStore = (*CachedOrderProposalOverrideStore)(nil)

func (c *CachedOrderProposalOverrideStore) Find(code string) (*OrderProposalOverride, bool) {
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

func (c *CachedOrderProposalOverrideStore) Save(item *OrderProposalOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalOverrideStore) List() []*OrderProposalOverride {
	return c.Inner.List()
}

func NewCachedOrderProposalOverrideStore(inner OrderProposalOverrideStore, ttl int, clockValue clock.Clock) OrderProposalOverrideStore {
	return &CachedOrderProposalOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalOverrideQuery selects order proposal overrides. Empty fields match all.
type OrderProposalOverrideQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OrderProposalOverrideQuery) Matches(item *OrderProposalOverride) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalOverrideQuery) Apply(items []*OrderProposalOverride) []*OrderProposalOverride {
	matched := collections.Filter(items, func(candidate *OrderProposalOverride) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalOverrides(store OrderProposalOverrideStore, query *OrderProposalOverrideQuery) []*OrderProposalOverride {
	return query.Apply(store.List())
}

// OrderProposalOverrideReport totals of order proposal overrides by title.
type OrderProposalOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OrderProposalOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OrderProposalOverrideReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOrderProposalOverrideReport(title string, items []*OrderProposalOverride, clockValue clock.Clock) *OrderProposalOverrideReport {
	groups := collections.GroupBy(items, func(entry *OrderProposalOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OrderProposalOverride) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &OrderProposalOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OrderProposalOverrideDesk moves order proposal overrides through their life cycle and keeps a journal of
// what it did.
type OrderProposalOverrideDesk struct {
	Store     OrderProposalOverrideStore
	Validator *OrderProposalOverrideValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OrderProposalOverrideDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OrderProposalOverrideDesk) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal override %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OrderProposalOverrideStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OrderProposalOverrideDesk) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("order proposal override %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OrderProposalOverrideStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OrderProposalOverrideDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOrderProposalOverrideDesk(store OrderProposalOverrideStore, clockValue clock.Clock) *OrderProposalOverrideDesk {
	return &OrderProposalOverrideDesk{
		Store:     store,
		Validator: DefaultOrderProposalOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// OrderProposalOverrideBudgetFit counts how many amounts fit in a budget of 14567.0, in order.
func OrderProposalOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14567.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OrderProposalOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeOrderProposalOverride runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalOverride() int {
	policy := retry.DefaultPolicy("order-proposal-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOrderProposalOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
