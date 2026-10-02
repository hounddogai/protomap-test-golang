// Package budget holds the listing quality budget records of marketplace's listing quality work, and the
// rules, stores, and calculations around them.
package budget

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

// ListingQualityBudgetStatus where a listing quality budget is in its life cycle.
type ListingQualityBudgetStatus string

const (
	ListingQualityBudgetStatusPlanned    ListingQualityBudgetStatus = "planned"
	ListingQualityBudgetStatusScheduled  ListingQualityBudgetStatus = "scheduled"
	ListingQualityBudgetStatusInProgress ListingQualityBudgetStatus = "in_progress"
	ListingQualityBudgetStatusCompleted  ListingQualityBudgetStatus = "completed"
	ListingQualityBudgetStatusCancelled  ListingQualityBudgetStatus = "cancelled"
)

// ListingQualityBudget is a listing quality budget as the listing quality team keeps it.
type ListingQualityBudget struct {
	Code       string
	Name       string
	MarginRate float64
	Visible    bool
	StoreID    string
	Title      string
	Status     ListingQualityBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityBudget) IsTerminal() bool {
	switch l.Status {
	case ListingQualityBudgetStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityBudget) CanMoveTo(next ListingQualityBudgetStatus) bool {
	switch l.Status {
	case ListingQualityBudgetStatusPlanned:
		switch next {
		case ListingQualityBudgetStatusScheduled, ListingQualityBudgetStatusInProgress:
			return true
		}
		return false
	case ListingQualityBudgetStatusScheduled:
		return next == ListingQualityBudgetStatusCancelled
	case ListingQualityBudgetStatusInProgress:
		return next == ListingQualityBudgetStatusCompleted
	case ListingQualityBudgetStatusCompleted:
		switch next {
		case ListingQualityBudgetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityBudget) MoveTo(next ListingQualityBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityBudget) Label() string {
	return fmt.Sprintf("%v %v", "listing quality budget", l.Code)
}

func (l *ListingQualityBudget) MeasuredValue() float64 {
	return l.MarginRate
}

func (l *ListingQualityBudget) Copy() *ListingQualityBudget {
	return &ListingQualityBudget{
		Code:       l.Code,
		Name:       l.Name,
		MarginRate: l.MarginRate,
		Visible:    l.Visible,
		StoreID:    l.StoreID,
		Title:      l.Title,
		Status:     l.Status,
	}
}

func (l *ListingQualityBudget) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingQualityBudget starts a listing quality budget in status planned.
func NewListingQualityBudget(code string, name string) *ListingQualityBudget {
	return &ListingQualityBudget{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		Visible:    false,
		StoreID:    "",
		Title:      "",
		Status:     ListingQualityBudgetStatusPlanned,
	}
}

// ListingQualityBudgetRule is a rule a listing quality budget must pass. Check returns its problems, or none.
type ListingQualityBudgetRule interface {
	Check(item *ListingQualityBudget) []string
}

type ListingQualityBudgetRequiredTitleRule struct {
	Message string
}

var _ ListingQualityBudgetRule = (*ListingQualityBudgetRequiredTitleRule)(nil)

func (l *ListingQualityBudgetRequiredTitleRule) Check(item *ListingQualityBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityBudgetNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityBudgetRule = (*ListingQualityBudgetNameLengthRule)(nil)

func (l *ListingQualityBudgetNameLengthRule) Check(item *ListingQualityBudget) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityBudgetTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualityBudgetRule = (*ListingQualityBudgetTitleLengthRule)(nil)

func (l *ListingQualityBudgetTitleLengthRule) Check(item *ListingQualityBudget) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityBudgetRequiredStoreIDRule struct {
	Message string
}

var _ ListingQualityBudgetRule = (*ListingQualityBudgetRequiredStoreIDRule)(nil)

func (l *ListingQualityBudgetRequiredStoreIDRule) Check(item *ListingQualityBudget) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityBudgetValidator runs every rule of a listing quality budget.
type ListingQualityBudgetValidator struct {
	Rules []ListingQualityBudgetRule
}

func (l *ListingQualityBudgetValidator) Validate(item *ListingQualityBudget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingQualityBudgetValidator) RequireValid(item *ListingQualityBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityBudgetValidator) ValidateAll(items []*ListingQualityBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityBudgetValidator() *ListingQualityBudgetValidator {
	return &ListingQualityBudgetValidator{
		Rules: []ListingQualityBudgetRule{
			&ListingQualityBudgetRequiredTitleRule{Message: "listing quality budget needs this field"},
			&ListingQualityBudgetNameLengthRule{MaxLength: 32},
			&ListingQualityBudgetTitleLengthRule{MaxLength: 64},
			&ListingQualityBudgetRequiredStoreIDRule{Message: "listing quality budget needs an entry"},
		},
	}
}

// ListingQualityBudgetStore keeps listing quality budgets by code.
type ListingQualityBudgetStore interface {
	Find(code string) (*ListingQualityBudget, bool)
	Save(item *ListingQualityBudget)
	Remove(code string) bool
	List() []*ListingQualityBudget
}

// MemoryListingQualityBudgetStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityBudgetStore struct {
	Items map[string]*ListingQualityBudget
	Order []string
}

var _ ListingQualityBudgetStore = (*MemoryListingQualityBudgetStore)(nil)

func (m *MemoryListingQualityBudgetStore) Find(code string) (*ListingQualityBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityBudgetStore) Save(item *ListingQualityBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityBudgetStore) Remove(code string) bool {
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

func (m *MemoryListingQualityBudgetStore) List() []*ListingQualityBudget {
	out := []*ListingQualityBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityBudgetStore() ListingQualityBudgetStore {
	return &MemoryListingQualityBudgetStore{Items: map[string]*ListingQualityBudget{}, Order: []string{}}
}

// CachedListingQualityBudgetStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityBudgetStore struct {
	Inner  ListingQualityBudgetStore
	Cache  *cache.TTLCache[*ListingQualityBudget]
	Hits   int
	Misses int
}

var _ ListingQualityBudgetStore = (*CachedListingQualityBudgetStore)(nil)

func (c *CachedListingQualityBudgetStore) Find(code string) (*ListingQualityBudget, bool) {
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

func (c *CachedListingQualityBudgetStore) Save(item *ListingQualityBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityBudgetStore) List() []*ListingQualityBudget {
	return c.Inner.List()
}

func NewCachedListingQualityBudgetStore(inner ListingQualityBudgetStore, ttl int, clockValue clock.Clock) ListingQualityBudgetStore {
	return &CachedListingQualityBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityBudgetQuery selects listing quality budgets. Empty fields match all.
type ListingQualityBudgetQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *ListingQualityBudgetQuery) Matches(item *ListingQualityBudget) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.MarginRate < l.MinMarginRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityBudgetQuery) Apply(items []*ListingQualityBudget) []*ListingQualityBudget {
	matched := collections.Filter(items, func(candidate *ListingQualityBudget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityBudgets(store ListingQualityBudgetStore, query *ListingQualityBudgetQuery) []*ListingQualityBudget {
	return query.Apply(store.List())
}

// ListingQualityBudgetReport totals of listing quality budgets by name.
type ListingQualityBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityBudgetReport) Render() string {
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

func BuildListingQualityBudgetReport(title string, items []*ListingQualityBudget, clockValue clock.Clock) *ListingQualityBudgetReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityBudget) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityBudgetDesk moves listing quality budgets through their life cycle and keeps a journal of what
// it did.
type ListingQualityBudgetDesk struct {
	Store     ListingQualityBudgetStore
	Validator *ListingQualityBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualityBudgetDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityBudgetDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality budget %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityBudgetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityBudgetDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality budget %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityBudgetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityBudgetDesk) Sweep(cutoff int) int {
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

func NewListingQualityBudgetDesk(store ListingQualityBudgetStore, clockValue clock.Clock) *ListingQualityBudgetDesk {
	return &ListingQualityBudgetDesk{
		Store:     store,
		Validator: DefaultListingQualityBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ListingQualityBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeListingQualityBudgetCode puts a listing quality budget code in its canonical LQB- form.
func NormalizeListingQualityBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQB-") {
		return clean
	}
	return fmt.Sprintf("LQB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeListingQualityBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
