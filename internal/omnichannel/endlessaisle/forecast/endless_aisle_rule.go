package forecast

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

// EndlessAisleRuleStatus where a endless aisle rule is in its life cycle.
type EndlessAisleRuleStatus string

const (
	EndlessAisleRuleStatusRequested EndlessAisleRuleStatus = "requested"
	EndlessAisleRuleStatusGranted   EndlessAisleRuleStatus = "granted"
	EndlessAisleRuleStatusRevoked   EndlessAisleRuleStatus = "revoked"
	EndlessAisleRuleStatusExpired   EndlessAisleRuleStatus = "expired"
)

// EndlessAisleRule is one endless aisle rule, with what the planners need to act on it.
type EndlessAisleRule struct {
	Code     string
	Title    string
	Margin   float64
	Priority int
	Cost     float64
	Reviewer string
	Minimum  float64
	Status   EndlessAisleRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleRule) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleRuleStatusExpired:
		return true
	}
	return false
}

func (e *EndlessAisleRule) CanMoveTo(next EndlessAisleRuleStatus) bool {
	switch e.Status {
	case EndlessAisleRuleStatusRequested:
		return next == EndlessAisleRuleStatusGranted || next == EndlessAisleRuleStatusRevoked
	case EndlessAisleRuleStatusGranted:
		switch next {
		case EndlessAisleRuleStatusExpired:
			return true
		}
		return false
	case EndlessAisleRuleStatusRevoked:
		switch next {
		case EndlessAisleRuleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleRule) MoveTo(next EndlessAisleRuleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle rule %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleRule) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle rule", e.Code)
}

func (e *EndlessAisleRule) ProjectedTotal() float64 {
	return math.Round((e.Margin-e.Minimum)*100) / 100
}

func (e *EndlessAisleRule) Copy() *EndlessAisleRule {
	return &EndlessAisleRule{
		Code:     e.Code,
		Title:    e.Title,
		Margin:   e.Margin,
		Priority: e.Priority,
		Cost:     e.Cost,
		Reviewer: e.Reviewer,
		Minimum:  e.Minimum,
		Status:   e.Status,
	}
}

func (e *EndlessAisleRule) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleRule starts a endless aisle rule in status requested.
func NewEndlessAisleRule(code string, title string) *EndlessAisleRule {
	return &EndlessAisleRule{
		Code:     code,
		Title:    title,
		Margin:   0.0,
		Priority: 0,
		Cost:     0.0,
		Reviewer: "",
		Minimum:  0.0,
		Status:   EndlessAisleRuleStatusRequested,
	}
}

// EndlessAisleRuleRule is a rule a endless aisle rule must pass. Check returns its problems, or none.
type EndlessAisleRuleRule interface {
	Check(item *EndlessAisleRule) []string
}

type EndlessAisleRuleCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleRuleRule = (*EndlessAisleRuleCodePrefixRule)(nil)

func (e *EndlessAisleRuleCodePrefixRule) Check(item *EndlessAisleRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleRulePriorityRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleRuleRule = (*EndlessAisleRulePriorityRangeRule)(nil)

func (e *EndlessAisleRulePriorityRangeRule) Check(item *EndlessAisleRule) []string {
	value := item.Priority
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleRuleRequiredReviewerRule struct {
	Message string
}

var _ EndlessAisleRuleRule = (*EndlessAisleRuleRequiredReviewerRule)(nil)

func (e *EndlessAisleRuleRequiredReviewerRule) Check(item *EndlessAisleRule) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleRuleRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleRuleRule = (*EndlessAisleRuleRequiredCodeRule)(nil)

func (e *EndlessAisleRuleRequiredCodeRule) Check(item *EndlessAisleRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleRuleCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleRuleRule = (*EndlessAisleRuleCodeLengthRule)(nil)

func (e *EndlessAisleRuleCodeLengthRule) Check(item *EndlessAisleRule) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleRuleValidator runs every rule of a endless aisle rule.
type EndlessAisleRuleValidator struct {
	Rules []EndlessAisleRuleRule
}

func (e *EndlessAisleRuleValidator) Validate(item *EndlessAisleRule) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleRuleValidator) RequireValid(item *EndlessAisleRule) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleRuleValidator) ValidateAll(items []*EndlessAisleRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleRuleValidator() *EndlessAisleRuleValidator {
	return &EndlessAisleRuleValidator{
		Rules: []EndlessAisleRuleRule{
			&EndlessAisleRuleCodePrefixRule{Prefix: "X"},
			&EndlessAisleRulePriorityRangeRule{Min: 80, Max: 1000},
			&EndlessAisleRuleRequiredReviewerRule{Message: "endless aisle rule needs this field"},
			&EndlessAisleRuleRequiredCodeRule{Message: "endless aisle rule needs an entry"},
			&EndlessAisleRuleCodeLengthRule{MaxLength: 32},
		},
	}
}

// EndlessAisleRuleStore keeps endless aisle rules by code.
type EndlessAisleRuleStore interface {
	Find(code string) (*EndlessAisleRule, bool)
	Save(item *EndlessAisleRule)
	Remove(code string) bool
	List() []*EndlessAisleRule
}

// MemoryEndlessAisleRuleStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleRuleStore struct {
	Items map[string]*EndlessAisleRule
	Order []string
}

var _ EndlessAisleRuleStore = (*MemoryEndlessAisleRuleStore)(nil)

func (m *MemoryEndlessAisleRuleStore) Find(code string) (*EndlessAisleRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleRuleStore) Save(item *EndlessAisleRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleRuleStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleRuleStore) List() []*EndlessAisleRule {
	out := []*EndlessAisleRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleRuleStore() EndlessAisleRuleStore {
	return &MemoryEndlessAisleRuleStore{Items: map[string]*EndlessAisleRule{}, Order: []string{}}
}

// CachedEndlessAisleRuleStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleRuleStore struct {
	Inner  EndlessAisleRuleStore
	Cache  *cache.TTLCache[*EndlessAisleRule]
	Hits   int
	Misses int
}

var _ EndlessAisleRuleStore = (*CachedEndlessAisleRuleStore)(nil)

func (c *CachedEndlessAisleRuleStore) Find(code string) (*EndlessAisleRule, bool) {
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

func (c *CachedEndlessAisleRuleStore) Save(item *EndlessAisleRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleRuleStore) List() []*EndlessAisleRule {
	return c.Inner.List()
}

func NewCachedEndlessAisleRuleStore(inner EndlessAisleRuleStore, ttl int, clockValue clock.Clock) EndlessAisleRuleStore {
	return &CachedEndlessAisleRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleRuleQuery selects endless aisle rules. Empty fields match all.
type EndlessAisleRuleQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleRuleQuery) Matches(item *EndlessAisleRule) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Margin < e.MinMargin {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleRuleQuery) Apply(items []*EndlessAisleRule) []*EndlessAisleRule {
	matched := collections.Filter(items, func(candidate *EndlessAisleRule) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleRules(store EndlessAisleRuleStore, query *EndlessAisleRuleQuery) []*EndlessAisleRule {
	return query.Apply(store.List())
}

// EndlessAisleRuleModifier is one step of the endless aisle rule calculation.
type EndlessAisleRuleModifier interface {
	Describe() string
	Adjust(item *EndlessAisleRule, value float64) float64
}

type TieredEndlessAisleRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleRuleModifier = (*TieredEndlessAisleRuleAdjuster)(nil)

func (teara *TieredEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teara.Bounds))
}

func (teara *TieredEndlessAisleRuleAdjuster) Adjust(item *EndlessAisleRule, value float64) float64 {
	for index := range len(teara.Bounds) {
		if value <= teara.Bounds[index] && index < len(teara.Rates) {
			return value * teara.Rates[index]
		}
	}
	return value
}

type FlaggedEndlessAisleRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleRuleModifier = (*FlaggedEndlessAisleRuleAdjuster)(nil)

func (f *FlaggedEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleRuleAdjuster) Adjust(item *EndlessAisleRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumEndlessAisleRuleAdjuster struct {
	Minimum float64
}

var _ EndlessAisleRuleModifier = (*MinimumEndlessAisleRuleAdjuster)(nil)

func (m *MinimumEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleRuleAdjuster) Adjust(item *EndlessAisleRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingEndlessAisleRuleAdjuster struct {
	Step float64
}

var _ EndlessAisleRuleModifier = (*RoundingEndlessAisleRuleAdjuster)(nil)

func (r *RoundingEndlessAisleRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleRuleAdjuster) Adjust(item *EndlessAisleRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// EndlessAisleRuleEngine runs the endless aisle rule steps in order and keeps a trace of each.
type EndlessAisleRuleEngine struct {
	Steps   []EndlessAisleRuleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleRuleEngine) Price(item *EndlessAisleRule) float64 {
	current := item.ProjectedTotal()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleRuleEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleRuleEngine) EvaluateAll(items []*EndlessAisleRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultEndlessAisleRuleEngine(flagsValue *flags.Registry) *EndlessAisleRuleEngine {
	return &EndlessAisleRuleEngine{
		Steps: []EndlessAisleRuleModifier{
			&TieredEndlessAisleRuleAdjuster{Bounds: []float64{3482.0, 7188.0}, Rates: []float64{1.18, 1.08}},
			&FlaggedEndlessAisleRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-rule-default",
				Percent: 8.2,
			},
			&MinimumEndlessAisleRuleAdjuster{Minimum: 45.6},
			&RoundingEndlessAisleRuleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 80843.4,
	}
}

// EndlessAisleRuleView how screens and exports show a endless aisle rule.
type EndlessAisleRuleView struct {
	Code        string
	Title       string
	Margin      string
	Priority    string
	Cost        string
	Reviewer    string
	MinimumText string
	StatusLabel string
}

func ToEndlessAisleRuleView(item *EndlessAisleRule) *EndlessAisleRuleView {
	return &EndlessAisleRuleView{
		Code:        text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 120),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Priority:    strconv.Itoa(item.Priority),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Reviewer:    item.Reviewer,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleRuleViews(items []*EndlessAisleRule) []*EndlessAisleRuleView {
	views := []*EndlessAisleRuleView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleRuleView(item))
	}
	return views
}

func SumEndlessAisleRuleView(view *EndlessAisleRuleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedMargin + float64(parsedPriority) + parsedCost, nil
}

// EndlessAisleRuleCoordinator moves endless aisle rules through their life cycle and keeps a journal of what
// it did.
type EndlessAisleRuleCoordinator struct {
	Store     EndlessAisleRuleStore
	Validator *EndlessAisleRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleRuleEngine
}

func (e *EndlessAisleRuleCoordinator) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleRuleCoordinator) Submit(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle rule %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleRuleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (e *EndlessAisleRuleCoordinator) Complete(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle rule %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleRuleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (e *EndlessAisleRuleCoordinator) Score(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle rule %v not found", code)
	}
	result := e.Engine.Price(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleRuleCoordinator) Audit(cutoff int) int {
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

func NewEndlessAisleRuleCoordinator(store EndlessAisleRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAisleRuleCoordinator {
	return &EndlessAisleRuleCoordinator{
		Store:     store,
		Validator: DefaultEndlessAisleRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleRuleEngine(flagsValue),
	}
}

// NormalizeEndlessAisleRuleCode puts a endless aisle rule code in its canonical EAR- form.
func NormalizeEndlessAisleRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAR-") {
		return clean
	}
	return fmt.Sprintf("EAR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// EndlessAisleRuleBudgetFit counts how many amounts fit in a budget of 68067.0, in order.
func EndlessAisleRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68067.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
