// Package budget holds the wishlist budget records of clienteling's wishlist work, and the rules, stores, and
// calculations around them.
package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistBudgetStatus where a wishlist budget is in its life cycle.
type WishlistBudgetStatus string

const (
	WishlistBudgetStatusOpen     WishlistBudgetStatus = "open"
	WishlistBudgetStatusInReview WishlistBudgetStatus = "in_review"
	WishlistBudgetStatusResolved WishlistBudgetStatus = "resolved"
	WishlistBudgetStatusReopened WishlistBudgetStatus = "reopened"
	WishlistBudgetStatusArchived WishlistBudgetStatus = "archived"
)

// WishlistBudget is one wishlist budget, with what the planners need to act on it.
type WishlistBudget struct {
	Code        string
	Title       string
	Pinned      bool
	Brand       string
	EndsAt      int
	Approved    bool
	Retries     int
	ExternalRef string
	Summary     string
	VendorID    string
	WindowDays  int
	Status      WishlistBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistBudget) IsTerminal() bool {
	switch w.Status {
	case WishlistBudgetStatusArchived:
		return true
	}
	return false
}

func (w *WishlistBudget) CanMoveTo(next WishlistBudgetStatus) bool {
	switch w.Status {
	case WishlistBudgetStatusOpen:
		return next == WishlistBudgetStatusResolved
	case WishlistBudgetStatusInReview:
		switch next {
		case WishlistBudgetStatusResolved:
			return true
		}
		return false
	case WishlistBudgetStatusResolved:
		switch next {
		case WishlistBudgetStatusReopened, WishlistBudgetStatusArchived:
			return true
		}
		return false
	case WishlistBudgetStatusReopened:
		return next == WishlistBudgetStatusArchived
	}
	return false
}

func (w *WishlistBudget) MoveTo(next WishlistBudgetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist budget %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistBudget) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Title)
}

func (w *WishlistBudget) NetLoad() float64 {
	return math.Round((float64(w.Retries)-float64(w.WindowDays))*100) / 100
}

func (w *WishlistBudget) Copy() *WishlistBudget {
	return &WishlistBudget{
		Code:        w.Code,
		Title:       w.Title,
		Pinned:      w.Pinned,
		Brand:       w.Brand,
		EndsAt:      w.EndsAt,
		Approved:    w.Approved,
		Retries:     w.Retries,
		ExternalRef: w.ExternalRef,
		Summary:     w.Summary,
		VendorID:    w.VendorID,
		WindowDays:  w.WindowDays,
		Status:      w.Status,
	}
}

func (w *WishlistBudget) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWishlistBudget starts a wishlist budget in status open.
func NewWishlistBudget(code string, title string) *WishlistBudget {
	return &WishlistBudget{
		Code:        code,
		Title:       title,
		Pinned:      false,
		Brand:       "",
		EndsAt:      0,
		Approved:    false,
		Retries:     0,
		ExternalRef: "",
		Summary:     "",
		VendorID:    "",
		WindowDays:  0,
		Status:      WishlistBudgetStatusOpen,
	}
}

// WishlistBudgetRule is a rule a wishlist budget must pass. Check returns its problems, or none.
type WishlistBudgetRule interface {
	Check(item *WishlistBudget) []string
}

type WishlistBudgetRequiredBrandRule struct {
	Message string
}

var _ WishlistBudgetRule = (*WishlistBudgetRequiredBrandRule)(nil)

func (w *WishlistBudgetRequiredBrandRule) Check(item *WishlistBudget) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistBudgetExternalRefLengthRule struct {
	MaxLength int
}

var _ WishlistBudgetRule = (*WishlistBudgetExternalRefLengthRule)(nil)

func (w *WishlistBudgetExternalRefLengthRule) Check(item *WishlistBudget) []string {
	size := len(item.ExternalRef)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistBudgetRetriesRangeRule struct {
	Min int
	Max int
}

var _ WishlistBudgetRule = (*WishlistBudgetRetriesRangeRule)(nil)

func (w *WishlistBudgetRetriesRangeRule) Check(item *WishlistBudget) []string {
	value := item.Retries
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistBudgetCodePrefixRule struct {
	Prefix string
}

var _ WishlistBudgetRule = (*WishlistBudgetCodePrefixRule)(nil)

func (w *WishlistBudgetCodePrefixRule) Check(item *WishlistBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistBudgetEndsAtRangeRule struct {
	Min int
	Max int
}

var _ WishlistBudgetRule = (*WishlistBudgetEndsAtRangeRule)(nil)

func (w *WishlistBudgetEndsAtRangeRule) Check(item *WishlistBudget) []string {
	value := item.EndsAt
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistBudgetPinnedGuardRule struct {
	Limit int
}

var _ WishlistBudgetRule = (*WishlistBudgetPinnedGuardRule)(nil)

func (w *WishlistBudgetPinnedGuardRule) Check(item *WishlistBudget) []string {
	if item.Pinned && item.EndsAt > w.Limit {
		return []string{fmt.Sprintf("ends at %v exceeds %v while pinned", item.EndsAt, w.Limit)}
	}
	return []string{}
}

// WishlistBudgetValidator runs every rule of a wishlist budget.
type WishlistBudgetValidator struct {
	Rules []WishlistBudgetRule
}

func (w *WishlistBudgetValidator) Validate(item *WishlistBudget) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistBudgetValidator) RequireValid(item *WishlistBudget) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistBudgetValidator) ValidateAll(items []*WishlistBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistBudgetValidator() *WishlistBudgetValidator {
	return &WishlistBudgetValidator{
		Rules: []WishlistBudgetRule{
			&WishlistBudgetRequiredBrandRule{Message: "wishlist budget needs this field"},
			&WishlistBudgetExternalRefLengthRule{MaxLength: 3600},
			&WishlistBudgetRetriesRangeRule{Min: 120, Max: 1000},
			&WishlistBudgetCodePrefixRule{Prefix: "OPS"},
			&WishlistBudgetEndsAtRangeRule{Min: 64, Max: 80},
			&WishlistBudgetPinnedGuardRule{Limit: 64},
		},
	}
}

// WishlistBudgetStore keeps wishlist budgets by code.
type WishlistBudgetStore interface {
	Find(code string) (*WishlistBudget, bool)
	Save(item *WishlistBudget)
	Remove(code string) bool
	List() []*WishlistBudget
}

// MemoryWishlistBudgetStore keeps records in memory, in the order they were first saved.
type MemoryWishlistBudgetStore struct {
	Items map[string]*WishlistBudget
	Order []string
}

var _ WishlistBudgetStore = (*MemoryWishlistBudgetStore)(nil)

func (m *MemoryWishlistBudgetStore) Find(code string) (*WishlistBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistBudgetStore) Save(item *WishlistBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistBudgetStore) Remove(code string) bool {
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

func (m *MemoryWishlistBudgetStore) List() []*WishlistBudget {
	out := []*WishlistBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistBudgetStore() WishlistBudgetStore {
	return &MemoryWishlistBudgetStore{Items: map[string]*WishlistBudget{}, Order: []string{}}
}

// CachedWishlistBudgetStore serves reads from a short-lived cache in front of another store.
type CachedWishlistBudgetStore struct {
	Inner  WishlistBudgetStore
	Cache  *cache.TTLCache[*WishlistBudget]
	Hits   int
	Misses int
}

var _ WishlistBudgetStore = (*CachedWishlistBudgetStore)(nil)

func (c *CachedWishlistBudgetStore) Find(code string) (*WishlistBudget, bool) {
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

func (c *CachedWishlistBudgetStore) Save(item *WishlistBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistBudgetStore) List() []*WishlistBudget {
	return c.Inner.List()
}

func NewCachedWishlistBudgetStore(inner WishlistBudgetStore, ttl int, clockValue clock.Clock) WishlistBudgetStore {
	return &CachedWishlistBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistBudgetQuery selects wishlist budgets. Empty fields match all.
type WishlistBudgetQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (w *WishlistBudgetQuery) Matches(item *WishlistBudget) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.EndsAt < w.MinEndsAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistBudgetQuery) Apply(items []*WishlistBudget) []*WishlistBudget {
	matched := collections.Filter(items, func(candidate *WishlistBudget) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistBudgets(store WishlistBudgetStore, query *WishlistBudgetQuery) []*WishlistBudget {
	return query.Apply(store.List())
}

// WishlistBudgetAdjuster is one step of the wishlist budget calculation.
type WishlistBudgetAdjuster interface {
	Describe() string
	Adjust(item *WishlistBudget, value float64) float64
}

type FlaggedWishlistBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistBudgetAdjuster = (*FlaggedWishlistBudgetAdjuster)(nil)

func (f *FlaggedWishlistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistBudgetAdjuster) Adjust(item *WishlistBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWishlistBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistBudgetAdjuster = (*TieredWishlistBudgetAdjuster)(nil)

func (twba *TieredWishlistBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twba.Bounds))
}

func (twba *TieredWishlistBudgetAdjuster) Adjust(item *WishlistBudget, value float64) float64 {
	for index := range len(twba.Bounds) {
		if value <= twba.Bounds[index] && index < len(twba.Rates) {
			return value * twba.Rates[index]
		}
	}
	return value
}

type WishlistBudgetRetriesOffsetAdjuster struct {
	Weight float64
}

var _ WishlistBudgetAdjuster = (*WishlistBudgetRetriesOffsetAdjuster)(nil)

func (w *WishlistBudgetRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", w.Weight)
}

func (w *WishlistBudgetRetriesOffsetAdjuster) Adjust(item *WishlistBudget, value float64) float64 {
	return value + float64(item.Retries)*w.Weight
}

// WishlistBudgetEngine runs the wishlist budget steps in order and keeps a trace of each.
type WishlistBudgetEngine struct {
	Steps   []WishlistBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistBudgetEngine) Run(item *WishlistBudget) float64 {
	current := item.NetLoad()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WishlistBudgetEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistBudgetEngine) EvaluateAll(items []*WishlistBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistBudgetEngine(flagsValue *flags.Registry) *WishlistBudgetEngine {
	return &WishlistBudgetEngine{
		Steps: []WishlistBudgetAdjuster{
			&FlaggedWishlistBudgetAdjuster{Flags: flagsValue, Flag: "wishlist-budget-manual", Percent: -5.9},
			&TieredWishlistBudgetAdjuster{Bounds: []float64{4430.0, 9723.0}, Rates: []float64{1.15, 0.89}},
			&WishlistBudgetRetriesOffsetAdjuster{Weight: 1.92},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 22708.9,
	}
}

// WishlistBudgetReport totals of wishlist budgets by title.
type WishlistBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistBudgetReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistBudgetReport(title string, items []*WishlistBudget, clockValue clock.Clock) *WishlistBudgetReport {
	groups := collections.GroupBy(items, func(entry *WishlistBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WishlistBudget) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &WishlistBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistBudgetDesk moves wishlist budgets through their life cycle and keeps a journal of what it did.
type WishlistBudgetDesk struct {
	Store     WishlistBudgetStore
	Validator *WishlistBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistBudgetEngine
}

func (w *WishlistBudgetDesk) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistBudgetDesk) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist budget %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistBudgetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WishlistBudgetDesk) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist budget %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistBudgetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WishlistBudgetDesk) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist budget %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistBudgetDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWishlistBudgetDesk(store WishlistBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistBudgetDesk {
	return &WishlistBudgetDesk{
		Store:     store,
		Validator: DefaultWishlistBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistBudgetEngine(flagsValue),
	}
}

func WishlistBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeWishlistBudget runs the default retry policy against a probe that succeeds late.
func ProbeWishlistBudget() int {
	policy := retry.DefaultPolicy("wishlist-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
