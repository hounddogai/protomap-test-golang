package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistTargetStatus where a stylist target is in its life cycle.
type StylistTargetStatus string

const (
	StylistTargetStatusNew     StylistTargetStatus = "new"
	StylistTargetStatusQueued  StylistTargetStatus = "queued"
	StylistTargetStatusRunning StylistTargetStatus = "running"
	StylistTargetStatusDone    StylistTargetStatus = "done"
	StylistTargetStatusFailed  StylistTargetStatus = "failed"
)

// StylistTarget is a stylist target. Its code is unique within a tenant.
type StylistTarget struct {
	Code      string
	Label     string
	Ratio     float64
	Minimum   float64
	TaxCode   string
	Priority  int
	Segment   string
	Threshold float64
	Budget    float64
	Status    StylistTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistTarget) IsTerminal() bool {
	switch s.Status {
	case StylistTargetStatusFailed:
		return true
	}
	return false
}

func (s *StylistTarget) CanMoveTo(next StylistTargetStatus) bool {
	switch s.Status {
	case StylistTargetStatusNew:
		return next == StylistTargetStatusDone
	case StylistTargetStatusQueued:
		return next == StylistTargetStatusDone || next == StylistTargetStatusFailed
	case StylistTargetStatusRunning:
		return next == StylistTargetStatusDone || next == StylistTargetStatusFailed
	case StylistTargetStatusDone:
		return next == StylistTargetStatusFailed
	}
	return false
}

func (s *StylistTarget) MoveTo(next StylistTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistTarget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist target", s.Code)
}

func (s *StylistTarget) ProjectedValue() float64 {
	return math.Round((s.Ratio+s.Threshold)*100) / 100
}

func (s *StylistTarget) Copy() *StylistTarget {
	return &StylistTarget{
		Code:      s.Code,
		Label:     s.Label,
		Ratio:     s.Ratio,
		Minimum:   s.Minimum,
		TaxCode:   s.TaxCode,
		Priority:  s.Priority,
		Segment:   s.Segment,
		Threshold: s.Threshold,
		Budget:    s.Budget,
		Status:    s.Status,
	}
}

func (s *StylistTarget) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStylistTarget starts a stylist target in status new.
func NewStylistTarget(code string, label string) *StylistTarget {
	return &StylistTarget{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		Minimum:   0.0,
		TaxCode:   "",
		Priority:  0,
		Segment:   "",
		Threshold: 0.0,
		Budget:    0.0,
		Status:    StylistTargetStatusNew,
	}
}

// StylistTargetRule is a rule a stylist target must pass. Check returns its problems, or none.
type StylistTargetRule interface {
	Check(item *StylistTarget) []string
}

type StylistTargetRequiredLabelRule struct {
	Message string
}

var _ StylistTargetRule = (*StylistTargetRequiredLabelRule)(nil)

func (s *StylistTargetRequiredLabelRule) Check(item *StylistTarget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistTargetCodeLengthRule struct {
	MaxLength int
}

var _ StylistTargetRule = (*StylistTargetCodeLengthRule)(nil)

func (s *StylistTargetCodeLengthRule) Check(item *StylistTarget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistTargetCodePrefixRule struct {
	Prefix string
}

var _ StylistTargetRule = (*StylistTargetCodePrefixRule)(nil)

func (s *StylistTargetCodePrefixRule) Check(item *StylistTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistTargetRequiredCodeRule struct {
	Message string
}

var _ StylistTargetRule = (*StylistTargetRequiredCodeRule)(nil)

func (s *StylistTargetRequiredCodeRule) Check(item *StylistTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistTargetSegmentLengthRule struct {
	MaxLength int
}

var _ StylistTargetRule = (*StylistTargetSegmentLengthRule)(nil)

func (s *StylistTargetSegmentLengthRule) Check(item *StylistTarget) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistTargetPriorityRangeRule struct {
	Min int
	Max int
}

var _ StylistTargetRule = (*StylistTargetPriorityRangeRule)(nil)

func (s *StylistTargetPriorityRangeRule) Check(item *StylistTarget) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StylistTargetValidator runs every rule of a stylist target.
type StylistTargetValidator struct {
	Rules []StylistTargetRule
}

func (s *StylistTargetValidator) Validate(item *StylistTarget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistTargetValidator) RequireValid(item *StylistTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistTargetValidator) ValidateAll(items []*StylistTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistTargetValidator() *StylistTargetValidator {
	return &StylistTargetValidator{
		Rules: []StylistTargetRule{
			&StylistTargetRequiredLabelRule{Message: "stylist target needs this field"},
			&StylistTargetCodeLengthRule{MaxLength: 120},
			&StylistTargetCodePrefixRule{Prefix: "ACM"},
			&StylistTargetRequiredCodeRule{Message: "stylist target needs an entry"},
			&StylistTargetSegmentLengthRule{MaxLength: 120},
			&StylistTargetPriorityRangeRule{Min: 16, Max: 32},
		},
	}
}

// StylistTargetStore keeps stylist targets by code.
type StylistTargetStore interface {
	Find(code string) (*StylistTarget, bool)
	Save(item *StylistTarget)
	Remove(code string) bool
	List() []*StylistTarget
}

// MemoryStylistTargetStore keeps records in memory, in the order they were first saved.
type MemoryStylistTargetStore struct {
	Items map[string]*StylistTarget
	Order []string
}

var _ StylistTargetStore = (*MemoryStylistTargetStore)(nil)

func (m *MemoryStylistTargetStore) Find(code string) (*StylistTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistTargetStore) Save(item *StylistTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistTargetStore) Remove(code string) bool {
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

func (m *MemoryStylistTargetStore) List() []*StylistTarget {
	out := []*StylistTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistTargetStore() StylistTargetStore {
	return &MemoryStylistTargetStore{Items: map[string]*StylistTarget{}, Order: []string{}}
}

// CachedStylistTargetStore serves reads from a short-lived cache in front of another store.
type CachedStylistTargetStore struct {
	Inner  StylistTargetStore
	Cache  *cache.TTLCache[*StylistTarget]
	Hits   int
	Misses int
}

var _ StylistTargetStore = (*CachedStylistTargetStore)(nil)

func (c *CachedStylistTargetStore) Find(code string) (*StylistTarget, bool) {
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

func (c *CachedStylistTargetStore) Save(item *StylistTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistTargetStore) List() []*StylistTarget {
	return c.Inner.List()
}

func NewCachedStylistTargetStore(inner StylistTargetStore, ttl int, clockValue clock.Clock) StylistTargetStore {
	return &CachedStylistTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistTargetQuery selects stylist targets. Empty fields match all.
type StylistTargetQuery struct {
	Segment      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *StylistTargetQuery) Matches(item *StylistTarget) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistTargetQuery) Apply(items []*StylistTarget) []*StylistTarget {
	matched := collections.Filter(items, func(candidate *StylistTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistTargets(store StylistTargetStore, query *StylistTargetQuery) []*StylistTarget {
	return query.Apply(store.List())
}

// StylistTargetAdjuster is one step of the stylist target calculation.
type StylistTargetAdjuster interface {
	Describe() string
	Adjust(item *StylistTarget, value float64) float64
}

type FlaggedStylistTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistTargetAdjuster = (*FlaggedStylistTargetAdjuster)(nil)

func (f *FlaggedStylistTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistTargetAdjuster) Adjust(item *StylistTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumStylistTargetAdjuster struct {
	Minimum float64
}

var _ StylistTargetAdjuster = (*MinimumStylistTargetAdjuster)(nil)

func (m *MinimumStylistTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistTargetAdjuster) Adjust(item *StylistTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type StylistTargetThresholdOffsetAdjuster struct {
	Weight float64
}

var _ StylistTargetAdjuster = (*StylistTargetThresholdOffsetAdjuster)(nil)

func (s *StylistTargetThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *StylistTargetThresholdOffsetAdjuster) Adjust(item *StylistTarget, value float64) float64 {
	return value + item.Threshold*s.Weight
}

// StylistTargetEngine runs the stylist target steps in order and keeps a trace of each.
type StylistTargetEngine struct {
	Steps   []StylistTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistTargetEngine) Evaluate(item *StylistTarget) float64 {
	current := item.ProjectedValue()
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

func (s *StylistTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistTargetEngine) EvaluateAll(items []*StylistTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistTargetEngine(flagsValue *flags.Registry) *StylistTargetEngine {
	return &StylistTargetEngine{
		Steps: []StylistTargetAdjuster{
			&FlaggedStylistTargetAdjuster{Flags: flagsValue, Flag: "stylist-target-weighted", Percent: -0.6},
			&MinimumStylistTargetAdjuster{Minimum: 30.6},
			&StylistTargetThresholdOffsetAdjuster{Weight: 1.89},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 6644.6,
	}
}

// StylistTargetReport totals of stylist targets by segment.
type StylistTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistTargetReport) Render() string {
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

func BuildStylistTargetReport(title string, items []*StylistTarget, clockValue clock.Clock) *StylistTargetReport {
	groups := collections.GroupBy(items, func(entry *StylistTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistTarget) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistTargetWorkflow moves stylist targets through their life cycle and keeps a journal of what it did.
type StylistTargetWorkflow struct {
	Store     StylistTargetStore
	Validator *StylistTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistTargetEngine
}

func (s *StylistTargetWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistTargetWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist target %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistTargetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *StylistTargetWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist target %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistTargetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *StylistTargetWorkflow) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist target %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistTargetWorkflow) Sweep(cutoff int) int {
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

func NewStylistTargetWorkflow(store StylistTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *StylistTargetWorkflow {
	return &StylistTargetWorkflow{
		Store:     store,
		Validator: DefaultStylistTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistTargetEngine(flagsValue),
	}
}

func StylistTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// StylistTargetBudgetFit counts how many amounts fit in a budget of 89035.0, in order.
func StylistTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89035.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyStylistTarget names the band a stylist target score falls in.
func ClassifyStylistTarget(score float64) string {
	if score < 41.3 {
		return "critical"
	}
	if score < 66.9 {
		return "high"
	}
	if score < 75.4 {
		return "elevated"
	}
	return "ok"
}

func StylistTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
