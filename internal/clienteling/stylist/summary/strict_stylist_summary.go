// Package summary holds the strict stylist summary records of clienteling's stylist work, and the rules,
// stores, and calculations around them.
package summary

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

// StrictStylistSummaryStatus where a strict stylist summary is in its life cycle.
type StrictStylistSummaryStatus string

const (
	StrictStylistSummaryStatusCreated   StrictStylistSummaryStatus = "created"
	StrictStylistSummaryStatusValidated StrictStylistSummaryStatus = "validated"
	StrictStylistSummaryStatusPublished StrictStylistSummaryStatus = "published"
	StrictStylistSummaryStatusRetired   StrictStylistSummaryStatus = "retired"
)

// StrictStylistSummary is the record of a strict stylist summary and its current status.
type StrictStylistSummary struct {
	Code       string
	Name       string
	OwnerID    string
	StartsAt   int
	Ratio      float64
	BasketSize int
	Reviewer   string
	MarginRate float64
	Aisle      string
	Status     StrictStylistSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictStylistSummary) IsTerminal() bool {
	switch s.Status {
	case StrictStylistSummaryStatusRetired:
		return true
	}
	return false
}

func (s *StrictStylistSummary) CanMoveTo(next StrictStylistSummaryStatus) bool {
	switch s.Status {
	case StrictStylistSummaryStatusCreated:
		return next == StrictStylistSummaryStatusValidated || next == StrictStylistSummaryStatusPublished
	case StrictStylistSummaryStatusValidated:
		switch next {
		case StrictStylistSummaryStatusPublished, StrictStylistSummaryStatusRetired:
			return true
		}
		return false
	case StrictStylistSummaryStatusPublished:
		switch next {
		case StrictStylistSummaryStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictStylistSummary) MoveTo(next StrictStylistSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict stylist summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *StrictStylistSummary) Label() string {
	return fmt.Sprintf("%v %v", "strict stylist summary", s.Code)
}

func (s *StrictStylistSummary) NetTotal() float64 {
	return math.Round(s.Ratio*s.MarginRate*100) / 100
}

func (s *StrictStylistSummary) Copy() *StrictStylistSummary {
	return &StrictStylistSummary{
		Code:       s.Code,
		Name:       s.Name,
		OwnerID:    s.OwnerID,
		StartsAt:   s.StartsAt,
		Ratio:      s.Ratio,
		BasketSize: s.BasketSize,
		Reviewer:   s.Reviewer,
		MarginRate: s.MarginRate,
		Aisle:      s.Aisle,
		Status:     s.Status,
	}
}

func (s *StrictStylistSummary) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictStylistSummary starts a strict stylist summary in status created.
func NewStrictStylistSummary(code string, name string) *StrictStylistSummary {
	return &StrictStylistSummary{
		Code:       code,
		Name:       name,
		OwnerID:    "",
		StartsAt:   0,
		Ratio:      0.0,
		BasketSize: 0,
		Reviewer:   "",
		MarginRate: 0.0,
		Aisle:      "",
		Status:     StrictStylistSummaryStatusCreated,
	}
}

// StrictStylistSummaryRule is a rule a strict stylist summary must pass. Check returns its problems, or none.
type StrictStylistSummaryRule interface {
	Check(item *StrictStylistSummary) []string
}

type StrictStylistSummaryRequiredCodeRule struct {
	Message string
}

var _ StrictStylistSummaryRule = (*StrictStylistSummaryRequiredCodeRule)(nil)

func (s *StrictStylistSummaryRequiredCodeRule) Check(item *StrictStylistSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictStylistSummaryRatioRangeRule struct {
	Min float64
	Max float64
}

var _ StrictStylistSummaryRule = (*StrictStylistSummaryRatioRangeRule)(nil)

func (s *StrictStylistSummaryRatioRangeRule) Check(item *StrictStylistSummary) []string {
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

type StrictStylistSummaryAllowedAisleRule struct {
	Allowed []string
}

var _ StrictStylistSummaryRule = (*StrictStylistSummaryAllowedAisleRule)(nil)

func (s *StrictStylistSummaryAllowedAisleRule) Check(item *StrictStylistSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is duplicated", item.Aisle)}
	}
	return []string{}
}

type StrictStylistSummaryRequiredReviewerRule struct {
	Message string
}

var _ StrictStylistSummaryRule = (*StrictStylistSummaryRequiredReviewerRule)(nil)

func (s *StrictStylistSummaryRequiredReviewerRule) Check(item *StrictStylistSummary) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictStylistSummaryCodeLengthRule struct {
	MaxLength int
}

var _ StrictStylistSummaryRule = (*StrictStylistSummaryCodeLengthRule)(nil)

func (s *StrictStylistSummaryCodeLengthRule) Check(item *StrictStylistSummary) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictStylistSummaryValidator runs every rule of a strict stylist summary.
type StrictStylistSummaryValidator struct {
	Rules []StrictStylistSummaryRule
}

func (s *StrictStylistSummaryValidator) Validate(item *StrictStylistSummary) []string {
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

func (s *StrictStylistSummaryValidator) RequireValid(item *StrictStylistSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictStylistSummaryValidator) ValidateAll(items []*StrictStylistSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictStylistSummaryValidator() *StrictStylistSummaryValidator {
	return &StrictStylistSummaryValidator{
		Rules: []StrictStylistSummaryRule{
			&StrictStylistSummaryRequiredCodeRule{Message: "strict stylist summary needs a value"},
			&StrictStylistSummaryRatioRangeRule{Min: 1.4, Max: 4743.3},
			&StrictStylistSummaryAllowedAisleRule{Allowed: []string{"batched", "strict", "manual"}},
			&StrictStylistSummaryRequiredReviewerRule{Message: "strict stylist summary needs this field"},
			&StrictStylistSummaryCodeLengthRule{MaxLength: 16},
		},
	}
}

// StrictStylistSummaryStore keeps strict stylist summaries by code.
type StrictStylistSummaryStore interface {
	Find(code string) (*StrictStylistSummary, bool)
	Save(item *StrictStylistSummary)
	Remove(code string) bool
	List() []*StrictStylistSummary
}

// MemoryStrictStylistSummaryStore keeps records in memory, in the order they were first saved.
type MemoryStrictStylistSummaryStore struct {
	Items map[string]*StrictStylistSummary
	Order []string
}

var _ StrictStylistSummaryStore = (*MemoryStrictStylistSummaryStore)(nil)

func (m *MemoryStrictStylistSummaryStore) Find(code string) (*StrictStylistSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictStylistSummaryStore) Save(item *StrictStylistSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictStylistSummaryStore) Remove(code string) bool {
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

func (m *MemoryStrictStylistSummaryStore) List() []*StrictStylistSummary {
	out := []*StrictStylistSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictStylistSummaryStore() StrictStylistSummaryStore {
	return &MemoryStrictStylistSummaryStore{Items: map[string]*StrictStylistSummary{}, Order: []string{}}
}

// CachedStrictStylistSummaryStore serves reads from a short-lived cache in front of another store.
type CachedStrictStylistSummaryStore struct {
	Inner  StrictStylistSummaryStore
	Cache  *cache.TTLCache[*StrictStylistSummary]
	Hits   int
	Misses int
}

var _ StrictStylistSummaryStore = (*CachedStrictStylistSummaryStore)(nil)

func (c *CachedStrictStylistSummaryStore) Find(code string) (*StrictStylistSummary, bool) {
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

func (c *CachedStrictStylistSummaryStore) Save(item *StrictStylistSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictStylistSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictStylistSummaryStore) List() []*StrictStylistSummary {
	return c.Inner.List()
}

func NewCachedStrictStylistSummaryStore(inner StrictStylistSummaryStore, ttl int, clockValue clock.Clock) StrictStylistSummaryStore {
	return &CachedStrictStylistSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictStylistSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictStylistSummaryQuery selects strict stylist summaries. Empty fields match all.
type StrictStylistSummaryQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *StrictStylistSummaryQuery) Matches(item *StrictStylistSummary) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.BasketSize < s.MinBasketSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictStylistSummaryQuery) Apply(items []*StrictStylistSummary) []*StrictStylistSummary {
	matched := collections.Filter(items, func(candidate *StrictStylistSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictStylistSummaries(store StrictStylistSummaryStore, query *StrictStylistSummaryQuery) []*StrictStylistSummary {
	return query.Apply(store.List())
}

// StrictStylistSummaryStep is one step of the strict stylist summary calculation.
type StrictStylistSummaryStep interface {
	Describe() string
	Adjust(item *StrictStylistSummary, value float64) float64
}

type NameStrictStylistSummaryAdjuster struct {
	Factors map[string]float64
}

var _ StrictStylistSummaryStep = (*NameStrictStylistSummaryAdjuster)(nil)

func (n *NameStrictStylistSummaryAdjuster) Describe() string {
	return "by name"
}

func (n *NameStrictStylistSummaryAdjuster) Adjust(item *StrictStylistSummary, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type StrictStylistSummaryRatioOffsetAdjuster struct {
	Weight float64
}

var _ StrictStylistSummaryStep = (*StrictStylistSummaryRatioOffsetAdjuster)(nil)

func (s *StrictStylistSummaryRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *StrictStylistSummaryRatioOffsetAdjuster) Adjust(item *StrictStylistSummary, value float64) float64 {
	return value + item.Ratio*s.Weight
}

type RoundingStrictStylistSummaryAdjuster struct {
	Step float64
}

var _ StrictStylistSummaryStep = (*RoundingStrictStylistSummaryAdjuster)(nil)

func (r *RoundingStrictStylistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictStylistSummaryAdjuster) Adjust(item *StrictStylistSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumStrictStylistSummaryAdjuster struct {
	Minimum float64
}

var _ StrictStylistSummaryStep = (*MinimumStrictStylistSummaryAdjuster)(nil)

func (m *MinimumStrictStylistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictStylistSummaryAdjuster) Adjust(item *StrictStylistSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapStrictStylistSummaryAdjuster struct {
	Cap float64
}

var _ StrictStylistSummaryStep = (*CapStrictStylistSummaryAdjuster)(nil)

func (c *CapStrictStylistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictStylistSummaryAdjuster) Adjust(item *StrictStylistSummary, value float64) float64 {
	return min(value, c.Cap)
}

// StrictStylistSummaryEngine runs the strict stylist summary steps in order and keeps a trace of each.
type StrictStylistSummaryEngine struct {
	Steps   []StrictStylistSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictStylistSummaryEngine) Compute(item *StrictStylistSummary) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictStylistSummaryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictStylistSummaryEngine) EvaluateAll(items []*StrictStylistSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictStylistSummaryEngine() *StrictStylistSummaryEngine {
	return &StrictStylistSummaryEngine{
		Steps: []StrictStylistSummaryStep{
			&NameStrictStylistSummaryAdjuster{Factors: map[string]float64{"east": 1.39}},
			&StrictStylistSummaryRatioOffsetAdjuster{Weight: 0.99},
			&RoundingStrictStylistSummaryAdjuster{Step: 0.25},
			&MinimumStrictStylistSummaryAdjuster{Minimum: 14.8},
			&CapStrictStylistSummaryAdjuster{Cap: 32429.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 48025.3,
	}
}

// StrictStylistSummaryReport totals of strict stylist summaries by name.
type StrictStylistSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictStylistSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictStylistSummaryReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildStrictStylistSummaryReport(title string, items []*StrictStylistSummary, clockValue clock.Clock) *StrictStylistSummaryReport {
	groups := collections.GroupBy(items, func(entry *StrictStylistSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictStylistSummary) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictStylistSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictStylistSummaryManager moves strict stylist summaries through their life cycle and keeps a journal of
// what it did.
type StrictStylistSummaryManager struct {
	Store     StrictStylistSummaryStore
	Validator *StrictStylistSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictStylistSummaryEngine
}

func (s *StrictStylistSummaryManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictStylistSummaryManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict stylist summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictStylistSummaryStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StrictStylistSummaryManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict stylist summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictStylistSummaryStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StrictStylistSummaryManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict stylist summary %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictStylistSummaryManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewStrictStylistSummaryManager(store StrictStylistSummaryStore, clockValue clock.Clock) *StrictStylistSummaryManager {
	return &StrictStylistSummaryManager{
		Store:     store,
		Validator: DefaultStrictStylistSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictStylistSummaryEngine(),
	}
}

func StrictStylistSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyStrictStylistSummary names the band a strict stylist summary score falls in.
func ClassifyStrictStylistSummary(score float64) string {
	if score < 22.6 {
		return "elevated"
	}
	if score < 24.5 {
		return "critical"
	}
	if score < 89.7 {
		return "watch"
	}
	if score < 96.3 {
		return "minimal"
	}
	return "low"
}

func StrictStylistSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeStrictStylistSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
