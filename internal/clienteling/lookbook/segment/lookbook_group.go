package segment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookGroupStatus where a lookbook group is in its life cycle.
type LookbookGroupStatus string

const (
	LookbookGroupStatusProposed  LookbookGroupStatus = "proposed"
	LookbookGroupStatusApproved  LookbookGroupStatus = "approved"
	LookbookGroupStatusRejected  LookbookGroupStatus = "rejected"
	LookbookGroupStatusWithdrawn LookbookGroupStatus = "withdrawn"
)

// LookbookGroup is the record of a lookbook group and its current status.
type LookbookGroup struct {
	Code         string
	Name         string
	DiscountRate float64
	Minimum      float64
	UpdatedAt    int
	Source       string
	Ratio        float64
	Revision     int
	Locale       string
	Status       LookbookGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookGroup) IsTerminal() bool {
	switch l.Status {
	case LookbookGroupStatusWithdrawn:
		return true
	}
	return false
}

func (l *LookbookGroup) CanMoveTo(next LookbookGroupStatus) bool {
	switch l.Status {
	case LookbookGroupStatusProposed:
		switch next {
		case LookbookGroupStatusRejected:
			return true
		}
		return false
	case LookbookGroupStatusApproved:
		switch next {
		case LookbookGroupStatusRejected, LookbookGroupStatusWithdrawn:
			return true
		}
		return false
	case LookbookGroupStatusRejected:
		return next == LookbookGroupStatusWithdrawn
	}
	return false
}

func (l *LookbookGroup) MoveTo(next LookbookGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *LookbookGroup) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LookbookGroup) WeightedTotal() float64 {
	return math.Round((l.DiscountRate+float64(l.Revision))*100) / 100
}

func (l *LookbookGroup) Copy() *LookbookGroup {
	return &LookbookGroup{
		Code:         l.Code,
		Name:         l.Name,
		DiscountRate: l.DiscountRate,
		Minimum:      l.Minimum,
		UpdatedAt:    l.UpdatedAt,
		Source:       l.Source,
		Ratio:        l.Ratio,
		Revision:     l.Revision,
		Locale:       l.Locale,
		Status:       l.Status,
	}
}

func (l *LookbookGroup) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLookbookGroup starts a lookbook group in status proposed.
func NewLookbookGroup(code string, name string) *LookbookGroup {
	return &LookbookGroup{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Minimum:      0.0,
		UpdatedAt:    0,
		Source:       "",
		Ratio:        0.0,
		Revision:     0,
		Locale:       "",
		Status:       LookbookGroupStatusProposed,
	}
}

// LookbookGroupRule is a rule a lookbook group must pass. Check returns its problems, or none.
type LookbookGroupRule interface {
	Check(item *LookbookGroup) []string
}

type LookbookGroupUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ LookbookGroupRule = (*LookbookGroupUpdatedAtRangeRule)(nil)

func (l *LookbookGroupUpdatedAtRangeRule) Check(item *LookbookGroup) []string {
	value := item.UpdatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookGroupNameLengthRule struct {
	MaxLength int
}

var _ LookbookGroupRule = (*LookbookGroupNameLengthRule)(nil)

func (l *LookbookGroupNameLengthRule) Check(item *LookbookGroup) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookGroupCodePrefixRule struct {
	Prefix string
}

var _ LookbookGroupRule = (*LookbookGroupCodePrefixRule)(nil)

func (l *LookbookGroupCodePrefixRule) Check(item *LookbookGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LookbookGroupValidator runs every rule of a lookbook group.
type LookbookGroupValidator struct {
	Rules []LookbookGroupRule
}

func (l *LookbookGroupValidator) Validate(item *LookbookGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookGroupValidator) RequireValid(item *LookbookGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookGroupValidator) ValidateAll(items []*LookbookGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookGroupValidator() *LookbookGroupValidator {
	return &LookbookGroupValidator{
		Rules: []LookbookGroupRule{
			&LookbookGroupUpdatedAtRangeRule{Min: 120, Max: 120},
			&LookbookGroupNameLengthRule{MaxLength: 80},
			&LookbookGroupCodePrefixRule{Prefix: "X"},
		},
	}
}

// LookbookGroupStore keeps lookbook groups by code.
type LookbookGroupStore interface {
	Find(code string) (*LookbookGroup, bool)
	Save(item *LookbookGroup)
	Remove(code string) bool
	List() []*LookbookGroup
}

// MemoryLookbookGroupStore keeps records in memory, in the order they were first saved.
type MemoryLookbookGroupStore struct {
	Items map[string]*LookbookGroup
	Order []string
}

var _ LookbookGroupStore = (*MemoryLookbookGroupStore)(nil)

func (m *MemoryLookbookGroupStore) Find(code string) (*LookbookGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookGroupStore) Save(item *LookbookGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookGroupStore) Remove(code string) bool {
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

func (m *MemoryLookbookGroupStore) List() []*LookbookGroup {
	out := []*LookbookGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookGroupStore() LookbookGroupStore {
	return &MemoryLookbookGroupStore{Items: map[string]*LookbookGroup{}, Order: []string{}}
}

// CachedLookbookGroupStore serves reads from a short-lived cache in front of another store.
type CachedLookbookGroupStore struct {
	Inner  LookbookGroupStore
	Cache  *cache.TTLCache[*LookbookGroup]
	Hits   int
	Misses int
}

var _ LookbookGroupStore = (*CachedLookbookGroupStore)(nil)

func (c *CachedLookbookGroupStore) Find(code string) (*LookbookGroup, bool) {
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

func (c *CachedLookbookGroupStore) Save(item *LookbookGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookGroupStore) List() []*LookbookGroup {
	return c.Inner.List()
}

func NewCachedLookbookGroupStore(inner LookbookGroupStore, ttl int, clockValue clock.Clock) LookbookGroupStore {
	return &CachedLookbookGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookGroupQuery selects lookbook groups. Empty fields match all.
type LookbookGroupQuery struct {
	Source          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (l *LookbookGroupQuery) Matches(item *LookbookGroup) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.DiscountRate < l.MinDiscountRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookGroupQuery) Apply(items []*LookbookGroup) []*LookbookGroup {
	matched := collections.Filter(items, func(candidate *LookbookGroup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookGroups(store LookbookGroupStore, query *LookbookGroupQuery) []*LookbookGroup {
	return query.Apply(store.List())
}

// LookbookGroupAdjuster is one step of the lookbook group calculation.
type LookbookGroupAdjuster interface {
	Describe() string
	Adjust(item *LookbookGroup, value float64) float64
}

type LookbookGroupUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ LookbookGroupAdjuster = (*LookbookGroupUpdatedAtOffsetAdjuster)(nil)

func (l *LookbookGroupUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", l.Weight)
}

func (l *LookbookGroupUpdatedAtOffsetAdjuster) Adjust(item *LookbookGroup, value float64) float64 {
	return value + float64(item.UpdatedAt)*l.Weight
}

type CapLookbookGroupAdjuster struct {
	Cap float64
}

var _ LookbookGroupAdjuster = (*CapLookbookGroupAdjuster)(nil)

func (c *CapLookbookGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookGroupAdjuster) Adjust(item *LookbookGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingLookbookGroupAdjuster struct {
	Step float64
}

var _ LookbookGroupAdjuster = (*RoundingLookbookGroupAdjuster)(nil)

func (r *RoundingLookbookGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookGroupAdjuster) Adjust(item *LookbookGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLookbookGroupAdjuster struct {
	Minimum float64
}

var _ LookbookGroupAdjuster = (*MinimumLookbookGroupAdjuster)(nil)

func (m *MinimumLookbookGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookGroupAdjuster) Adjust(item *LookbookGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLookbookGroupAdjuster struct {
	Percent float64
}

var _ LookbookGroupAdjuster = (*PercentLookbookGroupAdjuster)(nil)

func (p *PercentLookbookGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookGroupAdjuster) Adjust(item *LookbookGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LookbookGroupEngine runs the lookbook group steps in order and keeps a trace of each.
type LookbookGroupEngine struct {
	Steps   []LookbookGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookGroupEngine) Price(item *LookbookGroup) float64 {
	current := item.WeightedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookGroupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookGroupEngine) EvaluateAll(items []*LookbookGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookGroupEngine() *LookbookGroupEngine {
	return &LookbookGroupEngine{
		Steps: []LookbookGroupAdjuster{
			&LookbookGroupUpdatedAtOffsetAdjuster{Weight: 1.57},
			&CapLookbookGroupAdjuster{Cap: 14862.0},
			&RoundingLookbookGroupAdjuster{Step: 0.05},
			&MinimumLookbookGroupAdjuster{Minimum: 40.1},
			&PercentLookbookGroupAdjuster{Percent: 12.9},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 43145.4,
	}
}

func LookbookGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeLookbookGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LookbookGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
