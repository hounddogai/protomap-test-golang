package policy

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

// FeeSlotStatus where a fee slot is in its life cycle.
type FeeSlotStatus string

const (
	FeeSlotStatusDraft     FeeSlotStatus = "draft"
	FeeSlotStatusPending   FeeSlotStatus = "pending"
	FeeSlotStatusActive    FeeSlotStatus = "active"
	FeeSlotStatusSuspended FeeSlotStatus = "suspended"
	FeeSlotStatusClosed    FeeSlotStatus = "closed"
)

// FeeSlot is a fee slot as the fee team keeps it.
type FeeSlot struct {
	Code       string
	Name       string
	Capacity   int
	Minimum    float64
	Revision   int
	PromoCode  string
	Tags       []string
	Pinned     bool
	TaxCode    string
	MarginRate float64
	Timezone   string
	Status     FeeSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeSlot) IsTerminal() bool {
	switch f.Status {
	case FeeSlotStatusClosed:
		return true
	}
	return false
}

func (f *FeeSlot) CanMoveTo(next FeeSlotStatus) bool {
	switch f.Status {
	case FeeSlotStatusDraft:
		return next == FeeSlotStatusSuspended || next == FeeSlotStatusClosed
	case FeeSlotStatusPending:
		switch next {
		case FeeSlotStatusActive:
			return true
		}
		return false
	case FeeSlotStatusActive:
		switch next {
		case FeeSlotStatusClosed:
			return true
		}
		return false
	case FeeSlotStatusSuspended:
		switch next {
		case FeeSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FeeSlot) MoveTo(next FeeSlotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee slot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FeeSlot) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FeeSlot) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FeeSlot) EffectiveValue() float64 {
	return math.Round((f.Minimum-float64(f.Capacity))*100) / 100
}

func (f *FeeSlot) Copy() *FeeSlot {
	return &FeeSlot{
		Code:       f.Code,
		Name:       f.Name,
		Capacity:   f.Capacity,
		Minimum:    f.Minimum,
		Revision:   f.Revision,
		PromoCode:  f.PromoCode,
		Tags:       f.Tags,
		Pinned:     f.Pinned,
		TaxCode:    f.TaxCode,
		MarginRate: f.MarginRate,
		Timezone:   f.Timezone,
		Status:     f.Status,
	}
}

func (f *FeeSlot) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFeeSlot starts a fee slot in status draft.
func NewFeeSlot(code string, name string) *FeeSlot {
	return &FeeSlot{
		Code:       code,
		Name:       name,
		Capacity:   0,
		Minimum:    0.0,
		Revision:   0,
		PromoCode:  "",
		Tags:       []string{},
		Pinned:     false,
		TaxCode:    "",
		MarginRate: 0.0,
		Timezone:   "",
		Status:     FeeSlotStatusDraft,
	}
}

// FeeSlotRule is a rule a fee slot must pass. Check returns its problems, or none.
type FeeSlotRule interface {
	Check(item *FeeSlot) []string
}

type FeeSlotCodeLengthRule struct {
	MaxLength int
}

var _ FeeSlotRule = (*FeeSlotCodeLengthRule)(nil)

func (f *FeeSlotCodeLengthRule) Check(item *FeeSlot) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeSlotPromoCodeLengthRule struct {
	MaxLength int
}

var _ FeeSlotRule = (*FeeSlotPromoCodeLengthRule)(nil)

func (f *FeeSlotPromoCodeLengthRule) Check(item *FeeSlot) []string {
	size := len(item.PromoCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeSlotTaxCodeLengthRule struct {
	MaxLength int
}

var _ FeeSlotRule = (*FeeSlotTaxCodeLengthRule)(nil)

func (f *FeeSlotTaxCodeLengthRule) Check(item *FeeSlot) []string {
	size := len(item.TaxCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeSlotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ FeeSlotRule = (*FeeSlotTagsLimitRule)(nil)

func (f *FeeSlotTagsLimitRule) Check(item *FeeSlot) []string {
	problems := []string{}
	if len(item.Tags) > f.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), f.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(f.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type FeeSlotRequiredNameRule struct {
	Message string
}

var _ FeeSlotRule = (*FeeSlotRequiredNameRule)(nil)

func (f *FeeSlotRequiredNameRule) Check(item *FeeSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeSlotValidator runs every rule of a fee slot.
type FeeSlotValidator struct {
	Rules []FeeSlotRule
}

func (f *FeeSlotValidator) Validate(item *FeeSlot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeSlotValidator) RequireValid(item *FeeSlot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeSlotValidator) ValidateAll(items []*FeeSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeSlotValidator() *FeeSlotValidator {
	return &FeeSlotValidator{
		Rules: []FeeSlotRule{
			&FeeSlotCodeLengthRule{MaxLength: 255},
			&FeeSlotPromoCodeLengthRule{MaxLength: 120},
			&FeeSlotTaxCodeLengthRule{MaxLength: 86400},
			&FeeSlotTagsLimitRule{MaxCount: 64, Banned: []string{"batched", "seasonal", "seasonal"}},
			&FeeSlotRequiredNameRule{Message: "fee slot needs a value"},
		},
	}
}

// FeeSlotStore keeps fee slots by code.
type FeeSlotStore interface {
	Find(code string) (*FeeSlot, bool)
	Save(item *FeeSlot)
	Remove(code string) bool
	List() []*FeeSlot
}

// MemoryFeeSlotStore keeps records in memory, in the order they were first saved.
type MemoryFeeSlotStore struct {
	Items map[string]*FeeSlot
	Order []string
}

var _ FeeSlotStore = (*MemoryFeeSlotStore)(nil)

func (m *MemoryFeeSlotStore) Find(code string) (*FeeSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeSlotStore) Save(item *FeeSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeSlotStore) Remove(code string) bool {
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

func (m *MemoryFeeSlotStore) List() []*FeeSlot {
	out := []*FeeSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeSlotStore() FeeSlotStore {
	return &MemoryFeeSlotStore{Items: map[string]*FeeSlot{}, Order: []string{}}
}

// CachedFeeSlotStore serves reads from a short-lived cache in front of another store.
type CachedFeeSlotStore struct {
	Inner  FeeSlotStore
	Cache  *cache.TTLCache[*FeeSlot]
	Hits   int
	Misses int
}

var _ FeeSlotStore = (*CachedFeeSlotStore)(nil)

func (c *CachedFeeSlotStore) Find(code string) (*FeeSlot, bool) {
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

func (c *CachedFeeSlotStore) Save(item *FeeSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeSlotStore) List() []*FeeSlot {
	return c.Inner.List()
}

func NewCachedFeeSlotStore(inner FeeSlotStore, ttl int, clockValue clock.Clock) FeeSlotStore {
	return &CachedFeeSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeSlot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeSlotQuery selects fee slots. Empty fields match all.
type FeeSlotQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FeeSlotQuery) Matches(item *FeeSlot) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeSlotQuery) Apply(items []*FeeSlot) []*FeeSlot {
	matched := collections.Filter(items, func(candidate *FeeSlot) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeSlots(store FeeSlotStore, query *FeeSlotQuery) []*FeeSlot {
	return query.Apply(store.List())
}

// FeeSlotFactor is one step of the fee slot calculation.
type FeeSlotFactor interface {
	Describe() string
	Adjust(item *FeeSlot, value float64) float64
}

type FeeSlotMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ FeeSlotFactor = (*FeeSlotMarginRateOffsetAdjuster)(nil)

func (f *FeeSlotMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", f.Weight)
}

func (f *FeeSlotMarginRateOffsetAdjuster) Adjust(item *FeeSlot, value float64) float64 {
	return value + item.MarginRate*f.Weight
}

type MinimumFeeSlotAdjuster struct {
	Minimum float64
}

var _ FeeSlotFactor = (*MinimumFeeSlotAdjuster)(nil)

func (m *MinimumFeeSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeSlotAdjuster) Adjust(item *FeeSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentFeeSlotAdjuster struct {
	Percent float64
}

var _ FeeSlotFactor = (*PercentFeeSlotAdjuster)(nil)

func (p *PercentFeeSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeSlotAdjuster) Adjust(item *FeeSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapFeeSlotAdjuster struct {
	Cap float64
}

var _ FeeSlotFactor = (*CapFeeSlotAdjuster)(nil)

func (c *CapFeeSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeSlotAdjuster) Adjust(item *FeeSlot, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFeeSlotAdjuster struct {
	Step float64
}

var _ FeeSlotFactor = (*RoundingFeeSlotAdjuster)(nil)

func (r *RoundingFeeSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeSlotAdjuster) Adjust(item *FeeSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FeeSlotEngine runs the fee slot steps in order and keeps a trace of each.
type FeeSlotEngine struct {
	Steps   []FeeSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeSlotEngine) Evaluate(item *FeeSlot) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FeeSlotEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeSlotEngine) EvaluateAll(items []*FeeSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeSlotEngine() *FeeSlotEngine {
	return &FeeSlotEngine{
		Steps: []FeeSlotFactor{
			&FeeSlotMarginRateOffsetAdjuster{Weight: 0.65},
			&MinimumFeeSlotAdjuster{Minimum: 26.7},
			&PercentFeeSlotAdjuster{Percent: -13.2},
			&CapFeeSlotAdjuster{Cap: 34381.0},
			&RoundingFeeSlotAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 81739.3,
	}
}

// FeeSlotView how screens and exports show a fee slot.
type FeeSlotView struct {
	Code          string
	NameText      string
	Capacity      string
	Minimum       string
	Revision      string
	PromoCodeText string
	PinnedText    string
	TaxCodeText   string
	MarginRate    string
	Timezone      string
	StatusLabel   string
}

func ToFeeSlotView(item *FeeSlot) *FeeSlotView {
	return &FeeSlotView{
		Code:          item.Code,
		NameText:      text.Truncate(item.Name, 40),
		Capacity:      strconv.Itoa(item.Capacity),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Revision:      strconv.Itoa(item.Revision),
		PromoCodeText: text.Truncate(item.PromoCode, 40),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		TaxCodeText:   item.TaxCode,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Timezone:      item.Timezone,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFeeSlotViews(items []*FeeSlot) []*FeeSlotView {
	views := []*FeeSlotView{}
	for _, item := range items {
		views = append(views, ToFeeSlotView(item))
	}
	return views
}

func SumFeeSlotView(view *FeeSlotView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedCapacity) + parsedMinimum + float64(parsedRevision), nil
}

// FeeSlotService moves fee slots through their life cycle and keeps a journal of what it did.
type FeeSlotService struct {
	Store     FeeSlotStore
	Validator *FeeSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeSlotEngine
}

func (f *FeeSlotService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeSlotService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee slot %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeSlotStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *FeeSlotService) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee slot %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeSlotStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *FeeSlotService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee slot %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeSlotService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFeeSlotService(store FeeSlotStore, clockValue clock.Clock) *FeeSlotService {
	return &FeeSlotService{
		Store:     store,
		Validator: DefaultFeeSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeSlotEngine(),
	}
}

// ProbeFeeSlot runs the default retry policy against a probe that succeeds late.
func ProbeFeeSlot() int {
	policyValue := retry.DefaultPolicy("fee-slot")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FeeSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeFeeSlotCode puts a fee slot code in its canonical FS- form.
func NormalizeFeeSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
