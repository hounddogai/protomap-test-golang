package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityProposalStatus where a elasticity proposal is in its life cycle.
type ElasticityProposalStatus string

const (
	ElasticityProposalStatusPlanned    ElasticityProposalStatus = "planned"
	ElasticityProposalStatusScheduled  ElasticityProposalStatus = "scheduled"
	ElasticityProposalStatusInProgress ElasticityProposalStatus = "in_progress"
	ElasticityProposalStatusCompleted  ElasticityProposalStatus = "completed"
	ElasticityProposalStatusCancelled  ElasticityProposalStatus = "cancelled"
)

// ElasticityProposal is a elasticity proposal. Its code is unique within a tenant.
type ElasticityProposal struct {
	Code    string
	Name    string
	Ceiling float64
	Visible bool
	Source  string
	Status  ElasticityProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityProposal) IsTerminal() bool {
	switch e.Status {
	case ElasticityProposalStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityProposal) CanMoveTo(next ElasticityProposalStatus) bool {
	switch e.Status {
	case ElasticityProposalStatusPlanned:
		return next == ElasticityProposalStatusScheduled
	case ElasticityProposalStatusScheduled:
		return next == ElasticityProposalStatusCompleted
	case ElasticityProposalStatusInProgress:
		return next == ElasticityProposalStatusCancelled
	case ElasticityProposalStatusCompleted:
		return next == ElasticityProposalStatusCancelled
	}
	return false
}

func (e *ElasticityProposal) MoveTo(next ElasticityProposalStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity proposal %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityProposal) Label() string {
	return fmt.Sprintf("%v %v", "elasticity proposal", e.Code)
}

func (e *ElasticityProposal) MeasuredValue() float64 {
	return e.Ceiling
}

func (e *ElasticityProposal) Copy() *ElasticityProposal {
	return &ElasticityProposal{
		Code:    e.Code,
		Name:    e.Name,
		Ceiling: e.Ceiling,
		Visible: e.Visible,
		Source:  e.Source,
		Status:  e.Status,
	}
}

func (e *ElasticityProposal) GroupKey() string {
	return text.Normalize(e.Source)
}

// NewElasticityProposal starts a elasticity proposal in status planned.
func NewElasticityProposal(code string, name string) *ElasticityProposal {
	return &ElasticityProposal{
		Code:    code,
		Name:    name,
		Ceiling: 0.0,
		Visible: false,
		Source:  "",
		Status:  ElasticityProposalStatusPlanned,
	}
}

// ElasticityProposalRule is a rule a elasticity proposal must pass. Check returns its problems, or none.
type ElasticityProposalRule interface {
	Check(item *ElasticityProposal) []string
}

type ElasticityProposalVisibleGuardRule struct {
	Limit float64
}

var _ ElasticityProposalRule = (*ElasticityProposalVisibleGuardRule)(nil)

func (e *ElasticityProposalVisibleGuardRule) Check(item *ElasticityProposal) []string {
	if item.Visible && item.Ceiling > e.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while visible", item.Ceiling, e.Limit)}
	}
	return []string{}
}

type ElasticityProposalRequiredNameRule struct {
	Message string
}

var _ ElasticityProposalRule = (*ElasticityProposalRequiredNameRule)(nil)

func (e *ElasticityProposalRequiredNameRule) Check(item *ElasticityProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityProposalRequiredCodeRule struct {
	Message string
}

var _ ElasticityProposalRule = (*ElasticityProposalRequiredCodeRule)(nil)

func (e *ElasticityProposalRequiredCodeRule) Check(item *ElasticityProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityProposalNameLengthRule struct {
	MaxLength int
}

var _ ElasticityProposalRule = (*ElasticityProposalNameLengthRule)(nil)

func (e *ElasticityProposalNameLengthRule) Check(item *ElasticityProposal) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityProposalValidator runs every rule of a elasticity proposal.
type ElasticityProposalValidator struct {
	Rules []ElasticityProposalRule
}

func (e *ElasticityProposalValidator) Validate(item *ElasticityProposal) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityProposalValidator) RequireValid(item *ElasticityProposal) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityProposalValidator) ValidateAll(items []*ElasticityProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityProposalValidator() *ElasticityProposalValidator {
	return &ElasticityProposalValidator{
		Rules: []ElasticityProposalRule{
			&ElasticityProposalVisibleGuardRule{Limit: 2.1},
			&ElasticityProposalRequiredNameRule{Message: "elasticity proposal needs this field"},
			&ElasticityProposalRequiredCodeRule{Message: "elasticity proposal needs this field"},
			&ElasticityProposalNameLengthRule{MaxLength: 16},
		},
	}
}

// ElasticityProposalStore keeps elasticity proposals by code.
type ElasticityProposalStore interface {
	Find(code string) (*ElasticityProposal, bool)
	Save(item *ElasticityProposal)
	Remove(code string) bool
	List() []*ElasticityProposal
}

// MemoryElasticityProposalStore keeps records in memory, in the order they were first saved.
type MemoryElasticityProposalStore struct {
	Items map[string]*ElasticityProposal
	Order []string
}

var _ ElasticityProposalStore = (*MemoryElasticityProposalStore)(nil)

func (m *MemoryElasticityProposalStore) Find(code string) (*ElasticityProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityProposalStore) Save(item *ElasticityProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityProposalStore) Remove(code string) bool {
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

func (m *MemoryElasticityProposalStore) List() []*ElasticityProposal {
	out := []*ElasticityProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityProposalStore() ElasticityProposalStore {
	return &MemoryElasticityProposalStore{Items: map[string]*ElasticityProposal{}, Order: []string{}}
}

// CachedElasticityProposalStore serves reads from a short-lived cache in front of another store.
type CachedElasticityProposalStore struct {
	Inner  ElasticityProposalStore
	Cache  *cache.TTLCache[*ElasticityProposal]
	Hits   int
	Misses int
}

var _ ElasticityProposalStore = (*CachedElasticityProposalStore)(nil)

func (c *CachedElasticityProposalStore) Find(code string) (*ElasticityProposal, bool) {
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

func (c *CachedElasticityProposalStore) Save(item *ElasticityProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityProposalStore) List() []*ElasticityProposal {
	return c.Inner.List()
}

func NewCachedElasticityProposalStore(inner ElasticityProposalStore, ttl int, clockValue clock.Clock) ElasticityProposalStore {
	return &CachedElasticityProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityProposalQuery selects elasticity proposals. Empty fields match all.
type ElasticityProposalQuery struct {
	Source     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (e *ElasticityProposalQuery) Matches(item *ElasticityProposal) bool {
	if e.Source != "" && text.Normalize(item.Source) != text.Normalize(e.Source) {
		return false
	}
	if item.Ceiling < e.MinCeiling {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityProposalQuery) Apply(items []*ElasticityProposal) []*ElasticityProposal {
	matched := collections.Filter(items, func(candidate *ElasticityProposal) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityProposals(store ElasticityProposalStore, query *ElasticityProposalQuery) []*ElasticityProposal {
	return query.Apply(store.List())
}

// ElasticityProposalStep is one step of the elasticity proposal calculation.
type ElasticityProposalStep interface {
	Describe() string
	Adjust(item *ElasticityProposal, value float64) float64
}

type ElasticityProposalCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityProposalStep = (*ElasticityProposalCeilingOffsetAdjuster)(nil)

func (e *ElasticityProposalCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", e.Weight)
}

func (e *ElasticityProposalCeilingOffsetAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	return value + item.Ceiling*e.Weight
}

type PercentElasticityProposalAdjuster struct {
	Percent float64
}

var _ ElasticityProposalStep = (*PercentElasticityProposalAdjuster)(nil)

func (p *PercentElasticityProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityProposalAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingElasticityProposalAdjuster struct {
	Step float64
}

var _ ElasticityProposalStep = (*RoundingElasticityProposalAdjuster)(nil)

func (r *RoundingElasticityProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityProposalAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapElasticityProposalAdjuster struct {
	Cap float64
}

var _ ElasticityProposalStep = (*CapElasticityProposalAdjuster)(nil)

func (c *CapElasticityProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityProposalAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	return min(value, c.Cap)
}

type SourceElasticityProposalAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityProposalStep = (*SourceElasticityProposalAdjuster)(nil)

func (s *SourceElasticityProposalAdjuster) Describe() string {
	return "by source"
}

func (s *SourceElasticityProposalAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredElasticityProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityProposalStep = (*TieredElasticityProposalAdjuster)(nil)

func (tepa *TieredElasticityProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tepa.Bounds))
}

func (tepa *TieredElasticityProposalAdjuster) Adjust(item *ElasticityProposal, value float64) float64 {
	for index := range len(tepa.Bounds) {
		if value <= tepa.Bounds[index] && index < len(tepa.Rates) {
			return value * tepa.Rates[index]
		}
	}
	return value
}

// ElasticityProposalEngine runs the elasticity proposal steps in order and keeps a trace of each.
type ElasticityProposalEngine struct {
	Steps   []ElasticityProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityProposalEngine) Run(item *ElasticityProposal) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityProposalEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityProposalEngine) EvaluateAll(items []*ElasticityProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultElasticityProposalEngine() *ElasticityProposalEngine {
	return &ElasticityProposalEngine{
		Steps: []ElasticityProposalStep{
			&ElasticityProposalCeilingOffsetAdjuster{Weight: 0.26},
			&PercentElasticityProposalAdjuster{Percent: -22.9},
			&RoundingElasticityProposalAdjuster{Step: 0.5},
			&CapElasticityProposalAdjuster{Cap: 38205.0},
			&SourceElasticityProposalAdjuster{Factors: map[string]float64{"retail": 1.38}},
			&TieredElasticityProposalAdjuster{
				Bounds: []float64{23.0, 246.0, 4842.0, 8482.0},
				Rates:  []float64{0.84, 1.12, 1.03, 1.13},
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 46068.7,
	}
}

// ElasticityProposalReport totals of elasticity proposals by source.
type ElasticityProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityProposalReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityProposalReport(title string, items []*ElasticityProposal, clockValue clock.Clock) *ElasticityProposalReport {
	groups := collections.GroupBy(items, func(entry *ElasticityProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityProposal) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyElasticityProposal names the band a elasticity proposal score falls in.
func ClassifyElasticityProposal(scoreValue float64) string {
	if scoreValue < 48.3 {
		return "ok"
	}
	if scoreValue < 80.9 {
		return "low"
	}
	if scoreValue < 81.9 {
		return "medium"
	}
	return "critical"
}

func ElasticityProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ElasticityProposalBudgetFit counts how many amounts fit in a budget of 82597.0, in order.
func ElasticityProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82597.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
