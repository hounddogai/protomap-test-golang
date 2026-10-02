package digest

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

// LenientBasketPlanStatus where a lenient basket plan is in its life cycle.
type LenientBasketPlanStatus string

const (
	LenientBasketPlanStatusProposed  LenientBasketPlanStatus = "proposed"
	LenientBasketPlanStatusApproved  LenientBasketPlanStatus = "approved"
	LenientBasketPlanStatusRejected  LenientBasketPlanStatus = "rejected"
	LenientBasketPlanStatusWithdrawn LenientBasketPlanStatus = "withdrawn"
)

// LenientBasketPlan is one lenient basket plan, with what the planners need to act on it.
type LenientBasketPlan struct {
	Code       string
	Name       string
	WindowDays int
	Category   string
	Ceiling    float64
	Status     LenientBasketPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientBasketPlan) IsTerminal() bool {
	switch l.Status {
	case LenientBasketPlanStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientBasketPlan) CanMoveTo(next LenientBasketPlanStatus) bool {
	switch l.Status {
	case LenientBasketPlanStatusProposed:
		switch next {
		case LenientBasketPlanStatusWithdrawn:
			return true
		}
		return false
	case LenientBasketPlanStatusApproved:
		switch next {
		case LenientBasketPlanStatusWithdrawn:
			return true
		}
		return false
	case LenientBasketPlanStatusRejected:
		switch next {
		case LenientBasketPlanStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LenientBasketPlan) MoveTo(next LenientBasketPlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient basket plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientBasketPlan) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientBasketPlan) ProjectedValue() float64 {
	return math.Round(float64(l.WindowDays)*l.Ceiling*100) / 100
}

func (l *LenientBasketPlan) Copy() *LenientBasketPlan {
	return &LenientBasketPlan{
		Code:       l.Code,
		Name:       l.Name,
		WindowDays: l.WindowDays,
		Category:   l.Category,
		Ceiling:    l.Ceiling,
		Status:     l.Status,
	}
}

func (l *LenientBasketPlan) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLenientBasketPlan starts a lenient basket plan in status proposed.
func NewLenientBasketPlan(code string, name string) *LenientBasketPlan {
	return &LenientBasketPlan{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Category:   "",
		Ceiling:    0.0,
		Status:     LenientBasketPlanStatusProposed,
	}
}

// LenientBasketPlanRule is a rule a lenient basket plan must pass. Check returns its problems, or none.
type LenientBasketPlanRule interface {
	Check(item *LenientBasketPlan) []string
}

type LenientBasketPlanRequiredCategoryRule struct {
	Message string
}

var _ LenientBasketPlanRule = (*LenientBasketPlanRequiredCategoryRule)(nil)

func (l *LenientBasketPlanRequiredCategoryRule) Check(item *LenientBasketPlan) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientBasketPlanWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ LenientBasketPlanRule = (*LenientBasketPlanWindowDaysRangeRule)(nil)

func (l *LenientBasketPlanWindowDaysRangeRule) Check(item *LenientBasketPlan) []string {
	value := item.WindowDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientBasketPlanNameLengthRule struct {
	MaxLength int
}

var _ LenientBasketPlanRule = (*LenientBasketPlanNameLengthRule)(nil)

func (l *LenientBasketPlanNameLengthRule) Check(item *LenientBasketPlan) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientBasketPlanAllowedCodeRule struct {
	Allowed []string
}

var _ LenientBasketPlanRule = (*LenientBasketPlanAllowedCodeRule)(nil)

func (l *LenientBasketPlanAllowedCodeRule) Check(item *LenientBasketPlan) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// LenientBasketPlanValidator runs every rule of a lenient basket plan.
type LenientBasketPlanValidator struct {
	Rules []LenientBasketPlanRule
}

func (l *LenientBasketPlanValidator) Validate(item *LenientBasketPlan) []string {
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

func (l *LenientBasketPlanValidator) RequireValid(item *LenientBasketPlan) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientBasketPlanValidator) ValidateAll(items []*LenientBasketPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientBasketPlanValidator() *LenientBasketPlanValidator {
	return &LenientBasketPlanValidator{
		Rules: []LenientBasketPlanRule{
			&LenientBasketPlanRequiredCategoryRule{Message: "lenient basket plan needs a value"},
			&LenientBasketPlanWindowDaysRangeRule{Min: 32, Max: 32},
			&LenientBasketPlanNameLengthRule{MaxLength: 1000},
			&LenientBasketPlanAllowedCodeRule{Allowed: []string{"tiered"}},
		},
	}
}

// LenientBasketPlanStore keeps lenient basket plans by code.
type LenientBasketPlanStore interface {
	Find(code string) (*LenientBasketPlan, bool)
	Save(item *LenientBasketPlan)
	Remove(code string) bool
	List() []*LenientBasketPlan
}

// MemoryLenientBasketPlanStore keeps records in memory, in the order they were first saved.
type MemoryLenientBasketPlanStore struct {
	Items map[string]*LenientBasketPlan
	Order []string
}

var _ LenientBasketPlanStore = (*MemoryLenientBasketPlanStore)(nil)

func (m *MemoryLenientBasketPlanStore) Find(code string) (*LenientBasketPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientBasketPlanStore) Save(item *LenientBasketPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientBasketPlanStore) Remove(code string) bool {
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

func (m *MemoryLenientBasketPlanStore) List() []*LenientBasketPlan {
	out := []*LenientBasketPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientBasketPlanStore() LenientBasketPlanStore {
	return &MemoryLenientBasketPlanStore{Items: map[string]*LenientBasketPlan{}, Order: []string{}}
}

// CachedLenientBasketPlanStore serves reads from a short-lived cache in front of another store.
type CachedLenientBasketPlanStore struct {
	Inner  LenientBasketPlanStore
	Cache  *cache.TTLCache[*LenientBasketPlan]
	Hits   int
	Misses int
}

var _ LenientBasketPlanStore = (*CachedLenientBasketPlanStore)(nil)

func (c *CachedLenientBasketPlanStore) Find(code string) (*LenientBasketPlan, bool) {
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

func (c *CachedLenientBasketPlanStore) Save(item *LenientBasketPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientBasketPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientBasketPlanStore) List() []*LenientBasketPlan {
	return c.Inner.List()
}

func NewCachedLenientBasketPlanStore(inner LenientBasketPlanStore, ttl int, clockValue clock.Clock) LenientBasketPlanStore {
	return &CachedLenientBasketPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientBasketPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientBasketPlanQuery selects lenient basket plans. Empty fields match all.
type LenientBasketPlanQuery struct {
	Category      string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (l *LenientBasketPlanQuery) Matches(item *LenientBasketPlan) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.WindowDays < l.MinWindowDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientBasketPlanQuery) Apply(items []*LenientBasketPlan) []*LenientBasketPlan {
	matched := collections.Filter(items, func(candidate *LenientBasketPlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientBasketPlans(store LenientBasketPlanStore, query *LenientBasketPlanQuery) []*LenientBasketPlan {
	return query.Apply(store.List())
}

// LenientBasketPlanReport totals of lenient basket plans by category.
type LenientBasketPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientBasketPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientBasketPlanReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"category", "count", "total", "share"})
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

func BuildLenientBasketPlanReport(title string, items []*LenientBasketPlan, clockValue clock.Clock) *LenientBasketPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &LenientBasketPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientBasketPlanManager moves lenient basket plans through their life cycle and keeps a journal of what it
// did.
type LenientBasketPlanManager struct {
	Store     LenientBasketPlanStore
	Validator *LenientBasketPlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientBasketPlanManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientBasketPlanManager) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient basket plan %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientBasketPlanStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientBasketPlanManager) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient basket plan %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientBasketPlanStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientBasketPlanManager) Sweep(cutoff int) int {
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

func NewLenientBasketPlanManager(store LenientBasketPlanStore, clockValue clock.Clock) *LenientBasketPlanManager {
	return &LenientBasketPlanManager{
		Store:     store,
		Validator: DefaultLenientBasketPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientBasketPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func LenientBasketPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
