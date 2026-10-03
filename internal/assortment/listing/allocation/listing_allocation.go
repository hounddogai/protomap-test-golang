// Package allocation holds the listing allocation records of assortment's listing work, and the rules,
// stores, and calculations around them.
package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingAllocationStatus where a listing allocation is in its life cycle.
type ListingAllocationStatus string

const (
	ListingAllocationStatusOpen     ListingAllocationStatus = "open"
	ListingAllocationStatusInReview ListingAllocationStatus = "in_review"
	ListingAllocationStatusResolved ListingAllocationStatus = "resolved"
	ListingAllocationStatusReopened ListingAllocationStatus = "reopened"
	ListingAllocationStatusArchived ListingAllocationStatus = "archived"
)

// ListingAllocation is a listing allocation. Its code is unique within a tenant.
type ListingAllocation struct {
	Code         string
	Title        string
	StartsAt     int
	Sequence     int
	Phone        string
	FloorValue   float64
	Amount       float64
	PromoCode    string
	Label        string
	ContactEmail string
	Margin       float64
	Status       ListingAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingAllocation) IsTerminal() bool {
	switch l.Status {
	case ListingAllocationStatusArchived:
		return true
	}
	return false
}

func (l *ListingAllocation) CanMoveTo(next ListingAllocationStatus) bool {
	switch l.Status {
	case ListingAllocationStatusOpen:
		switch next {
		case ListingAllocationStatusArchived:
			return true
		}
		return false
	case ListingAllocationStatusInReview:
		return next == ListingAllocationStatusReopened || next == ListingAllocationStatusArchived
	case ListingAllocationStatusResolved:
		return next == ListingAllocationStatusReopened
	case ListingAllocationStatusReopened:
		return next == ListingAllocationStatusArchived
	}
	return false
}

func (l *ListingAllocation) MoveTo(next ListingAllocationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing allocation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *ListingAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *ListingAllocation) EffectiveExposure() float64 {
	return math.Round((float64(l.Sequence)+l.Margin)*100) / 100
}

func (l *ListingAllocation) Copy() *ListingAllocation {
	return &ListingAllocation{
		Code:         l.Code,
		Title:        l.Title,
		StartsAt:     l.StartsAt,
		Sequence:     l.Sequence,
		Phone:        l.Phone,
		FloorValue:   l.FloorValue,
		Amount:       l.Amount,
		PromoCode:    l.PromoCode,
		Label:        l.Label,
		ContactEmail: l.ContactEmail,
		Margin:       l.Margin,
		Status:       l.Status,
	}
}

func (l *ListingAllocation) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingAllocation starts a listing allocation in status open.
func NewListingAllocation(code string, title string) *ListingAllocation {
	return &ListingAllocation{
		Code:         code,
		Title:        title,
		StartsAt:     0,
		Sequence:     0,
		Phone:        "",
		FloorValue:   0.0,
		Amount:       0.0,
		PromoCode:    "",
		Label:        "",
		ContactEmail: "",
		Margin:       0.0,
		Status:       ListingAllocationStatusOpen,
	}
}

// ListingAllocationRule is a rule a listing allocation must pass. Check returns its problems, or none.
type ListingAllocationRule interface {
	Check(item *ListingAllocation) []string
}

type ListingAllocationCodeLengthRule struct {
	MaxLength int
}

var _ ListingAllocationRule = (*ListingAllocationCodeLengthRule)(nil)

func (l *ListingAllocationCodeLengthRule) Check(item *ListingAllocation) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingAllocationPromoCodeLengthRule struct {
	MaxLength int
}

var _ ListingAllocationRule = (*ListingAllocationPromoCodeLengthRule)(nil)

func (l *ListingAllocationPromoCodeLengthRule) Check(item *ListingAllocation) []string {
	size := len(item.PromoCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingAllocationTitleLengthRule struct {
	MaxLength int
}

var _ ListingAllocationRule = (*ListingAllocationTitleLengthRule)(nil)

func (l *ListingAllocationTitleLengthRule) Check(item *ListingAllocation) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingAllocationValidator runs every rule of a listing allocation.
type ListingAllocationValidator struct {
	Rules []ListingAllocationRule
}

func (l *ListingAllocationValidator) Validate(item *ListingAllocation) []string {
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

func (l *ListingAllocationValidator) RequireValid(item *ListingAllocation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingAllocationValidator) ValidateAll(items []*ListingAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingAllocationValidator() *ListingAllocationValidator {
	return &ListingAllocationValidator{
		Rules: []ListingAllocationRule{
			&ListingAllocationCodeLengthRule{MaxLength: 80},
			&ListingAllocationPromoCodeLengthRule{MaxLength: 3600},
			&ListingAllocationTitleLengthRule{MaxLength: 64},
		},
	}
}

// ListingAllocationStore keeps listing allocations by code.
type ListingAllocationStore interface {
	Find(code string) (*ListingAllocation, bool)
	Save(item *ListingAllocation)
	Remove(code string) bool
	List() []*ListingAllocation
}

// MemoryListingAllocationStore keeps records in memory, in the order they were first saved.
type MemoryListingAllocationStore struct {
	Items map[string]*ListingAllocation
	Order []string
}

var _ ListingAllocationStore = (*MemoryListingAllocationStore)(nil)

func (m *MemoryListingAllocationStore) Find(code string) (*ListingAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingAllocationStore) Save(item *ListingAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingAllocationStore) Remove(code string) bool {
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

func (m *MemoryListingAllocationStore) List() []*ListingAllocation {
	out := []*ListingAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingAllocationStore() ListingAllocationStore {
	return &MemoryListingAllocationStore{Items: map[string]*ListingAllocation{}, Order: []string{}}
}

// CachedListingAllocationStore serves reads from a short-lived cache in front of another store.
type CachedListingAllocationStore struct {
	Inner  ListingAllocationStore
	Cache  *cache.TTLCache[*ListingAllocation]
	Hits   int
	Misses int
}

var _ ListingAllocationStore = (*CachedListingAllocationStore)(nil)

func (c *CachedListingAllocationStore) Find(code string) (*ListingAllocation, bool) {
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

func (c *CachedListingAllocationStore) Save(item *ListingAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingAllocationStore) List() []*ListingAllocation {
	return c.Inner.List()
}

func NewCachedListingAllocationStore(inner ListingAllocationStore, ttl int, clockValue clock.Clock) ListingAllocationStore {
	return &CachedListingAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingAllocationQuery selects listing allocations. Empty fields match all.
type ListingAllocationQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (l *ListingAllocationQuery) Matches(item *ListingAllocation) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.FloorValue < l.MinFloorValue {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingAllocationQuery) Apply(items []*ListingAllocation) []*ListingAllocation {
	matched := collections.Filter(items, func(candidate *ListingAllocation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingAllocations(store ListingAllocationStore, query *ListingAllocationQuery) []*ListingAllocation {
	return query.Apply(store.List())
}

// ListingAllocationReport totals of listing allocations by title.
type ListingAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingAllocationReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildListingAllocationReport(title string, items []*ListingAllocation, clockValue clock.Clock) *ListingAllocationReport {
	groups := collections.GroupBy(items, func(entry *ListingAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingAllocation) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingAllocationDesk moves listing allocations through their life cycle and keeps a journal of what it
// did.
type ListingAllocationDesk struct {
	Store     ListingAllocationStore
	Validator *ListingAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingAllocationDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingAllocationDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing allocation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingAllocationDesk) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing allocation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingAllocationDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewListingAllocationDesk(store ListingAllocationStore, clockValue clock.Clock) *ListingAllocationDesk {
	return &ListingAllocationDesk{
		Store:     store,
		Validator: DefaultListingAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ListingAllocationBudgetFit counts how many amounts fit in a budget of 73327.0, in order.
func ListingAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73327.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
