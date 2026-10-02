// Package slot holds the facing slot records of assortment's facing work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingSlotStatus where a facing slot is in its life cycle.
type FacingSlotStatus string

const (
	FacingSlotStatusProposed  FacingSlotStatus = "proposed"
	FacingSlotStatusApproved  FacingSlotStatus = "approved"
	FacingSlotStatusRejected  FacingSlotStatus = "rejected"
	FacingSlotStatusWithdrawn FacingSlotStatus = "withdrawn"
)

// FacingSlot is the record of a facing slot and its current status.
type FacingSlot struct {
	Code         string
	Label        string
	TaxCode      string
	LeadTimeDays int
	Approved     bool
	Brand        string
	Rate         float64
	BasketSize   int
	MarginRate   float64
	DiscountRate float64
	Status       FacingSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingSlot) IsTerminal() bool {
	switch f.Status {
	case FacingSlotStatusWithdrawn:
		return true
	}
	return false
}

func (f *FacingSlot) CanMoveTo(next FacingSlotStatus) bool {
	switch f.Status {
	case FacingSlotStatusProposed:
		return next == FacingSlotStatusRejected || next == FacingSlotStatusWithdrawn
	case FacingSlotStatusApproved:
		switch next {
		case FacingSlotStatusRejected, FacingSlotStatusWithdrawn:
			return true
		}
		return false
	case FacingSlotStatusRejected:
		switch next {
		case FacingSlotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FacingSlot) MoveTo(next FacingSlotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing slot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "facing slot", f.Code)
}

func (f *FacingSlot) WeightedVolume() float64 {
	return math.Round((float64(f.BasketSize)-f.Rate)*100) / 100
}

func (f *FacingSlot) Copy() *FacingSlot {
	return &FacingSlot{
		Code:         f.Code,
		Label:        f.Label,
		TaxCode:      f.TaxCode,
		LeadTimeDays: f.LeadTimeDays,
		Approved:     f.Approved,
		Brand:        f.Brand,
		Rate:         f.Rate,
		BasketSize:   f.BasketSize,
		MarginRate:   f.MarginRate,
		DiscountRate: f.DiscountRate,
		Status:       f.Status,
	}
}

func (f *FacingSlot) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingSlot starts a facing slot in status proposed.
func NewFacingSlot(code string, label string) *FacingSlot {
	return &FacingSlot{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		LeadTimeDays: 0,
		Approved:     false,
		Brand:        "",
		Rate:         0.0,
		BasketSize:   0,
		MarginRate:   0.0,
		DiscountRate: 0.0,
		Status:       FacingSlotStatusProposed,
	}
}

// FacingSlotRule is a rule a facing slot must pass. Check returns its problems, or none.
type FacingSlotRule interface {
	Check(item *FacingSlot) []string
}

type FacingSlotCodeLengthRule struct {
	MaxLength int
}

var _ FacingSlotRule = (*FacingSlotCodeLengthRule)(nil)

func (f *FacingSlotCodeLengthRule) Check(item *FacingSlot) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingSlotRequiredLabelRule struct {
	Message string
}

var _ FacingSlotRule = (*FacingSlotRequiredLabelRule)(nil)

func (f *FacingSlotRequiredLabelRule) Check(item *FacingSlot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingSlotMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ FacingSlotRule = (*FacingSlotMarginRateRangeRule)(nil)

func (f *FacingSlotMarginRateRangeRule) Check(item *FacingSlot) []string {
	value := item.MarginRate
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingSlotRequiredBrandRule struct {
	Message string
}

var _ FacingSlotRule = (*FacingSlotRequiredBrandRule)(nil)

func (f *FacingSlotRequiredBrandRule) Check(item *FacingSlot) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingSlotTaxCodeLengthRule struct {
	MaxLength int
}

var _ FacingSlotRule = (*FacingSlotTaxCodeLengthRule)(nil)

func (f *FacingSlotTaxCodeLengthRule) Check(item *FacingSlot) []string {
	size := len(item.TaxCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingSlotRateRangeRule struct {
	Min float64
	Max float64
}

var _ FacingSlotRule = (*FacingSlotRateRangeRule)(nil)

func (f *FacingSlotRateRangeRule) Check(item *FacingSlot) []string {
	value := item.Rate
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FacingSlotValidator runs every rule of a facing slot.
type FacingSlotValidator struct {
	Rules []FacingSlotRule
}

func (f *FacingSlotValidator) Validate(item *FacingSlot) []string {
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

func (f *FacingSlotValidator) RequireValid(item *FacingSlot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingSlotValidator) ValidateAll(items []*FacingSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingSlotValidator() *FacingSlotValidator {
	return &FacingSlotValidator{
		Rules: []FacingSlotRule{
			&FacingSlotCodeLengthRule{MaxLength: 1000},
			&FacingSlotRequiredLabelRule{Message: "facing slot needs an entry"},
			&FacingSlotMarginRateRangeRule{Min: 9.0, Max: 4319.4},
			&FacingSlotRequiredBrandRule{Message: "facing slot needs a value"},
			&FacingSlotTaxCodeLengthRule{MaxLength: 120},
			&FacingSlotRateRangeRule{Min: 7.3, Max: 1729.6},
		},
	}
}

// FacingSlotStore keeps facing slots by code.
type FacingSlotStore interface {
	Find(code string) (*FacingSlot, bool)
	Save(item *FacingSlot)
	Remove(code string) bool
	List() []*FacingSlot
}

// MemoryFacingSlotStore keeps records in memory, in the order they were first saved.
type MemoryFacingSlotStore struct {
	Items map[string]*FacingSlot
	Order []string
}

var _ FacingSlotStore = (*MemoryFacingSlotStore)(nil)

func (m *MemoryFacingSlotStore) Find(code string) (*FacingSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingSlotStore) Save(item *FacingSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingSlotStore) Remove(code string) bool {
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

func (m *MemoryFacingSlotStore) List() []*FacingSlot {
	out := []*FacingSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingSlotStore() FacingSlotStore {
	return &MemoryFacingSlotStore{Items: map[string]*FacingSlot{}, Order: []string{}}
}

// CachedFacingSlotStore serves reads from a short-lived cache in front of another store.
type CachedFacingSlotStore struct {
	Inner  FacingSlotStore
	Cache  *cache.TTLCache[*FacingSlot]
	Hits   int
	Misses int
}

var _ FacingSlotStore = (*CachedFacingSlotStore)(nil)

func (c *CachedFacingSlotStore) Find(code string) (*FacingSlot, bool) {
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

func (c *CachedFacingSlotStore) Save(item *FacingSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingSlotStore) List() []*FacingSlot {
	return c.Inner.List()
}

func NewCachedFacingSlotStore(inner FacingSlotStore, ttl int, clockValue clock.Clock) FacingSlotStore {
	return &CachedFacingSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingSlot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingSlotQuery selects facing slots. Empty fields match all.
type FacingSlotQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FacingSlotQuery) Matches(item *FacingSlot) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingSlotQuery) Apply(items []*FacingSlot) []*FacingSlot {
	matched := collections.Filter(items, func(candidate *FacingSlot) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingSlots(store FacingSlotStore, query *FacingSlotQuery) []*FacingSlot {
	return query.Apply(store.List())
}

// FacingSlotAdjuster is one step of the facing slot calculation.
type FacingSlotAdjuster interface {
	Describe() string
	Adjust(item *FacingSlot, value float64) float64
}

type CapFacingSlotAdjuster struct {
	Cap float64
}

var _ FacingSlotAdjuster = (*CapFacingSlotAdjuster)(nil)

func (c *CapFacingSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFacingSlotAdjuster struct {
	Percent float64
}

var _ FacingSlotAdjuster = (*PercentFacingSlotAdjuster)(nil)

func (p *PercentFacingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFacingSlotAdjuster struct {
	Minimum float64
}

var _ FacingSlotAdjuster = (*MinimumFacingSlotAdjuster)(nil)

func (m *MinimumFacingSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredFacingSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingSlotAdjuster = (*TieredFacingSlotAdjuster)(nil)

func (tfsa *TieredFacingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfsa.Bounds))
}

func (tfsa *TieredFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	for index := range len(tfsa.Bounds) {
		if value <= tfsa.Bounds[index] && index < len(tfsa.Rates) {
			return value * tfsa.Rates[index]
		}
	}
	return value
}

type LabelFacingSlotAdjuster struct {
	Factors map[string]float64
}

var _ FacingSlotAdjuster = (*LabelFacingSlotAdjuster)(nil)

func (l *LabelFacingSlotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFacingSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingSlotAdjuster = (*FlaggedFacingSlotAdjuster)(nil)

func (f *FlaggedFacingSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingSlotAdjuster) Adjust(item *FacingSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FacingSlotEngine runs the facing slot steps in order and keeps a trace of each.
type FacingSlotEngine struct {
	Steps   []FacingSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingSlotEngine) Evaluate(item *FacingSlot) float64 {
	current := item.WeightedVolume()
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

func (f *FacingSlotEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingSlotEngine) EvaluateAll(items []*FacingSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFacingSlotEngine(flagsValue *flags.Registry) *FacingSlotEngine {
	return &FacingSlotEngine{
		Steps: []FacingSlotAdjuster{
			&CapFacingSlotAdjuster{Cap: 19816.0},
			&PercentFacingSlotAdjuster{Percent: 6.5},
			&MinimumFacingSlotAdjuster{Minimum: 31.5},
			&TieredFacingSlotAdjuster{
				Bounds: []float64{1031.0, 1239.0, 3157.0, 4795.0},
				Rates:  []float64{0.93, 1.04, 1.0, 1.08},
			},
			&LabelFacingSlotAdjuster{Factors: map[string]float64{"north": 1.25, "east": 1.39, "south": 0.85}},
			&FlaggedFacingSlotAdjuster{Flags: flagsValue, Flag: "facing-slot-global", Percent: 2.1},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 49120.6,
	}
}

// FacingSlotView how screens and exports show a facing slot.
type FacingSlotView struct {
	Code           string
	LabelText      string
	TaxCode        string
	LeadTimeDays   string
	Approved       string
	BrandText      string
	Rate           string
	BasketSize     string
	MarginRateText string
	DiscountRate   string
	StatusLabel    string
}

func ToFacingSlotView(item *FacingSlot) *FacingSlotView {
	return &FacingSlotView{
		Code:           text.Truncate(item.Code, 120),
		LabelText:      item.Label,
		TaxCode:        item.TaxCode,
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		Approved:       fmt.Sprintf("%v", item.Approved),
		BrandText:      item.Brand,
		Rate:           strconv.FormatFloat(item.Rate, 'f', 2, 64),
		BasketSize:     strconv.Itoa(item.BasketSize),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToFacingSlotViews(items []*FacingSlot) []*FacingSlotView {
	views := []*FacingSlotView{}
	for _, item := range items {
		views = append(views, ToFacingSlotView(item))
	}
	return views
}

func SumFacingSlotView(view *FacingSlotView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedRate + float64(parsedBasketSize), nil
}

// FacingSlotWorkflow moves facing slots through their life cycle and keeps a journal of what it did.
type FacingSlotWorkflow struct {
	Store     FacingSlotStore
	Validator *FacingSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingSlotEngine
}

func (f *FacingSlotWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingSlotWorkflow) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing slot %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingSlotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FacingSlotWorkflow) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing slot %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingSlotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FacingSlotWorkflow) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing slot %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingSlotWorkflow) ReviewStale(cutoff int) int {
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

func NewFacingSlotWorkflow(store FacingSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingSlotWorkflow {
	return &FacingSlotWorkflow{
		Store:     store,
		Validator: DefaultFacingSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingSlotEngine(flagsValue),
	}
}

func FacingSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFacingSlot names the band a facing slot score falls in.
func ClassifyFacingSlot(score float64) string {
	if score < 24.8 {
		return "ok"
	}
	if score < 45.0 {
		return "critical"
	}
	if score < 61.2 {
		return "elevated"
	}
	if score < 91.5 {
		return "minimal"
	}
	return "low"
}

// NormalizeFacingSlotCode puts a facing slot code in its canonical FS- form.
func NormalizeFacingSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
