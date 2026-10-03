package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingRollupStatus where a listing rollup is in its life cycle.
type ListingRollupStatus string

const (
	ListingRollupStatusDraft     ListingRollupStatus = "draft"
	ListingRollupStatusPending   ListingRollupStatus = "pending"
	ListingRollupStatusActive    ListingRollupStatus = "active"
	ListingRollupStatusSuspended ListingRollupStatus = "suspended"
	ListingRollupStatusClosed    ListingRollupStatus = "closed"
)

// ListingRollup is one listing rollup, with what the planners need to act on it.
type ListingRollup struct {
	Code         string
	Title        string
	Maximum      float64
	LeadTimeDays int
	WindowDays   int
	Rate         float64
	Status       ListingRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingRollup) IsTerminal() bool {
	switch l.Status {
	case ListingRollupStatusClosed:
		return true
	}
	return false
}

func (l *ListingRollup) CanMoveTo(next ListingRollupStatus) bool {
	switch l.Status {
	case ListingRollupStatusDraft:
		return next == ListingRollupStatusPending
	case ListingRollupStatusPending:
		return next == ListingRollupStatusActive || next == ListingRollupStatusClosed
	case ListingRollupStatusActive:
		return next == ListingRollupStatusSuspended
	case ListingRollupStatusSuspended:
		return next == ListingRollupStatusClosed
	}
	return false
}

func (l *ListingRollup) MoveTo(next ListingRollupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing rollup %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingRollup) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *ListingRollup) ProjectedTotal() float64 {
	return math.Round((float64(l.LeadTimeDays)-l.Maximum)*100) / 100
}

func (l *ListingRollup) Copy() *ListingRollup {
	return &ListingRollup{
		Code:         l.Code,
		Title:        l.Title,
		Maximum:      l.Maximum,
		LeadTimeDays: l.LeadTimeDays,
		WindowDays:   l.WindowDays,
		Rate:         l.Rate,
		Status:       l.Status,
	}
}

func (l *ListingRollup) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingRollup starts a listing rollup in status draft.
func NewListingRollup(code string, title string) *ListingRollup {
	return &ListingRollup{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		LeadTimeDays: 0,
		WindowDays:   0,
		Rate:         0.0,
		Status:       ListingRollupStatusDraft,
	}
}

// ListingRollupRule is a rule a listing rollup must pass. Check returns its problems, or none.
type ListingRollupRule interface {
	Check(item *ListingRollup) []string
}

type ListingRollupCodePrefixRule struct {
	Prefix string
}

var _ ListingRollupRule = (*ListingRollupCodePrefixRule)(nil)

func (l *ListingRollupCodePrefixRule) Check(item *ListingRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingRollupRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingRollupRule = (*ListingRollupRateRangeRule)(nil)

func (l *ListingRollupRateRangeRule) Check(item *ListingRollup) []string {
	value := item.Rate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingRollupAllowedTitleRule struct {
	Allowed []string
}

var _ ListingRollupRule = (*ListingRollupAllowedTitleRule)(nil)

func (l *ListingRollupAllowedTitleRule) Check(item *ListingRollup) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

// ListingRollupValidator runs every rule of a listing rollup.
type ListingRollupValidator struct {
	Rules []ListingRollupRule
}

func (l *ListingRollupValidator) Validate(item *ListingRollup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingRollupValidator) RequireValid(item *ListingRollup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingRollupValidator) ValidateAll(items []*ListingRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingRollupValidator() *ListingRollupValidator {
	return &ListingRollupValidator{
		Rules: []ListingRollupRule{
			&ListingRollupCodePrefixRule{Prefix: "Q"},
			&ListingRollupRateRangeRule{Min: 0.5, Max: 2751.1},
			&ListingRollupAllowedTitleRule{Allowed: []string{"capped", "primary", "pending"}},
		},
	}
}

// ListingRollupStore keeps listing rollups by code.
type ListingRollupStore interface {
	Find(code string) (*ListingRollup, bool)
	Save(item *ListingRollup)
	Remove(code string) bool
	List() []*ListingRollup
}

// MemoryListingRollupStore keeps records in memory, in the order they were first saved.
type MemoryListingRollupStore struct {
	Items map[string]*ListingRollup
	Order []string
}

var _ ListingRollupStore = (*MemoryListingRollupStore)(nil)

func (m *MemoryListingRollupStore) Find(code string) (*ListingRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingRollupStore) Save(item *ListingRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingRollupStore) Remove(code string) bool {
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

func (m *MemoryListingRollupStore) List() []*ListingRollup {
	out := []*ListingRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingRollupStore() ListingRollupStore {
	return &MemoryListingRollupStore{Items: map[string]*ListingRollup{}, Order: []string{}}
}

// CachedListingRollupStore serves reads from a short-lived cache in front of another store.
type CachedListingRollupStore struct {
	Inner  ListingRollupStore
	Cache  *cache.TTLCache[*ListingRollup]
	Hits   int
	Misses int
}

var _ ListingRollupStore = (*CachedListingRollupStore)(nil)

func (c *CachedListingRollupStore) Find(code string) (*ListingRollup, bool) {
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

func (c *CachedListingRollupStore) Save(item *ListingRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingRollupStore) List() []*ListingRollup {
	return c.Inner.List()
}

func NewCachedListingRollupStore(inner ListingRollupStore, ttl int, clockValue clock.Clock) ListingRollupStore {
	return &CachedListingRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingRollupQuery selects listing rollups. Empty fields match all.
type ListingRollupQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (l *ListingRollupQuery) Matches(item *ListingRollup) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.LeadTimeDays < l.MinLeadTimeDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingRollupQuery) Apply(items []*ListingRollup) []*ListingRollup {
	matched := collections.Filter(items, func(candidate *ListingRollup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingRollups(store ListingRollupStore, query *ListingRollupQuery) []*ListingRollup {
	return query.Apply(store.List())
}

// ListingRollupModifier is one step of the listing rollup calculation.
type ListingRollupModifier interface {
	Describe() string
	Adjust(item *ListingRollup, value float64) float64
}

type TitleListingRollupAdjuster struct {
	Factors map[string]float64
}

var _ ListingRollupModifier = (*TitleListingRollupAdjuster)(nil)

func (tlra *TitleListingRollupAdjuster) Describe() string {
	return "by title"
}

func (tlra *TitleListingRollupAdjuster) Adjust(item *ListingRollup, value float64) float64 {
	factor, ok := tlra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentListingRollupAdjuster struct {
	Percent float64
}

var _ ListingRollupModifier = (*PercentListingRollupAdjuster)(nil)

func (p *PercentListingRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingRollupAdjuster) Adjust(item *ListingRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedListingRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingRollupModifier = (*FlaggedListingRollupAdjuster)(nil)

func (f *FlaggedListingRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingRollupAdjuster) Adjust(item *ListingRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingRollupEngine runs the listing rollup steps in order and keeps a trace of each.
type ListingRollupEngine struct {
	Steps   []ListingRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingRollupEngine) Price(item *ListingRollup) float64 {
	current := item.ProjectedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingRollupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingRollupEngine) EvaluateAll(items []*ListingRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingRollupEngine(flagsValue *flags.Registry) *ListingRollupEngine {
	return &ListingRollupEngine{
		Steps: []ListingRollupModifier{
			&TitleListingRollupAdjuster{Factors: map[string]float64{"south": 0.79}},
			&PercentListingRollupAdjuster{Percent: -12.0},
			&FlaggedListingRollupAdjuster{Flags: flagsValue, Flag: "listing-rollup-scheduled", Percent: 7.1},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 80698.2,
	}
}

// ListingRollupReport totals of listing rollups by title.
type ListingRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingRollupReport) Render() string {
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

func BuildListingRollupReport(title string, items []*ListingRollup, clockValue clock.Clock) *ListingRollupReport {
	groups := collections.GroupBy(items, func(entry *ListingRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingRollup) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingRollupCoordinator moves listing rollups through their life cycle and keeps a journal of what it did.
type ListingRollupCoordinator struct {
	Store     ListingRollupStore
	Validator *ListingRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingRollupEngine
}

func (l *ListingRollupCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingRollupCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing rollup %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingRollupStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *ListingRollupCoordinator) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing rollup %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingRollupStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *ListingRollupCoordinator) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing rollup %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingRollupCoordinator) Audit(cutoff int) int {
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

func NewListingRollupCoordinator(store ListingRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingRollupCoordinator {
	return &ListingRollupCoordinator{
		Store:     store,
		Validator: DefaultListingRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingRollupEngine(flagsValue),
	}
}

// ClassifyListingRollup names the band a listing rollup score falls in.
func ClassifyListingRollup(score float64) string {
	if score < 9.7 {
		return "elevated"
	}
	if score < 41.1 {
		return "medium"
	}
	return "critical"
}

// ProbeListingRollup runs the default retry policy against a probe that succeeds late.
func ProbeListingRollup() int {
	policy := retry.DefaultPolicy("listing-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
