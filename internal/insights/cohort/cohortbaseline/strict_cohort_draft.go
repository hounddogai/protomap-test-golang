package cohortbaseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictCohortDraftStatus where a strict cohort draft is in its life cycle.
type StrictCohortDraftStatus string

const (
	StrictCohortDraftStatusCreated   StrictCohortDraftStatus = "created"
	StrictCohortDraftStatusValidated StrictCohortDraftStatus = "validated"
	StrictCohortDraftStatusPublished StrictCohortDraftStatus = "published"
	StrictCohortDraftStatusRetired   StrictCohortDraftStatus = "retired"
)

// StrictCohortDraft is the record of a strict cohort draft and its current status.
type StrictCohortDraft struct {
	Code      string
	Label     string
	Cost      float64
	Priority  int
	Sequence  int
	ShelfCode string
	Maximum   float64
	Locale    string
	Status    StrictCohortDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCohortDraft) IsTerminal() bool {
	switch s.Status {
	case StrictCohortDraftStatusRetired:
		return true
	}
	return false
}

func (s *StrictCohortDraft) CanMoveTo(next StrictCohortDraftStatus) bool {
	switch s.Status {
	case StrictCohortDraftStatusCreated:
		switch next {
		case StrictCohortDraftStatusValidated, StrictCohortDraftStatusRetired:
			return true
		}
		return false
	case StrictCohortDraftStatusValidated:
		switch next {
		case StrictCohortDraftStatusPublished, StrictCohortDraftStatusRetired:
			return true
		}
		return false
	case StrictCohortDraftStatusPublished:
		switch next {
		case StrictCohortDraftStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictCohortDraft) MoveTo(next StrictCohortDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict cohort draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictCohortDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict cohort draft", s.Code)
}

func (s *StrictCohortDraft) AdjustedVolume() float64 {
	return math.Round(float64(s.Sequence)*s.Maximum*100) / 100
}

func (s *StrictCohortDraft) Copy() *StrictCohortDraft {
	return &StrictCohortDraft{
		Code:      s.Code,
		Label:     s.Label,
		Cost:      s.Cost,
		Priority:  s.Priority,
		Sequence:  s.Sequence,
		ShelfCode: s.ShelfCode,
		Maximum:   s.Maximum,
		Locale:    s.Locale,
		Status:    s.Status,
	}
}

func (s *StrictCohortDraft) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStrictCohortDraft starts a strict cohort draft in status created.
func NewStrictCohortDraft(code string, label string) *StrictCohortDraft {
	return &StrictCohortDraft{
		Code:      code,
		Label:     label,
		Cost:      0.0,
		Priority:  0,
		Sequence:  0,
		ShelfCode: "",
		Maximum:   0.0,
		Locale:    "",
		Status:    StrictCohortDraftStatusCreated,
	}
}

// StrictCohortDraftRule is a rule a strict cohort draft must pass. Check returns its problems, or none.
type StrictCohortDraftRule interface {
	Check(item *StrictCohortDraft) []string
}

type StrictCohortDraftShelfCodeLengthRule struct {
	MaxLength int
}

var _ StrictCohortDraftRule = (*StrictCohortDraftShelfCodeLengthRule)(nil)

func (s *StrictCohortDraftShelfCodeLengthRule) Check(item *StrictCohortDraft) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictCohortDraftPriorityRangeRule struct {
	Min int
	Max int
}

var _ StrictCohortDraftRule = (*StrictCohortDraftPriorityRangeRule)(nil)

func (s *StrictCohortDraftPriorityRangeRule) Check(item *StrictCohortDraft) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictCohortDraftSequenceRangeRule struct {
	Min int
	Max int
}

var _ StrictCohortDraftRule = (*StrictCohortDraftSequenceRangeRule)(nil)

func (s *StrictCohortDraftSequenceRangeRule) Check(item *StrictCohortDraft) []string {
	value := item.Sequence
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictCohortDraftMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ StrictCohortDraftRule = (*StrictCohortDraftMaximumRangeRule)(nil)

func (s *StrictCohortDraftMaximumRangeRule) Check(item *StrictCohortDraft) []string {
	value := item.Maximum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, s.Max))
	}
	return problems
}

// StrictCohortDraftValidator runs every rule of a strict cohort draft.
type StrictCohortDraftValidator struct {
	Rules []StrictCohortDraftRule
}

func (s *StrictCohortDraftValidator) Validate(item *StrictCohortDraft) []string {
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

func (s *StrictCohortDraftValidator) RequireValid(item *StrictCohortDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictCohortDraftValidator) ValidateAll(items []*StrictCohortDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictCohortDraftValidator() *StrictCohortDraftValidator {
	return &StrictCohortDraftValidator{
		Rules: []StrictCohortDraftRule{
			&StrictCohortDraftShelfCodeLengthRule{MaxLength: 80},
			&StrictCohortDraftPriorityRangeRule{Min: 32, Max: 120},
			&StrictCohortDraftSequenceRangeRule{Min: 255, Max: 86400},
			&StrictCohortDraftMaximumRangeRule{Min: 2.1, Max: 3657.2},
		},
	}
}

// StrictCohortDraftStore keeps strict cohort drafts by code.
type StrictCohortDraftStore interface {
	Find(code string) (*StrictCohortDraft, bool)
	Save(item *StrictCohortDraft)
	Remove(code string) bool
	List() []*StrictCohortDraft
}

// MemoryStrictCohortDraftStore keeps records in memory, in the order they were first saved.
type MemoryStrictCohortDraftStore struct {
	Items map[string]*StrictCohortDraft
	Order []string
}

var _ StrictCohortDraftStore = (*MemoryStrictCohortDraftStore)(nil)

func (m *MemoryStrictCohortDraftStore) Find(code string) (*StrictCohortDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictCohortDraftStore) Save(item *StrictCohortDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictCohortDraftStore) Remove(code string) bool {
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

func (m *MemoryStrictCohortDraftStore) List() []*StrictCohortDraft {
	out := []*StrictCohortDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictCohortDraftStore() StrictCohortDraftStore {
	return &MemoryStrictCohortDraftStore{Items: map[string]*StrictCohortDraft{}, Order: []string{}}
}

// CachedStrictCohortDraftStore serves reads from a short-lived cache in front of another store.
type CachedStrictCohortDraftStore struct {
	Inner  StrictCohortDraftStore
	Cache  *cache.TTLCache[*StrictCohortDraft]
	Hits   int
	Misses int
}

var _ StrictCohortDraftStore = (*CachedStrictCohortDraftStore)(nil)

func (c *CachedStrictCohortDraftStore) Find(code string) (*StrictCohortDraft, bool) {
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

func (c *CachedStrictCohortDraftStore) Save(item *StrictCohortDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictCohortDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictCohortDraftStore) List() []*StrictCohortDraft {
	return c.Inner.List()
}

func NewCachedStrictCohortDraftStore(inner StrictCohortDraftStore, ttl int, clockValue clock.Clock) StrictCohortDraftStore {
	return &CachedStrictCohortDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictCohortDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictCohortDraftQuery selects strict cohort drafts. Empty fields match all.
type StrictCohortDraftQuery struct {
	Locale   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *StrictCohortDraftQuery) Matches(item *StrictCohortDraft) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictCohortDraftQuery) Apply(items []*StrictCohortDraft) []*StrictCohortDraft {
	matched := collections.Filter(items, func(candidate *StrictCohortDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictCohortDrafts(store StrictCohortDraftStore, query *StrictCohortDraftQuery) []*StrictCohortDraft {
	return query.Apply(store.List())
}

// StrictCohortDraftFactor is one step of the strict cohort draft calculation.
type StrictCohortDraftFactor interface {
	Describe() string
	Adjust(item *StrictCohortDraft, value float64) float64
}

type MinimumStrictCohortDraftAdjuster struct {
	Minimum float64
}

var _ StrictCohortDraftFactor = (*MinimumStrictCohortDraftAdjuster)(nil)

func (m *MinimumStrictCohortDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictCohortDraftAdjuster) Adjust(item *StrictCohortDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredStrictCohortDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictCohortDraftFactor = (*TieredStrictCohortDraftAdjuster)(nil)

func (tscda *TieredStrictCohortDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscda.Bounds))
}

func (tscda *TieredStrictCohortDraftAdjuster) Adjust(item *StrictCohortDraft, value float64) float64 {
	for index := range len(tscda.Bounds) {
		if value <= tscda.Bounds[index] && index < len(tscda.Rates) {
			return value * tscda.Rates[index]
		}
	}
	return value
}

type PercentStrictCohortDraftAdjuster struct {
	Percent float64
}

var _ StrictCohortDraftFactor = (*PercentStrictCohortDraftAdjuster)(nil)

func (p *PercentStrictCohortDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictCohortDraftAdjuster) Adjust(item *StrictCohortDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StrictCohortDraftEngine runs the strict cohort draft steps in order and keeps a trace of each.
type StrictCohortDraftEngine struct {
	Steps   []StrictCohortDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictCohortDraftEngine) Compute(item *StrictCohortDraft) float64 {
	current := item.AdjustedVolume()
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

func (s *StrictCohortDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictCohortDraftEngine) EvaluateAll(items []*StrictCohortDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictCohortDraftEngine() *StrictCohortDraftEngine {
	return &StrictCohortDraftEngine{
		Steps: []StrictCohortDraftFactor{
			&MinimumStrictCohortDraftAdjuster{Minimum: 13.9},
			&TieredStrictCohortDraftAdjuster{
				Bounds: []float64{1148.0, 5123.0, 9926.0},
				Rates:  []float64{1.14, 1.0, 0.86},
			},
			&PercentStrictCohortDraftAdjuster{Percent: 23.1},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 26556.0,
	}
}

// StrictCohortDraftService moves strict cohort drafts through their life cycle and keeps a journal of what it
// did.
type StrictCohortDraftService struct {
	Store     StrictCohortDraftStore
	Validator *StrictCohortDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictCohortDraftEngine
}

func (s *StrictCohortDraftService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictCohortDraftService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict cohort draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictCohortDraftStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StrictCohortDraftService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict cohort draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictCohortDraftStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StrictCohortDraftService) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict cohort draft %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictCohortDraftService) Scan(cutoff int) int {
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

func NewStrictCohortDraftService(store StrictCohortDraftStore, clockValue clock.Clock) *StrictCohortDraftService {
	return &StrictCohortDraftService{
		Store:     store,
		Validator: DefaultStrictCohortDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictCohortDraftEngine(),
	}
}

// ProbeStrictCohortDraft runs the default retry policy against a probe that succeeds late.
func ProbeStrictCohortDraft() int {
	policy := retry.DefaultPolicy("strict-cohort-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictCohortDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
