// Package slot holds the adaptive ship from store slot records of omnichannel's ship from store work, and the
// rules, stores, and calculations around them.
package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveShipFromStoreSlotStatus where a adaptive ship from store slot is in its life cycle.
type AdaptiveShipFromStoreSlotStatus string

const (
	AdaptiveShipFromStoreSlotStatusOpen     AdaptiveShipFromStoreSlotStatus = "open"
	AdaptiveShipFromStoreSlotStatusInReview AdaptiveShipFromStoreSlotStatus = "in_review"
	AdaptiveShipFromStoreSlotStatusResolved AdaptiveShipFromStoreSlotStatus = "resolved"
	AdaptiveShipFromStoreSlotStatusReopened AdaptiveShipFromStoreSlotStatus = "reopened"
	AdaptiveShipFromStoreSlotStatusArchived AdaptiveShipFromStoreSlotStatus = "archived"
)

// AdaptiveShipFromStoreSlot is a adaptive ship from store slot. Its code is unique within a tenant.
type AdaptiveShipFromStoreSlot struct {
	Code       string
	Title      string
	Currency   string
	Priority   int
	VendorID   string
	Sequence   int
	Label      string
	FloorValue float64
	Status     AdaptiveShipFromStoreSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveShipFromStoreSlot) IsTerminal() bool {
	switch a.Status {
	case AdaptiveShipFromStoreSlotStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveShipFromStoreSlot) CanMoveTo(next AdaptiveShipFromStoreSlotStatus) bool {
	switch a.Status {
	case AdaptiveShipFromStoreSlotStatusOpen:
		switch next {
		case AdaptiveShipFromStoreSlotStatusResolved:
			return true
		}
		return false
	case AdaptiveShipFromStoreSlotStatusInReview:
		return next == AdaptiveShipFromStoreSlotStatusReopened
	case AdaptiveShipFromStoreSlotStatusResolved:
		return next == AdaptiveShipFromStoreSlotStatusReopened
	case AdaptiveShipFromStoreSlotStatusReopened:
		return next == AdaptiveShipFromStoreSlotStatusArchived
	}
	return false
}

func (a *AdaptiveShipFromStoreSlot) MoveTo(next AdaptiveShipFromStoreSlotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive ship from store slot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveShipFromStoreSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "adaptive ship from store slot", a.Code)
}

func (a *AdaptiveShipFromStoreSlot) WeightedVolume() float64 {
	return math.Round(float64(a.Sequence)*float64(a.Priority)*100) / 100
}

func (a *AdaptiveShipFromStoreSlot) Copy() *AdaptiveShipFromStoreSlot {
	return &AdaptiveShipFromStoreSlot{
		Code:       a.Code,
		Title:      a.Title,
		Currency:   a.Currency,
		Priority:   a.Priority,
		VendorID:   a.VendorID,
		Sequence:   a.Sequence,
		Label:      a.Label,
		FloorValue: a.FloorValue,
		Status:     a.Status,
	}
}

func (a *AdaptiveShipFromStoreSlot) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveShipFromStoreSlot starts a adaptive ship from store slot in status open.
func NewAdaptiveShipFromStoreSlot(code string, title string) *AdaptiveShipFromStoreSlot {
	return &AdaptiveShipFromStoreSlot{
		Code:       code,
		Title:      title,
		Currency:   "",
		Priority:   0,
		VendorID:   "",
		Sequence:   0,
		Label:      "",
		FloorValue: 0.0,
		Status:     AdaptiveShipFromStoreSlotStatusOpen,
	}
}

// AdaptiveShipFromStoreSlotRule is a rule a adaptive ship from store slot must pass. Check returns its
// problems, or none.
type AdaptiveShipFromStoreSlotRule interface {
	Check(item *AdaptiveShipFromStoreSlot) []string
}

type AdaptiveShipFromStoreSlotCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotCodePrefixRule)(nil)

func (a *AdaptiveShipFromStoreSlotCodePrefixRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveShipFromStoreSlotRequiredCurrencyRule struct {
	Message string
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotRequiredCurrencyRule)(nil)

func (a *AdaptiveShipFromStoreSlotRequiredCurrencyRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveShipFromStoreSlotRequiredCodeRule struct {
	Message string
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotRequiredCodeRule)(nil)

func (a *AdaptiveShipFromStoreSlotRequiredCodeRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveShipFromStoreSlotSequenceRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotSequenceRangeRule)(nil)

func (a *AdaptiveShipFromStoreSlotSequenceRangeRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	value := item.Sequence
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveShipFromStoreSlotCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotCodeLengthRule)(nil)

func (a *AdaptiveShipFromStoreSlotCodeLengthRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveShipFromStoreSlotFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveShipFromStoreSlotRule = (*AdaptiveShipFromStoreSlotFloorValueRangeRule)(nil)

func (a *AdaptiveShipFromStoreSlotFloorValueRangeRule) Check(item *AdaptiveShipFromStoreSlot) []string {
	value := item.FloorValue
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveShipFromStoreSlotValidator runs every rule of a adaptive ship from store slot.
type AdaptiveShipFromStoreSlotValidator struct {
	Rules []AdaptiveShipFromStoreSlotRule
}

func (a *AdaptiveShipFromStoreSlotValidator) Validate(item *AdaptiveShipFromStoreSlot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AdaptiveShipFromStoreSlotValidator) RequireValid(item *AdaptiveShipFromStoreSlot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveShipFromStoreSlotValidator) ValidateAll(items []*AdaptiveShipFromStoreSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveShipFromStoreSlotValidator() *AdaptiveShipFromStoreSlotValidator {
	return &AdaptiveShipFromStoreSlotValidator{
		Rules: []AdaptiveShipFromStoreSlotRule{
			&AdaptiveShipFromStoreSlotCodePrefixRule{Prefix: "X"},
			&AdaptiveShipFromStoreSlotRequiredCurrencyRule{
				Message: "adaptive ship from store slot needs an entry",
			},
			&AdaptiveShipFromStoreSlotRequiredCodeRule{Message: "adaptive ship from store slot needs an entry"},
			&AdaptiveShipFromStoreSlotSequenceRangeRule{Min: 32, Max: 120},
			&AdaptiveShipFromStoreSlotCodeLengthRule{MaxLength: 3600},
			&AdaptiveShipFromStoreSlotFloorValueRangeRule{Min: 7.1, Max: 87.6},
		},
	}
}

// AdaptiveShipFromStoreSlotStore keeps adaptive ship from store slots by code.
type AdaptiveShipFromStoreSlotStore interface {
	Find(code string) (*AdaptiveShipFromStoreSlot, bool)
	Save(item *AdaptiveShipFromStoreSlot)
	Remove(code string) bool
	List() []*AdaptiveShipFromStoreSlot
}

// MemoryAdaptiveShipFromStoreSlotStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveShipFromStoreSlotStore struct {
	Items map[string]*AdaptiveShipFromStoreSlot
	Order []string
}

var _ AdaptiveShipFromStoreSlotStore = (*MemoryAdaptiveShipFromStoreSlotStore)(nil)

func (m *MemoryAdaptiveShipFromStoreSlotStore) Find(code string) (*AdaptiveShipFromStoreSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveShipFromStoreSlotStore) Save(item *AdaptiveShipFromStoreSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveShipFromStoreSlotStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveShipFromStoreSlotStore) List() []*AdaptiveShipFromStoreSlot {
	out := []*AdaptiveShipFromStoreSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveShipFromStoreSlotStore() AdaptiveShipFromStoreSlotStore {
	return &MemoryAdaptiveShipFromStoreSlotStore{
		Items: map[string]*AdaptiveShipFromStoreSlot{},
		Order: []string{},
	}
}

// CachedAdaptiveShipFromStoreSlotStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveShipFromStoreSlotStore struct {
	Inner  AdaptiveShipFromStoreSlotStore
	Cache  *cache.TTLCache[*AdaptiveShipFromStoreSlot]
	Hits   int
	Misses int
}

var _ AdaptiveShipFromStoreSlotStore = (*CachedAdaptiveShipFromStoreSlotStore)(nil)

func (c *CachedAdaptiveShipFromStoreSlotStore) Find(code string) (*AdaptiveShipFromStoreSlot, bool) {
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

func (c *CachedAdaptiveShipFromStoreSlotStore) Save(item *AdaptiveShipFromStoreSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveShipFromStoreSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveShipFromStoreSlotStore) List() []*AdaptiveShipFromStoreSlot {
	return c.Inner.List()
}

func NewCachedAdaptiveShipFromStoreSlotStore(inner AdaptiveShipFromStoreSlotStore, ttl int, clockValue clock.Clock) AdaptiveShipFromStoreSlotStore {
	return &CachedAdaptiveShipFromStoreSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveShipFromStoreSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveShipFromStoreSlotQuery selects adaptive ship from store slots. Empty fields match all.
type AdaptiveShipFromStoreSlotQuery struct {
	Title       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveShipFromStoreSlotQuery) Matches(item *AdaptiveShipFromStoreSlot) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Sequence < a.MinSequence {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveShipFromStoreSlotQuery) Apply(items []*AdaptiveShipFromStoreSlot) []*AdaptiveShipFromStoreSlot {
	matched := collections.Filter(items, func(candidate *AdaptiveShipFromStoreSlot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveShipFromStoreSlots(store AdaptiveShipFromStoreSlotStore, query *AdaptiveShipFromStoreSlotQuery) []*AdaptiveShipFromStoreSlot {
	return query.Apply(store.List())
}

// AdaptiveShipFromStoreSlotFactor is one step of the adaptive ship from store slot calculation.
type AdaptiveShipFromStoreSlotFactor interface {
	Describe() string
	Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64
}

type RoundingAdaptiveShipFromStoreSlotAdjuster struct {
	Step float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*RoundingAdaptiveShipFromStoreSlotAdjuster)(nil)

func (r *RoundingAdaptiveShipFromStoreSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveShipFromStoreSlotAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleAdaptiveShipFromStoreSlotAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*TitleAdaptiveShipFromStoreSlotAdjuster)(nil)

func (tasfssa *TitleAdaptiveShipFromStoreSlotAdjuster) Describe() string {
	return "by title"
}

func (tasfssa *TitleAdaptiveShipFromStoreSlotAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	factor, ok := tasfssa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAdaptiveShipFromStoreSlotAdjuster struct {
	Cap float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*CapAdaptiveShipFromStoreSlotAdjuster)(nil)

func (c *CapAdaptiveShipFromStoreSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveShipFromStoreSlotAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAdaptiveShipFromStoreSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*TieredAdaptiveShipFromStoreSlotAdjuster)(nil)

func (tasfssa *TieredAdaptiveShipFromStoreSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasfssa.Bounds))
}

func (tasfssa *TieredAdaptiveShipFromStoreSlotAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	for index := range len(tasfssa.Bounds) {
		if value <= tasfssa.Bounds[index] && index < len(tasfssa.Rates) {
			return value * tasfssa.Rates[index]
		}
	}
	return value
}

type MinimumAdaptiveShipFromStoreSlotAdjuster struct {
	Minimum float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*MinimumAdaptiveShipFromStoreSlotAdjuster)(nil)

func (m *MinimumAdaptiveShipFromStoreSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveShipFromStoreSlotAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type AdaptiveShipFromStoreSlotFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveShipFromStoreSlotFactor = (*AdaptiveShipFromStoreSlotFloorValueOffsetAdjuster)(nil)

func (a *AdaptiveShipFromStoreSlotFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", a.Weight)
}

func (a *AdaptiveShipFromStoreSlotFloorValueOffsetAdjuster) Adjust(item *AdaptiveShipFromStoreSlot, value float64) float64 {
	return value + item.FloorValue*a.Weight
}

// AdaptiveShipFromStoreSlotEngine runs the adaptive ship from store slot steps in order and keeps a trace of
// each.
type AdaptiveShipFromStoreSlotEngine struct {
	Steps   []AdaptiveShipFromStoreSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveShipFromStoreSlotEngine) Evaluate(item *AdaptiveShipFromStoreSlot) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveShipFromStoreSlotEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveShipFromStoreSlotEngine) EvaluateAll(items []*AdaptiveShipFromStoreSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveShipFromStoreSlotEngine() *AdaptiveShipFromStoreSlotEngine {
	return &AdaptiveShipFromStoreSlotEngine{
		Steps: []AdaptiveShipFromStoreSlotFactor{
			&RoundingAdaptiveShipFromStoreSlotAdjuster{Step: 0.1},
			&TitleAdaptiveShipFromStoreSlotAdjuster{Factors: map[string]float64{"north": 1.16}},
			&CapAdaptiveShipFromStoreSlotAdjuster{Cap: 44706.0},
			&TieredAdaptiveShipFromStoreSlotAdjuster{
				Bounds: []float64{1789.0, 4188.0},
				Rates:  []float64{0.92, 1.14},
			},
			&MinimumAdaptiveShipFromStoreSlotAdjuster{Minimum: 2.9},
			&AdaptiveShipFromStoreSlotFloorValueOffsetAdjuster{Weight: 0.6},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 83016.9,
	}
}

// AdaptiveShipFromStoreSlotView how screens and exports show a adaptive ship from store slot.
type AdaptiveShipFromStoreSlotView struct {
	CodeText     string
	Title        string
	Currency     string
	PriorityText string
	VendorIDText string
	Sequence     string
	Label        string
	FloorValue   string
	StatusLabel  string
}

func ToAdaptiveShipFromStoreSlotView(item *AdaptiveShipFromStoreSlot) *AdaptiveShipFromStoreSlotView {
	return &AdaptiveShipFromStoreSlotView{
		CodeText:     text.Truncate(item.Code, 120),
		Title:        text.Truncate(item.Title, 120),
		Currency:     item.Currency,
		PriorityText: strconv.Itoa(item.Priority),
		VendorIDText: text.Truncate(item.VendorID, 80),
		Sequence:     strconv.Itoa(item.Sequence),
		Label:        item.Label,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveShipFromStoreSlotViews(items []*AdaptiveShipFromStoreSlot) []*AdaptiveShipFromStoreSlotView {
	views := []*AdaptiveShipFromStoreSlotView{}
	for _, item := range items {
		views = append(views, ToAdaptiveShipFromStoreSlotView(item))
	}
	return views
}

func SumAdaptiveShipFromStoreSlotView(view *AdaptiveShipFromStoreSlotView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedPriority) + float64(parsedSequence) + parsedFloorValue, nil
}

// AdaptiveShipFromStoreSlotWorkflow moves adaptive ship from store slots through their life cycle and keeps a
// journal of what it did.
type AdaptiveShipFromStoreSlotWorkflow struct {
	Store     AdaptiveShipFromStoreSlotStore
	Validator *AdaptiveShipFromStoreSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveShipFromStoreSlotEngine
}

func (a *AdaptiveShipFromStoreSlotWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveShipFromStoreSlotWorkflow) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive ship from store slot %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveShipFromStoreSlotStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AdaptiveShipFromStoreSlotWorkflow) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive ship from store slot %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveShipFromStoreSlotStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AdaptiveShipFromStoreSlotWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive ship from store slot %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveShipFromStoreSlotWorkflow) ReviewStale(cutoff int) int {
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

func NewAdaptiveShipFromStoreSlotWorkflow(store AdaptiveShipFromStoreSlotStore, clockValue clock.Clock) *AdaptiveShipFromStoreSlotWorkflow {
	return &AdaptiveShipFromStoreSlotWorkflow{
		Store:     store,
		Validator: DefaultAdaptiveShipFromStoreSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveShipFromStoreSlotEngine(),
	}
}

func AdaptiveShipFromStoreSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// AdaptiveShipFromStoreSlotBudgetFit counts how many amounts fit in a budget of 65897.0, in order.
func AdaptiveShipFromStoreSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65897.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeAdaptiveShipFromStoreSlot runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveShipFromStoreSlot() int {
	policy := retry.DefaultPolicy("adaptive-ship-from-store-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAdaptiveShipFromStoreSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
