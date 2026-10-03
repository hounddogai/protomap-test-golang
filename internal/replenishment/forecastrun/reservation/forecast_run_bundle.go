package reservation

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

// ForecastRunBundleStatus where a forecast run bundle is in its life cycle.
type ForecastRunBundleStatus string

const (
	ForecastRunBundleStatusRequested ForecastRunBundleStatus = "requested"
	ForecastRunBundleStatusGranted   ForecastRunBundleStatus = "granted"
	ForecastRunBundleStatusRevoked   ForecastRunBundleStatus = "revoked"
	ForecastRunBundleStatusExpired   ForecastRunBundleStatus = "expired"
)

// ForecastRunBundle is one forecast run bundle, with what the planners need to act on it.
type ForecastRunBundle struct {
	Code       string
	Title      string
	Rate       float64
	GraceDays  int
	Capacity   int
	Pinned     bool
	WindowDays int
	BasketSize int
	Status     ForecastRunBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunBundle) IsTerminal() bool {
	switch f.Status {
	case ForecastRunBundleStatusExpired:
		return true
	}
	return false
}

func (f *ForecastRunBundle) CanMoveTo(next ForecastRunBundleStatus) bool {
	switch f.Status {
	case ForecastRunBundleStatusRequested:
		switch next {
		case ForecastRunBundleStatusGranted, ForecastRunBundleStatusExpired:
			return true
		}
		return false
	case ForecastRunBundleStatusGranted:
		switch next {
		case ForecastRunBundleStatusRevoked, ForecastRunBundleStatusExpired:
			return true
		}
		return false
	case ForecastRunBundleStatusRevoked:
		switch next {
		case ForecastRunBundleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunBundle) MoveTo(next ForecastRunBundleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run bundle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunBundle) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Title)
}

func (f *ForecastRunBundle) NetTotal() float64 {
	return math.Round((float64(f.Capacity)-float64(f.BasketSize))*100) / 100
}

func (f *ForecastRunBundle) Copy() *ForecastRunBundle {
	return &ForecastRunBundle{
		Code:       f.Code,
		Title:      f.Title,
		Rate:       f.Rate,
		GraceDays:  f.GraceDays,
		Capacity:   f.Capacity,
		Pinned:     f.Pinned,
		WindowDays: f.WindowDays,
		BasketSize: f.BasketSize,
		Status:     f.Status,
	}
}

func (f *ForecastRunBundle) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewForecastRunBundle starts a forecast run bundle in status requested.
func NewForecastRunBundle(code string, title string) *ForecastRunBundle {
	return &ForecastRunBundle{
		Code:       code,
		Title:      title,
		Rate:       0.0,
		GraceDays:  0,
		Capacity:   0,
		Pinned:     false,
		WindowDays: 0,
		BasketSize: 0,
		Status:     ForecastRunBundleStatusRequested,
	}
}

// ForecastRunBundleRule is a rule a forecast run bundle must pass. Check returns its problems, or none.
type ForecastRunBundleRule interface {
	Check(item *ForecastRunBundle) []string
}

type ForecastRunBundleWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunBundleRule = (*ForecastRunBundleWindowDaysRangeRule)(nil)

func (f *ForecastRunBundleWindowDaysRangeRule) Check(item *ForecastRunBundle) []string {
	value := item.WindowDays
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunBundleCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunBundleRule = (*ForecastRunBundleCodeLengthRule)(nil)

func (f *ForecastRunBundleCodeLengthRule) Check(item *ForecastRunBundle) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunBundleAllowedTitleRule struct {
	Allowed []string
}

var _ ForecastRunBundleRule = (*ForecastRunBundleAllowedTitleRule)(nil)

func (f *ForecastRunBundleAllowedTitleRule) Check(item *ForecastRunBundle) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

type ForecastRunBundleGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunBundleRule = (*ForecastRunBundleGraceDaysRangeRule)(nil)

func (f *ForecastRunBundleGraceDaysRangeRule) Check(item *ForecastRunBundle) []string {
	value := item.GraceDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunBundleCapacityRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunBundleRule = (*ForecastRunBundleCapacityRangeRule)(nil)

func (f *ForecastRunBundleCapacityRangeRule) Check(item *ForecastRunBundle) []string {
	value := item.Capacity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, f.Max))
	}
	return problems
}

// ForecastRunBundleValidator runs every rule of a forecast run bundle.
type ForecastRunBundleValidator struct {
	Rules []ForecastRunBundleRule
}

func (f *ForecastRunBundleValidator) Validate(item *ForecastRunBundle) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunBundleValidator) RequireValid(item *ForecastRunBundle) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunBundleValidator) ValidateAll(items []*ForecastRunBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunBundleValidator() *ForecastRunBundleValidator {
	return &ForecastRunBundleValidator{
		Rules: []ForecastRunBundleRule{
			&ForecastRunBundleWindowDaysRangeRule{Min: 80, Max: 120},
			&ForecastRunBundleCodeLengthRule{MaxLength: 16},
			&ForecastRunBundleAllowedTitleRule{Allowed: []string{"primary", "default", "strict"}},
			&ForecastRunBundleGraceDaysRangeRule{Min: 86400, Max: 86400},
			&ForecastRunBundleCapacityRangeRule{Min: 80, Max: 120},
		},
	}
}

// ForecastRunBundleStore keeps forecast run bundles by code.
type ForecastRunBundleStore interface {
	Find(code string) (*ForecastRunBundle, bool)
	Save(item *ForecastRunBundle)
	Remove(code string) bool
	List() []*ForecastRunBundle
}

// MemoryForecastRunBundleStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunBundleStore struct {
	Items map[string]*ForecastRunBundle
	Order []string
}

var _ ForecastRunBundleStore = (*MemoryForecastRunBundleStore)(nil)

func (m *MemoryForecastRunBundleStore) Find(code string) (*ForecastRunBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunBundleStore) Save(item *ForecastRunBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunBundleStore) Remove(code string) bool {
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

func (m *MemoryForecastRunBundleStore) List() []*ForecastRunBundle {
	out := []*ForecastRunBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunBundleStore() ForecastRunBundleStore {
	return &MemoryForecastRunBundleStore{Items: map[string]*ForecastRunBundle{}, Order: []string{}}
}

// CachedForecastRunBundleStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunBundleStore struct {
	Inner  ForecastRunBundleStore
	Cache  *cache.TTLCache[*ForecastRunBundle]
	Hits   int
	Misses int
}

var _ ForecastRunBundleStore = (*CachedForecastRunBundleStore)(nil)

func (c *CachedForecastRunBundleStore) Find(code string) (*ForecastRunBundle, bool) {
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

func (c *CachedForecastRunBundleStore) Save(item *ForecastRunBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunBundleStore) List() []*ForecastRunBundle {
	return c.Inner.List()
}

func NewCachedForecastRunBundleStore(inner ForecastRunBundleStore, ttl int, clockValue clock.Clock) ForecastRunBundleStore {
	return &CachedForecastRunBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunBundleQuery selects forecast run bundles. Empty fields match all.
type ForecastRunBundleQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunBundleQuery) Matches(item *ForecastRunBundle) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunBundleQuery) Apply(items []*ForecastRunBundle) []*ForecastRunBundle {
	matched := collections.Filter(items, func(candidate *ForecastRunBundle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunBundles(store ForecastRunBundleStore, query *ForecastRunBundleQuery) []*ForecastRunBundle {
	return query.Apply(store.List())
}

// ForecastRunBundleReport totals of forecast run bundles by title.
type ForecastRunBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunBundleReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunBundleReport(title string, items []*ForecastRunBundle, clockValue clock.Clock) *ForecastRunBundleReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunBundle) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunBundleCoordinator moves forecast run bundles through their life cycle and keeps a journal of
// what it did.
type ForecastRunBundleCoordinator struct {
	Store     ForecastRunBundleStore
	Validator *ForecastRunBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *ForecastRunBundleCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunBundleCoordinator) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run bundle %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *ForecastRunBundleCoordinator) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run bundle %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *ForecastRunBundleCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewForecastRunBundleCoordinator(store ForecastRunBundleStore, clockValue clock.Clock) *ForecastRunBundleCoordinator {
	return &ForecastRunBundleCoordinator{
		Store:     store,
		Validator: DefaultForecastRunBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeForecastRunBundleCode puts a forecast run bundle code in its canonical FRB- form.
func NormalizeForecastRunBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRB-") {
		return clean
	}
	return fmt.Sprintf("FRB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ForecastRunBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ForecastRunBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeForecastRunBundle runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunBundle() int {
	policy := retry.DefaultPolicy("forecast-run-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
