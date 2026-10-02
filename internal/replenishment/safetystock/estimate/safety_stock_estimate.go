// Package estimate holds the safety stock estimate records of replenishment's safety stock work, and the
// rules, stores, and calculations around them.
package estimate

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

// SafetyStockEstimateStatus where a safety stock estimate is in its life cycle.
type SafetyStockEstimateStatus string

const (
	SafetyStockEstimateStatusDraft     SafetyStockEstimateStatus = "draft"
	SafetyStockEstimateStatusPending   SafetyStockEstimateStatus = "pending"
	SafetyStockEstimateStatusActive    SafetyStockEstimateStatus = "active"
	SafetyStockEstimateStatusSuspended SafetyStockEstimateStatus = "suspended"
	SafetyStockEstimateStatusClosed    SafetyStockEstimateStatus = "closed"
)

// SafetyStockEstimate is the record of a safety stock estimate and its current status.
type SafetyStockEstimate struct {
	Code      string
	Title     string
	Segment   string
	ExpiresAt int
	Amount    float64
	Capacity  int
	TaxCode   string
	EndsAt    int
	Region    string
	Status    SafetyStockEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockEstimate) IsTerminal() bool {
	switch s.Status {
	case SafetyStockEstimateStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockEstimate) CanMoveTo(next SafetyStockEstimateStatus) bool {
	switch s.Status {
	case SafetyStockEstimateStatusDraft:
		return next == SafetyStockEstimateStatusPending
	case SafetyStockEstimateStatusPending:
		switch next {
		case SafetyStockEstimateStatusActive:
			return true
		}
		return false
	case SafetyStockEstimateStatusActive:
		return next == SafetyStockEstimateStatusClosed
	case SafetyStockEstimateStatusSuspended:
		return next == SafetyStockEstimateStatusClosed
	}
	return false
}

func (s *SafetyStockEstimate) MoveTo(next SafetyStockEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockEstimate) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SafetyStockEstimate) ProjectedVolume() float64 {
	return math.Round((float64(s.Capacity)-s.Amount)*100) / 100
}

func (s *SafetyStockEstimate) Copy() *SafetyStockEstimate {
	return &SafetyStockEstimate{
		Code:      s.Code,
		Title:     s.Title,
		Segment:   s.Segment,
		ExpiresAt: s.ExpiresAt,
		Amount:    s.Amount,
		Capacity:  s.Capacity,
		TaxCode:   s.TaxCode,
		EndsAt:    s.EndsAt,
		Region:    s.Region,
		Status:    s.Status,
	}
}

func (s *SafetyStockEstimate) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSafetyStockEstimate starts a safety stock estimate in status draft.
func NewSafetyStockEstimate(code string, title string) *SafetyStockEstimate {
	return &SafetyStockEstimate{
		Code:      code,
		Title:     title,
		Segment:   "",
		ExpiresAt: 0,
		Amount:    0.0,
		Capacity:  0,
		TaxCode:   "",
		EndsAt:    0,
		Region:    "",
		Status:    SafetyStockEstimateStatusDraft,
	}
}

// SafetyStockEstimateRule is a rule a safety stock estimate must pass. Check returns its problems, or none.
type SafetyStockEstimateRule interface {
	Check(item *SafetyStockEstimate) []string
}

type SafetyStockEstimateRequiredSegmentRule struct {
	Message string
}

var _ SafetyStockEstimateRule = (*SafetyStockEstimateRequiredSegmentRule)(nil)

func (s *SafetyStockEstimateRequiredSegmentRule) Check(item *SafetyStockEstimate) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ SafetyStockEstimateRule = (*SafetyStockEstimateAllowedCodeRule)(nil)

func (s *SafetyStockEstimateAllowedCodeRule) Check(item *SafetyStockEstimate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type SafetyStockEstimateRequiredTaxCodeRule struct {
	Message string
}

var _ SafetyStockEstimateRule = (*SafetyStockEstimateRequiredTaxCodeRule)(nil)

func (s *SafetyStockEstimateRequiredTaxCodeRule) Check(item *SafetyStockEstimate) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockEstimateAmountRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockEstimateRule = (*SafetyStockEstimateAmountRangeRule)(nil)

func (s *SafetyStockEstimateAmountRangeRule) Check(item *SafetyStockEstimate) []string {
	value := item.Amount
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockEstimateExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockEstimateRule = (*SafetyStockEstimateExpiresAtRangeRule)(nil)

func (s *SafetyStockEstimateExpiresAtRangeRule) Check(item *SafetyStockEstimate) []string {
	value := item.ExpiresAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SafetyStockEstimateValidator runs every rule of a safety stock estimate.
type SafetyStockEstimateValidator struct {
	Rules []SafetyStockEstimateRule
}

func (s *SafetyStockEstimateValidator) Validate(item *SafetyStockEstimate) []string {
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

func (s *SafetyStockEstimateValidator) RequireValid(item *SafetyStockEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockEstimateValidator) ValidateAll(items []*SafetyStockEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockEstimateValidator() *SafetyStockEstimateValidator {
	return &SafetyStockEstimateValidator{
		Rules: []SafetyStockEstimateRule{
			&SafetyStockEstimateRequiredSegmentRule{Message: "safety stock estimate needs this field"},
			&SafetyStockEstimateAllowedCodeRule{Allowed: []string{"fallback", "regional", "global"}},
			&SafetyStockEstimateRequiredTaxCodeRule{Message: "safety stock estimate needs this field"},
			&SafetyStockEstimateAmountRangeRule{Min: 7.4, Max: 1517.5},
			&SafetyStockEstimateExpiresAtRangeRule{Min: 120, Max: 3600},
		},
	}
}

// SafetyStockEstimateStore keeps safety stock estimates by code.
type SafetyStockEstimateStore interface {
	Find(code string) (*SafetyStockEstimate, bool)
	Save(item *SafetyStockEstimate)
	Remove(code string) bool
	List() []*SafetyStockEstimate
}

// MemorySafetyStockEstimateStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockEstimateStore struct {
	Items map[string]*SafetyStockEstimate
	Order []string
}

var _ SafetyStockEstimateStore = (*MemorySafetyStockEstimateStore)(nil)

func (m *MemorySafetyStockEstimateStore) Find(code string) (*SafetyStockEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockEstimateStore) Save(item *SafetyStockEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockEstimateStore) Remove(code string) bool {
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

func (m *MemorySafetyStockEstimateStore) List() []*SafetyStockEstimate {
	out := []*SafetyStockEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockEstimateStore() SafetyStockEstimateStore {
	return &MemorySafetyStockEstimateStore{Items: map[string]*SafetyStockEstimate{}, Order: []string{}}
}

// CachedSafetyStockEstimateStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockEstimateStore struct {
	Inner  SafetyStockEstimateStore
	Cache  *cache.TTLCache[*SafetyStockEstimate]
	Hits   int
	Misses int
}

var _ SafetyStockEstimateStore = (*CachedSafetyStockEstimateStore)(nil)

func (c *CachedSafetyStockEstimateStore) Find(code string) (*SafetyStockEstimate, bool) {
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

func (c *CachedSafetyStockEstimateStore) Save(item *SafetyStockEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockEstimateStore) List() []*SafetyStockEstimate {
	return c.Inner.List()
}

func NewCachedSafetyStockEstimateStore(inner SafetyStockEstimateStore, ttl int, clockValue clock.Clock) SafetyStockEstimateStore {
	return &CachedSafetyStockEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockEstimateQuery selects safety stock estimates. Empty fields match all.
type SafetyStockEstimateQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *SafetyStockEstimateQuery) Matches(item *SafetyStockEstimate) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockEstimateQuery) Apply(items []*SafetyStockEstimate) []*SafetyStockEstimate {
	matched := collections.Filter(items, func(candidate *SafetyStockEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockEstimates(store SafetyStockEstimateStore, query *SafetyStockEstimateQuery) []*SafetyStockEstimate {
	return query.Apply(store.List())
}

// SafetyStockEstimateReport totals of safety stock estimates by segment.
type SafetyStockEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockEstimateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildSafetyStockEstimateReport(title string, items []*SafetyStockEstimate, clockValue clock.Clock) *SafetyStockEstimateReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockEstimate) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockEstimateCoordinator moves safety stock estimates through their life cycle and keeps a journal of
// what it did.
type SafetyStockEstimateCoordinator struct {
	Store     SafetyStockEstimateStore
	Validator *SafetyStockEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockEstimateCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockEstimateCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock estimate %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockEstimateStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SafetyStockEstimateCoordinator) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock estimate %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockEstimateStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SafetyStockEstimateCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewSafetyStockEstimateCoordinator(store SafetyStockEstimateStore, clockValue clock.Clock) *SafetyStockEstimateCoordinator {
	return &SafetyStockEstimateCoordinator{
		Store:     store,
		Validator: DefaultSafetyStockEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeSafetyStockEstimateCode puts a safety stock estimate code in its canonical SSE- form.
func NormalizeSafetyStockEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSE-") {
		return clean
	}
	return fmt.Sprintf("SSE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SafetyStockEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeSafetyStockEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySafetyStockEstimate names the band a safety stock estimate score falls in.
func ClassifySafetyStockEstimate(score float64) string {
	if score < 7.9 {
		return "high"
	}
	if score < 9.4 {
		return "medium"
	}
	if score < 80.9 {
		return "critical"
	}
	if score < 89.1 {
		return "elevated"
	}
	return "watch"
}
