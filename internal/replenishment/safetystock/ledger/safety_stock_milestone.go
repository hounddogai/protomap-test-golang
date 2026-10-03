package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockMilestoneStatus where a safety stock milestone is in its life cycle.
type SafetyStockMilestoneStatus string

const (
	SafetyStockMilestoneStatusNew     SafetyStockMilestoneStatus = "new"
	SafetyStockMilestoneStatusQueued  SafetyStockMilestoneStatus = "queued"
	SafetyStockMilestoneStatusRunning SafetyStockMilestoneStatus = "running"
	SafetyStockMilestoneStatusDone    SafetyStockMilestoneStatus = "done"
	SafetyStockMilestoneStatusFailed  SafetyStockMilestoneStatus = "failed"
)

// SafetyStockMilestone is a safety stock milestone as the safety stock team keeps it.
type SafetyStockMilestone struct {
	Code            string
	Label           string
	Cost            float64
	Amount          float64
	ReorderPoint    int
	DurationMinutes int
	Budget          float64
	Score           float64
	StoreID         string
	Status          SafetyStockMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockMilestone) IsTerminal() bool {
	switch s.Status {
	case SafetyStockMilestoneStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockMilestone) CanMoveTo(next SafetyStockMilestoneStatus) bool {
	switch s.Status {
	case SafetyStockMilestoneStatusNew:
		return next == SafetyStockMilestoneStatusRunning || next == SafetyStockMilestoneStatusFailed
	case SafetyStockMilestoneStatusQueued:
		switch next {
		case SafetyStockMilestoneStatusDone:
			return true
		}
		return false
	case SafetyStockMilestoneStatusRunning:
		return next == SafetyStockMilestoneStatusDone || next == SafetyStockMilestoneStatusFailed
	case SafetyStockMilestoneStatusDone:
		return next == SafetyStockMilestoneStatusFailed
	}
	return false
}

func (s *SafetyStockMilestone) MoveTo(next SafetyStockMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *SafetyStockMilestone) WeightedLoad() float64 {
	return math.Round(s.Amount*s.Budget*100) / 100
}

func (s *SafetyStockMilestone) Copy() *SafetyStockMilestone {
	return &SafetyStockMilestone{
		Code:            s.Code,
		Label:           s.Label,
		Cost:            s.Cost,
		Amount:          s.Amount,
		ReorderPoint:    s.ReorderPoint,
		DurationMinutes: s.DurationMinutes,
		Budget:          s.Budget,
		Score:           s.Score,
		StoreID:         s.StoreID,
		Status:          s.Status,
	}
}

func (s *SafetyStockMilestone) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockMilestone starts a safety stock milestone in status new.
func NewSafetyStockMilestone(code string, label string) *SafetyStockMilestone {
	return &SafetyStockMilestone{
		Code:            code,
		Label:           label,
		Cost:            0.0,
		Amount:          0.0,
		ReorderPoint:    0,
		DurationMinutes: 0,
		Budget:          0.0,
		Score:           0.0,
		StoreID:         "",
		Status:          SafetyStockMilestoneStatusNew,
	}
}

// SafetyStockMilestoneRule is a rule a safety stock milestone must pass. Check returns its problems, or none.
type SafetyStockMilestoneRule interface {
	Check(item *SafetyStockMilestone) []string
}

type SafetyStockMilestoneAmountRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneAmountRangeRule)(nil)

func (s *SafetyStockMilestoneAmountRangeRule) Check(item *SafetyStockMilestone) []string {
	value := item.Amount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockMilestoneRequiredLabelRule struct {
	Message string
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneRequiredLabelRule)(nil)

func (s *SafetyStockMilestoneRequiredLabelRule) Check(item *SafetyStockMilestone) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockMilestoneRequiredCodeRule struct {
	Message string
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneRequiredCodeRule)(nil)

func (s *SafetyStockMilestoneRequiredCodeRule) Check(item *SafetyStockMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneCodeLengthRule)(nil)

func (s *SafetyStockMilestoneCodeLengthRule) Check(item *SafetyStockMilestone) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockMilestoneDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneDurationMinutesRangeRule)(nil)

func (s *SafetyStockMilestoneDurationMinutesRangeRule) Check(item *SafetyStockMilestone) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockMilestoneAllowedCodeRule struct {
	Allowed []string
}

var _ SafetyStockMilestoneRule = (*SafetyStockMilestoneAllowedCodeRule)(nil)

func (s *SafetyStockMilestoneAllowedCodeRule) Check(item *SafetyStockMilestone) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

// SafetyStockMilestoneValidator runs every rule of a safety stock milestone.
type SafetyStockMilestoneValidator struct {
	Rules []SafetyStockMilestoneRule
}

func (s *SafetyStockMilestoneValidator) Validate(item *SafetyStockMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockMilestoneValidator) RequireValid(item *SafetyStockMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockMilestoneValidator) ValidateAll(items []*SafetyStockMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockMilestoneValidator() *SafetyStockMilestoneValidator {
	return &SafetyStockMilestoneValidator{
		Rules: []SafetyStockMilestoneRule{
			&SafetyStockMilestoneAmountRangeRule{Min: 2.4, Max: 4647.6},
			&SafetyStockMilestoneRequiredLabelRule{Message: "safety stock milestone needs an entry"},
			&SafetyStockMilestoneRequiredCodeRule{Message: "safety stock milestone needs this field"},
			&SafetyStockMilestoneCodeLengthRule{MaxLength: 64},
			&SafetyStockMilestoneDurationMinutesRangeRule{Min: 32, Max: 32},
			&SafetyStockMilestoneAllowedCodeRule{Allowed: []string{"seasonal", "scheduled"}},
		},
	}
}

// SafetyStockMilestoneStore keeps safety stock milestones by code.
type SafetyStockMilestoneStore interface {
	Find(code string) (*SafetyStockMilestone, bool)
	Save(item *SafetyStockMilestone)
	Remove(code string) bool
	List() []*SafetyStockMilestone
}

// MemorySafetyStockMilestoneStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockMilestoneStore struct {
	Items map[string]*SafetyStockMilestone
	Order []string
}

var _ SafetyStockMilestoneStore = (*MemorySafetyStockMilestoneStore)(nil)

func (m *MemorySafetyStockMilestoneStore) Find(code string) (*SafetyStockMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockMilestoneStore) Save(item *SafetyStockMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockMilestoneStore) Remove(code string) bool {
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

func (m *MemorySafetyStockMilestoneStore) List() []*SafetyStockMilestone {
	out := []*SafetyStockMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockMilestoneStore() SafetyStockMilestoneStore {
	return &MemorySafetyStockMilestoneStore{Items: map[string]*SafetyStockMilestone{}, Order: []string{}}
}

// CachedSafetyStockMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockMilestoneStore struct {
	Inner  SafetyStockMilestoneStore
	Cache  *cache.TTLCache[*SafetyStockMilestone]
	Hits   int
	Misses int
}

var _ SafetyStockMilestoneStore = (*CachedSafetyStockMilestoneStore)(nil)

func (c *CachedSafetyStockMilestoneStore) Find(code string) (*SafetyStockMilestone, bool) {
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

func (c *CachedSafetyStockMilestoneStore) Save(item *SafetyStockMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockMilestoneStore) List() []*SafetyStockMilestone {
	return c.Inner.List()
}

func NewCachedSafetyStockMilestoneStore(inner SafetyStockMilestoneStore, ttl int, clockValue clock.Clock) SafetyStockMilestoneStore {
	return &CachedSafetyStockMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockMilestoneQuery selects safety stock milestones. Empty fields match all.
type SafetyStockMilestoneQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *SafetyStockMilestoneQuery) Matches(item *SafetyStockMilestone) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockMilestoneQuery) Apply(items []*SafetyStockMilestone) []*SafetyStockMilestone {
	matched := collections.Filter(items, func(candidate *SafetyStockMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockMilestones(store SafetyStockMilestoneStore, query *SafetyStockMilestoneQuery) []*SafetyStockMilestone {
	return query.Apply(store.List())
}

// SafetyStockMilestoneModifier is one step of the safety stock milestone calculation.
type SafetyStockMilestoneModifier interface {
	Describe() string
	Adjust(item *SafetyStockMilestone, value float64) float64
}

type SafetyStockMilestoneAmountOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockMilestoneModifier = (*SafetyStockMilestoneAmountOffsetAdjuster)(nil)

func (s *SafetyStockMilestoneAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", s.Weight)
}

func (s *SafetyStockMilestoneAmountOffsetAdjuster) Adjust(item *SafetyStockMilestone, value float64) float64 {
	return value + item.Amount*s.Weight
}

type MinimumSafetyStockMilestoneAdjuster struct {
	Minimum float64
}

var _ SafetyStockMilestoneModifier = (*MinimumSafetyStockMilestoneAdjuster)(nil)

func (m *MinimumSafetyStockMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockMilestoneAdjuster) Adjust(item *SafetyStockMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelSafetyStockMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockMilestoneModifier = (*LabelSafetyStockMilestoneAdjuster)(nil)

func (l *LabelSafetyStockMilestoneAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSafetyStockMilestoneAdjuster) Adjust(item *SafetyStockMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingSafetyStockMilestoneAdjuster struct {
	Step float64
}

var _ SafetyStockMilestoneModifier = (*RoundingSafetyStockMilestoneAdjuster)(nil)

func (r *RoundingSafetyStockMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockMilestoneAdjuster) Adjust(item *SafetyStockMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// SafetyStockMilestoneEngine runs the safety stock milestone steps in order and keeps a trace of each.
type SafetyStockMilestoneEngine struct {
	Steps   []SafetyStockMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockMilestoneEngine) Evaluate(item *SafetyStockMilestone) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockMilestoneEngine) EvaluateAll(items []*SafetyStockMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSafetyStockMilestoneEngine() *SafetyStockMilestoneEngine {
	return &SafetyStockMilestoneEngine{
		Steps: []SafetyStockMilestoneModifier{
			&SafetyStockMilestoneAmountOffsetAdjuster{Weight: 0.47},
			&MinimumSafetyStockMilestoneAdjuster{Minimum: 36.0},
			&LabelSafetyStockMilestoneAdjuster{Factors: map[string]float64{"central": 0.98}},
			&RoundingSafetyStockMilestoneAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 85359.4,
	}
}

// SafetyStockMilestoneReport totals of safety stock milestones by label.
type SafetyStockMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockMilestoneReport) Render() string {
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

func BuildSafetyStockMilestoneReport(title string, items []*SafetyStockMilestone, clockValue clock.Clock) *SafetyStockMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &SafetyStockMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockMilestoneService moves safety stock milestones through their life cycle and keeps a journal of
// what it did.
type SafetyStockMilestoneService struct {
	Store     SafetyStockMilestoneStore
	Validator *SafetyStockMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockMilestoneEngine
}

func (s *SafetyStockMilestoneService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockMilestoneService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock milestone %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockMilestoneStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SafetyStockMilestoneService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock milestone %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockMilestoneStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SafetyStockMilestoneService) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock milestone %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockMilestoneService) Audit(cutoff int) int {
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

func NewSafetyStockMilestoneService(store SafetyStockMilestoneStore, clockValue clock.Clock) *SafetyStockMilestoneService {
	return &SafetyStockMilestoneService{
		Store:     store,
		Validator: DefaultSafetyStockMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockMilestoneEngine(),
	}
}

// NormalizeSafetyStockMilestoneCode puts a safety stock milestone code in its canonical SSM- form.
func NormalizeSafetyStockMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSM-") {
		return clean
	}
	return fmt.Sprintf("SSM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SafetyStockMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeSafetyStockMilestone runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockMilestone() int {
	policy := retry.DefaultPolicy("safety-stock-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SafetyStockMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
