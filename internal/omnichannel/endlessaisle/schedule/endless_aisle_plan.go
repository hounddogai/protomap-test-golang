package schedule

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

// EndlessAislePlanStatus where a endless aisle plan is in its life cycle.
type EndlessAislePlanStatus string

const (
	EndlessAislePlanStatusDraft     EndlessAislePlanStatus = "draft"
	EndlessAislePlanStatusPending   EndlessAislePlanStatus = "pending"
	EndlessAislePlanStatusActive    EndlessAislePlanStatus = "active"
	EndlessAislePlanStatusSuspended EndlessAislePlanStatus = "suspended"
	EndlessAislePlanStatusClosed    EndlessAislePlanStatus = "closed"
)

// EndlessAislePlan is the record of a endless aisle plan and its current status.
type EndlessAislePlan struct {
	Code       string
	Label      string
	FloorValue float64
	Budget     float64
	Weight     float64
	Status     EndlessAislePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAislePlan) IsTerminal() bool {
	switch e.Status {
	case EndlessAislePlanStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAislePlan) CanMoveTo(next EndlessAislePlanStatus) bool {
	switch e.Status {
	case EndlessAislePlanStatusDraft:
		switch next {
		case EndlessAislePlanStatusPending, EndlessAislePlanStatusActive:
			return true
		}
		return false
	case EndlessAislePlanStatusPending:
		switch next {
		case EndlessAislePlanStatusActive, EndlessAislePlanStatusClosed:
			return true
		}
		return false
	case EndlessAislePlanStatusActive:
		return next == EndlessAislePlanStatusSuspended
	case EndlessAislePlanStatusSuspended:
		return next == EndlessAislePlanStatusClosed
	}
	return false
}

func (e *EndlessAislePlan) MoveTo(next EndlessAislePlanStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle plan %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAislePlan) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Label)
}

func (e *EndlessAislePlan) ProjectedVolume() float64 {
	return math.Round(e.Weight*e.FloorValue*100) / 100
}

func (e *EndlessAislePlan) Copy() *EndlessAislePlan {
	return &EndlessAislePlan{
		Code:       e.Code,
		Label:      e.Label,
		FloorValue: e.FloorValue,
		Budget:     e.Budget,
		Weight:     e.Weight,
		Status:     e.Status,
	}
}

func (e *EndlessAislePlan) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAislePlan starts a endless aisle plan in status draft.
func NewEndlessAislePlan(code string, label string) *EndlessAislePlan {
	return &EndlessAislePlan{
		Code:       code,
		Label:      label,
		FloorValue: 0.0,
		Budget:     0.0,
		Weight:     0.0,
		Status:     EndlessAislePlanStatusDraft,
	}
}

// EndlessAislePlanRule is a rule a endless aisle plan must pass. Check returns its problems, or none.
type EndlessAislePlanRule interface {
	Check(item *EndlessAislePlan) []string
}

type EndlessAislePlanRequiredLabelRule struct {
	Message string
}

var _ EndlessAislePlanRule = (*EndlessAislePlanRequiredLabelRule)(nil)

func (e *EndlessAislePlanRequiredLabelRule) Check(item *EndlessAislePlan) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAislePlanWeightRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAislePlanRule = (*EndlessAislePlanWeightRangeRule)(nil)

func (e *EndlessAislePlanWeightRangeRule) Check(item *EndlessAislePlan) []string {
	value := item.Weight
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAislePlanLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAislePlanRule = (*EndlessAislePlanLabelLengthRule)(nil)

func (e *EndlessAislePlanLabelLengthRule) Check(item *EndlessAislePlan) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAislePlanValidator runs every rule of a endless aisle plan.
type EndlessAislePlanValidator struct {
	Rules []EndlessAislePlanRule
}

func (e *EndlessAislePlanValidator) Validate(item *EndlessAislePlan) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAislePlanValidator) RequireValid(item *EndlessAislePlan) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAislePlanValidator) ValidateAll(items []*EndlessAislePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAislePlanValidator() *EndlessAislePlanValidator {
	return &EndlessAislePlanValidator{
		Rules: []EndlessAislePlanRule{
			&EndlessAislePlanRequiredLabelRule{Message: "endless aisle plan needs an entry"},
			&EndlessAislePlanWeightRangeRule{Min: 4.2, Max: 4514.1},
			&EndlessAislePlanLabelLengthRule{MaxLength: 120},
		},
	}
}

// EndlessAislePlanStore keeps endless aisle plans by code.
type EndlessAislePlanStore interface {
	Find(code string) (*EndlessAislePlan, bool)
	Save(item *EndlessAislePlan)
	Remove(code string) bool
	List() []*EndlessAislePlan
}

// MemoryEndlessAislePlanStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAislePlanStore struct {
	Items map[string]*EndlessAislePlan
	Order []string
}

var _ EndlessAislePlanStore = (*MemoryEndlessAislePlanStore)(nil)

func (m *MemoryEndlessAislePlanStore) Find(code string) (*EndlessAislePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAislePlanStore) Save(item *EndlessAislePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAislePlanStore) Remove(code string) bool {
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

func (m *MemoryEndlessAislePlanStore) List() []*EndlessAislePlan {
	out := []*EndlessAislePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAislePlanStore() EndlessAislePlanStore {
	return &MemoryEndlessAislePlanStore{Items: map[string]*EndlessAislePlan{}, Order: []string{}}
}

// CachedEndlessAislePlanStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAislePlanStore struct {
	Inner  EndlessAislePlanStore
	Cache  *cache.TTLCache[*EndlessAislePlan]
	Hits   int
	Misses int
}

var _ EndlessAislePlanStore = (*CachedEndlessAislePlanStore)(nil)

func (c *CachedEndlessAislePlanStore) Find(code string) (*EndlessAislePlan, bool) {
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

func (c *CachedEndlessAislePlanStore) Save(item *EndlessAislePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAislePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAislePlanStore) List() []*EndlessAislePlan {
	return c.Inner.List()
}

func NewCachedEndlessAislePlanStore(inner EndlessAislePlanStore, ttl int, clockValue clock.Clock) EndlessAislePlanStore {
	return &CachedEndlessAislePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAislePlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAislePlanQuery selects endless aisle plans. Empty fields match all.
type EndlessAislePlanQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (e *EndlessAislePlanQuery) Matches(item *EndlessAislePlan) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.Weight < e.MinWeight {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAislePlanQuery) Apply(items []*EndlessAislePlan) []*EndlessAislePlan {
	matched := collections.Filter(items, func(candidate *EndlessAislePlan) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAislePlans(store EndlessAislePlanStore, query *EndlessAislePlanQuery) []*EndlessAislePlan {
	return query.Apply(store.List())
}

// EndlessAislePlanFactor is one step of the endless aisle plan calculation.
type EndlessAislePlanFactor interface {
	Describe() string
	Adjust(item *EndlessAislePlan, value float64) float64
}

type EndlessAislePlanBudgetOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAislePlanFactor = (*EndlessAislePlanBudgetOffsetAdjuster)(nil)

func (e *EndlessAislePlanBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", e.Weight)
}

func (e *EndlessAislePlanBudgetOffsetAdjuster) Adjust(item *EndlessAislePlan, value float64) float64 {
	return value + item.Budget*e.Weight
}

type RoundingEndlessAislePlanAdjuster struct {
	Step float64
}

var _ EndlessAislePlanFactor = (*RoundingEndlessAislePlanAdjuster)(nil)

func (r *RoundingEndlessAislePlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAislePlanAdjuster) Adjust(item *EndlessAislePlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentEndlessAislePlanAdjuster struct {
	Percent float64
}

var _ EndlessAislePlanFactor = (*PercentEndlessAislePlanAdjuster)(nil)

func (p *PercentEndlessAislePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAislePlanAdjuster) Adjust(item *EndlessAislePlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredEndlessAislePlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAislePlanFactor = (*TieredEndlessAislePlanAdjuster)(nil)

func (teapa *TieredEndlessAislePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teapa.Bounds))
}

func (teapa *TieredEndlessAislePlanAdjuster) Adjust(item *EndlessAislePlan, value float64) float64 {
	for index := range len(teapa.Bounds) {
		if value <= teapa.Bounds[index] && index < len(teapa.Rates) {
			return value * teapa.Rates[index]
		}
	}
	return value
}

// EndlessAislePlanEngine runs the endless aisle plan steps in order and keeps a trace of each.
type EndlessAislePlanEngine struct {
	Steps   []EndlessAislePlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAislePlanEngine) Price(item *EndlessAislePlan) float64 {
	current := item.ProjectedVolume()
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

func (e *EndlessAislePlanEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAislePlanEngine) EvaluateAll(items []*EndlessAislePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultEndlessAislePlanEngine() *EndlessAislePlanEngine {
	return &EndlessAislePlanEngine{
		Steps: []EndlessAislePlanFactor{
			&EndlessAislePlanBudgetOffsetAdjuster{Weight: 1.34},
			&RoundingEndlessAislePlanAdjuster{Step: 5.0},
			&PercentEndlessAislePlanAdjuster{Percent: 7.4},
			&TieredEndlessAislePlanAdjuster{
				Bounds: []float64{4325.0, 6855.0, 7186.0},
				Rates:  []float64{1.14, 0.9, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 96494.5,
	}
}

// EndlessAislePlanView how screens and exports show a endless aisle plan.
type EndlessAislePlanView struct {
	CodeText    string
	Label       string
	FloorValue  string
	BudgetText  string
	Weight      string
	StatusLabel string
}

func ToEndlessAislePlanView(item *EndlessAislePlan) *EndlessAislePlanView {
	return &EndlessAislePlanView{
		CodeText:    text.Truncate(item.Code, 64),
		Label:       text.Truncate(item.Label, 40),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAislePlanViews(items []*EndlessAislePlan) []*EndlessAislePlanView {
	views := []*EndlessAislePlanView{}
	for _, item := range items {
		views = append(views, ToEndlessAislePlanView(item))
	}
	return views
}

func SumEndlessAislePlanView(view *EndlessAislePlanView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedFloorValue + parsedBudget + parsedWeight, nil
}

// EndlessAislePlanReport totals of endless aisle plans by label.
type EndlessAislePlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAislePlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAislePlanReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"label", "count", "total", "share"})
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

func BuildEndlessAislePlanReport(title string, items []*EndlessAislePlan, clockValue clock.Clock) *EndlessAislePlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &EndlessAislePlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// EndlessAislePlanManager moves endless aisle plans through their life cycle and keeps a journal of what it
// did.
type EndlessAislePlanManager struct {
	Store     EndlessAislePlanStore
	Validator *EndlessAislePlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *EndlessAislePlanEngine
}

func (e *EndlessAislePlanManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAislePlanManager) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle plan %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAislePlanStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (e *EndlessAislePlanManager) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle plan %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAislePlanStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (e *EndlessAislePlanManager) Estimate(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("endless aisle plan %v not found", code)
	}
	result := e.Engine.Price(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *EndlessAislePlanManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAislePlanManager(store EndlessAislePlanStore, clockValue clock.Clock) *EndlessAislePlanManager {
	return &EndlessAislePlanManager{
		Store:     store,
		Validator: DefaultEndlessAislePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultEndlessAislePlanEngine(),
	}
}

// EndlessAislePlanBudgetFit counts how many amounts fit in a budget of 65729.0, in order.
func EndlessAislePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65729.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeEndlessAislePlanCode puts a endless aisle plan code in its canonical EAP- form.
func NormalizeEndlessAislePlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAP-") {
		return clean
	}
	return fmt.Sprintf("EAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func EndlessAislePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func EndlessAislePlanBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
