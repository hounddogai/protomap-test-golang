package estimate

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

// ListingQualityLedgerStatus where a listing quality ledger is in its life cycle.
type ListingQualityLedgerStatus string

const (
	ListingQualityLedgerStatusOpen     ListingQualityLedgerStatus = "open"
	ListingQualityLedgerStatusInReview ListingQualityLedgerStatus = "in_review"
	ListingQualityLedgerStatusResolved ListingQualityLedgerStatus = "resolved"
	ListingQualityLedgerStatusReopened ListingQualityLedgerStatus = "reopened"
	ListingQualityLedgerStatusArchived ListingQualityLedgerStatus = "archived"
)

// ListingQualityLedger is the record of a listing quality ledger and its current status.
type ListingQualityLedger struct {
	Code      string
	Label     string
	Version   int
	Threshold float64
	Segment   string
	Margin    float64
	Archived  bool
	OwnerID   string
	Category  string
	Notes     string
	Rate      float64
	Status    ListingQualityLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityLedger) IsTerminal() bool {
	switch l.Status {
	case ListingQualityLedgerStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualityLedger) CanMoveTo(next ListingQualityLedgerStatus) bool {
	switch l.Status {
	case ListingQualityLedgerStatusOpen:
		switch next {
		case ListingQualityLedgerStatusInReview, ListingQualityLedgerStatusArchived:
			return true
		}
		return false
	case ListingQualityLedgerStatusInReview:
		switch next {
		case ListingQualityLedgerStatusReopened:
			return true
		}
		return false
	case ListingQualityLedgerStatusResolved:
		return next == ListingQualityLedgerStatusReopened || next == ListingQualityLedgerStatusArchived
	case ListingQualityLedgerStatusReopened:
		return next == ListingQualityLedgerStatusArchived
	}
	return false
}

func (l *ListingQualityLedger) MoveTo(next ListingQualityLedgerStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality ledger %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *ListingQualityLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality ledger", l.Code)
}

func (l *ListingQualityLedger) ProjectedExposure() float64 {
	return math.Round((l.Rate+l.Threshold)*100) / 100
}

func (l *ListingQualityLedger) Copy() *ListingQualityLedger {
	return &ListingQualityLedger{
		Code:      l.Code,
		Label:     l.Label,
		Version:   l.Version,
		Threshold: l.Threshold,
		Segment:   l.Segment,
		Margin:    l.Margin,
		Archived:  l.Archived,
		OwnerID:   l.OwnerID,
		Category:  l.Category,
		Notes:     l.Notes,
		Rate:      l.Rate,
		Status:    l.Status,
	}
}

func (l *ListingQualityLedger) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewListingQualityLedger starts a listing quality ledger in status open.
func NewListingQualityLedger(code string, label string) *ListingQualityLedger {
	return &ListingQualityLedger{
		Code:      code,
		Label:     label,
		Version:   0,
		Threshold: 0.0,
		Segment:   "",
		Margin:    0.0,
		Archived:  false,
		OwnerID:   "",
		Category:  "",
		Notes:     "",
		Rate:      0.0,
		Status:    ListingQualityLedgerStatusOpen,
	}
}

// ListingQualityLedgerRule is a rule a listing quality ledger must pass. Check returns its problems, or none.
type ListingQualityLedgerRule interface {
	Check(item *ListingQualityLedger) []string
}

type ListingQualityLedgerRequiredLabelRule struct {
	Message string
}

var _ ListingQualityLedgerRule = (*ListingQualityLedgerRequiredLabelRule)(nil)

func (l *ListingQualityLedgerRequiredLabelRule) Check(item *ListingQualityLedger) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityLedgerRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityLedgerRule = (*ListingQualityLedgerRateRangeRule)(nil)

func (l *ListingQualityLedgerRateRangeRule) Check(item *ListingQualityLedger) []string {
	value := item.Rate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityLedgerCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityLedgerRule = (*ListingQualityLedgerCodePrefixRule)(nil)

func (l *ListingQualityLedgerCodePrefixRule) Check(item *ListingQualityLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// ListingQualityLedgerValidator runs every rule of a listing quality ledger.
type ListingQualityLedgerValidator struct {
	Rules []ListingQualityLedgerRule
}

func (l *ListingQualityLedgerValidator) Validate(item *ListingQualityLedger) []string {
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

func (l *ListingQualityLedgerValidator) RequireValid(item *ListingQualityLedger) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityLedgerValidator) ValidateAll(items []*ListingQualityLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityLedgerValidator() *ListingQualityLedgerValidator {
	return &ListingQualityLedgerValidator{
		Rules: []ListingQualityLedgerRule{
			&ListingQualityLedgerRequiredLabelRule{Message: "listing quality ledger needs an entry"},
			&ListingQualityLedgerRateRangeRule{Min: 5.7, Max: 4734.2},
			&ListingQualityLedgerCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ListingQualityLedgerStore keeps listing quality ledgers by code.
type ListingQualityLedgerStore interface {
	Find(code string) (*ListingQualityLedger, bool)
	Save(item *ListingQualityLedger)
	Remove(code string) bool
	List() []*ListingQualityLedger
}

// MemoryListingQualityLedgerStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityLedgerStore struct {
	Items map[string]*ListingQualityLedger
	Order []string
}

var _ ListingQualityLedgerStore = (*MemoryListingQualityLedgerStore)(nil)

func (m *MemoryListingQualityLedgerStore) Find(code string) (*ListingQualityLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityLedgerStore) Save(item *ListingQualityLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityLedgerStore) Remove(code string) bool {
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

func (m *MemoryListingQualityLedgerStore) List() []*ListingQualityLedger {
	out := []*ListingQualityLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityLedgerStore() ListingQualityLedgerStore {
	return &MemoryListingQualityLedgerStore{Items: map[string]*ListingQualityLedger{}, Order: []string{}}
}

// CachedListingQualityLedgerStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityLedgerStore struct {
	Inner  ListingQualityLedgerStore
	Cache  *cache.TTLCache[*ListingQualityLedger]
	Hits   int
	Misses int
}

var _ ListingQualityLedgerStore = (*CachedListingQualityLedgerStore)(nil)

func (c *CachedListingQualityLedgerStore) Find(code string) (*ListingQualityLedger, bool) {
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

func (c *CachedListingQualityLedgerStore) Save(item *ListingQualityLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityLedgerStore) List() []*ListingQualityLedger {
	return c.Inner.List()
}

func NewCachedListingQualityLedgerStore(inner ListingQualityLedgerStore, ttl int, clockValue clock.Clock) ListingQualityLedgerStore {
	return &CachedListingQualityLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityLedgerQuery selects listing quality ledgers. Empty fields match all.
type ListingQualityLedgerQuery struct {
	Segment    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (l *ListingQualityLedgerQuery) Matches(item *ListingQualityLedger) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Version < l.MinVersion {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityLedgerQuery) Apply(items []*ListingQualityLedger) []*ListingQualityLedger {
	matched := collections.Filter(items, func(candidate *ListingQualityLedger) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityLedgers(store ListingQualityLedgerStore, query *ListingQualityLedgerQuery) []*ListingQualityLedger {
	return query.Apply(store.List())
}

// ListingQualityLedgerReport totals of listing quality ledgers by segment.
type ListingQualityLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityLedgerReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"segment", "count", "total", "share"})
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

func BuildListingQualityLedgerReport(title string, items []*ListingQualityLedger, clockValue clock.Clock) *ListingQualityLedgerReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityLedger) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityLedgerDesk moves listing quality ledgers through their life cycle and keeps a journal of what
// it did.
type ListingQualityLedgerDesk struct {
	Store     ListingQualityLedgerStore
	Validator *ListingQualityLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualityLedgerDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityLedgerDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality ledger %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityLedgerStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingQualityLedgerDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality ledger %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityLedgerStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingQualityLedgerDesk) Audit(cutoff int) int {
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

func NewListingQualityLedgerDesk(store ListingQualityLedgerStore, clockValue clock.Clock) *ListingQualityLedgerDesk {
	return &ListingQualityLedgerDesk{
		Store:     store,
		Validator: DefaultListingQualityLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeListingQualityLedgerCode puts a listing quality ledger code in its canonical LQL- form.
func NormalizeListingQualityLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQL-") {
		return clean
	}
	return fmt.Sprintf("LQL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeListingQualityLedger runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityLedger() int {
	policy := retry.DefaultPolicy("listing-quality-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingQualityLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ListingQualityLedgerBudgetFit counts how many amounts fit in a budget of 86812.0, in order.
func ListingQualityLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86812.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
