package review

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

// PrimaryChargebackBudgetStatus where a primary chargeback budget is in its life cycle.
type PrimaryChargebackBudgetStatus string

const (
	PrimaryChargebackBudgetStatusOpen     PrimaryChargebackBudgetStatus = "open"
	PrimaryChargebackBudgetStatusInReview PrimaryChargebackBudgetStatus = "in_review"
	PrimaryChargebackBudgetStatusResolved PrimaryChargebackBudgetStatus = "resolved"
	PrimaryChargebackBudgetStatusReopened PrimaryChargebackBudgetStatus = "reopened"
	PrimaryChargebackBudgetStatusArchived PrimaryChargebackBudgetStatus = "archived"
)

// PrimaryChargebackBudget is a primary chargeback budget as the chargeback team keeps it.
type PrimaryChargebackBudget struct {
	Code            string
	Name            string
	Approved        bool
	Ceiling         float64
	Version         int
	Region          string
	DurationMinutes int
	BatchSize       int
	ListPrice       float64
	Status          PrimaryChargebackBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryChargebackBudget) IsTerminal() bool {
	switch p.Status {
	case PrimaryChargebackBudgetStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryChargebackBudget) CanMoveTo(next PrimaryChargebackBudgetStatus) bool {
	switch p.Status {
	case PrimaryChargebackBudgetStatusOpen:
		return next == PrimaryChargebackBudgetStatusInReview || next == PrimaryChargebackBudgetStatusReopened
	case PrimaryChargebackBudgetStatusInReview:
		switch next {
		case PrimaryChargebackBudgetStatusResolved, PrimaryChargebackBudgetStatusArchived:
			return true
		}
		return false
	case PrimaryChargebackBudgetStatusResolved:
		switch next {
		case PrimaryChargebackBudgetStatusArchived:
			return true
		}
		return false
	case PrimaryChargebackBudgetStatusReopened:
		switch next {
		case PrimaryChargebackBudgetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryChargebackBudget) MoveTo(next PrimaryChargebackBudgetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary chargeback budget %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PrimaryChargebackBudget) Label() string {
	return fmt.Sprintf("%v %v", "primary chargeback budget", p.Code)
}

func (p *PrimaryChargebackBudget) WeightedLoad() float64 {
	return math.Round((p.ListPrice-float64(p.DurationMinutes))*100) / 100
}

func (p *PrimaryChargebackBudget) Copy() *PrimaryChargebackBudget {
	return &PrimaryChargebackBudget{
		Code:            p.Code,
		Name:            p.Name,
		Approved:        p.Approved,
		Ceiling:         p.Ceiling,
		Version:         p.Version,
		Region:          p.Region,
		DurationMinutes: p.DurationMinutes,
		BatchSize:       p.BatchSize,
		ListPrice:       p.ListPrice,
		Status:          p.Status,
	}
}

func (p *PrimaryChargebackBudget) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryChargebackBudget starts a primary chargeback budget in status open.
func NewPrimaryChargebackBudget(code string, name string) *PrimaryChargebackBudget {
	return &PrimaryChargebackBudget{
		Code:            code,
		Name:            name,
		Approved:        false,
		Ceiling:         0.0,
		Version:         0,
		Region:          "",
		DurationMinutes: 0,
		BatchSize:       0,
		ListPrice:       0.0,
		Status:          PrimaryChargebackBudgetStatusOpen,
	}
}

// PrimaryChargebackBudgetRule is a rule a primary chargeback budget must pass. Check returns its problems, or
// none.
type PrimaryChargebackBudgetRule interface {
	Check(item *PrimaryChargebackBudget) []string
}

type PrimaryChargebackBudgetBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PrimaryChargebackBudgetRule = (*PrimaryChargebackBudgetBatchSizeRangeRule)(nil)

func (p *PrimaryChargebackBudgetBatchSizeRangeRule) Check(item *PrimaryChargebackBudget) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryChargebackBudgetDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PrimaryChargebackBudgetRule = (*PrimaryChargebackBudgetDurationMinutesRangeRule)(nil)

func (p *PrimaryChargebackBudgetDurationMinutesRangeRule) Check(item *PrimaryChargebackBudget) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryChargebackBudgetCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryChargebackBudgetRule = (*PrimaryChargebackBudgetCodeLengthRule)(nil)

func (p *PrimaryChargebackBudgetCodeLengthRule) Check(item *PrimaryChargebackBudget) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryChargebackBudgetNameLengthRule struct {
	MaxLength int
}

var _ PrimaryChargebackBudgetRule = (*PrimaryChargebackBudgetNameLengthRule)(nil)

func (p *PrimaryChargebackBudgetNameLengthRule) Check(item *PrimaryChargebackBudget) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryChargebackBudgetValidator runs every rule of a primary chargeback budget.
type PrimaryChargebackBudgetValidator struct {
	Rules []PrimaryChargebackBudgetRule
}

func (p *PrimaryChargebackBudgetValidator) Validate(item *PrimaryChargebackBudget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryChargebackBudgetValidator) RequireValid(item *PrimaryChargebackBudget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryChargebackBudgetValidator) ValidateAll(items []*PrimaryChargebackBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryChargebackBudgetValidator() *PrimaryChargebackBudgetValidator {
	return &PrimaryChargebackBudgetValidator{
		Rules: []PrimaryChargebackBudgetRule{
			&PrimaryChargebackBudgetBatchSizeRangeRule{Min: 3600, Max: 86400},
			&PrimaryChargebackBudgetDurationMinutesRangeRule{Min: 80, Max: 3600},
			&PrimaryChargebackBudgetCodeLengthRule{MaxLength: 255},
			&PrimaryChargebackBudgetNameLengthRule{MaxLength: 1000},
		},
	}
}

// PrimaryChargebackBudgetStore keeps primary chargeback budgets by code.
type PrimaryChargebackBudgetStore interface {
	Find(code string) (*PrimaryChargebackBudget, bool)
	Save(item *PrimaryChargebackBudget)
	Remove(code string) bool
	List() []*PrimaryChargebackBudget
}

// MemoryPrimaryChargebackBudgetStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryChargebackBudgetStore struct {
	Items map[string]*PrimaryChargebackBudget
	Order []string
}

var _ PrimaryChargebackBudgetStore = (*MemoryPrimaryChargebackBudgetStore)(nil)

func (m *MemoryPrimaryChargebackBudgetStore) Find(code string) (*PrimaryChargebackBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryChargebackBudgetStore) Save(item *PrimaryChargebackBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryChargebackBudgetStore) Remove(code string) bool {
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

func (m *MemoryPrimaryChargebackBudgetStore) List() []*PrimaryChargebackBudget {
	out := []*PrimaryChargebackBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryChargebackBudgetStore() PrimaryChargebackBudgetStore {
	return &MemoryPrimaryChargebackBudgetStore{Items: map[string]*PrimaryChargebackBudget{}, Order: []string{}}
}

// CachedPrimaryChargebackBudgetStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryChargebackBudgetStore struct {
	Inner  PrimaryChargebackBudgetStore
	Cache  *cache.TTLCache[*PrimaryChargebackBudget]
	Hits   int
	Misses int
}

var _ PrimaryChargebackBudgetStore = (*CachedPrimaryChargebackBudgetStore)(nil)

func (c *CachedPrimaryChargebackBudgetStore) Find(code string) (*PrimaryChargebackBudget, bool) {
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

func (c *CachedPrimaryChargebackBudgetStore) Save(item *PrimaryChargebackBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryChargebackBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryChargebackBudgetStore) List() []*PrimaryChargebackBudget {
	return c.Inner.List()
}

func NewCachedPrimaryChargebackBudgetStore(inner PrimaryChargebackBudgetStore, ttl int, clockValue clock.Clock) PrimaryChargebackBudgetStore {
	return &CachedPrimaryChargebackBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryChargebackBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryChargebackBudgetQuery selects primary chargeback budgets. Empty fields match all.
type PrimaryChargebackBudgetQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (p *PrimaryChargebackBudgetQuery) Matches(item *PrimaryChargebackBudget) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.DurationMinutes < p.MinDurationMinutes {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryChargebackBudgetQuery) Apply(items []*PrimaryChargebackBudget) []*PrimaryChargebackBudget {
	matched := collections.Filter(items, func(candidate *PrimaryChargebackBudget) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryChargebackBudgets(store PrimaryChargebackBudgetStore, query *PrimaryChargebackBudgetQuery) []*PrimaryChargebackBudget {
	return query.Apply(store.List())
}

// PrimaryChargebackBudgetStep is one step of the primary chargeback budget calculation.
type PrimaryChargebackBudgetStep interface {
	Describe() string
	Adjust(item *PrimaryChargebackBudget, value float64) float64
}

type RoundingPrimaryChargebackBudgetAdjuster struct {
	Step float64
}

var _ PrimaryChargebackBudgetStep = (*RoundingPrimaryChargebackBudgetAdjuster)(nil)

func (r *RoundingPrimaryChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryChargebackBudgetAdjuster) Adjust(item *PrimaryChargebackBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PrimaryChargebackBudgetDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryChargebackBudgetStep = (*PrimaryChargebackBudgetDurationMinutesOffsetAdjuster)(nil)

func (p *PrimaryChargebackBudgetDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", p.Weight)
}

func (p *PrimaryChargebackBudgetDurationMinutesOffsetAdjuster) Adjust(item *PrimaryChargebackBudget, value float64) float64 {
	return value + float64(item.DurationMinutes)*p.Weight
}

type PercentPrimaryChargebackBudgetAdjuster struct {
	Percent float64
}

var _ PrimaryChargebackBudgetStep = (*PercentPrimaryChargebackBudgetAdjuster)(nil)

func (p *PercentPrimaryChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryChargebackBudgetAdjuster) Adjust(item *PrimaryChargebackBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPrimaryChargebackBudgetAdjuster struct {
	Cap float64
}

var _ PrimaryChargebackBudgetStep = (*CapPrimaryChargebackBudgetAdjuster)(nil)

func (c *CapPrimaryChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryChargebackBudgetAdjuster) Adjust(item *PrimaryChargebackBudget, value float64) float64 {
	return min(value, c.Cap)
}

// PrimaryChargebackBudgetEngine runs the primary chargeback budget steps in order and keeps a trace of each.
type PrimaryChargebackBudgetEngine struct {
	Steps   []PrimaryChargebackBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryChargebackBudgetEngine) Compute(item *PrimaryChargebackBudget) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryChargebackBudgetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryChargebackBudgetEngine) EvaluateAll(items []*PrimaryChargebackBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryChargebackBudgetEngine() *PrimaryChargebackBudgetEngine {
	return &PrimaryChargebackBudgetEngine{
		Steps: []PrimaryChargebackBudgetStep{
			&RoundingPrimaryChargebackBudgetAdjuster{Step: 0.05},
			&PrimaryChargebackBudgetDurationMinutesOffsetAdjuster{Weight: 0.68},
			&PercentPrimaryChargebackBudgetAdjuster{Percent: 8.7},
			&CapPrimaryChargebackBudgetAdjuster{Cap: 13765.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 25133.5,
	}
}

// PrimaryChargebackBudgetReport totals of primary chargeback budgets by region.
type PrimaryChargebackBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryChargebackBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryChargebackBudgetReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryChargebackBudgetReport(title string, items []*PrimaryChargebackBudget, clockValue clock.Clock) *PrimaryChargebackBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PrimaryChargebackBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryChargebackBudgetCoordinator moves primary chargeback budgets through their life cycle and keeps a
// journal of what it did.
type PrimaryChargebackBudgetCoordinator struct {
	Store     PrimaryChargebackBudgetStore
	Validator *PrimaryChargebackBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryChargebackBudgetEngine
}

func (p *PrimaryChargebackBudgetCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryChargebackBudgetCoordinator) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary chargeback budget %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryChargebackBudgetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PrimaryChargebackBudgetCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary chargeback budget %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryChargebackBudgetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PrimaryChargebackBudgetCoordinator) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary chargeback budget %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryChargebackBudgetCoordinator) ReviewStale(cutoff int) int {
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

func NewPrimaryChargebackBudgetCoordinator(store PrimaryChargebackBudgetStore, clockValue clock.Clock) *PrimaryChargebackBudgetCoordinator {
	return &PrimaryChargebackBudgetCoordinator{
		Store:     store,
		Validator: DefaultPrimaryChargebackBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryChargebackBudgetEngine(),
	}
}

func PrimaryChargebackBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergePrimaryChargebackBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryChargebackBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// PrimaryChargebackBudgetBudgetFit counts how many amounts fit in a budget of 81016.0, in order.
func PrimaryChargebackBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81016.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
