package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistCycleStatus where a wishlist cycle is in its life cycle.
type WishlistCycleStatus string

const (
	WishlistCycleStatusNew     WishlistCycleStatus = "new"
	WishlistCycleStatusQueued  WishlistCycleStatus = "queued"
	WishlistCycleStatusRunning WishlistCycleStatus = "running"
	WishlistCycleStatusDone    WishlistCycleStatus = "done"
	WishlistCycleStatusFailed  WishlistCycleStatus = "failed"
)

// WishlistCycle is the record of a wishlist cycle and its current status.
type WishlistCycle struct {
	Code            string
	Title           string
	Discount        float64
	Pinned          bool
	Currency        string
	FloorValue      float64
	DurationMinutes int
	UpdatedAt       int
	TaxCode         string
	ListPrice       float64
	StartsAt        int
	Status          WishlistCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistCycle) IsTerminal() bool {
	switch w.Status {
	case WishlistCycleStatusFailed:
		return true
	}
	return false
}

func (w *WishlistCycle) CanMoveTo(next WishlistCycleStatus) bool {
	switch w.Status {
	case WishlistCycleStatusNew:
		return next == WishlistCycleStatusRunning || next == WishlistCycleStatusDone
	case WishlistCycleStatusQueued:
		return next == WishlistCycleStatusRunning
	case WishlistCycleStatusRunning:
		switch next {
		case WishlistCycleStatusDone, WishlistCycleStatusFailed:
			return true
		}
		return false
	case WishlistCycleStatusDone:
		switch next {
		case WishlistCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistCycle) MoveTo(next WishlistCycleStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist cycle %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistCycle) Label() string {
	return fmt.Sprintf("%v %v", "wishlist cycle", w.Code)
}

func (w *WishlistCycle) WeightedValue() float64 {
	return math.Round(float64(w.UpdatedAt)*w.FloorValue*100) / 100
}

func (w *WishlistCycle) Copy() *WishlistCycle {
	return &WishlistCycle{
		Code:            w.Code,
		Title:           w.Title,
		Discount:        w.Discount,
		Pinned:          w.Pinned,
		Currency:        w.Currency,
		FloorValue:      w.FloorValue,
		DurationMinutes: w.DurationMinutes,
		UpdatedAt:       w.UpdatedAt,
		TaxCode:         w.TaxCode,
		ListPrice:       w.ListPrice,
		StartsAt:        w.StartsAt,
		Status:          w.Status,
	}
}

func (w *WishlistCycle) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWishlistCycle starts a wishlist cycle in status new.
func NewWishlistCycle(code string, title string) *WishlistCycle {
	return &WishlistCycle{
		Code:            code,
		Title:           title,
		Discount:        0.0,
		Pinned:          false,
		Currency:        "",
		FloorValue:      0.0,
		DurationMinutes: 0,
		UpdatedAt:       0,
		TaxCode:         "",
		ListPrice:       0.0,
		StartsAt:        0,
		Status:          WishlistCycleStatusNew,
	}
}

// WishlistCycleRule is a rule a wishlist cycle must pass. Check returns its problems, or none.
type WishlistCycleRule interface {
	Check(item *WishlistCycle) []string
}

type WishlistCycleRequiredTitleRule struct {
	Message string
}

var _ WishlistCycleRule = (*WishlistCycleRequiredTitleRule)(nil)

func (w *WishlistCycleRequiredTitleRule) Check(item *WishlistCycle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistCycleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ WishlistCycleRule = (*WishlistCycleDurationMinutesRangeRule)(nil)

func (w *WishlistCycleDurationMinutesRangeRule) Check(item *WishlistCycle) []string {
	value := item.DurationMinutes
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistCycleFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistCycleRule = (*WishlistCycleFloorValueRangeRule)(nil)

func (w *WishlistCycleFloorValueRangeRule) Check(item *WishlistCycle) []string {
	value := item.FloorValue
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistCycleCodeLengthRule struct {
	MaxLength int
}

var _ WishlistCycleRule = (*WishlistCycleCodeLengthRule)(nil)

func (w *WishlistCycleCodeLengthRule) Check(item *WishlistCycle) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistCycleValidator runs every rule of a wishlist cycle.
type WishlistCycleValidator struct {
	Rules []WishlistCycleRule
}

func (w *WishlistCycleValidator) Validate(item *WishlistCycle) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistCycleValidator) RequireValid(item *WishlistCycle) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistCycleValidator) ValidateAll(items []*WishlistCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistCycleValidator() *WishlistCycleValidator {
	return &WishlistCycleValidator{
		Rules: []WishlistCycleRule{
			&WishlistCycleRequiredTitleRule{Message: "wishlist cycle needs this field"},
			&WishlistCycleDurationMinutesRangeRule{Min: 86400, Max: 86400},
			&WishlistCycleFloorValueRangeRule{Min: 4.2, Max: 2752.5},
			&WishlistCycleCodeLengthRule{MaxLength: 64},
		},
	}
}

// WishlistCycleStore keeps wishlist cycles by code.
type WishlistCycleStore interface {
	Find(code string) (*WishlistCycle, bool)
	Save(item *WishlistCycle)
	Remove(code string) bool
	List() []*WishlistCycle
}

// MemoryWishlistCycleStore keeps records in memory, in the order they were first saved.
type MemoryWishlistCycleStore struct {
	Items map[string]*WishlistCycle
	Order []string
}

var _ WishlistCycleStore = (*MemoryWishlistCycleStore)(nil)

func (m *MemoryWishlistCycleStore) Find(code string) (*WishlistCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistCycleStore) Save(item *WishlistCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistCycleStore) Remove(code string) bool {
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

func (m *MemoryWishlistCycleStore) List() []*WishlistCycle {
	out := []*WishlistCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistCycleStore() WishlistCycleStore {
	return &MemoryWishlistCycleStore{Items: map[string]*WishlistCycle{}, Order: []string{}}
}

// CachedWishlistCycleStore serves reads from a short-lived cache in front of another store.
type CachedWishlistCycleStore struct {
	Inner  WishlistCycleStore
	Cache  *cache.TTLCache[*WishlistCycle]
	Hits   int
	Misses int
}

var _ WishlistCycleStore = (*CachedWishlistCycleStore)(nil)

func (c *CachedWishlistCycleStore) Find(code string) (*WishlistCycle, bool) {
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

func (c *CachedWishlistCycleStore) Save(item *WishlistCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistCycleStore) List() []*WishlistCycle {
	return c.Inner.List()
}

func NewCachedWishlistCycleStore(inner WishlistCycleStore, ttl int, clockValue clock.Clock) WishlistCycleStore {
	return &CachedWishlistCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistCycleQuery selects wishlist cycles. Empty fields match all.
type WishlistCycleQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (w *WishlistCycleQuery) Matches(item *WishlistCycle) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.FloorValue < w.MinFloorValue {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistCycleQuery) Apply(items []*WishlistCycle) []*WishlistCycle {
	matched := collections.Filter(items, func(candidate *WishlistCycle) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistCycles(store WishlistCycleStore, query *WishlistCycleQuery) []*WishlistCycle {
	return query.Apply(store.List())
}

// WishlistCycleView how screens and exports show a wishlist cycle.
type WishlistCycleView struct {
	Code            string
	TitleText       string
	DiscountText    string
	Pinned          string
	Currency        string
	FloorValueText  string
	DurationMinutes string
	UpdatedAt       string
	TaxCode         string
	ListPrice       string
	StartsAt        string
	StatusLabel     string
}

func ToWishlistCycleView(item *WishlistCycle) *WishlistCycleView {
	return &WishlistCycleView{
		Code:            item.Code,
		TitleText:       item.Title,
		DiscountText:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		Currency:        item.Currency,
		FloorValueText:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		TaxCode:         text.Truncate(item.TaxCode, 80),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StartsAt:        strconv.Itoa(item.StartsAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistCycleViews(items []*WishlistCycle) []*WishlistCycleView {
	views := []*WishlistCycleView{}
	for _, item := range items {
		views = append(views, ToWishlistCycleView(item))
	}
	return views
}

func SumWishlistCycleView(view *WishlistCycleView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedDiscount + parsedFloorValue + float64(parsedDurationMinutes), nil
}

// WishlistCycleCoordinator moves wishlist cycles through their life cycle and keeps a journal of what it did.
type WishlistCycleCoordinator struct {
	Store     WishlistCycleStore
	Validator *WishlistCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistCycleCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistCycleCoordinator) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist cycle %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (w *WishlistCycleCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist cycle %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (w *WishlistCycleCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewWishlistCycleCoordinator(store WishlistCycleStore, clockValue clock.Clock) *WishlistCycleCoordinator {
	return &WishlistCycleCoordinator{
		Store:     store,
		Validator: DefaultWishlistCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// WishlistCycleBudgetFit counts how many amounts fit in a budget of 80559.0, in order.
func WishlistCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80559.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeWishlistCycleCode puts a wishlist cycle code in its canonical WC- form.
func NormalizeWishlistCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WC-") {
		return clean
	}
	return fmt.Sprintf("WC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWishlistCycle runs the default retry policy against a probe that succeeds late.
func ProbeWishlistCycle() int {
	policy := retry.DefaultPolicy("wishlist-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
