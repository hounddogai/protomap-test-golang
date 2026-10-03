package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionMilestoneStatus where a commission milestone is in its life cycle.
type CommissionMilestoneStatus string

const (
	CommissionMilestoneStatusOpen     CommissionMilestoneStatus = "open"
	CommissionMilestoneStatusInReview CommissionMilestoneStatus = "in_review"
	CommissionMilestoneStatusResolved CommissionMilestoneStatus = "resolved"
	CommissionMilestoneStatusReopened CommissionMilestoneStatus = "reopened"
	CommissionMilestoneStatusArchived CommissionMilestoneStatus = "archived"
)

// CommissionMilestone is the record of a commission milestone and its current status.
type CommissionMilestone struct {
	Code         string
	Title        string
	Name         string
	Phone        string
	ContactEmail string
	Weight       float64
	Visible      bool
	Discount     float64
	Status       CommissionMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionMilestone) IsTerminal() bool {
	switch c.Status {
	case CommissionMilestoneStatusArchived:
		return true
	}
	return false
}

func (c *CommissionMilestone) CanMoveTo(next CommissionMilestoneStatus) bool {
	switch c.Status {
	case CommissionMilestoneStatusOpen:
		switch next {
		case CommissionMilestoneStatusInReview, CommissionMilestoneStatusArchived:
			return true
		}
		return false
	case CommissionMilestoneStatusInReview:
		switch next {
		case CommissionMilestoneStatusResolved, CommissionMilestoneStatusArchived:
			return true
		}
		return false
	case CommissionMilestoneStatusResolved:
		return next == CommissionMilestoneStatusReopened || next == CommissionMilestoneStatusArchived
	case CommissionMilestoneStatusReopened:
		return next == CommissionMilestoneStatusArchived
	}
	return false
}

func (c *CommissionMilestone) MoveTo(next CommissionMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionMilestone) Label() string {
	return fmt.Sprintf("%v %v", "commission milestone", c.Code)
}

func (c *CommissionMilestone) EffectiveLoad() float64 {
	return math.Round(c.Discount*c.Weight*100) / 100
}

func (c *CommissionMilestone) Copy() *CommissionMilestone {
	return &CommissionMilestone{
		Code:         c.Code,
		Title:        c.Title,
		Name:         c.Name,
		Phone:        c.Phone,
		ContactEmail: c.ContactEmail,
		Weight:       c.Weight,
		Visible:      c.Visible,
		Discount:     c.Discount,
		Status:       c.Status,
	}
}

func (c *CommissionMilestone) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCommissionMilestone starts a commission milestone in status open.
func NewCommissionMilestone(code string, title string) *CommissionMilestone {
	return &CommissionMilestone{
		Code:         code,
		Title:        title,
		Name:         "",
		Phone:        "",
		ContactEmail: "",
		Weight:       0.0,
		Visible:      false,
		Discount:     0.0,
		Status:       CommissionMilestoneStatusOpen,
	}
}

// CommissionMilestoneRule is a rule a commission milestone must pass. Check returns its problems, or none.
type CommissionMilestoneRule interface {
	Check(item *CommissionMilestone) []string
}

type CommissionMilestoneDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionMilestoneRule = (*CommissionMilestoneDiscountRangeRule)(nil)

func (c *CommissionMilestoneDiscountRangeRule) Check(item *CommissionMilestone) []string {
	value := item.Discount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionMilestoneWeightRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionMilestoneRule = (*CommissionMilestoneWeightRangeRule)(nil)

func (c *CommissionMilestoneWeightRangeRule) Check(item *CommissionMilestone) []string {
	value := item.Weight
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionMilestoneRequiredTitleRule struct {
	Message string
}

var _ CommissionMilestoneRule = (*CommissionMilestoneRequiredTitleRule)(nil)

func (c *CommissionMilestoneRequiredTitleRule) Check(item *CommissionMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionMilestoneValidator runs every rule of a commission milestone.
type CommissionMilestoneValidator struct {
	Rules []CommissionMilestoneRule
}

func (c *CommissionMilestoneValidator) Validate(item *CommissionMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionMilestoneValidator) RequireValid(item *CommissionMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionMilestoneValidator) ValidateAll(items []*CommissionMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionMilestoneValidator() *CommissionMilestoneValidator {
	return &CommissionMilestoneValidator{
		Rules: []CommissionMilestoneRule{
			&CommissionMilestoneDiscountRangeRule{Min: 0.4, Max: 2274.1},
			&CommissionMilestoneWeightRangeRule{Min: 1.3, Max: 3476.1},
			&CommissionMilestoneRequiredTitleRule{Message: "commission milestone needs a value"},
		},
	}
}

// CommissionMilestoneStore keeps commission milestones by code.
type CommissionMilestoneStore interface {
	Find(code string) (*CommissionMilestone, bool)
	Save(item *CommissionMilestone)
	Remove(code string) bool
	List() []*CommissionMilestone
}

// MemoryCommissionMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCommissionMilestoneStore struct {
	Items map[string]*CommissionMilestone
	Order []string
}

var _ CommissionMilestoneStore = (*MemoryCommissionMilestoneStore)(nil)

func (m *MemoryCommissionMilestoneStore) Find(code string) (*CommissionMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionMilestoneStore) Save(item *CommissionMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCommissionMilestoneStore) List() []*CommissionMilestone {
	out := []*CommissionMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionMilestoneStore() CommissionMilestoneStore {
	return &MemoryCommissionMilestoneStore{Items: map[string]*CommissionMilestone{}, Order: []string{}}
}

// CachedCommissionMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCommissionMilestoneStore struct {
	Inner  CommissionMilestoneStore
	Cache  *cache.TTLCache[*CommissionMilestone]
	Hits   int
	Misses int
}

var _ CommissionMilestoneStore = (*CachedCommissionMilestoneStore)(nil)

func (c *CachedCommissionMilestoneStore) Find(code string) (*CommissionMilestone, bool) {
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

func (c *CachedCommissionMilestoneStore) Save(item *CommissionMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionMilestoneStore) List() []*CommissionMilestone {
	return c.Inner.List()
}

func NewCachedCommissionMilestoneStore(inner CommissionMilestoneStore, ttl int, clockValue clock.Clock) CommissionMilestoneStore {
	return &CachedCommissionMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionMilestoneQuery selects commission milestones. Empty fields match all.
type CommissionMilestoneQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CommissionMilestoneQuery) Matches(item *CommissionMilestone) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionMilestoneQuery) Apply(items []*CommissionMilestone) []*CommissionMilestone {
	matched := collections.Filter(items, func(candidate *CommissionMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionMilestones(store CommissionMilestoneStore, query *CommissionMilestoneQuery) []*CommissionMilestone {
	return query.Apply(store.List())
}

// CommissionMilestoneModifier is one step of the commission milestone calculation.
type CommissionMilestoneModifier interface {
	Describe() string
	Adjust(item *CommissionMilestone, value float64) float64
}

type MinimumCommissionMilestoneAdjuster struct {
	Minimum float64
}

var _ CommissionMilestoneModifier = (*MinimumCommissionMilestoneAdjuster)(nil)

func (m *MinimumCommissionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionMilestoneAdjuster) Adjust(item *CommissionMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CommissionMilestoneDiscountOffsetAdjuster struct {
	Weight float64
}

var _ CommissionMilestoneModifier = (*CommissionMilestoneDiscountOffsetAdjuster)(nil)

func (c *CommissionMilestoneDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *CommissionMilestoneDiscountOffsetAdjuster) Adjust(item *CommissionMilestone, value float64) float64 {
	return value + item.Discount*c.Weight
}

type RoundingCommissionMilestoneAdjuster struct {
	Step float64
}

var _ CommissionMilestoneModifier = (*RoundingCommissionMilestoneAdjuster)(nil)

func (r *RoundingCommissionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionMilestoneAdjuster) Adjust(item *CommissionMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleCommissionMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ CommissionMilestoneModifier = (*TitleCommissionMilestoneAdjuster)(nil)

func (tcma *TitleCommissionMilestoneAdjuster) Describe() string {
	return "by title"
}

func (tcma *TitleCommissionMilestoneAdjuster) Adjust(item *CommissionMilestone, value float64) float64 {
	factor, ok := tcma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCommissionMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionMilestoneModifier = (*TieredCommissionMilestoneAdjuster)(nil)

func (tcma *TieredCommissionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredCommissionMilestoneAdjuster) Adjust(item *CommissionMilestone, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

// CommissionMilestoneEngine runs the commission milestone steps in order and keeps a trace of each.
type CommissionMilestoneEngine struct {
	Steps   []CommissionMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionMilestoneEngine) Compute(item *CommissionMilestone) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionMilestoneEngine) EvaluateAll(items []*CommissionMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCommissionMilestoneEngine() *CommissionMilestoneEngine {
	return &CommissionMilestoneEngine{
		Steps: []CommissionMilestoneModifier{
			&MinimumCommissionMilestoneAdjuster{Minimum: 38.9},
			&CommissionMilestoneDiscountOffsetAdjuster{Weight: 1.49},
			&RoundingCommissionMilestoneAdjuster{Step: 0.1},
			&TitleCommissionMilestoneAdjuster{
				Factors: map[string]float64{"central": 1.17, "west": 1.17, "south": 0.86},
			},
			&TieredCommissionMilestoneAdjuster{Bounds: []float64{4189.0, 8024.0}, Rates: []float64{0.87, 0.97}},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 47645.2,
	}
}

// CommissionMilestoneView how screens and exports show a commission milestone.
type CommissionMilestoneView struct {
	Code             string
	Title            string
	Name             string
	Phone            string
	ContactEmailText string
	Weight           string
	VisibleText      string
	DiscountText     string
	StatusLabel      string
}

func ToCommissionMilestoneView(item *CommissionMilestone) *CommissionMilestoneView {
	return &CommissionMilestoneView{
		Code:             text.Truncate(item.Code, 40),
		Title:            text.Truncate(item.Title, 80),
		Name:             text.Truncate(item.Name, 80),
		Phone:            text.Truncate(item.Phone, 40),
		ContactEmailText: item.ContactEmail,
		Weight:           strconv.FormatFloat(item.Weight, 'f', 2, 64),
		VisibleText:      fmt.Sprintf("%v", item.Visible),
		DiscountText:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionMilestoneViews(items []*CommissionMilestone) []*CommissionMilestoneView {
	views := []*CommissionMilestoneView{}
	for _, item := range items {
		views = append(views, ToCommissionMilestoneView(item))
	}
	return views
}

func SumCommissionMilestoneView(view *CommissionMilestoneView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedWeight + parsedDiscount, nil
}

func CommissionMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyCommissionMilestone names the band a commission milestone score falls in.
func ClassifyCommissionMilestone(score float64) string {
	if score < 12.8 {
		return "low"
	}
	if score < 27.0 {
		return "watch"
	}
	return "elevated"
}

// NormalizeCommissionMilestoneCode puts a commission milestone code in its canonical CM- form.
func NormalizeCommissionMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CommissionMilestoneBudgetFit counts how many amounts fit in a budget of 16792.0, in order.
func CommissionMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16792.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
