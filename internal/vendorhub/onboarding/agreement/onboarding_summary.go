package agreement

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

// OnboardingSummaryStatus where a onboarding summary is in its life cycle.
type OnboardingSummaryStatus string

const (
	OnboardingSummaryStatusDraft     OnboardingSummaryStatus = "draft"
	OnboardingSummaryStatusPending   OnboardingSummaryStatus = "pending"
	OnboardingSummaryStatusActive    OnboardingSummaryStatus = "active"
	OnboardingSummaryStatusSuspended OnboardingSummaryStatus = "suspended"
	OnboardingSummaryStatusClosed    OnboardingSummaryStatus = "closed"
)

// OnboardingSummary is a onboarding summary. Its code is unique within a tenant.
type OnboardingSummary struct {
	Code      string
	Title     string
	Quantity  int
	Label     string
	Visible   bool
	ListPrice float64
	Archived  bool
	UpdatedAt int
	Currency  string
	Phone     string
	Status    OnboardingSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingSummary) IsTerminal() bool {
	switch o.Status {
	case OnboardingSummaryStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingSummary) CanMoveTo(next OnboardingSummaryStatus) bool {
	switch o.Status {
	case OnboardingSummaryStatusDraft:
		return next == OnboardingSummaryStatusSuspended
	case OnboardingSummaryStatusPending:
		return next == OnboardingSummaryStatusClosed
	case OnboardingSummaryStatusActive:
		switch next {
		case OnboardingSummaryStatusSuspended:
			return true
		}
		return false
	case OnboardingSummaryStatusSuspended:
		return next == OnboardingSummaryStatusClosed
	}
	return false
}

func (o *OnboardingSummary) MoveTo(next OnboardingSummaryStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding summary %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingSummary) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OnboardingSummary) WeightedLoad() float64 {
	return math.Round(float64(o.Quantity)*float64(o.UpdatedAt)*100) / 100
}

func (o *OnboardingSummary) Copy() *OnboardingSummary {
	return &OnboardingSummary{
		Code:      o.Code,
		Title:     o.Title,
		Quantity:  o.Quantity,
		Label:     o.Label,
		Visible:   o.Visible,
		ListPrice: o.ListPrice,
		Archived:  o.Archived,
		UpdatedAt: o.UpdatedAt,
		Currency:  o.Currency,
		Phone:     o.Phone,
		Status:    o.Status,
	}
}

func (o *OnboardingSummary) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingSummary starts a onboarding summary in status draft.
func NewOnboardingSummary(code string, title string) *OnboardingSummary {
	return &OnboardingSummary{
		Code:      code,
		Title:     title,
		Quantity:  0,
		Label:     "",
		Visible:   false,
		ListPrice: 0.0,
		Archived:  false,
		UpdatedAt: 0,
		Currency:  "",
		Phone:     "",
		Status:    OnboardingSummaryStatusDraft,
	}
}

// OnboardingSummaryRule is a rule a onboarding summary must pass. Check returns its problems, or none.
type OnboardingSummaryRule interface {
	Check(item *OnboardingSummary) []string
}

type OnboardingSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ OnboardingSummaryRule = (*OnboardingSummaryQuantityRangeRule)(nil)

func (o *OnboardingSummaryQuantityRangeRule) Check(item *OnboardingSummary) []string {
	value := item.Quantity
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingSummaryRequiredLabelRule struct {
	Message string
}

var _ OnboardingSummaryRule = (*OnboardingSummaryRequiredLabelRule)(nil)

func (o *OnboardingSummaryRequiredLabelRule) Check(item *OnboardingSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingSummaryCodePrefixRule struct {
	Prefix string
}

var _ OnboardingSummaryRule = (*OnboardingSummaryCodePrefixRule)(nil)

func (o *OnboardingSummaryCodePrefixRule) Check(item *OnboardingSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingSummaryCurrencyLengthRule struct {
	MaxLength int
}

var _ OnboardingSummaryRule = (*OnboardingSummaryCurrencyLengthRule)(nil)

func (o *OnboardingSummaryCurrencyLengthRule) Check(item *OnboardingSummary) []string {
	size := len(item.Currency)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingSummaryListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingSummaryRule = (*OnboardingSummaryListPriceRangeRule)(nil)

func (o *OnboardingSummaryListPriceRangeRule) Check(item *OnboardingSummary) []string {
	value := item.ListPrice
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingSummaryValidator runs every rule of a onboarding summary.
type OnboardingSummaryValidator struct {
	Rules []OnboardingSummaryRule
}

func (o *OnboardingSummaryValidator) Validate(item *OnboardingSummary) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingSummaryValidator) RequireValid(item *OnboardingSummary) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingSummaryValidator) ValidateAll(items []*OnboardingSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingSummaryValidator() *OnboardingSummaryValidator {
	return &OnboardingSummaryValidator{
		Rules: []OnboardingSummaryRule{
			&OnboardingSummaryQuantityRangeRule{Min: 64, Max: 80},
			&OnboardingSummaryRequiredLabelRule{Message: "onboarding summary needs a value"},
			&OnboardingSummaryCodePrefixRule{Prefix: "Q"},
			&OnboardingSummaryCurrencyLengthRule{MaxLength: 16},
			&OnboardingSummaryListPriceRangeRule{Min: 5.0, Max: 1300.5},
		},
	}
}

// OnboardingSummaryStore keeps onboarding summaries by code.
type OnboardingSummaryStore interface {
	Find(code string) (*OnboardingSummary, bool)
	Save(item *OnboardingSummary)
	Remove(code string) bool
	List() []*OnboardingSummary
}

// MemoryOnboardingSummaryStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingSummaryStore struct {
	Items map[string]*OnboardingSummary
	Order []string
}

var _ OnboardingSummaryStore = (*MemoryOnboardingSummaryStore)(nil)

func (m *MemoryOnboardingSummaryStore) Find(code string) (*OnboardingSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingSummaryStore) Save(item *OnboardingSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingSummaryStore) Remove(code string) bool {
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

func (m *MemoryOnboardingSummaryStore) List() []*OnboardingSummary {
	out := []*OnboardingSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingSummaryStore() OnboardingSummaryStore {
	return &MemoryOnboardingSummaryStore{Items: map[string]*OnboardingSummary{}, Order: []string{}}
}

// CachedOnboardingSummaryStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingSummaryStore struct {
	Inner  OnboardingSummaryStore
	Cache  *cache.TTLCache[*OnboardingSummary]
	Hits   int
	Misses int
}

var _ OnboardingSummaryStore = (*CachedOnboardingSummaryStore)(nil)

func (c *CachedOnboardingSummaryStore) Find(code string) (*OnboardingSummary, bool) {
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

func (c *CachedOnboardingSummaryStore) Save(item *OnboardingSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingSummaryStore) List() []*OnboardingSummary {
	return c.Inner.List()
}

func NewCachedOnboardingSummaryStore(inner OnboardingSummaryStore, ttl int, clockValue clock.Clock) OnboardingSummaryStore {
	return &CachedOnboardingSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingSummaryQuery selects onboarding summaries. Empty fields match all.
type OnboardingSummaryQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (o *OnboardingSummaryQuery) Matches(item *OnboardingSummary) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.ListPrice < o.MinListPrice {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingSummaryQuery) Apply(items []*OnboardingSummary) []*OnboardingSummary {
	matched := collections.Filter(items, func(candidate *OnboardingSummary) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingSummaries(store OnboardingSummaryStore, query *OnboardingSummaryQuery) []*OnboardingSummary {
	return query.Apply(store.List())
}

// OnboardingSummaryReport totals of onboarding summaries by title.
type OnboardingSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingSummaryReport) Render() string {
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

func BuildOnboardingSummaryReport(title string, items []*OnboardingSummary, clockValue clock.Clock) *OnboardingSummaryReport {
	groups := collections.GroupBy(items, func(entry *OnboardingSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingSummary) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OnboardingSummaryManager moves onboarding summaries through their life cycle and keeps a journal of what it
// did.
type OnboardingSummaryManager struct {
	Store     OnboardingSummaryStore
	Validator *OnboardingSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OnboardingSummaryManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingSummaryManager) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding summary %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingSummaryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (o *OnboardingSummaryManager) Retire(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding summary %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingSummaryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (o *OnboardingSummaryManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewOnboardingSummaryManager(store OnboardingSummaryStore, clockValue clock.Clock) *OnboardingSummaryManager {
	return &OnboardingSummaryManager{
		Store:     store,
		Validator: DefaultOnboardingSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OnboardingSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ClassifyOnboardingSummary names the band a onboarding summary score falls in.
func ClassifyOnboardingSummary(score float64) string {
	if score < 9.6 {
		return "medium"
	}
	if score < 43.2 {
		return "watch"
	}
	if score < 83.4 {
		return "elevated"
	}
	if score < 98.4 {
		return "minimal"
	}
	return "critical"
}

// OnboardingSummaryBudgetFit counts how many amounts fit in a budget of 25673.0, in order.
func OnboardingSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25673.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OnboardingSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
