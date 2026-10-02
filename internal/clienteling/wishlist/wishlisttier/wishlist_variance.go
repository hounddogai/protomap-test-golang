package wishlisttier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistVarianceStatus where a wishlist variance is in its life cycle.
type WishlistVarianceStatus string

const (
	WishlistVarianceStatusDraft     WishlistVarianceStatus = "draft"
	WishlistVarianceStatusPending   WishlistVarianceStatus = "pending"
	WishlistVarianceStatusActive    WishlistVarianceStatus = "active"
	WishlistVarianceStatusSuspended WishlistVarianceStatus = "suspended"
	WishlistVarianceStatusClosed    WishlistVarianceStatus = "closed"
)

// WishlistVariance is the record of a wishlist variance and its current status.
type WishlistVariance struct {
	Code      string
	Name      string
	StartsAt  int
	UpdatedAt int
	Approved  bool
	StoreID   string
	Budget    float64
	Archived  bool
	Status    WishlistVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistVariance) IsTerminal() bool {
	switch w.Status {
	case WishlistVarianceStatusClosed:
		return true
	}
	return false
}

func (w *WishlistVariance) CanMoveTo(next WishlistVarianceStatus) bool {
	switch w.Status {
	case WishlistVarianceStatusDraft:
		switch next {
		case WishlistVarianceStatusPending, WishlistVarianceStatusActive:
			return true
		}
		return false
	case WishlistVarianceStatusPending:
		return next == WishlistVarianceStatusSuspended || next == WishlistVarianceStatusClosed
	case WishlistVarianceStatusActive:
		return next == WishlistVarianceStatusSuspended || next == WishlistVarianceStatusClosed
	case WishlistVarianceStatusSuspended:
		return next == WishlistVarianceStatusClosed
	}
	return false
}

func (w *WishlistVariance) MoveTo(next WishlistVarianceStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist variance %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistVariance) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WishlistVariance) WeightedExposure() float64 {
	return math.Round(w.Budget*float64(w.StartsAt)*100) / 100
}

func (w *WishlistVariance) Copy() *WishlistVariance {
	return &WishlistVariance{
		Code:      w.Code,
		Name:      w.Name,
		StartsAt:  w.StartsAt,
		UpdatedAt: w.UpdatedAt,
		Approved:  w.Approved,
		StoreID:   w.StoreID,
		Budget:    w.Budget,
		Archived:  w.Archived,
		Status:    w.Status,
	}
}

func (w *WishlistVariance) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWishlistVariance starts a wishlist variance in status draft.
func NewWishlistVariance(code string, name string) *WishlistVariance {
	return &WishlistVariance{
		Code:      code,
		Name:      name,
		StartsAt:  0,
		UpdatedAt: 0,
		Approved:  false,
		StoreID:   "",
		Budget:    0.0,
		Archived:  false,
		Status:    WishlistVarianceStatusDraft,
	}
}

// WishlistVarianceRule is a rule a wishlist variance must pass. Check returns its problems, or none.
type WishlistVarianceRule interface {
	Check(item *WishlistVariance) []string
}

type WishlistVarianceCodePrefixRule struct {
	Prefix string
}

var _ WishlistVarianceRule = (*WishlistVarianceCodePrefixRule)(nil)

func (w *WishlistVarianceCodePrefixRule) Check(item *WishlistVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistVarianceApprovedGuardRule struct {
	Limit int
}

var _ WishlistVarianceRule = (*WishlistVarianceApprovedGuardRule)(nil)

func (w *WishlistVarianceApprovedGuardRule) Check(item *WishlistVariance) []string {
	if item.Approved && item.StartsAt > w.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while approved", item.StartsAt, w.Limit)}
	}
	return []string{}
}

type WishlistVarianceUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ WishlistVarianceRule = (*WishlistVarianceUpdatedAtRangeRule)(nil)

func (w *WishlistVarianceUpdatedAtRangeRule) Check(item *WishlistVariance) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistVarianceRequiredStoreIDRule struct {
	Message string
}

var _ WishlistVarianceRule = (*WishlistVarianceRequiredStoreIDRule)(nil)

func (w *WishlistVarianceRequiredStoreIDRule) Check(item *WishlistVariance) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistVarianceCodeLengthRule struct {
	MaxLength int
}

var _ WishlistVarianceRule = (*WishlistVarianceCodeLengthRule)(nil)

func (w *WishlistVarianceCodeLengthRule) Check(item *WishlistVariance) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistVarianceValidator runs every rule of a wishlist variance.
type WishlistVarianceValidator struct {
	Rules []WishlistVarianceRule
}

func (w *WishlistVarianceValidator) Validate(item *WishlistVariance) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistVarianceValidator) RequireValid(item *WishlistVariance) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistVarianceValidator) ValidateAll(items []*WishlistVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistVarianceValidator() *WishlistVarianceValidator {
	return &WishlistVarianceValidator{
		Rules: []WishlistVarianceRule{
			&WishlistVarianceCodePrefixRule{Prefix: "ACM"},
			&WishlistVarianceApprovedGuardRule{Limit: 86400},
			&WishlistVarianceUpdatedAtRangeRule{Min: 1000, Max: 3600},
			&WishlistVarianceRequiredStoreIDRule{Message: "wishlist variance needs this field"},
			&WishlistVarianceCodeLengthRule{MaxLength: 3600},
		},
	}
}

// WishlistVarianceStore keeps wishlist variances by code.
type WishlistVarianceStore interface {
	Find(code string) (*WishlistVariance, bool)
	Save(item *WishlistVariance)
	Remove(code string) bool
	List() []*WishlistVariance
}

// MemoryWishlistVarianceStore keeps records in memory, in the order they were first saved.
type MemoryWishlistVarianceStore struct {
	Items map[string]*WishlistVariance
	Order []string
}

var _ WishlistVarianceStore = (*MemoryWishlistVarianceStore)(nil)

func (m *MemoryWishlistVarianceStore) Find(code string) (*WishlistVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistVarianceStore) Save(item *WishlistVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistVarianceStore) Remove(code string) bool {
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

func (m *MemoryWishlistVarianceStore) List() []*WishlistVariance {
	out := []*WishlistVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistVarianceStore() WishlistVarianceStore {
	return &MemoryWishlistVarianceStore{Items: map[string]*WishlistVariance{}, Order: []string{}}
}

// CachedWishlistVarianceStore serves reads from a short-lived cache in front of another store.
type CachedWishlistVarianceStore struct {
	Inner  WishlistVarianceStore
	Cache  *cache.TTLCache[*WishlistVariance]
	Hits   int
	Misses int
}

var _ WishlistVarianceStore = (*CachedWishlistVarianceStore)(nil)

func (c *CachedWishlistVarianceStore) Find(code string) (*WishlistVariance, bool) {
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

func (c *CachedWishlistVarianceStore) Save(item *WishlistVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistVarianceStore) List() []*WishlistVariance {
	return c.Inner.List()
}

func NewCachedWishlistVarianceStore(inner WishlistVarianceStore, ttl int, clockValue clock.Clock) WishlistVarianceStore {
	return &CachedWishlistVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistVarianceQuery selects wishlist variances. Empty fields match all.
type WishlistVarianceQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (w *WishlistVarianceQuery) Matches(item *WishlistVariance) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.UpdatedAt < w.MinUpdatedAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistVarianceQuery) Apply(items []*WishlistVariance) []*WishlistVariance {
	matched := collections.Filter(items, func(candidate *WishlistVariance) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistVariances(store WishlistVarianceStore, query *WishlistVarianceQuery) []*WishlistVariance {
	return query.Apply(store.List())
}

// WishlistVarianceFactor is one step of the wishlist variance calculation.
type WishlistVarianceFactor interface {
	Describe() string
	Adjust(item *WishlistVariance, value float64) float64
}

type PercentWishlistVarianceAdjuster struct {
	Percent float64
}

var _ WishlistVarianceFactor = (*PercentWishlistVarianceAdjuster)(nil)

func (p *PercentWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistVarianceAdjuster) Adjust(item *WishlistVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedWishlistVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistVarianceFactor = (*FlaggedWishlistVarianceAdjuster)(nil)

func (f *FlaggedWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistVarianceAdjuster) Adjust(item *WishlistVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameWishlistVarianceAdjuster struct {
	Factors map[string]float64
}

var _ WishlistVarianceFactor = (*NameWishlistVarianceAdjuster)(nil)

func (n *NameWishlistVarianceAdjuster) Describe() string {
	return "by name"
}

func (n *NameWishlistVarianceAdjuster) Adjust(item *WishlistVariance, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WishlistVarianceEngine runs the wishlist variance steps in order and keeps a trace of each.
type WishlistVarianceEngine struct {
	Steps   []WishlistVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistVarianceEngine) Run(item *WishlistVariance) float64 {
	current := item.WeightedExposure()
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

func (w *WishlistVarianceEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistVarianceEngine) EvaluateAll(items []*WishlistVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistVarianceEngine(flagsValue *flags.Registry) *WishlistVarianceEngine {
	return &WishlistVarianceEngine{
		Steps: []WishlistVarianceFactor{
			&PercentWishlistVarianceAdjuster{Percent: -24.6},
			&FlaggedWishlistVarianceAdjuster{Flags: flagsValue, Flag: "wishlist-variance-legacy", Percent: 6.8},
			&NameWishlistVarianceAdjuster{
				Factors: map[string]float64{"retail": 1.15, "north": 0.99, "east": 0.73},
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 42815.8,
	}
}

// WishlistVarianceReport totals of wishlist variances by name.
type WishlistVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistVarianceReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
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

func BuildWishlistVarianceReport(title string, items []*WishlistVariance, clockValue clock.Clock) *WishlistVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &WishlistVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistVarianceDesk moves wishlist variances through their life cycle and keeps a journal of what it did.
type WishlistVarianceDesk struct {
	Store     WishlistVarianceStore
	Validator *WishlistVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistVarianceEngine
}

func (w *WishlistVarianceDesk) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistVarianceDesk) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist variance %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistVarianceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WishlistVarianceDesk) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist variance %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistVarianceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WishlistVarianceDesk) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist variance %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistVarianceDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewWishlistVarianceDesk(store WishlistVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *WishlistVarianceDesk {
	return &WishlistVarianceDesk{
		Store:     store,
		Validator: DefaultWishlistVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistVarianceEngine(flagsValue),
	}
}

func WishlistVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// WishlistVarianceBudgetFit counts how many amounts fit in a budget of 20478.0, in order.
func WishlistVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20478.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyWishlistVariance names the band a wishlist variance score falls in.
func ClassifyWishlistVariance(score float64) string {
	if score < 47.8 {
		return "critical"
	}
	if score < 54.1 {
		return "medium"
	}
	if score < 65.9 {
		return "high"
	}
	if score < 70.5 {
		return "minimal"
	}
	return "low"
}
