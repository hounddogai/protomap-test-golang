package aisleslot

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

// EndlessAisleWindowStatus where a endless aisle window is in its life cycle.
type EndlessAisleWindowStatus string

const (
	EndlessAisleWindowStatusProposed  EndlessAisleWindowStatus = "proposed"
	EndlessAisleWindowStatusApproved  EndlessAisleWindowStatus = "approved"
	EndlessAisleWindowStatusRejected  EndlessAisleWindowStatus = "rejected"
	EndlessAisleWindowStatusWithdrawn EndlessAisleWindowStatus = "withdrawn"
)

// EndlessAisleWindow is a endless aisle window as the endless aisle team keeps it.
type EndlessAisleWindow struct {
	Code         string
	Name         string
	Segment      string
	Weight       float64
	BasketSize   int
	ReorderPoint int
	Status       EndlessAisleWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleWindow) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleWindowStatusWithdrawn:
		return true
	}
	return false
}

func (e *EndlessAisleWindow) CanMoveTo(next EndlessAisleWindowStatus) bool {
	switch e.Status {
	case EndlessAisleWindowStatusProposed:
		return next == EndlessAisleWindowStatusApproved || next == EndlessAisleWindowStatusRejected
	case EndlessAisleWindowStatusApproved:
		switch next {
		case EndlessAisleWindowStatusRejected:
			return true
		}
		return false
	case EndlessAisleWindowStatusRejected:
		switch next {
		case EndlessAisleWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleWindow) MoveTo(next EndlessAisleWindowStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle window %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleWindow) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle window", e.Code)
}

func (e *EndlessAisleWindow) EffectiveTotal() float64 {
	return math.Round((float64(e.ReorderPoint)-e.Weight)*100) / 100
}

func (e *EndlessAisleWindow) Copy() *EndlessAisleWindow {
	return &EndlessAisleWindow{
		Code:         e.Code,
		Name:         e.Name,
		Segment:      e.Segment,
		Weight:       e.Weight,
		BasketSize:   e.BasketSize,
		ReorderPoint: e.ReorderPoint,
		Status:       e.Status,
	}
}

func (e *EndlessAisleWindow) GroupKey() string {
	return text.Normalize(e.Segment)
}

// NewEndlessAisleWindow starts a endless aisle window in status proposed.
func NewEndlessAisleWindow(code string, name string) *EndlessAisleWindow {
	return &EndlessAisleWindow{
		Code:         code,
		Name:         name,
		Segment:      "",
		Weight:       0.0,
		BasketSize:   0,
		ReorderPoint: 0,
		Status:       EndlessAisleWindowStatusProposed,
	}
}

// EndlessAisleWindowRule is a rule a endless aisle window must pass. Check returns its problems, or none.
type EndlessAisleWindowRule interface {
	Check(item *EndlessAisleWindow) []string
}

type EndlessAisleWindowCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowCodeLengthRule)(nil)

func (e *EndlessAisleWindowCodeLengthRule) Check(item *EndlessAisleWindow) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleWindowRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowRequiredCodeRule)(nil)

func (e *EndlessAisleWindowRequiredCodeRule) Check(item *EndlessAisleWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleWindowNameLengthRule struct {
	MaxLength int
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowNameLengthRule)(nil)

func (e *EndlessAisleWindowNameLengthRule) Check(item *EndlessAisleWindow) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleWindowSegmentLengthRule struct {
	MaxLength int
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowSegmentLengthRule)(nil)

func (e *EndlessAisleWindowSegmentLengthRule) Check(item *EndlessAisleWindow) []string {
	size := len(item.Segment)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleWindowRequiredSegmentRule struct {
	Message string
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowRequiredSegmentRule)(nil)

func (e *EndlessAisleWindowRequiredSegmentRule) Check(item *EndlessAisleWindow) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleWindowBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleWindowRule = (*EndlessAisleWindowBasketSizeRangeRule)(nil)

func (e *EndlessAisleWindowBasketSizeRangeRule) Check(item *EndlessAisleWindow) []string {
	value := item.BasketSize
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleWindowValidator runs every rule of a endless aisle window.
type EndlessAisleWindowValidator struct {
	Rules []EndlessAisleWindowRule
}

func (e *EndlessAisleWindowValidator) Validate(item *EndlessAisleWindow) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleWindowValidator) RequireValid(item *EndlessAisleWindow) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleWindowValidator) ValidateAll(items []*EndlessAisleWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleWindowValidator() *EndlessAisleWindowValidator {
	return &EndlessAisleWindowValidator{
		Rules: []EndlessAisleWindowRule{
			&EndlessAisleWindowCodeLengthRule{MaxLength: 64},
			&EndlessAisleWindowRequiredCodeRule{Message: "endless aisle window needs this field"},
			&EndlessAisleWindowNameLengthRule{MaxLength: 80},
			&EndlessAisleWindowSegmentLengthRule{MaxLength: 120},
			&EndlessAisleWindowRequiredSegmentRule{Message: "endless aisle window needs a value"},
			&EndlessAisleWindowBasketSizeRangeRule{Min: 32, Max: 64},
		},
	}
}

// EndlessAisleWindowStore keeps endless aisle windows by code.
type EndlessAisleWindowStore interface {
	Find(code string) (*EndlessAisleWindow, bool)
	Save(item *EndlessAisleWindow)
	Remove(code string) bool
	List() []*EndlessAisleWindow
}

// MemoryEndlessAisleWindowStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleWindowStore struct {
	Items map[string]*EndlessAisleWindow
	Order []string
}

var _ EndlessAisleWindowStore = (*MemoryEndlessAisleWindowStore)(nil)

func (m *MemoryEndlessAisleWindowStore) Find(code string) (*EndlessAisleWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleWindowStore) Save(item *EndlessAisleWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleWindowStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleWindowStore) List() []*EndlessAisleWindow {
	out := []*EndlessAisleWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleWindowStore() EndlessAisleWindowStore {
	return &MemoryEndlessAisleWindowStore{Items: map[string]*EndlessAisleWindow{}, Order: []string{}}
}

// CachedEndlessAisleWindowStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleWindowStore struct {
	Inner  EndlessAisleWindowStore
	Cache  *cache.TTLCache[*EndlessAisleWindow]
	Hits   int
	Misses int
}

var _ EndlessAisleWindowStore = (*CachedEndlessAisleWindowStore)(nil)

func (c *CachedEndlessAisleWindowStore) Find(code string) (*EndlessAisleWindow, bool) {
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

func (c *CachedEndlessAisleWindowStore) Save(item *EndlessAisleWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleWindowStore) List() []*EndlessAisleWindow {
	return c.Inner.List()
}

func NewCachedEndlessAisleWindowStore(inner EndlessAisleWindowStore, ttl int, clockValue clock.Clock) EndlessAisleWindowStore {
	return &CachedEndlessAisleWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleWindowQuery selects endless aisle windows. Empty fields match all.
type EndlessAisleWindowQuery struct {
	Segment       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (e *EndlessAisleWindowQuery) Matches(item *EndlessAisleWindow) bool {
	if e.Segment != "" && text.Normalize(item.Segment) != text.Normalize(e.Segment) {
		return false
	}
	if item.BasketSize < e.MinBasketSize {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleWindowQuery) Apply(items []*EndlessAisleWindow) []*EndlessAisleWindow {
	matched := collections.Filter(items, func(candidate *EndlessAisleWindow) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleWindows(store EndlessAisleWindowStore, query *EndlessAisleWindowQuery) []*EndlessAisleWindow {
	return query.Apply(store.List())
}

// EndlessAisleWindowModifier is one step of the endless aisle window calculation.
type EndlessAisleWindowModifier interface {
	Describe() string
	Adjust(item *EndlessAisleWindow, value float64) float64
}

type RoundingEndlessAisleWindowAdjuster struct {
	Step float64
}

var _ EndlessAisleWindowModifier = (*RoundingEndlessAisleWindowAdjuster)(nil)

func (r *RoundingEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleWindowAdjuster) Adjust(item *EndlessAisleWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedEndlessAisleWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleWindowModifier = (*FlaggedEndlessAisleWindowAdjuster)(nil)

func (f *FlaggedEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleWindowAdjuster) Adjust(item *EndlessAisleWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentEndlessAisleWindowAdjuster struct {
	Percent float64
}

var _ EndlessAisleWindowModifier = (*PercentEndlessAisleWindowAdjuster)(nil)

func (p *PercentEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleWindowAdjuster) Adjust(item *EndlessAisleWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// EndlessAisleWindowEngine runs the endless aisle window steps in order and keeps a trace of each.
type EndlessAisleWindowEngine struct {
	Steps   []EndlessAisleWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleWindowEngine) Compute(item *EndlessAisleWindow) float64 {
	current := item.EffectiveTotal()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleWindowEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleWindowEngine) EvaluateAll(items []*EndlessAisleWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAisleWindowEngine(flagsValue *flags.Registry) *EndlessAisleWindowEngine {
	return &EndlessAisleWindowEngine{
		Steps: []EndlessAisleWindowModifier{
			&RoundingEndlessAisleWindowAdjuster{Step: 0.5},
			&FlaggedEndlessAisleWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-window-capped",
				Percent: -0.5,
			},
			&PercentEndlessAisleWindowAdjuster{Percent: -7.7},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 84884.5,
	}
}

// EndlessAisleWindowManager moves endless aisle windows through their life cycle and keeps a journal of what
// it did.
type EndlessAisleWindowManager struct {
	Store     EndlessAisleWindowStore
	Validator *EndlessAisleWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAisleWindowEngine
}

func (e *EndlessAisleWindowManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleWindowManager) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle window %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleWindowStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (e *EndlessAisleWindowManager) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle window %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleWindowStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (e *EndlessAisleWindowManager) Evaluate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle window %v not found", code)
	}
	result := e.Engine.Compute(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAisleWindowManager) Audit(cutoff int) int {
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

func NewEndlessAisleWindowManager(store EndlessAisleWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *EndlessAisleWindowManager {
	return &EndlessAisleWindowManager{
		Store:     store,
		Validator: DefaultEndlessAisleWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAisleWindowEngine(flagsValue),
	}
}

// ClassifyEndlessAisleWindow names the band a endless aisle window score falls in.
func ClassifyEndlessAisleWindow(score float64) string {
	if score < 26.9 {
		return "minimal"
	}
	if score < 45.6 {
		return "low"
	}
	if score < 87.6 {
		return "critical"
	}
	return "medium"
}

func MergeEndlessAisleWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
