package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptivePreferenceSummaryStatus where a adaptive preference summary is in its life cycle.
type AdaptivePreferenceSummaryStatus string

const (
	AdaptivePreferenceSummaryStatusProposed  AdaptivePreferenceSummaryStatus = "proposed"
	AdaptivePreferenceSummaryStatusApproved  AdaptivePreferenceSummaryStatus = "approved"
	AdaptivePreferenceSummaryStatusRejected  AdaptivePreferenceSummaryStatus = "rejected"
	AdaptivePreferenceSummaryStatusWithdrawn AdaptivePreferenceSummaryStatus = "withdrawn"
)

// AdaptivePreferenceSummary is the record of a adaptive preference summary and its current status.
type AdaptivePreferenceSummary struct {
	Code     string
	Label    string
	Discount float64
	Timezone string
	VendorID string
	Tags     []string
	Attempts int
	SKU      string
	Cost     float64
	Sequence int
	Status   AdaptivePreferenceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePreferenceSummary) IsTerminal() bool {
	switch a.Status {
	case AdaptivePreferenceSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptivePreferenceSummary) CanMoveTo(next AdaptivePreferenceSummaryStatus) bool {
	switch a.Status {
	case AdaptivePreferenceSummaryStatusProposed:
		return next == AdaptivePreferenceSummaryStatusApproved
	case AdaptivePreferenceSummaryStatusApproved:
		switch next {
		case AdaptivePreferenceSummaryStatusRejected, AdaptivePreferenceSummaryStatusWithdrawn:
			return true
		}
		return false
	case AdaptivePreferenceSummaryStatusRejected:
		switch next {
		case AdaptivePreferenceSummaryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptivePreferenceSummary) MoveTo(next AdaptivePreferenceSummaryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive preference summary %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptivePreferenceSummary) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AdaptivePreferenceSummary) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AdaptivePreferenceSummary) WeightedTotal() float64 {
	return math.Round((a.Discount+a.Cost)*100) / 100
}

func (a *AdaptivePreferenceSummary) Copy() *AdaptivePreferenceSummary {
	return &AdaptivePreferenceSummary{
		Code:     a.Code,
		Label:    a.Label,
		Discount: a.Discount,
		Timezone: a.Timezone,
		VendorID: a.VendorID,
		Tags:     a.Tags,
		Attempts: a.Attempts,
		SKU:      a.SKU,
		Cost:     a.Cost,
		Sequence: a.Sequence,
		Status:   a.Status,
	}
}

func (a *AdaptivePreferenceSummary) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptivePreferenceSummary starts a adaptive preference summary in status proposed.
func NewAdaptivePreferenceSummary(code string, label string) *AdaptivePreferenceSummary {
	return &AdaptivePreferenceSummary{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		Timezone: "",
		VendorID: "",
		Tags:     []string{},
		Attempts: 0,
		SKU:      "",
		Cost:     0.0,
		Sequence: 0,
		Status:   AdaptivePreferenceSummaryStatusProposed,
	}
}

// AdaptivePreferenceSummaryRule is a rule a adaptive preference summary must pass. Check returns its
// problems, or none.
type AdaptivePreferenceSummaryRule interface {
	Check(item *AdaptivePreferenceSummary) []string
}

type AdaptivePreferenceSummaryDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptivePreferenceSummaryRule = (*AdaptivePreferenceSummaryDiscountRangeRule)(nil)

func (a *AdaptivePreferenceSummaryDiscountRangeRule) Check(item *AdaptivePreferenceSummary) []string {
	value := item.Discount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptivePreferenceSummaryRequiredLabelRule struct {
	Message string
}

var _ AdaptivePreferenceSummaryRule = (*AdaptivePreferenceSummaryRequiredLabelRule)(nil)

func (a *AdaptivePreferenceSummaryRequiredLabelRule) Check(item *AdaptivePreferenceSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePreferenceSummaryCodeLengthRule struct {
	MaxLength int
}

var _ AdaptivePreferenceSummaryRule = (*AdaptivePreferenceSummaryCodeLengthRule)(nil)

func (a *AdaptivePreferenceSummaryCodeLengthRule) Check(item *AdaptivePreferenceSummary) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptivePreferenceSummaryValidator runs every rule of a adaptive preference summary.
type AdaptivePreferenceSummaryValidator struct {
	Rules []AdaptivePreferenceSummaryRule
}

func (a *AdaptivePreferenceSummaryValidator) Validate(item *AdaptivePreferenceSummary) []string {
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

func (a *AdaptivePreferenceSummaryValidator) RequireValid(item *AdaptivePreferenceSummary) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePreferenceSummaryValidator) ValidateAll(items []*AdaptivePreferenceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePreferenceSummaryValidator() *AdaptivePreferenceSummaryValidator {
	return &AdaptivePreferenceSummaryValidator{
		Rules: []AdaptivePreferenceSummaryRule{
			&AdaptivePreferenceSummaryDiscountRangeRule{Min: 8.9, Max: 98.3},
			&AdaptivePreferenceSummaryRequiredLabelRule{Message: "adaptive preference summary needs an entry"},
			&AdaptivePreferenceSummaryCodeLengthRule{MaxLength: 3600},
		},
	}
}

// AdaptivePreferenceSummaryStore keeps adaptive preference summaries by code.
type AdaptivePreferenceSummaryStore interface {
	Find(code string) (*AdaptivePreferenceSummary, bool)
	Save(item *AdaptivePreferenceSummary)
	Remove(code string) bool
	List() []*AdaptivePreferenceSummary
}

// MemoryAdaptivePreferenceSummaryStore keeps records in memory, in the order they were first saved.
type MemoryAdaptivePreferenceSummaryStore struct {
	Items map[string]*AdaptivePreferenceSummary
	Order []string
}

var _ AdaptivePreferenceSummaryStore = (*MemoryAdaptivePreferenceSummaryStore)(nil)

func (m *MemoryAdaptivePreferenceSummaryStore) Find(code string) (*AdaptivePreferenceSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptivePreferenceSummaryStore) Save(item *AdaptivePreferenceSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptivePreferenceSummaryStore) Remove(code string) bool {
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

func (m *MemoryAdaptivePreferenceSummaryStore) List() []*AdaptivePreferenceSummary {
	out := []*AdaptivePreferenceSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptivePreferenceSummaryStore() AdaptivePreferenceSummaryStore {
	return &MemoryAdaptivePreferenceSummaryStore{
		Items: map[string]*AdaptivePreferenceSummary{},
		Order: []string{},
	}
}

// CachedAdaptivePreferenceSummaryStore serves reads from a short-lived cache in front of another store.
type CachedAdaptivePreferenceSummaryStore struct {
	Inner  AdaptivePreferenceSummaryStore
	Cache  *cache.TTLCache[*AdaptivePreferenceSummary]
	Hits   int
	Misses int
}

var _ AdaptivePreferenceSummaryStore = (*CachedAdaptivePreferenceSummaryStore)(nil)

func (c *CachedAdaptivePreferenceSummaryStore) Find(code string) (*AdaptivePreferenceSummary, bool) {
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

func (c *CachedAdaptivePreferenceSummaryStore) Save(item *AdaptivePreferenceSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptivePreferenceSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptivePreferenceSummaryStore) List() []*AdaptivePreferenceSummary {
	return c.Inner.List()
}

func NewCachedAdaptivePreferenceSummaryStore(inner AdaptivePreferenceSummaryStore, ttl int, clockValue clock.Clock) AdaptivePreferenceSummaryStore {
	return &CachedAdaptivePreferenceSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptivePreferenceSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptivePreferenceSummaryQuery selects adaptive preference summaries. Empty fields match all.
type AdaptivePreferenceSummaryQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (a *AdaptivePreferenceSummaryQuery) Matches(item *AdaptivePreferenceSummary) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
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

func (a *AdaptivePreferenceSummaryQuery) Apply(items []*AdaptivePreferenceSummary) []*AdaptivePreferenceSummary {
	matched := collections.Filter(items, func(candidate *AdaptivePreferenceSummary) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptivePreferenceSummaries(store AdaptivePreferenceSummaryStore, query *AdaptivePreferenceSummaryQuery) []*AdaptivePreferenceSummary {
	return query.Apply(store.List())
}

// AdaptivePreferenceSummaryModifier is one step of the adaptive preference summary calculation.
type AdaptivePreferenceSummaryModifier interface {
	Describe() string
	Adjust(item *AdaptivePreferenceSummary, value float64) float64
}

type TieredAdaptivePreferenceSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptivePreferenceSummaryModifier = (*TieredAdaptivePreferenceSummaryAdjuster)(nil)

func (tapsa *TieredAdaptivePreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tapsa.Bounds))
}

func (tapsa *TieredAdaptivePreferenceSummaryAdjuster) Adjust(item *AdaptivePreferenceSummary, value float64) float64 {
	for index := range len(tapsa.Bounds) {
		if value <= tapsa.Bounds[index] && index < len(tapsa.Rates) {
			return value * tapsa.Rates[index]
		}
	}
	return value
}

type MinimumAdaptivePreferenceSummaryAdjuster struct {
	Minimum float64
}

var _ AdaptivePreferenceSummaryModifier = (*MinimumAdaptivePreferenceSummaryAdjuster)(nil)

func (m *MinimumAdaptivePreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptivePreferenceSummaryAdjuster) Adjust(item *AdaptivePreferenceSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAdaptivePreferenceSummaryAdjuster struct {
	Cap float64
}

var _ AdaptivePreferenceSummaryModifier = (*CapAdaptivePreferenceSummaryAdjuster)(nil)

func (c *CapAdaptivePreferenceSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptivePreferenceSummaryAdjuster) Adjust(item *AdaptivePreferenceSummary, value float64) float64 {
	return min(value, c.Cap)
}

type AdaptivePreferenceSummaryAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ AdaptivePreferenceSummaryModifier = (*AdaptivePreferenceSummaryAttemptsOffsetAdjuster)(nil)

func (a *AdaptivePreferenceSummaryAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", a.Weight)
}

func (a *AdaptivePreferenceSummaryAttemptsOffsetAdjuster) Adjust(item *AdaptivePreferenceSummary, value float64) float64 {
	return value + float64(item.Attempts)*a.Weight
}

// AdaptivePreferenceSummaryEngine runs the adaptive preference summary steps in order and keeps a trace of
// each.
type AdaptivePreferenceSummaryEngine struct {
	Steps   []AdaptivePreferenceSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptivePreferenceSummaryEngine) Run(item *AdaptivePreferenceSummary) float64 {
	current := item.WeightedTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptivePreferenceSummaryEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptivePreferenceSummaryEngine) EvaluateAll(items []*AdaptivePreferenceSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptivePreferenceSummaryEngine() *AdaptivePreferenceSummaryEngine {
	return &AdaptivePreferenceSummaryEngine{
		Steps: []AdaptivePreferenceSummaryModifier{
			&TieredAdaptivePreferenceSummaryAdjuster{
				Bounds: []float64{255.0, 335.0, 7817.0},
				Rates:  []float64{0.84, 0.97, 0.96},
			},
			&MinimumAdaptivePreferenceSummaryAdjuster{Minimum: 38.6},
			&CapAdaptivePreferenceSummaryAdjuster{Cap: 11185.0},
			&AdaptivePreferenceSummaryAttemptsOffsetAdjuster{Weight: 1.96},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 80770.7,
	}
}

// AdaptivePreferenceSummaryView how screens and exports show a adaptive preference summary.
type AdaptivePreferenceSummaryView struct {
	Code        string
	Label       string
	Discount    string
	Timezone    string
	VendorID    string
	Attempts    string
	SKU         string
	Cost        string
	Sequence    string
	StatusLabel string
}

func ToAdaptivePreferenceSummaryView(item *AdaptivePreferenceSummary) *AdaptivePreferenceSummaryView {
	return &AdaptivePreferenceSummaryView{
		Code:        item.Code,
		Label:       item.Label,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 40),
		VendorID:    item.VendorID,
		Attempts:    strconv.Itoa(item.Attempts),
		SKU:         item.SKU,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePreferenceSummaryViews(items []*AdaptivePreferenceSummary) []*AdaptivePreferenceSummaryView {
	views := []*AdaptivePreferenceSummaryView{}
	for _, item := range items {
		views = append(views, ToAdaptivePreferenceSummaryView(item))
	}
	return views
}

func SumAdaptivePreferenceSummaryView(view *AdaptivePreferenceSummaryView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedDiscount + float64(parsedAttempts) + parsedCost, nil
}

// AdaptivePreferenceSummaryReport totals of adaptive preference summaries by label.
type AdaptivePreferenceSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptivePreferenceSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptivePreferenceSummaryReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptivePreferenceSummaryReport(title string, items []*AdaptivePreferenceSummary, clockValue clock.Clock) *AdaptivePreferenceSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &AdaptivePreferenceSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptivePreferenceSummaryBudgetFit counts how many amounts fit in a budget of 36660.0, in order.
func AdaptivePreferenceSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36660.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptivePreferenceSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AdaptivePreferenceSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
