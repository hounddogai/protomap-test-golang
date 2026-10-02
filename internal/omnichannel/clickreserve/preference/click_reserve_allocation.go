package preference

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

// ClickReserveAllocationStatus where a click reserve allocation is in its life cycle.
type ClickReserveAllocationStatus string

const (
	ClickReserveAllocationStatusIdle     ClickReserveAllocationStatus = "idle"
	ClickReserveAllocationStatusWarming  ClickReserveAllocationStatus = "warming"
	ClickReserveAllocationStatusReady    ClickReserveAllocationStatus = "ready"
	ClickReserveAllocationStatusDraining ClickReserveAllocationStatus = "draining"
	ClickReserveAllocationStatusStopped  ClickReserveAllocationStatus = "stopped"
)

// ClickReserveAllocation is the record of a click reserve allocation and its current status.
type ClickReserveAllocation struct {
	Code     string
	Name     string
	Category string
	Label    string
	Locale   string
	Score    float64
	Status   ClickReserveAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveAllocation) IsTerminal() bool {
	switch c.Status {
	case ClickReserveAllocationStatusStopped:
		return true
	}
	return false
}

func (c *ClickReserveAllocation) CanMoveTo(next ClickReserveAllocationStatus) bool {
	switch c.Status {
	case ClickReserveAllocationStatusIdle:
		switch next {
		case ClickReserveAllocationStatusDraining:
			return true
		}
		return false
	case ClickReserveAllocationStatusWarming:
		return next == ClickReserveAllocationStatusReady || next == ClickReserveAllocationStatusDraining
	case ClickReserveAllocationStatusReady:
		switch next {
		case ClickReserveAllocationStatusStopped:
			return true
		}
		return false
	case ClickReserveAllocationStatusDraining:
		return next == ClickReserveAllocationStatusStopped
	}
	return false
}

func (c *ClickReserveAllocation) MoveTo(next ClickReserveAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *ClickReserveAllocation) MeasuredValue() float64 {
	return c.Score
}

func (c *ClickReserveAllocation) Copy() *ClickReserveAllocation {
	return &ClickReserveAllocation{
		Code:     c.Code,
		Name:     c.Name,
		Category: c.Category,
		Label:    c.Label,
		Locale:   c.Locale,
		Score:    c.Score,
		Status:   c.Status,
	}
}

func (c *ClickReserveAllocation) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewClickReserveAllocation starts a click reserve allocation in status idle.
func NewClickReserveAllocation(code string, name string) *ClickReserveAllocation {
	return &ClickReserveAllocation{
		Code:     code,
		Name:     name,
		Category: "",
		Label:    "",
		Locale:   "",
		Score:    0.0,
		Status:   ClickReserveAllocationStatusIdle,
	}
}

// ClickReserveAllocationRule is a rule a click reserve allocation must pass. Check returns its problems, or
// none.
type ClickReserveAllocationRule interface {
	Check(item *ClickReserveAllocation) []string
}

type ClickReserveAllocationRequiredLabelRule struct {
	Message string
}

var _ ClickReserveAllocationRule = (*ClickReserveAllocationRequiredLabelRule)(nil)

func (c *ClickReserveAllocationRequiredLabelRule) Check(item *ClickReserveAllocation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAllocationRequiredCategoryRule struct {
	Message string
}

var _ ClickReserveAllocationRule = (*ClickReserveAllocationRequiredCategoryRule)(nil)

func (c *ClickReserveAllocationRequiredCategoryRule) Check(item *ClickReserveAllocation) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAllocationRequiredNameRule struct {
	Message string
}

var _ ClickReserveAllocationRule = (*ClickReserveAllocationRequiredNameRule)(nil)

func (c *ClickReserveAllocationRequiredNameRule) Check(item *ClickReserveAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAllocationCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveAllocationRule = (*ClickReserveAllocationCodePrefixRule)(nil)

func (c *ClickReserveAllocationCodePrefixRule) Check(item *ClickReserveAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClickReserveAllocationValidator runs every rule of a click reserve allocation.
type ClickReserveAllocationValidator struct {
	Rules []ClickReserveAllocationRule
}

func (c *ClickReserveAllocationValidator) Validate(item *ClickReserveAllocation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveAllocationValidator) RequireValid(item *ClickReserveAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveAllocationValidator) ValidateAll(items []*ClickReserveAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveAllocationValidator() *ClickReserveAllocationValidator {
	return &ClickReserveAllocationValidator{
		Rules: []ClickReserveAllocationRule{
			&ClickReserveAllocationRequiredLabelRule{Message: "click reserve allocation needs this field"},
			&ClickReserveAllocationRequiredCategoryRule{Message: "click reserve allocation needs a value"},
			&ClickReserveAllocationRequiredNameRule{Message: "click reserve allocation needs an entry"},
			&ClickReserveAllocationCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ClickReserveAllocationStore keeps click reserve allocations by code.
type ClickReserveAllocationStore interface {
	Find(code string) (*ClickReserveAllocation, bool)
	Save(item *ClickReserveAllocation)
	Remove(code string) bool
	List() []*ClickReserveAllocation
}

// MemoryClickReserveAllocationStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveAllocationStore struct {
	Items map[string]*ClickReserveAllocation
	Order []string
}

var _ ClickReserveAllocationStore = (*MemoryClickReserveAllocationStore)(nil)

func (m *MemoryClickReserveAllocationStore) Find(code string) (*ClickReserveAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveAllocationStore) Save(item *ClickReserveAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveAllocationStore) Remove(code string) bool {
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

func (m *MemoryClickReserveAllocationStore) List() []*ClickReserveAllocation {
	out := []*ClickReserveAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveAllocationStore() ClickReserveAllocationStore {
	return &MemoryClickReserveAllocationStore{Items: map[string]*ClickReserveAllocation{}, Order: []string{}}
}

// CachedClickReserveAllocationStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveAllocationStore struct {
	Inner  ClickReserveAllocationStore
	Cache  *cache.TTLCache[*ClickReserveAllocation]
	Hits   int
	Misses int
}

var _ ClickReserveAllocationStore = (*CachedClickReserveAllocationStore)(nil)

func (c *CachedClickReserveAllocationStore) Find(code string) (*ClickReserveAllocation, bool) {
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

func (c *CachedClickReserveAllocationStore) Save(item *ClickReserveAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveAllocationStore) List() []*ClickReserveAllocation {
	return c.Inner.List()
}

func NewCachedClickReserveAllocationStore(inner ClickReserveAllocationStore, ttl int, clockValue clock.Clock) ClickReserveAllocationStore {
	return &CachedClickReserveAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveAllocationQuery selects click reserve allocations. Empty fields match all.
type ClickReserveAllocationQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ClickReserveAllocationQuery) Matches(item *ClickReserveAllocation) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveAllocationQuery) Apply(items []*ClickReserveAllocation) []*ClickReserveAllocation {
	matched := collections.Filter(items, func(candidate *ClickReserveAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveAllocations(store ClickReserveAllocationStore, query *ClickReserveAllocationQuery) []*ClickReserveAllocation {
	return query.Apply(store.List())
}

// ClickReserveAllocationStep is one step of the click reserve allocation calculation.
type ClickReserveAllocationStep interface {
	Describe() string
	Adjust(item *ClickReserveAllocation, value float64) float64
}

type MinimumClickReserveAllocationAdjuster struct {
	Minimum float64
}

var _ ClickReserveAllocationStep = (*MinimumClickReserveAllocationAdjuster)(nil)

func (m *MinimumClickReserveAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveAllocationAdjuster) Adjust(item *ClickReserveAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingClickReserveAllocationAdjuster struct {
	Step float64
}

var _ ClickReserveAllocationStep = (*RoundingClickReserveAllocationAdjuster)(nil)

func (r *RoundingClickReserveAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveAllocationAdjuster) Adjust(item *ClickReserveAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClickReserveAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveAllocationStep = (*FlaggedClickReserveAllocationAdjuster)(nil)

func (f *FlaggedClickReserveAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveAllocationAdjuster) Adjust(item *ClickReserveAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapClickReserveAllocationAdjuster struct {
	Cap float64
}

var _ ClickReserveAllocationStep = (*CapClickReserveAllocationAdjuster)(nil)

func (c *CapClickReserveAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveAllocationAdjuster) Adjust(item *ClickReserveAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// ClickReserveAllocationEngine runs the click reserve allocation steps in order and keeps a trace of each.
type ClickReserveAllocationEngine struct {
	Steps   []ClickReserveAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveAllocationEngine) Price(item *ClickReserveAllocation) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveAllocationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveAllocationEngine) EvaluateAll(items []*ClickReserveAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveAllocationEngine(flagsValue *flags.Registry) *ClickReserveAllocationEngine {
	return &ClickReserveAllocationEngine{
		Steps: []ClickReserveAllocationStep{
			&MinimumClickReserveAllocationAdjuster{Minimum: 44.1},
			&RoundingClickReserveAllocationAdjuster{Step: 1.0},
			&FlaggedClickReserveAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-allocation-weighted",
				Percent: 9.2,
			},
			&CapClickReserveAllocationAdjuster{Cap: 18438.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 37797.4,
	}
}

// ClickReserveAllocationView how screens and exports show a click reserve allocation.
type ClickReserveAllocationView struct {
	Code         string
	Name         string
	CategoryText string
	LabelText    string
	Locale       string
	ScoreText    string
	StatusLabel  string
}

func ToClickReserveAllocationView(item *ClickReserveAllocation) *ClickReserveAllocationView {
	return &ClickReserveAllocationView{
		Code:         item.Code,
		Name:         item.Name,
		CategoryText: item.Category,
		LabelText:    item.Label,
		Locale:       text.Truncate(item.Locale, 80),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveAllocationViews(items []*ClickReserveAllocation) []*ClickReserveAllocationView {
	views := []*ClickReserveAllocationView{}
	for _, item := range items {
		views = append(views, ToClickReserveAllocationView(item))
	}
	return views
}

func SumClickReserveAllocationView(view *ClickReserveAllocationView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func ClickReserveAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClickReserveAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClickReserveAllocationBudgetFit counts how many amounts fit in a budget of 61545.0, in order.
func ClickReserveAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61545.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
