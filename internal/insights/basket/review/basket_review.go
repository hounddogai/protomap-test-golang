// Package review holds the basket review records of insights's basket work, and the rules, stores, and
// calculations around them.
package review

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

// BasketReviewStatus where a basket review is in its life cycle.
type BasketReviewStatus string

const (
	BasketReviewStatusOpen     BasketReviewStatus = "open"
	BasketReviewStatusInReview BasketReviewStatus = "in_review"
	BasketReviewStatusResolved BasketReviewStatus = "resolved"
	BasketReviewStatusReopened BasketReviewStatus = "reopened"
	BasketReviewStatusArchived BasketReviewStatus = "archived"
)

// BasketReview is one basket review, with what the planners need to act on it.
type BasketReview struct {
	Code            string
	Name            string
	DurationMinutes int
	Active          bool
	FloorValue      float64
	VendorID        string
	ShelfCode       string
	Notes           string
	ListPrice       float64
	MarginRate      float64
	Channel         string
	Status          BasketReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketReview) IsTerminal() bool {
	switch b.Status {
	case BasketReviewStatusArchived:
		return true
	}
	return false
}

func (b *BasketReview) CanMoveTo(next BasketReviewStatus) bool {
	switch b.Status {
	case BasketReviewStatusOpen:
		switch next {
		case BasketReviewStatusResolved, BasketReviewStatusArchived:
			return true
		}
		return false
	case BasketReviewStatusInReview:
		switch next {
		case BasketReviewStatusResolved, BasketReviewStatusReopened:
			return true
		}
		return false
	case BasketReviewStatusResolved:
		return next == BasketReviewStatusArchived
	case BasketReviewStatusReopened:
		switch next {
		case BasketReviewStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BasketReview) MoveTo(next BasketReviewStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket review %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketReview) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Name)
}

func (b *BasketReview) NetLoad() float64 {
	return math.Round((b.MarginRate-b.ListPrice)*100) / 100
}

func (b *BasketReview) Copy() *BasketReview {
	return &BasketReview{
		Code:            b.Code,
		Name:            b.Name,
		DurationMinutes: b.DurationMinutes,
		Active:          b.Active,
		FloorValue:      b.FloorValue,
		VendorID:        b.VendorID,
		ShelfCode:       b.ShelfCode,
		Notes:           b.Notes,
		ListPrice:       b.ListPrice,
		MarginRate:      b.MarginRate,
		Channel:         b.Channel,
		Status:          b.Status,
	}
}

func (b *BasketReview) GroupKey() string {
	return text.Normalize(b.Channel)
}

// NewBasketReview starts a basket review in status open.
func NewBasketReview(code string, name string) *BasketReview {
	return &BasketReview{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Active:          false,
		FloorValue:      0.0,
		VendorID:        "",
		ShelfCode:       "",
		Notes:           "",
		ListPrice:       0.0,
		MarginRate:      0.0,
		Channel:         "",
		Status:          BasketReviewStatusOpen,
	}
}

// BasketReviewRule is a rule a basket review must pass. Check returns its problems, or none.
type BasketReviewRule interface {
	Check(item *BasketReview) []string
}

type BasketReviewVendorIDLengthRule struct {
	MaxLength int
}

var _ BasketReviewRule = (*BasketReviewVendorIDLengthRule)(nil)

func (b *BasketReviewVendorIDLengthRule) Check(item *BasketReview) []string {
	size := len(item.VendorID)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketReviewRequiredCodeRule struct {
	Message string
}

var _ BasketReviewRule = (*BasketReviewRequiredCodeRule)(nil)

func (b *BasketReviewRequiredCodeRule) Check(item *BasketReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketReviewActiveGuardRule struct {
	Limit int
}

var _ BasketReviewRule = (*BasketReviewActiveGuardRule)(nil)

func (b *BasketReviewActiveGuardRule) Check(item *BasketReview) []string {
	if item.Active && item.DurationMinutes > b.Limit {
		return []string{fmt.Sprintf("duration minutes %v exceeds %v while active", item.DurationMinutes, b.Limit)}
	}
	return []string{}
}

type BasketReviewDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ BasketReviewRule = (*BasketReviewDurationMinutesRangeRule)(nil)

func (b *BasketReviewDurationMinutesRangeRule) Check(item *BasketReview) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, b.Max))
	}
	return problems
}

type BasketReviewRequiredVendorIDRule struct {
	Message string
}

var _ BasketReviewRule = (*BasketReviewRequiredVendorIDRule)(nil)

func (b *BasketReviewRequiredVendorIDRule) Check(item *BasketReview) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketReviewValidator runs every rule of a basket review.
type BasketReviewValidator struct {
	Rules []BasketReviewRule
}

func (b *BasketReviewValidator) Validate(item *BasketReview) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketReviewValidator) RequireValid(item *BasketReview) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketReviewValidator) ValidateAll(items []*BasketReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketReviewValidator() *BasketReviewValidator {
	return &BasketReviewValidator{
		Rules: []BasketReviewRule{
			&BasketReviewVendorIDLengthRule{MaxLength: 255},
			&BasketReviewRequiredCodeRule{Message: "basket review needs an entry"},
			&BasketReviewActiveGuardRule{Limit: 64},
			&BasketReviewDurationMinutesRangeRule{Min: 80, Max: 86400},
			&BasketReviewRequiredVendorIDRule{Message: "basket review needs an entry"},
		},
	}
}

// BasketReviewStore keeps basket reviews by code.
type BasketReviewStore interface {
	Find(code string) (*BasketReview, bool)
	Save(item *BasketReview)
	Remove(code string) bool
	List() []*BasketReview
}

// MemoryBasketReviewStore keeps records in memory, in the order they were first saved.
type MemoryBasketReviewStore struct {
	Items map[string]*BasketReview
	Order []string
}

var _ BasketReviewStore = (*MemoryBasketReviewStore)(nil)

func (m *MemoryBasketReviewStore) Find(code string) (*BasketReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketReviewStore) Save(item *BasketReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketReviewStore) Remove(code string) bool {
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

func (m *MemoryBasketReviewStore) List() []*BasketReview {
	out := []*BasketReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketReviewStore() BasketReviewStore {
	return &MemoryBasketReviewStore{Items: map[string]*BasketReview{}, Order: []string{}}
}

// CachedBasketReviewStore serves reads from a short-lived cache in front of another store.
type CachedBasketReviewStore struct {
	Inner  BasketReviewStore
	Cache  *cache.TTLCache[*BasketReview]
	Hits   int
	Misses int
}

var _ BasketReviewStore = (*CachedBasketReviewStore)(nil)

func (c *CachedBasketReviewStore) Find(code string) (*BasketReview, bool) {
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

func (c *CachedBasketReviewStore) Save(item *BasketReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketReviewStore) List() []*BasketReview {
	return c.Inner.List()
}

func NewCachedBasketReviewStore(inner BasketReviewStore, ttl int, clockValue clock.Clock) BasketReviewStore {
	return &CachedBasketReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketReview](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketReviewQuery selects basket reviews. Empty fields match all.
type BasketReviewQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (b *BasketReviewQuery) Matches(item *BasketReview) bool {
	if b.Channel != "" && text.Normalize(item.Channel) != text.Normalize(b.Channel) {
		return false
	}
	if item.MarginRate < b.MinMarginRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketReviewQuery) Apply(items []*BasketReview) []*BasketReview {
	matched := collections.Filter(items, func(candidate *BasketReview) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketReviews(store BasketReviewStore, query *BasketReviewQuery) []*BasketReview {
	return query.Apply(store.List())
}

// BasketReviewReport totals of basket reviews by channel.
type BasketReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketReviewReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketReviewReport(title string, items []*BasketReview, clockValue clock.Clock) *BasketReviewReport {
	groups := collections.GroupBy(items, func(entry *BasketReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketReview) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketReviewDesk moves basket reviews through their life cycle and keeps a journal of what it did.
type BasketReviewDesk struct {
	Store     BasketReviewStore
	Validator *BasketReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BasketReviewDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketReviewDesk) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket review %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketReviewStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BasketReviewDesk) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket review %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketReviewStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BasketReviewDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketReviewDesk(store BasketReviewStore, clockValue clock.Clock) *BasketReviewDesk {
	return &BasketReviewDesk{
		Store:     store,
		Validator: DefaultBasketReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyBasketReview names the band a basket review score falls in.
func ClassifyBasketReview(score float64) string {
	if score < 29.4 {
		return "critical"
	}
	if score < 38.2 {
		return "medium"
	}
	if score < 95.4 {
		return "watch"
	}
	return "low"
}

// BasketReviewBudgetFit counts how many amounts fit in a budget of 21790.0, in order.
func BasketReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21790.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
