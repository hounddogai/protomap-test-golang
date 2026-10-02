// Package profile holds the cohort profile records of insights's cohort work, and the rules, stores, and
// calculations around them.
package profile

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

// CohortProfileStatus where a cohort profile is in its life cycle.
type CohortProfileStatus string

const (
	CohortProfileStatusCreated   CohortProfileStatus = "created"
	CohortProfileStatusValidated CohortProfileStatus = "validated"
	CohortProfileStatusPublished CohortProfileStatus = "published"
	CohortProfileStatusRetired   CohortProfileStatus = "retired"
)

// CohortProfile is the record of a cohort profile and its current status.
type CohortProfile struct {
	Code       string
	Title      string
	Attempts   int
	Priority   int
	Reviewer   string
	WindowDays int
	Sequence   int
	Aisle      string
	Status     CohortProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortProfile) IsTerminal() bool {
	switch c.Status {
	case CohortProfileStatusRetired:
		return true
	}
	return false
}

func (c *CohortProfile) CanMoveTo(next CohortProfileStatus) bool {
	switch c.Status {
	case CohortProfileStatusCreated:
		return next == CohortProfileStatusPublished || next == CohortProfileStatusRetired
	case CohortProfileStatusValidated:
		return next == CohortProfileStatusRetired
	case CohortProfileStatusPublished:
		switch next {
		case CohortProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortProfile) MoveTo(next CohortProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortProfile) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CohortProfile) AdjustedExposure() float64 {
	return math.Round((float64(c.Sequence)-float64(c.WindowDays))*100) / 100
}

func (c *CohortProfile) Copy() *CohortProfile {
	return &CohortProfile{
		Code:       c.Code,
		Title:      c.Title,
		Attempts:   c.Attempts,
		Priority:   c.Priority,
		Reviewer:   c.Reviewer,
		WindowDays: c.WindowDays,
		Sequence:   c.Sequence,
		Aisle:      c.Aisle,
		Status:     c.Status,
	}
}

func (c *CohortProfile) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCohortProfile starts a cohort profile in status created.
func NewCohortProfile(code string, title string) *CohortProfile {
	return &CohortProfile{
		Code:       code,
		Title:      title,
		Attempts:   0,
		Priority:   0,
		Reviewer:   "",
		WindowDays: 0,
		Sequence:   0,
		Aisle:      "",
		Status:     CohortProfileStatusCreated,
	}
}

// CohortProfileRule is a rule a cohort profile must pass. Check returns its problems, or none.
type CohortProfileRule interface {
	Check(item *CohortProfile) []string
}

type CohortProfileSequenceRangeRule struct {
	Min int
	Max int
}

var _ CohortProfileRule = (*CohortProfileSequenceRangeRule)(nil)

func (c *CohortProfileSequenceRangeRule) Check(item *CohortProfile) []string {
	value := item.Sequence
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortProfileReviewerLengthRule struct {
	MaxLength int
}

var _ CohortProfileRule = (*CohortProfileReviewerLengthRule)(nil)

func (c *CohortProfileReviewerLengthRule) Check(item *CohortProfile) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortProfileRequiredAisleRule struct {
	Message string
}

var _ CohortProfileRule = (*CohortProfileRequiredAisleRule)(nil)

func (c *CohortProfileRequiredAisleRule) Check(item *CohortProfile) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortProfilePriorityRangeRule struct {
	Min int
	Max int
}

var _ CohortProfileRule = (*CohortProfilePriorityRangeRule)(nil)

func (c *CohortProfilePriorityRangeRule) Check(item *CohortProfile) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

type CohortProfileRequiredTitleRule struct {
	Message string
}

var _ CohortProfileRule = (*CohortProfileRequiredTitleRule)(nil)

func (c *CohortProfileRequiredTitleRule) Check(item *CohortProfile) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortProfileAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CohortProfileRule = (*CohortProfileAttemptsRangeRule)(nil)

func (c *CohortProfileAttemptsRangeRule) Check(item *CohortProfile) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CohortProfileValidator runs every rule of a cohort profile.
type CohortProfileValidator struct {
	Rules []CohortProfileRule
}

func (c *CohortProfileValidator) Validate(item *CohortProfile) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortProfileValidator) RequireValid(item *CohortProfile) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortProfileValidator) ValidateAll(items []*CohortProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortProfileValidator() *CohortProfileValidator {
	return &CohortProfileValidator{
		Rules: []CohortProfileRule{
			&CohortProfileSequenceRangeRule{Min: 120, Max: 86400},
			&CohortProfileReviewerLengthRule{MaxLength: 120},
			&CohortProfileRequiredAisleRule{Message: "cohort profile needs a value"},
			&CohortProfilePriorityRangeRule{Min: 80, Max: 86400},
			&CohortProfileRequiredTitleRule{Message: "cohort profile needs an entry"},
			&CohortProfileAttemptsRangeRule{Min: 32, Max: 64},
		},
	}
}

// CohortProfileStore keeps cohort profiles by code.
type CohortProfileStore interface {
	Find(code string) (*CohortProfile, bool)
	Save(item *CohortProfile)
	Remove(code string) bool
	List() []*CohortProfile
}

// MemoryCohortProfileStore keeps records in memory, in the order they were first saved.
type MemoryCohortProfileStore struct {
	Items map[string]*CohortProfile
	Order []string
}

var _ CohortProfileStore = (*MemoryCohortProfileStore)(nil)

func (m *MemoryCohortProfileStore) Find(code string) (*CohortProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortProfileStore) Save(item *CohortProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortProfileStore) Remove(code string) bool {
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

func (m *MemoryCohortProfileStore) List() []*CohortProfile {
	out := []*CohortProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortProfileStore() CohortProfileStore {
	return &MemoryCohortProfileStore{Items: map[string]*CohortProfile{}, Order: []string{}}
}

// CachedCohortProfileStore serves reads from a short-lived cache in front of another store.
type CachedCohortProfileStore struct {
	Inner  CohortProfileStore
	Cache  *cache.TTLCache[*CohortProfile]
	Hits   int
	Misses int
}

var _ CohortProfileStore = (*CachedCohortProfileStore)(nil)

func (c *CachedCohortProfileStore) Find(code string) (*CohortProfile, bool) {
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

func (c *CachedCohortProfileStore) Save(item *CohortProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortProfileStore) List() []*CohortProfile {
	return c.Inner.List()
}

func NewCachedCohortProfileStore(inner CohortProfileStore, ttl int, clockValue clock.Clock) CohortProfileStore {
	return &CachedCohortProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortProfileQuery selects cohort profiles. Empty fields match all.
type CohortProfileQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (c *CohortProfileQuery) Matches(item *CohortProfile) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.WindowDays < c.MinWindowDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortProfileQuery) Apply(items []*CohortProfile) []*CohortProfile {
	matched := collections.Filter(items, func(candidate *CohortProfile) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortProfiles(store CohortProfileStore, query *CohortProfileQuery) []*CohortProfile {
	return query.Apply(store.List())
}

// CohortProfileModifier is one step of the cohort profile calculation.
type CohortProfileModifier interface {
	Describe() string
	Adjust(item *CohortProfile, value float64) float64
}

type TieredCohortProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortProfileModifier = (*TieredCohortProfileAdjuster)(nil)

func (tcpa *TieredCohortProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredCohortProfileAdjuster) Adjust(item *CohortProfile, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type FlaggedCohortProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortProfileModifier = (*FlaggedCohortProfileAdjuster)(nil)

func (f *FlaggedCohortProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortProfileAdjuster) Adjust(item *CohortProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCohortProfileAdjuster struct {
	Cap float64
}

var _ CohortProfileModifier = (*CapCohortProfileAdjuster)(nil)

func (c *CapCohortProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortProfileAdjuster) Adjust(item *CohortProfile, value float64) float64 {
	return min(value, c.Cap)
}

// CohortProfileEngine runs the cohort profile steps in order and keeps a trace of each.
type CohortProfileEngine struct {
	Steps   []CohortProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortProfileEngine) Compute(item *CohortProfile) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortProfileEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortProfileEngine) EvaluateAll(items []*CohortProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCohortProfileEngine(flagsValue *flags.Registry) *CohortProfileEngine {
	return &CohortProfileEngine{
		Steps: []CohortProfileModifier{
			&TieredCohortProfileAdjuster{
				Bounds: []float64{4791.0, 5518.0, 8485.0},
				Rates:  []float64{0.85, 0.82, 0.81},
			},
			&FlaggedCohortProfileAdjuster{Flags: flagsValue, Flag: "cohort-profile-weighted", Percent: -7.1},
			&CapCohortProfileAdjuster{Cap: 19132.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 58576.3,
	}
}

// CohortProfileService moves cohort profiles through their life cycle and keeps a journal of what it did.
type CohortProfileService struct {
	Store     CohortProfileStore
	Validator *CohortProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortProfileEngine
}

func (c *CohortProfileService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortProfileService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort profile %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortProfileStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CohortProfileService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort profile %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortProfileStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CohortProfileService) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort profile %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortProfileService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCohortProfileService(store CohortProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortProfileService {
	return &CohortProfileService{
		Store:     store,
		Validator: DefaultCohortProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortProfileEngine(flagsValue),
	}
}

// ProbeCohortProfile runs the default retry policy against a probe that succeeds late.
func ProbeCohortProfile() int {
	policy := retry.DefaultPolicy("cohort-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CohortProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
