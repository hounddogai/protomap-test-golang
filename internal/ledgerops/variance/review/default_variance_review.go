// Package review holds the default variance review records of ledgerops's variance work, and the rules,
// stores, and calculations around them.
package review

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

// DefaultVarianceReviewStatus where a default variance review is in its life cycle.
type DefaultVarianceReviewStatus string

const (
	DefaultVarianceReviewStatusProposed  DefaultVarianceReviewStatus = "proposed"
	DefaultVarianceReviewStatusApproved  DefaultVarianceReviewStatus = "approved"
	DefaultVarianceReviewStatusRejected  DefaultVarianceReviewStatus = "rejected"
	DefaultVarianceReviewStatusWithdrawn DefaultVarianceReviewStatus = "withdrawn"
)

// DefaultVarianceReview is a default variance review as the variance team keeps it.
type DefaultVarianceReview struct {
	Code       string
	Name       string
	TaxCode    string
	MarginRate float64
	Rate       float64
	Cost       float64
	Status     DefaultVarianceReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultVarianceReview) IsTerminal() bool {
	switch d.Status {
	case DefaultVarianceReviewStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultVarianceReview) CanMoveTo(next DefaultVarianceReviewStatus) bool {
	switch d.Status {
	case DefaultVarianceReviewStatusProposed:
		switch next {
		case DefaultVarianceReviewStatusRejected, DefaultVarianceReviewStatusWithdrawn:
			return true
		}
		return false
	case DefaultVarianceReviewStatusApproved:
		switch next {
		case DefaultVarianceReviewStatusRejected, DefaultVarianceReviewStatusWithdrawn:
			return true
		}
		return false
	case DefaultVarianceReviewStatusRejected:
		return next == DefaultVarianceReviewStatusWithdrawn
	}
	return false
}

func (d *DefaultVarianceReview) MoveTo(next DefaultVarianceReviewStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default variance review %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultVarianceReview) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultVarianceReview) WeightedTotal() float64 {
	return math.Round(d.Cost*d.MarginRate*100) / 100
}

func (d *DefaultVarianceReview) Copy() *DefaultVarianceReview {
	return &DefaultVarianceReview{
		Code:       d.Code,
		Name:       d.Name,
		TaxCode:    d.TaxCode,
		MarginRate: d.MarginRate,
		Rate:       d.Rate,
		Cost:       d.Cost,
		Status:     d.Status,
	}
}

func (d *DefaultVarianceReview) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultVarianceReview starts a default variance review in status proposed.
func NewDefaultVarianceReview(code string, name string) *DefaultVarianceReview {
	return &DefaultVarianceReview{
		Code:       code,
		Name:       name,
		TaxCode:    "",
		MarginRate: 0.0,
		Rate:       0.0,
		Cost:       0.0,
		Status:     DefaultVarianceReviewStatusProposed,
	}
}

// DefaultVarianceReviewRule is a rule a default variance review must pass. Check returns its problems, or
// none.
type DefaultVarianceReviewRule interface {
	Check(item *DefaultVarianceReview) []string
}

type DefaultVarianceReviewRequiredCodeRule struct {
	Message string
}

var _ DefaultVarianceReviewRule = (*DefaultVarianceReviewRequiredCodeRule)(nil)

func (d *DefaultVarianceReviewRequiredCodeRule) Check(item *DefaultVarianceReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultVarianceReviewRequiredNameRule struct {
	Message string
}

var _ DefaultVarianceReviewRule = (*DefaultVarianceReviewRequiredNameRule)(nil)

func (d *DefaultVarianceReviewRequiredNameRule) Check(item *DefaultVarianceReview) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultVarianceReviewRequiredTaxCodeRule struct {
	Message string
}

var _ DefaultVarianceReviewRule = (*DefaultVarianceReviewRequiredTaxCodeRule)(nil)

func (d *DefaultVarianceReviewRequiredTaxCodeRule) Check(item *DefaultVarianceReview) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultVarianceReviewAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultVarianceReviewRule = (*DefaultVarianceReviewAllowedCodeRule)(nil)

func (d *DefaultVarianceReviewAllowedCodeRule) Check(item *DefaultVarianceReview) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type DefaultVarianceReviewMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultVarianceReviewRule = (*DefaultVarianceReviewMarginRateRangeRule)(nil)

func (d *DefaultVarianceReviewMarginRateRangeRule) Check(item *DefaultVarianceReview) []string {
	value := item.MarginRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultVarianceReviewValidator runs every rule of a default variance review.
type DefaultVarianceReviewValidator struct {
	Rules []DefaultVarianceReviewRule
}

func (d *DefaultVarianceReviewValidator) Validate(item *DefaultVarianceReview) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultVarianceReviewValidator) RequireValid(item *DefaultVarianceReview) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultVarianceReviewValidator) ValidateAll(items []*DefaultVarianceReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultVarianceReviewValidator() *DefaultVarianceReviewValidator {
	return &DefaultVarianceReviewValidator{
		Rules: []DefaultVarianceReviewRule{
			&DefaultVarianceReviewRequiredCodeRule{Message: "default variance review needs this field"},
			&DefaultVarianceReviewRequiredNameRule{Message: "default variance review needs an entry"},
			&DefaultVarianceReviewRequiredTaxCodeRule{Message: "default variance review needs this field"},
			&DefaultVarianceReviewAllowedCodeRule{Allowed: []string{}},
			&DefaultVarianceReviewMarginRateRangeRule{Min: 9.2, Max: 1738.5},
		},
	}
}

// DefaultVarianceReviewStore keeps default variance reviews by code.
type DefaultVarianceReviewStore interface {
	Find(code string) (*DefaultVarianceReview, bool)
	Save(item *DefaultVarianceReview)
	Remove(code string) bool
	List() []*DefaultVarianceReview
}

// MemoryDefaultVarianceReviewStore keeps records in memory, in the order they were first saved.
type MemoryDefaultVarianceReviewStore struct {
	Items map[string]*DefaultVarianceReview
	Order []string
}

var _ DefaultVarianceReviewStore = (*MemoryDefaultVarianceReviewStore)(nil)

func (m *MemoryDefaultVarianceReviewStore) Find(code string) (*DefaultVarianceReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultVarianceReviewStore) Save(item *DefaultVarianceReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultVarianceReviewStore) Remove(code string) bool {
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

func (m *MemoryDefaultVarianceReviewStore) List() []*DefaultVarianceReview {
	out := []*DefaultVarianceReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultVarianceReviewStore() DefaultVarianceReviewStore {
	return &MemoryDefaultVarianceReviewStore{Items: map[string]*DefaultVarianceReview{}, Order: []string{}}
}

// CachedDefaultVarianceReviewStore serves reads from a short-lived cache in front of another store.
type CachedDefaultVarianceReviewStore struct {
	Inner  DefaultVarianceReviewStore
	Cache  *cache.TTLCache[*DefaultVarianceReview]
	Hits   int
	Misses int
}

var _ DefaultVarianceReviewStore = (*CachedDefaultVarianceReviewStore)(nil)

func (c *CachedDefaultVarianceReviewStore) Find(code string) (*DefaultVarianceReview, bool) {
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

func (c *CachedDefaultVarianceReviewStore) Save(item *DefaultVarianceReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultVarianceReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultVarianceReviewStore) List() []*DefaultVarianceReview {
	return c.Inner.List()
}

func NewCachedDefaultVarianceReviewStore(inner DefaultVarianceReviewStore, ttl int, clockValue clock.Clock) DefaultVarianceReviewStore {
	return &CachedDefaultVarianceReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultVarianceReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultVarianceReviewQuery selects default variance reviews. Empty fields match all.
type DefaultVarianceReviewQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (d *DefaultVarianceReviewQuery) Matches(item *DefaultVarianceReview) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Rate < d.MinRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultVarianceReviewQuery) Apply(items []*DefaultVarianceReview) []*DefaultVarianceReview {
	matched := collections.Filter(items, func(candidate *DefaultVarianceReview) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultVarianceReviews(store DefaultVarianceReviewStore, query *DefaultVarianceReviewQuery) []*DefaultVarianceReview {
	return query.Apply(store.List())
}

// DefaultVarianceReviewStep is one step of the default variance review calculation.
type DefaultVarianceReviewStep interface {
	Describe() string
	Adjust(item *DefaultVarianceReview, value float64) float64
}

type PercentDefaultVarianceReviewAdjuster struct {
	Percent float64
}

var _ DefaultVarianceReviewStep = (*PercentDefaultVarianceReviewAdjuster)(nil)

func (p *PercentDefaultVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultVarianceReviewAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDefaultVarianceReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultVarianceReviewStep = (*FlaggedDefaultVarianceReviewAdjuster)(nil)

func (f *FlaggedDefaultVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultVarianceReviewAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDefaultVarianceReviewAdjuster struct {
	Cap float64
}

var _ DefaultVarianceReviewStep = (*CapDefaultVarianceReviewAdjuster)(nil)

func (c *CapDefaultVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultVarianceReviewAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	return min(value, c.Cap)
}

type DefaultVarianceReviewCostOffsetAdjuster struct {
	Weight float64
}

var _ DefaultVarianceReviewStep = (*DefaultVarianceReviewCostOffsetAdjuster)(nil)

func (d *DefaultVarianceReviewCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", d.Weight)
}

func (d *DefaultVarianceReviewCostOffsetAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	return value + item.Cost*d.Weight
}

type NameDefaultVarianceReviewAdjuster struct {
	Factors map[string]float64
}

var _ DefaultVarianceReviewStep = (*NameDefaultVarianceReviewAdjuster)(nil)

func (n *NameDefaultVarianceReviewAdjuster) Describe() string {
	return "by name"
}

func (n *NameDefaultVarianceReviewAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDefaultVarianceReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultVarianceReviewStep = (*TieredDefaultVarianceReviewAdjuster)(nil)

func (tdvra *TieredDefaultVarianceReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdvra.Bounds))
}

func (tdvra *TieredDefaultVarianceReviewAdjuster) Adjust(item *DefaultVarianceReview, value float64) float64 {
	for index := range len(tdvra.Bounds) {
		if value <= tdvra.Bounds[index] && index < len(tdvra.Rates) {
			return value * tdvra.Rates[index]
		}
	}
	return value
}

// DefaultVarianceReviewEngine runs the default variance review steps in order and keeps a trace of each.
type DefaultVarianceReviewEngine struct {
	Steps   []DefaultVarianceReviewStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultVarianceReviewEngine) Evaluate(item *DefaultVarianceReview) float64 {
	current := item.WeightedTotal()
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

func (d *DefaultVarianceReviewEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultVarianceReviewEngine) EvaluateAll(items []*DefaultVarianceReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultVarianceReviewEngine(flagsValue *flags.Registry) *DefaultVarianceReviewEngine {
	return &DefaultVarianceReviewEngine{
		Steps: []DefaultVarianceReviewStep{
			&PercentDefaultVarianceReviewAdjuster{Percent: -15.0},
			&FlaggedDefaultVarianceReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "default-variance-review-seasonal",
				Percent: -1.3,
			},
			&CapDefaultVarianceReviewAdjuster{Cap: 16411.0},
			&DefaultVarianceReviewCostOffsetAdjuster{Weight: 1.64},
			&NameDefaultVarianceReviewAdjuster{
				Factors: map[string]float64{"online": 0.71, "west": 1.3, "east": 1.16},
			},
			&TieredDefaultVarianceReviewAdjuster{
				Bounds: []float64{3457.0, 4490.0, 7836.0, 7927.0},
				Rates:  []float64{0.83, 1.18, 1.13, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 45758.1,
	}
}

// DefaultVarianceReviewView how screens and exports show a default variance review.
type DefaultVarianceReviewView struct {
	Code        string
	NameText    string
	TaxCodeText string
	MarginRate  string
	Rate        string
	CostText    string
	StatusLabel string
}

func ToDefaultVarianceReviewView(item *DefaultVarianceReview) *DefaultVarianceReviewView {
	return &DefaultVarianceReviewView{
		Code:        text.Truncate(item.Code, 40),
		NameText:    text.Truncate(item.Name, 120),
		TaxCodeText: item.TaxCode,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultVarianceReviewViews(items []*DefaultVarianceReview) []*DefaultVarianceReviewView {
	views := []*DefaultVarianceReviewView{}
	for _, item := range items {
		views = append(views, ToDefaultVarianceReviewView(item))
	}
	return views
}

func SumDefaultVarianceReviewView(view *DefaultVarianceReviewView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedMarginRate + parsedRate + parsedCost, nil
}

// DefaultVarianceReviewWorkflow moves default variance reviews through their life cycle and keeps a journal
// of what it did.
type DefaultVarianceReviewWorkflow struct {
	Store     DefaultVarianceReviewStore
	Validator *DefaultVarianceReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultVarianceReviewEngine
}

func (d *DefaultVarianceReviewWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultVarianceReviewWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default variance review %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultVarianceReviewStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DefaultVarianceReviewWorkflow) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default variance review %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultVarianceReviewStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DefaultVarianceReviewWorkflow) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default variance review %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultVarianceReviewWorkflow) Sweep(cutoff int) int {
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

func NewDefaultVarianceReviewWorkflow(store DefaultVarianceReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultVarianceReviewWorkflow {
	return &DefaultVarianceReviewWorkflow{
		Store:     store,
		Validator: DefaultDefaultVarianceReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultVarianceReviewEngine(flagsValue),
	}
}

func DefaultVarianceReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// DefaultVarianceReviewBudgetFit counts how many amounts fit in a budget of 42617.0, in order.
func DefaultVarianceReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42617.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyDefaultVarianceReview names the band a default variance review score falls in.
func ClassifyDefaultVarianceReview(score float64) string {
	if score < 60.8 {
		return "ok"
	}
	if score < 69.6 {
		return "elevated"
	}
	if score < 87.3 {
		return "watch"
	}
	return "high"
}

// NormalizeDefaultVarianceReviewCode puts a default variance review code in its canonical DVR- form.
func NormalizeDefaultVarianceReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DVR-") {
		return clean
	}
	return fmt.Sprintf("DVR-%v", strings.ReplaceAll(clean, " ", "-"))
}
