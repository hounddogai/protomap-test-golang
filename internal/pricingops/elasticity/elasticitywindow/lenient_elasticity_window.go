package elasticitywindow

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

// LenientElasticityWindowStatus where a lenient elasticity window is in its life cycle.
type LenientElasticityWindowStatus string

const (
	LenientElasticityWindowStatusDraft     LenientElasticityWindowStatus = "draft"
	LenientElasticityWindowStatusPending   LenientElasticityWindowStatus = "pending"
	LenientElasticityWindowStatusActive    LenientElasticityWindowStatus = "active"
	LenientElasticityWindowStatusSuspended LenientElasticityWindowStatus = "suspended"
	LenientElasticityWindowStatusClosed    LenientElasticityWindowStatus = "closed"
)

// LenientElasticityWindow is the record of a lenient elasticity window and its current status.
type LenientElasticityWindow struct {
	Code         string
	Label        string
	Segment      string
	Approved     bool
	StoreID      string
	DiscountRate float64
	Retries      int
	BasketSize   int
	Attempts     int
	Ceiling      float64
	ReorderPoint int
	Status       LenientElasticityWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientElasticityWindow) IsTerminal() bool {
	switch l.Status {
	case LenientElasticityWindowStatusClosed:
		return true
	}
	return false
}

func (l *LenientElasticityWindow) CanMoveTo(next LenientElasticityWindowStatus) bool {
	switch l.Status {
	case LenientElasticityWindowStatusDraft:
		switch next {
		case LenientElasticityWindowStatusPending, LenientElasticityWindowStatusSuspended:
			return true
		}
		return false
	case LenientElasticityWindowStatusPending:
		return next == LenientElasticityWindowStatusActive || next == LenientElasticityWindowStatusClosed
	case LenientElasticityWindowStatusActive:
		return next == LenientElasticityWindowStatusSuspended || next == LenientElasticityWindowStatusClosed
	case LenientElasticityWindowStatusSuspended:
		switch next {
		case LenientElasticityWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientElasticityWindow) MoveTo(next LenientElasticityWindowStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient elasticity window %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientElasticityWindow) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient elasticity window", l.Code)
}

func (l *LenientElasticityWindow) AdjustedValue() float64 {
	return math.Round((float64(l.Attempts)+l.DiscountRate)*100) / 100
}

func (l *LenientElasticityWindow) Copy() *LenientElasticityWindow {
	return &LenientElasticityWindow{
		Code:         l.Code,
		Label:        l.Label,
		Segment:      l.Segment,
		Approved:     l.Approved,
		StoreID:      l.StoreID,
		DiscountRate: l.DiscountRate,
		Retries:      l.Retries,
		BasketSize:   l.BasketSize,
		Attempts:     l.Attempts,
		Ceiling:      l.Ceiling,
		ReorderPoint: l.ReorderPoint,
		Status:       l.Status,
	}
}

func (l *LenientElasticityWindow) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLenientElasticityWindow starts a lenient elasticity window in status draft.
func NewLenientElasticityWindow(code string, label string) *LenientElasticityWindow {
	return &LenientElasticityWindow{
		Code:         code,
		Label:        label,
		Segment:      "",
		Approved:     false,
		StoreID:      "",
		DiscountRate: 0.0,
		Retries:      0,
		BasketSize:   0,
		Attempts:     0,
		Ceiling:      0.0,
		ReorderPoint: 0,
		Status:       LenientElasticityWindowStatusDraft,
	}
}

// LenientElasticityWindowRule is a rule a lenient elasticity window must pass. Check returns its problems, or
// none.
type LenientElasticityWindowRule interface {
	Check(item *LenientElasticityWindow) []string
}

type LenientElasticityWindowRequiredCodeRule struct {
	Message string
}

var _ LenientElasticityWindowRule = (*LenientElasticityWindowRequiredCodeRule)(nil)

func (l *LenientElasticityWindowRequiredCodeRule) Check(item *LenientElasticityWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientElasticityWindowCodeLengthRule struct {
	MaxLength int
}

var _ LenientElasticityWindowRule = (*LenientElasticityWindowCodeLengthRule)(nil)

func (l *LenientElasticityWindowCodeLengthRule) Check(item *LenientElasticityWindow) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientElasticityWindowDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientElasticityWindowRule = (*LenientElasticityWindowDiscountRateRangeRule)(nil)

func (l *LenientElasticityWindowDiscountRateRangeRule) Check(item *LenientElasticityWindow) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, l.Max))
	}
	return problems
}

type LenientElasticityWindowBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ LenientElasticityWindowRule = (*LenientElasticityWindowBasketSizeRangeRule)(nil)

func (l *LenientElasticityWindowBasketSizeRangeRule) Check(item *LenientElasticityWindow) []string {
	value := item.BasketSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, l.Max))
	}
	return problems
}

// LenientElasticityWindowValidator runs every rule of a lenient elasticity window.
type LenientElasticityWindowValidator struct {
	Rules []LenientElasticityWindowRule
}

func (l *LenientElasticityWindowValidator) Validate(item *LenientElasticityWindow) []string {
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

func (l *LenientElasticityWindowValidator) RequireValid(item *LenientElasticityWindow) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientElasticityWindowValidator) ValidateAll(items []*LenientElasticityWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientElasticityWindowValidator() *LenientElasticityWindowValidator {
	return &LenientElasticityWindowValidator{
		Rules: []LenientElasticityWindowRule{
			&LenientElasticityWindowRequiredCodeRule{Message: "lenient elasticity window needs an entry"},
			&LenientElasticityWindowCodeLengthRule{MaxLength: 64},
			&LenientElasticityWindowDiscountRateRangeRule{Min: 3.1, Max: 1808.5},
			&LenientElasticityWindowBasketSizeRangeRule{Min: 16, Max: 86400},
		},
	}
}

// LenientElasticityWindowStore keeps lenient elasticity windows by code.
type LenientElasticityWindowStore interface {
	Find(code string) (*LenientElasticityWindow, bool)
	Save(item *LenientElasticityWindow)
	Remove(code string) bool
	List() []*LenientElasticityWindow
}

// MemoryLenientElasticityWindowStore keeps records in memory, in the order they were first saved.
type MemoryLenientElasticityWindowStore struct {
	Items map[string]*LenientElasticityWindow
	Order []string
}

var _ LenientElasticityWindowStore = (*MemoryLenientElasticityWindowStore)(nil)

func (m *MemoryLenientElasticityWindowStore) Find(code string) (*LenientElasticityWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientElasticityWindowStore) Save(item *LenientElasticityWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientElasticityWindowStore) Remove(code string) bool {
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

func (m *MemoryLenientElasticityWindowStore) List() []*LenientElasticityWindow {
	out := []*LenientElasticityWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientElasticityWindowStore() LenientElasticityWindowStore {
	return &MemoryLenientElasticityWindowStore{Items: map[string]*LenientElasticityWindow{}, Order: []string{}}
}

// CachedLenientElasticityWindowStore serves reads from a short-lived cache in front of another store.
type CachedLenientElasticityWindowStore struct {
	Inner  LenientElasticityWindowStore
	Cache  *cache.TTLCache[*LenientElasticityWindow]
	Hits   int
	Misses int
}

var _ LenientElasticityWindowStore = (*CachedLenientElasticityWindowStore)(nil)

func (c *CachedLenientElasticityWindowStore) Find(code string) (*LenientElasticityWindow, bool) {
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

func (c *CachedLenientElasticityWindowStore) Save(item *LenientElasticityWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientElasticityWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientElasticityWindowStore) List() []*LenientElasticityWindow {
	return c.Inner.List()
}

func NewCachedLenientElasticityWindowStore(inner LenientElasticityWindowStore, ttl int, clockValue clock.Clock) LenientElasticityWindowStore {
	return &CachedLenientElasticityWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientElasticityWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientElasticityWindowQuery selects lenient elasticity windows. Empty fields match all.
type LenientElasticityWindowQuery struct {
	Segment         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *LenientElasticityWindowQuery) Matches(item *LenientElasticityWindow) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientElasticityWindowQuery) Apply(items []*LenientElasticityWindow) []*LenientElasticityWindow {
	matched := collections.Filter(items, func(candidate *LenientElasticityWindow) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientElasticityWindows(store LenientElasticityWindowStore, query *LenientElasticityWindowQuery) []*LenientElasticityWindow {
	return query.Apply(store.List())
}

// LenientElasticityWindowReport totals of lenient elasticity windows by segment.
type LenientElasticityWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientElasticityWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientElasticityWindowReport) Render() string {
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

func BuildLenientElasticityWindowReport(title string, items []*LenientElasticityWindow, clockValue clock.Clock) *LenientElasticityWindowReport {
	groups := collections.GroupBy(items, func(entry *LenientElasticityWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientElasticityWindow) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientElasticityWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientElasticityWindowManager moves lenient elasticity windows through their life cycle and keeps a
// journal of what it did.
type LenientElasticityWindowManager struct {
	Store     LenientElasticityWindowStore
	Validator *LenientElasticityWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientElasticityWindowManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientElasticityWindowManager) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient elasticity window %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientElasticityWindowStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LenientElasticityWindowManager) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient elasticity window %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientElasticityWindowStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LenientElasticityWindowManager) Audit(cutoff int) int {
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

func NewLenientElasticityWindowManager(store LenientElasticityWindowStore, clockValue clock.Clock) *LenientElasticityWindowManager {
	return &LenientElasticityWindowManager{
		Store:     store,
		Validator: DefaultLenientElasticityWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientElasticityWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func MergeLenientElasticityWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
