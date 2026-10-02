package rule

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

// ShiftMilestoneStatus where a shift milestone is in its life cycle.
type ShiftMilestoneStatus string

const (
	ShiftMilestoneStatusNew     ShiftMilestoneStatus = "new"
	ShiftMilestoneStatusQueued  ShiftMilestoneStatus = "queued"
	ShiftMilestoneStatusRunning ShiftMilestoneStatus = "running"
	ShiftMilestoneStatusDone    ShiftMilestoneStatus = "done"
	ShiftMilestoneStatusFailed  ShiftMilestoneStatus = "failed"
)

// ShiftMilestone is the record of a shift milestone and its current status.
type ShiftMilestone struct {
	Code     string
	Title    string
	Phone    string
	Priority int
	Channel  string
	Ceiling  float64
	Status   ShiftMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftMilestone) IsTerminal() bool {
	switch s.Status {
	case ShiftMilestoneStatusFailed:
		return true
	}
	return false
}

func (s *ShiftMilestone) CanMoveTo(next ShiftMilestoneStatus) bool {
	switch s.Status {
	case ShiftMilestoneStatusNew:
		return next == ShiftMilestoneStatusQueued || next == ShiftMilestoneStatusFailed
	case ShiftMilestoneStatusQueued:
		return next == ShiftMilestoneStatusDone || next == ShiftMilestoneStatusFailed
	case ShiftMilestoneStatusRunning:
		switch next {
		case ShiftMilestoneStatusDone, ShiftMilestoneStatusFailed:
			return true
		}
		return false
	case ShiftMilestoneStatusDone:
		return next == ShiftMilestoneStatusFailed
	}
	return false
}

func (s *ShiftMilestone) MoveTo(next ShiftMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftMilestone) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ShiftMilestone) ProjectedTotal() float64 {
	return math.Round((float64(s.Priority)+s.Ceiling)*100) / 100
}

func (s *ShiftMilestone) Copy() *ShiftMilestone {
	return &ShiftMilestone{
		Code:     s.Code,
		Title:    s.Title,
		Phone:    s.Phone,
		Priority: s.Priority,
		Channel:  s.Channel,
		Ceiling:  s.Ceiling,
		Status:   s.Status,
	}
}

func (s *ShiftMilestone) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewShiftMilestone starts a shift milestone in status new.
func NewShiftMilestone(code string, title string) *ShiftMilestone {
	return &ShiftMilestone{
		Code:     code,
		Title:    title,
		Phone:    "",
		Priority: 0,
		Channel:  "",
		Ceiling:  0.0,
		Status:   ShiftMilestoneStatusNew,
	}
}

// ShiftMilestoneRule is a rule a shift milestone must pass. Check returns its problems, or none.
type ShiftMilestoneRule interface {
	Check(item *ShiftMilestone) []string
}

type ShiftMilestonePriorityRangeRule struct {
	Min int
	Max int
}

var _ ShiftMilestoneRule = (*ShiftMilestonePriorityRangeRule)(nil)

func (s *ShiftMilestonePriorityRangeRule) Check(item *ShiftMilestone) []string {
	value := item.Priority
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftMilestoneRequiredCodeRule struct {
	Message string
}

var _ ShiftMilestoneRule = (*ShiftMilestoneRequiredCodeRule)(nil)

func (s *ShiftMilestoneRequiredCodeRule) Check(item *ShiftMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ ShiftMilestoneRule = (*ShiftMilestoneCodeLengthRule)(nil)

func (s *ShiftMilestoneCodeLengthRule) Check(item *ShiftMilestone) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ ShiftMilestoneRule = (*ShiftMilestoneTitleLengthRule)(nil)

func (s *ShiftMilestoneTitleLengthRule) Check(item *ShiftMilestone) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftMilestoneRequiredTitleRule struct {
	Message string
}

var _ ShiftMilestoneRule = (*ShiftMilestoneRequiredTitleRule)(nil)

func (s *ShiftMilestoneRequiredTitleRule) Check(item *ShiftMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftMilestoneValidator runs every rule of a shift milestone.
type ShiftMilestoneValidator struct {
	Rules []ShiftMilestoneRule
}

func (s *ShiftMilestoneValidator) Validate(item *ShiftMilestone) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftMilestoneValidator) RequireValid(item *ShiftMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftMilestoneValidator) ValidateAll(items []*ShiftMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftMilestoneValidator() *ShiftMilestoneValidator {
	return &ShiftMilestoneValidator{
		Rules: []ShiftMilestoneRule{
			&ShiftMilestonePriorityRangeRule{Min: 80, Max: 86400},
			&ShiftMilestoneRequiredCodeRule{Message: "shift milestone needs a value"},
			&ShiftMilestoneCodeLengthRule{MaxLength: 64},
			&ShiftMilestoneTitleLengthRule{MaxLength: 80},
			&ShiftMilestoneRequiredTitleRule{Message: "shift milestone needs this field"},
		},
	}
}

// ShiftMilestoneStore keeps shift milestones by code.
type ShiftMilestoneStore interface {
	Find(code string) (*ShiftMilestone, bool)
	Save(item *ShiftMilestone)
	Remove(code string) bool
	List() []*ShiftMilestone
}

// MemoryShiftMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryShiftMilestoneStore struct {
	Items map[string]*ShiftMilestone
	Order []string
}

var _ ShiftMilestoneStore = (*MemoryShiftMilestoneStore)(nil)

func (m *MemoryShiftMilestoneStore) Find(code string) (*ShiftMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftMilestoneStore) Save(item *ShiftMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftMilestoneStore) Remove(code string) bool {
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

func (m *MemoryShiftMilestoneStore) List() []*ShiftMilestone {
	out := []*ShiftMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftMilestoneStore() ShiftMilestoneStore {
	return &MemoryShiftMilestoneStore{Items: map[string]*ShiftMilestone{}, Order: []string{}}
}

// CachedShiftMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedShiftMilestoneStore struct {
	Inner  ShiftMilestoneStore
	Cache  *cache.TTLCache[*ShiftMilestone]
	Hits   int
	Misses int
}

var _ ShiftMilestoneStore = (*CachedShiftMilestoneStore)(nil)

func (c *CachedShiftMilestoneStore) Find(code string) (*ShiftMilestone, bool) {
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

func (c *CachedShiftMilestoneStore) Save(item *ShiftMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftMilestoneStore) List() []*ShiftMilestone {
	return c.Inner.List()
}

func NewCachedShiftMilestoneStore(inner ShiftMilestoneStore, ttl int, clockValue clock.Clock) ShiftMilestoneStore {
	return &CachedShiftMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftMilestoneQuery selects shift milestones. Empty fields match all.
type ShiftMilestoneQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *ShiftMilestoneQuery) Matches(item *ShiftMilestone) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftMilestoneQuery) Apply(items []*ShiftMilestone) []*ShiftMilestone {
	matched := collections.Filter(items, func(candidate *ShiftMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftMilestones(store ShiftMilestoneStore, query *ShiftMilestoneQuery) []*ShiftMilestone {
	return query.Apply(store.List())
}

// ShiftMilestoneAdjuster is one step of the shift milestone calculation.
type ShiftMilestoneAdjuster interface {
	Describe() string
	Adjust(item *ShiftMilestone, value float64) float64
}

type TieredShiftMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftMilestoneAdjuster = (*TieredShiftMilestoneAdjuster)(nil)

func (tsma *TieredShiftMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredShiftMilestoneAdjuster) Adjust(item *ShiftMilestone, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

type RoundingShiftMilestoneAdjuster struct {
	Step float64
}

var _ ShiftMilestoneAdjuster = (*RoundingShiftMilestoneAdjuster)(nil)

func (r *RoundingShiftMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftMilestoneAdjuster) Adjust(item *ShiftMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChannelShiftMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ ShiftMilestoneAdjuster = (*ChannelShiftMilestoneAdjuster)(nil)

func (c *ChannelShiftMilestoneAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelShiftMilestoneAdjuster) Adjust(item *ShiftMilestone, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentShiftMilestoneAdjuster struct {
	Percent float64
}

var _ ShiftMilestoneAdjuster = (*PercentShiftMilestoneAdjuster)(nil)

func (p *PercentShiftMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftMilestoneAdjuster) Adjust(item *ShiftMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShiftMilestoneAdjuster struct {
	Minimum float64
}

var _ ShiftMilestoneAdjuster = (*MinimumShiftMilestoneAdjuster)(nil)

func (m *MinimumShiftMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftMilestoneAdjuster) Adjust(item *ShiftMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftMilestoneEngine runs the shift milestone steps in order and keeps a trace of each.
type ShiftMilestoneEngine struct {
	Steps   []ShiftMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftMilestoneEngine) Compute(item *ShiftMilestone) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShiftMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftMilestoneEngine) EvaluateAll(items []*ShiftMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShiftMilestoneEngine() *ShiftMilestoneEngine {
	return &ShiftMilestoneEngine{
		Steps: []ShiftMilestoneAdjuster{
			&TieredShiftMilestoneAdjuster{Bounds: []float64{3883.0, 7901.0}, Rates: []float64{1.01, 1.03}},
			&RoundingShiftMilestoneAdjuster{Step: 1.0},
			&ChannelShiftMilestoneAdjuster{Factors: map[string]float64{"north": 0.73, "retail": 1.07}},
			&PercentShiftMilestoneAdjuster{Percent: -13.7},
			&MinimumShiftMilestoneAdjuster{Minimum: 19.1},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 98738.3,
	}
}

// ShiftMilestoneView how screens and exports show a shift milestone.
type ShiftMilestoneView struct {
	Code        string
	Title       string
	Phone       string
	Priority    string
	ChannelText string
	Ceiling     string
	StatusLabel string
}

func ToShiftMilestoneView(item *ShiftMilestone) *ShiftMilestoneView {
	return &ShiftMilestoneView{
		Code:        item.Code,
		Title:       item.Title,
		Phone:       item.Phone,
		Priority:    strconv.Itoa(item.Priority),
		ChannelText: text.Truncate(item.Channel, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftMilestoneViews(items []*ShiftMilestone) []*ShiftMilestoneView {
	views := []*ShiftMilestoneView{}
	for _, item := range items {
		views = append(views, ToShiftMilestoneView(item))
	}
	return views
}

func SumShiftMilestoneView(view *ShiftMilestoneView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedPriority) + parsedCeiling, nil
}

// ClassifyShiftMilestone names the band a shift milestone score falls in.
func ClassifyShiftMilestone(score float64) string {
	if score < 9.6 {
		return "critical"
	}
	if score < 46.3 {
		return "elevated"
	}
	return "low"
}

// ShiftMilestoneBudgetFit counts how many amounts fit in a budget of 69458.0, in order.
func ShiftMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69458.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
