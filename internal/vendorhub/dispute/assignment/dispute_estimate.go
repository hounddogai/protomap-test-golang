package assignment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeEstimateStatus where a dispute estimate is in its life cycle.
type DisputeEstimateStatus string

const (
	DisputeEstimateStatusNew     DisputeEstimateStatus = "new"
	DisputeEstimateStatusQueued  DisputeEstimateStatus = "queued"
	DisputeEstimateStatusRunning DisputeEstimateStatus = "running"
	DisputeEstimateStatusDone    DisputeEstimateStatus = "done"
	DisputeEstimateStatusFailed  DisputeEstimateStatus = "failed"
)

// DisputeEstimate is a dispute estimate as the dispute team keeps it.
type DisputeEstimate struct {
	Code         string
	Label        string
	Description  string
	Discount     float64
	Category     string
	ListPrice    float64
	LeadTimeDays int
	StartsAt     int
	Cost         float64
	MarginRate   float64
	Status       DisputeEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeEstimate) IsTerminal() bool {
	switch d.Status {
	case DisputeEstimateStatusFailed:
		return true
	}
	return false
}

func (d *DisputeEstimate) CanMoveTo(next DisputeEstimateStatus) bool {
	switch d.Status {
	case DisputeEstimateStatusNew:
		return next == DisputeEstimateStatusQueued || next == DisputeEstimateStatusFailed
	case DisputeEstimateStatusQueued:
		return next == DisputeEstimateStatusFailed
	case DisputeEstimateStatusRunning:
		switch next {
		case DisputeEstimateStatusDone, DisputeEstimateStatusFailed:
			return true
		}
		return false
	case DisputeEstimateStatusDone:
		return next == DisputeEstimateStatusFailed
	}
	return false
}

func (d *DisputeEstimate) MoveTo(next DisputeEstimateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute estimate %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DisputeEstimate) EffectiveExposure() float64 {
	return math.Round(d.Cost*d.MarginRate*100) / 100
}

func (d *DisputeEstimate) Copy() *DisputeEstimate {
	return &DisputeEstimate{
		Code:         d.Code,
		Label:        d.Label,
		Description:  d.Description,
		Discount:     d.Discount,
		Category:     d.Category,
		ListPrice:    d.ListPrice,
		LeadTimeDays: d.LeadTimeDays,
		StartsAt:     d.StartsAt,
		Cost:         d.Cost,
		MarginRate:   d.MarginRate,
		Status:       d.Status,
	}
}

func (d *DisputeEstimate) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDisputeEstimate starts a dispute estimate in status new.
func NewDisputeEstimate(code string, label string) *DisputeEstimate {
	return &DisputeEstimate{
		Code:         code,
		Label:        label,
		Description:  "",
		Discount:     0.0,
		Category:     "",
		ListPrice:    0.0,
		LeadTimeDays: 0,
		StartsAt:     0,
		Cost:         0.0,
		MarginRate:   0.0,
		Status:       DisputeEstimateStatusNew,
	}
}

// DisputeEstimateRule is a rule a dispute estimate must pass. Check returns its problems, or none.
type DisputeEstimateRule interface {
	Check(item *DisputeEstimate) []string
}

type DisputeEstimateStartsAtRangeRule struct {
	Min int
	Max int
}

var _ DisputeEstimateRule = (*DisputeEstimateStartsAtRangeRule)(nil)

func (d *DisputeEstimateStartsAtRangeRule) Check(item *DisputeEstimate) []string {
	value := item.StartsAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ DisputeEstimateRule = (*DisputeEstimateAllowedCodeRule)(nil)

func (d *DisputeEstimateAllowedCodeRule) Check(item *DisputeEstimate) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type DisputeEstimateCodeLengthRule struct {
	MaxLength int
}

var _ DisputeEstimateRule = (*DisputeEstimateCodeLengthRule)(nil)

func (d *DisputeEstimateCodeLengthRule) Check(item *DisputeEstimate) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeEstimateDescriptionLengthRule struct {
	MaxLength int
}

var _ DisputeEstimateRule = (*DisputeEstimateDescriptionLengthRule)(nil)

func (d *DisputeEstimateDescriptionLengthRule) Check(item *DisputeEstimate) []string {
	size := len(item.Description)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeEstimateDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeEstimateRule = (*DisputeEstimateDiscountRangeRule)(nil)

func (d *DisputeEstimateDiscountRangeRule) Check(item *DisputeEstimate) []string {
	value := item.Discount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, d.Max))
	}
	return problems
}

type DisputeEstimateCategoryLengthRule struct {
	MaxLength int
}

var _ DisputeEstimateRule = (*DisputeEstimateCategoryLengthRule)(nil)

func (d *DisputeEstimateCategoryLengthRule) Check(item *DisputeEstimate) []string {
	size := len(item.Category)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeEstimateValidator runs every rule of a dispute estimate.
type DisputeEstimateValidator struct {
	Rules []DisputeEstimateRule
}

func (d *DisputeEstimateValidator) Validate(item *DisputeEstimate) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeEstimateValidator) RequireValid(item *DisputeEstimate) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeEstimateValidator) ValidateAll(items []*DisputeEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeEstimateValidator() *DisputeEstimateValidator {
	return &DisputeEstimateValidator{
		Rules: []DisputeEstimateRule{
			&DisputeEstimateStartsAtRangeRule{Min: 16, Max: 64},
			&DisputeEstimateAllowedCodeRule{Allowed: []string{"pending", "capped"}},
			&DisputeEstimateCodeLengthRule{MaxLength: 3600},
			&DisputeEstimateDescriptionLengthRule{MaxLength: 3600},
			&DisputeEstimateDiscountRangeRule{Min: 3.6, Max: 1813.6},
			&DisputeEstimateCategoryLengthRule{MaxLength: 3600},
		},
	}
}

// DisputeEstimateStore keeps dispute estimates by code.
type DisputeEstimateStore interface {
	Find(code string) (*DisputeEstimate, bool)
	Save(item *DisputeEstimate)
	Remove(code string) bool
	List() []*DisputeEstimate
}

// MemoryDisputeEstimateStore keeps records in memory, in the order they were first saved.
type MemoryDisputeEstimateStore struct {
	Items map[string]*DisputeEstimate
	Order []string
}

var _ DisputeEstimateStore = (*MemoryDisputeEstimateStore)(nil)

func (m *MemoryDisputeEstimateStore) Find(code string) (*DisputeEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeEstimateStore) Save(item *DisputeEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeEstimateStore) Remove(code string) bool {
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

func (m *MemoryDisputeEstimateStore) List() []*DisputeEstimate {
	out := []*DisputeEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeEstimateStore() DisputeEstimateStore {
	return &MemoryDisputeEstimateStore{Items: map[string]*DisputeEstimate{}, Order: []string{}}
}

// CachedDisputeEstimateStore serves reads from a short-lived cache in front of another store.
type CachedDisputeEstimateStore struct {
	Inner  DisputeEstimateStore
	Cache  *cache.TTLCache[*DisputeEstimate]
	Hits   int
	Misses int
}

var _ DisputeEstimateStore = (*CachedDisputeEstimateStore)(nil)

func (c *CachedDisputeEstimateStore) Find(code string) (*DisputeEstimate, bool) {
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

func (c *CachedDisputeEstimateStore) Save(item *DisputeEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeEstimateStore) List() []*DisputeEstimate {
	return c.Inner.List()
}

func NewCachedDisputeEstimateStore(inner DisputeEstimateStore, ttl int, clockValue clock.Clock) DisputeEstimateStore {
	return &CachedDisputeEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeEstimateQuery selects dispute estimates. Empty fields match all.
type DisputeEstimateQuery struct {
	Category     string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (d *DisputeEstimateQuery) Matches(item *DisputeEstimate) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.ListPrice < d.MinListPrice {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeEstimateQuery) Apply(items []*DisputeEstimate) []*DisputeEstimate {
	matched := collections.Filter(items, func(candidate *DisputeEstimate) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeEstimates(store DisputeEstimateStore, query *DisputeEstimateQuery) []*DisputeEstimate {
	return query.Apply(store.List())
}

// DisputeEstimateAdjuster is one step of the dispute estimate calculation.
type DisputeEstimateAdjuster interface {
	Describe() string
	Adjust(item *DisputeEstimate, value float64) float64
}

type RoundingDisputeEstimateAdjuster struct {
	Step float64
}

var _ DisputeEstimateAdjuster = (*RoundingDisputeEstimateAdjuster)(nil)

func (r *RoundingDisputeEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeEstimateAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDisputeEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeEstimateAdjuster = (*FlaggedDisputeEstimateAdjuster)(nil)

func (f *FlaggedDisputeEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeEstimateAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryDisputeEstimateAdjuster struct {
	Factors map[string]float64
}

var _ DisputeEstimateAdjuster = (*CategoryDisputeEstimateAdjuster)(nil)

func (c *CategoryDisputeEstimateAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryDisputeEstimateAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DisputeEstimateListPriceOffsetAdjuster struct {
	Weight float64
}

var _ DisputeEstimateAdjuster = (*DisputeEstimateListPriceOffsetAdjuster)(nil)

func (d *DisputeEstimateListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", d.Weight)
}

func (d *DisputeEstimateListPriceOffsetAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	return value + item.ListPrice*d.Weight
}

type CapDisputeEstimateAdjuster struct {
	Cap float64
}

var _ DisputeEstimateAdjuster = (*CapDisputeEstimateAdjuster)(nil)

func (c *CapDisputeEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeEstimateAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type TieredDisputeEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeEstimateAdjuster = (*TieredDisputeEstimateAdjuster)(nil)

func (tdea *TieredDisputeEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdea.Bounds))
}

func (tdea *TieredDisputeEstimateAdjuster) Adjust(item *DisputeEstimate, value float64) float64 {
	for index := range len(tdea.Bounds) {
		if value <= tdea.Bounds[index] && index < len(tdea.Rates) {
			return value * tdea.Rates[index]
		}
	}
	return value
}

// DisputeEstimateEngine runs the dispute estimate steps in order and keeps a trace of each.
type DisputeEstimateEngine struct {
	Steps   []DisputeEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeEstimateEngine) Compute(item *DisputeEstimate) float64 {
	current := item.EffectiveExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeEstimateEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeEstimateEngine) EvaluateAll(items []*DisputeEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDisputeEstimateEngine(flagsValue *flags.Registry) *DisputeEstimateEngine {
	return &DisputeEstimateEngine{
		Steps: []DisputeEstimateAdjuster{
			&RoundingDisputeEstimateAdjuster{Step: 0.5},
			&FlaggedDisputeEstimateAdjuster{Flags: flagsValue, Flag: "dispute-estimate-pending", Percent: 0.6},
			&CategoryDisputeEstimateAdjuster{Factors: map[string]float64{"central": 1.24, "west": 1.08}},
			&DisputeEstimateListPriceOffsetAdjuster{Weight: 1.05},
			&CapDisputeEstimateAdjuster{Cap: 42017.0},
			&TieredDisputeEstimateAdjuster{
				Bounds: []float64{1742.0, 1908.0, 2445.0, 7420.0},
				Rates:  []float64{0.9, 0.87, 1.1, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 75677.0,
	}
}

// DisputeEstimateView how screens and exports show a dispute estimate.
type DisputeEstimateView struct {
	Code             string
	Label            string
	Description      string
	DiscountText     string
	Category         string
	ListPrice        string
	LeadTimeDaysText string
	StartsAtText     string
	CostText         string
	MarginRate       string
	StatusLabel      string
}

func ToDisputeEstimateView(item *DisputeEstimate) *DisputeEstimateView {
	return &DisputeEstimateView{
		Code:             text.Truncate(item.Code, 120),
		Label:            item.Label,
		Description:      item.Description,
		DiscountText:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Category:         text.Truncate(item.Category, 120),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StartsAtText:     strconv.Itoa(item.StartsAt),
		CostText:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeEstimateViews(items []*DisputeEstimate) []*DisputeEstimateView {
	views := []*DisputeEstimateView{}
	for _, item := range items {
		views = append(views, ToDisputeEstimateView(item))
	}
	return views
}

func SumDisputeEstimateView(view *DisputeEstimateView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedDiscount + parsedListPrice + float64(parsedLeadTimeDays), nil
}

// DisputeEstimateCoordinator moves dispute estimates through their life cycle and keeps a journal of what it
// did.
type DisputeEstimateCoordinator struct {
	Store     DisputeEstimateStore
	Validator *DisputeEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeEstimateEngine
}

func (d *DisputeEstimateCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeEstimateCoordinator) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute estimate %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeEstimateStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DisputeEstimateCoordinator) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute estimate %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeEstimateStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DisputeEstimateCoordinator) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute estimate %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeEstimateCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeEstimateCoordinator(store DisputeEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *DisputeEstimateCoordinator {
	return &DisputeEstimateCoordinator{
		Store:     store,
		Validator: DefaultDisputeEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeEstimateEngine(flagsValue),
	}
}

func DisputeEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ProbeDisputeEstimate runs the default retry policy against a probe that succeeds late.
func ProbeDisputeEstimate() int {
	policy := retry.DefaultPolicy("dispute-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// DisputeEstimateBudgetFit counts how many amounts fit in a budget of 13937.0, in order.
func DisputeEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13937.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDisputeEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
