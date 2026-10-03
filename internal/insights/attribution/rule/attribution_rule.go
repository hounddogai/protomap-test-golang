// Package rule holds the attribution rule records of insights's attribution work, and the rules, stores, and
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

// AttributionRuleStatus where a attribution rule is in its life cycle.
type AttributionRuleStatus string

const (
	AttributionRuleStatusNew     AttributionRuleStatus = "new"
	AttributionRuleStatusQueued  AttributionRuleStatus = "queued"
	AttributionRuleStatusRunning AttributionRuleStatus = "running"
	AttributionRuleStatusDone    AttributionRuleStatus = "done"
	AttributionRuleStatusFailed  AttributionRuleStatus = "failed"
)

// AttributionRule is a attribution rule as the attribution team keeps it.
type AttributionRule struct {
	Code        string
	Title       string
	MarginRate  float64
	WindowDays  int
	Currency    string
	Aisle       string
	ExternalRef string
	SKU         string
	Maximum     float64
	Status      AttributionRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionRule) IsTerminal() bool {
	switch a.Status {
	case AttributionRuleStatusFailed:
		return true
	}
	return false
}

func (a *AttributionRule) CanMoveTo(next AttributionRuleStatus) bool {
	switch a.Status {
	case AttributionRuleStatusNew:
		switch next {
		case AttributionRuleStatusRunning:
			return true
		}
		return false
	case AttributionRuleStatusQueued:
		return next == AttributionRuleStatusDone || next == AttributionRuleStatusFailed
	case AttributionRuleStatusRunning:
		switch next {
		case AttributionRuleStatusFailed:
			return true
		}
		return false
	case AttributionRuleStatusDone:
		switch next {
		case AttributionRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionRule) MoveTo(next AttributionRuleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution rule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionRule) Label() string {
	return fmt.Sprintf("%v %v", "attribution rule", a.Code)
}

func (a *AttributionRule) AdjustedExposure() float64 {
	return math.Round((a.MarginRate+a.Maximum)*100) / 100
}

func (a *AttributionRule) Copy() *AttributionRule {
	return &AttributionRule{
		Code:        a.Code,
		Title:       a.Title,
		MarginRate:  a.MarginRate,
		WindowDays:  a.WindowDays,
		Currency:    a.Currency,
		Aisle:       a.Aisle,
		ExternalRef: a.ExternalRef,
		SKU:         a.SKU,
		Maximum:     a.Maximum,
		Status:      a.Status,
	}
}

func (a *AttributionRule) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionRule starts a attribution rule in status new.
func NewAttributionRule(code string, title string) *AttributionRule {
	return &AttributionRule{
		Code:        code,
		Title:       title,
		MarginRate:  0.0,
		WindowDays:  0,
		Currency:    "",
		Aisle:       "",
		ExternalRef: "",
		SKU:         "",
		Maximum:     0.0,
		Status:      AttributionRuleStatusNew,
	}
}

// AttributionRuleRule is a rule a attribution rule must pass. Check returns its problems, or none.
type AttributionRuleRule interface {
	Check(item *AttributionRule) []string
}

type AttributionRuleRequiredCodeRule struct {
	Message string
}

var _ AttributionRuleRule = (*AttributionRuleRequiredCodeRule)(nil)

func (a *AttributionRuleRequiredCodeRule) Check(item *AttributionRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionRuleRequiredAisleRule struct {
	Message string
}

var _ AttributionRuleRule = (*AttributionRuleRequiredAisleRule)(nil)

func (a *AttributionRuleRequiredAisleRule) Check(item *AttributionRule) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionRuleRequiredTitleRule struct {
	Message string
}

var _ AttributionRuleRule = (*AttributionRuleRequiredTitleRule)(nil)

func (a *AttributionRuleRequiredTitleRule) Check(item *AttributionRule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionRuleCodePrefixRule struct {
	Prefix string
}

var _ AttributionRuleRule = (*AttributionRuleCodePrefixRule)(nil)

func (a *AttributionRuleCodePrefixRule) Check(item *AttributionRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AttributionRuleValidator runs every rule of a attribution rule.
type AttributionRuleValidator struct {
	Rules []AttributionRuleRule
}

func (a *AttributionRuleValidator) Validate(item *AttributionRule) []string {
	problems := []string{}
	for _, ruleValue := range a.Rules {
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

func (a *AttributionRuleValidator) RequireValid(item *AttributionRule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionRuleValidator) ValidateAll(items []*AttributionRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionRuleValidator() *AttributionRuleValidator {
	return &AttributionRuleValidator{
		Rules: []AttributionRuleRule{
			&AttributionRuleRequiredCodeRule{Message: "attribution rule needs an entry"},
			&AttributionRuleRequiredAisleRule{Message: "attribution rule needs a value"},
			&AttributionRuleRequiredTitleRule{Message: "attribution rule needs this field"},
			&AttributionRuleCodePrefixRule{Prefix: "REF"},
		},
	}
}

// AttributionRuleStore keeps attribution rules by code.
type AttributionRuleStore interface {
	Find(code string) (*AttributionRule, bool)
	Save(item *AttributionRule)
	Remove(code string) bool
	List() []*AttributionRule
}

// MemoryAttributionRuleStore keeps records in memory, in the order they were first saved.
type MemoryAttributionRuleStore struct {
	Items map[string]*AttributionRule
	Order []string
}

var _ AttributionRuleStore = (*MemoryAttributionRuleStore)(nil)

func (m *MemoryAttributionRuleStore) Find(code string) (*AttributionRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionRuleStore) Save(item *AttributionRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionRuleStore) Remove(code string) bool {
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

func (m *MemoryAttributionRuleStore) List() []*AttributionRule {
	out := []*AttributionRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionRuleStore() AttributionRuleStore {
	return &MemoryAttributionRuleStore{Items: map[string]*AttributionRule{}, Order: []string{}}
}

// CachedAttributionRuleStore serves reads from a short-lived cache in front of another store.
type CachedAttributionRuleStore struct {
	Inner  AttributionRuleStore
	Cache  *cache.TTLCache[*AttributionRule]
	Hits   int
	Misses int
}

var _ AttributionRuleStore = (*CachedAttributionRuleStore)(nil)

func (c *CachedAttributionRuleStore) Find(code string) (*AttributionRule, bool) {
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

func (c *CachedAttributionRuleStore) Save(item *AttributionRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionRuleStore) List() []*AttributionRule {
	return c.Inner.List()
}

func NewCachedAttributionRuleStore(inner AttributionRuleStore, ttl int, clockValue clock.Clock) AttributionRuleStore {
	return &CachedAttributionRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionRuleQuery selects attribution rules. Empty fields match all.
type AttributionRuleQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (a *AttributionRuleQuery) Matches(item *AttributionRule) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.WindowDays < a.MinWindowDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionRuleQuery) Apply(items []*AttributionRule) []*AttributionRule {
	matched := collections.Filter(items, func(candidate *AttributionRule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionRules(store AttributionRuleStore, query *AttributionRuleQuery) []*AttributionRule {
	return query.Apply(store.List())
}

// AttributionRuleStep is one step of the attribution rule calculation.
type AttributionRuleStep interface {
	Describe() string
	Adjust(item *AttributionRule, value float64) float64
}

type MinimumAttributionRuleAdjuster struct {
	Minimum float64
}

var _ AttributionRuleStep = (*MinimumAttributionRuleAdjuster)(nil)

func (m *MinimumAttributionRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionRuleAdjuster) Adjust(item *AttributionRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type AttributionRuleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ AttributionRuleStep = (*AttributionRuleMarginRateOffsetAdjuster)(nil)

func (a *AttributionRuleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", a.Weight)
}

func (a *AttributionRuleMarginRateOffsetAdjuster) Adjust(item *AttributionRule, value float64) float64 {
	return value + item.MarginRate*a.Weight
}

type TitleAttributionRuleAdjuster struct {
	Factors map[string]float64
}

var _ AttributionRuleStep = (*TitleAttributionRuleAdjuster)(nil)

func (tara *TitleAttributionRuleAdjuster) Describe() string {
	return "by title"
}

func (tara *TitleAttributionRuleAdjuster) Adjust(item *AttributionRule, value float64) float64 {
	factor, ok := tara.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAttributionRuleAdjuster struct {
	Percent float64
}

var _ AttributionRuleStep = (*PercentAttributionRuleAdjuster)(nil)

func (p *PercentAttributionRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionRuleAdjuster) Adjust(item *AttributionRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAttributionRuleAdjuster struct {
	Cap float64
}

var _ AttributionRuleStep = (*CapAttributionRuleAdjuster)(nil)

func (c *CapAttributionRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionRuleAdjuster) Adjust(item *AttributionRule, value float64) float64 {
	return min(value, c.Cap)
}

// AttributionRuleEngine runs the attribution rule steps in order and keeps a trace of each.
type AttributionRuleEngine struct {
	Steps   []AttributionRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionRuleEngine) Compute(item *AttributionRule) float64 {
	current := item.AdjustedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionRuleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionRuleEngine) EvaluateAll(items []*AttributionRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAttributionRuleEngine() *AttributionRuleEngine {
	return &AttributionRuleEngine{
		Steps: []AttributionRuleStep{
			&MinimumAttributionRuleAdjuster{Minimum: 7.9},
			&AttributionRuleMarginRateOffsetAdjuster{Weight: 1.63},
			&TitleAttributionRuleAdjuster{Factors: map[string]float64{"online": 1.1, "south": 1.11}},
			&PercentAttributionRuleAdjuster{Percent: -21.6},
			&CapAttributionRuleAdjuster{Cap: 28614.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 53866.3,
	}
}

// AttributionRuleView how screens and exports show a attribution rule.
type AttributionRuleView struct {
	Code         string
	TitleText    string
	MarginRate   string
	WindowDays   string
	CurrencyText string
	Aisle        string
	ExternalRef  string
	SKU          string
	MaximumText  string
	StatusLabel  string
}

func ToAttributionRuleView(item *AttributionRule) *AttributionRuleView {
	return &AttributionRuleView{
		Code:         text.Truncate(item.Code, 120),
		TitleText:    text.Truncate(item.Title, 80),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		WindowDays:   strconv.Itoa(item.WindowDays),
		CurrencyText: item.Currency,
		Aisle:        item.Aisle,
		ExternalRef:  item.ExternalRef,
		SKU:          item.SKU,
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionRuleViews(items []*AttributionRule) []*AttributionRuleView {
	views := []*AttributionRuleView{}
	for _, item := range items {
		views = append(views, ToAttributionRuleView(item))
	}
	return views
}

func SumAttributionRuleView(view *AttributionRuleView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMarginRate + float64(parsedWindowDays) + parsedMaximum, nil
}

// AttributionRuleDesk moves attribution rules through their life cycle and keeps a journal of what it did.
type AttributionRuleDesk struct {
	Store     AttributionRuleStore
	Validator *AttributionRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionRuleEngine
}

func (a *AttributionRuleDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionRuleDesk) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution rule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionRuleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AttributionRuleDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution rule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionRuleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AttributionRuleDesk) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution rule %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionRuleDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionRuleDesk(store AttributionRuleStore, clockValue clock.Clock) *AttributionRuleDesk {
	return &AttributionRuleDesk{
		Store:     store,
		Validator: DefaultAttributionRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionRuleEngine(),
	}
}

// ClassifyAttributionRule names the band a attribution rule score falls in.
func ClassifyAttributionRule(score float64) string {
	if score < 2.0 {
		return "low"
	}
	if score < 23.8 {
		return "medium"
	}
	if score < 43.5 {
		return "watch"
	}
	return "elevated"
}

// NormalizeAttributionRuleCode puts a attribution rule code in its canonical AR- form.
func NormalizeAttributionRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AR-") {
		return clean
	}
	return fmt.Sprintf("AR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AttributionRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
