package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeOverrideStatus where a fee override is in its life cycle.
type FeeOverrideStatus string

const (
	FeeOverrideStatusOpen     FeeOverrideStatus = "open"
	FeeOverrideStatusInReview FeeOverrideStatus = "in_review"
	FeeOverrideStatusResolved FeeOverrideStatus = "resolved"
	FeeOverrideStatusReopened FeeOverrideStatus = "reopened"
	FeeOverrideStatusArchived FeeOverrideStatus = "archived"
)

// FeeOverride is the record of a fee override and its current status.
type FeeOverride struct {
	Code     string
	Name     string
	Discount float64
	VendorID string
	Timezone string
	Unit     string
	Capacity int
	Status   FeeOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeOverride) IsTerminal() bool {
	switch f.Status {
	case FeeOverrideStatusArchived:
		return true
	}
	return false
}

func (f *FeeOverride) CanMoveTo(next FeeOverrideStatus) bool {
	switch f.Status {
	case FeeOverrideStatusOpen:
		return next == FeeOverrideStatusArchived
	case FeeOverrideStatusInReview:
		return next == FeeOverrideStatusResolved || next == FeeOverrideStatusReopened
	case FeeOverrideStatusResolved:
		switch next {
		case FeeOverrideStatusReopened, FeeOverrideStatusArchived:
			return true
		}
		return false
	case FeeOverrideStatusReopened:
		switch next {
		case FeeOverrideStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FeeOverride) MoveTo(next FeeOverrideStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee override %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeOverride) Label() string {
	return fmt.Sprintf("%v %v", "fee override", f.Code)
}

func (f *FeeOverride) ProjectedTotal() float64 {
	return math.Round((f.Discount-float64(f.Capacity))*100) / 100
}

func (f *FeeOverride) Copy() *FeeOverride {
	return &FeeOverride{
		Code:     f.Code,
		Name:     f.Name,
		Discount: f.Discount,
		VendorID: f.VendorID,
		Timezone: f.Timezone,
		Unit:     f.Unit,
		Capacity: f.Capacity,
		Status:   f.Status,
	}
}

func (f *FeeOverride) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFeeOverride starts a fee override in status open.
func NewFeeOverride(code string, name string) *FeeOverride {
	return &FeeOverride{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		VendorID: "",
		Timezone: "",
		Unit:     "",
		Capacity: 0,
		Status:   FeeOverrideStatusOpen,
	}
}

// FeeOverrideRule is a rule a fee override must pass. Check returns its problems, or none.
type FeeOverrideRule interface {
	Check(item *FeeOverride) []string
}

type FeeOverrideAllowedNameRule struct {
	Allowed []string
}

var _ FeeOverrideRule = (*FeeOverrideAllowedNameRule)(nil)

func (f *FeeOverrideAllowedNameRule) Check(item *FeeOverride) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type FeeOverrideNameLengthRule struct {
	MaxLength int
}

var _ FeeOverrideRule = (*FeeOverrideNameLengthRule)(nil)

func (f *FeeOverrideNameLengthRule) Check(item *FeeOverride) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeOverrideRequiredCodeRule struct {
	Message string
}

var _ FeeOverrideRule = (*FeeOverrideRequiredCodeRule)(nil)

func (f *FeeOverrideRequiredCodeRule) Check(item *FeeOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeOverrideTimezoneLengthRule struct {
	MaxLength int
}

var _ FeeOverrideRule = (*FeeOverrideTimezoneLengthRule)(nil)

func (f *FeeOverrideTimezoneLengthRule) Check(item *FeeOverride) []string {
	size := len(item.Timezone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeOverrideValidator runs every rule of a fee override.
type FeeOverrideValidator struct {
	Rules []FeeOverrideRule
}

func (f *FeeOverrideValidator) Validate(item *FeeOverride) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeOverrideValidator) RequireValid(item *FeeOverride) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeOverrideValidator) ValidateAll(items []*FeeOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeOverrideValidator() *FeeOverrideValidator {
	return &FeeOverrideValidator{
		Rules: []FeeOverrideRule{
			&FeeOverrideAllowedNameRule{Allowed: []string{"batched", "default", "batched"}},
			&FeeOverrideNameLengthRule{MaxLength: 32},
			&FeeOverrideRequiredCodeRule{Message: "fee override needs an entry"},
			&FeeOverrideTimezoneLengthRule{MaxLength: 64},
		},
	}
}

// FeeOverrideStore keeps fee overrides by code.
type FeeOverrideStore interface {
	Find(code string) (*FeeOverride, bool)
	Save(item *FeeOverride)
	Remove(code string) bool
	List() []*FeeOverride
}

// MemoryFeeOverrideStore keeps records in memory, in the order they were first saved.
type MemoryFeeOverrideStore struct {
	Items map[string]*FeeOverride
	Order []string
}

var _ FeeOverrideStore = (*MemoryFeeOverrideStore)(nil)

func (m *MemoryFeeOverrideStore) Find(code string) (*FeeOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeOverrideStore) Save(item *FeeOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeOverrideStore) Remove(code string) bool {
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

func (m *MemoryFeeOverrideStore) List() []*FeeOverride {
	out := []*FeeOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeOverrideStore() FeeOverrideStore {
	return &MemoryFeeOverrideStore{Items: map[string]*FeeOverride{}, Order: []string{}}
}

// CachedFeeOverrideStore serves reads from a short-lived cache in front of another store.
type CachedFeeOverrideStore struct {
	Inner  FeeOverrideStore
	Cache  *cache.TTLCache[*FeeOverride]
	Hits   int
	Misses int
}

var _ FeeOverrideStore = (*CachedFeeOverrideStore)(nil)

func (c *CachedFeeOverrideStore) Find(code string) (*FeeOverride, bool) {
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

func (c *CachedFeeOverrideStore) Save(item *FeeOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeOverrideStore) List() []*FeeOverride {
	return c.Inner.List()
}

func NewCachedFeeOverrideStore(inner FeeOverrideStore, ttl int, clockValue clock.Clock) FeeOverrideStore {
	return &CachedFeeOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeOverrideQuery selects fee overrides. Empty fields match all.
type FeeOverrideQuery struct {
	Unit        string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *FeeOverrideQuery) Matches(item *FeeOverride) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeOverrideQuery) Apply(items []*FeeOverride) []*FeeOverride {
	matched := collections.Filter(items, func(candidate *FeeOverride) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeOverrides(store FeeOverrideStore, query *FeeOverrideQuery) []*FeeOverride {
	return query.Apply(store.List())
}

// FeeOverrideFactor is one step of the fee override calculation.
type FeeOverrideFactor interface {
	Describe() string
	Adjust(item *FeeOverride, value float64) float64
}

type TieredFeeOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeOverrideFactor = (*TieredFeeOverrideAdjuster)(nil)

func (tfoa *TieredFeeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfoa.Bounds))
}

func (tfoa *TieredFeeOverrideAdjuster) Adjust(item *FeeOverride, value float64) float64 {
	for index := range len(tfoa.Bounds) {
		if value <= tfoa.Bounds[index] && index < len(tfoa.Rates) {
			return value * tfoa.Rates[index]
		}
	}
	return value
}

type FeeOverrideDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FeeOverrideFactor = (*FeeOverrideDiscountOffsetAdjuster)(nil)

func (f *FeeOverrideDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FeeOverrideDiscountOffsetAdjuster) Adjust(item *FeeOverride, value float64) float64 {
	return value + item.Discount*f.Weight
}

type MinimumFeeOverrideAdjuster struct {
	Minimum float64
}

var _ FeeOverrideFactor = (*MinimumFeeOverrideAdjuster)(nil)

func (m *MinimumFeeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeOverrideAdjuster) Adjust(item *FeeOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFeeOverrideAdjuster struct {
	Cap float64
}

var _ FeeOverrideFactor = (*CapFeeOverrideAdjuster)(nil)

func (c *CapFeeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeOverrideAdjuster) Adjust(item *FeeOverride, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFeeOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeOverrideFactor = (*FlaggedFeeOverrideAdjuster)(nil)

func (f *FlaggedFeeOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeOverrideAdjuster) Adjust(item *FeeOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FeeOverrideEngine runs the fee override steps in order and keeps a trace of each.
type FeeOverrideEngine struct {
	Steps   []FeeOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeOverrideEngine) Evaluate(item *FeeOverride) float64 {
	current := item.ProjectedTotal()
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

func (f *FeeOverrideEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeOverrideEngine) EvaluateAll(items []*FeeOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeOverrideEngine(flagsValue *flags.Registry) *FeeOverrideEngine {
	return &FeeOverrideEngine{
		Steps: []FeeOverrideFactor{
			&TieredFeeOverrideAdjuster{
				Bounds: []float64{859.0, 4048.0, 9158.0},
				Rates:  []float64{1.18, 0.97, 0.99},
			},
			&FeeOverrideDiscountOffsetAdjuster{Weight: 1.05},
			&MinimumFeeOverrideAdjuster{Minimum: 27.9},
			&CapFeeOverrideAdjuster{Cap: 41935.0},
			&FlaggedFeeOverrideAdjuster{Flags: flagsValue, Flag: "fee-override-adaptive", Percent: 5.7},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 77601.8,
	}
}

// FeeOverrideView how screens and exports show a fee override.
type FeeOverrideView struct {
	Code         string
	Name         string
	Discount     string
	VendorID     string
	TimezoneText string
	Unit         string
	Capacity     string
	StatusLabel  string
}

func ToFeeOverrideView(item *FeeOverride) *FeeOverrideView {
	return &FeeOverrideView{
		Code:         text.Truncate(item.Code, 120),
		Name:         item.Name,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		VendorID:     item.VendorID,
		TimezoneText: item.Timezone,
		Unit:         text.Truncate(item.Unit, 120),
		Capacity:     strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeOverrideViews(items []*FeeOverride) []*FeeOverrideView {
	views := []*FeeOverrideView{}
	for _, item := range items {
		views = append(views, ToFeeOverrideView(item))
	}
	return views
}

func SumFeeOverrideView(view *FeeOverrideView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedDiscount + float64(parsedCapacity), nil
}

// FeeOverrideReport totals of fee overrides by unit.
type FeeOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeOverrideReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeOverrideReport(title string, items []*FeeOverride, clockValue clock.Clock) *FeeOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &FeeOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeOverrideService moves fee overrides through their life cycle and keeps a journal of what it did.
type FeeOverrideService struct {
	Store     FeeOverrideStore
	Validator *FeeOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeOverrideEngine
}

func (f *FeeOverrideService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeOverrideService) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee override %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeOverrideStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FeeOverrideService) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee override %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeOverrideStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FeeOverrideService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee override %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeOverrideService) Sweep(cutoff int) int {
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

func NewFeeOverrideService(store FeeOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeOverrideService {
	return &FeeOverrideService{
		Store:     store,
		Validator: DefaultFeeOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeOverrideEngine(flagsValue),
	}
}

func FeeOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeFeeOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
