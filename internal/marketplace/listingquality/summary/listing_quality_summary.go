// Package summary holds the listing quality summary records of marketplace's listing quality work, and the
// rules, stores, and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualitySummaryStatus where a listing quality summary is in its life cycle.
type ListingQualitySummaryStatus string

const (
	ListingQualitySummaryStatusNew     ListingQualitySummaryStatus = "new"
	ListingQualitySummaryStatusQueued  ListingQualitySummaryStatus = "queued"
	ListingQualitySummaryStatusRunning ListingQualitySummaryStatus = "running"
	ListingQualitySummaryStatusDone    ListingQualitySummaryStatus = "done"
	ListingQualitySummaryStatusFailed  ListingQualitySummaryStatus = "failed"
)

// ListingQualitySummary is the record of a listing quality summary and its current status.
type ListingQualitySummary struct {
	Code       string
	Title      string
	CreatedAt  int
	StartsAt   int
	Pinned     bool
	TaxCode    string
	Budget     float64
	Amount     float64
	WindowDays int
	MarginRate float64
	Status     ListingQualitySummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualitySummary) IsTerminal() bool {
	switch l.Status {
	case ListingQualitySummaryStatusFailed:
		return true
	}
	return false
}

func (l *ListingQualitySummary) CanMoveTo(next ListingQualitySummaryStatus) bool {
	switch l.Status {
	case ListingQualitySummaryStatusNew:
		return next == ListingQualitySummaryStatusQueued
	case ListingQualitySummaryStatusQueued:
		return next == ListingQualitySummaryStatusFailed
	case ListingQualitySummaryStatusRunning:
		switch next {
		case ListingQualitySummaryStatusDone, ListingQualitySummaryStatusFailed:
			return true
		}
		return false
	case ListingQualitySummaryStatusDone:
		return next == ListingQualitySummaryStatusFailed
	}
	return false
}

func (l *ListingQualitySummary) MoveTo(next ListingQualitySummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualitySummary) Label() string {
	return fmt.Sprintf("%v %v", "listing quality summary", l.Code)
}

func (l *ListingQualitySummary) AdjustedValue() float64 {
	return math.Round((float64(l.StartsAt)-float64(l.CreatedAt))*100) / 100
}

func (l *ListingQualitySummary) Copy() *ListingQualitySummary {
	return &ListingQualitySummary{
		Code:       l.Code,
		Title:      l.Title,
		CreatedAt:  l.CreatedAt,
		StartsAt:   l.StartsAt,
		Pinned:     l.Pinned,
		TaxCode:    l.TaxCode,
		Budget:     l.Budget,
		Amount:     l.Amount,
		WindowDays: l.WindowDays,
		MarginRate: l.MarginRate,
		Status:     l.Status,
	}
}

func (l *ListingQualitySummary) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualitySummary starts a listing quality summary in status new.
func NewListingQualitySummary(code string, title string) *ListingQualitySummary {
	return &ListingQualitySummary{
		Code:       code,
		Title:      title,
		CreatedAt:  0,
		StartsAt:   0,
		Pinned:     false,
		TaxCode:    "",
		Budget:     0.0,
		Amount:     0.0,
		WindowDays: 0,
		MarginRate: 0.0,
		Status:     ListingQualitySummaryStatusNew,
	}
}

// ListingQualitySummaryRule is a rule a listing quality summary must pass. Check returns its problems, or
// none.
type ListingQualitySummaryRule interface {
	Check(item *ListingQualitySummary) []string
}

type ListingQualitySummaryBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualitySummaryRule = (*ListingQualitySummaryBudgetRangeRule)(nil)

func (l *ListingQualitySummaryBudgetRangeRule) Check(item *ListingQualitySummary) []string {
	value := item.Budget
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySummaryStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ListingQualitySummaryRule = (*ListingQualitySummaryStartsAtRangeRule)(nil)

func (l *ListingQualitySummaryStartsAtRangeRule) Check(item *ListingQualitySummary) []string {
	value := item.StartsAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualitySummaryTitleLengthRule struct {
	MaxLength int
}

var _ ListingQualitySummaryRule = (*ListingQualitySummaryTitleLengthRule)(nil)

func (l *ListingQualitySummaryTitleLengthRule) Check(item *ListingQualitySummary) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualitySummaryTaxCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualitySummaryRule = (*ListingQualitySummaryTaxCodeLengthRule)(nil)

func (l *ListingQualitySummaryTaxCodeLengthRule) Check(item *ListingQualitySummary) []string {
	size := len(item.TaxCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualitySummaryValidator runs every rule of a listing quality summary.
type ListingQualitySummaryValidator struct {
	Rules []ListingQualitySummaryRule
}

func (l *ListingQualitySummaryValidator) Validate(item *ListingQualitySummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualitySummaryValidator) RequireValid(item *ListingQualitySummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualitySummaryValidator) ValidateAll(items []*ListingQualitySummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualitySummaryValidator() *ListingQualitySummaryValidator {
	return &ListingQualitySummaryValidator{
		Rules: []ListingQualitySummaryRule{
			&ListingQualitySummaryBudgetRangeRule{Min: 6.1, Max: 3540.7},
			&ListingQualitySummaryStartsAtRangeRule{Min: 120, Max: 1000},
			&ListingQualitySummaryTitleLengthRule{MaxLength: 32},
			&ListingQualitySummaryTaxCodeLengthRule{MaxLength: 3600},
		},
	}
}

// ListingQualitySummaryStore keeps listing quality summaries by code.
type ListingQualitySummaryStore interface {
	Find(code string) (*ListingQualitySummary, bool)
	Save(item *ListingQualitySummary)
	Remove(code string) bool
	List() []*ListingQualitySummary
}

// MemoryListingQualitySummaryStore keeps records in memory, in the order they were first saved.
type MemoryListingQualitySummaryStore struct {
	Items map[string]*ListingQualitySummary
	Order []string
}

var _ ListingQualitySummaryStore = (*MemoryListingQualitySummaryStore)(nil)

func (m *MemoryListingQualitySummaryStore) Find(code string) (*ListingQualitySummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualitySummaryStore) Save(item *ListingQualitySummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualitySummaryStore) Remove(code string) bool {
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

func (m *MemoryListingQualitySummaryStore) List() []*ListingQualitySummary {
	out := []*ListingQualitySummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualitySummaryStore() ListingQualitySummaryStore {
	return &MemoryListingQualitySummaryStore{Items: map[string]*ListingQualitySummary{}, Order: []string{}}
}

// CachedListingQualitySummaryStore serves reads from a short-lived cache in front of another store.
type CachedListingQualitySummaryStore struct {
	Inner  ListingQualitySummaryStore
	Cache  *cache.TTLCache[*ListingQualitySummary]
	Hits   int
	Misses int
}

var _ ListingQualitySummaryStore = (*CachedListingQualitySummaryStore)(nil)

func (c *CachedListingQualitySummaryStore) Find(code string) (*ListingQualitySummary, bool) {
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

func (c *CachedListingQualitySummaryStore) Save(item *ListingQualitySummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualitySummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualitySummaryStore) List() []*ListingQualitySummary {
	return c.Inner.List()
}

func NewCachedListingQualitySummaryStore(inner ListingQualitySummaryStore, ttl int, clockValue clock.Clock) ListingQualitySummaryStore {
	return &CachedListingQualitySummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualitySummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualitySummaryQuery selects listing quality summaries. Empty fields match all.
type ListingQualitySummaryQuery struct {
	Title     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (l *ListingQualitySummaryQuery) Matches(item *ListingQualitySummary) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Amount < l.MinAmount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualitySummaryQuery) Apply(items []*ListingQualitySummary) []*ListingQualitySummary {
	matched := collections.Filter(items, func(candidate *ListingQualitySummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualitySummaries(store ListingQualitySummaryStore, query *ListingQualitySummaryQuery) []*ListingQualitySummary {
	return query.Apply(store.List())
}

// ListingQualitySummaryModifier is one step of the listing quality summary calculation.
type ListingQualitySummaryModifier interface {
	Describe() string
	Adjust(item *ListingQualitySummary, value float64) float64
}

type RoundingListingQualitySummaryAdjuster struct {
	Step float64
}

var _ ListingQualitySummaryModifier = (*RoundingListingQualitySummaryAdjuster)(nil)

func (r *RoundingListingQualitySummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualitySummaryAdjuster) Adjust(item *ListingQualitySummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingQualitySummaryAdjuster struct {
	Cap float64
}

var _ ListingQualitySummaryModifier = (*CapListingQualitySummaryAdjuster)(nil)

func (c *CapListingQualitySummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualitySummaryAdjuster) Adjust(item *ListingQualitySummary, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumListingQualitySummaryAdjuster struct {
	Minimum float64
}

var _ ListingQualitySummaryModifier = (*MinimumListingQualitySummaryAdjuster)(nil)

func (m *MinimumListingQualitySummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualitySummaryAdjuster) Adjust(item *ListingQualitySummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingQualitySummaryAdjuster struct {
	Percent float64
}

var _ ListingQualitySummaryModifier = (*PercentListingQualitySummaryAdjuster)(nil)

func (p *PercentListingQualitySummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualitySummaryAdjuster) Adjust(item *ListingQualitySummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingQualitySummaryEngine runs the listing quality summary steps in order and keeps a trace of each.
type ListingQualitySummaryEngine struct {
	Steps   []ListingQualitySummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualitySummaryEngine) Evaluate(item *ListingQualitySummary) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualitySummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualitySummaryEngine) EvaluateAll(items []*ListingQualitySummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualitySummaryEngine() *ListingQualitySummaryEngine {
	return &ListingQualitySummaryEngine{
		Steps: []ListingQualitySummaryModifier{
			&RoundingListingQualitySummaryAdjuster{Step: 0.1},
			&CapListingQualitySummaryAdjuster{Cap: 985.0},
			&MinimumListingQualitySummaryAdjuster{Minimum: 28.4},
			&PercentListingQualitySummaryAdjuster{Percent: 19.4},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 45420.0,
	}
}

// ListingQualitySummaryView how screens and exports show a listing quality summary.
type ListingQualitySummaryView struct {
	Code        string
	Title       string
	CreatedAt   string
	StartsAt    string
	Pinned      string
	TaxCode     string
	BudgetText  string
	Amount      string
	WindowDays  string
	MarginRate  string
	StatusLabel string
}

func ToListingQualitySummaryView(item *ListingQualitySummary) *ListingQualitySummaryView {
	return &ListingQualitySummaryView{
		Code:        item.Code,
		Title:       item.Title,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		TaxCode:     text.Truncate(item.TaxCode, 64),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualitySummaryViews(items []*ListingQualitySummary) []*ListingQualitySummaryView {
	views := []*ListingQualitySummaryView{}
	for _, item := range items {
		views = append(views, ToListingQualitySummaryView(item))
	}
	return views
}

func SumListingQualitySummaryView(view *ListingQualitySummaryView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedStartsAt) + parsedBudget, nil
}

// ListingQualitySummaryManager moves listing quality summaries through their life cycle and keeps a journal
// of what it did.
type ListingQualitySummaryManager struct {
	Store     ListingQualitySummaryStore
	Validator *ListingQualitySummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualitySummaryEngine
}

func (l *ListingQualitySummaryManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualitySummaryManager) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality summary %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualitySummaryStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *ListingQualitySummaryManager) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality summary %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualitySummaryStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *ListingQualitySummaryManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality summary %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualitySummaryManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewListingQualitySummaryManager(store ListingQualitySummaryStore, clockValue clock.Clock) *ListingQualitySummaryManager {
	return &ListingQualitySummaryManager{
		Store:     store,
		Validator: DefaultListingQualitySummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualitySummaryEngine(),
	}
}

// ClassifyListingQualitySummary names the band a listing quality summary score falls in.
func ClassifyListingQualitySummary(score float64) string {
	if score < 17.0 {
		return "minimal"
	}
	if score < 63.2 {
		return "high"
	}
	return "watch"
}

func ListingQualitySummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeListingQualitySummaryCode puts a listing quality summary code in its canonical LQS- form.
func NormalizeListingQualitySummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQS-") {
		return clean
	}
	return fmt.Sprintf("LQS-%v", strings.ReplaceAll(clean, " ", "-"))
}
