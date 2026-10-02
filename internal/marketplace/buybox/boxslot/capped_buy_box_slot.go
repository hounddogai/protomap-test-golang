package boxslot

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

// CappedBuyBoxSlotStatus where a capped buy box slot is in its life cycle.
type CappedBuyBoxSlotStatus string

const (
	CappedBuyBoxSlotStatusCreated   CappedBuyBoxSlotStatus = "created"
	CappedBuyBoxSlotStatusValidated CappedBuyBoxSlotStatus = "validated"
	CappedBuyBoxSlotStatusPublished CappedBuyBoxSlotStatus = "published"
	CappedBuyBoxSlotStatusRetired   CappedBuyBoxSlotStatus = "retired"
)

// CappedBuyBoxSlot is a capped buy box slot. Its code is unique within a tenant.
type CappedBuyBoxSlot struct {
	Code      string
	Title     string
	PromoCode string
	Tags      []string
	Unit      string
	Threshold float64
	Visible   bool
	Rate      float64
	StoreID   string
	Status    CappedBuyBoxSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedBuyBoxSlot) IsTerminal() bool {
	switch c.Status {
	case CappedBuyBoxSlotStatusRetired:
		return true
	}
	return false
}

func (c *CappedBuyBoxSlot) CanMoveTo(next CappedBuyBoxSlotStatus) bool {
	switch c.Status {
	case CappedBuyBoxSlotStatusCreated:
		switch next {
		case CappedBuyBoxSlotStatusValidated, CappedBuyBoxSlotStatusRetired:
			return true
		}
		return false
	case CappedBuyBoxSlotStatusValidated:
		return next == CappedBuyBoxSlotStatusPublished || next == CappedBuyBoxSlotStatusRetired
	case CappedBuyBoxSlotStatusPublished:
		switch next {
		case CappedBuyBoxSlotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedBuyBoxSlot) MoveTo(next CappedBuyBoxSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped buy box slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedBuyBoxSlot) Label() string {
	return fmt.Sprintf("%v %v", "capped buy box slot", c.Code)
}

func (c *CappedBuyBoxSlot) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedBuyBoxSlot) NetTotal() float64 {
	return math.Round(c.Threshold*c.Rate*100) / 100
}

func (c *CappedBuyBoxSlot) Copy() *CappedBuyBoxSlot {
	return &CappedBuyBoxSlot{
		Code:      c.Code,
		Title:     c.Title,
		PromoCode: c.PromoCode,
		Tags:      c.Tags,
		Unit:      c.Unit,
		Threshold: c.Threshold,
		Visible:   c.Visible,
		Rate:      c.Rate,
		StoreID:   c.StoreID,
		Status:    c.Status,
	}
}

func (c *CappedBuyBoxSlot) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedBuyBoxSlot starts a capped buy box slot in status created.
func NewCappedBuyBoxSlot(code string, title string) *CappedBuyBoxSlot {
	return &CappedBuyBoxSlot{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Tags:      []string{},
		Unit:      "",
		Threshold: 0.0,
		Visible:   false,
		Rate:      0.0,
		StoreID:   "",
		Status:    CappedBuyBoxSlotStatusCreated,
	}
}

// CappedBuyBoxSlotRule is a rule a capped buy box slot must pass. Check returns its problems, or none.
type CappedBuyBoxSlotRule interface {
	Check(item *CappedBuyBoxSlot) []string
}

type CappedBuyBoxSlotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ CappedBuyBoxSlotRule = (*CappedBuyBoxSlotTagsLimitRule)(nil)

func (c *CappedBuyBoxSlotTagsLimitRule) Check(item *CappedBuyBoxSlot) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type CappedBuyBoxSlotUnitLengthRule struct {
	MaxLength int
}

var _ CappedBuyBoxSlotRule = (*CappedBuyBoxSlotUnitLengthRule)(nil)

func (c *CappedBuyBoxSlotUnitLengthRule) Check(item *CappedBuyBoxSlot) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedBuyBoxSlotRateRangeRule struct {
	Min float64
	Max float64
}

var _ CappedBuyBoxSlotRule = (*CappedBuyBoxSlotRateRangeRule)(nil)

func (c *CappedBuyBoxSlotRateRangeRule) Check(item *CappedBuyBoxSlot) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedBuyBoxSlotRequiredPromoCodeRule struct {
	Message string
}

var _ CappedBuyBoxSlotRule = (*CappedBuyBoxSlotRequiredPromoCodeRule)(nil)

func (c *CappedBuyBoxSlotRequiredPromoCodeRule) Check(item *CappedBuyBoxSlot) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedBuyBoxSlotCodeLengthRule struct {
	MaxLength int
}

var _ CappedBuyBoxSlotRule = (*CappedBuyBoxSlotCodeLengthRule)(nil)

func (c *CappedBuyBoxSlotCodeLengthRule) Check(item *CappedBuyBoxSlot) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedBuyBoxSlotValidator runs every rule of a capped buy box slot.
type CappedBuyBoxSlotValidator struct {
	Rules []CappedBuyBoxSlotRule
}

func (c *CappedBuyBoxSlotValidator) Validate(item *CappedBuyBoxSlot) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedBuyBoxSlotValidator) RequireValid(item *CappedBuyBoxSlot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedBuyBoxSlotValidator) ValidateAll(items []*CappedBuyBoxSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedBuyBoxSlotValidator() *CappedBuyBoxSlotValidator {
	return &CappedBuyBoxSlotValidator{
		Rules: []CappedBuyBoxSlotRule{
			&CappedBuyBoxSlotTagsLimitRule{MaxCount: 255, Banned: []string{"primary", "batched", "global"}},
			&CappedBuyBoxSlotUnitLengthRule{MaxLength: 255},
			&CappedBuyBoxSlotRateRangeRule{Min: 0.4, Max: 4027.6},
			&CappedBuyBoxSlotRequiredPromoCodeRule{Message: "capped buy box slot needs this field"},
			&CappedBuyBoxSlotCodeLengthRule{MaxLength: 64},
		},
	}
}

// CappedBuyBoxSlotStore keeps capped buy box slots by code.
type CappedBuyBoxSlotStore interface {
	Find(code string) (*CappedBuyBoxSlot, bool)
	Save(item *CappedBuyBoxSlot)
	Remove(code string) bool
	List() []*CappedBuyBoxSlot
}

// MemoryCappedBuyBoxSlotStore keeps records in memory, in the order they were first saved.
type MemoryCappedBuyBoxSlotStore struct {
	Items map[string]*CappedBuyBoxSlot
	Order []string
}

var _ CappedBuyBoxSlotStore = (*MemoryCappedBuyBoxSlotStore)(nil)

func (m *MemoryCappedBuyBoxSlotStore) Find(code string) (*CappedBuyBoxSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedBuyBoxSlotStore) Save(item *CappedBuyBoxSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedBuyBoxSlotStore) Remove(code string) bool {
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

func (m *MemoryCappedBuyBoxSlotStore) List() []*CappedBuyBoxSlot {
	out := []*CappedBuyBoxSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedBuyBoxSlotStore() CappedBuyBoxSlotStore {
	return &MemoryCappedBuyBoxSlotStore{Items: map[string]*CappedBuyBoxSlot{}, Order: []string{}}
}

// CachedCappedBuyBoxSlotStore serves reads from a short-lived cache in front of another store.
type CachedCappedBuyBoxSlotStore struct {
	Inner  CappedBuyBoxSlotStore
	Cache  *cache.TTLCache[*CappedBuyBoxSlot]
	Hits   int
	Misses int
}

var _ CappedBuyBoxSlotStore = (*CachedCappedBuyBoxSlotStore)(nil)

func (c *CachedCappedBuyBoxSlotStore) Find(code string) (*CappedBuyBoxSlot, bool) {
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

func (c *CachedCappedBuyBoxSlotStore) Save(item *CappedBuyBoxSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedBuyBoxSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedBuyBoxSlotStore) List() []*CappedBuyBoxSlot {
	return c.Inner.List()
}

func NewCachedCappedBuyBoxSlotStore(inner CappedBuyBoxSlotStore, ttl int, clockValue clock.Clock) CappedBuyBoxSlotStore {
	return &CachedCappedBuyBoxSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedBuyBoxSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedBuyBoxSlotQuery selects capped buy box slots. Empty fields match all.
type CappedBuyBoxSlotQuery struct {
	Unit     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *CappedBuyBoxSlotQuery) Matches(item *CappedBuyBoxSlot) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedBuyBoxSlotQuery) Apply(items []*CappedBuyBoxSlot) []*CappedBuyBoxSlot {
	matched := collections.Filter(items, func(candidate *CappedBuyBoxSlot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedBuyBoxSlots(store CappedBuyBoxSlotStore, query *CappedBuyBoxSlotQuery) []*CappedBuyBoxSlot {
	return query.Apply(store.List())
}

// CappedBuyBoxSlotAdjuster is one step of the capped buy box slot calculation.
type CappedBuyBoxSlotAdjuster interface {
	Describe() string
	Adjust(item *CappedBuyBoxSlot, value float64) float64
}

type CapCappedBuyBoxSlotAdjuster struct {
	Cap float64
}

var _ CappedBuyBoxSlotAdjuster = (*CapCappedBuyBoxSlotAdjuster)(nil)

func (c *CapCappedBuyBoxSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedBuyBoxSlotAdjuster) Adjust(item *CappedBuyBoxSlot, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCappedBuyBoxSlotAdjuster struct {
	Step float64
}

var _ CappedBuyBoxSlotAdjuster = (*RoundingCappedBuyBoxSlotAdjuster)(nil)

func (r *RoundingCappedBuyBoxSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedBuyBoxSlotAdjuster) Adjust(item *CappedBuyBoxSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitCappedBuyBoxSlotAdjuster struct {
	Factors map[string]float64
}

var _ CappedBuyBoxSlotAdjuster = (*UnitCappedBuyBoxSlotAdjuster)(nil)

func (u *UnitCappedBuyBoxSlotAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCappedBuyBoxSlotAdjuster) Adjust(item *CappedBuyBoxSlot, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCappedBuyBoxSlotAdjuster struct {
	Minimum float64
}

var _ CappedBuyBoxSlotAdjuster = (*MinimumCappedBuyBoxSlotAdjuster)(nil)

func (m *MinimumCappedBuyBoxSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedBuyBoxSlotAdjuster) Adjust(item *CappedBuyBoxSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedBuyBoxSlotEngine runs the capped buy box slot steps in order and keeps a trace of each.
type CappedBuyBoxSlotEngine struct {
	Steps   []CappedBuyBoxSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedBuyBoxSlotEngine) Run(item *CappedBuyBoxSlot) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedBuyBoxSlotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedBuyBoxSlotEngine) EvaluateAll(items []*CappedBuyBoxSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedBuyBoxSlotEngine() *CappedBuyBoxSlotEngine {
	return &CappedBuyBoxSlotEngine{
		Steps: []CappedBuyBoxSlotAdjuster{
			&CapCappedBuyBoxSlotAdjuster{Cap: 49082.0},
			&RoundingCappedBuyBoxSlotAdjuster{Step: 1.0},
			&UnitCappedBuyBoxSlotAdjuster{Factors: map[string]float64{"online": 1.28}},
			&MinimumCappedBuyBoxSlotAdjuster{Minimum: 48.4},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 99975.9,
	}
}

// CappedBuyBoxSlotService moves capped buy box slots through their life cycle and keeps a journal of what it
// did.
type CappedBuyBoxSlotService struct {
	Store     CappedBuyBoxSlotStore
	Validator *CappedBuyBoxSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedBuyBoxSlotEngine
}

func (c *CappedBuyBoxSlotService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedBuyBoxSlotService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped buy box slot %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedBuyBoxSlotStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CappedBuyBoxSlotService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped buy box slot %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedBuyBoxSlotStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CappedBuyBoxSlotService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped buy box slot %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedBuyBoxSlotService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedBuyBoxSlotService(store CappedBuyBoxSlotStore, clockValue clock.Clock) *CappedBuyBoxSlotService {
	return &CappedBuyBoxSlotService{
		Store:     store,
		Validator: DefaultCappedBuyBoxSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedBuyBoxSlotEngine(),
	}
}

func CappedBuyBoxSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CappedBuyBoxSlotBudgetFit counts how many amounts fit in a budget of 23362.0, in order.
func CappedBuyBoxSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23362.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCappedBuyBoxSlotCode puts a capped buy box slot code in its canonical CBBS- form.
func NormalizeCappedBuyBoxSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CBBS-") {
		return clean
	}
	return fmt.Sprintf("CBBS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CappedBuyBoxSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
