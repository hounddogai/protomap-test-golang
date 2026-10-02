// Package rule holds the scheduled curbside rule records of omnichannel's curbside work, and the rules,
// stores, and calculations around them.
package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledCurbsideRuleStatus where a scheduled curbside rule is in its life cycle.
type ScheduledCurbsideRuleStatus string

const (
	ScheduledCurbsideRuleStatusDraft     ScheduledCurbsideRuleStatus = "draft"
	ScheduledCurbsideRuleStatusPending   ScheduledCurbsideRuleStatus = "pending"
	ScheduledCurbsideRuleStatusActive    ScheduledCurbsideRuleStatus = "active"
	ScheduledCurbsideRuleStatusSuspended ScheduledCurbsideRuleStatus = "suspended"
	ScheduledCurbsideRuleStatusClosed    ScheduledCurbsideRuleStatus = "closed"
)

// ScheduledCurbsideRule is the record of a scheduled curbside rule and its current status.
type ScheduledCurbsideRule struct {
	Code            string
	Label           string
	Unit            string
	Minimum         float64
	Weight          float64
	DurationMinutes int
	Status          ScheduledCurbsideRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCurbsideRule) IsTerminal() bool {
	switch s.Status {
	case ScheduledCurbsideRuleStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledCurbsideRule) CanMoveTo(next ScheduledCurbsideRuleStatus) bool {
	switch s.Status {
	case ScheduledCurbsideRuleStatusDraft:
		return next == ScheduledCurbsideRuleStatusPending || next == ScheduledCurbsideRuleStatusClosed
	case ScheduledCurbsideRuleStatusPending:
		switch next {
		case ScheduledCurbsideRuleStatusActive, ScheduledCurbsideRuleStatusSuspended:
			return true
		}
		return false
	case ScheduledCurbsideRuleStatusActive:
		return next == ScheduledCurbsideRuleStatusClosed
	case ScheduledCurbsideRuleStatusSuspended:
		return next == ScheduledCurbsideRuleStatusClosed
	}
	return false
}

func (s *ScheduledCurbsideRule) MoveTo(next ScheduledCurbsideRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled curbside rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCurbsideRule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scheduled curbside rule", s.Code)
}

func (s *ScheduledCurbsideRule) ProjectedExposure() float64 {
	return math.Round(float64(s.DurationMinutes)*s.Minimum*100) / 100
}

func (s *ScheduledCurbsideRule) Copy() *ScheduledCurbsideRule {
	return &ScheduledCurbsideRule{
		Code:            s.Code,
		Label:           s.Label,
		Unit:            s.Unit,
		Minimum:         s.Minimum,
		Weight:          s.Weight,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *ScheduledCurbsideRule) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScheduledCurbsideRule starts a scheduled curbside rule in status draft.
func NewScheduledCurbsideRule(code string, label string) *ScheduledCurbsideRule {
	return &ScheduledCurbsideRule{
		Code:            code,
		Label:           label,
		Unit:            "",
		Minimum:         0.0,
		Weight:          0.0,
		DurationMinutes: 0,
		Status:          ScheduledCurbsideRuleStatusDraft,
	}
}

// ScheduledCurbsideRuleRule is a rule a scheduled curbside rule must pass. Check returns its problems, or
// none.
type ScheduledCurbsideRuleRule interface {
	Check(item *ScheduledCurbsideRule) []string
}

type ScheduledCurbsideRuleLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleLabelLengthRule)(nil)

func (s *ScheduledCurbsideRuleLabelLengthRule) Check(item *ScheduledCurbsideRule) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCurbsideRuleUnitLengthRule struct {
	MaxLength int
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleUnitLengthRule)(nil)

func (s *ScheduledCurbsideRuleUnitLengthRule) Check(item *ScheduledCurbsideRule) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCurbsideRuleRequiredLabelRule struct {
	Message string
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleRequiredLabelRule)(nil)

func (s *ScheduledCurbsideRuleRequiredLabelRule) Check(item *ScheduledCurbsideRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCurbsideRuleCodePrefixRule struct {
	Prefix string
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleCodePrefixRule)(nil)

func (s *ScheduledCurbsideRuleCodePrefixRule) Check(item *ScheduledCurbsideRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledCurbsideRuleRequiredUnitRule struct {
	Message string
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleRequiredUnitRule)(nil)

func (s *ScheduledCurbsideRuleRequiredUnitRule) Check(item *ScheduledCurbsideRule) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCurbsideRuleRequiredCodeRule struct {
	Message string
}

var _ ScheduledCurbsideRuleRule = (*ScheduledCurbsideRuleRequiredCodeRule)(nil)

func (s *ScheduledCurbsideRuleRequiredCodeRule) Check(item *ScheduledCurbsideRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledCurbsideRuleValidator runs every rule of a scheduled curbside rule.
type ScheduledCurbsideRuleValidator struct {
	Rules []ScheduledCurbsideRuleRule
}

func (s *ScheduledCurbsideRuleValidator) Validate(item *ScheduledCurbsideRule) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledCurbsideRuleValidator) RequireValid(item *ScheduledCurbsideRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCurbsideRuleValidator) ValidateAll(items []*ScheduledCurbsideRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCurbsideRuleValidator() *ScheduledCurbsideRuleValidator {
	return &ScheduledCurbsideRuleValidator{
		Rules: []ScheduledCurbsideRuleRule{
			&ScheduledCurbsideRuleLabelLengthRule{MaxLength: 120},
			&ScheduledCurbsideRuleUnitLengthRule{MaxLength: 120},
			&ScheduledCurbsideRuleRequiredLabelRule{Message: "scheduled curbside rule needs a value"},
			&ScheduledCurbsideRuleCodePrefixRule{Prefix: "X"},
			&ScheduledCurbsideRuleRequiredUnitRule{Message: "scheduled curbside rule needs this field"},
			&ScheduledCurbsideRuleRequiredCodeRule{Message: "scheduled curbside rule needs this field"},
		},
	}
}

// ScheduledCurbsideRuleStore keeps scheduled curbside rules by code.
type ScheduledCurbsideRuleStore interface {
	Find(code string) (*ScheduledCurbsideRule, bool)
	Save(item *ScheduledCurbsideRule)
	Remove(code string) bool
	List() []*ScheduledCurbsideRule
}

// MemoryScheduledCurbsideRuleStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCurbsideRuleStore struct {
	Items map[string]*ScheduledCurbsideRule
	Order []string
}

var _ ScheduledCurbsideRuleStore = (*MemoryScheduledCurbsideRuleStore)(nil)

func (m *MemoryScheduledCurbsideRuleStore) Find(code string) (*ScheduledCurbsideRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCurbsideRuleStore) Save(item *ScheduledCurbsideRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCurbsideRuleStore) Remove(code string) bool {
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

func (m *MemoryScheduledCurbsideRuleStore) List() []*ScheduledCurbsideRule {
	out := []*ScheduledCurbsideRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCurbsideRuleStore() ScheduledCurbsideRuleStore {
	return &MemoryScheduledCurbsideRuleStore{Items: map[string]*ScheduledCurbsideRule{}, Order: []string{}}
}

// CachedScheduledCurbsideRuleStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCurbsideRuleStore struct {
	Inner  ScheduledCurbsideRuleStore
	Cache  *cache.TTLCache[*ScheduledCurbsideRule]
	Hits   int
	Misses int
}

var _ ScheduledCurbsideRuleStore = (*CachedScheduledCurbsideRuleStore)(nil)

func (c *CachedScheduledCurbsideRuleStore) Find(code string) (*ScheduledCurbsideRule, bool) {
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

func (c *CachedScheduledCurbsideRuleStore) Save(item *ScheduledCurbsideRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCurbsideRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCurbsideRuleStore) List() []*ScheduledCurbsideRule {
	return c.Inner.List()
}

func NewCachedScheduledCurbsideRuleStore(inner ScheduledCurbsideRuleStore, ttl int, clockValue clock.Clock) ScheduledCurbsideRuleStore {
	return &CachedScheduledCurbsideRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCurbsideRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCurbsideRuleQuery selects scheduled curbside rules. Empty fields match all.
type ScheduledCurbsideRuleQuery struct {
	Unit      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledCurbsideRuleQuery) Matches(item *ScheduledCurbsideRule) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCurbsideRuleQuery) Apply(items []*ScheduledCurbsideRule) []*ScheduledCurbsideRule {
	matched := collections.Filter(items, func(candidate *ScheduledCurbsideRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCurbsideRules(store ScheduledCurbsideRuleStore, query *ScheduledCurbsideRuleQuery) []*ScheduledCurbsideRule {
	return query.Apply(store.List())
}

// ScheduledCurbsideRuleStep is one step of the scheduled curbside rule calculation.
type ScheduledCurbsideRuleStep interface {
	Describe() string
	Adjust(item *ScheduledCurbsideRule, value float64) float64
}

type PercentScheduledCurbsideRuleAdjuster struct {
	Percent float64
}

var _ ScheduledCurbsideRuleStep = (*PercentScheduledCurbsideRuleAdjuster)(nil)

func (p *PercentScheduledCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledCurbsideRuleAdjuster) Adjust(item *ScheduledCurbsideRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapScheduledCurbsideRuleAdjuster struct {
	Cap float64
}

var _ ScheduledCurbsideRuleStep = (*CapScheduledCurbsideRuleAdjuster)(nil)

func (c *CapScheduledCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledCurbsideRuleAdjuster) Adjust(item *ScheduledCurbsideRule, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScheduledCurbsideRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCurbsideRuleStep = (*FlaggedScheduledCurbsideRuleAdjuster)(nil)

func (f *FlaggedScheduledCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCurbsideRuleAdjuster) Adjust(item *ScheduledCurbsideRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumScheduledCurbsideRuleAdjuster struct {
	Minimum float64
}

var _ ScheduledCurbsideRuleStep = (*MinimumScheduledCurbsideRuleAdjuster)(nil)

func (m *MinimumScheduledCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledCurbsideRuleAdjuster) Adjust(item *ScheduledCurbsideRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScheduledCurbsideRuleEngine runs the scheduled curbside rule steps in order and keeps a trace of each.
type ScheduledCurbsideRuleEngine struct {
	Steps   []ScheduledCurbsideRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCurbsideRuleEngine) Price(item *ScheduledCurbsideRule) float64 {
	current := item.ProjectedExposure()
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

func (s *ScheduledCurbsideRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCurbsideRuleEngine) EvaluateAll(items []*ScheduledCurbsideRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledCurbsideRuleEngine(flagsValue *flags.Registry) *ScheduledCurbsideRuleEngine {
	return &ScheduledCurbsideRuleEngine{
		Steps: []ScheduledCurbsideRuleStep{
			&PercentScheduledCurbsideRuleAdjuster{Percent: 21.0},
			&CapScheduledCurbsideRuleAdjuster{Cap: 31636.0},
			&FlaggedScheduledCurbsideRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-curbside-rule-fallback",
				Percent: 5.6,
			},
			&MinimumScheduledCurbsideRuleAdjuster{Minimum: 2.4},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 56596.3,
	}
}

func ScheduledCurbsideRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeScheduledCurbsideRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScheduledCurbsideRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
