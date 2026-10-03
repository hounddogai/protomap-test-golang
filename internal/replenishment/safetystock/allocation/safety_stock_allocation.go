// Package allocation holds the safety stock allocation records of replenishment's safety stock work, and the
// rules, stores, and calculations around them.
package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockAllocationStatus where a safety stock allocation is in its life cycle.
type SafetyStockAllocationStatus string

const (
	SafetyStockAllocationStatusNew     SafetyStockAllocationStatus = "new"
	SafetyStockAllocationStatusQueued  SafetyStockAllocationStatus = "queued"
	SafetyStockAllocationStatusRunning SafetyStockAllocationStatus = "running"
	SafetyStockAllocationStatusDone    SafetyStockAllocationStatus = "done"
	SafetyStockAllocationStatusFailed  SafetyStockAllocationStatus = "failed"
)

// SafetyStockAllocation is one safety stock allocation, with what the planners need to act on it.
type SafetyStockAllocation struct {
	Code      string
	Title     string
	ExpiresAt int
	Visible   bool
	Currency  string
	GraceDays int
	SKU       string
	Status    SafetyStockAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockAllocation) IsTerminal() bool {
	switch s.Status {
	case SafetyStockAllocationStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockAllocation) CanMoveTo(next SafetyStockAllocationStatus) bool {
	switch s.Status {
	case SafetyStockAllocationStatusNew:
		switch next {
		case SafetyStockAllocationStatusFailed:
			return true
		}
		return false
	case SafetyStockAllocationStatusQueued:
		switch next {
		case SafetyStockAllocationStatusRunning, SafetyStockAllocationStatusFailed:
			return true
		}
		return false
	case SafetyStockAllocationStatusRunning:
		return next == SafetyStockAllocationStatusDone || next == SafetyStockAllocationStatusFailed
	case SafetyStockAllocationStatusDone:
		switch next {
		case SafetyStockAllocationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockAllocation) MoveTo(next SafetyStockAllocationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock allocation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockAllocation) Label() string {
	return fmt.Sprintf("%v %v", "safety stock allocation", s.Code)
}

func (s *SafetyStockAllocation) EffectiveTotal() float64 {
	return math.Round((float64(s.GraceDays)-float64(s.ExpiresAt))*100) / 100
}

func (s *SafetyStockAllocation) Copy() *SafetyStockAllocation {
	return &SafetyStockAllocation{
		Code:      s.Code,
		Title:     s.Title,
		ExpiresAt: s.ExpiresAt,
		Visible:   s.Visible,
		Currency:  s.Currency,
		GraceDays: s.GraceDays,
		SKU:       s.SKU,
		Status:    s.Status,
	}
}

func (s *SafetyStockAllocation) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockAllocation starts a safety stock allocation in status new.
func NewSafetyStockAllocation(code string, title string) *SafetyStockAllocation {
	return &SafetyStockAllocation{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Visible:   false,
		Currency:  "",
		GraceDays: 0,
		SKU:       "",
		Status:    SafetyStockAllocationStatusNew,
	}
}

// SafetyStockAllocationRule is a rule a safety stock allocation must pass. Check returns its problems, or
// none.
type SafetyStockAllocationRule interface {
	Check(item *SafetyStockAllocation) []string
}

type SafetyStockAllocationRequiredTitleRule struct {
	Message string
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationRequiredTitleRule)(nil)

func (s *SafetyStockAllocationRequiredTitleRule) Check(item *SafetyStockAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockAllocationRequiredCurrencyRule struct {
	Message string
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationRequiredCurrencyRule)(nil)

func (s *SafetyStockAllocationRequiredCurrencyRule) Check(item *SafetyStockAllocation) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockAllocationExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationExpiresAtRangeRule)(nil)

func (s *SafetyStockAllocationExpiresAtRangeRule) Check(item *SafetyStockAllocation) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockAllocationSKULengthRule struct {
	MaxLength int
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationSKULengthRule)(nil)

func (s *SafetyStockAllocationSKULengthRule) Check(item *SafetyStockAllocation) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockAllocationRequiredSKURule struct {
	Message string
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationRequiredSKURule)(nil)

func (s *SafetyStockAllocationRequiredSKURule) Check(item *SafetyStockAllocation) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockAllocationCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockAllocationRule = (*SafetyStockAllocationCodePrefixRule)(nil)

func (s *SafetyStockAllocationCodePrefixRule) Check(item *SafetyStockAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// SafetyStockAllocationValidator runs every rule of a safety stock allocation.
type SafetyStockAllocationValidator struct {
	Rules []SafetyStockAllocationRule
}

func (s *SafetyStockAllocationValidator) Validate(item *SafetyStockAllocation) []string {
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

func (s *SafetyStockAllocationValidator) RequireValid(item *SafetyStockAllocation) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockAllocationValidator) ValidateAll(items []*SafetyStockAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockAllocationValidator() *SafetyStockAllocationValidator {
	return &SafetyStockAllocationValidator{
		Rules: []SafetyStockAllocationRule{
			&SafetyStockAllocationRequiredTitleRule{Message: "safety stock allocation needs a value"},
			&SafetyStockAllocationRequiredCurrencyRule{Message: "safety stock allocation needs a value"},
			&SafetyStockAllocationExpiresAtRangeRule{Min: 64, Max: 1000},
			&SafetyStockAllocationSKULengthRule{MaxLength: 64},
			&SafetyStockAllocationRequiredSKURule{Message: "safety stock allocation needs an entry"},
			&SafetyStockAllocationCodePrefixRule{Prefix: "REF"},
		},
	}
}

// SafetyStockAllocationStore keeps safety stock allocations by code.
type SafetyStockAllocationStore interface {
	Find(code string) (*SafetyStockAllocation, bool)
	Save(item *SafetyStockAllocation)
	Remove(code string) bool
	List() []*SafetyStockAllocation
}

// MemorySafetyStockAllocationStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockAllocationStore struct {
	Items map[string]*SafetyStockAllocation
	Order []string
}

var _ SafetyStockAllocationStore = (*MemorySafetyStockAllocationStore)(nil)

func (m *MemorySafetyStockAllocationStore) Find(code string) (*SafetyStockAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockAllocationStore) Save(item *SafetyStockAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockAllocationStore) Remove(code string) bool {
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

func (m *MemorySafetyStockAllocationStore) List() []*SafetyStockAllocation {
	out := []*SafetyStockAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockAllocationStore() SafetyStockAllocationStore {
	return &MemorySafetyStockAllocationStore{Items: map[string]*SafetyStockAllocation{}, Order: []string{}}
}

// CachedSafetyStockAllocationStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockAllocationStore struct {
	Inner  SafetyStockAllocationStore
	Cache  *cache.TTLCache[*SafetyStockAllocation]
	Hits   int
	Misses int
}

var _ SafetyStockAllocationStore = (*CachedSafetyStockAllocationStore)(nil)

func (c *CachedSafetyStockAllocationStore) Find(code string) (*SafetyStockAllocation, bool) {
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

func (c *CachedSafetyStockAllocationStore) Save(item *SafetyStockAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockAllocationStore) List() []*SafetyStockAllocation {
	return c.Inner.List()
}

func NewCachedSafetyStockAllocationStore(inner SafetyStockAllocationStore, ttl int, clockValue clock.Clock) SafetyStockAllocationStore {
	return &CachedSafetyStockAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockAllocationQuery selects safety stock allocations. Empty fields match all.
type SafetyStockAllocationQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (s *SafetyStockAllocationQuery) Matches(item *SafetyStockAllocation) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.GraceDays < s.MinGraceDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockAllocationQuery) Apply(items []*SafetyStockAllocation) []*SafetyStockAllocation {
	matched := collections.Filter(items, func(candidate *SafetyStockAllocation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockAllocations(store SafetyStockAllocationStore, query *SafetyStockAllocationQuery) []*SafetyStockAllocation {
	return query.Apply(store.List())
}

// SafetyStockAllocationModifier is one step of the safety stock allocation calculation.
type SafetyStockAllocationModifier interface {
	Describe() string
	Adjust(item *SafetyStockAllocation, value float64) float64
}

type RoundingSafetyStockAllocationAdjuster struct {
	Step float64
}

var _ SafetyStockAllocationModifier = (*RoundingSafetyStockAllocationAdjuster)(nil)

func (r *RoundingSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockAllocationAdjuster) Adjust(item *SafetyStockAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSafetyStockAllocationAdjuster struct {
	Percent float64
}

var _ SafetyStockAllocationModifier = (*PercentSafetyStockAllocationAdjuster)(nil)

func (p *PercentSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockAllocationAdjuster) Adjust(item *SafetyStockAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredSafetyStockAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockAllocationModifier = (*TieredSafetyStockAllocationAdjuster)(nil)

func (tssaa *TieredSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssaa.Bounds))
}

func (tssaa *TieredSafetyStockAllocationAdjuster) Adjust(item *SafetyStockAllocation, value float64) float64 {
	for index := range len(tssaa.Bounds) {
		if value <= tssaa.Bounds[index] && index < len(tssaa.Rates) {
			return value * tssaa.Rates[index]
		}
	}
	return value
}

type TitleSafetyStockAllocationAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockAllocationModifier = (*TitleSafetyStockAllocationAdjuster)(nil)

func (tssaa *TitleSafetyStockAllocationAdjuster) Describe() string {
	return "by title"
}

func (tssaa *TitleSafetyStockAllocationAdjuster) Adjust(item *SafetyStockAllocation, value float64) float64 {
	factor, ok := tssaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSafetyStockAllocationAdjuster struct {
	Minimum float64
}

var _ SafetyStockAllocationModifier = (*MinimumSafetyStockAllocationAdjuster)(nil)

func (m *MinimumSafetyStockAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockAllocationAdjuster) Adjust(item *SafetyStockAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SafetyStockAllocationEngine runs the safety stock allocation steps in order and keeps a trace of each.
type SafetyStockAllocationEngine struct {
	Steps   []SafetyStockAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockAllocationEngine) Compute(item *SafetyStockAllocation) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockAllocationEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockAllocationEngine) EvaluateAll(items []*SafetyStockAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSafetyStockAllocationEngine() *SafetyStockAllocationEngine {
	return &SafetyStockAllocationEngine{
		Steps: []SafetyStockAllocationModifier{
			&RoundingSafetyStockAllocationAdjuster{Step: 5.0},
			&PercentSafetyStockAllocationAdjuster{Percent: -11.4},
			&TieredSafetyStockAllocationAdjuster{
				Bounds: []float64{3059.0, 7227.0},
				Rates:  []float64{1.14, 1.05},
			},
			&TitleSafetyStockAllocationAdjuster{Factors: map[string]float64{"online": 1.21}},
			&MinimumSafetyStockAllocationAdjuster{Minimum: 14.4},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 10882.1,
	}
}

// SafetyStockAllocationView how screens and exports show a safety stock allocation.
type SafetyStockAllocationView struct {
	Code        string
	TitleText   string
	ExpiresAt   string
	Visible     string
	Currency    string
	GraceDays   string
	SKUText     string
	StatusLabel string
}

func ToSafetyStockAllocationView(item *SafetyStockAllocation) *SafetyStockAllocationView {
	return &SafetyStockAllocationView{
		Code:        item.Code,
		TitleText:   item.Title,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Currency:    item.Currency,
		GraceDays:   strconv.Itoa(item.GraceDays),
		SKUText:     item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockAllocationViews(items []*SafetyStockAllocation) []*SafetyStockAllocationView {
	views := []*SafetyStockAllocationView{}
	for _, item := range items {
		views = append(views, ToSafetyStockAllocationView(item))
	}
	return views
}

func SumSafetyStockAllocationView(view *SafetyStockAllocationView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedGraceDays), nil
}

// SafetyStockAllocationReport totals of safety stock allocations by title.
type SafetyStockAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockAllocationReport) Render() string {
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

func BuildSafetyStockAllocationReport(title string, items []*SafetyStockAllocation, clockValue clock.Clock) *SafetyStockAllocationReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockAllocation) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSafetyStockAllocation runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockAllocation() int {
	policy := retry.DefaultPolicy("safety-stock-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeSafetyStockAllocationCode puts a safety stock allocation code in its canonical SSA- form.
func NormalizeSafetyStockAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSA-") {
		return clean
	}
	return fmt.Sprintf("SSA-%v", strings.ReplaceAll(clean, " ", "-"))
}
