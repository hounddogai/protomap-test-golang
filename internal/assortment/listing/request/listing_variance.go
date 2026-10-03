package request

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

// ListingVarianceStatus where a listing variance is in its life cycle.
type ListingVarianceStatus string

const (
	ListingVarianceStatusProposed  ListingVarianceStatus = "proposed"
	ListingVarianceStatusApproved  ListingVarianceStatus = "approved"
	ListingVarianceStatusRejected  ListingVarianceStatus = "rejected"
	ListingVarianceStatusWithdrawn ListingVarianceStatus = "withdrawn"
)

// ListingVariance is a listing variance as the listing team keeps it.
type ListingVariance struct {
	Code       string
	Title      string
	Capacity   int
	Name       string
	Currency   string
	ListPrice  float64
	Timezone   string
	MarginRate float64
	Priority   int
	Visible    bool
	Pinned     bool
	Status     ListingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingVariance) IsTerminal() bool {
	switch l.Status {
	case ListingVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingVariance) CanMoveTo(next ListingVarianceStatus) bool {
	switch l.Status {
	case ListingVarianceStatusProposed:
		switch next {
		case ListingVarianceStatusWithdrawn:
			return true
		}
		return false
	case ListingVarianceStatusApproved:
		return next == ListingVarianceStatusRejected || next == ListingVarianceStatusWithdrawn
	case ListingVarianceStatusRejected:
		switch next {
		case ListingVarianceStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingVariance) MoveTo(next ListingVarianceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing variance %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingVariance) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingVariance) EffectiveLoad() float64 {
	return math.Round(l.MarginRate*float64(l.Capacity)*100) / 100
}

func (l *ListingVariance) Copy() *ListingVariance {
	return &ListingVariance{
		Code:       l.Code,
		Title:      l.Title,
		Capacity:   l.Capacity,
		Name:       l.Name,
		Currency:   l.Currency,
		ListPrice:  l.ListPrice,
		Timezone:   l.Timezone,
		MarginRate: l.MarginRate,
		Priority:   l.Priority,
		Visible:    l.Visible,
		Pinned:     l.Pinned,
		Status:     l.Status,
	}
}

func (l *ListingVariance) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingVariance starts a listing variance in status proposed.
func NewListingVariance(code string, title string) *ListingVariance {
	return &ListingVariance{
		Code:       code,
		Title:      title,
		Capacity:   0,
		Name:       "",
		Currency:   "",
		ListPrice:  0.0,
		Timezone:   "",
		MarginRate: 0.0,
		Priority:   0,
		Visible:    false,
		Pinned:     false,
		Status:     ListingVarianceStatusProposed,
	}
}

// ListingVarianceRule is a rule a listing variance must pass. Check returns its problems, or none.
type ListingVarianceRule interface {
	Check(item *ListingVariance) []string
}

type ListingVarianceRequiredCodeRule struct {
	Message string
}

var _ ListingVarianceRule = (*ListingVarianceRequiredCodeRule)(nil)

func (l *ListingVarianceRequiredCodeRule) Check(item *ListingVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingVarianceCurrencyLengthRule struct {
	MaxLength int
}

var _ ListingVarianceRule = (*ListingVarianceCurrencyLengthRule)(nil)

func (l *ListingVarianceCurrencyLengthRule) Check(item *ListingVariance) []string {
	size := len(item.Currency)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingVarianceMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingVarianceRule = (*ListingVarianceMarginRateRangeRule)(nil)

func (l *ListingVarianceMarginRateRangeRule) Check(item *ListingVariance) []string {
	value := item.MarginRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingVarianceListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ListingVarianceRule = (*ListingVarianceListPriceRangeRule)(nil)

func (l *ListingVarianceListPriceRangeRule) Check(item *ListingVariance) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

type ListingVarianceAllowedTimezoneRule struct {
	Allowed []string
}

var _ ListingVarianceRule = (*ListingVarianceAllowedTimezoneRule)(nil)

func (l *ListingVarianceAllowedTimezoneRule) Check(item *ListingVariance) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is stale", item.Timezone)}
	}
	return []string{}
}

// ListingVarianceValidator runs every rule of a listing variance.
type ListingVarianceValidator struct {
	Rules []ListingVarianceRule
}

func (l *ListingVarianceValidator) Validate(item *ListingVariance) []string {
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

func (l *ListingVarianceValidator) RequireValid(item *ListingVariance) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingVarianceValidator) ValidateAll(items []*ListingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingVarianceValidator() *ListingVarianceValidator {
	return &ListingVarianceValidator{
		Rules: []ListingVarianceRule{
			&ListingVarianceRequiredCodeRule{Message: "listing variance needs this field"},
			&ListingVarianceCurrencyLengthRule{MaxLength: 120},
			&ListingVarianceMarginRateRangeRule{Min: 0.9, Max: 1566.6},
			&ListingVarianceListPriceRangeRule{Min: 8.3, Max: 4698.8},
			&ListingVarianceAllowedTimezoneRule{Allowed: []string{}},
		},
	}
}

// ListingVarianceStore keeps listing variances by code.
type ListingVarianceStore interface {
	Find(code string) (*ListingVariance, bool)
	Save(item *ListingVariance)
	Remove(code string) bool
	List() []*ListingVariance
}

// MemoryListingVarianceStore keeps records in memory, in the order they were first saved.
type MemoryListingVarianceStore struct {
	Items map[string]*ListingVariance
	Order []string
}

var _ ListingVarianceStore = (*MemoryListingVarianceStore)(nil)

func (m *MemoryListingVarianceStore) Find(code string) (*ListingVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingVarianceStore) Save(item *ListingVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingVarianceStore) Remove(code string) bool {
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

func (m *MemoryListingVarianceStore) List() []*ListingVariance {
	out := []*ListingVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingVarianceStore() ListingVarianceStore {
	return &MemoryListingVarianceStore{Items: map[string]*ListingVariance{}, Order: []string{}}
}

// CachedListingVarianceStore serves reads from a short-lived cache in front of another store.
type CachedListingVarianceStore struct {
	Inner  ListingVarianceStore
	Cache  *cache.TTLCache[*ListingVariance]
	Hits   int
	Misses int
}

var _ ListingVarianceStore = (*CachedListingVarianceStore)(nil)

func (c *CachedListingVarianceStore) Find(code string) (*ListingVariance, bool) {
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

func (c *CachedListingVarianceStore) Save(item *ListingVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingVarianceStore) List() []*ListingVariance {
	return c.Inner.List()
}

func NewCachedListingVarianceStore(inner ListingVarianceStore, ttl int, clockValue clock.Clock) ListingVarianceStore {
	return &CachedListingVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingVarianceQuery selects listing variances. Empty fields match all.
type ListingVarianceQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *ListingVarianceQuery) Matches(item *ListingVariance) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingVarianceQuery) Apply(items []*ListingVariance) []*ListingVariance {
	matched := collections.Filter(items, func(candidate *ListingVariance) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingVariances(store ListingVarianceStore, query *ListingVarianceQuery) []*ListingVariance {
	return query.Apply(store.List())
}

// ListingVarianceModifier is one step of the listing variance calculation.
type ListingVarianceModifier interface {
	Describe() string
	Adjust(item *ListingVariance, value float64) float64
}

type MinimumListingVarianceAdjuster struct {
	Minimum float64
}

var _ ListingVarianceModifier = (*MinimumListingVarianceAdjuster)(nil)

func (m *MinimumListingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingVarianceAdjuster) Adjust(item *ListingVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingVarianceAdjuster struct {
	Percent float64
}

var _ ListingVarianceModifier = (*PercentListingVarianceAdjuster)(nil)

func (p *PercentListingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingVarianceAdjuster) Adjust(item *ListingVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleListingVarianceAdjuster struct {
	Factors map[string]float64
}

var _ ListingVarianceModifier = (*TitleListingVarianceAdjuster)(nil)

func (tlva *TitleListingVarianceAdjuster) Describe() string {
	return "by title"
}

func (tlva *TitleListingVarianceAdjuster) Adjust(item *ListingVariance, value float64) float64 {
	factor, ok := tlva.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ListingVariancePriorityOffsetAdjuster struct {
	Weight float64
}

var _ ListingVarianceModifier = (*ListingVariancePriorityOffsetAdjuster)(nil)

func (l *ListingVariancePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", l.Weight)
}

func (l *ListingVariancePriorityOffsetAdjuster) Adjust(item *ListingVariance, value float64) float64 {
	return value + float64(item.Priority)*l.Weight
}

// ListingVarianceEngine runs the listing variance steps in order and keeps a trace of each.
type ListingVarianceEngine struct {
	Steps   []ListingVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingVarianceEngine) Price(item *ListingVariance) float64 {
	current := item.EffectiveLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingVarianceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingVarianceEngine) EvaluateAll(items []*ListingVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingVarianceEngine() *ListingVarianceEngine {
	return &ListingVarianceEngine{
		Steps: []ListingVarianceModifier{
			&MinimumListingVarianceAdjuster{Minimum: 16.7},
			&PercentListingVarianceAdjuster{Percent: -17.1},
			&TitleListingVarianceAdjuster{
				Factors: map[string]float64{"south": 0.96, "retail": 0.95, "online": 0.84},
			},
			&ListingVariancePriorityOffsetAdjuster{Weight: 1.1},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 82968.4,
	}
}

// ListingVarianceView how screens and exports show a listing variance.
type ListingVarianceView struct {
	Code         string
	TitleText    string
	Capacity     string
	Name         string
	Currency     string
	ListPrice    string
	TimezoneText string
	MarginRate   string
	Priority     string
	Visible      string
	Pinned       string
	StatusLabel  string
}

func ToListingVarianceView(item *ListingVariance) *ListingVarianceView {
	return &ListingVarianceView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 40),
		Capacity:     strconv.Itoa(item.Capacity),
		Name:         item.Name,
		Currency:     item.Currency,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		TimezoneText: item.Timezone,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Priority:     strconv.Itoa(item.Priority),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingVarianceViews(items []*ListingVariance) []*ListingVarianceView {
	views := []*ListingVarianceView{}
	for _, item := range items {
		views = append(views, ToListingVarianceView(item))
	}
	return views
}

func SumListingVarianceView(view *ListingVarianceView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedCapacity) + parsedListPrice + parsedMarginRate, nil
}

// ListingVarianceReport totals of listing variances by title.
type ListingVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingVarianceReport) Render() string {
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

func BuildListingVarianceReport(title string, items []*ListingVariance, clockValue clock.Clock) *ListingVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &ListingVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingVarianceWorkflow moves listing variances through their life cycle and keeps a journal of what it
// did.
type ListingVarianceWorkflow struct {
	Store     ListingVarianceStore
	Validator *ListingVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingVarianceEngine
}

func (l *ListingVarianceWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingVarianceWorkflow) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing variance %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingVarianceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *ListingVarianceWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing variance %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingVarianceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *ListingVarianceWorkflow) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing variance %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingVarianceWorkflow) Sweep(cutoff int) int {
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

func NewListingVarianceWorkflow(store ListingVarianceStore, clockValue clock.Clock) *ListingVarianceWorkflow {
	return &ListingVarianceWorkflow{
		Store:     store,
		Validator: DefaultListingVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingVarianceEngine(),
	}
}

func ListingVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func ListingVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
