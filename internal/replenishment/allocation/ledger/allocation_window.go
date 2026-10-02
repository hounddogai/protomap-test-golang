package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationWindowStatus where a allocation window is in its life cycle.
type AllocationWindowStatus string

const (
	AllocationWindowStatusCreated   AllocationWindowStatus = "created"
	AllocationWindowStatusValidated AllocationWindowStatus = "validated"
	AllocationWindowStatusPublished AllocationWindowStatus = "published"
	AllocationWindowStatusRetired   AllocationWindowStatus = "retired"
)

// AllocationWindow is a allocation window as the allocation team keeps it.
type AllocationWindow struct {
	Code     string
	Label    string
	EndsAt   int
	Cost     float64
	Discount float64
	Margin   float64
	Version  int
	Status   AllocationWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationWindow) IsTerminal() bool {
	switch a.Status {
	case AllocationWindowStatusRetired:
		return true
	}
	return false
}

func (a *AllocationWindow) CanMoveTo(next AllocationWindowStatus) bool {
	switch a.Status {
	case AllocationWindowStatusCreated:
		return next == AllocationWindowStatusPublished
	case AllocationWindowStatusValidated:
		switch next {
		case AllocationWindowStatusPublished:
			return true
		}
		return false
	case AllocationWindowStatusPublished:
		return next == AllocationWindowStatusRetired
	}
	return false
}

func (a *AllocationWindow) MoveTo(next AllocationWindowStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation window %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	a.Version += 1
	return nil
}

func (a *AllocationWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AllocationWindow) WeightedExposure() float64 {
	return math.Round(float64(a.Version)*a.Margin*100) / 100
}

func (a *AllocationWindow) Copy() *AllocationWindow {
	return &AllocationWindow{
		Code:     a.Code,
		Label:    a.Label,
		EndsAt:   a.EndsAt,
		Cost:     a.Cost,
		Discount: a.Discount,
		Margin:   a.Margin,
		Version:  a.Version,
		Status:   a.Status,
	}
}

func (a *AllocationWindow) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationWindow starts a allocation window in status created.
func NewAllocationWindow(code string, label string) *AllocationWindow {
	return &AllocationWindow{
		Code:     code,
		Label:    label,
		EndsAt:   0,
		Cost:     0.0,
		Discount: 0.0,
		Margin:   0.0,
		Version:  0,
		Status:   AllocationWindowStatusCreated,
	}
}

// AllocationWindowRule is a rule a allocation window must pass. Check returns its problems, or none.
type AllocationWindowRule interface {
	Check(item *AllocationWindow) []string
}

type AllocationWindowCodeLengthRule struct {
	MaxLength int
}

var _ AllocationWindowRule = (*AllocationWindowCodeLengthRule)(nil)

func (a *AllocationWindowCodeLengthRule) Check(item *AllocationWindow) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationWindowCostRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationWindowRule = (*AllocationWindowCostRangeRule)(nil)

func (a *AllocationWindowCostRangeRule) Check(item *AllocationWindow) []string {
	value := item.Cost
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationWindowCodePrefixRule struct {
	Prefix string
}

var _ AllocationWindowRule = (*AllocationWindowCodePrefixRule)(nil)

func (a *AllocationWindowCodePrefixRule) Check(item *AllocationWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationWindowLabelLengthRule struct {
	MaxLength int
}

var _ AllocationWindowRule = (*AllocationWindowLabelLengthRule)(nil)

func (a *AllocationWindowLabelLengthRule) Check(item *AllocationWindow) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationWindowAllowedLabelRule struct {
	Allowed []string
}

var _ AllocationWindowRule = (*AllocationWindowAllowedLabelRule)(nil)

func (a *AllocationWindowAllowedLabelRule) Check(item *AllocationWindow) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

// AllocationWindowValidator runs every rule of a allocation window.
type AllocationWindowValidator struct {
	Rules []AllocationWindowRule
}

func (a *AllocationWindowValidator) Validate(item *AllocationWindow) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationWindowValidator) RequireValid(item *AllocationWindow) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationWindowValidator) ValidateAll(items []*AllocationWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationWindowValidator() *AllocationWindowValidator {
	return &AllocationWindowValidator{
		Rules: []AllocationWindowRule{
			&AllocationWindowCodeLengthRule{MaxLength: 80},
			&AllocationWindowCostRangeRule{Min: 5.9, Max: 2925.2},
			&AllocationWindowCodePrefixRule{Prefix: "REF"},
			&AllocationWindowLabelLengthRule{MaxLength: 120},
			&AllocationWindowAllowedLabelRule{Allowed: []string{"adaptive", "scheduled"}},
		},
	}
}

// AllocationWindowStore keeps allocation windows by code.
type AllocationWindowStore interface {
	Find(code string) (*AllocationWindow, bool)
	Save(item *AllocationWindow)
	Remove(code string) bool
	List() []*AllocationWindow
}

// MemoryAllocationWindowStore keeps records in memory, in the order they were first saved.
type MemoryAllocationWindowStore struct {
	Items map[string]*AllocationWindow
	Order []string
}

var _ AllocationWindowStore = (*MemoryAllocationWindowStore)(nil)

func (m *MemoryAllocationWindowStore) Find(code string) (*AllocationWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationWindowStore) Save(item *AllocationWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationWindowStore) Remove(code string) bool {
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

func (m *MemoryAllocationWindowStore) List() []*AllocationWindow {
	out := []*AllocationWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationWindowStore() AllocationWindowStore {
	return &MemoryAllocationWindowStore{Items: map[string]*AllocationWindow{}, Order: []string{}}
}

// CachedAllocationWindowStore serves reads from a short-lived cache in front of another store.
type CachedAllocationWindowStore struct {
	Inner  AllocationWindowStore
	Cache  *cache.TTLCache[*AllocationWindow]
	Hits   int
	Misses int
}

var _ AllocationWindowStore = (*CachedAllocationWindowStore)(nil)

func (c *CachedAllocationWindowStore) Find(code string) (*AllocationWindow, bool) {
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

func (c *CachedAllocationWindowStore) Save(item *AllocationWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationWindowStore) List() []*AllocationWindow {
	return c.Inner.List()
}

func NewCachedAllocationWindowStore(inner AllocationWindowStore, ttl int, clockValue clock.Clock) AllocationWindowStore {
	return &CachedAllocationWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationWindowQuery selects allocation windows. Empty fields match all.
type AllocationWindowQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (a *AllocationWindowQuery) Matches(item *AllocationWindow) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Margin < a.MinMargin {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationWindowQuery) Apply(items []*AllocationWindow) []*AllocationWindow {
	matched := collections.Filter(items, func(candidate *AllocationWindow) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationWindows(store AllocationWindowStore, query *AllocationWindowQuery) []*AllocationWindow {
	return query.Apply(store.List())
}

// AllocationWindowStep is one step of the allocation window calculation.
type AllocationWindowStep interface {
	Describe() string
	Adjust(item *AllocationWindow, value float64) float64
}

type PercentAllocationWindowAdjuster struct {
	Percent float64
}

var _ AllocationWindowStep = (*PercentAllocationWindowAdjuster)(nil)

func (p *PercentAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationWindowAdjuster) Adjust(item *AllocationWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAllocationWindowAdjuster struct {
	Step float64
}

var _ AllocationWindowStep = (*RoundingAllocationWindowAdjuster)(nil)

func (r *RoundingAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationWindowAdjuster) Adjust(item *AllocationWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAllocationWindowAdjuster struct {
	Minimum float64
}

var _ AllocationWindowStep = (*MinimumAllocationWindowAdjuster)(nil)

func (m *MinimumAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationWindowAdjuster) Adjust(item *AllocationWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type AllocationWindowEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ AllocationWindowStep = (*AllocationWindowEndsAtOffsetAdjuster)(nil)

func (a *AllocationWindowEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", a.Weight)
}

func (a *AllocationWindowEndsAtOffsetAdjuster) Adjust(item *AllocationWindow, value float64) float64 {
	return value + float64(item.EndsAt)*a.Weight
}

type CapAllocationWindowAdjuster struct {
	Cap float64
}

var _ AllocationWindowStep = (*CapAllocationWindowAdjuster)(nil)

func (c *CapAllocationWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationWindowAdjuster) Adjust(item *AllocationWindow, value float64) float64 {
	return min(value, c.Cap)
}

// AllocationWindowEngine runs the allocation window steps in order and keeps a trace of each.
type AllocationWindowEngine struct {
	Steps   []AllocationWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationWindowEngine) Price(item *AllocationWindow) float64 {
	current := item.WeightedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationWindowEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationWindowEngine) EvaluateAll(items []*AllocationWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationWindowEngine() *AllocationWindowEngine {
	return &AllocationWindowEngine{
		Steps: []AllocationWindowStep{
			&PercentAllocationWindowAdjuster{Percent: 7.2},
			&RoundingAllocationWindowAdjuster{Step: 0.05},
			&MinimumAllocationWindowAdjuster{Minimum: 3.6},
			&AllocationWindowEndsAtOffsetAdjuster{Weight: 0.27},
			&CapAllocationWindowAdjuster{Cap: 32273.0},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 46874.7,
	}
}

// AllocationWindowView how screens and exports show a allocation window.
type AllocationWindowView struct {
	Code        string
	LabelText   string
	EndsAt      string
	Cost        string
	Discount    string
	Margin      string
	Version     string
	StatusLabel string
}

func ToAllocationWindowView(item *AllocationWindow) *AllocationWindowView {
	return &AllocationWindowView{
		Code:        item.Code,
		LabelText:   item.Label,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationWindowViews(items []*AllocationWindow) []*AllocationWindowView {
	views := []*AllocationWindowView{}
	for _, item := range items {
		views = append(views, ToAllocationWindowView(item))
	}
	return views
}

func SumAllocationWindowView(view *AllocationWindowView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedEndsAt) + parsedCost + parsedDiscount, nil
}

func AllocationWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// AllocationWindowBudgetFit counts how many amounts fit in a budget of 24664.0, in order.
func AllocationWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 24664.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AllocationWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
