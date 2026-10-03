// Package rule holds the seasonal outreach rule records of clienteling's outreach work, and the rules,
// stores, and calculations around them.
package rule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalOutreachRuleStatus where a seasonal outreach rule is in its life cycle.
type SeasonalOutreachRuleStatus string

const (
	SeasonalOutreachRuleStatusOpen     SeasonalOutreachRuleStatus = "open"
	SeasonalOutreachRuleStatusInReview SeasonalOutreachRuleStatus = "in_review"
	SeasonalOutreachRuleStatusResolved SeasonalOutreachRuleStatus = "resolved"
	SeasonalOutreachRuleStatusReopened SeasonalOutreachRuleStatus = "reopened"
	SeasonalOutreachRuleStatusArchived SeasonalOutreachRuleStatus = "archived"
)

// SeasonalOutreachRule is a seasonal outreach rule as the outreach team keeps it.
type SeasonalOutreachRule struct {
	Code      string
	Label     string
	Approved  bool
	Priority  int
	Attempts  int
	Locale    string
	PromoCode string
	Reviewer  string
	Retries   int
	Status    SeasonalOutreachRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalOutreachRule) IsTerminal() bool {
	switch s.Status {
	case SeasonalOutreachRuleStatusArchived:
		return true
	}
	return false
}

func (s *SeasonalOutreachRule) CanMoveTo(next SeasonalOutreachRuleStatus) bool {
	switch s.Status {
	case SeasonalOutreachRuleStatusOpen:
		return next == SeasonalOutreachRuleStatusResolved || next == SeasonalOutreachRuleStatusArchived
	case SeasonalOutreachRuleStatusInReview:
		switch next {
		case SeasonalOutreachRuleStatusReopened, SeasonalOutreachRuleStatusArchived:
			return true
		}
		return false
	case SeasonalOutreachRuleStatusResolved:
		return next == SeasonalOutreachRuleStatusArchived
	case SeasonalOutreachRuleStatusReopened:
		switch next {
		case SeasonalOutreachRuleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalOutreachRule) MoveTo(next SeasonalOutreachRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal outreach rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalOutreachRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SeasonalOutreachRule) WeightedValue() float64 {
	return math.Round((float64(s.Attempts)+float64(s.Retries))*100) / 100
}

func (s *SeasonalOutreachRule) Copy() *SeasonalOutreachRule {
	return &SeasonalOutreachRule{
		Code:      s.Code,
		Label:     s.Label,
		Approved:  s.Approved,
		Priority:  s.Priority,
		Attempts:  s.Attempts,
		Locale:    s.Locale,
		PromoCode: s.PromoCode,
		Reviewer:  s.Reviewer,
		Retries:   s.Retries,
		Status:    s.Status,
	}
}

func (s *SeasonalOutreachRule) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSeasonalOutreachRule starts a seasonal outreach rule in status open.
func NewSeasonalOutreachRule(code string, label string) *SeasonalOutreachRule {
	return &SeasonalOutreachRule{
		Code:      code,
		Label:     label,
		Approved:  false,
		Priority:  0,
		Attempts:  0,
		Locale:    "",
		PromoCode: "",
		Reviewer:  "",
		Retries:   0,
		Status:    SeasonalOutreachRuleStatusOpen,
	}
}

// SeasonalOutreachRuleRule is a rule a seasonal outreach rule must pass. Check returns its problems, or none.
type SeasonalOutreachRuleRule interface {
	Check(item *SeasonalOutreachRule) []string
}

type SeasonalOutreachRuleApprovedGuardRule struct {
	Limit int
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRuleApprovedGuardRule)(nil)

func (s *SeasonalOutreachRuleApprovedGuardRule) Check(item *SeasonalOutreachRule) []string {
	if item.Approved && item.Priority > s.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while approved", item.Priority, s.Limit)}
	}
	return []string{}
}

type SeasonalOutreachRuleRequiredLabelRule struct {
	Message string
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRuleRequiredLabelRule)(nil)

func (s *SeasonalOutreachRuleRequiredLabelRule) Check(item *SeasonalOutreachRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalOutreachRuleAllowedReviewerRule struct {
	Allowed []string
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRuleAllowedReviewerRule)(nil)

func (s *SeasonalOutreachRuleAllowedReviewerRule) Check(item *SeasonalOutreachRule) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is out of range", item.Reviewer)}
	}
	return []string{}
}

type SeasonalOutreachRuleRequiredLocaleRule struct {
	Message string
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRuleRequiredLocaleRule)(nil)

func (s *SeasonalOutreachRuleRequiredLocaleRule) Check(item *SeasonalOutreachRule) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalOutreachRulePriorityRangeRule struct {
	Min int
	Max int
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRulePriorityRangeRule)(nil)

func (s *SeasonalOutreachRulePriorityRangeRule) Check(item *SeasonalOutreachRule) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalOutreachRuleRequiredCodeRule struct {
	Message string
}

var _ SeasonalOutreachRuleRule = (*SeasonalOutreachRuleRequiredCodeRule)(nil)

func (s *SeasonalOutreachRuleRequiredCodeRule) Check(item *SeasonalOutreachRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalOutreachRuleValidator runs every rule of a seasonal outreach rule.
type SeasonalOutreachRuleValidator struct {
	Rules []SeasonalOutreachRuleRule
}

func (s *SeasonalOutreachRuleValidator) Validate(item *SeasonalOutreachRule) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalOutreachRuleValidator) RequireValid(item *SeasonalOutreachRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalOutreachRuleValidator) ValidateAll(items []*SeasonalOutreachRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalOutreachRuleValidator() *SeasonalOutreachRuleValidator {
	return &SeasonalOutreachRuleValidator{
		Rules: []SeasonalOutreachRuleRule{
			&SeasonalOutreachRuleApprovedGuardRule{Limit: 80},
			&SeasonalOutreachRuleRequiredLabelRule{Message: "seasonal outreach rule needs an entry"},
			&SeasonalOutreachRuleAllowedReviewerRule{Allowed: []string{"global", "fallback", "primary"}},
			&SeasonalOutreachRuleRequiredLocaleRule{Message: "seasonal outreach rule needs this field"},
			&SeasonalOutreachRulePriorityRangeRule{Min: 32, Max: 255},
			&SeasonalOutreachRuleRequiredCodeRule{Message: "seasonal outreach rule needs an entry"},
		},
	}
}

// SeasonalOutreachRuleStore keeps seasonal outreach rules by code.
type SeasonalOutreachRuleStore interface {
	Find(code string) (*SeasonalOutreachRule, bool)
	Save(item *SeasonalOutreachRule)
	Remove(code string) bool
	List() []*SeasonalOutreachRule
}

// MemorySeasonalOutreachRuleStore keeps records in memory, in the order they were first saved.
type MemorySeasonalOutreachRuleStore struct {
	Items map[string]*SeasonalOutreachRule
	Order []string
}

var _ SeasonalOutreachRuleStore = (*MemorySeasonalOutreachRuleStore)(nil)

func (m *MemorySeasonalOutreachRuleStore) Find(code string) (*SeasonalOutreachRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalOutreachRuleStore) Save(item *SeasonalOutreachRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalOutreachRuleStore) Remove(code string) bool {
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

func (m *MemorySeasonalOutreachRuleStore) List() []*SeasonalOutreachRule {
	out := []*SeasonalOutreachRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalOutreachRuleStore() SeasonalOutreachRuleStore {
	return &MemorySeasonalOutreachRuleStore{Items: map[string]*SeasonalOutreachRule{}, Order: []string{}}
}

// CachedSeasonalOutreachRuleStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalOutreachRuleStore struct {
	Inner  SeasonalOutreachRuleStore
	Cache  *cache.TTLCache[*SeasonalOutreachRule]
	Hits   int
	Misses int
}

var _ SeasonalOutreachRuleStore = (*CachedSeasonalOutreachRuleStore)(nil)

func (c *CachedSeasonalOutreachRuleStore) Find(code string) (*SeasonalOutreachRule, bool) {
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

func (c *CachedSeasonalOutreachRuleStore) Save(item *SeasonalOutreachRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalOutreachRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalOutreachRuleStore) List() []*SeasonalOutreachRule {
	return c.Inner.List()
}

func NewCachedSeasonalOutreachRuleStore(inner SeasonalOutreachRuleStore, ttl int, clockValue clock.Clock) SeasonalOutreachRuleStore {
	return &CachedSeasonalOutreachRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalOutreachRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalOutreachRuleQuery selects seasonal outreach rules. Empty fields match all.
type SeasonalOutreachRuleQuery struct {
	Locale      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *SeasonalOutreachRuleQuery) Matches(item *SeasonalOutreachRule) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalOutreachRuleQuery) Apply(items []*SeasonalOutreachRule) []*SeasonalOutreachRule {
	matched := collections.Filter(items, func(candidate *SeasonalOutreachRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalOutreachRules(store SeasonalOutreachRuleStore, query *SeasonalOutreachRuleQuery) []*SeasonalOutreachRule {
	return query.Apply(store.List())
}

// SeasonalOutreachRuleModifier is one step of the seasonal outreach rule calculation.
type SeasonalOutreachRuleModifier interface {
	Describe() string
	Adjust(item *SeasonalOutreachRule, value float64) float64
}

type LocaleSeasonalOutreachRuleAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalOutreachRuleModifier = (*LocaleSeasonalOutreachRuleAdjuster)(nil)

func (l *LocaleSeasonalOutreachRuleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleSeasonalOutreachRuleAdjuster) Adjust(item *SeasonalOutreachRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSeasonalOutreachRuleAdjuster struct {
	Percent float64
}

var _ SeasonalOutreachRuleModifier = (*PercentSeasonalOutreachRuleAdjuster)(nil)

func (p *PercentSeasonalOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalOutreachRuleAdjuster) Adjust(item *SeasonalOutreachRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SeasonalOutreachRulePriorityOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalOutreachRuleModifier = (*SeasonalOutreachRulePriorityOffsetAdjuster)(nil)

func (s *SeasonalOutreachRulePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", s.Weight)
}

func (s *SeasonalOutreachRulePriorityOffsetAdjuster) Adjust(item *SeasonalOutreachRule, value float64) float64 {
	return value + float64(item.Priority)*s.Weight
}

type FlaggedSeasonalOutreachRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalOutreachRuleModifier = (*FlaggedSeasonalOutreachRuleAdjuster)(nil)

func (f *FlaggedSeasonalOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalOutreachRuleAdjuster) Adjust(item *SeasonalOutreachRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SeasonalOutreachRuleEngine runs the seasonal outreach rule steps in order and keeps a trace of each.
type SeasonalOutreachRuleEngine struct {
	Steps   []SeasonalOutreachRuleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalOutreachRuleEngine) Compute(item *SeasonalOutreachRule) float64 {
	current := item.WeightedValue()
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

func (s *SeasonalOutreachRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalOutreachRuleEngine) EvaluateAll(items []*SeasonalOutreachRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalOutreachRuleEngine(flagsValue *flags.Registry) *SeasonalOutreachRuleEngine {
	return &SeasonalOutreachRuleEngine{
		Steps: []SeasonalOutreachRuleModifier{
			&LocaleSeasonalOutreachRuleAdjuster{
				Factors: map[string]float64{"south": 1.29, "online": 0.82, "retail": 1.08},
			},
			&PercentSeasonalOutreachRuleAdjuster{Percent: 12.4},
			&SeasonalOutreachRulePriorityOffsetAdjuster{Weight: 0.54},
			&FlaggedSeasonalOutreachRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-outreach-rule-legacy",
				Percent: 3.7,
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 71208.9,
	}
}

// SeasonalOutreachRuleView how screens and exports show a seasonal outreach rule.
type SeasonalOutreachRuleView struct {
	Code         string
	Label        string
	Approved     string
	PriorityText string
	AttemptsText string
	Locale       string
	PromoCode    string
	ReviewerText string
	Retries      string
	StatusLabel  string
}

func ToSeasonalOutreachRuleView(item *SeasonalOutreachRule) *SeasonalOutreachRuleView {
	return &SeasonalOutreachRuleView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		Approved:     fmt.Sprintf("%v", item.Approved),
		PriorityText: strconv.Itoa(item.Priority),
		AttemptsText: strconv.Itoa(item.Attempts),
		Locale:       item.Locale,
		PromoCode:    item.PromoCode,
		ReviewerText: item.Reviewer,
		Retries:      strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalOutreachRuleViews(items []*SeasonalOutreachRule) []*SeasonalOutreachRuleView {
	views := []*SeasonalOutreachRuleView{}
	for _, item := range items {
		views = append(views, ToSeasonalOutreachRuleView(item))
	}
	return views
}

func SumSeasonalOutreachRuleView(view *SeasonalOutreachRuleView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedPriority) + float64(parsedAttempts) + float64(parsedRetries), nil
}

// SeasonalOutreachRuleWorkflow moves seasonal outreach rules through their life cycle and keeps a journal of
// what it did.
type SeasonalOutreachRuleWorkflow struct {
	Store     SeasonalOutreachRuleStore
	Validator *SeasonalOutreachRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalOutreachRuleEngine
}

func (s *SeasonalOutreachRuleWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalOutreachRuleWorkflow) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal outreach rule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalOutreachRuleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SeasonalOutreachRuleWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal outreach rule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalOutreachRuleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SeasonalOutreachRuleWorkflow) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal outreach rule %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalOutreachRuleWorkflow) Sweep(cutoff int) int {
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

func NewSeasonalOutreachRuleWorkflow(store SeasonalOutreachRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalOutreachRuleWorkflow {
	return &SeasonalOutreachRuleWorkflow{
		Store:     store,
		Validator: DefaultSeasonalOutreachRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalOutreachRuleEngine(flagsValue),
	}
}

// ClassifySeasonalOutreachRule names the band a seasonal outreach rule score falls in.
func ClassifySeasonalOutreachRule(score float64) string {
	if score < 12.2 {
		return "minimal"
	}
	if score < 51.2 {
		return "watch"
	}
	return "ok"
}

// SeasonalOutreachRuleBudgetFit counts how many amounts fit in a budget of 48866.0, in order.
func SeasonalOutreachRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48866.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalOutreachRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
