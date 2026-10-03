package checkpoint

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

// ScheduledLocalizationBudgetStatus where a scheduled localization budget is in its life cycle.
type ScheduledLocalizationBudgetStatus string

const (
	ScheduledLocalizationBudgetStatusNew     ScheduledLocalizationBudgetStatus = "new"
	ScheduledLocalizationBudgetStatusQueued  ScheduledLocalizationBudgetStatus = "queued"
	ScheduledLocalizationBudgetStatusRunning ScheduledLocalizationBudgetStatus = "running"
	ScheduledLocalizationBudgetStatusDone    ScheduledLocalizationBudgetStatus = "done"
	ScheduledLocalizationBudgetStatusFailed  ScheduledLocalizationBudgetStatus = "failed"
)

// ScheduledLocalizationBudget is a scheduled localization budget. Its code is unique within a tenant.
type ScheduledLocalizationBudget struct {
	Code       string
	Title      string
	Ceiling    float64
	Country    string
	BasketSize int
	Sequence   int
	Active     bool
	Timezone   string
	Score      float64
	Tags       []string
	Status     ScheduledLocalizationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledLocalizationBudget) IsTerminal() bool {
	switch s.Status {
	case ScheduledLocalizationBudgetStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledLocalizationBudget) CanMoveTo(next ScheduledLocalizationBudgetStatus) bool {
	switch s.Status {
	case ScheduledLocalizationBudgetStatusNew:
		return next == ScheduledLocalizationBudgetStatusRunning || next == ScheduledLocalizationBudgetStatusFailed
	case ScheduledLocalizationBudgetStatusQueued:
		switch next {
		case ScheduledLocalizationBudgetStatusRunning, ScheduledLocalizationBudgetStatusFailed:
			return true
		}
		return false
	case ScheduledLocalizationBudgetStatusRunning:
		switch next {
		case ScheduledLocalizationBudgetStatusDone, ScheduledLocalizationBudgetStatusFailed:
			return true
		}
		return false
	case ScheduledLocalizationBudgetStatusDone:
		switch next {
		case ScheduledLocalizationBudgetStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledLocalizationBudget) MoveTo(next ScheduledLocalizationBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled localization budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledLocalizationBudget) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScheduledLocalizationBudget) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledLocalizationBudget) WeightedExposure() float64 {
	return math.Round((float64(s.Sequence)-s.Score)*100) / 100
}

func (s *ScheduledLocalizationBudget) Copy() *ScheduledLocalizationBudget {
	return &ScheduledLocalizationBudget{
		Code:       s.Code,
		Title:      s.Title,
		Ceiling:    s.Ceiling,
		Country:    s.Country,
		BasketSize: s.BasketSize,
		Sequence:   s.Sequence,
		Active:     s.Active,
		Timezone:   s.Timezone,
		Score:      s.Score,
		Tags:       s.Tags,
		Status:     s.Status,
	}
}

func (s *ScheduledLocalizationBudget) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewScheduledLocalizationBudget starts a scheduled localization budget in status new.
func NewScheduledLocalizationBudget(code string, title string) *ScheduledLocalizationBudget {
	return &ScheduledLocalizationBudget{
		Code:       code,
		Title:      title,
		Ceiling:    0.0,
		Country:    "",
		BasketSize: 0,
		Sequence:   0,
		Active:     false,
		Timezone:   "",
		Score:      0.0,
		Tags:       []string{},
		Status:     ScheduledLocalizationBudgetStatusNew,
	}
}

// ScheduledLocalizationBudgetRule is a rule a scheduled localization budget must pass. Check returns its
// problems, or none.
type ScheduledLocalizationBudgetRule interface {
	Check(item *ScheduledLocalizationBudget) []string
}

type ScheduledLocalizationBudgetScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledLocalizationBudgetRule = (*ScheduledLocalizationBudgetScoreRangeRule)(nil)

func (s *ScheduledLocalizationBudgetScoreRangeRule) Check(item *ScheduledLocalizationBudget) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledLocalizationBudgetCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledLocalizationBudgetRule = (*ScheduledLocalizationBudgetCeilingRangeRule)(nil)

func (s *ScheduledLocalizationBudgetCeilingRangeRule) Check(item *ScheduledLocalizationBudget) []string {
	value := item.Ceiling
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledLocalizationBudgetTimezoneLengthRule struct {
	MaxLength int
}

var _ ScheduledLocalizationBudgetRule = (*ScheduledLocalizationBudgetTimezoneLengthRule)(nil)

func (s *ScheduledLocalizationBudgetTimezoneLengthRule) Check(item *ScheduledLocalizationBudget) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledLocalizationBudgetRequiredCodeRule struct {
	Message string
}

var _ ScheduledLocalizationBudgetRule = (*ScheduledLocalizationBudgetRequiredCodeRule)(nil)

func (s *ScheduledLocalizationBudgetRequiredCodeRule) Check(item *ScheduledLocalizationBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledLocalizationBudgetValidator runs every rule of a scheduled localization budget.
type ScheduledLocalizationBudgetValidator struct {
	Rules []ScheduledLocalizationBudgetRule
}

func (s *ScheduledLocalizationBudgetValidator) Validate(item *ScheduledLocalizationBudget) []string {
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

func (s *ScheduledLocalizationBudgetValidator) RequireValid(item *ScheduledLocalizationBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledLocalizationBudgetValidator) ValidateAll(items []*ScheduledLocalizationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledLocalizationBudgetValidator() *ScheduledLocalizationBudgetValidator {
	return &ScheduledLocalizationBudgetValidator{
		Rules: []ScheduledLocalizationBudgetRule{
			&ScheduledLocalizationBudgetScoreRangeRule{Min: 7.6, Max: 920.8},
			&ScheduledLocalizationBudgetCeilingRangeRule{Min: 0.5, Max: 692.8},
			&ScheduledLocalizationBudgetTimezoneLengthRule{MaxLength: 3600},
			&ScheduledLocalizationBudgetRequiredCodeRule{Message: "scheduled localization budget needs a value"},
		},
	}
}

// ScheduledLocalizationBudgetStore keeps scheduled localization budgets by code.
type ScheduledLocalizationBudgetStore interface {
	Find(code string) (*ScheduledLocalizationBudget, bool)
	Save(item *ScheduledLocalizationBudget)
	Remove(code string) bool
	List() []*ScheduledLocalizationBudget
}

// MemoryScheduledLocalizationBudgetStore keeps records in memory, in the order they were first saved.
type MemoryScheduledLocalizationBudgetStore struct {
	Items map[string]*ScheduledLocalizationBudget
	Order []string
}

var _ ScheduledLocalizationBudgetStore = (*MemoryScheduledLocalizationBudgetStore)(nil)

func (m *MemoryScheduledLocalizationBudgetStore) Find(code string) (*ScheduledLocalizationBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledLocalizationBudgetStore) Save(item *ScheduledLocalizationBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledLocalizationBudgetStore) Remove(code string) bool {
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

func (m *MemoryScheduledLocalizationBudgetStore) List() []*ScheduledLocalizationBudget {
	out := []*ScheduledLocalizationBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledLocalizationBudgetStore() ScheduledLocalizationBudgetStore {
	return &MemoryScheduledLocalizationBudgetStore{
		Items: map[string]*ScheduledLocalizationBudget{},
		Order: []string{},
	}
}

// CachedScheduledLocalizationBudgetStore serves reads from a short-lived cache in front of another store.
type CachedScheduledLocalizationBudgetStore struct {
	Inner  ScheduledLocalizationBudgetStore
	Cache  *cache.TTLCache[*ScheduledLocalizationBudget]
	Hits   int
	Misses int
}

var _ ScheduledLocalizationBudgetStore = (*CachedScheduledLocalizationBudgetStore)(nil)

func (c *CachedScheduledLocalizationBudgetStore) Find(code string) (*ScheduledLocalizationBudget, bool) {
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

func (c *CachedScheduledLocalizationBudgetStore) Save(item *ScheduledLocalizationBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledLocalizationBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledLocalizationBudgetStore) List() []*ScheduledLocalizationBudget {
	return c.Inner.List()
}

func NewCachedScheduledLocalizationBudgetStore(inner ScheduledLocalizationBudgetStore, ttl int, clockValue clock.Clock) ScheduledLocalizationBudgetStore {
	return &CachedScheduledLocalizationBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledLocalizationBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledLocalizationBudgetQuery selects scheduled localization budgets. Empty fields match all.
type ScheduledLocalizationBudgetQuery struct {
	Country  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *ScheduledLocalizationBudgetQuery) Matches(item *ScheduledLocalizationBudget) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledLocalizationBudgetQuery) Apply(items []*ScheduledLocalizationBudget) []*ScheduledLocalizationBudget {
	matched := collections.Filter(items, func(candidate *ScheduledLocalizationBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledLocalizationBudgets(store ScheduledLocalizationBudgetStore, query *ScheduledLocalizationBudgetQuery) []*ScheduledLocalizationBudget {
	return query.Apply(store.List())
}

// ScheduledLocalizationBudgetAdjuster is one step of the scheduled localization budget calculation.
type ScheduledLocalizationBudgetAdjuster interface {
	Describe() string
	Adjust(item *ScheduledLocalizationBudget, value float64) float64
}

type ScheduledLocalizationBudgetScoreOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledLocalizationBudgetAdjuster = (*ScheduledLocalizationBudgetScoreOffsetAdjuster)(nil)

func (s *ScheduledLocalizationBudgetScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *ScheduledLocalizationBudgetScoreOffsetAdjuster) Adjust(item *ScheduledLocalizationBudget, value float64) float64 {
	return value + item.Score*s.Weight
}

type PercentScheduledLocalizationBudgetAdjuster struct {
	Percent float64
}

var _ ScheduledLocalizationBudgetAdjuster = (*PercentScheduledLocalizationBudgetAdjuster)(nil)

func (p *PercentScheduledLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledLocalizationBudgetAdjuster) Adjust(item *ScheduledLocalizationBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScheduledLocalizationBudgetAdjuster struct {
	Step float64
}

var _ ScheduledLocalizationBudgetAdjuster = (*RoundingScheduledLocalizationBudgetAdjuster)(nil)

func (r *RoundingScheduledLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledLocalizationBudgetAdjuster) Adjust(item *ScheduledLocalizationBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapScheduledLocalizationBudgetAdjuster struct {
	Cap float64
}

var _ ScheduledLocalizationBudgetAdjuster = (*CapScheduledLocalizationBudgetAdjuster)(nil)

func (c *CapScheduledLocalizationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledLocalizationBudgetAdjuster) Adjust(item *ScheduledLocalizationBudget, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledLocalizationBudgetEngine runs the scheduled localization budget steps in order and keeps a trace
// of each.
type ScheduledLocalizationBudgetEngine struct {
	Steps   []ScheduledLocalizationBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledLocalizationBudgetEngine) Compute(item *ScheduledLocalizationBudget) float64 {
	current := item.WeightedExposure()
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

func (s *ScheduledLocalizationBudgetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledLocalizationBudgetEngine) EvaluateAll(items []*ScheduledLocalizationBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledLocalizationBudgetEngine() *ScheduledLocalizationBudgetEngine {
	return &ScheduledLocalizationBudgetEngine{
		Steps: []ScheduledLocalizationBudgetAdjuster{
			&ScheduledLocalizationBudgetScoreOffsetAdjuster{Weight: 0.23},
			&PercentScheduledLocalizationBudgetAdjuster{Percent: -20.2},
			&RoundingScheduledLocalizationBudgetAdjuster{Step: 0.05},
			&CapScheduledLocalizationBudgetAdjuster{Cap: 34516.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 72122.2,
	}
}

// ScheduledLocalizationBudgetReport totals of scheduled localization budgets by country.
type ScheduledLocalizationBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledLocalizationBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledLocalizationBudgetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildScheduledLocalizationBudgetReport(title string, items []*ScheduledLocalizationBudget, clockValue clock.Clock) *ScheduledLocalizationBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &ScheduledLocalizationBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledLocalizationBudgetService moves scheduled localization budgets through their life cycle and keeps
// a journal of what it did.
type ScheduledLocalizationBudgetService struct {
	Store     ScheduledLocalizationBudgetStore
	Validator *ScheduledLocalizationBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledLocalizationBudgetEngine
}

func (s *ScheduledLocalizationBudgetService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledLocalizationBudgetService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled localization budget %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledLocalizationBudgetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScheduledLocalizationBudgetService) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled localization budget %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledLocalizationBudgetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScheduledLocalizationBudgetService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled localization budget %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledLocalizationBudgetService) ReviewStale(cutoff int) int {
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

func NewScheduledLocalizationBudgetService(store ScheduledLocalizationBudgetStore, clockValue clock.Clock) *ScheduledLocalizationBudgetService {
	return &ScheduledLocalizationBudgetService{
		Store:     store,
		Validator: DefaultScheduledLocalizationBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledLocalizationBudgetEngine(),
	}
}

func MergeScheduledLocalizationBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeScheduledLocalizationBudgetCode puts a scheduled localization budget code in its canonical SLB-
// form.
func NormalizeScheduledLocalizationBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLB-") {
		return clean
	}
	return fmt.Sprintf("SLB-%v", strings.ReplaceAll(clean, " ", "-"))
}
