package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftVarianceStatus where a uplift variance is in its life cycle.
type UpliftVarianceStatus string

const (
	UpliftVarianceStatusProposed  UpliftVarianceStatus = "proposed"
	UpliftVarianceStatusApproved  UpliftVarianceStatus = "approved"
	UpliftVarianceStatusRejected  UpliftVarianceStatus = "rejected"
	UpliftVarianceStatusWithdrawn UpliftVarianceStatus = "withdrawn"
)

// UpliftVariance is a uplift variance as the uplift team keeps it.
type UpliftVariance struct {
	Code     string
	Label    string
	Cost     float64
	Discount float64
	SKU      string
	Quantity int
	Margin   float64
	Reviewer string
	Status   UpliftVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftVariance) IsTerminal() bool {
	switch u.Status {
	case UpliftVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftVariance) CanMoveTo(next UpliftVarianceStatus) bool {
	switch u.Status {
	case UpliftVarianceStatusProposed:
		return next == UpliftVarianceStatusRejected
	case UpliftVarianceStatusApproved:
		switch next {
		case UpliftVarianceStatusRejected:
			return true
		}
		return false
	case UpliftVarianceStatusRejected:
		return next == UpliftVarianceStatusWithdrawn
	}
	return false
}

func (u *UpliftVariance) MoveTo(next UpliftVarianceStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift variance %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftVariance) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Label)
}

func (u *UpliftVariance) WeightedExposure() float64 {
	return math.Round(u.Margin*u.Cost*100) / 100
}

func (u *UpliftVariance) Copy() *UpliftVariance {
	return &UpliftVariance{
		Code:     u.Code,
		Label:    u.Label,
		Cost:     u.Cost,
		Discount: u.Discount,
		SKU:      u.SKU,
		Quantity: u.Quantity,
		Margin:   u.Margin,
		Reviewer: u.Reviewer,
		Status:   u.Status,
	}
}

func (u *UpliftVariance) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftVariance starts a uplift variance in status proposed.
func NewUpliftVariance(code string, label string) *UpliftVariance {
	return &UpliftVariance{
		Code:     code,
		Label:    label,
		Cost:     0.0,
		Discount: 0.0,
		SKU:      "",
		Quantity: 0,
		Margin:   0.0,
		Reviewer: "",
		Status:   UpliftVarianceStatusProposed,
	}
}

// UpliftVarianceRule is a rule a uplift variance must pass. Check returns its problems, or none.
type UpliftVarianceRule interface {
	Check(item *UpliftVariance) []string
}

type UpliftVarianceCostRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftVarianceRule = (*UpliftVarianceCostRangeRule)(nil)

func (u *UpliftVarianceCostRangeRule) Check(item *UpliftVariance) []string {
	value := item.Cost
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftVarianceRequiredSKURule struct {
	Message string
}

var _ UpliftVarianceRule = (*UpliftVarianceRequiredSKURule)(nil)

func (u *UpliftVarianceRequiredSKURule) Check(item *UpliftVariance) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftVarianceLabelLengthRule struct {
	MaxLength int
}

var _ UpliftVarianceRule = (*UpliftVarianceLabelLengthRule)(nil)

func (u *UpliftVarianceLabelLengthRule) Check(item *UpliftVariance) []string {
	size := len(item.Label)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftVarianceRequiredReviewerRule struct {
	Message string
}

var _ UpliftVarianceRule = (*UpliftVarianceRequiredReviewerRule)(nil)

func (u *UpliftVarianceRequiredReviewerRule) Check(item *UpliftVariance) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftVarianceValidator runs every rule of a uplift variance.
type UpliftVarianceValidator struct {
	Rules []UpliftVarianceRule
}

func (u *UpliftVarianceValidator) Validate(item *UpliftVariance) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftVarianceValidator) RequireValid(item *UpliftVariance) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftVarianceValidator) ValidateAll(items []*UpliftVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftVarianceValidator() *UpliftVarianceValidator {
	return &UpliftVarianceValidator{
		Rules: []UpliftVarianceRule{
			&UpliftVarianceCostRangeRule{Min: 9.1, Max: 4561.4},
			&UpliftVarianceRequiredSKURule{Message: "uplift variance needs a value"},
			&UpliftVarianceLabelLengthRule{MaxLength: 64},
			&UpliftVarianceRequiredReviewerRule{Message: "uplift variance needs this field"},
		},
	}
}

// UpliftVarianceStore keeps uplift variances by code.
type UpliftVarianceStore interface {
	Find(code string) (*UpliftVariance, bool)
	Save(item *UpliftVariance)
	Remove(code string) bool
	List() []*UpliftVariance
}

// MemoryUpliftVarianceStore keeps records in memory, in the order they were first saved.
type MemoryUpliftVarianceStore struct {
	Items map[string]*UpliftVariance
	Order []string
}

var _ UpliftVarianceStore = (*MemoryUpliftVarianceStore)(nil)

func (m *MemoryUpliftVarianceStore) Find(code string) (*UpliftVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftVarianceStore) Save(item *UpliftVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftVarianceStore) Remove(code string) bool {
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

func (m *MemoryUpliftVarianceStore) List() []*UpliftVariance {
	out := []*UpliftVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftVarianceStore() UpliftVarianceStore {
	return &MemoryUpliftVarianceStore{Items: map[string]*UpliftVariance{}, Order: []string{}}
}

// CachedUpliftVarianceStore serves reads from a short-lived cache in front of another store.
type CachedUpliftVarianceStore struct {
	Inner  UpliftVarianceStore
	Cache  *cache.TTLCache[*UpliftVariance]
	Hits   int
	Misses int
}

var _ UpliftVarianceStore = (*CachedUpliftVarianceStore)(nil)

func (c *CachedUpliftVarianceStore) Find(code string) (*UpliftVariance, bool) {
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

func (c *CachedUpliftVarianceStore) Save(item *UpliftVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftVarianceStore) List() []*UpliftVariance {
	return c.Inner.List()
}

func NewCachedUpliftVarianceStore(inner UpliftVarianceStore, ttl int, clockValue clock.Clock) UpliftVarianceStore {
	return &CachedUpliftVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftVariance](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftVarianceQuery selects uplift variances. Empty fields match all.
type UpliftVarianceQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (u *UpliftVarianceQuery) Matches(item *UpliftVariance) bool {
	if u.Label != "" && text.Normalize(item.Label) != text.Normalize(u.Label) {
		return false
	}
	if item.Discount < u.MinDiscount {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftVarianceQuery) Apply(items []*UpliftVariance) []*UpliftVariance {
	matched := collections.Filter(items, func(candidate *UpliftVariance) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftVariances(store UpliftVarianceStore, query *UpliftVarianceQuery) []*UpliftVariance {
	return query.Apply(store.List())
}

// UpliftVarianceStep is one step of the uplift variance calculation.
type UpliftVarianceStep interface {
	Describe() string
	Adjust(item *UpliftVariance, value float64) float64
}

type TieredUpliftVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftVarianceStep = (*TieredUpliftVarianceAdjuster)(nil)

func (tuva *TieredUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuva.Bounds))
}

func (tuva *TieredUpliftVarianceAdjuster) Adjust(item *UpliftVariance, value float64) float64 {
	for index := range len(tuva.Bounds) {
		if value <= tuva.Bounds[index] && index < len(tuva.Rates) {
			return value * tuva.Rates[index]
		}
	}
	return value
}

type PercentUpliftVarianceAdjuster struct {
	Percent float64
}

var _ UpliftVarianceStep = (*PercentUpliftVarianceAdjuster)(nil)

func (p *PercentUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftVarianceAdjuster) Adjust(item *UpliftVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingUpliftVarianceAdjuster struct {
	Step float64
}

var _ UpliftVarianceStep = (*RoundingUpliftVarianceAdjuster)(nil)

func (r *RoundingUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftVarianceAdjuster) Adjust(item *UpliftVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapUpliftVarianceAdjuster struct {
	Cap float64
}

var _ UpliftVarianceStep = (*CapUpliftVarianceAdjuster)(nil)

func (c *CapUpliftVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftVarianceAdjuster) Adjust(item *UpliftVariance, value float64) float64 {
	return min(value, c.Cap)
}

// UpliftVarianceEngine runs the uplift variance steps in order and keeps a trace of each.
type UpliftVarianceEngine struct {
	Steps   []UpliftVarianceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftVarianceEngine) Run(item *UpliftVariance) float64 {
	current := item.WeightedExposure()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftVarianceEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftVarianceEngine) EvaluateAll(items []*UpliftVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftVarianceEngine() *UpliftVarianceEngine {
	return &UpliftVarianceEngine{
		Steps: []UpliftVarianceStep{
			&TieredUpliftVarianceAdjuster{
				Bounds: []float64{405.0, 659.0, 4460.0, 7620.0},
				Rates:  []float64{1.12, 1.02, 0.86, 0.8},
			},
			&PercentUpliftVarianceAdjuster{Percent: 0.9},
			&RoundingUpliftVarianceAdjuster{Step: 0.25},
			&CapUpliftVarianceAdjuster{Cap: 44089.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 30834.2,
	}
}

// UpliftVarianceView how screens and exports show a uplift variance.
type UpliftVarianceView struct {
	Code         string
	Label        string
	Cost         string
	DiscountText string
	SKU          string
	Quantity     string
	MarginText   string
	Reviewer     string
	StatusLabel  string
}

func ToUpliftVarianceView(item *UpliftVariance) *UpliftVarianceView {
	return &UpliftVarianceView{
		Code:         item.Code,
		Label:        item.Label,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		SKU:          item.SKU,
		Quantity:     strconv.Itoa(item.Quantity),
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Reviewer:     text.Truncate(item.Reviewer, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftVarianceViews(items []*UpliftVariance) []*UpliftVarianceView {
	views := []*UpliftVarianceView{}
	for _, item := range items {
		views = append(views, ToUpliftVarianceView(item))
	}
	return views
}

func SumUpliftVarianceView(view *UpliftVarianceView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedCost + parsedDiscount + float64(parsedQuantity), nil
}

// UpliftVarianceReport totals of uplift variances by label.
type UpliftVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftVarianceReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftVarianceReport(title string, items []*UpliftVariance, clockValue clock.Clock) *UpliftVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &UpliftVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func UpliftVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func UpliftVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeUpliftVariance runs the default retry policy against a probe that succeeds late.
func ProbeUpliftVariance() int {
	policy := retry.DefaultPolicy("uplift-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeUpliftVarianceCode puts a uplift variance code in its canonical UV- form.
func NormalizeUpliftVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UV-") {
		return clean
	}
	return fmt.Sprintf("UV-%v", strings.ReplaceAll(clean, " ", "-"))
}
