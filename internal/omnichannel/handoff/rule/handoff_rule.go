// Package rule holds the handoff rule records of omnichannel's handoff work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffRuleStatus where a handoff rule is in its life cycle.
type HandoffRuleStatus string

const (
	HandoffRuleStatusDraft     HandoffRuleStatus = "draft"
	HandoffRuleStatusPending   HandoffRuleStatus = "pending"
	HandoffRuleStatusActive    HandoffRuleStatus = "active"
	HandoffRuleStatusSuspended HandoffRuleStatus = "suspended"
	HandoffRuleStatusClosed    HandoffRuleStatus = "closed"
)

// HandoffRule is the record of a handoff rule and its current status.
type HandoffRule struct {
	Code       string
	Title      string
	WindowDays int
	Name       string
	ListPrice  float64
	Status     HandoffRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffRule) IsTerminal() bool {
	switch h.Status {
	case HandoffRuleStatusClosed:
		return true
	}
	return false
}

func (h *HandoffRule) CanMoveTo(next HandoffRuleStatus) bool {
	switch h.Status {
	case HandoffRuleStatusDraft:
		return next == HandoffRuleStatusSuspended
	case HandoffRuleStatusPending:
		switch next {
		case HandoffRuleStatusClosed:
			return true
		}
		return false
	case HandoffRuleStatusActive:
		switch next {
		case HandoffRuleStatusClosed:
			return true
		}
		return false
	case HandoffRuleStatusSuspended:
		switch next {
		case HandoffRuleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffRule) MoveTo(next HandoffRuleStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff rule %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffRule) Label() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Title)
}

func (h *HandoffRule) ProjectedExposure() float64 {
	return math.Round((h.ListPrice-float64(h.WindowDays))*100) / 100
}

func (h *HandoffRule) Copy() *HandoffRule {
	return &HandoffRule{
		Code:       h.Code,
		Title:      h.Title,
		WindowDays: h.WindowDays,
		Name:       h.Name,
		ListPrice:  h.ListPrice,
		Status:     h.Status,
	}
}

func (h *HandoffRule) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffRule starts a handoff rule in status draft.
func NewHandoffRule(code string, title string) *HandoffRule {
	return &HandoffRule{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Name:       "",
		ListPrice:  0.0,
		Status:     HandoffRuleStatusDraft,
	}
}

// HandoffRuleRule is a rule a handoff rule must pass. Check returns its problems, or none.
type HandoffRuleRule interface {
	Check(item *HandoffRule) []string
}

type HandoffRuleWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoffRuleRule = (*HandoffRuleWindowDaysRangeRule)(nil)

func (h *HandoffRuleWindowDaysRangeRule) Check(item *HandoffRule) []string {
	value := item.WindowDays
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffRuleCodeLengthRule struct {
	MaxLength int
}

var _ HandoffRuleRule = (*HandoffRuleCodeLengthRule)(nil)

func (h *HandoffRuleCodeLengthRule) Check(item *HandoffRule) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffRuleRequiredCodeRule struct {
	Message string
}

var _ HandoffRuleRule = (*HandoffRuleRequiredCodeRule)(nil)

func (h *HandoffRuleRequiredCodeRule) Check(item *HandoffRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffRuleAllowedCodeRule struct {
	Allowed []string
}

var _ HandoffRuleRule = (*HandoffRuleAllowedCodeRule)(nil)

func (h *HandoffRuleAllowedCodeRule) Check(item *HandoffRule) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type HandoffRuleRequiredTitleRule struct {
	Message string
}

var _ HandoffRuleRule = (*HandoffRuleRequiredTitleRule)(nil)

func (h *HandoffRuleRequiredTitleRule) Check(item *HandoffRule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffRuleValidator runs every rule of a handoff rule.
type HandoffRuleValidator struct {
	Rules []HandoffRuleRule
}

func (h *HandoffRuleValidator) Validate(item *HandoffRule) []string {
	problems := []string{}
	for _, ruleValue := range h.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (h *HandoffRuleValidator) RequireValid(item *HandoffRule) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffRuleValidator) ValidateAll(items []*HandoffRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffRuleValidator() *HandoffRuleValidator {
	return &HandoffRuleValidator{
		Rules: []HandoffRuleRule{
			&HandoffRuleWindowDaysRangeRule{Min: 120, Max: 86400},
			&HandoffRuleCodeLengthRule{MaxLength: 16},
			&HandoffRuleRequiredCodeRule{Message: "handoff rule needs an entry"},
			&HandoffRuleAllowedCodeRule{Allowed: []string{"fallback", "seasonal"}},
			&HandoffRuleRequiredTitleRule{Message: "handoff rule needs a value"},
		},
	}
}

// HandoffRuleStore keeps handoff rules by code.
type HandoffRuleStore interface {
	Find(code string) (*HandoffRule, bool)
	Save(item *HandoffRule)
	Remove(code string) bool
	List() []*HandoffRule
}

// MemoryHandoffRuleStore keeps records in memory, in the order they were first saved.
type MemoryHandoffRuleStore struct {
	Items map[string]*HandoffRule
	Order []string
}

var _ HandoffRuleStore = (*MemoryHandoffRuleStore)(nil)

func (m *MemoryHandoffRuleStore) Find(code string) (*HandoffRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffRuleStore) Save(item *HandoffRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffRuleStore) Remove(code string) bool {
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

func (m *MemoryHandoffRuleStore) List() []*HandoffRule {
	out := []*HandoffRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffRuleStore() HandoffRuleStore {
	return &MemoryHandoffRuleStore{Items: map[string]*HandoffRule{}, Order: []string{}}
}

// CachedHandoffRuleStore serves reads from a short-lived cache in front of another store.
type CachedHandoffRuleStore struct {
	Inner  HandoffRuleStore
	Cache  *cache.TTLCache[*HandoffRule]
	Hits   int
	Misses int
}

var _ HandoffRuleStore = (*CachedHandoffRuleStore)(nil)

func (c *CachedHandoffRuleStore) Find(code string) (*HandoffRule, bool) {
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

func (c *CachedHandoffRuleStore) Save(item *HandoffRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffRuleStore) List() []*HandoffRule {
	return c.Inner.List()
}

func NewCachedHandoffRuleStore(inner HandoffRuleStore, ttl int, clockValue clock.Clock) HandoffRuleStore {
	return &CachedHandoffRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffRuleQuery selects handoff rules. Empty fields match all.
type HandoffRuleQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (h *HandoffRuleQuery) Matches(item *HandoffRule) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.ListPrice < h.MinListPrice {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffRuleQuery) Apply(items []*HandoffRule) []*HandoffRule {
	matched := collections.Filter(items, func(candidate *HandoffRule) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffRules(store HandoffRuleStore, query *HandoffRuleQuery) []*HandoffRule {
	return query.Apply(store.List())
}

// HandoffRuleAdjuster is one step of the handoff rule calculation.
type HandoffRuleAdjuster interface {
	Describe() string
	Adjust(item *HandoffRule, value float64) float64
}

type CapHandoffRuleAdjuster struct {
	Cap float64
}

var _ HandoffRuleAdjuster = (*CapHandoffRuleAdjuster)(nil)

func (c *CapHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredHandoffRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffRuleAdjuster = (*TieredHandoffRuleAdjuster)(nil)

func (thra *TieredHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thra.Bounds))
}

func (thra *TieredHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	for index := range len(thra.Bounds) {
		if value <= thra.Bounds[index] && index < len(thra.Rates) {
			return value * thra.Rates[index]
		}
	}
	return value
}

type MinimumHandoffRuleAdjuster struct {
	Minimum float64
}

var _ HandoffRuleAdjuster = (*MinimumHandoffRuleAdjuster)(nil)

func (m *MinimumHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingHandoffRuleAdjuster struct {
	Step float64
}

var _ HandoffRuleAdjuster = (*RoundingHandoffRuleAdjuster)(nil)

func (r *RoundingHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentHandoffRuleAdjuster struct {
	Percent float64
}

var _ HandoffRuleAdjuster = (*PercentHandoffRuleAdjuster)(nil)

func (p *PercentHandoffRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleHandoffRuleAdjuster struct {
	Factors map[string]float64
}

var _ HandoffRuleAdjuster = (*TitleHandoffRuleAdjuster)(nil)

func (thra *TitleHandoffRuleAdjuster) Describe() string {
	return "by title"
}

func (thra *TitleHandoffRuleAdjuster) Adjust(item *HandoffRule, value float64) float64 {
	factor, ok := thra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// HandoffRuleEngine runs the handoff rule steps in order and keeps a trace of each.
type HandoffRuleEngine struct {
	Steps   []HandoffRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffRuleEngine) Run(item *HandoffRule) float64 {
	current := item.ProjectedExposure()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffRuleEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffRuleEngine) EvaluateAll(items []*HandoffRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffRuleEngine() *HandoffRuleEngine {
	return &HandoffRuleEngine{
		Steps: []HandoffRuleAdjuster{
			&CapHandoffRuleAdjuster{Cap: 1064.0},
			&TieredHandoffRuleAdjuster{Bounds: []float64{3351.0, 5035.0}, Rates: []float64{1.14, 0.93}},
			&MinimumHandoffRuleAdjuster{Minimum: 31.2},
			&RoundingHandoffRuleAdjuster{Step: 0.05},
			&PercentHandoffRuleAdjuster{Percent: 24.1},
			&TitleHandoffRuleAdjuster{Factors: map[string]float64{"online": 1.16}},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 49809.8,
	}
}

// HandoffRuleView how screens and exports show a handoff rule.
type HandoffRuleView struct {
	Code        string
	TitleText   string
	WindowDays  string
	NameText    string
	ListPrice   string
	StatusLabel string
}

func ToHandoffRuleView(item *HandoffRule) *HandoffRuleView {
	return &HandoffRuleView{
		Code:        item.Code,
		TitleText:   item.Title,
		WindowDays:  strconv.Itoa(item.WindowDays),
		NameText:    text.Truncate(item.Name, 80),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffRuleViews(items []*HandoffRule) []*HandoffRuleView {
	views := []*HandoffRuleView{}
	for _, item := range items {
		views = append(views, ToHandoffRuleView(item))
	}
	return views
}

func SumHandoffRuleView(view *HandoffRuleView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedWindowDays) + parsedListPrice, nil
}

// HandoffRuleService moves handoff rules through their life cycle and keeps a journal of what it did.
type HandoffRuleService struct {
	Store     HandoffRuleStore
	Validator *HandoffRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffRuleEngine
}

func (h *HandoffRuleService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffRuleService) Advance(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff rule %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoffRuleService) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff rule %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoffRuleService) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff rule %v not found", code)
	}
	result := h.Engine.Run(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffRuleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffRuleService(store HandoffRuleStore, clockValue clock.Clock) *HandoffRuleService {
	return &HandoffRuleService{
		Store:     store,
		Validator: DefaultHandoffRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffRuleEngine(),
	}
}

func HandoffRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoffRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
