package group

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAislePreferenceStatus where a endless aisle preference is in its life cycle.
type EndlessAislePreferenceStatus string

const (
	EndlessAislePreferenceStatusOpen     EndlessAislePreferenceStatus = "open"
	EndlessAislePreferenceStatusInReview EndlessAislePreferenceStatus = "in_review"
	EndlessAislePreferenceStatusResolved EndlessAislePreferenceStatus = "resolved"
	EndlessAislePreferenceStatusReopened EndlessAislePreferenceStatus = "reopened"
	EndlessAislePreferenceStatusArchived EndlessAislePreferenceStatus = "archived"
)

// EndlessAislePreference is the record of a endless aisle preference and its current status.
type EndlessAislePreference struct {
	Code        string
	Title       string
	Rate        float64
	Sequence    int
	Maximum     float64
	Phone       string
	Description string
	Source      string
	ExternalRef string
	Status      EndlessAislePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAislePreference) IsTerminal() bool {
	switch e.Status {
	case EndlessAislePreferenceStatusArchived:
		return true
	}
	return false
}

func (e *EndlessAislePreference) CanMoveTo(next EndlessAislePreferenceStatus) bool {
	switch e.Status {
	case EndlessAislePreferenceStatusOpen:
		switch next {
		case EndlessAislePreferenceStatusReopened:
			return true
		}
		return false
	case EndlessAislePreferenceStatusInReview:
		switch next {
		case EndlessAislePreferenceStatusResolved, EndlessAislePreferenceStatusReopened:
			return true
		}
		return false
	case EndlessAislePreferenceStatusResolved:
		return next == EndlessAislePreferenceStatusReopened || next == EndlessAislePreferenceStatusArchived
	case EndlessAislePreferenceStatusReopened:
		switch next {
		case EndlessAislePreferenceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAislePreference) MoveTo(next EndlessAislePreferenceStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle preference %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAislePreference) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle preference", e.Code)
}

func (e *EndlessAislePreference) ProjectedLoad() float64 {
	return math.Round(e.Rate*float64(e.Sequence)*100) / 100
}

func (e *EndlessAislePreference) Copy() *EndlessAislePreference {
	return &EndlessAislePreference{
		Code:        e.Code,
		Title:       e.Title,
		Rate:        e.Rate,
		Sequence:    e.Sequence,
		Maximum:     e.Maximum,
		Phone:       e.Phone,
		Description: e.Description,
		Source:      e.Source,
		ExternalRef: e.ExternalRef,
		Status:      e.Status,
	}
}

func (e *EndlessAislePreference) GroupKey() string {
	return text.Normalize(e.Source)
}

// NewEndlessAislePreference starts a endless aisle preference in status open.
func NewEndlessAislePreference(code string, title string) *EndlessAislePreference {
	return &EndlessAislePreference{
		Code:        code,
		Title:       title,
		Rate:        0.0,
		Sequence:    0,
		Maximum:     0.0,
		Phone:       "",
		Description: "",
		Source:      "",
		ExternalRef: "",
		Status:      EndlessAislePreferenceStatusOpen,
	}
}

// EndlessAislePreferenceRule is a rule a endless aisle preference must pass. Check returns its problems, or
// none.
type EndlessAislePreferenceRule interface {
	Check(item *EndlessAislePreference) []string
}

type EndlessAislePreferenceTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAislePreferenceRule = (*EndlessAislePreferenceTitleLengthRule)(nil)

func (e *EndlessAislePreferenceTitleLengthRule) Check(item *EndlessAislePreference) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAislePreferenceCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAislePreferenceRule = (*EndlessAislePreferenceCodeLengthRule)(nil)

func (e *EndlessAislePreferenceCodeLengthRule) Check(item *EndlessAislePreference) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAislePreferenceDescriptionLengthRule struct {
	MaxLength int
}

var _ EndlessAislePreferenceRule = (*EndlessAislePreferenceDescriptionLengthRule)(nil)

func (e *EndlessAislePreferenceDescriptionLengthRule) Check(item *EndlessAislePreference) []string {
	size := len(item.Description)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAislePreferenceMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAislePreferenceRule = (*EndlessAislePreferenceMaximumRangeRule)(nil)

func (e *EndlessAislePreferenceMaximumRangeRule) Check(item *EndlessAislePreference) []string {
	value := item.Maximum
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAislePreferenceRequiredDescriptionRule struct {
	Message string
}

var _ EndlessAislePreferenceRule = (*EndlessAislePreferenceRequiredDescriptionRule)(nil)

func (e *EndlessAislePreferenceRequiredDescriptionRule) Check(item *EndlessAislePreference) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// EndlessAislePreferenceValidator runs every rule of a endless aisle preference.
type EndlessAislePreferenceValidator struct {
	Rules []EndlessAislePreferenceRule
}

func (e *EndlessAislePreferenceValidator) Validate(item *EndlessAislePreference) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAislePreferenceValidator) RequireValid(item *EndlessAislePreference) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAislePreferenceValidator) ValidateAll(items []*EndlessAislePreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAislePreferenceValidator() *EndlessAislePreferenceValidator {
	return &EndlessAislePreferenceValidator{
		Rules: []EndlessAislePreferenceRule{
			&EndlessAislePreferenceTitleLengthRule{MaxLength: 64},
			&EndlessAislePreferenceCodeLengthRule{MaxLength: 3600},
			&EndlessAislePreferenceDescriptionLengthRule{MaxLength: 80},
			&EndlessAislePreferenceMaximumRangeRule{Min: 2.3, Max: 3773.3},
			&EndlessAislePreferenceRequiredDescriptionRule{Message: "endless aisle preference needs an entry"},
		},
	}
}

// EndlessAislePreferenceStore keeps endless aisle preferences by code.
type EndlessAislePreferenceStore interface {
	Find(code string) (*EndlessAislePreference, bool)
	Save(item *EndlessAislePreference)
	Remove(code string) bool
	List() []*EndlessAislePreference
}

// MemoryEndlessAislePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAislePreferenceStore struct {
	Items map[string]*EndlessAislePreference
	Order []string
}

var _ EndlessAislePreferenceStore = (*MemoryEndlessAislePreferenceStore)(nil)

func (m *MemoryEndlessAislePreferenceStore) Find(code string) (*EndlessAislePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAislePreferenceStore) Save(item *EndlessAislePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAislePreferenceStore) Remove(code string) bool {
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

func (m *MemoryEndlessAislePreferenceStore) List() []*EndlessAislePreference {
	out := []*EndlessAislePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAislePreferenceStore() EndlessAislePreferenceStore {
	return &MemoryEndlessAislePreferenceStore{Items: map[string]*EndlessAislePreference{}, Order: []string{}}
}

// CachedEndlessAislePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAislePreferenceStore struct {
	Inner  EndlessAislePreferenceStore
	Cache  *cache.TTLCache[*EndlessAislePreference]
	Hits   int
	Misses int
}

var _ EndlessAislePreferenceStore = (*CachedEndlessAislePreferenceStore)(nil)

func (c *CachedEndlessAislePreferenceStore) Find(code string) (*EndlessAislePreference, bool) {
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

func (c *CachedEndlessAislePreferenceStore) Save(item *EndlessAislePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAislePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAislePreferenceStore) List() []*EndlessAislePreference {
	return c.Inner.List()
}

func NewCachedEndlessAislePreferenceStore(inner EndlessAislePreferenceStore, ttl int, clockValue clock.Clock) EndlessAislePreferenceStore {
	return &CachedEndlessAislePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAislePreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAislePreferenceQuery selects endless aisle preferences. Empty fields match all.
type EndlessAislePreferenceQuery struct {
	Source   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (e *EndlessAislePreferenceQuery) Matches(item *EndlessAislePreference) bool {
	if e.Source != "" && text.Normalize(item.Source) != text.Normalize(e.Source) {
		return false
	}
	if item.Rate < e.MinRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAislePreferenceQuery) Apply(items []*EndlessAislePreference) []*EndlessAislePreference {
	matched := collections.Filter(items, func(candidate *EndlessAislePreference) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAislePreferences(store EndlessAislePreferenceStore, query *EndlessAislePreferenceQuery) []*EndlessAislePreference {
	return query.Apply(store.List())
}

// EndlessAislePreferenceStep is one step of the endless aisle preference calculation.
type EndlessAislePreferenceStep interface {
	Describe() string
	Adjust(item *EndlessAislePreference, value float64) float64
}

type PercentEndlessAislePreferenceAdjuster struct {
	Percent float64
}

var _ EndlessAislePreferenceStep = (*PercentEndlessAislePreferenceAdjuster)(nil)

func (p *PercentEndlessAislePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAislePreferenceAdjuster) Adjust(item *EndlessAislePreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type EndlessAislePreferenceRateOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAislePreferenceStep = (*EndlessAislePreferenceRateOffsetAdjuster)(nil)

func (e *EndlessAislePreferenceRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", e.Weight)
}

func (e *EndlessAislePreferenceRateOffsetAdjuster) Adjust(item *EndlessAislePreference, value float64) float64 {
	return value + item.Rate*e.Weight
}

type SourceEndlessAislePreferenceAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAislePreferenceStep = (*SourceEndlessAislePreferenceAdjuster)(nil)

func (s *SourceEndlessAislePreferenceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceEndlessAislePreferenceAdjuster) Adjust(item *EndlessAislePreference, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapEndlessAislePreferenceAdjuster struct {
	Cap float64
}

var _ EndlessAislePreferenceStep = (*CapEndlessAislePreferenceAdjuster)(nil)

func (c *CapEndlessAislePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAislePreferenceAdjuster) Adjust(item *EndlessAislePreference, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedEndlessAislePreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAislePreferenceStep = (*FlaggedEndlessAislePreferenceAdjuster)(nil)

func (f *FlaggedEndlessAislePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAislePreferenceAdjuster) Adjust(item *EndlessAislePreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// EndlessAislePreferenceEngine runs the endless aisle preference steps in order and keeps a trace of each.
type EndlessAislePreferenceEngine struct {
	Steps   []EndlessAislePreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAislePreferenceEngine) Compute(item *EndlessAislePreference) float64 {
	current := item.ProjectedLoad()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAislePreferenceEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAislePreferenceEngine) EvaluateAll(items []*EndlessAislePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAislePreferenceEngine(flagsValue *flags.Registry) *EndlessAislePreferenceEngine {
	return &EndlessAislePreferenceEngine{
		Steps: []EndlessAislePreferenceStep{
			&PercentEndlessAislePreferenceAdjuster{Percent: -14.7},
			&EndlessAislePreferenceRateOffsetAdjuster{Weight: 0.72},
			&SourceEndlessAislePreferenceAdjuster{Factors: map[string]float64{"north": 0.71, "online": 0.83}},
			&CapEndlessAislePreferenceAdjuster{Cap: 39874.0},
			&FlaggedEndlessAislePreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-preference-lenient",
				Percent: -5.7,
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 98097.4,
	}
}

// EndlessAislePreferenceDesk moves endless aisle preferences through their life cycle and keeps a journal of
// what it did.
type EndlessAislePreferenceDesk struct {
	Store     EndlessAislePreferenceStore
	Validator *EndlessAislePreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAislePreferenceEngine
}

func (e *EndlessAislePreferenceDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAislePreferenceDesk) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle preference %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAislePreferenceStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (e *EndlessAislePreferenceDesk) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle preference %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAislePreferenceStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (e *EndlessAislePreferenceDesk) Evaluate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle preference %v not found", code)
	}
	result := e.Engine.Compute(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAislePreferenceDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAislePreferenceDesk(store EndlessAislePreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAislePreferenceDesk {
	return &EndlessAislePreferenceDesk{
		Store:     store,
		Validator: DefaultEndlessAislePreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAislePreferenceEngine(flagsValue),
	}
}

// ProbeEndlessAislePreference runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAislePreference() int {
	policy := retry.DefaultPolicy("endless-aisle-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func EndlessAislePreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyEndlessAislePreference names the band a endless aisle preference score falls in.
func ClassifyEndlessAislePreference(score float64) string {
	if score < 21.3 {
		return "medium"
	}
	if score < 23.3 {
		return "watch"
	}
	if score < 42.9 {
		return "elevated"
	}
	if score < 92.3 {
		return "high"
	}
	return "minimal"
}
