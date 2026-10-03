package baseline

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

// StrictForecastRunProposalStatus where a strict forecast run proposal is in its life cycle.
type StrictForecastRunProposalStatus string

const (
	StrictForecastRunProposalStatusIdle     StrictForecastRunProposalStatus = "idle"
	StrictForecastRunProposalStatusWarming  StrictForecastRunProposalStatus = "warming"
	StrictForecastRunProposalStatusReady    StrictForecastRunProposalStatus = "ready"
	StrictForecastRunProposalStatusDraining StrictForecastRunProposalStatus = "draining"
	StrictForecastRunProposalStatusStopped  StrictForecastRunProposalStatus = "stopped"
)

// StrictForecastRunProposal is the record of a strict forecast run proposal and its current status.
type StrictForecastRunProposal struct {
	Code     string
	Title    string
	Segment  string
	Brand    string
	Name     string
	Channel  string
	Quantity int
	Status   StrictForecastRunProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictForecastRunProposal) IsTerminal() bool {
	switch s.Status {
	case StrictForecastRunProposalStatusStopped:
		return true
	}
	return false
}

func (s *StrictForecastRunProposal) CanMoveTo(next StrictForecastRunProposalStatus) bool {
	switch s.Status {
	case StrictForecastRunProposalStatusIdle:
		switch next {
		case StrictForecastRunProposalStatusReady:
			return true
		}
		return false
	case StrictForecastRunProposalStatusWarming:
		switch next {
		case StrictForecastRunProposalStatusReady, StrictForecastRunProposalStatusDraining:
			return true
		}
		return false
	case StrictForecastRunProposalStatusReady:
		return next == StrictForecastRunProposalStatusDraining || next == StrictForecastRunProposalStatusStopped
	case StrictForecastRunProposalStatusDraining:
		return next == StrictForecastRunProposalStatusStopped
	}
	return false
}

func (s *StrictForecastRunProposal) MoveTo(next StrictForecastRunProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict forecast run proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictForecastRunProposal) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *StrictForecastRunProposal) MeasuredValue() float64 {
	return float64(s.Quantity)
}

func (s *StrictForecastRunProposal) Copy() *StrictForecastRunProposal {
	return &StrictForecastRunProposal{
		Code:     s.Code,
		Title:    s.Title,
		Segment:  s.Segment,
		Brand:    s.Brand,
		Name:     s.Name,
		Channel:  s.Channel,
		Quantity: s.Quantity,
		Status:   s.Status,
	}
}

func (s *StrictForecastRunProposal) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStrictForecastRunProposal starts a strict forecast run proposal in status idle.
func NewStrictForecastRunProposal(code string, title string) *StrictForecastRunProposal {
	return &StrictForecastRunProposal{
		Code:     code,
		Title:    title,
		Segment:  "",
		Brand:    "",
		Name:     "",
		Channel:  "",
		Quantity: 0,
		Status:   StrictForecastRunProposalStatusIdle,
	}
}

// StrictForecastRunProposalRule is a rule a strict forecast run proposal must pass. Check returns its
// problems, or none.
type StrictForecastRunProposalRule interface {
	Check(item *StrictForecastRunProposal) []string
}

type StrictForecastRunProposalRequiredCodeRule struct {
	Message string
}

var _ StrictForecastRunProposalRule = (*StrictForecastRunProposalRequiredCodeRule)(nil)

func (s *StrictForecastRunProposalRequiredCodeRule) Check(item *StrictForecastRunProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictForecastRunProposalTitleLengthRule struct {
	MaxLength int
}

var _ StrictForecastRunProposalRule = (*StrictForecastRunProposalTitleLengthRule)(nil)

func (s *StrictForecastRunProposalTitleLengthRule) Check(item *StrictForecastRunProposal) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictForecastRunProposalRequiredBrandRule struct {
	Message string
}

var _ StrictForecastRunProposalRule = (*StrictForecastRunProposalRequiredBrandRule)(nil)

func (s *StrictForecastRunProposalRequiredBrandRule) Check(item *StrictForecastRunProposal) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictForecastRunProposalRequiredTitleRule struct {
	Message string
}

var _ StrictForecastRunProposalRule = (*StrictForecastRunProposalRequiredTitleRule)(nil)

func (s *StrictForecastRunProposalRequiredTitleRule) Check(item *StrictForecastRunProposal) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StrictForecastRunProposalValidator runs every rule of a strict forecast run proposal.
type StrictForecastRunProposalValidator struct {
	Rules []StrictForecastRunProposalRule
}

func (s *StrictForecastRunProposalValidator) Validate(item *StrictForecastRunProposal) []string {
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

func (s *StrictForecastRunProposalValidator) RequireValid(item *StrictForecastRunProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictForecastRunProposalValidator) ValidateAll(items []*StrictForecastRunProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictForecastRunProposalValidator() *StrictForecastRunProposalValidator {
	return &StrictForecastRunProposalValidator{
		Rules: []StrictForecastRunProposalRule{
			&StrictForecastRunProposalRequiredCodeRule{Message: "strict forecast run proposal needs a value"},
			&StrictForecastRunProposalTitleLengthRule{MaxLength: 80},
			&StrictForecastRunProposalRequiredBrandRule{
				Message: "strict forecast run proposal needs this field",
			},
			&StrictForecastRunProposalRequiredTitleRule{Message: "strict forecast run proposal needs an entry"},
		},
	}
}

// StrictForecastRunProposalStore keeps strict forecast run proposals by code.
type StrictForecastRunProposalStore interface {
	Find(code string) (*StrictForecastRunProposal, bool)
	Save(item *StrictForecastRunProposal)
	Remove(code string) bool
	List() []*StrictForecastRunProposal
}

// MemoryStrictForecastRunProposalStore keeps records in memory, in the order they were first saved.
type MemoryStrictForecastRunProposalStore struct {
	Items map[string]*StrictForecastRunProposal
	Order []string
}

var _ StrictForecastRunProposalStore = (*MemoryStrictForecastRunProposalStore)(nil)

func (m *MemoryStrictForecastRunProposalStore) Find(code string) (*StrictForecastRunProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictForecastRunProposalStore) Save(item *StrictForecastRunProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictForecastRunProposalStore) Remove(code string) bool {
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

func (m *MemoryStrictForecastRunProposalStore) List() []*StrictForecastRunProposal {
	out := []*StrictForecastRunProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictForecastRunProposalStore() StrictForecastRunProposalStore {
	return &MemoryStrictForecastRunProposalStore{
		Items: map[string]*StrictForecastRunProposal{},
		Order: []string{},
	}
}

// CachedStrictForecastRunProposalStore serves reads from a short-lived cache in front of another store.
type CachedStrictForecastRunProposalStore struct {
	Inner  StrictForecastRunProposalStore
	Cache  *cache.TTLCache[*StrictForecastRunProposal]
	Hits   int
	Misses int
}

var _ StrictForecastRunProposalStore = (*CachedStrictForecastRunProposalStore)(nil)

func (c *CachedStrictForecastRunProposalStore) Find(code string) (*StrictForecastRunProposal, bool) {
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

func (c *CachedStrictForecastRunProposalStore) Save(item *StrictForecastRunProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictForecastRunProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictForecastRunProposalStore) List() []*StrictForecastRunProposal {
	return c.Inner.List()
}

func NewCachedStrictForecastRunProposalStore(inner StrictForecastRunProposalStore, ttl int, clockValue clock.Clock) StrictForecastRunProposalStore {
	return &CachedStrictForecastRunProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictForecastRunProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictForecastRunProposalQuery selects strict forecast run proposals. Empty fields match all.
type StrictForecastRunProposalQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *StrictForecastRunProposalQuery) Matches(item *StrictForecastRunProposal) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Quantity < s.MinQuantity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictForecastRunProposalQuery) Apply(items []*StrictForecastRunProposal) []*StrictForecastRunProposal {
	matched := collections.Filter(items, func(candidate *StrictForecastRunProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictForecastRunProposals(store StrictForecastRunProposalStore, query *StrictForecastRunProposalQuery) []*StrictForecastRunProposal {
	return query.Apply(store.List())
}

// StrictForecastRunProposalFactor is one step of the strict forecast run proposal calculation.
type StrictForecastRunProposalFactor interface {
	Describe() string
	Adjust(item *StrictForecastRunProposal, value float64) float64
}

type RoundingStrictForecastRunProposalAdjuster struct {
	Step float64
}

var _ StrictForecastRunProposalFactor = (*RoundingStrictForecastRunProposalAdjuster)(nil)

func (r *RoundingStrictForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictForecastRunProposalAdjuster) Adjust(item *StrictForecastRunProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredStrictForecastRunProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictForecastRunProposalFactor = (*TieredStrictForecastRunProposalAdjuster)(nil)

func (tsfrpa *TieredStrictForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfrpa.Bounds))
}

func (tsfrpa *TieredStrictForecastRunProposalAdjuster) Adjust(item *StrictForecastRunProposal, value float64) float64 {
	for index := range len(tsfrpa.Bounds) {
		if value <= tsfrpa.Bounds[index] && index < len(tsfrpa.Rates) {
			return value * tsfrpa.Rates[index]
		}
	}
	return value
}

type PercentStrictForecastRunProposalAdjuster struct {
	Percent float64
}

var _ StrictForecastRunProposalFactor = (*PercentStrictForecastRunProposalAdjuster)(nil)

func (p *PercentStrictForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictForecastRunProposalAdjuster) Adjust(item *StrictForecastRunProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentStrictForecastRunProposalAdjuster struct {
	Factors map[string]float64
}

var _ StrictForecastRunProposalFactor = (*SegmentStrictForecastRunProposalAdjuster)(nil)

func (s *SegmentStrictForecastRunProposalAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentStrictForecastRunProposalAdjuster) Adjust(item *StrictForecastRunProposal, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumStrictForecastRunProposalAdjuster struct {
	Minimum float64
}

var _ StrictForecastRunProposalFactor = (*MinimumStrictForecastRunProposalAdjuster)(nil)

func (m *MinimumStrictForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictForecastRunProposalAdjuster) Adjust(item *StrictForecastRunProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StrictForecastRunProposalEngine runs the strict forecast run proposal steps in order and keeps a trace of
// each.
type StrictForecastRunProposalEngine struct {
	Steps   []StrictForecastRunProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictForecastRunProposalEngine) Evaluate(item *StrictForecastRunProposal) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictForecastRunProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictForecastRunProposalEngine) EvaluateAll(items []*StrictForecastRunProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictForecastRunProposalEngine() *StrictForecastRunProposalEngine {
	return &StrictForecastRunProposalEngine{
		Steps: []StrictForecastRunProposalFactor{
			&RoundingStrictForecastRunProposalAdjuster{Step: 0.25},
			&TieredStrictForecastRunProposalAdjuster{
				Bounds: []float64{4293.0, 9985.0},
				Rates:  []float64{0.83, 0.94},
			},
			&PercentStrictForecastRunProposalAdjuster{Percent: -18.2},
			&SegmentStrictForecastRunProposalAdjuster{Factors: map[string]float64{"south": 0.98}},
			&MinimumStrictForecastRunProposalAdjuster{Minimum: 7.6},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 88259.3,
	}
}

// StrictForecastRunProposalReport totals of strict forecast run proposals by segment.
type StrictForecastRunProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictForecastRunProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictForecastRunProposalReport) Render() string {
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

func BuildStrictForecastRunProposalReport(title string, items []*StrictForecastRunProposal, clockValue clock.Clock) *StrictForecastRunProposalReport {
	groups := collections.GroupBy(items, func(entry *StrictForecastRunProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictForecastRunProposal) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictForecastRunProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictForecastRunProposalCoordinator moves strict forecast run proposals through their life cycle and keeps
// a journal of what it did.
type StrictForecastRunProposalCoordinator struct {
	Store     StrictForecastRunProposalStore
	Validator *StrictForecastRunProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictForecastRunProposalEngine
}

func (s *StrictForecastRunProposalCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictForecastRunProposalCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict forecast run proposal %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictForecastRunProposalStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *StrictForecastRunProposalCoordinator) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict forecast run proposal %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictForecastRunProposalStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *StrictForecastRunProposalCoordinator) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict forecast run proposal %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictForecastRunProposalCoordinator) Audit(cutoff int) int {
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

func NewStrictForecastRunProposalCoordinator(store StrictForecastRunProposalStore, clockValue clock.Clock) *StrictForecastRunProposalCoordinator {
	return &StrictForecastRunProposalCoordinator{
		Store:     store,
		Validator: DefaultStrictForecastRunProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictForecastRunProposalEngine(),
	}
}

func MergeStrictForecastRunProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func StrictForecastRunProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
