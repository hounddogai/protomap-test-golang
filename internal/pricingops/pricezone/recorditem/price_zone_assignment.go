package recorditem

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

// PriceZoneAssignmentStatus where a price zone assignment is in its life cycle.
type PriceZoneAssignmentStatus string

const (
	PriceZoneAssignmentStatusPlanned    PriceZoneAssignmentStatus = "planned"
	PriceZoneAssignmentStatusScheduled  PriceZoneAssignmentStatus = "scheduled"
	PriceZoneAssignmentStatusInProgress PriceZoneAssignmentStatus = "in_progress"
	PriceZoneAssignmentStatusCompleted  PriceZoneAssignmentStatus = "completed"
	PriceZoneAssignmentStatusCancelled  PriceZoneAssignmentStatus = "cancelled"
)

// PriceZoneAssignment is a price zone assignment. Its code is unique within a tenant.
type PriceZoneAssignment struct {
	Code      string
	Label     string
	TaxCode   string
	BatchSize int
	Cost      float64
	Ratio     float64
	Source    string
	Revision  int
	ListPrice float64
	Status    PriceZoneAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneAssignment) IsTerminal() bool {
	switch p.Status {
	case PriceZoneAssignmentStatusCancelled:
		return true
	}
	return false
}

func (p *PriceZoneAssignment) CanMoveTo(next PriceZoneAssignmentStatus) bool {
	switch p.Status {
	case PriceZoneAssignmentStatusPlanned:
		return next == PriceZoneAssignmentStatusInProgress
	case PriceZoneAssignmentStatusScheduled:
		return next == PriceZoneAssignmentStatusCompleted
	case PriceZoneAssignmentStatusInProgress:
		switch next {
		case PriceZoneAssignmentStatusCompleted, PriceZoneAssignmentStatusCancelled:
			return true
		}
		return false
	case PriceZoneAssignmentStatusCompleted:
		return next == PriceZoneAssignmentStatusCancelled
	}
	return false
}

func (p *PriceZoneAssignment) MoveTo(next PriceZoneAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PriceZoneAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceZoneAssignment) ProjectedTotal() float64 {
	return math.Round((p.Ratio-float64(p.BatchSize))*100) / 100
}

func (p *PriceZoneAssignment) Copy() *PriceZoneAssignment {
	return &PriceZoneAssignment{
		Code:      p.Code,
		Label:     p.Label,
		TaxCode:   p.TaxCode,
		BatchSize: p.BatchSize,
		Cost:      p.Cost,
		Ratio:     p.Ratio,
		Source:    p.Source,
		Revision:  p.Revision,
		ListPrice: p.ListPrice,
		Status:    p.Status,
	}
}

func (p *PriceZoneAssignment) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceZoneAssignment starts a price zone assignment in status planned.
func NewPriceZoneAssignment(code string, label string) *PriceZoneAssignment {
	return &PriceZoneAssignment{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		BatchSize: 0,
		Cost:      0.0,
		Ratio:     0.0,
		Source:    "",
		Revision:  0,
		ListPrice: 0.0,
		Status:    PriceZoneAssignmentStatusPlanned,
	}
}

// PriceZoneAssignmentRule is a rule a price zone assignment must pass. Check returns its problems, or none.
type PriceZoneAssignmentRule interface {
	Check(item *PriceZoneAssignment) []string
}

type PriceZoneAssignmentRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneAssignmentRule = (*PriceZoneAssignmentRatioRangeRule)(nil)

func (p *PriceZoneAssignmentRatioRangeRule) Check(item *PriceZoneAssignment) []string {
	value := item.Ratio
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneAssignmentRequiredCodeRule struct {
	Message string
}

var _ PriceZoneAssignmentRule = (*PriceZoneAssignmentRequiredCodeRule)(nil)

func (p *PriceZoneAssignmentRequiredCodeRule) Check(item *PriceZoneAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneAssignmentRequiredSourceRule struct {
	Message string
}

var _ PriceZoneAssignmentRule = (*PriceZoneAssignmentRequiredSourceRule)(nil)

func (p *PriceZoneAssignmentRequiredSourceRule) Check(item *PriceZoneAssignment) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneAssignmentRule = (*PriceZoneAssignmentCodeLengthRule)(nil)

func (p *PriceZoneAssignmentCodeLengthRule) Check(item *PriceZoneAssignment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAssignmentRevisionRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneAssignmentRule = (*PriceZoneAssignmentRevisionRangeRule)(nil)

func (p *PriceZoneAssignmentRevisionRangeRule) Check(item *PriceZoneAssignment) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceZoneAssignmentValidator runs every rule of a price zone assignment.
type PriceZoneAssignmentValidator struct {
	Rules []PriceZoneAssignmentRule
}

func (p *PriceZoneAssignmentValidator) Validate(item *PriceZoneAssignment) []string {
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

func (p *PriceZoneAssignmentValidator) RequireValid(item *PriceZoneAssignment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneAssignmentValidator) ValidateAll(items []*PriceZoneAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneAssignmentValidator() *PriceZoneAssignmentValidator {
	return &PriceZoneAssignmentValidator{
		Rules: []PriceZoneAssignmentRule{
			&PriceZoneAssignmentRatioRangeRule{Min: 1.0, Max: 1298.8},
			&PriceZoneAssignmentRequiredCodeRule{Message: "price zone assignment needs a value"},
			&PriceZoneAssignmentRequiredSourceRule{Message: "price zone assignment needs this field"},
			&PriceZoneAssignmentCodeLengthRule{MaxLength: 16},
			&PriceZoneAssignmentRevisionRangeRule{Min: 32, Max: 32},
		},
	}
}

// PriceZoneAssignmentStore keeps price zone assignments by code.
type PriceZoneAssignmentStore interface {
	Find(code string) (*PriceZoneAssignment, bool)
	Save(item *PriceZoneAssignment)
	Remove(code string) bool
	List() []*PriceZoneAssignment
}

// MemoryPriceZoneAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneAssignmentStore struct {
	Items map[string]*PriceZoneAssignment
	Order []string
}

var _ PriceZoneAssignmentStore = (*MemoryPriceZoneAssignmentStore)(nil)

func (m *MemoryPriceZoneAssignmentStore) Find(code string) (*PriceZoneAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneAssignmentStore) Save(item *PriceZoneAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneAssignmentStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneAssignmentStore) List() []*PriceZoneAssignment {
	out := []*PriceZoneAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneAssignmentStore() PriceZoneAssignmentStore {
	return &MemoryPriceZoneAssignmentStore{Items: map[string]*PriceZoneAssignment{}, Order: []string{}}
}

// CachedPriceZoneAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneAssignmentStore struct {
	Inner  PriceZoneAssignmentStore
	Cache  *cache.TTLCache[*PriceZoneAssignment]
	Hits   int
	Misses int
}

var _ PriceZoneAssignmentStore = (*CachedPriceZoneAssignmentStore)(nil)

func (c *CachedPriceZoneAssignmentStore) Find(code string) (*PriceZoneAssignment, bool) {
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

func (c *CachedPriceZoneAssignmentStore) Save(item *PriceZoneAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneAssignmentStore) List() []*PriceZoneAssignment {
	return c.Inner.List()
}

func NewCachedPriceZoneAssignmentStore(inner PriceZoneAssignmentStore, ttl int, clockValue clock.Clock) PriceZoneAssignmentStore {
	return &CachedPriceZoneAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneAssignmentQuery selects price zone assignments. Empty fields match all.
type PriceZoneAssignmentQuery struct {
	Source   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PriceZoneAssignmentQuery) Matches(item *PriceZoneAssignment) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneAssignmentQuery) Apply(items []*PriceZoneAssignment) []*PriceZoneAssignment {
	matched := collections.Filter(items, func(candidate *PriceZoneAssignment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneAssignments(store PriceZoneAssignmentStore, query *PriceZoneAssignmentQuery) []*PriceZoneAssignment {
	return query.Apply(store.List())
}

// PriceZoneAssignmentAdjuster is one step of the price zone assignment calculation.
type PriceZoneAssignmentAdjuster interface {
	Describe() string
	Adjust(item *PriceZoneAssignment, value float64) float64
}

type MinimumPriceZoneAssignmentAdjuster struct {
	Minimum float64
}

var _ PriceZoneAssignmentAdjuster = (*MinimumPriceZoneAssignmentAdjuster)(nil)

func (m *MinimumPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneAssignmentAdjuster) Adjust(item *PriceZoneAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPriceZoneAssignmentAdjuster struct {
	Step float64
}

var _ PriceZoneAssignmentAdjuster = (*RoundingPriceZoneAssignmentAdjuster)(nil)

func (r *RoundingPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneAssignmentAdjuster) Adjust(item *PriceZoneAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPriceZoneAssignmentAdjuster struct {
	Percent float64
}

var _ PriceZoneAssignmentAdjuster = (*PercentPriceZoneAssignmentAdjuster)(nil)

func (p *PercentPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneAssignmentAdjuster) Adjust(item *PriceZoneAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourcePriceZoneAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneAssignmentAdjuster = (*SourcePriceZoneAssignmentAdjuster)(nil)

func (s *SourcePriceZoneAssignmentAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePriceZoneAssignmentAdjuster) Adjust(item *PriceZoneAssignment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PriceZoneAssignmentEngine runs the price zone assignment steps in order and keeps a trace of each.
type PriceZoneAssignmentEngine struct {
	Steps   []PriceZoneAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneAssignmentEngine) Compute(item *PriceZoneAssignment) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneAssignmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneAssignmentEngine) EvaluateAll(items []*PriceZoneAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneAssignmentEngine() *PriceZoneAssignmentEngine {
	return &PriceZoneAssignmentEngine{
		Steps: []PriceZoneAssignmentAdjuster{
			&MinimumPriceZoneAssignmentAdjuster{Minimum: 9.7},
			&RoundingPriceZoneAssignmentAdjuster{Step: 0.25},
			&PercentPriceZoneAssignmentAdjuster{Percent: -18.3},
			&SourcePriceZoneAssignmentAdjuster{Factors: map[string]float64{"north": 1.14}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 42351.4,
	}
}

// PriceZoneAssignmentView how screens and exports show a price zone assignment.
type PriceZoneAssignmentView struct {
	CodeText    string
	LabelText   string
	TaxCode     string
	BatchSize   string
	CostText    string
	RatioText   string
	SourceText  string
	Revision    string
	ListPrice   string
	StatusLabel string
}

func ToPriceZoneAssignmentView(item *PriceZoneAssignment) *PriceZoneAssignmentView {
	return &PriceZoneAssignmentView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		TaxCode:     item.TaxCode,
		BatchSize:   strconv.Itoa(item.BatchSize),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SourceText:  item.Source,
		Revision:    strconv.Itoa(item.Revision),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneAssignmentViews(items []*PriceZoneAssignment) []*PriceZoneAssignmentView {
	views := []*PriceZoneAssignmentView{}
	for _, item := range items {
		views = append(views, ToPriceZoneAssignmentView(item))
	}
	return views
}

func SumPriceZoneAssignmentView(view *PriceZoneAssignmentView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedBatchSize) + parsedCost + parsedRatio, nil
}

// PriceZoneAssignmentDesk moves price zone assignments through their life cycle and keeps a journal of what
// it did.
type PriceZoneAssignmentDesk struct {
	Store     PriceZoneAssignmentStore
	Validator *PriceZoneAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneAssignmentEngine
}

func (p *PriceZoneAssignmentDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneAssignmentDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone assignment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneAssignmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PriceZoneAssignmentDesk) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone assignment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneAssignmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PriceZoneAssignmentDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone assignment %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneAssignmentDesk) ReviewStale(cutoff int) int {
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

func NewPriceZoneAssignmentDesk(store PriceZoneAssignmentStore, clockValue clock.Clock) *PriceZoneAssignmentDesk {
	return &PriceZoneAssignmentDesk{
		Store:     store,
		Validator: DefaultPriceZoneAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneAssignmentEngine(),
	}
}

// PriceZoneAssignmentBudgetFit counts how many amounts fit in a budget of 22846.0, in order.
func PriceZoneAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22846.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceZoneAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
