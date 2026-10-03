package baseline

import (
	"fmt"
	"maps"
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

// ListingCycleStatus where a listing cycle is in its life cycle.
type ListingCycleStatus string

const (
	ListingCycleStatusOpen     ListingCycleStatus = "open"
	ListingCycleStatusInReview ListingCycleStatus = "in_review"
	ListingCycleStatusResolved ListingCycleStatus = "resolved"
	ListingCycleStatusReopened ListingCycleStatus = "reopened"
	ListingCycleStatusArchived ListingCycleStatus = "archived"
)

// ListingCycle is the record of a listing cycle and its current status.
type ListingCycle struct {
	Code       string
	Title      string
	Visible    bool
	BasketSize int
	Approved   bool
	Status     ListingCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingCycle) IsTerminal() bool {
	switch l.Status {
	case ListingCycleStatusArchived:
		return true
	}
	return false
}

func (l *ListingCycle) CanMoveTo(next ListingCycleStatus) bool {
	switch l.Status {
	case ListingCycleStatusOpen:
		switch next {
		case ListingCycleStatusResolved, ListingCycleStatusReopened:
			return true
		}
		return false
	case ListingCycleStatusInReview:
		return next == ListingCycleStatusResolved || next == ListingCycleStatusArchived
	case ListingCycleStatusResolved:
		switch next {
		case ListingCycleStatusReopened, ListingCycleStatusArchived:
			return true
		}
		return false
	case ListingCycleStatusReopened:
		return next == ListingCycleStatusArchived
	}
	return false
}

func (l *ListingCycle) MoveTo(next ListingCycleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing cycle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingCycle) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *ListingCycle) MeasuredValue() float64 {
	return float64(l.BasketSize)
}

func (l *ListingCycle) Copy() *ListingCycle {
	return &ListingCycle{
		Code:       l.Code,
		Title:      l.Title,
		Visible:    l.Visible,
		BasketSize: l.BasketSize,
		Approved:   l.Approved,
		Status:     l.Status,
	}
}

func (l *ListingCycle) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingCycle starts a listing cycle in status open.
func NewListingCycle(code string, title string) *ListingCycle {
	return &ListingCycle{
		Code:       code,
		Title:      title,
		Visible:    false,
		BasketSize: 0,
		Approved:   false,
		Status:     ListingCycleStatusOpen,
	}
}

// ListingCycleRule is a rule a listing cycle must pass. Check returns its problems, or none.
type ListingCycleRule interface {
	Check(item *ListingCycle) []string
}

type ListingCycleTitleLengthRule struct {
	MaxLength int
}

var _ ListingCycleRule = (*ListingCycleTitleLengthRule)(nil)

func (l *ListingCycleTitleLengthRule) Check(item *ListingCycle) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingCycleVisibleGuardRule struct {
	Limit int
}

var _ ListingCycleRule = (*ListingCycleVisibleGuardRule)(nil)

func (l *ListingCycleVisibleGuardRule) Check(item *ListingCycle) []string {
	if item.Visible && item.BasketSize > l.Limit {
		return []string{fmt.Sprintf("basket size %v exceeds %v while visible", item.BasketSize, l.Limit)}
	}
	return []string{}
}

type ListingCycleCodePrefixRule struct {
	Prefix string
}

var _ ListingCycleRule = (*ListingCycleCodePrefixRule)(nil)

func (l *ListingCycleCodePrefixRule) Check(item *ListingCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingCycleAllowedTitleRule struct {
	Allowed []string
}

var _ ListingCycleRule = (*ListingCycleAllowedTitleRule)(nil)

func (l *ListingCycleAllowedTitleRule) Check(item *ListingCycle) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is too long", item.Title)}
	}
	return []string{}
}

type ListingCycleRequiredTitleRule struct {
	Message string
}

var _ ListingCycleRule = (*ListingCycleRequiredTitleRule)(nil)

func (l *ListingCycleRequiredTitleRule) Check(item *ListingCycle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingCycleValidator runs every rule of a listing cycle.
type ListingCycleValidator struct {
	Rules []ListingCycleRule
}

func (l *ListingCycleValidator) Validate(item *ListingCycle) []string {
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

func (l *ListingCycleValidator) RequireValid(item *ListingCycle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingCycleValidator) ValidateAll(items []*ListingCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingCycleValidator() *ListingCycleValidator {
	return &ListingCycleValidator{
		Rules: []ListingCycleRule{
			&ListingCycleTitleLengthRule{MaxLength: 64},
			&ListingCycleVisibleGuardRule{Limit: 80},
			&ListingCycleCodePrefixRule{Prefix: "ACM"},
			&ListingCycleAllowedTitleRule{Allowed: []string{"primary", "rolling"}},
			&ListingCycleRequiredTitleRule{Message: "listing cycle needs an entry"},
		},
	}
}

// ListingCycleStore keeps listing cycles by code.
type ListingCycleStore interface {
	Find(code string) (*ListingCycle, bool)
	Save(item *ListingCycle)
	Remove(code string) bool
	List() []*ListingCycle
}

// MemoryListingCycleStore keeps records in memory, in the order they were first saved.
type MemoryListingCycleStore struct {
	Items map[string]*ListingCycle
	Order []string
}

var _ ListingCycleStore = (*MemoryListingCycleStore)(nil)

func (m *MemoryListingCycleStore) Find(code string) (*ListingCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingCycleStore) Save(item *ListingCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingCycleStore) Remove(code string) bool {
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

func (m *MemoryListingCycleStore) List() []*ListingCycle {
	out := []*ListingCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingCycleStore() ListingCycleStore {
	return &MemoryListingCycleStore{Items: map[string]*ListingCycle{}, Order: []string{}}
}

// CachedListingCycleStore serves reads from a short-lived cache in front of another store.
type CachedListingCycleStore struct {
	Inner  ListingCycleStore
	Cache  *cache.TTLCache[*ListingCycle]
	Hits   int
	Misses int
}

var _ ListingCycleStore = (*CachedListingCycleStore)(nil)

func (c *CachedListingCycleStore) Find(code string) (*ListingCycle, bool) {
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

func (c *CachedListingCycleStore) Save(item *ListingCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingCycleStore) List() []*ListingCycle {
	return c.Inner.List()
}

func NewCachedListingCycleStore(inner ListingCycleStore, ttl int, clockValue clock.Clock) ListingCycleStore {
	return &CachedListingCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingCycleQuery selects listing cycles. Empty fields match all.
type ListingCycleQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (l *ListingCycleQuery) Matches(item *ListingCycle) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.BasketSize < l.MinBasketSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingCycleQuery) Apply(items []*ListingCycle) []*ListingCycle {
	matched := collections.Filter(items, func(candidate *ListingCycle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingCycles(store ListingCycleStore, query *ListingCycleQuery) []*ListingCycle {
	return query.Apply(store.List())
}

// ListingCycleView how screens and exports show a listing cycle.
type ListingCycleView struct {
	Code        string
	TitleText   string
	VisibleText string
	BasketSize  string
	Approved    string
	StatusLabel string
}

func ToListingCycleView(item *ListingCycle) *ListingCycleView {
	return &ListingCycleView{
		Code:        text.Truncate(item.Code, 64),
		TitleText:   item.Title,
		VisibleText: fmt.Sprintf("%v", item.Visible),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Approved:    fmt.Sprintf("%v", item.Approved),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingCycleViews(items []*ListingCycle) []*ListingCycleView {
	views := []*ListingCycleView{}
	for _, item := range items {
		views = append(views, ToListingCycleView(item))
	}
	return views
}

func SumListingCycleView(view *ListingCycleView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// ListingCycleReport totals of listing cycles by title.
type ListingCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingCycleReport) Render() string {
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

func BuildListingCycleReport(title string, items []*ListingCycle, clockValue clock.Clock) *ListingCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ListingCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingCycleDesk moves listing cycles through their life cycle and keeps a journal of what it did.
type ListingCycleDesk struct {
	Store     ListingCycleStore
	Validator *ListingCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingCycleDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingCycleDesk) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing cycle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingCycleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingCycleDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing cycle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingCycleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingCycleDesk) Audit(cutoff int) int {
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

func NewListingCycleDesk(store ListingCycleStore, clockValue clock.Clock) *ListingCycleDesk {
	return &ListingCycleDesk{
		Store:     store,
		Validator: DefaultListingCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeListingCycleCode puts a listing cycle code in its canonical LC- form.
func NormalizeListingCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LC-") {
		return clean
	}
	return fmt.Sprintf("LC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyListingCycle names the band a listing cycle score falls in.
func ClassifyListingCycle(score float64) string {
	if score < 15.1 {
		return "critical"
	}
	if score < 35.0 {
		return "ok"
	}
	if score < 77.1 {
		return "high"
	}
	if score < 98.5 {
		return "medium"
	}
	return "elevated"
}
