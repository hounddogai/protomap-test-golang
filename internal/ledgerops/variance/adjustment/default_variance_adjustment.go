// Package adjustment holds the default variance adjustment records of ledgerops's variance work, and the
// rules, stores, and calculations around them.
package adjustment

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

// DefaultVarianceAdjustmentStatus where a default variance adjustment is in its life cycle.
type DefaultVarianceAdjustmentStatus string

const (
	DefaultVarianceAdjustmentStatusOpen     DefaultVarianceAdjustmentStatus = "open"
	DefaultVarianceAdjustmentStatusInReview DefaultVarianceAdjustmentStatus = "in_review"
	DefaultVarianceAdjustmentStatusResolved DefaultVarianceAdjustmentStatus = "resolved"
	DefaultVarianceAdjustmentStatusReopened DefaultVarianceAdjustmentStatus = "reopened"
	DefaultVarianceAdjustmentStatusArchived DefaultVarianceAdjustmentStatus = "archived"
)

// DefaultVarianceAdjustment is a default variance adjustment as the variance team keeps it.
type DefaultVarianceAdjustment struct {
	Code      string
	Name      string
	Quantity  int
	Reviewer  string
	Rate      float64
	UnitPrice float64
	Status    DefaultVarianceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultVarianceAdjustment) IsTerminal() bool {
	switch d.Status {
	case DefaultVarianceAdjustmentStatusArchived:
		return true
	}
	return false
}

func (d *DefaultVarianceAdjustment) CanMoveTo(next DefaultVarianceAdjustmentStatus) bool {
	switch d.Status {
	case DefaultVarianceAdjustmentStatusOpen:
		switch next {
		case DefaultVarianceAdjustmentStatusInReview, DefaultVarianceAdjustmentStatusResolved:
			return true
		}
		return false
	case DefaultVarianceAdjustmentStatusInReview:
		switch next {
		case DefaultVarianceAdjustmentStatusResolved, DefaultVarianceAdjustmentStatusReopened:
			return true
		}
		return false
	case DefaultVarianceAdjustmentStatusResolved:
		switch next {
		case DefaultVarianceAdjustmentStatusReopened:
			return true
		}
		return false
	case DefaultVarianceAdjustmentStatusReopened:
		return next == DefaultVarianceAdjustmentStatusArchived
	}
	return false
}

func (d *DefaultVarianceAdjustment) MoveTo(next DefaultVarianceAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default variance adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultVarianceAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "default variance adjustment", d.Code)
}

func (d *DefaultVarianceAdjustment) NetValue() float64 {
	return math.Round(d.UnitPrice*float64(d.Quantity)*100) / 100
}

func (d *DefaultVarianceAdjustment) Copy() *DefaultVarianceAdjustment {
	return &DefaultVarianceAdjustment{
		Code:      d.Code,
		Name:      d.Name,
		Quantity:  d.Quantity,
		Reviewer:  d.Reviewer,
		Rate:      d.Rate,
		UnitPrice: d.UnitPrice,
		Status:    d.Status,
	}
}

func (d *DefaultVarianceAdjustment) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultVarianceAdjustment starts a default variance adjustment in status open.
func NewDefaultVarianceAdjustment(code string, name string) *DefaultVarianceAdjustment {
	return &DefaultVarianceAdjustment{
		Code:      code,
		Name:      name,
		Quantity:  0,
		Reviewer:  "",
		Rate:      0.0,
		UnitPrice: 0.0,
		Status:    DefaultVarianceAdjustmentStatusOpen,
	}
}

// DefaultVarianceAdjustmentRule is a rule a default variance adjustment must pass. Check returns its
// problems, or none.
type DefaultVarianceAdjustmentRule interface {
	Check(item *DefaultVarianceAdjustment) []string
}

type DefaultVarianceAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ DefaultVarianceAdjustmentRule = (*DefaultVarianceAdjustmentNameLengthRule)(nil)

func (d *DefaultVarianceAdjustmentNameLengthRule) Check(item *DefaultVarianceAdjustment) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultVarianceAdjustmentRequiredCodeRule struct {
	Message string
}

var _ DefaultVarianceAdjustmentRule = (*DefaultVarianceAdjustmentRequiredCodeRule)(nil)

func (d *DefaultVarianceAdjustmentRequiredCodeRule) Check(item *DefaultVarianceAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultVarianceAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ DefaultVarianceAdjustmentRule = (*DefaultVarianceAdjustmentCodePrefixRule)(nil)

func (d *DefaultVarianceAdjustmentCodePrefixRule) Check(item *DefaultVarianceAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultVarianceAdjustmentReviewerLengthRule struct {
	MaxLength int
}

var _ DefaultVarianceAdjustmentRule = (*DefaultVarianceAdjustmentReviewerLengthRule)(nil)

func (d *DefaultVarianceAdjustmentReviewerLengthRule) Check(item *DefaultVarianceAdjustment) []string {
	size := len(item.Reviewer)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultVarianceAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ DefaultVarianceAdjustmentRule = (*DefaultVarianceAdjustmentCodeLengthRule)(nil)

func (d *DefaultVarianceAdjustmentCodeLengthRule) Check(item *DefaultVarianceAdjustment) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultVarianceAdjustmentValidator runs every rule of a default variance adjustment.
type DefaultVarianceAdjustmentValidator struct {
	Rules []DefaultVarianceAdjustmentRule
}

func (d *DefaultVarianceAdjustmentValidator) Validate(item *DefaultVarianceAdjustment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultVarianceAdjustmentValidator) RequireValid(item *DefaultVarianceAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultVarianceAdjustmentValidator) ValidateAll(items []*DefaultVarianceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultVarianceAdjustmentValidator() *DefaultVarianceAdjustmentValidator {
	return &DefaultVarianceAdjustmentValidator{
		Rules: []DefaultVarianceAdjustmentRule{
			&DefaultVarianceAdjustmentNameLengthRule{MaxLength: 86400},
			&DefaultVarianceAdjustmentRequiredCodeRule{Message: "default variance adjustment needs a value"},
			&DefaultVarianceAdjustmentCodePrefixRule{Prefix: "ACM"},
			&DefaultVarianceAdjustmentReviewerLengthRule{MaxLength: 1000},
			&DefaultVarianceAdjustmentCodeLengthRule{MaxLength: 64},
		},
	}
}

// DefaultVarianceAdjustmentStore keeps default variance adjustments by code.
type DefaultVarianceAdjustmentStore interface {
	Find(code string) (*DefaultVarianceAdjustment, bool)
	Save(item *DefaultVarianceAdjustment)
	Remove(code string) bool
	List() []*DefaultVarianceAdjustment
}

// MemoryDefaultVarianceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryDefaultVarianceAdjustmentStore struct {
	Items map[string]*DefaultVarianceAdjustment
	Order []string
}

var _ DefaultVarianceAdjustmentStore = (*MemoryDefaultVarianceAdjustmentStore)(nil)

func (m *MemoryDefaultVarianceAdjustmentStore) Find(code string) (*DefaultVarianceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultVarianceAdjustmentStore) Save(item *DefaultVarianceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultVarianceAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryDefaultVarianceAdjustmentStore) List() []*DefaultVarianceAdjustment {
	out := []*DefaultVarianceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultVarianceAdjustmentStore() DefaultVarianceAdjustmentStore {
	return &MemoryDefaultVarianceAdjustmentStore{
		Items: map[string]*DefaultVarianceAdjustment{},
		Order: []string{},
	}
}

// CachedDefaultVarianceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedDefaultVarianceAdjustmentStore struct {
	Inner  DefaultVarianceAdjustmentStore
	Cache  *cache.TTLCache[*DefaultVarianceAdjustment]
	Hits   int
	Misses int
}

var _ DefaultVarianceAdjustmentStore = (*CachedDefaultVarianceAdjustmentStore)(nil)

func (c *CachedDefaultVarianceAdjustmentStore) Find(code string) (*DefaultVarianceAdjustment, bool) {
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

func (c *CachedDefaultVarianceAdjustmentStore) Save(item *DefaultVarianceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultVarianceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultVarianceAdjustmentStore) List() []*DefaultVarianceAdjustment {
	return c.Inner.List()
}

func NewCachedDefaultVarianceAdjustmentStore(inner DefaultVarianceAdjustmentStore, ttl int, clockValue clock.Clock) DefaultVarianceAdjustmentStore {
	return &CachedDefaultVarianceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultVarianceAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultVarianceAdjustmentQuery selects default variance adjustments. Empty fields match all.
type DefaultVarianceAdjustmentQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (d *DefaultVarianceAdjustmentQuery) Matches(item *DefaultVarianceAdjustment) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.UnitPrice < d.MinUnitPrice {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultVarianceAdjustmentQuery) Apply(items []*DefaultVarianceAdjustment) []*DefaultVarianceAdjustment {
	matched := collections.Filter(items, func(candidate *DefaultVarianceAdjustment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultVarianceAdjustments(store DefaultVarianceAdjustmentStore, query *DefaultVarianceAdjustmentQuery) []*DefaultVarianceAdjustment {
	return query.Apply(store.List())
}

// DefaultVarianceAdjustmentAdjuster is one step of the default variance adjustment calculation.
type DefaultVarianceAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *DefaultVarianceAdjustment, value float64) float64
}

type TieredDefaultVarianceAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*TieredDefaultVarianceAdjustmentAdjuster)(nil)

func (tdvaa *TieredDefaultVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdvaa.Bounds))
}

func (tdvaa *TieredDefaultVarianceAdjustmentAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	for index := range len(tdvaa.Bounds) {
		if value <= tdvaa.Bounds[index] && index < len(tdvaa.Rates) {
			return value * tdvaa.Rates[index]
		}
	}
	return value
}

type FlaggedDefaultVarianceAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*FlaggedDefaultVarianceAdjustmentAdjuster)(nil)

func (f *FlaggedDefaultVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultVarianceAdjustmentAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameDefaultVarianceAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*NameDefaultVarianceAdjustmentAdjuster)(nil)

func (n *NameDefaultVarianceAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameDefaultVarianceAdjustmentAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDefaultVarianceAdjustmentAdjuster struct {
	Percent float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*PercentDefaultVarianceAdjustmentAdjuster)(nil)

func (p *PercentDefaultVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultVarianceAdjustmentAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DefaultVarianceAdjustmentUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*DefaultVarianceAdjustmentUnitPriceOffsetAdjuster)(nil)

func (d *DefaultVarianceAdjustmentUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", d.Weight)
}

func (d *DefaultVarianceAdjustmentUnitPriceOffsetAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	return value + item.UnitPrice*d.Weight
}

type RoundingDefaultVarianceAdjustmentAdjuster struct {
	Step float64
}

var _ DefaultVarianceAdjustmentAdjuster = (*RoundingDefaultVarianceAdjustmentAdjuster)(nil)

func (r *RoundingDefaultVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultVarianceAdjustmentAdjuster) Adjust(item *DefaultVarianceAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultVarianceAdjustmentEngine runs the default variance adjustment steps in order and keeps a trace of
// each.
type DefaultVarianceAdjustmentEngine struct {
	Steps   []DefaultVarianceAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultVarianceAdjustmentEngine) Price(item *DefaultVarianceAdjustment) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultVarianceAdjustmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultVarianceAdjustmentEngine) EvaluateAll(items []*DefaultVarianceAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultVarianceAdjustmentEngine(flagsValue *flags.Registry) *DefaultVarianceAdjustmentEngine {
	return &DefaultVarianceAdjustmentEngine{
		Steps: []DefaultVarianceAdjustmentAdjuster{
			&TieredDefaultVarianceAdjustmentAdjuster{
				Bounds: []float64{4142.0, 5592.0},
				Rates:  []float64{0.94, 0.87},
			},
			&FlaggedDefaultVarianceAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "default-variance-adjustment-manual",
				Percent: -8.1,
			},
			&NameDefaultVarianceAdjustmentAdjuster{Factors: map[string]float64{"east": 1.17}},
			&PercentDefaultVarianceAdjustmentAdjuster{Percent: 15.9},
			&DefaultVarianceAdjustmentUnitPriceOffsetAdjuster{Weight: 1.46},
			&RoundingDefaultVarianceAdjustmentAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 64124.0,
	}
}

// DefaultVarianceAdjustmentView how screens and exports show a default variance adjustment.
type DefaultVarianceAdjustmentView struct {
	CodeText    string
	Name        string
	Quantity    string
	Reviewer    string
	Rate        string
	UnitPrice   string
	StatusLabel string
}

func ToDefaultVarianceAdjustmentView(item *DefaultVarianceAdjustment) *DefaultVarianceAdjustmentView {
	return &DefaultVarianceAdjustmentView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		Quantity:    strconv.Itoa(item.Quantity),
		Reviewer:    item.Reviewer,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultVarianceAdjustmentViews(items []*DefaultVarianceAdjustment) []*DefaultVarianceAdjustmentView {
	views := []*DefaultVarianceAdjustmentView{}
	for _, item := range items {
		views = append(views, ToDefaultVarianceAdjustmentView(item))
	}
	return views
}

func SumDefaultVarianceAdjustmentView(view *DefaultVarianceAdjustmentView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedQuantity) + parsedRate + parsedUnitPrice, nil
}

// DefaultVarianceAdjustmentService moves default variance adjustments through their life cycle and keeps a
// journal of what it did.
type DefaultVarianceAdjustmentService struct {
	Store     DefaultVarianceAdjustmentStore
	Validator *DefaultVarianceAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultVarianceAdjustmentEngine
}

func (d *DefaultVarianceAdjustmentService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultVarianceAdjustmentService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default variance adjustment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultVarianceAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DefaultVarianceAdjustmentService) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default variance adjustment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultVarianceAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DefaultVarianceAdjustmentService) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default variance adjustment %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultVarianceAdjustmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDefaultVarianceAdjustmentService(store DefaultVarianceAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultVarianceAdjustmentService {
	return &DefaultVarianceAdjustmentService{
		Store:     store,
		Validator: DefaultDefaultVarianceAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultVarianceAdjustmentEngine(flagsValue),
	}
}

// DefaultVarianceAdjustmentBudgetFit counts how many amounts fit in a budget of 62307.0, in order.
func DefaultVarianceAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62307.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDefaultVarianceAdjustment names the band a default variance adjustment score falls in.
func ClassifyDefaultVarianceAdjustment(score float64) string {
	if score < 12.6 {
		return "minimal"
	}
	if score < 60.3 {
		return "high"
	}
	if score < 70.7 {
		return "low"
	}
	if score < 87.2 {
		return "critical"
	}
	return "ok"
}

func DefaultVarianceAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
