// Package remittanceadjustment holds the fallback remittance adjustment records of ledgerops's remittance
// work, and the rules, stores, and calculations around them.
package remittanceadjustment

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackRemittanceAdjustmentStatus where a fallback remittance adjustment is in its life cycle.
type FallbackRemittanceAdjustmentStatus string

const (
	FallbackRemittanceAdjustmentStatusCreated   FallbackRemittanceAdjustmentStatus = "created"
	FallbackRemittanceAdjustmentStatusValidated FallbackRemittanceAdjustmentStatus = "validated"
	FallbackRemittanceAdjustmentStatusPublished FallbackRemittanceAdjustmentStatus = "published"
	FallbackRemittanceAdjustmentStatusRetired   FallbackRemittanceAdjustmentStatus = "retired"
)

// FallbackRemittanceAdjustment is one fallback remittance adjustment, with what the planners need to act on
// it.
type FallbackRemittanceAdjustment struct {
	Code         string
	Name         string
	DiscountRate float64
	Checksum     string
	Cost         float64
	BasketSize   int
	Tags         []string
	Summary      string
	ExpiresAt    int
	MarginRate   float64
	Status       FallbackRemittanceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackRemittanceAdjustment) IsTerminal() bool {
	switch f.Status {
	case FallbackRemittanceAdjustmentStatusRetired:
		return true
	}
	return false
}

func (f *FallbackRemittanceAdjustment) CanMoveTo(next FallbackRemittanceAdjustmentStatus) bool {
	switch f.Status {
	case FallbackRemittanceAdjustmentStatusCreated:
		return next == FallbackRemittanceAdjustmentStatusRetired
	case FallbackRemittanceAdjustmentStatusValidated:
		switch next {
		case FallbackRemittanceAdjustmentStatusPublished, FallbackRemittanceAdjustmentStatusRetired:
			return true
		}
		return false
	case FallbackRemittanceAdjustmentStatusPublished:
		switch next {
		case FallbackRemittanceAdjustmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackRemittanceAdjustment) MoveTo(next FallbackRemittanceAdjustmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback remittance adjustment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackRemittanceAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "fallback remittance adjustment", f.Code)
}

func (f *FallbackRemittanceAdjustment) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FallbackRemittanceAdjustment) ProjectedValue() float64 {
	return math.Round(float64(f.ExpiresAt)*f.DiscountRate*100) / 100
}

func (f *FallbackRemittanceAdjustment) Copy() *FallbackRemittanceAdjustment {
	return &FallbackRemittanceAdjustment{
		Code:         f.Code,
		Name:         f.Name,
		DiscountRate: f.DiscountRate,
		Checksum:     f.Checksum,
		Cost:         f.Cost,
		BasketSize:   f.BasketSize,
		Tags:         f.Tags,
		Summary:      f.Summary,
		ExpiresAt:    f.ExpiresAt,
		MarginRate:   f.MarginRate,
		Status:       f.Status,
	}
}

func (f *FallbackRemittanceAdjustment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackRemittanceAdjustment starts a fallback remittance adjustment in status created.
func NewFallbackRemittanceAdjustment(code string, name string) *FallbackRemittanceAdjustment {
	return &FallbackRemittanceAdjustment{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Checksum:     "",
		Cost:         0.0,
		BasketSize:   0,
		Tags:         []string{},
		Summary:      "",
		ExpiresAt:    0,
		MarginRate:   0.0,
		Status:       FallbackRemittanceAdjustmentStatusCreated,
	}
}

// FallbackRemittanceAdjustmentRule is a rule a fallback remittance adjustment must pass. Check returns its
// problems, or none.
type FallbackRemittanceAdjustmentRule interface {
	Check(item *FallbackRemittanceAdjustment) []string
}

type FallbackRemittanceAdjustmentCostRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentCostRangeRule)(nil)

func (f *FallbackRemittanceAdjustmentCostRangeRule) Check(item *FallbackRemittanceAdjustment) []string {
	value := item.Cost
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackRemittanceAdjustmentDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentDiscountRateRangeRule)(nil)

func (f *FallbackRemittanceAdjustmentDiscountRateRangeRule) Check(item *FallbackRemittanceAdjustment) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackRemittanceAdjustmentAllowedCodeRule struct {
	Allowed []string
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentAllowedCodeRule)(nil)

func (f *FallbackRemittanceAdjustmentAllowedCodeRule) Check(item *FallbackRemittanceAdjustment) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type FallbackRemittanceAdjustmentRequiredCodeRule struct {
	Message string
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentRequiredCodeRule)(nil)

func (f *FallbackRemittanceAdjustmentRequiredCodeRule) Check(item *FallbackRemittanceAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackRemittanceAdjustmentBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentBasketSizeRangeRule)(nil)

func (f *FallbackRemittanceAdjustmentBasketSizeRangeRule) Check(item *FallbackRemittanceAdjustment) []string {
	value := item.BasketSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackRemittanceAdjustmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ FallbackRemittanceAdjustmentRule = (*FallbackRemittanceAdjustmentTagsLimitRule)(nil)

func (f *FallbackRemittanceAdjustmentTagsLimitRule) Check(item *FallbackRemittanceAdjustment) []string {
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

// FallbackRemittanceAdjustmentValidator runs every rule of a fallback remittance adjustment.
type FallbackRemittanceAdjustmentValidator struct {
	Rules []FallbackRemittanceAdjustmentRule
}

func (f *FallbackRemittanceAdjustmentValidator) Validate(item *FallbackRemittanceAdjustment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackRemittanceAdjustmentValidator) RequireValid(item *FallbackRemittanceAdjustment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackRemittanceAdjustmentValidator) ValidateAll(items []*FallbackRemittanceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackRemittanceAdjustmentValidator() *FallbackRemittanceAdjustmentValidator {
	return &FallbackRemittanceAdjustmentValidator{
		Rules: []FallbackRemittanceAdjustmentRule{
			&FallbackRemittanceAdjustmentCostRangeRule{Min: 3.8, Max: 3583.1},
			&FallbackRemittanceAdjustmentDiscountRateRangeRule{Min: 5.5, Max: 667.2},
			&FallbackRemittanceAdjustmentAllowedCodeRule{Allowed: []string{"seasonal"}},
			&FallbackRemittanceAdjustmentRequiredCodeRule{
				Message: "fallback remittance adjustment needs this field",
			},
			&FallbackRemittanceAdjustmentBasketSizeRangeRule{Min: 80, Max: 120},
			&FallbackRemittanceAdjustmentTagsLimitRule{MaxCount: 16, Banned: []string{"capped"}},
		},
	}
}

// FallbackRemittanceAdjustmentStore keeps fallback remittance adjustments by code.
type FallbackRemittanceAdjustmentStore interface {
	Find(code string) (*FallbackRemittanceAdjustment, bool)
	Save(item *FallbackRemittanceAdjustment)
	Remove(code string) bool
	List() []*FallbackRemittanceAdjustment
}

// MemoryFallbackRemittanceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryFallbackRemittanceAdjustmentStore struct {
	Items map[string]*FallbackRemittanceAdjustment
	Order []string
}

var _ FallbackRemittanceAdjustmentStore = (*MemoryFallbackRemittanceAdjustmentStore)(nil)

func (m *MemoryFallbackRemittanceAdjustmentStore) Find(code string) (*FallbackRemittanceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackRemittanceAdjustmentStore) Save(item *FallbackRemittanceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackRemittanceAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryFallbackRemittanceAdjustmentStore) List() []*FallbackRemittanceAdjustment {
	out := []*FallbackRemittanceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackRemittanceAdjustmentStore() FallbackRemittanceAdjustmentStore {
	return &MemoryFallbackRemittanceAdjustmentStore{
		Items: map[string]*FallbackRemittanceAdjustment{},
		Order: []string{},
	}
}

// CachedFallbackRemittanceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedFallbackRemittanceAdjustmentStore struct {
	Inner  FallbackRemittanceAdjustmentStore
	Cache  *cache.TTLCache[*FallbackRemittanceAdjustment]
	Hits   int
	Misses int
}

var _ FallbackRemittanceAdjustmentStore = (*CachedFallbackRemittanceAdjustmentStore)(nil)

func (c *CachedFallbackRemittanceAdjustmentStore) Find(code string) (*FallbackRemittanceAdjustment, bool) {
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

func (c *CachedFallbackRemittanceAdjustmentStore) Save(item *FallbackRemittanceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackRemittanceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackRemittanceAdjustmentStore) List() []*FallbackRemittanceAdjustment {
	return c.Inner.List()
}

func NewCachedFallbackRemittanceAdjustmentStore(inner FallbackRemittanceAdjustmentStore, ttl int, clockValue clock.Clock) FallbackRemittanceAdjustmentStore {
	return &CachedFallbackRemittanceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackRemittanceAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackRemittanceAdjustmentQuery selects fallback remittance adjustments. Empty fields match all.
type FallbackRemittanceAdjustmentQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FallbackRemittanceAdjustmentQuery) Matches(item *FallbackRemittanceAdjustment) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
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

func (f *FallbackRemittanceAdjustmentQuery) Apply(items []*FallbackRemittanceAdjustment) []*FallbackRemittanceAdjustment {
	matched := collections.Filter(items, func(candidate *FallbackRemittanceAdjustment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackRemittanceAdjustments(store FallbackRemittanceAdjustmentStore, query *FallbackRemittanceAdjustmentQuery) []*FallbackRemittanceAdjustment {
	return query.Apply(store.List())
}

// FallbackRemittanceAdjustmentModifier is one step of the fallback remittance adjustment calculation.
type FallbackRemittanceAdjustmentModifier interface {
	Describe() string
	Adjust(item *FallbackRemittanceAdjustment, value float64) float64
}

type RoundingFallbackRemittanceAdjustmentAdjuster struct {
	Step float64
}

var _ FallbackRemittanceAdjustmentModifier = (*RoundingFallbackRemittanceAdjustmentAdjuster)(nil)

func (r *RoundingFallbackRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackRemittanceAdjustmentAdjuster) Adjust(item *FallbackRemittanceAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFallbackRemittanceAdjustmentAdjuster struct {
	Minimum float64
}

var _ FallbackRemittanceAdjustmentModifier = (*MinimumFallbackRemittanceAdjustmentAdjuster)(nil)

func (m *MinimumFallbackRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackRemittanceAdjustmentAdjuster) Adjust(item *FallbackRemittanceAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedFallbackRemittanceAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackRemittanceAdjustmentModifier = (*FlaggedFallbackRemittanceAdjustmentAdjuster)(nil)

func (f *FlaggedFallbackRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackRemittanceAdjustmentAdjuster) Adjust(item *FallbackRemittanceAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameFallbackRemittanceAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackRemittanceAdjustmentModifier = (*NameFallbackRemittanceAdjustmentAdjuster)(nil)

func (n *NameFallbackRemittanceAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameFallbackRemittanceAdjustmentAdjuster) Adjust(item *FallbackRemittanceAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapFallbackRemittanceAdjustmentAdjuster struct {
	Cap float64
}

var _ FallbackRemittanceAdjustmentModifier = (*CapFallbackRemittanceAdjustmentAdjuster)(nil)

func (c *CapFallbackRemittanceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackRemittanceAdjustmentAdjuster) Adjust(item *FallbackRemittanceAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// FallbackRemittanceAdjustmentEngine runs the fallback remittance adjustment steps in order and keeps a trace
// of each.
type FallbackRemittanceAdjustmentEngine struct {
	Steps   []FallbackRemittanceAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackRemittanceAdjustmentEngine) Run(item *FallbackRemittanceAdjustment) float64 {
	current := item.ProjectedValue()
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

func (f *FallbackRemittanceAdjustmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackRemittanceAdjustmentEngine) EvaluateAll(items []*FallbackRemittanceAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackRemittanceAdjustmentEngine(flagsValue *flags.Registry) *FallbackRemittanceAdjustmentEngine {
	return &FallbackRemittanceAdjustmentEngine{
		Steps: []FallbackRemittanceAdjustmentModifier{
			&RoundingFallbackRemittanceAdjustmentAdjuster{Step: 0.05},
			&MinimumFallbackRemittanceAdjustmentAdjuster{Minimum: 5.0},
			&FlaggedFallbackRemittanceAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-remittance-adjustment-rolling",
				Percent: 9.7,
			},
			&NameFallbackRemittanceAdjustmentAdjuster{Factors: map[string]float64{"south": 1.19, "east": 1.33}},
			&CapFallbackRemittanceAdjustmentAdjuster{Cap: 7617.0},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 23139.6,
	}
}

// FallbackRemittanceAdjustmentReport totals of fallback remittance adjustments by name.
type FallbackRemittanceAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackRemittanceAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackRemittanceAdjustmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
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

func BuildFallbackRemittanceAdjustmentReport(title string, items []*FallbackRemittanceAdjustment, clockValue clock.Clock) *FallbackRemittanceAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *FallbackRemittanceAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackRemittanceAdjustment) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackRemittanceAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyFallbackRemittanceAdjustment names the band a fallback remittance adjustment score falls in.
func ClassifyFallbackRemittanceAdjustment(score float64) string {
	if score < 16.5 {
		return "medium"
	}
	if score < 21.1 {
		return "elevated"
	}
	return "high"
}

// FallbackRemittanceAdjustmentBudgetFit counts how many amounts fit in a budget of 30626.0, in order.
func FallbackRemittanceAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30626.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
