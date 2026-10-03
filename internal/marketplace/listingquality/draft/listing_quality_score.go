package draft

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

// ListingQualityScoreStatus where a listing quality score is in its life cycle.
type ListingQualityScoreStatus string

const (
	ListingQualityScoreStatusOpen     ListingQualityScoreStatus = "open"
	ListingQualityScoreStatusInReview ListingQualityScoreStatus = "in_review"
	ListingQualityScoreStatusResolved ListingQualityScoreStatus = "resolved"
	ListingQualityScoreStatusReopened ListingQualityScoreStatus = "reopened"
	ListingQualityScoreStatusArchived ListingQualityScoreStatus = "archived"
)

// ListingQualityScore is the record of a listing quality score and its current status.
type ListingQualityScore struct {
	Code       string
	Label      string
	Ceiling    float64
	StartsAt   int
	Visible    bool
	BasketSize int
	SKU        string
	Pinned     bool
	Status     ListingQualityScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityScore) IsTerminal() bool {
	switch l.Status {
	case ListingQualityScoreStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualityScore) CanMoveTo(next ListingQualityScoreStatus) bool {
	switch l.Status {
	case ListingQualityScoreStatusOpen:
		return next == ListingQualityScoreStatusArchived
	case ListingQualityScoreStatusInReview:
		return next == ListingQualityScoreStatusResolved || next == ListingQualityScoreStatusReopened
	case ListingQualityScoreStatusResolved:
		switch next {
		case ListingQualityScoreStatusArchived:
			return true
		}
		return false
	case ListingQualityScoreStatusReopened:
		switch next {
		case ListingQualityScoreStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityScore) MoveTo(next ListingQualityScoreStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality score %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality score", l.Code)
}

func (l *ListingQualityScore) AdjustedExposure() float64 {
	return math.Round((float64(l.StartsAt)+l.Ceiling)*100) / 100
}

func (l *ListingQualityScore) Copy() *ListingQualityScore {
	return &ListingQualityScore{
		Code:       l.Code,
		Label:      l.Label,
		Ceiling:    l.Ceiling,
		StartsAt:   l.StartsAt,
		Visible:    l.Visible,
		BasketSize: l.BasketSize,
		SKU:        l.SKU,
		Pinned:     l.Pinned,
		Status:     l.Status,
	}
}

func (l *ListingQualityScore) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewListingQualityScore starts a listing quality score in status open.
func NewListingQualityScore(code string, label string) *ListingQualityScore {
	return &ListingQualityScore{
		Code:       code,
		Label:      label,
		Ceiling:    0.0,
		StartsAt:   0,
		Visible:    false,
		BasketSize: 0,
		SKU:        "",
		Pinned:     false,
		Status:     ListingQualityScoreStatusOpen,
	}
}

// ListingQualityScoreRule is a rule a listing quality score must pass. Check returns its problems, or none.
type ListingQualityScoreRule interface {
	Check(item *ListingQualityScore) []string
}

type ListingQualityScoreSKULengthRule struct {
	MaxLength int
}

var _ ListingQualityScoreRule = (*ListingQualityScoreSKULengthRule)(nil)

func (l *ListingQualityScoreSKULengthRule) Check(item *ListingQualityScore) []string {
	size := len(item.SKU)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityScoreRequiredSKURule struct {
	Message string
}

var _ ListingQualityScoreRule = (*ListingQualityScoreRequiredSKURule)(nil)

func (l *ListingQualityScoreRequiredSKURule) Check(item *ListingQualityScore) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityScoreCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityScoreRule = (*ListingQualityScoreCodePrefixRule)(nil)

func (l *ListingQualityScoreCodePrefixRule) Check(item *ListingQualityScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityScoreLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityScoreRule = (*ListingQualityScoreLabelLengthRule)(nil)

func (l *ListingQualityScoreLabelLengthRule) Check(item *ListingQualityScore) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityScoreStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityScoreRule = (*ListingQualityScoreStartsAtRangeRule)(nil)

func (l *ListingQualityScoreStartsAtRangeRule) Check(item *ListingQualityScore) []string {
	value := item.StartsAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, l.Max))
	}
	return problems
}

// ListingQualityScoreValidator runs every rule of a listing quality score.
type ListingQualityScoreValidator struct {
	Rules []ListingQualityScoreRule
}

func (l *ListingQualityScoreValidator) Validate(item *ListingQualityScore) []string {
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

func (l *ListingQualityScoreValidator) RequireValid(item *ListingQualityScore) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityScoreValidator) ValidateAll(items []*ListingQualityScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityScoreValidator() *ListingQualityScoreValidator {
	return &ListingQualityScoreValidator{
		Rules: []ListingQualityScoreRule{
			&ListingQualityScoreSKULengthRule{MaxLength: 80},
			&ListingQualityScoreRequiredSKURule{Message: "listing quality score needs an entry"},
			&ListingQualityScoreCodePrefixRule{Prefix: "ACM"},
			&ListingQualityScoreLabelLengthRule{MaxLength: 16},
			&ListingQualityScoreStartsAtRangeRule{Min: 64, Max: 86400},
		},
	}
}

// ListingQualityScoreStore keeps listing quality scores by code.
type ListingQualityScoreStore interface {
	Find(code string) (*ListingQualityScore, bool)
	Save(item *ListingQualityScore)
	Remove(code string) bool
	List() []*ListingQualityScore
}

// MemoryListingQualityScoreStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityScoreStore struct {
	Items map[string]*ListingQualityScore
	Order []string
}

var _ ListingQualityScoreStore = (*MemoryListingQualityScoreStore)(nil)

func (m *MemoryListingQualityScoreStore) Find(code string) (*ListingQualityScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityScoreStore) Save(item *ListingQualityScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityScoreStore) Remove(code string) bool {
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

func (m *MemoryListingQualityScoreStore) List() []*ListingQualityScore {
	out := []*ListingQualityScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityScoreStore() ListingQualityScoreStore {
	return &MemoryListingQualityScoreStore{Items: map[string]*ListingQualityScore{}, Order: []string{}}
}

// CachedListingQualityScoreStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityScoreStore struct {
	Inner  ListingQualityScoreStore
	Cache  *cache.TTLCache[*ListingQualityScore]
	Hits   int
	Misses int
}

var _ ListingQualityScoreStore = (*CachedListingQualityScoreStore)(nil)

func (c *CachedListingQualityScoreStore) Find(code string) (*ListingQualityScore, bool) {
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

func (c *CachedListingQualityScoreStore) Save(item *ListingQualityScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityScoreStore) List() []*ListingQualityScore {
	return c.Inner.List()
}

func NewCachedListingQualityScoreStore(inner ListingQualityScoreStore, ttl int, clockValue clock.Clock) ListingQualityScoreStore {
	return &CachedListingQualityScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityScore](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityScoreQuery selects listing quality scores. Empty fields match all.
type ListingQualityScoreQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (l *ListingQualityScoreQuery) Matches(item *ListingQualityScore) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Ceiling < l.MinCeiling {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityScoreQuery) Apply(items []*ListingQualityScore) []*ListingQualityScore {
	matched := collections.Filter(items, func(candidate *ListingQualityScore) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityScores(store ListingQualityScoreStore, query *ListingQualityScoreQuery) []*ListingQualityScore {
	return query.Apply(store.List())
}

// ListingQualityScoreReport totals of listing quality scores by label.
type ListingQualityScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityScoreReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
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

func BuildListingQualityScoreReport(title string, items []*ListingQualityScore, clockValue clock.Clock) *ListingQualityScoreReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityScore) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityScoreDesk moves listing quality scores through their life cycle and keeps a journal of what
// it did.
type ListingQualityScoreDesk struct {
	Store     ListingQualityScoreStore
	Validator *ListingQualityScoreValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualityScoreDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityScoreDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality score %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityScoreStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingQualityScoreDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality score %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityScoreStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingQualityScoreDesk) Scan(cutoff int) int {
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

func NewListingQualityScoreDesk(store ListingQualityScoreStore, clockValue clock.Clock) *ListingQualityScoreDesk {
	return &ListingQualityScoreDesk{
		Store:     store,
		Validator: DefaultListingQualityScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ListingQualityScoreBudgetFit counts how many amounts fit in a budget of 52922.0, in order.
func ListingQualityScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52922.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeListingQualityScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
