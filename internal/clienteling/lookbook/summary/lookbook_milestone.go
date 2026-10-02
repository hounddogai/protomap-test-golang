package summary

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

// LookbookMilestoneStatus where a lookbook milestone is in its life cycle.
type LookbookMilestoneStatus string

const (
	LookbookMilestoneStatusNew     LookbookMilestoneStatus = "new"
	LookbookMilestoneStatusQueued  LookbookMilestoneStatus = "queued"
	LookbookMilestoneStatusRunning LookbookMilestoneStatus = "running"
	LookbookMilestoneStatusDone    LookbookMilestoneStatus = "done"
	LookbookMilestoneStatusFailed  LookbookMilestoneStatus = "failed"
)

// LookbookMilestone is the record of a lookbook milestone and its current status.
type LookbookMilestone struct {
	Code        string
	Label       string
	Currency    string
	ListPrice   float64
	Description string
	Timezone    string
	Margin      float64
	Ceiling     float64
	Status      LookbookMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookMilestone) IsTerminal() bool {
	switch l.Status {
	case LookbookMilestoneStatusFailed:
		return true
	}
	return false
}

func (l *LookbookMilestone) CanMoveTo(next LookbookMilestoneStatus) bool {
	switch l.Status {
	case LookbookMilestoneStatusNew:
		switch next {
		case LookbookMilestoneStatusFailed:
			return true
		}
		return false
	case LookbookMilestoneStatusQueued:
		switch next {
		case LookbookMilestoneStatusRunning:
			return true
		}
		return false
	case LookbookMilestoneStatusRunning:
		switch next {
		case LookbookMilestoneStatusDone, LookbookMilestoneStatusFailed:
			return true
		}
		return false
	case LookbookMilestoneStatusDone:
		return next == LookbookMilestoneStatusFailed
	}
	return false
}

func (l *LookbookMilestone) MoveTo(next LookbookMilestoneStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook milestone %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LookbookMilestone) NetLoad() float64 {
	return math.Round(l.Margin*l.Ceiling*100) / 100
}

func (l *LookbookMilestone) Copy() *LookbookMilestone {
	return &LookbookMilestone{
		Code:        l.Code,
		Label:       l.Label,
		Currency:    l.Currency,
		ListPrice:   l.ListPrice,
		Description: l.Description,
		Timezone:    l.Timezone,
		Margin:      l.Margin,
		Ceiling:     l.Ceiling,
		Status:      l.Status,
	}
}

func (l *LookbookMilestone) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLookbookMilestone starts a lookbook milestone in status new.
func NewLookbookMilestone(code string, label string) *LookbookMilestone {
	return &LookbookMilestone{
		Code:        code,
		Label:       label,
		Currency:    "",
		ListPrice:   0.0,
		Description: "",
		Timezone:    "",
		Margin:      0.0,
		Ceiling:     0.0,
		Status:      LookbookMilestoneStatusNew,
	}
}

// LookbookMilestoneRule is a rule a lookbook milestone must pass. Check returns its problems, or none.
type LookbookMilestoneRule interface {
	Check(item *LookbookMilestone) []string
}

type LookbookMilestoneCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookMilestoneRule = (*LookbookMilestoneCeilingRangeRule)(nil)

func (l *LookbookMilestoneCeilingRangeRule) Check(item *LookbookMilestone) []string {
	value := item.Ceiling
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookMilestoneListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookMilestoneRule = (*LookbookMilestoneListPriceRangeRule)(nil)

func (l *LookbookMilestoneListPriceRangeRule) Check(item *LookbookMilestone) []string {
	value := item.ListPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookMilestoneDescriptionLengthRule struct {
	MaxLength int
}

var _ LookbookMilestoneRule = (*LookbookMilestoneDescriptionLengthRule)(nil)

func (l *LookbookMilestoneDescriptionLengthRule) Check(item *LookbookMilestone) []string {
	size := len(item.Description)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookMilestoneAllowedLabelRule struct {
	Allowed []string
}

var _ LookbookMilestoneRule = (*LookbookMilestoneAllowedLabelRule)(nil)

func (l *LookbookMilestoneAllowedLabelRule) Check(item *LookbookMilestone) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type LookbookMilestoneRequiredLabelRule struct {
	Message string
}

var _ LookbookMilestoneRule = (*LookbookMilestoneRequiredLabelRule)(nil)

func (l *LookbookMilestoneRequiredLabelRule) Check(item *LookbookMilestone) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookMilestoneValidator runs every rule of a lookbook milestone.
type LookbookMilestoneValidator struct {
	Rules []LookbookMilestoneRule
}

func (l *LookbookMilestoneValidator) Validate(item *LookbookMilestone) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookMilestoneValidator) RequireValid(item *LookbookMilestone) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookMilestoneValidator) ValidateAll(items []*LookbookMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookMilestoneValidator() *LookbookMilestoneValidator {
	return &LookbookMilestoneValidator{
		Rules: []LookbookMilestoneRule{
			&LookbookMilestoneCeilingRangeRule{Min: 1.9, Max: 4056.7},
			&LookbookMilestoneListPriceRangeRule{Min: 5.3, Max: 886.4},
			&LookbookMilestoneDescriptionLengthRule{MaxLength: 16},
			&LookbookMilestoneAllowedLabelRule{Allowed: []string{"tiered", "fallback", "lenient"}},
			&LookbookMilestoneRequiredLabelRule{Message: "lookbook milestone needs this field"},
		},
	}
}

// LookbookMilestoneStore keeps lookbook milestones by code.
type LookbookMilestoneStore interface {
	Find(code string) (*LookbookMilestone, bool)
	Save(item *LookbookMilestone)
	Remove(code string) bool
	List() []*LookbookMilestone
}

// MemoryLookbookMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryLookbookMilestoneStore struct {
	Items map[string]*LookbookMilestone
	Order []string
}

var _ LookbookMilestoneStore = (*MemoryLookbookMilestoneStore)(nil)

func (m *MemoryLookbookMilestoneStore) Find(code string) (*LookbookMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookMilestoneStore) Save(item *LookbookMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookMilestoneStore) Remove(code string) bool {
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

func (m *MemoryLookbookMilestoneStore) List() []*LookbookMilestone {
	out := []*LookbookMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookMilestoneStore() LookbookMilestoneStore {
	return &MemoryLookbookMilestoneStore{Items: map[string]*LookbookMilestone{}, Order: []string{}}
}

// CachedLookbookMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedLookbookMilestoneStore struct {
	Inner  LookbookMilestoneStore
	Cache  *cache.TTLCache[*LookbookMilestone]
	Hits   int
	Misses int
}

var _ LookbookMilestoneStore = (*CachedLookbookMilestoneStore)(nil)

func (c *CachedLookbookMilestoneStore) Find(code string) (*LookbookMilestone, bool) {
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

func (c *CachedLookbookMilestoneStore) Save(item *LookbookMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookMilestoneStore) List() []*LookbookMilestone {
	return c.Inner.List()
}

func NewCachedLookbookMilestoneStore(inner LookbookMilestoneStore, ttl int, clockValue clock.Clock) LookbookMilestoneStore {
	return &CachedLookbookMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookMilestoneQuery selects lookbook milestones. Empty fields match all.
type LookbookMilestoneQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LookbookMilestoneQuery) Matches(item *LookbookMilestone) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookMilestoneQuery) Apply(items []*LookbookMilestone) []*LookbookMilestone {
	matched := collections.Filter(items, func(candidate *LookbookMilestone) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookMilestones(store LookbookMilestoneStore, query *LookbookMilestoneQuery) []*LookbookMilestone {
	return query.Apply(store.List())
}

// LookbookMilestoneModifier is one step of the lookbook milestone calculation.
type LookbookMilestoneModifier interface {
	Describe() string
	Adjust(item *LookbookMilestone, value float64) float64
}

type RoundingLookbookMilestoneAdjuster struct {
	Step float64
}

var _ LookbookMilestoneModifier = (*RoundingLookbookMilestoneAdjuster)(nil)

func (r *RoundingLookbookMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookMilestoneAdjuster) Adjust(item *LookbookMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapLookbookMilestoneAdjuster struct {
	Cap float64
}

var _ LookbookMilestoneModifier = (*CapLookbookMilestoneAdjuster)(nil)

func (c *CapLookbookMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookMilestoneAdjuster) Adjust(item *LookbookMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type TieredLookbookMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookMilestoneModifier = (*TieredLookbookMilestoneAdjuster)(nil)

func (tlma *TieredLookbookMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlma.Bounds))
}

func (tlma *TieredLookbookMilestoneAdjuster) Adjust(item *LookbookMilestone, value float64) float64 {
	for index := range len(tlma.Bounds) {
		if value <= tlma.Bounds[index] && index < len(tlma.Rates) {
			return value * tlma.Rates[index]
		}
	}
	return value
}

type PercentLookbookMilestoneAdjuster struct {
	Percent float64
}

var _ LookbookMilestoneModifier = (*PercentLookbookMilestoneAdjuster)(nil)

func (p *PercentLookbookMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookMilestoneAdjuster) Adjust(item *LookbookMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LookbookMilestoneEngine runs the lookbook milestone steps in order and keeps a trace of each.
type LookbookMilestoneEngine struct {
	Steps   []LookbookMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookMilestoneEngine) Run(item *LookbookMilestone) float64 {
	current := item.NetLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookMilestoneEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookMilestoneEngine) EvaluateAll(items []*LookbookMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLookbookMilestoneEngine() *LookbookMilestoneEngine {
	return &LookbookMilestoneEngine{
		Steps: []LookbookMilestoneModifier{
			&RoundingLookbookMilestoneAdjuster{Step: 1.0},
			&CapLookbookMilestoneAdjuster{Cap: 45530.0},
			&TieredLookbookMilestoneAdjuster{Bounds: []float64{4112.0, 6182.0}, Rates: []float64{0.92, 1.06}},
			&PercentLookbookMilestoneAdjuster{Percent: -6.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 50401.0,
	}
}

// LookbookMilestoneView how screens and exports show a lookbook milestone.
type LookbookMilestoneView struct {
	Code          string
	LabelText     string
	Currency      string
	ListPriceText string
	Description   string
	Timezone      string
	Margin        string
	Ceiling       string
	StatusLabel   string
}

func ToLookbookMilestoneView(item *LookbookMilestone) *LookbookMilestoneView {
	return &LookbookMilestoneView{
		Code:          text.Truncate(item.Code, 64),
		LabelText:     text.Truncate(item.Label, 120),
		Currency:      text.Truncate(item.Currency, 120),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Description:   text.Truncate(item.Description, 40),
		Timezone:      item.Timezone,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookMilestoneViews(items []*LookbookMilestone) []*LookbookMilestoneView {
	views := []*LookbookMilestoneView{}
	for _, item := range items {
		views = append(views, ToLookbookMilestoneView(item))
	}
	return views
}

func SumLookbookMilestoneView(view *LookbookMilestoneView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedListPrice + parsedMargin + parsedCeiling, nil
}

func LookbookMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// LookbookMilestoneBudgetFit counts how many amounts fit in a budget of 49154.0, in order.
func LookbookMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49154.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
