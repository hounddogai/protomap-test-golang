package policy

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

// ScorecardCycleStatus where a scorecard cycle is in its life cycle.
type ScorecardCycleStatus string

const (
	ScorecardCycleStatusCreated   ScorecardCycleStatus = "created"
	ScorecardCycleStatusValidated ScorecardCycleStatus = "validated"
	ScorecardCycleStatusPublished ScorecardCycleStatus = "published"
	ScorecardCycleStatusRetired   ScorecardCycleStatus = "retired"
)

// ScorecardCycle is a scorecard cycle as the scorecard team keeps it.
type ScorecardCycle struct {
	Code       string
	Label      string
	BatchSize  int
	UnitPrice  float64
	Threshold  float64
	Ratio      float64
	Summary    string
	GraceDays  int
	WindowDays int
	UpdatedAt  int
	Status     ScorecardCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardCycle) IsTerminal() bool {
	switch s.Status {
	case ScorecardCycleStatusRetired:
		return true
	}
	return false
}

func (s *ScorecardCycle) CanMoveTo(next ScorecardCycleStatus) bool {
	switch s.Status {
	case ScorecardCycleStatusCreated:
		return next == ScorecardCycleStatusValidated || next == ScorecardCycleStatusRetired
	case ScorecardCycleStatusValidated:
		switch next {
		case ScorecardCycleStatusPublished:
			return true
		}
		return false
	case ScorecardCycleStatusPublished:
		return next == ScorecardCycleStatusRetired
	}
	return false
}

func (s *ScorecardCycle) MoveTo(next ScorecardCycleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard cycle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard cycle", s.Code)
}

func (s *ScorecardCycle) EffectiveValue() float64 {
	return math.Round((s.Ratio+float64(s.BatchSize))*100) / 100
}

func (s *ScorecardCycle) Copy() *ScorecardCycle {
	return &ScorecardCycle{
		Code:       s.Code,
		Label:      s.Label,
		BatchSize:  s.BatchSize,
		UnitPrice:  s.UnitPrice,
		Threshold:  s.Threshold,
		Ratio:      s.Ratio,
		Summary:    s.Summary,
		GraceDays:  s.GraceDays,
		WindowDays: s.WindowDays,
		UpdatedAt:  s.UpdatedAt,
		Status:     s.Status,
	}
}

func (s *ScorecardCycle) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardCycle starts a scorecard cycle in status created.
func NewScorecardCycle(code string, label string) *ScorecardCycle {
	return &ScorecardCycle{
		Code:       code,
		Label:      label,
		BatchSize:  0,
		UnitPrice:  0.0,
		Threshold:  0.0,
		Ratio:      0.0,
		Summary:    "",
		GraceDays:  0,
		WindowDays: 0,
		UpdatedAt:  0,
		Status:     ScorecardCycleStatusCreated,
	}
}

// ScorecardCycleRule is a rule a scorecard cycle must pass. Check returns its problems, or none.
type ScorecardCycleRule interface {
	Check(item *ScorecardCycle) []string
}

type ScorecardCycleRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardCycleRule = (*ScorecardCycleRatioRangeRule)(nil)

func (s *ScorecardCycleRatioRangeRule) Check(item *ScorecardCycle) []string {
	value := item.Ratio
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardCycleThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardCycleRule = (*ScorecardCycleThresholdRangeRule)(nil)

func (s *ScorecardCycleThresholdRangeRule) Check(item *ScorecardCycle) []string {
	value := item.Threshold
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardCycleRequiredLabelRule struct {
	Message string
}

var _ ScorecardCycleRule = (*ScorecardCycleRequiredLabelRule)(nil)

func (s *ScorecardCycleRequiredLabelRule) Check(item *ScorecardCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardCycleCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardCycleRule = (*ScorecardCycleCodeLengthRule)(nil)

func (s *ScorecardCycleCodeLengthRule) Check(item *ScorecardCycle) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardCycleSummaryLengthRule struct {
	MaxLength int
}

var _ ScorecardCycleRule = (*ScorecardCycleSummaryLengthRule)(nil)

func (s *ScorecardCycleSummaryLengthRule) Check(item *ScorecardCycle) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardCycleValidator runs every rule of a scorecard cycle.
type ScorecardCycleValidator struct {
	Rules []ScorecardCycleRule
}

func (s *ScorecardCycleValidator) Validate(item *ScorecardCycle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardCycleValidator) RequireValid(item *ScorecardCycle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardCycleValidator) ValidateAll(items []*ScorecardCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardCycleValidator() *ScorecardCycleValidator {
	return &ScorecardCycleValidator{
		Rules: []ScorecardCycleRule{
			&ScorecardCycleRatioRangeRule{Min: 3.7, Max: 2296.4},
			&ScorecardCycleThresholdRangeRule{Min: 4.5, Max: 2728.8},
			&ScorecardCycleRequiredLabelRule{Message: "scorecard cycle needs this field"},
			&ScorecardCycleCodeLengthRule{MaxLength: 16},
			&ScorecardCycleSummaryLengthRule{MaxLength: 120},
		},
	}
}

// ScorecardCycleStore keeps scorecard cycles by code.
type ScorecardCycleStore interface {
	Find(code string) (*ScorecardCycle, bool)
	Save(item *ScorecardCycle)
	Remove(code string) bool
	List() []*ScorecardCycle
}

// MemoryScorecardCycleStore keeps records in memory, in the order they were first saved.
type MemoryScorecardCycleStore struct {
	Items map[string]*ScorecardCycle
	Order []string
}

var _ ScorecardCycleStore = (*MemoryScorecardCycleStore)(nil)

func (m *MemoryScorecardCycleStore) Find(code string) (*ScorecardCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardCycleStore) Save(item *ScorecardCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardCycleStore) Remove(code string) bool {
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

func (m *MemoryScorecardCycleStore) List() []*ScorecardCycle {
	out := []*ScorecardCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardCycleStore() ScorecardCycleStore {
	return &MemoryScorecardCycleStore{Items: map[string]*ScorecardCycle{}, Order: []string{}}
}

// CachedScorecardCycleStore serves reads from a short-lived cache in front of another store.
type CachedScorecardCycleStore struct {
	Inner  ScorecardCycleStore
	Cache  *cache.TTLCache[*ScorecardCycle]
	Hits   int
	Misses int
}

var _ ScorecardCycleStore = (*CachedScorecardCycleStore)(nil)

func (c *CachedScorecardCycleStore) Find(code string) (*ScorecardCycle, bool) {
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

func (c *CachedScorecardCycleStore) Save(item *ScorecardCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardCycleStore) List() []*ScorecardCycle {
	return c.Inner.List()
}

func NewCachedScorecardCycleStore(inner ScorecardCycleStore, ttl int, clockValue clock.Clock) ScorecardCycleStore {
	return &CachedScorecardCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardCycleQuery selects scorecard cycles. Empty fields match all.
type ScorecardCycleQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (s *ScorecardCycleQuery) Matches(item *ScorecardCycle) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Ratio < s.MinRatio {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardCycleQuery) Apply(items []*ScorecardCycle) []*ScorecardCycle {
	matched := collections.Filter(items, func(candidate *ScorecardCycle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardCycles(store ScorecardCycleStore, query *ScorecardCycleQuery) []*ScorecardCycle {
	return query.Apply(store.List())
}

// ScorecardCycleModifier is one step of the scorecard cycle calculation.
type ScorecardCycleModifier interface {
	Describe() string
	Adjust(item *ScorecardCycle, value float64) float64
}

type TieredScorecardCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardCycleModifier = (*TieredScorecardCycleAdjuster)(nil)

func (tsca *TieredScorecardCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsca.Bounds))
}

func (tsca *TieredScorecardCycleAdjuster) Adjust(item *ScorecardCycle, value float64) float64 {
	for index := range len(tsca.Bounds) {
		if value <= tsca.Bounds[index] && index < len(tsca.Rates) {
			return value * tsca.Rates[index]
		}
	}
	return value
}

type RoundingScorecardCycleAdjuster struct {
	Step float64
}

var _ ScorecardCycleModifier = (*RoundingScorecardCycleAdjuster)(nil)

func (r *RoundingScorecardCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardCycleAdjuster) Adjust(item *ScorecardCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ScorecardCycleBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardCycleModifier = (*ScorecardCycleBatchSizeOffsetAdjuster)(nil)

func (s *ScorecardCycleBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", s.Weight)
}

func (s *ScorecardCycleBatchSizeOffsetAdjuster) Adjust(item *ScorecardCycle, value float64) float64 {
	return value + float64(item.BatchSize)*s.Weight
}

type LabelScorecardCycleAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardCycleModifier = (*LabelScorecardCycleAdjuster)(nil)

func (l *LabelScorecardCycleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScorecardCycleAdjuster) Adjust(item *ScorecardCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScorecardCycleAdjuster struct {
	Percent float64
}

var _ ScorecardCycleModifier = (*PercentScorecardCycleAdjuster)(nil)

func (p *PercentScorecardCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardCycleAdjuster) Adjust(item *ScorecardCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ScorecardCycleEngine runs the scorecard cycle steps in order and keeps a trace of each.
type ScorecardCycleEngine struct {
	Steps   []ScorecardCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardCycleEngine) Evaluate(item *ScorecardCycle) float64 {
	current := item.EffectiveValue()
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

func (s *ScorecardCycleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardCycleEngine) EvaluateAll(items []*ScorecardCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardCycleEngine() *ScorecardCycleEngine {
	return &ScorecardCycleEngine{
		Steps: []ScorecardCycleModifier{
			&TieredScorecardCycleAdjuster{
				Bounds: []float64{524.0, 5896.0, 8301.0},
				Rates:  []float64{1.17, 1.19, 1.05},
			},
			&RoundingScorecardCycleAdjuster{Step: 0.5},
			&ScorecardCycleBatchSizeOffsetAdjuster{Weight: 1.98},
			&LabelScorecardCycleAdjuster{Factors: map[string]float64{"north": 1.13}},
			&PercentScorecardCycleAdjuster{Percent: -7.6},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 21949.7,
	}
}

// ScorecardCycleReport totals of scorecard cycles by label.
type ScorecardCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardCycleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildScorecardCycleReport(title string, items []*ScorecardCycle, clockValue clock.Clock) *ScorecardCycleReport {
	groups := collections.GroupBy(items, func(entry *ScorecardCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardCycle) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ScorecardCycleDesk moves scorecard cycles through their life cycle and keeps a journal of what it did.
type ScorecardCycleDesk struct {
	Store     ScorecardCycleStore
	Validator *ScorecardCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardCycleEngine
}

func (s *ScorecardCycleDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardCycleDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard cycle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardCycleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ScorecardCycleDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard cycle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardCycleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ScorecardCycleDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard cycle %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardCycleDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewScorecardCycleDesk(store ScorecardCycleStore, clockValue clock.Clock) *ScorecardCycleDesk {
	return &ScorecardCycleDesk{
		Store:     store,
		Validator: DefaultScorecardCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardCycleEngine(),
	}
}

// ProbeScorecardCycle runs the default retry policy against a probe that succeeds late.
func ProbeScorecardCycle() int {
	policyValue := retry.DefaultPolicy("scorecard-cycle")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ScorecardCycleBudgetFit counts how many amounts fit in a budget of 64085.0, in order.
func ScorecardCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64085.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScorecardCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func ScorecardCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
