package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierGroupStatus where a seller tier group is in its life cycle.
type SellerTierGroupStatus string

const (
	SellerTierGroupStatusProposed  SellerTierGroupStatus = "proposed"
	SellerTierGroupStatusApproved  SellerTierGroupStatus = "approved"
	SellerTierGroupStatusRejected  SellerTierGroupStatus = "rejected"
	SellerTierGroupStatusWithdrawn SellerTierGroupStatus = "withdrawn"
)

// SellerTierGroup is the record of a seller tier group and its current status.
type SellerTierGroup struct {
	Code       string
	Name       string
	Quantity   int
	Category   string
	FloorValue float64
	Margin     float64
	Timezone   string
	Active     bool
	Status     SellerTierGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierGroup) IsTerminal() bool {
	switch s.Status {
	case SellerTierGroupStatusWithdrawn:
		return true
	}
	return false
}

func (s *SellerTierGroup) CanMoveTo(next SellerTierGroupStatus) bool {
	switch s.Status {
	case SellerTierGroupStatusProposed:
		return next == SellerTierGroupStatusApproved
	case SellerTierGroupStatusApproved:
		switch next {
		case SellerTierGroupStatusRejected:
			return true
		}
		return false
	case SellerTierGroupStatusRejected:
		switch next {
		case SellerTierGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierGroup) MoveTo(next SellerTierGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierGroup) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *SellerTierGroup) NetLoad() float64 {
	return math.Round(float64(s.Quantity)*s.FloorValue*100) / 100
}

func (s *SellerTierGroup) Copy() *SellerTierGroup {
	return &SellerTierGroup{
		Code:       s.Code,
		Name:       s.Name,
		Quantity:   s.Quantity,
		Category:   s.Category,
		FloorValue: s.FloorValue,
		Margin:     s.Margin,
		Timezone:   s.Timezone,
		Active:     s.Active,
		Status:     s.Status,
	}
}

func (s *SellerTierGroup) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewSellerTierGroup starts a seller tier group in status proposed.
func NewSellerTierGroup(code string, name string) *SellerTierGroup {
	return &SellerTierGroup{
		Code:       code,
		Name:       name,
		Quantity:   0,
		Category:   "",
		FloorValue: 0.0,
		Margin:     0.0,
		Timezone:   "",
		Active:     false,
		Status:     SellerTierGroupStatusProposed,
	}
}

// SellerTierGroupRule is a rule a seller tier group must pass. Check returns its problems, or none.
type SellerTierGroupRule interface {
	Check(item *SellerTierGroup) []string
}

type SellerTierGroupRequiredCodeRule struct {
	Message string
}

var _ SellerTierGroupRule = (*SellerTierGroupRequiredCodeRule)(nil)

func (s *SellerTierGroupRequiredCodeRule) Check(item *SellerTierGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierGroupCategoryLengthRule struct {
	MaxLength int
}

var _ SellerTierGroupRule = (*SellerTierGroupCategoryLengthRule)(nil)

func (s *SellerTierGroupCategoryLengthRule) Check(item *SellerTierGroup) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierGroupMarginRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierGroupRule = (*SellerTierGroupMarginRangeRule)(nil)

func (s *SellerTierGroupMarginRangeRule) Check(item *SellerTierGroup) []string {
	value := item.Margin
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierGroupNameLengthRule struct {
	MaxLength int
}

var _ SellerTierGroupRule = (*SellerTierGroupNameLengthRule)(nil)

func (s *SellerTierGroupNameLengthRule) Check(item *SellerTierGroup) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierGroupValidator runs every rule of a seller tier group.
type SellerTierGroupValidator struct {
	Rules []SellerTierGroupRule
}

func (s *SellerTierGroupValidator) Validate(item *SellerTierGroup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierGroupValidator) RequireValid(item *SellerTierGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierGroupValidator) ValidateAll(items []*SellerTierGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierGroupValidator() *SellerTierGroupValidator {
	return &SellerTierGroupValidator{
		Rules: []SellerTierGroupRule{
			&SellerTierGroupRequiredCodeRule{Message: "seller tier group needs a value"},
			&SellerTierGroupCategoryLengthRule{MaxLength: 80},
			&SellerTierGroupMarginRangeRule{Min: 0.0, Max: 4999.4},
			&SellerTierGroupNameLengthRule{MaxLength: 120},
		},
	}
}

// SellerTierGroupStore keeps seller tier groups by code.
type SellerTierGroupStore interface {
	Find(code string) (*SellerTierGroup, bool)
	Save(item *SellerTierGroup)
	Remove(code string) bool
	List() []*SellerTierGroup
}

// MemorySellerTierGroupStore keeps records in memory, in the order they were first saved.
type MemorySellerTierGroupStore struct {
	Items map[string]*SellerTierGroup
	Order []string
}

var _ SellerTierGroupStore = (*MemorySellerTierGroupStore)(nil)

func (m *MemorySellerTierGroupStore) Find(code string) (*SellerTierGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierGroupStore) Save(item *SellerTierGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierGroupStore) Remove(code string) bool {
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

func (m *MemorySellerTierGroupStore) List() []*SellerTierGroup {
	out := []*SellerTierGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierGroupStore() SellerTierGroupStore {
	return &MemorySellerTierGroupStore{Items: map[string]*SellerTierGroup{}, Order: []string{}}
}

// CachedSellerTierGroupStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierGroupStore struct {
	Inner  SellerTierGroupStore
	Cache  *cache.TTLCache[*SellerTierGroup]
	Hits   int
	Misses int
}

var _ SellerTierGroupStore = (*CachedSellerTierGroupStore)(nil)

func (c *CachedSellerTierGroupStore) Find(code string) (*SellerTierGroup, bool) {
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

func (c *CachedSellerTierGroupStore) Save(item *SellerTierGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierGroupStore) List() []*SellerTierGroup {
	return c.Inner.List()
}

func NewCachedSellerTierGroupStore(inner SellerTierGroupStore, ttl int, clockValue clock.Clock) SellerTierGroupStore {
	return &CachedSellerTierGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierGroupQuery selects seller tier groups. Empty fields match all.
type SellerTierGroupQuery struct {
	Category      string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (s *SellerTierGroupQuery) Matches(item *SellerTierGroup) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.FloorValue < s.MinFloorValue {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierGroupQuery) Apply(items []*SellerTierGroup) []*SellerTierGroup {
	matched := collections.Filter(items, func(candidate *SellerTierGroup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierGroups(store SellerTierGroupStore, query *SellerTierGroupQuery) []*SellerTierGroup {
	return query.Apply(store.List())
}

// SellerTierGroupAdjuster is one step of the seller tier group calculation.
type SellerTierGroupAdjuster interface {
	Describe() string
	Adjust(item *SellerTierGroup, value float64) float64
}

type PercentSellerTierGroupAdjuster struct {
	Percent float64
}

var _ SellerTierGroupAdjuster = (*PercentSellerTierGroupAdjuster)(nil)

func (p *PercentSellerTierGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSellerTierGroupAdjuster struct {
	Cap float64
}

var _ SellerTierGroupAdjuster = (*CapSellerTierGroupAdjuster)(nil)

func (c *CapSellerTierGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSellerTierGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierGroupAdjuster = (*FlaggedSellerTierGroupAdjuster)(nil)

func (f *FlaggedSellerTierGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingSellerTierGroupAdjuster struct {
	Step float64
}

var _ SellerTierGroupAdjuster = (*RoundingSellerTierGroupAdjuster)(nil)

func (r *RoundingSellerTierGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategorySellerTierGroupAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierGroupAdjuster = (*CategorySellerTierGroupAdjuster)(nil)

func (c *CategorySellerTierGroupAdjuster) Describe() string {
	return "by category"
}

func (c *CategorySellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumSellerTierGroupAdjuster struct {
	Minimum float64
}

var _ SellerTierGroupAdjuster = (*MinimumSellerTierGroupAdjuster)(nil)

func (m *MinimumSellerTierGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierGroupAdjuster) Adjust(item *SellerTierGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SellerTierGroupEngine runs the seller tier group steps in order and keeps a trace of each.
type SellerTierGroupEngine struct {
	Steps   []SellerTierGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierGroupEngine) Compute(item *SellerTierGroup) float64 {
	current := item.NetLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierGroupEngine) EvaluateAll(items []*SellerTierGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierGroupEngine(flagsValue *flags.Registry) *SellerTierGroupEngine {
	return &SellerTierGroupEngine{
		Steps: []SellerTierGroupAdjuster{
			&PercentSellerTierGroupAdjuster{Percent: 4.9},
			&CapSellerTierGroupAdjuster{Cap: 44302.0},
			&FlaggedSellerTierGroupAdjuster{Flags: flagsValue, Flag: "seller-tier-group-batched", Percent: 3.8},
			&RoundingSellerTierGroupAdjuster{Step: 5.0},
			&CategorySellerTierGroupAdjuster{Factors: map[string]float64{"west": 0.77, "east": 1.25}},
			&MinimumSellerTierGroupAdjuster{Minimum: 27.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 20816.7,
	}
}

// ClassifySellerTierGroup names the band a seller tier group score falls in.
func ClassifySellerTierGroup(score float64) string {
	if score < 3.5 {
		return "medium"
	}
	if score < 87.2 {
		return "high"
	}
	if score < 92.5 {
		return "critical"
	}
	return "watch"
}

func SellerTierGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeSellerTierGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSellerTierGroup runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierGroup() int {
	policy := retry.DefaultPolicy("seller-tier-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
