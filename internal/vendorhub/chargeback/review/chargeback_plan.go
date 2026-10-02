package review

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

// ChargebackPlanStatus where a chargeback plan is in its life cycle.
type ChargebackPlanStatus string

const (
	ChargebackPlanStatusOpen     ChargebackPlanStatus = "open"
	ChargebackPlanStatusInReview ChargebackPlanStatus = "in_review"
	ChargebackPlanStatusResolved ChargebackPlanStatus = "resolved"
	ChargebackPlanStatusReopened ChargebackPlanStatus = "reopened"
	ChargebackPlanStatusArchived ChargebackPlanStatus = "archived"
)

// ChargebackPlan is one chargeback plan, with what the planners need to act on it.
type ChargebackPlan struct {
	Code      string
	Title     string
	Tags      []string
	SKU       string
	ListPrice float64
	Source    string
	Status    ChargebackPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackPlan) IsTerminal() bool {
	switch c.Status {
	case ChargebackPlanStatusArchived:
		return true
	}
	return false
}

func (c *ChargebackPlan) CanMoveTo(next ChargebackPlanStatus) bool {
	switch c.Status {
	case ChargebackPlanStatusOpen:
		return next == ChargebackPlanStatusResolved || next == ChargebackPlanStatusArchived
	case ChargebackPlanStatusInReview:
		return next == ChargebackPlanStatusReopened || next == ChargebackPlanStatusArchived
	case ChargebackPlanStatusResolved:
		return next == ChargebackPlanStatusReopened
	case ChargebackPlanStatusReopened:
		return next == ChargebackPlanStatusArchived
	}
	return false
}

func (c *ChargebackPlan) MoveTo(next ChargebackPlanStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback plan %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackPlan) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ChargebackPlan) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ChargebackPlan) MeasuredValue() float64 {
	return c.ListPrice
}

func (c *ChargebackPlan) Copy() *ChargebackPlan {
	return &ChargebackPlan{
		Code:      c.Code,
		Title:     c.Title,
		Tags:      c.Tags,
		SKU:       c.SKU,
		ListPrice: c.ListPrice,
		Source:    c.Source,
		Status:    c.Status,
	}
}

func (c *ChargebackPlan) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackPlan starts a chargeback plan in status open.
func NewChargebackPlan(code string, title string) *ChargebackPlan {
	return &ChargebackPlan{
		Code:      code,
		Title:     title,
		Tags:      []string{},
		SKU:       "",
		ListPrice: 0.0,
		Source:    "",
		Status:    ChargebackPlanStatusOpen,
	}
}

// ChargebackPlanRule is a rule a chargeback plan must pass. Check returns its problems, or none.
type ChargebackPlanRule interface {
	Check(item *ChargebackPlan) []string
}

type ChargebackPlanTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ChargebackPlanRule = (*ChargebackPlanTagsLimitRule)(nil)

func (c *ChargebackPlanTagsLimitRule) Check(item *ChargebackPlan) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ChargebackPlanSKULengthRule struct {
	MaxLength int
}

var _ ChargebackPlanRule = (*ChargebackPlanSKULengthRule)(nil)

func (c *ChargebackPlanSKULengthRule) Check(item *ChargebackPlan) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackPlanTitleLengthRule struct {
	MaxLength int
}

var _ ChargebackPlanRule = (*ChargebackPlanTitleLengthRule)(nil)

func (c *ChargebackPlanTitleLengthRule) Check(item *ChargebackPlan) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackPlanValidator runs every rule of a chargeback plan.
type ChargebackPlanValidator struct {
	Rules []ChargebackPlanRule
}

func (c *ChargebackPlanValidator) Validate(item *ChargebackPlan) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackPlanValidator) RequireValid(item *ChargebackPlan) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackPlanValidator) ValidateAll(items []*ChargebackPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackPlanValidator() *ChargebackPlanValidator {
	return &ChargebackPlanValidator{
		Rules: []ChargebackPlanRule{
			&ChargebackPlanTagsLimitRule{MaxCount: 255, Banned: []string{}},
			&ChargebackPlanSKULengthRule{MaxLength: 80},
			&ChargebackPlanTitleLengthRule{MaxLength: 16},
		},
	}
}

// ChargebackPlanStore keeps chargeback plans by code.
type ChargebackPlanStore interface {
	Find(code string) (*ChargebackPlan, bool)
	Save(item *ChargebackPlan)
	Remove(code string) bool
	List() []*ChargebackPlan
}

// MemoryChargebackPlanStore keeps records in memory, in the order they were first saved.
type MemoryChargebackPlanStore struct {
	Items map[string]*ChargebackPlan
	Order []string
}

var _ ChargebackPlanStore = (*MemoryChargebackPlanStore)(nil)

func (m *MemoryChargebackPlanStore) Find(code string) (*ChargebackPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackPlanStore) Save(item *ChargebackPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackPlanStore) Remove(code string) bool {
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

func (m *MemoryChargebackPlanStore) List() []*ChargebackPlan {
	out := []*ChargebackPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackPlanStore() ChargebackPlanStore {
	return &MemoryChargebackPlanStore{Items: map[string]*ChargebackPlan{}, Order: []string{}}
}

// CachedChargebackPlanStore serves reads from a short-lived cache in front of another store.
type CachedChargebackPlanStore struct {
	Inner  ChargebackPlanStore
	Cache  *cache.TTLCache[*ChargebackPlan]
	Hits   int
	Misses int
}

var _ ChargebackPlanStore = (*CachedChargebackPlanStore)(nil)

func (c *CachedChargebackPlanStore) Find(code string) (*ChargebackPlan, bool) {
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

func (c *CachedChargebackPlanStore) Save(item *ChargebackPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackPlanStore) List() []*ChargebackPlan {
	return c.Inner.List()
}

func NewCachedChargebackPlanStore(inner ChargebackPlanStore, ttl int, clockValue clock.Clock) ChargebackPlanStore {
	return &CachedChargebackPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackPlanQuery selects chargeback plans. Empty fields match all.
type ChargebackPlanQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (c *ChargebackPlanQuery) Matches(item *ChargebackPlan) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.ListPrice < c.MinListPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackPlanQuery) Apply(items []*ChargebackPlan) []*ChargebackPlan {
	matched := collections.Filter(items, func(candidate *ChargebackPlan) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackPlans(store ChargebackPlanStore, query *ChargebackPlanQuery) []*ChargebackPlan {
	return query.Apply(store.List())
}

// ChargebackPlanFactor is one step of the chargeback plan calculation.
type ChargebackPlanFactor interface {
	Describe() string
	Adjust(item *ChargebackPlan, value float64) float64
}

type PercentChargebackPlanAdjuster struct {
	Percent float64
}

var _ ChargebackPlanFactor = (*PercentChargebackPlanAdjuster)(nil)

func (p *PercentChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackPlanAdjuster) Adjust(item *ChargebackPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapChargebackPlanAdjuster struct {
	Cap float64
}

var _ ChargebackPlanFactor = (*CapChargebackPlanAdjuster)(nil)

func (c *CapChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackPlanAdjuster) Adjust(item *ChargebackPlan, value float64) float64 {
	return min(value, c.Cap)
}

type ChargebackPlanListPriceOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackPlanFactor = (*ChargebackPlanListPriceOffsetAdjuster)(nil)

func (c *ChargebackPlanListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", c.Weight)
}

func (c *ChargebackPlanListPriceOffsetAdjuster) Adjust(item *ChargebackPlan, value float64) float64 {
	return value + item.ListPrice*c.Weight
}

type MinimumChargebackPlanAdjuster struct {
	Minimum float64
}

var _ ChargebackPlanFactor = (*MinimumChargebackPlanAdjuster)(nil)

func (m *MinimumChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackPlanAdjuster) Adjust(item *ChargebackPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChargebackPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackPlanFactor = (*FlaggedChargebackPlanAdjuster)(nil)

func (f *FlaggedChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackPlanAdjuster) Adjust(item *ChargebackPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChargebackPlanEngine runs the chargeback plan steps in order and keeps a trace of each.
type ChargebackPlanEngine struct {
	Steps   []ChargebackPlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackPlanEngine) Price(item *ChargebackPlan) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackPlanEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackPlanEngine) EvaluateAll(items []*ChargebackPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChargebackPlanEngine(flagsValue *flags.Registry) *ChargebackPlanEngine {
	return &ChargebackPlanEngine{
		Steps: []ChargebackPlanFactor{
			&PercentChargebackPlanAdjuster{Percent: 22.2},
			&CapChargebackPlanAdjuster{Cap: 11085.0},
			&ChargebackPlanListPriceOffsetAdjuster{Weight: 1.53},
			&MinimumChargebackPlanAdjuster{Minimum: 28.0},
			&FlaggedChargebackPlanAdjuster{Flags: flagsValue, Flag: "chargeback-plan-fallback", Percent: 1.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 90702.8,
	}
}

// ChargebackPlanReport totals of chargeback plans by source.
type ChargebackPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackPlanReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackPlanReport(title string, items []*ChargebackPlan, clockValue clock.Clock) *ChargebackPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ChargebackPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChargebackPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeChargebackPlanCode puts a chargeback plan code in its canonical CP- form.
func NormalizeChargebackPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CP-") {
		return clean
	}
	return fmt.Sprintf("CP-%v", strings.ReplaceAll(clean, " ", "-"))
}
