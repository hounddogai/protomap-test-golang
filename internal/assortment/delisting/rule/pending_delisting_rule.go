// Package rule holds the pending delisting rule records of assortment's delisting work, and the rules,
// stores, and calculations around them.
package rule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingDelistingRuleStatus where a pending delisting rule is in its life cycle.
type PendingDelistingRuleStatus string

const (
	PendingDelistingRuleStatusDraft     PendingDelistingRuleStatus = "draft"
	PendingDelistingRuleStatusPending   PendingDelistingRuleStatus = "pending"
	PendingDelistingRuleStatusActive    PendingDelistingRuleStatus = "active"
	PendingDelistingRuleStatusSuspended PendingDelistingRuleStatus = "suspended"
	PendingDelistingRuleStatusClosed    PendingDelistingRuleStatus = "closed"
)

// PendingDelistingRule is one pending delisting rule, with what the planners need to act on it.
type PendingDelistingRule struct {
	Code      string
	Label     string
	CreatedAt int
	Reviewer  string
	Capacity  int
	Active    bool
	Maximum   float64
	Quantity  int
	Status    PendingDelistingRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingDelistingRule) IsTerminal() bool {
	switch p.Status {
	case PendingDelistingRuleStatusClosed:
		return true
	}
	return false
}

func (p *PendingDelistingRule) CanMoveTo(next PendingDelistingRuleStatus) bool {
	switch p.Status {
	case PendingDelistingRuleStatusDraft:
		switch next {
		case PendingDelistingRuleStatusClosed:
			return true
		}
		return false
	case PendingDelistingRuleStatusPending:
		return next == PendingDelistingRuleStatusActive || next == PendingDelistingRuleStatusClosed
	case PendingDelistingRuleStatusActive:
		switch next {
		case PendingDelistingRuleStatusSuspended, PendingDelistingRuleStatusClosed:
			return true
		}
		return false
	case PendingDelistingRuleStatusSuspended:
		switch next {
		case PendingDelistingRuleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingDelistingRule) MoveTo(next PendingDelistingRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending delisting rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PendingDelistingRule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PendingDelistingRule) ProjectedTotal() float64 {
	return math.Round((float64(p.Capacity)+p.Maximum)*100) / 100
}

func (p *PendingDelistingRule) Copy() *PendingDelistingRule {
	return &PendingDelistingRule{
		Code:      p.Code,
		Label:     p.Label,
		CreatedAt: p.CreatedAt,
		Reviewer:  p.Reviewer,
		Capacity:  p.Capacity,
		Active:    p.Active,
		Maximum:   p.Maximum,
		Quantity:  p.Quantity,
		Status:    p.Status,
	}
}

func (p *PendingDelistingRule) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingDelistingRule starts a pending delisting rule in status draft.
func NewPendingDelistingRule(code string, label string) *PendingDelistingRule {
	return &PendingDelistingRule{
		Code:      code,
		Label:     label,
		CreatedAt: 0,
		Reviewer:  "",
		Capacity:  0,
		Active:    false,
		Maximum:   0.0,
		Quantity:  0,
		Status:    PendingDelistingRuleStatusDraft,
	}
}

// PendingDelistingRuleRule is a rule a pending delisting rule must pass. Check returns its problems, or none.
type PendingDelistingRuleRule interface {
	Check(item *PendingDelistingRule) []string
}

type PendingDelistingRuleMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PendingDelistingRuleRule = (*PendingDelistingRuleMaximumRangeRule)(nil)

func (p *PendingDelistingRuleMaximumRangeRule) Check(item *PendingDelistingRule) []string {
	value := item.Maximum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingDelistingRuleActiveGuardRule struct {
	Limit int
}

var _ PendingDelistingRuleRule = (*PendingDelistingRuleActiveGuardRule)(nil)

func (p *PendingDelistingRuleActiveGuardRule) Check(item *PendingDelistingRule) []string {
	if item.Active && item.CreatedAt > p.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while active", item.CreatedAt, p.Limit)}
	}
	return []string{}
}

type PendingDelistingRuleAllowedReviewerRule struct {
	Allowed []string
}

var _ PendingDelistingRuleRule = (*PendingDelistingRuleAllowedReviewerRule)(nil)

func (p *PendingDelistingRuleAllowedReviewerRule) Check(item *PendingDelistingRule) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is blocked", item.Reviewer)}
	}
	return []string{}
}

type PendingDelistingRuleReviewerLengthRule struct {
	MaxLength int
}

var _ PendingDelistingRuleRule = (*PendingDelistingRuleReviewerLengthRule)(nil)

func (p *PendingDelistingRuleReviewerLengthRule) Check(item *PendingDelistingRule) []string {
	size := len(item.Reviewer)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingDelistingRuleQuantityRangeRule struct {
	Min int
	Max int
}

var _ PendingDelistingRuleRule = (*PendingDelistingRuleQuantityRangeRule)(nil)

func (p *PendingDelistingRuleQuantityRangeRule) Check(item *PendingDelistingRule) []string {
	value := item.Quantity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingDelistingRuleValidator runs every rule of a pending delisting rule.
type PendingDelistingRuleValidator struct {
	Rules []PendingDelistingRuleRule
}

func (p *PendingDelistingRuleValidator) Validate(item *PendingDelistingRule) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingDelistingRuleValidator) RequireValid(item *PendingDelistingRule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingDelistingRuleValidator) ValidateAll(items []*PendingDelistingRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingDelistingRuleValidator() *PendingDelistingRuleValidator {
	return &PendingDelistingRuleValidator{
		Rules: []PendingDelistingRuleRule{
			&PendingDelistingRuleMaximumRangeRule{Min: 8.1, Max: 1173.8},
			&PendingDelistingRuleActiveGuardRule{Limit: 86400},
			&PendingDelistingRuleAllowedReviewerRule{Allowed: []string{"manual", "regional", "capped"}},
			&PendingDelistingRuleReviewerLengthRule{MaxLength: 120},
			&PendingDelistingRuleQuantityRangeRule{Min: 120, Max: 120},
		},
	}
}

// PendingDelistingRuleStore keeps pending delisting rules by code.
type PendingDelistingRuleStore interface {
	Find(code string) (*PendingDelistingRule, bool)
	Save(item *PendingDelistingRule)
	Remove(code string) bool
	List() []*PendingDelistingRule
}

// MemoryPendingDelistingRuleStore keeps records in memory, in the order they were first saved.
type MemoryPendingDelistingRuleStore struct {
	Items map[string]*PendingDelistingRule
	Order []string
}

var _ PendingDelistingRuleStore = (*MemoryPendingDelistingRuleStore)(nil)

func (m *MemoryPendingDelistingRuleStore) Find(code string) (*PendingDelistingRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingDelistingRuleStore) Save(item *PendingDelistingRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingDelistingRuleStore) Remove(code string) bool {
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

func (m *MemoryPendingDelistingRuleStore) List() []*PendingDelistingRule {
	out := []*PendingDelistingRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingDelistingRuleStore() PendingDelistingRuleStore {
	return &MemoryPendingDelistingRuleStore{Items: map[string]*PendingDelistingRule{}, Order: []string{}}
}

// CachedPendingDelistingRuleStore serves reads from a short-lived cache in front of another store.
type CachedPendingDelistingRuleStore struct {
	Inner  PendingDelistingRuleStore
	Cache  *cache.TTLCache[*PendingDelistingRule]
	Hits   int
	Misses int
}

var _ PendingDelistingRuleStore = (*CachedPendingDelistingRuleStore)(nil)

func (c *CachedPendingDelistingRuleStore) Find(code string) (*PendingDelistingRule, bool) {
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

func (c *CachedPendingDelistingRuleStore) Save(item *PendingDelistingRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingDelistingRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingDelistingRuleStore) List() []*PendingDelistingRule {
	return c.Inner.List()
}

func NewCachedPendingDelistingRuleStore(inner PendingDelistingRuleStore, ttl int, clockValue clock.Clock) PendingDelistingRuleStore {
	return &CachedPendingDelistingRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingDelistingRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingDelistingRuleQuery selects pending delisting rules. Empty fields match all.
type PendingDelistingRuleQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (p *PendingDelistingRuleQuery) Matches(item *PendingDelistingRule) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Maximum < p.MinMaximum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingDelistingRuleQuery) Apply(items []*PendingDelistingRule) []*PendingDelistingRule {
	matched := collections.Filter(items, func(candidate *PendingDelistingRule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingDelistingRules(store PendingDelistingRuleStore, query *PendingDelistingRuleQuery) []*PendingDelistingRule {
	return query.Apply(store.List())
}

// PendingDelistingRuleStep is one step of the pending delisting rule calculation.
type PendingDelistingRuleStep interface {
	Describe() string
	Adjust(item *PendingDelistingRule, value float64) float64
}

type TieredPendingDelistingRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingDelistingRuleStep = (*TieredPendingDelistingRuleAdjuster)(nil)

func (tpdra *TieredPendingDelistingRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpdra.Bounds))
}

func (tpdra *TieredPendingDelistingRuleAdjuster) Adjust(item *PendingDelistingRule, value float64) float64 {
	for index := range len(tpdra.Bounds) {
		if value <= tpdra.Bounds[index] && index < len(tpdra.Rates) {
			return value * tpdra.Rates[index]
		}
	}
	return value
}

type LabelPendingDelistingRuleAdjuster struct {
	Factors map[string]float64
}

var _ PendingDelistingRuleStep = (*LabelPendingDelistingRuleAdjuster)(nil)

func (l *LabelPendingDelistingRuleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingDelistingRuleAdjuster) Adjust(item *PendingDelistingRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PendingDelistingRuleMaximumOffsetAdjuster struct {
	Weight float64
}

var _ PendingDelistingRuleStep = (*PendingDelistingRuleMaximumOffsetAdjuster)(nil)

func (p *PendingDelistingRuleMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", p.Weight)
}

func (p *PendingDelistingRuleMaximumOffsetAdjuster) Adjust(item *PendingDelistingRule, value float64) float64 {
	return value + item.Maximum*p.Weight
}

type MinimumPendingDelistingRuleAdjuster struct {
	Minimum float64
}

var _ PendingDelistingRuleStep = (*MinimumPendingDelistingRuleAdjuster)(nil)

func (m *MinimumPendingDelistingRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingDelistingRuleAdjuster) Adjust(item *PendingDelistingRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingDelistingRuleEngine runs the pending delisting rule steps in order and keeps a trace of each.
type PendingDelistingRuleEngine struct {
	Steps   []PendingDelistingRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingDelistingRuleEngine) Evaluate(item *PendingDelistingRule) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingDelistingRuleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingDelistingRuleEngine) EvaluateAll(items []*PendingDelistingRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingDelistingRuleEngine() *PendingDelistingRuleEngine {
	return &PendingDelistingRuleEngine{
		Steps: []PendingDelistingRuleStep{
			&TieredPendingDelistingRuleAdjuster{
				Bounds: []float64{8331.0, 9139.0, 9190.0, 9220.0},
				Rates:  []float64{1.17, 1.09, 1.11, 1.19},
			},
			&LabelPendingDelistingRuleAdjuster{Factors: map[string]float64{"west": 0.73, "retail": 1.0}},
			&PendingDelistingRuleMaximumOffsetAdjuster{Weight: 1.15},
			&MinimumPendingDelistingRuleAdjuster{Minimum: 10.6},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 14998.9,
	}
}

// PendingDelistingRuleView how screens and exports show a pending delisting rule.
type PendingDelistingRuleView struct {
	CodeText    string
	Label       string
	CreatedAt   string
	Reviewer    string
	Capacity    string
	Active      string
	Maximum     string
	Quantity    string
	StatusLabel string
}

func ToPendingDelistingRuleView(item *PendingDelistingRule) *PendingDelistingRuleView {
	return &PendingDelistingRuleView{
		CodeText:    item.Code,
		Label:       item.Label,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Reviewer:    item.Reviewer,
		Capacity:    strconv.Itoa(item.Capacity),
		Active:      fmt.Sprintf("%v", item.Active),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingDelistingRuleViews(items []*PendingDelistingRule) []*PendingDelistingRuleView {
	views := []*PendingDelistingRuleView{}
	for _, item := range items {
		views = append(views, ToPendingDelistingRuleView(item))
	}
	return views
}

func SumPendingDelistingRuleView(view *PendingDelistingRuleView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedCapacity) + parsedMaximum, nil
}

// PendingDelistingRuleCoordinator moves pending delisting rules through their life cycle and keeps a journal
// of what it did.
type PendingDelistingRuleCoordinator struct {
	Store     PendingDelistingRuleStore
	Validator *PendingDelistingRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingDelistingRuleEngine
}

func (p *PendingDelistingRuleCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingDelistingRuleCoordinator) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending delisting rule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingDelistingRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PendingDelistingRuleCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending delisting rule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingDelistingRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PendingDelistingRuleCoordinator) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending delisting rule %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingDelistingRuleCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingDelistingRuleCoordinator(store PendingDelistingRuleStore, clockValue clock.Clock) *PendingDelistingRuleCoordinator {
	return &PendingDelistingRuleCoordinator{
		Store:     store,
		Validator: DefaultPendingDelistingRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingDelistingRuleEngine(),
	}
}

// NormalizePendingDelistingRuleCode puts a pending delisting rule code in its canonical PDR- form.
func NormalizePendingDelistingRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PDR-") {
		return clean
	}
	return fmt.Sprintf("PDR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePendingDelistingRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPendingDelistingRule names the band a pending delisting rule score falls in.
func ClassifyPendingDelistingRule(score float64) string {
	if score < 64.7 {
		return "medium"
	}
	if score < 67.6 {
		return "high"
	}
	if score < 75.9 {
		return "low"
	}
	if score < 78.5 {
		return "critical"
	}
	return "elevated"
}

func PendingDelistingRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
