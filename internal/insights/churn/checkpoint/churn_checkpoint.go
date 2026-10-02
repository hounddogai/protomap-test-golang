// Package checkpoint holds the churn checkpoint records of insights's churn work, and the rules, stores, and
// calculations around them.
package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnCheckpointStatus where a churn checkpoint is in its life cycle.
type ChurnCheckpointStatus string

const (
	ChurnCheckpointStatusPlanned    ChurnCheckpointStatus = "planned"
	ChurnCheckpointStatusScheduled  ChurnCheckpointStatus = "scheduled"
	ChurnCheckpointStatusInProgress ChurnCheckpointStatus = "in_progress"
	ChurnCheckpointStatusCompleted  ChurnCheckpointStatus = "completed"
	ChurnCheckpointStatusCancelled  ChurnCheckpointStatus = "cancelled"
)

// ChurnCheckpoint is a churn checkpoint. Its code is unique within a tenant.
type ChurnCheckpoint struct {
	Code         string
	Title        string
	Timezone     string
	DiscountRate float64
	Segment      string
	Region       string
	SKU          string
	ContactEmail string
	Status       ChurnCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnCheckpoint) IsTerminal() bool {
	switch c.Status {
	case ChurnCheckpointStatusCancelled:
		return true
	}
	return false
}

func (c *ChurnCheckpoint) CanMoveTo(next ChurnCheckpointStatus) bool {
	switch c.Status {
	case ChurnCheckpointStatusPlanned:
		switch next {
		case ChurnCheckpointStatusCompleted:
			return true
		}
		return false
	case ChurnCheckpointStatusScheduled:
		switch next {
		case ChurnCheckpointStatusInProgress, ChurnCheckpointStatusCancelled:
			return true
		}
		return false
	case ChurnCheckpointStatusInProgress:
		switch next {
		case ChurnCheckpointStatusCancelled:
			return true
		}
		return false
	case ChurnCheckpointStatusCompleted:
		switch next {
		case ChurnCheckpointStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnCheckpoint) MoveTo(next ChurnCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ChurnCheckpoint) MeasuredValue() float64 {
	return c.DiscountRate
}

func (c *ChurnCheckpoint) Copy() *ChurnCheckpoint {
	return &ChurnCheckpoint{
		Code:         c.Code,
		Title:        c.Title,
		Timezone:     c.Timezone,
		DiscountRate: c.DiscountRate,
		Segment:      c.Segment,
		Region:       c.Region,
		SKU:          c.SKU,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *ChurnCheckpoint) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewChurnCheckpoint starts a churn checkpoint in status planned.
func NewChurnCheckpoint(code string, title string) *ChurnCheckpoint {
	return &ChurnCheckpoint{
		Code:         code,
		Title:        title,
		Timezone:     "",
		DiscountRate: 0.0,
		Segment:      "",
		Region:       "",
		SKU:          "",
		ContactEmail: "",
		Status:       ChurnCheckpointStatusPlanned,
	}
}

// ChurnCheckpointRule is a rule a churn checkpoint must pass. Check returns its problems, or none.
type ChurnCheckpointRule interface {
	Check(item *ChurnCheckpoint) []string
}

type ChurnCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ ChurnCheckpointRule = (*ChurnCheckpointCodeLengthRule)(nil)

func (c *ChurnCheckpointCodeLengthRule) Check(item *ChurnCheckpoint) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnCheckpointCodePrefixRule struct {
	Prefix string
}

var _ ChurnCheckpointRule = (*ChurnCheckpointCodePrefixRule)(nil)

func (c *ChurnCheckpointCodePrefixRule) Check(item *ChurnCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChurnCheckpointAllowedContactEmailRule struct {
	Allowed []string
}

var _ ChurnCheckpointRule = (*ChurnCheckpointAllowedContactEmailRule)(nil)

func (c *ChurnCheckpointAllowedContactEmailRule) Check(item *ChurnCheckpoint) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is stale", item.ContactEmail)}
	}
	return []string{}
}

type ChurnCheckpointSegmentLengthRule struct {
	MaxLength int
}

var _ ChurnCheckpointRule = (*ChurnCheckpointSegmentLengthRule)(nil)

func (c *ChurnCheckpointSegmentLengthRule) Check(item *ChurnCheckpoint) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnCheckpointRequiredTitleRule struct {
	Message string
}

var _ ChurnCheckpointRule = (*ChurnCheckpointRequiredTitleRule)(nil)

func (c *ChurnCheckpointRequiredTitleRule) Check(item *ChurnCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnCheckpointRequiredTimezoneRule struct {
	Message string
}

var _ ChurnCheckpointRule = (*ChurnCheckpointRequiredTimezoneRule)(nil)

func (c *ChurnCheckpointRequiredTimezoneRule) Check(item *ChurnCheckpoint) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnCheckpointValidator runs every rule of a churn checkpoint.
type ChurnCheckpointValidator struct {
	Rules []ChurnCheckpointRule
}

func (c *ChurnCheckpointValidator) Validate(item *ChurnCheckpoint) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnCheckpointValidator) RequireValid(item *ChurnCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnCheckpointValidator) ValidateAll(items []*ChurnCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnCheckpointValidator() *ChurnCheckpointValidator {
	return &ChurnCheckpointValidator{
		Rules: []ChurnCheckpointRule{
			&ChurnCheckpointCodeLengthRule{MaxLength: 80},
			&ChurnCheckpointCodePrefixRule{Prefix: "ACM"},
			&ChurnCheckpointAllowedContactEmailRule{Allowed: []string{"manual", "default"}},
			&ChurnCheckpointSegmentLengthRule{MaxLength: 80},
			&ChurnCheckpointRequiredTitleRule{Message: "churn checkpoint needs an entry"},
			&ChurnCheckpointRequiredTimezoneRule{Message: "churn checkpoint needs this field"},
		},
	}
}

// ChurnCheckpointStore keeps churn checkpoints by code.
type ChurnCheckpointStore interface {
	Find(code string) (*ChurnCheckpoint, bool)
	Save(item *ChurnCheckpoint)
	Remove(code string) bool
	List() []*ChurnCheckpoint
}

// MemoryChurnCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryChurnCheckpointStore struct {
	Items map[string]*ChurnCheckpoint
	Order []string
}

var _ ChurnCheckpointStore = (*MemoryChurnCheckpointStore)(nil)

func (m *MemoryChurnCheckpointStore) Find(code string) (*ChurnCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnCheckpointStore) Save(item *ChurnCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnCheckpointStore) Remove(code string) bool {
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

func (m *MemoryChurnCheckpointStore) List() []*ChurnCheckpoint {
	out := []*ChurnCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnCheckpointStore() ChurnCheckpointStore {
	return &MemoryChurnCheckpointStore{Items: map[string]*ChurnCheckpoint{}, Order: []string{}}
}

// CachedChurnCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedChurnCheckpointStore struct {
	Inner  ChurnCheckpointStore
	Cache  *cache.TTLCache[*ChurnCheckpoint]
	Hits   int
	Misses int
}

var _ ChurnCheckpointStore = (*CachedChurnCheckpointStore)(nil)

func (c *CachedChurnCheckpointStore) Find(code string) (*ChurnCheckpoint, bool) {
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

func (c *CachedChurnCheckpointStore) Save(item *ChurnCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnCheckpointStore) List() []*ChurnCheckpoint {
	return c.Inner.List()
}

func NewCachedChurnCheckpointStore(inner ChurnCheckpointStore, ttl int, clockValue clock.Clock) ChurnCheckpointStore {
	return &CachedChurnCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnCheckpointQuery selects churn checkpoints. Empty fields match all.
type ChurnCheckpointQuery struct {
	Segment         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (c *ChurnCheckpointQuery) Matches(item *ChurnCheckpoint) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.DiscountRate < c.MinDiscountRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnCheckpointQuery) Apply(items []*ChurnCheckpoint) []*ChurnCheckpoint {
	matched := collections.Filter(items, func(candidate *ChurnCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnCheckpoints(store ChurnCheckpointStore, query *ChurnCheckpointQuery) []*ChurnCheckpoint {
	return query.Apply(store.List())
}

// ChurnCheckpointStep is one step of the churn checkpoint calculation.
type ChurnCheckpointStep interface {
	Describe() string
	Adjust(item *ChurnCheckpoint, value float64) float64
}

type TieredChurnCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnCheckpointStep = (*TieredChurnCheckpointAdjuster)(nil)

func (tcca *TieredChurnCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredChurnCheckpointAdjuster) Adjust(item *ChurnCheckpoint, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

type RoundingChurnCheckpointAdjuster struct {
	Step float64
}

var _ ChurnCheckpointStep = (*RoundingChurnCheckpointAdjuster)(nil)

func (r *RoundingChurnCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnCheckpointAdjuster) Adjust(item *ChurnCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentChurnCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ ChurnCheckpointStep = (*SegmentChurnCheckpointAdjuster)(nil)

func (s *SegmentChurnCheckpointAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentChurnCheckpointAdjuster) Adjust(item *ChurnCheckpoint, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnCheckpointEngine runs the churn checkpoint steps in order and keeps a trace of each.
type ChurnCheckpointEngine struct {
	Steps   []ChurnCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnCheckpointEngine) Evaluate(item *ChurnCheckpoint) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChurnCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnCheckpointEngine) EvaluateAll(items []*ChurnCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChurnCheckpointEngine() *ChurnCheckpointEngine {
	return &ChurnCheckpointEngine{
		Steps: []ChurnCheckpointStep{
			&TieredChurnCheckpointAdjuster{Bounds: []float64{6641.0, 8547.0}, Rates: []float64{1.17, 0.93}},
			&RoundingChurnCheckpointAdjuster{Step: 0.5},
			&SegmentChurnCheckpointAdjuster{Factors: map[string]float64{"online": 0.75, "north": 1.21}},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 59694.2,
	}
}

// ChurnCheckpointReport totals of churn checkpoints by segment.
type ChurnCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnCheckpointReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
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

func BuildChurnCheckpointReport(title string, items []*ChurnCheckpoint, clockValue clock.Clock) *ChurnCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ChurnCheckpointReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnCheckpointBudgetFit counts how many amounts fit in a budget of 98955.0, in order.
func ChurnCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98955.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChurnCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
