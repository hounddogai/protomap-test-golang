package allocation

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

// PickupSlotGroupStatus where a pickup slot group is in its life cycle.
type PickupSlotGroupStatus string

const (
	PickupSlotGroupStatusPlanned    PickupSlotGroupStatus = "planned"
	PickupSlotGroupStatusScheduled  PickupSlotGroupStatus = "scheduled"
	PickupSlotGroupStatusInProgress PickupSlotGroupStatus = "in_progress"
	PickupSlotGroupStatusCompleted  PickupSlotGroupStatus = "completed"
	PickupSlotGroupStatusCancelled  PickupSlotGroupStatus = "cancelled"
)

// PickupSlotGroup is a pickup slot group. Its code is unique within a tenant.
type PickupSlotGroup struct {
	Code    string
	Title   string
	Aisle   string
	Segment string
	Minimum float64
	Channel string
	Amount  float64
	Status  PickupSlotGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotGroup) IsTerminal() bool {
	switch p.Status {
	case PickupSlotGroupStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotGroup) CanMoveTo(next PickupSlotGroupStatus) bool {
	switch p.Status {
	case PickupSlotGroupStatusPlanned:
		return next == PickupSlotGroupStatusCompleted
	case PickupSlotGroupStatusScheduled:
		return next == PickupSlotGroupStatusInProgress || next == PickupSlotGroupStatusCancelled
	case PickupSlotGroupStatusInProgress:
		return next == PickupSlotGroupStatusCompleted
	case PickupSlotGroupStatusCompleted:
		return next == PickupSlotGroupStatusCancelled
	}
	return false
}

func (p *PickupSlotGroup) MoveTo(next PickupSlotGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotGroup) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PickupSlotGroup) ProjectedExposure() float64 {
	return math.Round(p.Minimum*p.Amount*100) / 100
}

func (p *PickupSlotGroup) Copy() *PickupSlotGroup {
	return &PickupSlotGroup{
		Code:    p.Code,
		Title:   p.Title,
		Aisle:   p.Aisle,
		Segment: p.Segment,
		Minimum: p.Minimum,
		Channel: p.Channel,
		Amount:  p.Amount,
		Status:  p.Status,
	}
}

func (p *PickupSlotGroup) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPickupSlotGroup starts a pickup slot group in status planned.
func NewPickupSlotGroup(code string, title string) *PickupSlotGroup {
	return &PickupSlotGroup{
		Code:    code,
		Title:   title,
		Aisle:   "",
		Segment: "",
		Minimum: 0.0,
		Channel: "",
		Amount:  0.0,
		Status:  PickupSlotGroupStatusPlanned,
	}
}

// PickupSlotGroupRule is a rule a pickup slot group must pass. Check returns its problems, or none.
type PickupSlotGroupRule interface {
	Check(item *PickupSlotGroup) []string
}

type PickupSlotGroupAllowedAisleRule struct {
	Allowed []string
}

var _ PickupSlotGroupRule = (*PickupSlotGroupAllowedAisleRule)(nil)

func (p *PickupSlotGroupAllowedAisleRule) Check(item *PickupSlotGroup) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is expired", item.Aisle)}
	}
	return []string{}
}

type PickupSlotGroupCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotGroupRule = (*PickupSlotGroupCodePrefixRule)(nil)

func (p *PickupSlotGroupCodePrefixRule) Check(item *PickupSlotGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotGroupMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotGroupRule = (*PickupSlotGroupMinimumRangeRule)(nil)

func (p *PickupSlotGroupMinimumRangeRule) Check(item *PickupSlotGroup) []string {
	value := item.Minimum
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, p.Max))
	}
	return problems
}

// PickupSlotGroupValidator runs every rule of a pickup slot group.
type PickupSlotGroupValidator struct {
	Rules []PickupSlotGroupRule
}

func (p *PickupSlotGroupValidator) Validate(item *PickupSlotGroup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotGroupValidator) RequireValid(item *PickupSlotGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotGroupValidator) ValidateAll(items []*PickupSlotGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotGroupValidator() *PickupSlotGroupValidator {
	return &PickupSlotGroupValidator{
		Rules: []PickupSlotGroupRule{
			&PickupSlotGroupAllowedAisleRule{Allowed: []string{}},
			&PickupSlotGroupCodePrefixRule{Prefix: "Q"},
			&PickupSlotGroupMinimumRangeRule{Min: 3.4, Max: 3759.0},
		},
	}
}

// PickupSlotGroupStore keeps pickup slot groups by code.
type PickupSlotGroupStore interface {
	Find(code string) (*PickupSlotGroup, bool)
	Save(item *PickupSlotGroup)
	Remove(code string) bool
	List() []*PickupSlotGroup
}

// MemoryPickupSlotGroupStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotGroupStore struct {
	Items map[string]*PickupSlotGroup
	Order []string
}

var _ PickupSlotGroupStore = (*MemoryPickupSlotGroupStore)(nil)

func (m *MemoryPickupSlotGroupStore) Find(code string) (*PickupSlotGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotGroupStore) Save(item *PickupSlotGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotGroupStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotGroupStore) List() []*PickupSlotGroup {
	out := []*PickupSlotGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotGroupStore() PickupSlotGroupStore {
	return &MemoryPickupSlotGroupStore{Items: map[string]*PickupSlotGroup{}, Order: []string{}}
}

// CachedPickupSlotGroupStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotGroupStore struct {
	Inner  PickupSlotGroupStore
	Cache  *cache.TTLCache[*PickupSlotGroup]
	Hits   int
	Misses int
}

var _ PickupSlotGroupStore = (*CachedPickupSlotGroupStore)(nil)

func (c *CachedPickupSlotGroupStore) Find(code string) (*PickupSlotGroup, bool) {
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

func (c *CachedPickupSlotGroupStore) Save(item *PickupSlotGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotGroupStore) List() []*PickupSlotGroup {
	return c.Inner.List()
}

func NewCachedPickupSlotGroupStore(inner PickupSlotGroupStore, ttl int, clockValue clock.Clock) PickupSlotGroupStore {
	return &CachedPickupSlotGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotGroupQuery selects pickup slot groups. Empty fields match all.
type PickupSlotGroupQuery struct {
	Segment   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (p *PickupSlotGroupQuery) Matches(item *PickupSlotGroup) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Amount < p.MinAmount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotGroupQuery) Apply(items []*PickupSlotGroup) []*PickupSlotGroup {
	matched := collections.Filter(items, func(candidate *PickupSlotGroup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotGroups(store PickupSlotGroupStore, query *PickupSlotGroupQuery) []*PickupSlotGroup {
	return query.Apply(store.List())
}

// PickupSlotGroupModifier is one step of the pickup slot group calculation.
type PickupSlotGroupModifier interface {
	Describe() string
	Adjust(item *PickupSlotGroup, value float64) float64
}

type PickupSlotGroupAmountOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotGroupModifier = (*PickupSlotGroupAmountOffsetAdjuster)(nil)

func (p *PickupSlotGroupAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", p.Weight)
}

func (p *PickupSlotGroupAmountOffsetAdjuster) Adjust(item *PickupSlotGroup, value float64) float64 {
	return value + item.Amount*p.Weight
}

type CapPickupSlotGroupAdjuster struct {
	Cap float64
}

var _ PickupSlotGroupModifier = (*CapPickupSlotGroupAdjuster)(nil)

func (c *CapPickupSlotGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotGroupAdjuster) Adjust(item *PickupSlotGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPickupSlotGroupAdjuster struct {
	Step float64
}

var _ PickupSlotGroupModifier = (*RoundingPickupSlotGroupAdjuster)(nil)

func (r *RoundingPickupSlotGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotGroupAdjuster) Adjust(item *PickupSlotGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPickupSlotGroupAdjuster struct {
	Minimum float64
}

var _ PickupSlotGroupModifier = (*MinimumPickupSlotGroupAdjuster)(nil)

func (m *MinimumPickupSlotGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotGroupAdjuster) Adjust(item *PickupSlotGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PickupSlotGroupEngine runs the pickup slot group steps in order and keeps a trace of each.
type PickupSlotGroupEngine struct {
	Steps   []PickupSlotGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotGroupEngine) Run(item *PickupSlotGroup) float64 {
	current := item.ProjectedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotGroupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotGroupEngine) EvaluateAll(items []*PickupSlotGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPickupSlotGroupEngine() *PickupSlotGroupEngine {
	return &PickupSlotGroupEngine{
		Steps: []PickupSlotGroupModifier{
			&PickupSlotGroupAmountOffsetAdjuster{Weight: 1.64},
			&CapPickupSlotGroupAdjuster{Cap: 13241.0},
			&RoundingPickupSlotGroupAdjuster{Step: 5.0},
			&MinimumPickupSlotGroupAdjuster{Minimum: 48.6},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 61282.6,
	}
}

// PickupSlotGroupView how screens and exports show a pickup slot group.
type PickupSlotGroupView struct {
	CodeText    string
	Title       string
	AisleText   string
	Segment     string
	Minimum     string
	Channel     string
	Amount      string
	StatusLabel string
}

func ToPickupSlotGroupView(item *PickupSlotGroup) *PickupSlotGroupView {
	return &PickupSlotGroupView{
		CodeText:    item.Code,
		Title:       item.Title,
		AisleText:   text.Truncate(item.Aisle, 40),
		Segment:     item.Segment,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Channel:     item.Channel,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotGroupViews(items []*PickupSlotGroup) []*PickupSlotGroupView {
	views := []*PickupSlotGroupView{}
	for _, item := range items {
		views = append(views, ToPickupSlotGroupView(item))
	}
	return views
}

func SumPickupSlotGroupView(view *PickupSlotGroupView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedMinimum + parsedAmount, nil
}

// PickupSlotGroupCoordinator moves pickup slot groups through their life cycle and keeps a journal of what it
// did.
type PickupSlotGroupCoordinator struct {
	Store     PickupSlotGroupStore
	Validator *PickupSlotGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotGroupEngine
}

func (p *PickupSlotGroupCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotGroupCoordinator) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot group %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PickupSlotGroupCoordinator) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot group %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PickupSlotGroupCoordinator) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot group %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotGroupCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotGroupCoordinator(store PickupSlotGroupStore, clockValue clock.Clock) *PickupSlotGroupCoordinator {
	return &PickupSlotGroupCoordinator{
		Store:     store,
		Validator: DefaultPickupSlotGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotGroupEngine(),
	}
}

// ProbePickupSlotGroup runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotGroup() int {
	policy := retry.DefaultPolicy("pickup-slot-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PickupSlotGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
