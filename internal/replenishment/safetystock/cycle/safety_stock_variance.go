package cycle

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

// SafetyStockVarianceStatus where a safety stock variance is in its life cycle.
type SafetyStockVarianceStatus string

const (
	SafetyStockVarianceStatusIdle     SafetyStockVarianceStatus = "idle"
	SafetyStockVarianceStatusWarming  SafetyStockVarianceStatus = "warming"
	SafetyStockVarianceStatusReady    SafetyStockVarianceStatus = "ready"
	SafetyStockVarianceStatusDraining SafetyStockVarianceStatus = "draining"
	SafetyStockVarianceStatusStopped  SafetyStockVarianceStatus = "stopped"
)

// SafetyStockVariance is a safety stock variance as the safety stock team keeps it.
type SafetyStockVariance struct {
	Code      string
	Title     string
	BatchSize int
	Attempts  int
	Notes     string
	EndsAt    int
	Ceiling   float64
	Status    SafetyStockVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockVariance) IsTerminal() bool {
	switch s.Status {
	case SafetyStockVarianceStatusStopped:
		return true
	}
	return false
}

func (s *SafetyStockVariance) CanMoveTo(next SafetyStockVarianceStatus) bool {
	switch s.Status {
	case SafetyStockVarianceStatusIdle:
		switch next {
		case SafetyStockVarianceStatusStopped:
			return true
		}
		return false
	case SafetyStockVarianceStatusWarming:
		switch next {
		case SafetyStockVarianceStatusReady, SafetyStockVarianceStatusDraining:
			return true
		}
		return false
	case SafetyStockVarianceStatusReady:
		return next == SafetyStockVarianceStatusDraining || next == SafetyStockVarianceStatusStopped
	case SafetyStockVarianceStatusDraining:
		return next == SafetyStockVarianceStatusStopped
	}
	return false
}

func (s *SafetyStockVariance) MoveTo(next SafetyStockVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockVariance) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *SafetyStockVariance) EffectiveVolume() float64 {
	return math.Round((s.Ceiling-float64(s.Attempts))*100) / 100
}

func (s *SafetyStockVariance) Copy() *SafetyStockVariance {
	return &SafetyStockVariance{
		Code:      s.Code,
		Title:     s.Title,
		BatchSize: s.BatchSize,
		Attempts:  s.Attempts,
		Notes:     s.Notes,
		EndsAt:    s.EndsAt,
		Ceiling:   s.Ceiling,
		Status:    s.Status,
	}
}

func (s *SafetyStockVariance) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockVariance starts a safety stock variance in status idle.
func NewSafetyStockVariance(code string, title string) *SafetyStockVariance {
	return &SafetyStockVariance{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Attempts:  0,
		Notes:     "",
		EndsAt:    0,
		Ceiling:   0.0,
		Status:    SafetyStockVarianceStatusIdle,
	}
}

// SafetyStockVarianceRule is a rule a safety stock variance must pass. Check returns its problems, or none.
type SafetyStockVarianceRule interface {
	Check(item *SafetyStockVariance) []string
}

type SafetyStockVarianceAllowedTitleRule struct {
	Allowed []string
}

var _ SafetyStockVarianceRule = (*SafetyStockVarianceAllowedTitleRule)(nil)

func (s *SafetyStockVarianceAllowedTitleRule) Check(item *SafetyStockVariance) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is below minimum", item.Title)}
	}
	return []string{}
}

type SafetyStockVarianceCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockVarianceRule = (*SafetyStockVarianceCodeLengthRule)(nil)

func (s *SafetyStockVarianceCodeLengthRule) Check(item *SafetyStockVariance) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockVarianceTitleLengthRule struct {
	MaxLength int
}

var _ SafetyStockVarianceRule = (*SafetyStockVarianceTitleLengthRule)(nil)

func (s *SafetyStockVarianceTitleLengthRule) Check(item *SafetyStockVariance) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockVarianceBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockVarianceRule = (*SafetyStockVarianceBatchSizeRangeRule)(nil)

func (s *SafetyStockVarianceBatchSizeRangeRule) Check(item *SafetyStockVariance) []string {
	value := item.BatchSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockVarianceRequiredTitleRule struct {
	Message string
}

var _ SafetyStockVarianceRule = (*SafetyStockVarianceRequiredTitleRule)(nil)

func (s *SafetyStockVarianceRequiredTitleRule) Check(item *SafetyStockVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockVarianceValidator runs every rule of a safety stock variance.
type SafetyStockVarianceValidator struct {
	Rules []SafetyStockVarianceRule
}

func (s *SafetyStockVarianceValidator) Validate(item *SafetyStockVariance) []string {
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

func (s *SafetyStockVarianceValidator) RequireValid(item *SafetyStockVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockVarianceValidator) ValidateAll(items []*SafetyStockVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockVarianceValidator() *SafetyStockVarianceValidator {
	return &SafetyStockVarianceValidator{
		Rules: []SafetyStockVarianceRule{
			&SafetyStockVarianceAllowedTitleRule{Allowed: []string{}},
			&SafetyStockVarianceCodeLengthRule{MaxLength: 86400},
			&SafetyStockVarianceTitleLengthRule{MaxLength: 86400},
			&SafetyStockVarianceBatchSizeRangeRule{Min: 32, Max: 255},
			&SafetyStockVarianceRequiredTitleRule{Message: "safety stock variance needs an entry"},
		},
	}
}

// SafetyStockVarianceStore keeps safety stock variances by code.
type SafetyStockVarianceStore interface {
	Find(code string) (*SafetyStockVariance, bool)
	Save(item *SafetyStockVariance)
	Remove(code string) bool
	List() []*SafetyStockVariance
}

// MemorySafetyStockVarianceStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockVarianceStore struct {
	Items map[string]*SafetyStockVariance
	Order []string
}

var _ SafetyStockVarianceStore = (*MemorySafetyStockVarianceStore)(nil)

func (m *MemorySafetyStockVarianceStore) Find(code string) (*SafetyStockVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockVarianceStore) Save(item *SafetyStockVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockVarianceStore) Remove(code string) bool {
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

func (m *MemorySafetyStockVarianceStore) List() []*SafetyStockVariance {
	out := []*SafetyStockVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockVarianceStore() SafetyStockVarianceStore {
	return &MemorySafetyStockVarianceStore{Items: map[string]*SafetyStockVariance{}, Order: []string{}}
}

// CachedSafetyStockVarianceStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockVarianceStore struct {
	Inner  SafetyStockVarianceStore
	Cache  *cache.TTLCache[*SafetyStockVariance]
	Hits   int
	Misses int
}

var _ SafetyStockVarianceStore = (*CachedSafetyStockVarianceStore)(nil)

func (c *CachedSafetyStockVarianceStore) Find(code string) (*SafetyStockVariance, bool) {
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

func (c *CachedSafetyStockVarianceStore) Save(item *SafetyStockVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockVarianceStore) List() []*SafetyStockVariance {
	return c.Inner.List()
}

func NewCachedSafetyStockVarianceStore(inner SafetyStockVarianceStore, ttl int, clockValue clock.Clock) SafetyStockVarianceStore {
	return &CachedSafetyStockVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockVarianceQuery selects safety stock variances. Empty fields match all.
type SafetyStockVarianceQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SafetyStockVarianceQuery) Matches(item *SafetyStockVariance) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockVarianceQuery) Apply(items []*SafetyStockVariance) []*SafetyStockVariance {
	matched := collections.Filter(items, func(candidate *SafetyStockVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockVariances(store SafetyStockVarianceStore, query *SafetyStockVarianceQuery) []*SafetyStockVariance {
	return query.Apply(store.List())
}

// SafetyStockVarianceFactor is one step of the safety stock variance calculation.
type SafetyStockVarianceFactor interface {
	Describe() string
	Adjust(item *SafetyStockVariance, value float64) float64
}

type CapSafetyStockVarianceAdjuster struct {
	Cap float64
}

var _ SafetyStockVarianceFactor = (*CapSafetyStockVarianceAdjuster)(nil)

func (c *CapSafetyStockVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockVarianceAdjuster) Adjust(item *SafetyStockVariance, value float64) float64 {
	return min(value, c.Cap)
}

type SafetyStockVarianceCeilingOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockVarianceFactor = (*SafetyStockVarianceCeilingOffsetAdjuster)(nil)

func (s *SafetyStockVarianceCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", s.Weight)
}

func (s *SafetyStockVarianceCeilingOffsetAdjuster) Adjust(item *SafetyStockVariance, value float64) float64 {
	return value + item.Ceiling*s.Weight
}

type FlaggedSafetyStockVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockVarianceFactor = (*FlaggedSafetyStockVarianceAdjuster)(nil)

func (f *FlaggedSafetyStockVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockVarianceAdjuster) Adjust(item *SafetyStockVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleSafetyStockVarianceAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockVarianceFactor = (*TitleSafetyStockVarianceAdjuster)(nil)

func (tssva *TitleSafetyStockVarianceAdjuster) Describe() string {
	return "by title"
}

func (tssva *TitleSafetyStockVarianceAdjuster) Adjust(item *SafetyStockVariance, value float64) float64 {
	factor, ok := tssva.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSafetyStockVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockVarianceFactor = (*TieredSafetyStockVarianceAdjuster)(nil)

func (tssva *TieredSafetyStockVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssva.Bounds))
}

func (tssva *TieredSafetyStockVarianceAdjuster) Adjust(item *SafetyStockVariance, value float64) float64 {
	for index := range len(tssva.Bounds) {
		if value <= tssva.Bounds[index] && index < len(tssva.Rates) {
			return value * tssva.Rates[index]
		}
	}
	return value
}

// SafetyStockVarianceEngine runs the safety stock variance steps in order and keeps a trace of each.
type SafetyStockVarianceEngine struct {
	Steps   []SafetyStockVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockVarianceEngine) Compute(item *SafetyStockVariance) float64 {
	current := item.EffectiveVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SafetyStockVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockVarianceEngine) EvaluateAll(items []*SafetyStockVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSafetyStockVarianceEngine(flagsValue *flags.Registry) *SafetyStockVarianceEngine {
	return &SafetyStockVarianceEngine{
		Steps: []SafetyStockVarianceFactor{
			&CapSafetyStockVarianceAdjuster{Cap: 10851.0},
			&SafetyStockVarianceCeilingOffsetAdjuster{Weight: 1.78},
			&FlaggedSafetyStockVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-variance-default",
				Percent: -3.2,
			},
			&TitleSafetyStockVarianceAdjuster{Factors: map[string]float64{"retail": 0.86, "north": 0.92}},
			&TieredSafetyStockVarianceAdjuster{Bounds: []float64{6663.0, 7399.0}, Rates: []float64{0.86, 0.93}},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 38080.1,
	}
}

// SafetyStockVarianceReport totals of safety stock variances by title.
type SafetyStockVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockVarianceReport) Render() string {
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

func BuildSafetyStockVarianceReport(title string, items []*SafetyStockVariance, clockValue clock.Clock) *SafetyStockVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &SafetyStockVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SafetyStockVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func SafetyStockVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
