// Package rule holds the variance rule records of ledgerops's variance work, and the rules, stores, and
// calculations around them.
package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceRuleStatus where a variance rule is in its life cycle.
type VarianceRuleStatus string

const (
	VarianceRuleStatusCreated   VarianceRuleStatus = "created"
	VarianceRuleStatusValidated VarianceRuleStatus = "validated"
	VarianceRuleStatusPublished VarianceRuleStatus = "published"
	VarianceRuleStatusRetired   VarianceRuleStatus = "retired"
)

// VarianceRule is a variance rule. Its code is unique within a tenant.
type VarianceRule struct {
	Code      string
	Title     string
	ShelfCode string
	Reviewer  string
	Limit     int
	Status    VarianceRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceRule) IsTerminal() bool {
	switch v.Status {
	case VarianceRuleStatusRetired:
		return true
	}
	return false
}

func (v *VarianceRule) CanMoveTo(next VarianceRuleStatus) bool {
	switch v.Status {
	case VarianceRuleStatusCreated:
		switch next {
		case VarianceRuleStatusRetired:
			return true
		}
		return false
	case VarianceRuleStatusValidated:
		return next == VarianceRuleStatusRetired
	case VarianceRuleStatusPublished:
		switch next {
		case VarianceRuleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceRule) MoveTo(next VarianceRuleStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance rule %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceRule) Label() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Title)
}

func (v *VarianceRule) MeasuredValue() float64 {
	return float64(v.Limit)
}

func (v *VarianceRule) Copy() *VarianceRule {
	return &VarianceRule{
		Code:      v.Code,
		Title:     v.Title,
		ShelfCode: v.ShelfCode,
		Reviewer:  v.Reviewer,
		Limit:     v.Limit,
		Status:    v.Status,
	}
}

func (v *VarianceRule) GroupKey() string {
	return text.Normalize(v.Title)
}

// NewVarianceRule starts a variance rule in status created.
func NewVarianceRule(code string, title string) *VarianceRule {
	return &VarianceRule{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		Reviewer:  "",
		Limit:     0,
		Status:    VarianceRuleStatusCreated,
	}
}

// VarianceRuleRule is a rule a variance rule must pass. Check returns its problems, or none.
type VarianceRuleRule interface {
	Check(item *VarianceRule) []string
}

type VarianceRuleAllowedReviewerRule struct {
	Allowed []string
}

var _ VarianceRuleRule = (*VarianceRuleAllowedReviewerRule)(nil)

func (v *VarianceRuleAllowedReviewerRule) Check(item *VarianceRule) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is missing", item.Reviewer)}
	}
	return []string{}
}

type VarianceRuleShelfCodeLengthRule struct {
	MaxLength int
}

var _ VarianceRuleRule = (*VarianceRuleShelfCodeLengthRule)(nil)

func (v *VarianceRuleShelfCodeLengthRule) Check(item *VarianceRule) []string {
	size := len(item.ShelfCode)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceRuleReviewerLengthRule struct {
	MaxLength int
}

var _ VarianceRuleRule = (*VarianceRuleReviewerLengthRule)(nil)

func (v *VarianceRuleReviewerLengthRule) Check(item *VarianceRule) []string {
	size := len(item.Reviewer)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceRuleValidator runs every rule of a variance rule.
type VarianceRuleValidator struct {
	Rules []VarianceRuleRule
}

func (v *VarianceRuleValidator) Validate(item *VarianceRule) []string {
	problems := []string{}
	for _, ruleValue := range v.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceRuleValidator) RequireValid(item *VarianceRule) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceRuleValidator) ValidateAll(items []*VarianceRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceRuleValidator() *VarianceRuleValidator {
	return &VarianceRuleValidator{
		Rules: []VarianceRuleRule{
			&VarianceRuleAllowedReviewerRule{Allowed: []string{}},
			&VarianceRuleShelfCodeLengthRule{MaxLength: 255},
			&VarianceRuleReviewerLengthRule{MaxLength: 16},
		},
	}
}

// VarianceRuleStore keeps variance rules by code.
type VarianceRuleStore interface {
	Find(code string) (*VarianceRule, bool)
	Save(item *VarianceRule)
	Remove(code string) bool
	List() []*VarianceRule
}

// MemoryVarianceRuleStore keeps records in memory, in the order they were first saved.
type MemoryVarianceRuleStore struct {
	Items map[string]*VarianceRule
	Order []string
}

var _ VarianceRuleStore = (*MemoryVarianceRuleStore)(nil)

func (m *MemoryVarianceRuleStore) Find(code string) (*VarianceRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceRuleStore) Save(item *VarianceRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceRuleStore) Remove(code string) bool {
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

func (m *MemoryVarianceRuleStore) List() []*VarianceRule {
	out := []*VarianceRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceRuleStore() VarianceRuleStore {
	return &MemoryVarianceRuleStore{Items: map[string]*VarianceRule{}, Order: []string{}}
}

// CachedVarianceRuleStore serves reads from a short-lived cache in front of another store.
type CachedVarianceRuleStore struct {
	Inner  VarianceRuleStore
	Cache  *cache.TTLCache[*VarianceRule]
	Hits   int
	Misses int
}

var _ VarianceRuleStore = (*CachedVarianceRuleStore)(nil)

func (c *CachedVarianceRuleStore) Find(code string) (*VarianceRule, bool) {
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

func (c *CachedVarianceRuleStore) Save(item *VarianceRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceRuleStore) List() []*VarianceRule {
	return c.Inner.List()
}

func NewCachedVarianceRuleStore(inner VarianceRuleStore, ttl int, clockValue clock.Clock) VarianceRuleStore {
	return &CachedVarianceRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceRuleQuery selects variance rules. Empty fields match all.
type VarianceRuleQuery struct {
	Title    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (v *VarianceRuleQuery) Matches(item *VarianceRule) bool {
	if v.Title != "" && text.Normalize(item.Title) != text.Normalize(v.Title) {
		return false
	}
	if item.Limit < v.MinLimit {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceRuleQuery) Apply(items []*VarianceRule) []*VarianceRule {
	matched := collections.Filter(items, func(candidate *VarianceRule) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceRules(store VarianceRuleStore, query *VarianceRuleQuery) []*VarianceRule {
	return query.Apply(store.List())
}

// VarianceRuleAdjuster is one step of the variance rule calculation.
type VarianceRuleAdjuster interface {
	Describe() string
	Adjust(item *VarianceRule, value float64) float64
}

type MinimumVarianceRuleAdjuster struct {
	Minimum float64
}

var _ VarianceRuleAdjuster = (*MinimumVarianceRuleAdjuster)(nil)

func (m *MinimumVarianceRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceRuleAdjuster) Adjust(item *VarianceRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type VarianceRuleLimitOffsetAdjuster struct {
	Weight float64
}

var _ VarianceRuleAdjuster = (*VarianceRuleLimitOffsetAdjuster)(nil)

func (v *VarianceRuleLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", v.Weight)
}

func (v *VarianceRuleLimitOffsetAdjuster) Adjust(item *VarianceRule, value float64) float64 {
	return value + float64(item.Limit)*v.Weight
}

type TitleVarianceRuleAdjuster struct {
	Factors map[string]float64
}

var _ VarianceRuleAdjuster = (*TitleVarianceRuleAdjuster)(nil)

func (tvra *TitleVarianceRuleAdjuster) Describe() string {
	return "by title"
}

func (tvra *TitleVarianceRuleAdjuster) Adjust(item *VarianceRule, value float64) float64 {
	factor, ok := tvra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingVarianceRuleAdjuster struct {
	Step float64
}

var _ VarianceRuleAdjuster = (*RoundingVarianceRuleAdjuster)(nil)

func (r *RoundingVarianceRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceRuleAdjuster) Adjust(item *VarianceRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// VarianceRuleEngine runs the variance rule steps in order and keeps a trace of each.
type VarianceRuleEngine struct {
	Steps   []VarianceRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceRuleEngine) Evaluate(item *VarianceRule) float64 {
	current := item.MeasuredValue()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceRuleEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceRuleEngine) EvaluateAll(items []*VarianceRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVarianceRuleEngine() *VarianceRuleEngine {
	return &VarianceRuleEngine{
		Steps: []VarianceRuleAdjuster{
			&MinimumVarianceRuleAdjuster{Minimum: 16.8},
			&VarianceRuleLimitOffsetAdjuster{Weight: 0.11},
			&TitleVarianceRuleAdjuster{Factors: map[string]float64{"north": 1.14, "central": 1.24}},
			&RoundingVarianceRuleAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 74117.8,
	}
}

// VarianceRuleService moves variance rules through their life cycle and keeps a journal of what it did.
type VarianceRuleService struct {
	Store     VarianceRuleStore
	Validator *VarianceRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceRuleEngine
}

func (v *VarianceRuleService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceRuleService) Advance(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance rule %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceRuleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (v *VarianceRuleService) Complete(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance rule %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceRuleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (v *VarianceRuleService) Score(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance rule %v not found", code)
	}
	result := v.Engine.Evaluate(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceRuleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceRuleService(store VarianceRuleStore, clockValue clock.Clock) *VarianceRuleService {
	return &VarianceRuleService{
		Store:     store,
		Validator: DefaultVarianceRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceRuleEngine(),
	}
}

func VarianceRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyVarianceRule names the band a variance rule score falls in.
func ClassifyVarianceRule(score float64) string {
	if score < 25.3 {
		return "ok"
	}
	if score < 26.8 {
		return "watch"
	}
	if score < 90.5 {
		return "elevated"
	}
	return "low"
}

// NormalizeVarianceRuleCode puts a variance rule code in its canonical VR- form.
func NormalizeVarianceRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VR-") {
		return clean
	}
	return fmt.Sprintf("VR-%v", strings.ReplaceAll(clean, " ", "-"))
}
