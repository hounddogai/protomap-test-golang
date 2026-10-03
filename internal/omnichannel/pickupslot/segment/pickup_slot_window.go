package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotWindowStatus where a pickup slot window is in its life cycle.
type PickupSlotWindowStatus string

const (
	PickupSlotWindowStatusCreated   PickupSlotWindowStatus = "created"
	PickupSlotWindowStatusValidated PickupSlotWindowStatus = "validated"
	PickupSlotWindowStatusPublished PickupSlotWindowStatus = "published"
	PickupSlotWindowStatusRetired   PickupSlotWindowStatus = "retired"
)

// PickupSlotWindow is one pickup slot window, with what the planners need to act on it.
type PickupSlotWindow struct {
	Code            string
	Label           string
	PromoCode       string
	Revision        int
	DurationMinutes int
	Cost            float64
	ExternalRef     string
	Status          PickupSlotWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotWindow) IsTerminal() bool {
	switch p.Status {
	case PickupSlotWindowStatusRetired:
		return true
	}
	return false
}

func (p *PickupSlotWindow) CanMoveTo(next PickupSlotWindowStatus) bool {
	switch p.Status {
	case PickupSlotWindowStatusCreated:
		return next == PickupSlotWindowStatusValidated || next == PickupSlotWindowStatusPublished
	case PickupSlotWindowStatusValidated:
		return next == PickupSlotWindowStatusPublished || next == PickupSlotWindowStatusRetired
	case PickupSlotWindowStatusPublished:
		switch next {
		case PickupSlotWindowStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotWindow) MoveTo(next PickupSlotWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PickupSlotWindow) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PickupSlotWindow) EffectiveValue() float64 {
	return math.Round((p.Cost+float64(p.DurationMinutes))*100) / 100
}

func (p *PickupSlotWindow) Copy() *PickupSlotWindow {
	return &PickupSlotWindow{
		Code:            p.Code,
		Label:           p.Label,
		PromoCode:       p.PromoCode,
		Revision:        p.Revision,
		DurationMinutes: p.DurationMinutes,
		Cost:            p.Cost,
		ExternalRef:     p.ExternalRef,
		Status:          p.Status,
	}
}

func (p *PickupSlotWindow) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPickupSlotWindow starts a pickup slot window in status created.
func NewPickupSlotWindow(code string, label string) *PickupSlotWindow {
	return &PickupSlotWindow{
		Code:            code,
		Label:           label,
		PromoCode:       "",
		Revision:        0,
		DurationMinutes: 0,
		Cost:            0.0,
		ExternalRef:     "",
		Status:          PickupSlotWindowStatusCreated,
	}
}

// PickupSlotWindowRule is a rule a pickup slot window must pass. Check returns its problems, or none.
type PickupSlotWindowRule interface {
	Check(item *PickupSlotWindow) []string
}

type PickupSlotWindowRevisionRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotWindowRule = (*PickupSlotWindowRevisionRangeRule)(nil)

func (p *PickupSlotWindowRevisionRangeRule) Check(item *PickupSlotWindow) []string {
	value := item.Revision
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotWindowCostRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotWindowRule = (*PickupSlotWindowCostRangeRule)(nil)

func (p *PickupSlotWindowCostRangeRule) Check(item *PickupSlotWindow) []string {
	value := item.Cost
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotWindowCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotWindowRule = (*PickupSlotWindowCodeLengthRule)(nil)

func (p *PickupSlotWindowCodeLengthRule) Check(item *PickupSlotWindow) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotWindowValidator runs every rule of a pickup slot window.
type PickupSlotWindowValidator struct {
	Rules []PickupSlotWindowRule
}

func (p *PickupSlotWindowValidator) Validate(item *PickupSlotWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotWindowValidator) RequireValid(item *PickupSlotWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotWindowValidator) ValidateAll(items []*PickupSlotWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotWindowValidator() *PickupSlotWindowValidator {
	return &PickupSlotWindowValidator{
		Rules: []PickupSlotWindowRule{
			&PickupSlotWindowRevisionRangeRule{Min: 32, Max: 120},
			&PickupSlotWindowCostRangeRule{Min: 1.0, Max: 686.1},
			&PickupSlotWindowCodeLengthRule{MaxLength: 3600},
		},
	}
}

// PickupSlotWindowStore keeps pickup slot windows by code.
type PickupSlotWindowStore interface {
	Find(code string) (*PickupSlotWindow, bool)
	Save(item *PickupSlotWindow)
	Remove(code string) bool
	List() []*PickupSlotWindow
}

// MemoryPickupSlotWindowStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotWindowStore struct {
	Items map[string]*PickupSlotWindow
	Order []string
}

var _ PickupSlotWindowStore = (*MemoryPickupSlotWindowStore)(nil)

func (m *MemoryPickupSlotWindowStore) Find(code string) (*PickupSlotWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotWindowStore) Save(item *PickupSlotWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotWindowStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotWindowStore) List() []*PickupSlotWindow {
	out := []*PickupSlotWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotWindowStore() PickupSlotWindowStore {
	return &MemoryPickupSlotWindowStore{Items: map[string]*PickupSlotWindow{}, Order: []string{}}
}

// CachedPickupSlotWindowStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotWindowStore struct {
	Inner  PickupSlotWindowStore
	Cache  *cache.TTLCache[*PickupSlotWindow]
	Hits   int
	Misses int
}

var _ PickupSlotWindowStore = (*CachedPickupSlotWindowStore)(nil)

func (c *CachedPickupSlotWindowStore) Find(code string) (*PickupSlotWindow, bool) {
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

func (c *CachedPickupSlotWindowStore) Save(item *PickupSlotWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotWindowStore) List() []*PickupSlotWindow {
	return c.Inner.List()
}

func NewCachedPickupSlotWindowStore(inner PickupSlotWindowStore, ttl int, clockValue clock.Clock) PickupSlotWindowStore {
	return &CachedPickupSlotWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotWindowQuery selects pickup slot windows. Empty fields match all.
type PickupSlotWindowQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (p *PickupSlotWindowQuery) Matches(item *PickupSlotWindow) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Revision < p.MinRevision {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotWindowQuery) Apply(items []*PickupSlotWindow) []*PickupSlotWindow {
	matched := collections.Filter(items, func(candidate *PickupSlotWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotWindows(store PickupSlotWindowStore, query *PickupSlotWindowQuery) []*PickupSlotWindow {
	return query.Apply(store.List())
}

// PickupSlotWindowModifier is one step of the pickup slot window calculation.
type PickupSlotWindowModifier interface {
	Describe() string
	Adjust(item *PickupSlotWindow, value float64) float64
}

type RoundingPickupSlotWindowAdjuster struct {
	Step float64
}

var _ PickupSlotWindowModifier = (*RoundingPickupSlotWindowAdjuster)(nil)

func (r *RoundingPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotWindowAdjuster) Adjust(item *PickupSlotWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPickupSlotWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotWindowModifier = (*TieredPickupSlotWindowAdjuster)(nil)

func (tpswa *TieredPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpswa.Bounds))
}

func (tpswa *TieredPickupSlotWindowAdjuster) Adjust(item *PickupSlotWindow, value float64) float64 {
	for index := range len(tpswa.Bounds) {
		if value <= tpswa.Bounds[index] && index < len(tpswa.Rates) {
			return value * tpswa.Rates[index]
		}
	}
	return value
}

type FlaggedPickupSlotWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotWindowModifier = (*FlaggedPickupSlotWindowAdjuster)(nil)

func (f *FlaggedPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotWindowAdjuster) Adjust(item *PickupSlotWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPickupSlotWindowAdjuster struct {
	Minimum float64
}

var _ PickupSlotWindowModifier = (*MinimumPickupSlotWindowAdjuster)(nil)

func (m *MinimumPickupSlotWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotWindowAdjuster) Adjust(item *PickupSlotWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PickupSlotWindowEngine runs the pickup slot window steps in order and keeps a trace of each.
type PickupSlotWindowEngine struct {
	Steps   []PickupSlotWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotWindowEngine) Evaluate(item *PickupSlotWindow) float64 {
	current := item.EffectiveValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotWindowEngine) EvaluateAll(items []*PickupSlotWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPickupSlotWindowEngine(flagsValue *flags.Registry) *PickupSlotWindowEngine {
	return &PickupSlotWindowEngine{
		Steps: []PickupSlotWindowModifier{
			&RoundingPickupSlotWindowAdjuster{Step: 0.05},
			&TieredPickupSlotWindowAdjuster{
				Bounds: []float64{2311.0, 5049.0, 6350.0},
				Rates:  []float64{0.81, 1.17, 1.14},
			},
			&FlaggedPickupSlotWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "pickup-slot-window-default",
				Percent: 4.6,
			},
			&MinimumPickupSlotWindowAdjuster{Minimum: 10.5},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 66211.4,
	}
}

// PickupSlotWindowView how screens and exports show a pickup slot window.
type PickupSlotWindowView struct {
	CodeText        string
	Label           string
	PromoCodeText   string
	Revision        string
	DurationMinutes string
	CostText        string
	ExternalRef     string
	StatusLabel     string
}

func ToPickupSlotWindowView(item *PickupSlotWindow) *PickupSlotWindowView {
	return &PickupSlotWindowView{
		CodeText:        text.Truncate(item.Code, 80),
		Label:           text.Truncate(item.Label, 64),
		PromoCodeText:   text.Truncate(item.PromoCode, 40),
		Revision:        strconv.Itoa(item.Revision),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		CostText:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ExternalRef:     item.ExternalRef,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotWindowViews(items []*PickupSlotWindow) []*PickupSlotWindowView {
	views := []*PickupSlotWindowView{}
	for _, item := range items {
		views = append(views, ToPickupSlotWindowView(item))
	}
	return views
}

func SumPickupSlotWindowView(view *PickupSlotWindowView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedRevision) + float64(parsedDurationMinutes) + parsedCost, nil
}

// PickupSlotWindowWorkflow moves pickup slot windows through their life cycle and keeps a journal of what it
// did.
type PickupSlotWindowWorkflow struct {
	Store     PickupSlotWindowStore
	Validator *PickupSlotWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotWindowEngine
}

func (p *PickupSlotWindowWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotWindowWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot window %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotWindowStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PickupSlotWindowWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot window %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotWindowStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PickupSlotWindowWorkflow) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot window %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotWindowWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPickupSlotWindowWorkflow(store PickupSlotWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *PickupSlotWindowWorkflow {
	return &PickupSlotWindowWorkflow{
		Store:     store,
		Validator: DefaultPickupSlotWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotWindowEngine(flagsValue),
	}
}

func PickupSlotWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// PickupSlotWindowBudgetFit counts how many amounts fit in a budget of 45774.0, in order.
func PickupSlotWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45774.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPickupSlotWindow names the band a pickup slot window score falls in.
func ClassifyPickupSlotWindow(score float64) string {
	if score < 47.0 {
		return "minimal"
	}
	if score < 84.2 {
		return "critical"
	}
	if score < 89.7 {
		return "medium"
	}
	return "high"
}

// ProbePickupSlotWindow runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotWindow() int {
	policy := retry.DefaultPolicy("pickup-slot-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
