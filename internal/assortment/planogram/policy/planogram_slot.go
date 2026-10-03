package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramSlotStatus where a planogram slot is in its life cycle.
type PlanogramSlotStatus string

const (
	PlanogramSlotStatusCreated   PlanogramSlotStatus = "created"
	PlanogramSlotStatusValidated PlanogramSlotStatus = "validated"
	PlanogramSlotStatusPublished PlanogramSlotStatus = "published"
	PlanogramSlotStatusRetired   PlanogramSlotStatus = "retired"
)

// PlanogramSlot is a planogram slot. Its code is unique within a tenant.
type PlanogramSlot struct {
	Code     string
	Label    string
	Budget   float64
	Capacity int
	Priority int
	Summary  string
	Status   PlanogramSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramSlot) IsTerminal() bool {
	switch p.Status {
	case PlanogramSlotStatusRetired:
		return true
	}
	return false
}

func (p *PlanogramSlot) CanMoveTo(next PlanogramSlotStatus) bool {
	switch p.Status {
	case PlanogramSlotStatusCreated:
		switch next {
		case PlanogramSlotStatusPublished, PlanogramSlotStatusRetired:
			return true
		}
		return false
	case PlanogramSlotStatusValidated:
		switch next {
		case PlanogramSlotStatusPublished, PlanogramSlotStatusRetired:
			return true
		}
		return false
	case PlanogramSlotStatusPublished:
		return next == PlanogramSlotStatusRetired
	}
	return false
}

func (p *PlanogramSlot) MoveTo(next PlanogramSlotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram slot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramSlot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PlanogramSlot) ProjectedValue() float64 {
	return math.Round((float64(p.Capacity)+p.Budget)*100) / 100
}

func (p *PlanogramSlot) Copy() *PlanogramSlot {
	return &PlanogramSlot{
		Code:     p.Code,
		Label:    p.Label,
		Budget:   p.Budget,
		Capacity: p.Capacity,
		Priority: p.Priority,
		Summary:  p.Summary,
		Status:   p.Status,
	}
}

func (p *PlanogramSlot) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPlanogramSlot starts a planogram slot in status created.
func NewPlanogramSlot(code string, label string) *PlanogramSlot {
	return &PlanogramSlot{
		Code:     code,
		Label:    label,
		Budget:   0.0,
		Capacity: 0,
		Priority: 0,
		Summary:  "",
		Status:   PlanogramSlotStatusCreated,
	}
}

// PlanogramSlotRule is a rule a planogram slot must pass. Check returns its problems, or none.
type PlanogramSlotRule interface {
	Check(item *PlanogramSlot) []string
}

type PlanogramSlotRequiredSummaryRule struct {
	Message string
}

var _ PlanogramSlotRule = (*PlanogramSlotRequiredSummaryRule)(nil)

func (p *PlanogramSlotRequiredSummaryRule) Check(item *PlanogramSlot) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramSlotLabelLengthRule struct {
	MaxLength int
}

var _ PlanogramSlotRule = (*PlanogramSlotLabelLengthRule)(nil)

func (p *PlanogramSlotLabelLengthRule) Check(item *PlanogramSlot) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramSlotCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramSlotRule = (*PlanogramSlotCodeLengthRule)(nil)

func (p *PlanogramSlotCodeLengthRule) Check(item *PlanogramSlot) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramSlotBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramSlotRule = (*PlanogramSlotBudgetRangeRule)(nil)

func (p *PlanogramSlotBudgetRangeRule) Check(item *PlanogramSlot) []string {
	value := item.Budget
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramSlotRequiredCodeRule struct {
	Message string
}

var _ PlanogramSlotRule = (*PlanogramSlotRequiredCodeRule)(nil)

func (p *PlanogramSlotRequiredCodeRule) Check(item *PlanogramSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramSlotValidator runs every rule of a planogram slot.
type PlanogramSlotValidator struct {
	Rules []PlanogramSlotRule
}

func (p *PlanogramSlotValidator) Validate(item *PlanogramSlot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramSlotValidator) RequireValid(item *PlanogramSlot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramSlotValidator) ValidateAll(items []*PlanogramSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramSlotValidator() *PlanogramSlotValidator {
	return &PlanogramSlotValidator{
		Rules: []PlanogramSlotRule{
			&PlanogramSlotRequiredSummaryRule{Message: "planogram slot needs this field"},
			&PlanogramSlotLabelLengthRule{MaxLength: 1000},
			&PlanogramSlotCodeLengthRule{MaxLength: 32},
			&PlanogramSlotBudgetRangeRule{Min: 8.9, Max: 291.9},
			&PlanogramSlotRequiredCodeRule{Message: "planogram slot needs this field"},
		},
	}
}

// PlanogramSlotStore keeps planogram slots by code.
type PlanogramSlotStore interface {
	Find(code string) (*PlanogramSlot, bool)
	Save(item *PlanogramSlot)
	Remove(code string) bool
	List() []*PlanogramSlot
}

// MemoryPlanogramSlotStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramSlotStore struct {
	Items map[string]*PlanogramSlot
	Order []string
}

var _ PlanogramSlotStore = (*MemoryPlanogramSlotStore)(nil)

func (m *MemoryPlanogramSlotStore) Find(code string) (*PlanogramSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramSlotStore) Save(item *PlanogramSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramSlotStore) Remove(code string) bool {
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

func (m *MemoryPlanogramSlotStore) List() []*PlanogramSlot {
	out := []*PlanogramSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramSlotStore() PlanogramSlotStore {
	return &MemoryPlanogramSlotStore{Items: map[string]*PlanogramSlot{}, Order: []string{}}
}

// CachedPlanogramSlotStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramSlotStore struct {
	Inner  PlanogramSlotStore
	Cache  *cache.TTLCache[*PlanogramSlot]
	Hits   int
	Misses int
}

var _ PlanogramSlotStore = (*CachedPlanogramSlotStore)(nil)

func (c *CachedPlanogramSlotStore) Find(code string) (*PlanogramSlot, bool) {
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

func (c *CachedPlanogramSlotStore) Save(item *PlanogramSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramSlotStore) List() []*PlanogramSlot {
	return c.Inner.List()
}

func NewCachedPlanogramSlotStore(inner PlanogramSlotStore, ttl int, clockValue clock.Clock) PlanogramSlotStore {
	return &CachedPlanogramSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramSlotQuery selects planogram slots. Empty fields match all.
type PlanogramSlotQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (p *PlanogramSlotQuery) Matches(item *PlanogramSlot) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Priority < p.MinPriority {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramSlotQuery) Apply(items []*PlanogramSlot) []*PlanogramSlot {
	matched := collections.Filter(items, func(candidate *PlanogramSlot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramSlots(store PlanogramSlotStore, query *PlanogramSlotQuery) []*PlanogramSlot {
	return query.Apply(store.List())
}

// PlanogramSlotModifier is one step of the planogram slot calculation.
type PlanogramSlotModifier interface {
	Describe() string
	Adjust(item *PlanogramSlot, value float64) float64
}

type CapPlanogramSlotAdjuster struct {
	Cap float64
}

var _ PlanogramSlotModifier = (*CapPlanogramSlotAdjuster)(nil)

func (c *CapPlanogramSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramSlotAdjuster) Adjust(item *PlanogramSlot, value float64) float64 {
	return min(value, c.Cap)
}

type PlanogramSlotCapacityOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramSlotModifier = (*PlanogramSlotCapacityOffsetAdjuster)(nil)

func (p *PlanogramSlotCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", p.Weight)
}

func (p *PlanogramSlotCapacityOffsetAdjuster) Adjust(item *PlanogramSlot, value float64) float64 {
	return value + float64(item.Capacity)*p.Weight
}

type RoundingPlanogramSlotAdjuster struct {
	Step float64
}

var _ PlanogramSlotModifier = (*RoundingPlanogramSlotAdjuster)(nil)

func (r *RoundingPlanogramSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramSlotAdjuster) Adjust(item *PlanogramSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPlanogramSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramSlotModifier = (*FlaggedPlanogramSlotAdjuster)(nil)

func (f *FlaggedPlanogramSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramSlotAdjuster) Adjust(item *PlanogramSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PlanogramSlotEngine runs the planogram slot steps in order and keeps a trace of each.
type PlanogramSlotEngine struct {
	Steps   []PlanogramSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramSlotEngine) Run(item *PlanogramSlot) float64 {
	current := item.ProjectedValue()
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

func (p *PlanogramSlotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramSlotEngine) EvaluateAll(items []*PlanogramSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramSlotEngine(flagsValue *flags.Registry) *PlanogramSlotEngine {
	return &PlanogramSlotEngine{
		Steps: []PlanogramSlotModifier{
			&CapPlanogramSlotAdjuster{Cap: 42677.0},
			&PlanogramSlotCapacityOffsetAdjuster{Weight: 0.97},
			&RoundingPlanogramSlotAdjuster{Step: 0.25},
			&FlaggedPlanogramSlotAdjuster{Flags: flagsValue, Flag: "planogram-slot-global", Percent: 2.2},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 7048.2,
	}
}

// PlanogramSlotView how screens and exports show a planogram slot.
type PlanogramSlotView struct {
	Code         string
	LabelText    string
	Budget       string
	CapacityText string
	Priority     string
	Summary      string
	StatusLabel  string
}

func ToPlanogramSlotView(item *PlanogramSlot) *PlanogramSlotView {
	return &PlanogramSlotView{
		Code:         text.Truncate(item.Code, 120),
		LabelText:    item.Label,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Priority:     strconv.Itoa(item.Priority),
		Summary:      item.Summary,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramSlotViews(items []*PlanogramSlot) []*PlanogramSlotView {
	views := []*PlanogramSlotView{}
	for _, item := range items {
		views = append(views, ToPlanogramSlotView(item))
	}
	return views
}

func SumPlanogramSlotView(view *PlanogramSlotView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedBudget + float64(parsedCapacity) + float64(parsedPriority), nil
}

// PlanogramSlotReport totals of planogram slots by label.
type PlanogramSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramSlotReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPlanogramSlotReport(title string, items []*PlanogramSlot, clockValue clock.Clock) *PlanogramSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &PlanogramSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramSlotWorkflow moves planogram slots through their life cycle and keeps a journal of what it did.
type PlanogramSlotWorkflow struct {
	Store     PlanogramSlotStore
	Validator *PlanogramSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramSlotEngine
}

func (p *PlanogramSlotWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramSlotWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram slot %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramSlotStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PlanogramSlotWorkflow) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram slot %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramSlotStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PlanogramSlotWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram slot %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramSlotWorkflow) ReviewStale(cutoff int) int {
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

func NewPlanogramSlotWorkflow(store PlanogramSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *PlanogramSlotWorkflow {
	return &PlanogramSlotWorkflow{
		Store:     store,
		Validator: DefaultPlanogramSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramSlotEngine(flagsValue),
	}
}

// ProbePlanogramSlot runs the default retry policy against a probe that succeeds late.
func ProbePlanogramSlot() int {
	policyValue := retry.DefaultPolicy("planogram-slot")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PlanogramSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// PlanogramSlotBudgetFit counts how many amounts fit in a budget of 43087.0, in order.
func PlanogramSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43087.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
