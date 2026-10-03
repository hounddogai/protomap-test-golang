// Package baseline holds the shift baseline records of storeops's shift work, and the rules, stores, and
// calculations around them.
package baseline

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

// ShiftBaselineStatus where a shift baseline is in its life cycle.
type ShiftBaselineStatus string

const (
	ShiftBaselineStatusIdle     ShiftBaselineStatus = "idle"
	ShiftBaselineStatusWarming  ShiftBaselineStatus = "warming"
	ShiftBaselineStatusReady    ShiftBaselineStatus = "ready"
	ShiftBaselineStatusDraining ShiftBaselineStatus = "draining"
	ShiftBaselineStatusStopped  ShiftBaselineStatus = "stopped"
)

// ShiftBaseline is a shift baseline. Its code is unique within a tenant.
type ShiftBaseline struct {
	Code      string
	Title     string
	Notes     string
	Reviewer  string
	Category  string
	Amount    float64
	SKU       string
	Retries   int
	UpdatedAt int
	Status    ShiftBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftBaseline) IsTerminal() bool {
	switch s.Status {
	case ShiftBaselineStatusStopped:
		return true
	}
	return false
}

func (s *ShiftBaseline) CanMoveTo(next ShiftBaselineStatus) bool {
	switch s.Status {
	case ShiftBaselineStatusIdle:
		return next == ShiftBaselineStatusStopped
	case ShiftBaselineStatusWarming:
		return next == ShiftBaselineStatusDraining
	case ShiftBaselineStatusReady:
		switch next {
		case ShiftBaselineStatusDraining, ShiftBaselineStatusStopped:
			return true
		}
		return false
	case ShiftBaselineStatusDraining:
		return next == ShiftBaselineStatusStopped
	}
	return false
}

func (s *ShiftBaseline) MoveTo(next ShiftBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftBaseline) Label() string {
	return fmt.Sprintf("%v %v", "shift baseline", s.Code)
}

func (s *ShiftBaseline) ProjectedLoad() float64 {
	return math.Round((float64(s.UpdatedAt)+s.Amount)*100) / 100
}

func (s *ShiftBaseline) Copy() *ShiftBaseline {
	return &ShiftBaseline{
		Code:      s.Code,
		Title:     s.Title,
		Notes:     s.Notes,
		Reviewer:  s.Reviewer,
		Category:  s.Category,
		Amount:    s.Amount,
		SKU:       s.SKU,
		Retries:   s.Retries,
		UpdatedAt: s.UpdatedAt,
		Status:    s.Status,
	}
}

func (s *ShiftBaseline) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewShiftBaseline starts a shift baseline in status idle.
func NewShiftBaseline(code string, title string) *ShiftBaseline {
	return &ShiftBaseline{
		Code:      code,
		Title:     title,
		Notes:     "",
		Reviewer:  "",
		Category:  "",
		Amount:    0.0,
		SKU:       "",
		Retries:   0,
		UpdatedAt: 0,
		Status:    ShiftBaselineStatusIdle,
	}
}

// ShiftBaselineRule is a rule a shift baseline must pass. Check returns its problems, or none.
type ShiftBaselineRule interface {
	Check(item *ShiftBaseline) []string
}

type ShiftBaselineRequiredCodeRule struct {
	Message string
}

var _ ShiftBaselineRule = (*ShiftBaselineRequiredCodeRule)(nil)

func (s *ShiftBaselineRequiredCodeRule) Check(item *ShiftBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftBaselineReviewerLengthRule struct {
	MaxLength int
}

var _ ShiftBaselineRule = (*ShiftBaselineReviewerLengthRule)(nil)

func (s *ShiftBaselineReviewerLengthRule) Check(item *ShiftBaseline) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftBaselineRequiredNotesRule struct {
	Message string
}

var _ ShiftBaselineRule = (*ShiftBaselineRequiredNotesRule)(nil)

func (s *ShiftBaselineRequiredNotesRule) Check(item *ShiftBaseline) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftBaselineRequiredReviewerRule struct {
	Message string
}

var _ ShiftBaselineRule = (*ShiftBaselineRequiredReviewerRule)(nil)

func (s *ShiftBaselineRequiredReviewerRule) Check(item *ShiftBaseline) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftBaselineRetriesRangeRule struct {
	Min int
	Max int
}

var _ ShiftBaselineRule = (*ShiftBaselineRetriesRangeRule)(nil)

func (s *ShiftBaselineRetriesRangeRule) Check(item *ShiftBaseline) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftBaselineAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftBaselineRule = (*ShiftBaselineAmountRangeRule)(nil)

func (s *ShiftBaselineAmountRangeRule) Check(item *ShiftBaseline) []string {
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

// ShiftBaselineValidator runs every rule of a shift baseline.
type ShiftBaselineValidator struct {
	Rules []ShiftBaselineRule
}

func (s *ShiftBaselineValidator) Validate(item *ShiftBaseline) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftBaselineValidator) RequireValid(item *ShiftBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftBaselineValidator) ValidateAll(items []*ShiftBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftBaselineValidator() *ShiftBaselineValidator {
	return &ShiftBaselineValidator{
		Rules: []ShiftBaselineRule{
			&ShiftBaselineRequiredCodeRule{Message: "shift baseline needs a value"},
			&ShiftBaselineReviewerLengthRule{MaxLength: 86400},
			&ShiftBaselineRequiredNotesRule{Message: "shift baseline needs a value"},
			&ShiftBaselineRequiredReviewerRule{Message: "shift baseline needs an entry"},
			&ShiftBaselineRetriesRangeRule{Min: 120, Max: 86400},
			&ShiftBaselineAmountRangeRule{Min: 4.4, Max: 4146.0},
		},
	}
}

// ShiftBaselineStore keeps shift baselines by code.
type ShiftBaselineStore interface {
	Find(code string) (*ShiftBaseline, bool)
	Save(item *ShiftBaseline)
	Remove(code string) bool
	List() []*ShiftBaseline
}

// MemoryShiftBaselineStore keeps records in memory, in the order they were first saved.
type MemoryShiftBaselineStore struct {
	Items map[string]*ShiftBaseline
	Order []string
}

var _ ShiftBaselineStore = (*MemoryShiftBaselineStore)(nil)

func (m *MemoryShiftBaselineStore) Find(code string) (*ShiftBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftBaselineStore) Save(item *ShiftBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftBaselineStore) Remove(code string) bool {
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

func (m *MemoryShiftBaselineStore) List() []*ShiftBaseline {
	out := []*ShiftBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftBaselineStore() ShiftBaselineStore {
	return &MemoryShiftBaselineStore{Items: map[string]*ShiftBaseline{}, Order: []string{}}
}

// CachedShiftBaselineStore serves reads from a short-lived cache in front of another store.
type CachedShiftBaselineStore struct {
	Inner  ShiftBaselineStore
	Cache  *cache.TTLCache[*ShiftBaseline]
	Hits   int
	Misses int
}

var _ ShiftBaselineStore = (*CachedShiftBaselineStore)(nil)

func (c *CachedShiftBaselineStore) Find(code string) (*ShiftBaseline, bool) {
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

func (c *CachedShiftBaselineStore) Save(item *ShiftBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftBaselineStore) List() []*ShiftBaseline {
	return c.Inner.List()
}

func NewCachedShiftBaselineStore(inner ShiftBaselineStore, ttl int, clockValue clock.Clock) ShiftBaselineStore {
	return &CachedShiftBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftBaselineQuery selects shift baselines. Empty fields match all.
type ShiftBaselineQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *ShiftBaselineQuery) Matches(item *ShiftBaseline) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftBaselineQuery) Apply(items []*ShiftBaseline) []*ShiftBaseline {
	matched := collections.Filter(items, func(candidate *ShiftBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftBaselines(store ShiftBaselineStore, query *ShiftBaselineQuery) []*ShiftBaseline {
	return query.Apply(store.List())
}

// ShiftBaselineAdjuster is one step of the shift baseline calculation.
type ShiftBaselineAdjuster interface {
	Describe() string
	Adjust(item *ShiftBaseline, value float64) float64
}

type ShiftBaselineUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ShiftBaselineAdjuster = (*ShiftBaselineUpdatedAtOffsetAdjuster)(nil)

func (s *ShiftBaselineUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", s.Weight)
}

func (s *ShiftBaselineUpdatedAtOffsetAdjuster) Adjust(item *ShiftBaseline, value float64) float64 {
	return value + float64(item.UpdatedAt)*s.Weight
}

type MinimumShiftBaselineAdjuster struct {
	Minimum float64
}

var _ ShiftBaselineAdjuster = (*MinimumShiftBaselineAdjuster)(nil)

func (m *MinimumShiftBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftBaselineAdjuster) Adjust(item *ShiftBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredShiftBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftBaselineAdjuster = (*TieredShiftBaselineAdjuster)(nil)

func (tsba *TieredShiftBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsba.Bounds))
}

func (tsba *TieredShiftBaselineAdjuster) Adjust(item *ShiftBaseline, value float64) float64 {
	for index := range len(tsba.Bounds) {
		if value <= tsba.Bounds[index] && index < len(tsba.Rates) {
			return value * tsba.Rates[index]
		}
	}
	return value
}

type PercentShiftBaselineAdjuster struct {
	Percent float64
}

var _ ShiftBaselineAdjuster = (*PercentShiftBaselineAdjuster)(nil)

func (p *PercentShiftBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftBaselineAdjuster) Adjust(item *ShiftBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingShiftBaselineAdjuster struct {
	Step float64
}

var _ ShiftBaselineAdjuster = (*RoundingShiftBaselineAdjuster)(nil)

func (r *RoundingShiftBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftBaselineAdjuster) Adjust(item *ShiftBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShiftBaselineEngine runs the shift baseline steps in order and keeps a trace of each.
type ShiftBaselineEngine struct {
	Steps   []ShiftBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftBaselineEngine) Run(item *ShiftBaseline) float64 {
	current := item.ProjectedLoad()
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

func (s *ShiftBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftBaselineEngine) EvaluateAll(items []*ShiftBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShiftBaselineEngine() *ShiftBaselineEngine {
	return &ShiftBaselineEngine{
		Steps: []ShiftBaselineAdjuster{
			&ShiftBaselineUpdatedAtOffsetAdjuster{Weight: 0.21},
			&MinimumShiftBaselineAdjuster{Minimum: 40.5},
			&TieredShiftBaselineAdjuster{
				Bounds: []float64{332.0, 2724.0, 8485.0},
				Rates:  []float64{1.13, 0.9, 0.97},
			},
			&PercentShiftBaselineAdjuster{Percent: -4.4},
			&RoundingShiftBaselineAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 51777.7,
	}
}

// ShiftBaselineView how screens and exports show a shift baseline.
type ShiftBaselineView struct {
	Code          string
	TitleText     string
	Notes         string
	Reviewer      string
	Category      string
	AmountText    string
	SKUText       string
	Retries       string
	UpdatedAtText string
	StatusLabel   string
}

func ToShiftBaselineView(item *ShiftBaseline) *ShiftBaselineView {
	return &ShiftBaselineView{
		Code:          text.Truncate(item.Code, 120),
		TitleText:     item.Title,
		Notes:         item.Notes,
		Reviewer:      item.Reviewer,
		Category:      item.Category,
		AmountText:    strconv.FormatFloat(item.Amount, 'f', 2, 64),
		SKUText:       item.SKU,
		Retries:       strconv.Itoa(item.Retries),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShiftBaselineViews(items []*ShiftBaseline) []*ShiftBaselineView {
	views := []*ShiftBaselineView{}
	for _, item := range items {
		views = append(views, ToShiftBaselineView(item))
	}
	return views
}

func SumShiftBaselineView(view *ShiftBaselineView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedAmount + float64(parsedRetries) + float64(parsedUpdatedAt), nil
}

// ShiftBaselineReport totals of shift baselines by category.
type ShiftBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftBaselineReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildShiftBaselineReport(title string, items []*ShiftBaseline, clockValue clock.Clock) *ShiftBaselineReport {
	groups := collections.GroupBy(items, func(entry *ShiftBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShiftBaseline) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ShiftBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftBaselineDesk moves shift baselines through their life cycle and keeps a journal of what it did.
type ShiftBaselineDesk struct {
	Store     ShiftBaselineStore
	Validator *ShiftBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftBaselineEngine
}

func (s *ShiftBaselineDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftBaselineDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift baseline %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftBaselineStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftBaselineDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift baseline %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftBaselineStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftBaselineDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift baseline %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftBaselineDesk) ReviewStale(cutoff int) int {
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

func NewShiftBaselineDesk(store ShiftBaselineStore, clockValue clock.Clock) *ShiftBaselineDesk {
	return &ShiftBaselineDesk{
		Store:     store,
		Validator: DefaultShiftBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftBaselineEngine(),
	}
}

// ProbeShiftBaseline runs the default retry policy against a probe that succeeds late.
func ProbeShiftBaseline() int {
	policy := retry.DefaultPolicy("shift-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShiftBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeShiftBaselineCode puts a shift baseline code in its canonical SB- form.
func NormalizeShiftBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}
