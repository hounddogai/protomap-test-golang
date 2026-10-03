package batch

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

// ShiftVarianceStatus where a shift variance is in its life cycle.
type ShiftVarianceStatus string

const (
	ShiftVarianceStatusDraft     ShiftVarianceStatus = "draft"
	ShiftVarianceStatusPending   ShiftVarianceStatus = "pending"
	ShiftVarianceStatusActive    ShiftVarianceStatus = "active"
	ShiftVarianceStatusSuspended ShiftVarianceStatus = "suspended"
	ShiftVarianceStatusClosed    ShiftVarianceStatus = "closed"
)

// ShiftVariance is a shift variance as the shift team keeps it.
type ShiftVariance struct {
	Code       string
	Title      string
	Notes      string
	Discount   float64
	FloorValue float64
	Pinned     bool
	ShelfCode  string
	Status     ShiftVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftVariance) IsTerminal() bool {
	switch s.Status {
	case ShiftVarianceStatusClosed:
		return true
	}
	return false
}

func (s *ShiftVariance) CanMoveTo(next ShiftVarianceStatus) bool {
	switch s.Status {
	case ShiftVarianceStatusDraft:
		return next == ShiftVarianceStatusPending || next == ShiftVarianceStatusClosed
	case ShiftVarianceStatusPending:
		return next == ShiftVarianceStatusActive || next == ShiftVarianceStatusClosed
	case ShiftVarianceStatusActive:
		switch next {
		case ShiftVarianceStatusSuspended, ShiftVarianceStatusClosed:
			return true
		}
		return false
	case ShiftVarianceStatusSuspended:
		switch next {
		case ShiftVarianceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftVariance) MoveTo(next ShiftVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftVariance) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ShiftVariance) NetVolume() float64 {
	return math.Round((s.FloorValue-s.Discount)*100) / 100
}

func (s *ShiftVariance) Copy() *ShiftVariance {
	return &ShiftVariance{
		Code:       s.Code,
		Title:      s.Title,
		Notes:      s.Notes,
		Discount:   s.Discount,
		FloorValue: s.FloorValue,
		Pinned:     s.Pinned,
		ShelfCode:  s.ShelfCode,
		Status:     s.Status,
	}
}

func (s *ShiftVariance) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShiftVariance starts a shift variance in status draft.
func NewShiftVariance(code string, title string) *ShiftVariance {
	return &ShiftVariance{
		Code:       code,
		Title:      title,
		Notes:      "",
		Discount:   0.0,
		FloorValue: 0.0,
		Pinned:     false,
		ShelfCode:  "",
		Status:     ShiftVarianceStatusDraft,
	}
}

// ShiftVarianceRule is a rule a shift variance must pass. Check returns its problems, or none.
type ShiftVarianceRule interface {
	Check(item *ShiftVariance) []string
}

type ShiftVarianceCodeLengthRule struct {
	MaxLength int
}

var _ ShiftVarianceRule = (*ShiftVarianceCodeLengthRule)(nil)

func (s *ShiftVarianceCodeLengthRule) Check(item *ShiftVariance) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftVarianceRequiredNotesRule struct {
	Message string
}

var _ ShiftVarianceRule = (*ShiftVarianceRequiredNotesRule)(nil)

func (s *ShiftVarianceRequiredNotesRule) Check(item *ShiftVariance) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftVarianceCodePrefixRule struct {
	Prefix string
}

var _ ShiftVarianceRule = (*ShiftVarianceCodePrefixRule)(nil)

func (s *ShiftVarianceCodePrefixRule) Check(item *ShiftVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftVarianceShelfCodeLengthRule struct {
	MaxLength int
}

var _ ShiftVarianceRule = (*ShiftVarianceShelfCodeLengthRule)(nil)

func (s *ShiftVarianceShelfCodeLengthRule) Check(item *ShiftVariance) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftVarianceValidator runs every rule of a shift variance.
type ShiftVarianceValidator struct {
	Rules []ShiftVarianceRule
}

func (s *ShiftVarianceValidator) Validate(item *ShiftVariance) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftVarianceValidator) RequireValid(item *ShiftVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftVarianceValidator) ValidateAll(items []*ShiftVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftVarianceValidator() *ShiftVarianceValidator {
	return &ShiftVarianceValidator{
		Rules: []ShiftVarianceRule{
			&ShiftVarianceCodeLengthRule{MaxLength: 64},
			&ShiftVarianceRequiredNotesRule{Message: "shift variance needs this field"},
			&ShiftVarianceCodePrefixRule{Prefix: "X"},
			&ShiftVarianceShelfCodeLengthRule{MaxLength: 64},
		},
	}
}

// ShiftVarianceStore keeps shift variances by code.
type ShiftVarianceStore interface {
	Find(code string) (*ShiftVariance, bool)
	Save(item *ShiftVariance)
	Remove(code string) bool
	List() []*ShiftVariance
}

// MemoryShiftVarianceStore keeps records in memory, in the order they were first saved.
type MemoryShiftVarianceStore struct {
	Items map[string]*ShiftVariance
	Order []string
}

var _ ShiftVarianceStore = (*MemoryShiftVarianceStore)(nil)

func (m *MemoryShiftVarianceStore) Find(code string) (*ShiftVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftVarianceStore) Save(item *ShiftVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftVarianceStore) Remove(code string) bool {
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

func (m *MemoryShiftVarianceStore) List() []*ShiftVariance {
	out := []*ShiftVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftVarianceStore() ShiftVarianceStore {
	return &MemoryShiftVarianceStore{Items: map[string]*ShiftVariance{}, Order: []string{}}
}

// CachedShiftVarianceStore serves reads from a short-lived cache in front of another store.
type CachedShiftVarianceStore struct {
	Inner  ShiftVarianceStore
	Cache  *cache.TTLCache[*ShiftVariance]
	Hits   int
	Misses int
}

var _ ShiftVarianceStore = (*CachedShiftVarianceStore)(nil)

func (c *CachedShiftVarianceStore) Find(code string) (*ShiftVariance, bool) {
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

func (c *CachedShiftVarianceStore) Save(item *ShiftVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftVarianceStore) List() []*ShiftVariance {
	return c.Inner.List()
}

func NewCachedShiftVarianceStore(inner ShiftVarianceStore, ttl int, clockValue clock.Clock) ShiftVarianceStore {
	return &CachedShiftVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftVarianceQuery selects shift variances. Empty fields match all.
type ShiftVarianceQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ShiftVarianceQuery) Matches(item *ShiftVariance) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftVarianceQuery) Apply(items []*ShiftVariance) []*ShiftVariance {
	matched := collections.Filter(items, func(candidate *ShiftVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftVariances(store ShiftVarianceStore, query *ShiftVarianceQuery) []*ShiftVariance {
	return query.Apply(store.List())
}

// ShiftVarianceReport totals of shift variances by title.
type ShiftVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftVarianceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShiftVarianceReport(title string, items []*ShiftVariance, clockValue clock.Clock) *ShiftVarianceReport {
	groups := collections.GroupBy(items, func(entry *ShiftVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShiftVariance) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ShiftVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftVarianceManager moves shift variances through their life cycle and keeps a journal of what it did.
type ShiftVarianceManager struct {
	Store     ShiftVarianceStore
	Validator *ShiftVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftVarianceManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftVarianceManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift variance %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftVarianceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShiftVarianceManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift variance %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftVarianceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShiftVarianceManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShiftVarianceManager(store ShiftVarianceStore, clockValue clock.Clock) *ShiftVarianceManager {
	return &ShiftVarianceManager{
		Store:     store,
		Validator: DefaultShiftVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeShiftVarianceCode puts a shift variance code in its canonical SV- form.
func NormalizeShiftVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SV-") {
		return clean
	}
	return fmt.Sprintf("SV-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ShiftVarianceBudgetFit counts how many amounts fit in a budget of 47082.0, in order.
func ShiftVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47082.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ShiftVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MergeShiftVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
