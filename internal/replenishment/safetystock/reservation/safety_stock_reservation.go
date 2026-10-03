// Package reservation holds the safety stock reservation records of replenishment's safety stock work, and
// the rules, stores, and calculations around them.
package reservation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockReservationStatus where a safety stock reservation is in its life cycle.
type SafetyStockReservationStatus string

const (
	SafetyStockReservationStatusNew     SafetyStockReservationStatus = "new"
	SafetyStockReservationStatusQueued  SafetyStockReservationStatus = "queued"
	SafetyStockReservationStatusRunning SafetyStockReservationStatus = "running"
	SafetyStockReservationStatusDone    SafetyStockReservationStatus = "done"
	SafetyStockReservationStatusFailed  SafetyStockReservationStatus = "failed"
)

// SafetyStockReservation is one safety stock reservation, with what the planners need to act on it.
type SafetyStockReservation struct {
	Code      string
	Title     string
	EndsAt    int
	PromoCode string
	Discount  float64
	Status    SafetyStockReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockReservation) IsTerminal() bool {
	switch s.Status {
	case SafetyStockReservationStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockReservation) CanMoveTo(next SafetyStockReservationStatus) bool {
	switch s.Status {
	case SafetyStockReservationStatusNew:
		switch next {
		case SafetyStockReservationStatusDone, SafetyStockReservationStatusFailed:
			return true
		}
		return false
	case SafetyStockReservationStatusQueued:
		return next == SafetyStockReservationStatusRunning || next == SafetyStockReservationStatusFailed
	case SafetyStockReservationStatusRunning:
		return next == SafetyStockReservationStatusDone
	case SafetyStockReservationStatusDone:
		switch next {
		case SafetyStockReservationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockReservation) MoveTo(next SafetyStockReservationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock reservation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockReservation) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SafetyStockReservation) WeightedLoad() float64 {
	return math.Round((s.Discount-float64(s.EndsAt))*100) / 100
}

func (s *SafetyStockReservation) Copy() *SafetyStockReservation {
	return &SafetyStockReservation{
		Code:      s.Code,
		Title:     s.Title,
		EndsAt:    s.EndsAt,
		PromoCode: s.PromoCode,
		Discount:  s.Discount,
		Status:    s.Status,
	}
}

func (s *SafetyStockReservation) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockReservation starts a safety stock reservation in status new.
func NewSafetyStockReservation(code string, title string) *SafetyStockReservation {
	return &SafetyStockReservation{
		Code:      code,
		Title:     title,
		EndsAt:    0,
		PromoCode: "",
		Discount:  0.0,
		Status:    SafetyStockReservationStatusNew,
	}
}

// SafetyStockReservationRule is a rule a safety stock reservation must pass. Check returns its problems, or
// none.
type SafetyStockReservationRule interface {
	Check(item *SafetyStockReservation) []string
}

type SafetyStockReservationAllowedTitleRule struct {
	Allowed []string
}

var _ SafetyStockReservationRule = (*SafetyStockReservationAllowedTitleRule)(nil)

func (s *SafetyStockReservationAllowedTitleRule) Check(item *SafetyStockReservation) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

type SafetyStockReservationCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockReservationRule = (*SafetyStockReservationCodePrefixRule)(nil)

func (s *SafetyStockReservationCodePrefixRule) Check(item *SafetyStockReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockReservationRequiredPromoCodeRule struct {
	Message string
}

var _ SafetyStockReservationRule = (*SafetyStockReservationRequiredPromoCodeRule)(nil)

func (s *SafetyStockReservationRequiredPromoCodeRule) Check(item *SafetyStockReservation) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockReservationRequiredCodeRule struct {
	Message string
}

var _ SafetyStockReservationRule = (*SafetyStockReservationRequiredCodeRule)(nil)

func (s *SafetyStockReservationRequiredCodeRule) Check(item *SafetyStockReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockReservationValidator runs every rule of a safety stock reservation.
type SafetyStockReservationValidator struct {
	Rules []SafetyStockReservationRule
}

func (s *SafetyStockReservationValidator) Validate(item *SafetyStockReservation) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SafetyStockReservationValidator) RequireValid(item *SafetyStockReservation) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockReservationValidator) ValidateAll(items []*SafetyStockReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockReservationValidator() *SafetyStockReservationValidator {
	return &SafetyStockReservationValidator{
		Rules: []SafetyStockReservationRule{
			&SafetyStockReservationAllowedTitleRule{Allowed: []string{"pending", "capped"}},
			&SafetyStockReservationCodePrefixRule{Prefix: "X"},
			&SafetyStockReservationRequiredPromoCodeRule{Message: "safety stock reservation needs this field"},
			&SafetyStockReservationRequiredCodeRule{Message: "safety stock reservation needs a value"},
		},
	}
}

// SafetyStockReservationStore keeps safety stock reservations by code.
type SafetyStockReservationStore interface {
	Find(code string) (*SafetyStockReservation, bool)
	Save(item *SafetyStockReservation)
	Remove(code string) bool
	List() []*SafetyStockReservation
}

// MemorySafetyStockReservationStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockReservationStore struct {
	Items map[string]*SafetyStockReservation
	Order []string
}

var _ SafetyStockReservationStore = (*MemorySafetyStockReservationStore)(nil)

func (m *MemorySafetyStockReservationStore) Find(code string) (*SafetyStockReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockReservationStore) Save(item *SafetyStockReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockReservationStore) Remove(code string) bool {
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

func (m *MemorySafetyStockReservationStore) List() []*SafetyStockReservation {
	out := []*SafetyStockReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockReservationStore() SafetyStockReservationStore {
	return &MemorySafetyStockReservationStore{Items: map[string]*SafetyStockReservation{}, Order: []string{}}
}

// CachedSafetyStockReservationStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockReservationStore struct {
	Inner  SafetyStockReservationStore
	Cache  *cache.TTLCache[*SafetyStockReservation]
	Hits   int
	Misses int
}

var _ SafetyStockReservationStore = (*CachedSafetyStockReservationStore)(nil)

func (c *CachedSafetyStockReservationStore) Find(code string) (*SafetyStockReservation, bool) {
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

func (c *CachedSafetyStockReservationStore) Save(item *SafetyStockReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockReservationStore) List() []*SafetyStockReservation {
	return c.Inner.List()
}

func NewCachedSafetyStockReservationStore(inner SafetyStockReservationStore, ttl int, clockValue clock.Clock) SafetyStockReservationStore {
	return &CachedSafetyStockReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockReservationQuery selects safety stock reservations. Empty fields match all.
type SafetyStockReservationQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *SafetyStockReservationQuery) Matches(item *SafetyStockReservation) bool {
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

func (s *SafetyStockReservationQuery) Apply(items []*SafetyStockReservation) []*SafetyStockReservation {
	matched := collections.Filter(items, func(candidate *SafetyStockReservation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockReservations(store SafetyStockReservationStore, query *SafetyStockReservationQuery) []*SafetyStockReservation {
	return query.Apply(store.List())
}

// SafetyStockReservationReport totals of safety stock reservations by title.
type SafetyStockReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockReservationReport) Render() string {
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

func BuildSafetyStockReservationReport(title string, items []*SafetyStockReservation, clockValue clock.Clock) *SafetyStockReservationReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockReservation) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockReservationCoordinator moves safety stock reservations through their life cycle and keeps a
// journal of what it did.
type SafetyStockReservationCoordinator struct {
	Store     SafetyStockReservationStore
	Validator *SafetyStockReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockReservationCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockReservationCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock reservation %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockReservationStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SafetyStockReservationCoordinator) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock reservation %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockReservationStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SafetyStockReservationCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewSafetyStockReservationCoordinator(store SafetyStockReservationStore, clockValue clock.Clock) *SafetyStockReservationCoordinator {
	return &SafetyStockReservationCoordinator{
		Store:     store,
		Validator: DefaultSafetyStockReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifySafetyStockReservation names the band a safety stock reservation score falls in.
func ClassifySafetyStockReservation(score float64) string {
	if score < 46.6 {
		return "low"
	}
	if score < 54.3 {
		return "ok"
	}
	return "high"
}

// SafetyStockReservationBudgetFit counts how many amounts fit in a budget of 2391.0, in order.
func SafetyStockReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2391.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SafetyStockReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
