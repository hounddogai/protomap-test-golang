// Package baseline holds the fee baseline records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package baseline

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

// FeeBaselineStatus where a fee baseline is in its life cycle.
type FeeBaselineStatus string

const (
	FeeBaselineStatusProposed  FeeBaselineStatus = "proposed"
	FeeBaselineStatusApproved  FeeBaselineStatus = "approved"
	FeeBaselineStatusRejected  FeeBaselineStatus = "rejected"
	FeeBaselineStatusWithdrawn FeeBaselineStatus = "withdrawn"
)

// FeeBaseline is a fee baseline. Its code is unique within a tenant.
type FeeBaseline struct {
	Code    string
	Title   string
	Maximum float64
	Pinned  bool
	Budget  float64
	Status  FeeBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeBaseline) IsTerminal() bool {
	switch f.Status {
	case FeeBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (f *FeeBaseline) CanMoveTo(next FeeBaselineStatus) bool {
	switch f.Status {
	case FeeBaselineStatusProposed:
		return next == FeeBaselineStatusApproved || next == FeeBaselineStatusWithdrawn
	case FeeBaselineStatusApproved:
		switch next {
		case FeeBaselineStatusWithdrawn:
			return true
		}
		return false
	case FeeBaselineStatusRejected:
		return next == FeeBaselineStatusWithdrawn
	}
	return false
}

func (f *FeeBaseline) MoveTo(next FeeBaselineStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee baseline %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeBaseline) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FeeBaseline) AdjustedLoad() float64 {
	return math.Round((f.Budget-f.Maximum)*100) / 100
}

func (f *FeeBaseline) Copy() *FeeBaseline {
	return &FeeBaseline{
		Code:    f.Code,
		Title:   f.Title,
		Maximum: f.Maximum,
		Pinned:  f.Pinned,
		Budget:  f.Budget,
		Status:  f.Status,
	}
}

func (f *FeeBaseline) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFeeBaseline starts a fee baseline in status proposed.
func NewFeeBaseline(code string, title string) *FeeBaseline {
	return &FeeBaseline{
		Code:    code,
		Title:   title,
		Maximum: 0.0,
		Pinned:  false,
		Budget:  0.0,
		Status:  FeeBaselineStatusProposed,
	}
}

// FeeBaselineRule is a rule a fee baseline must pass. Check returns its problems, or none.
type FeeBaselineRule interface {
	Check(item *FeeBaseline) []string
}

type FeeBaselineCodeLengthRule struct {
	MaxLength int
}

var _ FeeBaselineRule = (*FeeBaselineCodeLengthRule)(nil)

func (f *FeeBaselineCodeLengthRule) Check(item *FeeBaseline) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBaselineRequiredTitleRule struct {
	Message string
}

var _ FeeBaselineRule = (*FeeBaselineRequiredTitleRule)(nil)

func (f *FeeBaselineRequiredTitleRule) Check(item *FeeBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeBaselineTitleLengthRule struct {
	MaxLength int
}

var _ FeeBaselineRule = (*FeeBaselineTitleLengthRule)(nil)

func (f *FeeBaselineTitleLengthRule) Check(item *FeeBaseline) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeBaselineCodePrefixRule struct {
	Prefix string
}

var _ FeeBaselineRule = (*FeeBaselineCodePrefixRule)(nil)

func (f *FeeBaselineCodePrefixRule) Check(item *FeeBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeBaselineBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ FeeBaselineRule = (*FeeBaselineBudgetRangeRule)(nil)

func (f *FeeBaselineBudgetRangeRule) Check(item *FeeBaseline) []string {
	value := item.Budget
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeBaselineRequiredCodeRule struct {
	Message string
}

var _ FeeBaselineRule = (*FeeBaselineRequiredCodeRule)(nil)

func (f *FeeBaselineRequiredCodeRule) Check(item *FeeBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeBaselineValidator runs every rule of a fee baseline.
type FeeBaselineValidator struct {
	Rules []FeeBaselineRule
}

func (f *FeeBaselineValidator) Validate(item *FeeBaseline) []string {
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

func (f *FeeBaselineValidator) RequireValid(item *FeeBaseline) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeBaselineValidator) ValidateAll(items []*FeeBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeBaselineValidator() *FeeBaselineValidator {
	return &FeeBaselineValidator{
		Rules: []FeeBaselineRule{
			&FeeBaselineCodeLengthRule{MaxLength: 80},
			&FeeBaselineRequiredTitleRule{Message: "fee baseline needs this field"},
			&FeeBaselineTitleLengthRule{MaxLength: 64},
			&FeeBaselineCodePrefixRule{Prefix: "X"},
			&FeeBaselineBudgetRangeRule{Min: 4.1, Max: 957.7},
			&FeeBaselineRequiredCodeRule{Message: "fee baseline needs an entry"},
		},
	}
}

// FeeBaselineStore keeps fee baselines by code.
type FeeBaselineStore interface {
	Find(code string) (*FeeBaseline, bool)
	Save(item *FeeBaseline)
	Remove(code string) bool
	List() []*FeeBaseline
}

// MemoryFeeBaselineStore keeps records in memory, in the order they were first saved.
type MemoryFeeBaselineStore struct {
	Items map[string]*FeeBaseline
	Order []string
}

var _ FeeBaselineStore = (*MemoryFeeBaselineStore)(nil)

func (m *MemoryFeeBaselineStore) Find(code string) (*FeeBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeBaselineStore) Save(item *FeeBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeBaselineStore) Remove(code string) bool {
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

func (m *MemoryFeeBaselineStore) List() []*FeeBaseline {
	out := []*FeeBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeBaselineStore() FeeBaselineStore {
	return &MemoryFeeBaselineStore{Items: map[string]*FeeBaseline{}, Order: []string{}}
}

// CachedFeeBaselineStore serves reads from a short-lived cache in front of another store.
type CachedFeeBaselineStore struct {
	Inner  FeeBaselineStore
	Cache  *cache.TTLCache[*FeeBaseline]
	Hits   int
	Misses int
}

var _ FeeBaselineStore = (*CachedFeeBaselineStore)(nil)

func (c *CachedFeeBaselineStore) Find(code string) (*FeeBaseline, bool) {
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

func (c *CachedFeeBaselineStore) Save(item *FeeBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeBaselineStore) List() []*FeeBaseline {
	return c.Inner.List()
}

func NewCachedFeeBaselineStore(inner FeeBaselineStore, ttl int, clockValue clock.Clock) FeeBaselineStore {
	return &CachedFeeBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeBaselineQuery selects fee baselines. Empty fields match all.
type FeeBaselineQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (f *FeeBaselineQuery) Matches(item *FeeBaseline) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Maximum < f.MinMaximum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeBaselineQuery) Apply(items []*FeeBaseline) []*FeeBaseline {
	matched := collections.Filter(items, func(candidate *FeeBaseline) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeBaselines(store FeeBaselineStore, query *FeeBaselineQuery) []*FeeBaseline {
	return query.Apply(store.List())
}

// FeeBaselineAdjuster is one step of the fee baseline calculation.
type FeeBaselineAdjuster interface {
	Describe() string
	Adjust(item *FeeBaseline, value float64) float64
}

type RoundingFeeBaselineAdjuster struct {
	Step float64
}

var _ FeeBaselineAdjuster = (*RoundingFeeBaselineAdjuster)(nil)

func (r *RoundingFeeBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeBaselineAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FeeBaselineMaximumOffsetAdjuster struct {
	Weight float64
}

var _ FeeBaselineAdjuster = (*FeeBaselineMaximumOffsetAdjuster)(nil)

func (f *FeeBaselineMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", f.Weight)
}

func (f *FeeBaselineMaximumOffsetAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	return value + item.Maximum*f.Weight
}

type CapFeeBaselineAdjuster struct {
	Cap float64
}

var _ FeeBaselineAdjuster = (*CapFeeBaselineAdjuster)(nil)

func (c *CapFeeBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeBaselineAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type TieredFeeBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeBaselineAdjuster = (*TieredFeeBaselineAdjuster)(nil)

func (tfba *TieredFeeBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfba.Bounds))
}

func (tfba *TieredFeeBaselineAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	for index := range len(tfba.Bounds) {
		if value <= tfba.Bounds[index] && index < len(tfba.Rates) {
			return value * tfba.Rates[index]
		}
	}
	return value
}

type PercentFeeBaselineAdjuster struct {
	Percent float64
}

var _ FeeBaselineAdjuster = (*PercentFeeBaselineAdjuster)(nil)

func (p *PercentFeeBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeBaselineAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleFeeBaselineAdjuster struct {
	Factors map[string]float64
}

var _ FeeBaselineAdjuster = (*TitleFeeBaselineAdjuster)(nil)

func (tfba *TitleFeeBaselineAdjuster) Describe() string {
	return "by title"
}

func (tfba *TitleFeeBaselineAdjuster) Adjust(item *FeeBaseline, value float64) float64 {
	factor, ok := tfba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FeeBaselineEngine runs the fee baseline steps in order and keeps a trace of each.
type FeeBaselineEngine struct {
	Steps   []FeeBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeBaselineEngine) Price(item *FeeBaseline) float64 {
	current := item.AdjustedLoad()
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

func (f *FeeBaselineEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeBaselineEngine) EvaluateAll(items []*FeeBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeBaselineEngine() *FeeBaselineEngine {
	return &FeeBaselineEngine{
		Steps: []FeeBaselineAdjuster{
			&RoundingFeeBaselineAdjuster{Step: 1.0},
			&FeeBaselineMaximumOffsetAdjuster{Weight: 1.97},
			&CapFeeBaselineAdjuster{Cap: 19618.0},
			&TieredFeeBaselineAdjuster{
				Bounds: []float64{365.0, 794.0, 6942.0},
				Rates:  []float64{1.01, 1.08, 0.88},
			},
			&PercentFeeBaselineAdjuster{Percent: 0.5},
			&TitleFeeBaselineAdjuster{Factors: map[string]float64{"west": 0.95, "south": 1.11, "central": 0.97}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 64972.7,
	}
}

// FeeBaselineView how screens and exports show a fee baseline.
type FeeBaselineView struct {
	Code        string
	TitleText   string
	Maximum     string
	Pinned      string
	Budget      string
	StatusLabel string
}

func ToFeeBaselineView(item *FeeBaseline) *FeeBaselineView {
	return &FeeBaselineView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 120),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeBaselineViews(items []*FeeBaseline) []*FeeBaselineView {
	views := []*FeeBaselineView{}
	for _, item := range items {
		views = append(views, ToFeeBaselineView(item))
	}
	return views
}

func SumFeeBaselineView(view *FeeBaselineView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedMaximum + parsedBudget, nil
}

// ProbeFeeBaseline runs the default retry policy against a probe that succeeds late.
func ProbeFeeBaseline() int {
	policy := retry.DefaultPolicy("fee-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFeeBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeeBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
