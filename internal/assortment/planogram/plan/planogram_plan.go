// Package plan holds the planogram plan records of assortment's planogram work, and the rules, stores, and
// calculations around them.
package plan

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

// PlanogramPlanStatus where a planogram plan is in its life cycle.
type PlanogramPlanStatus string

const (
	PlanogramPlanStatusNew     PlanogramPlanStatus = "new"
	PlanogramPlanStatusQueued  PlanogramPlanStatus = "queued"
	PlanogramPlanStatusRunning PlanogramPlanStatus = "running"
	PlanogramPlanStatusDone    PlanogramPlanStatus = "done"
	PlanogramPlanStatusFailed  PlanogramPlanStatus = "failed"
)

// PlanogramPlan is the record of a planogram plan and its current status.
type PlanogramPlan struct {
	Code      string
	Label     string
	ListPrice float64
	Budget    float64
	StoreID   string
	UnitPrice float64
	Status    PlanogramPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramPlan) IsTerminal() bool {
	switch p.Status {
	case PlanogramPlanStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramPlan) CanMoveTo(next PlanogramPlanStatus) bool {
	switch p.Status {
	case PlanogramPlanStatusNew:
		switch next {
		case PlanogramPlanStatusQueued, PlanogramPlanStatusRunning:
			return true
		}
		return false
	case PlanogramPlanStatusQueued:
		switch next {
		case PlanogramPlanStatusDone:
			return true
		}
		return false
	case PlanogramPlanStatusRunning:
		return next == PlanogramPlanStatusDone || next == PlanogramPlanStatusFailed
	case PlanogramPlanStatusDone:
		return next == PlanogramPlanStatusFailed
	}
	return false
}

func (p *PlanogramPlan) MoveTo(next PlanogramPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramPlan) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PlanogramPlan) AdjustedTotal() float64 {
	return math.Round((p.Budget+p.ListPrice)*100) / 100
}

func (p *PlanogramPlan) Copy() *PlanogramPlan {
	return &PlanogramPlan{
		Code:      p.Code,
		Label:     p.Label,
		ListPrice: p.ListPrice,
		Budget:    p.Budget,
		StoreID:   p.StoreID,
		UnitPrice: p.UnitPrice,
		Status:    p.Status,
	}
}

func (p *PlanogramPlan) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPlanogramPlan starts a planogram plan in status new.
func NewPlanogramPlan(code string, label string) *PlanogramPlan {
	return &PlanogramPlan{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Budget:    0.0,
		StoreID:   "",
		UnitPrice: 0.0,
		Status:    PlanogramPlanStatusNew,
	}
}

// PlanogramPlanRule is a rule a planogram plan must pass. Check returns its problems, or none.
type PlanogramPlanRule interface {
	Check(item *PlanogramPlan) []string
}

type PlanogramPlanAllowedLabelRule struct {
	Allowed []string
}

var _ PlanogramPlanRule = (*PlanogramPlanAllowedLabelRule)(nil)

func (p *PlanogramPlanAllowedLabelRule) Check(item *PlanogramPlan) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type PlanogramPlanRequiredCodeRule struct {
	Message string
}

var _ PlanogramPlanRule = (*PlanogramPlanRequiredCodeRule)(nil)

func (p *PlanogramPlanRequiredCodeRule) Check(item *PlanogramPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramPlanCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramPlanRule = (*PlanogramPlanCodeLengthRule)(nil)

func (p *PlanogramPlanCodeLengthRule) Check(item *PlanogramPlan) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramPlanLabelLengthRule struct {
	MaxLength int
}

var _ PlanogramPlanRule = (*PlanogramPlanLabelLengthRule)(nil)

func (p *PlanogramPlanLabelLengthRule) Check(item *PlanogramPlan) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramPlanBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramPlanRule = (*PlanogramPlanBudgetRangeRule)(nil)

func (p *PlanogramPlanBudgetRangeRule) Check(item *PlanogramPlan) []string {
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

// PlanogramPlanValidator runs every rule of a planogram plan.
type PlanogramPlanValidator struct {
	Rules []PlanogramPlanRule
}

func (p *PlanogramPlanValidator) Validate(item *PlanogramPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramPlanValidator) RequireValid(item *PlanogramPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramPlanValidator) ValidateAll(items []*PlanogramPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramPlanValidator() *PlanogramPlanValidator {
	return &PlanogramPlanValidator{
		Rules: []PlanogramPlanRule{
			&PlanogramPlanAllowedLabelRule{Allowed: []string{"lenient", "capped"}},
			&PlanogramPlanRequiredCodeRule{Message: "planogram plan needs an entry"},
			&PlanogramPlanCodeLengthRule{MaxLength: 255},
			&PlanogramPlanLabelLengthRule{MaxLength: 120},
			&PlanogramPlanBudgetRangeRule{Min: 9.5, Max: 2484.9},
		},
	}
}

// PlanogramPlanStore keeps planogram plans by code.
type PlanogramPlanStore interface {
	Find(code string) (*PlanogramPlan, bool)
	Save(item *PlanogramPlan)
	Remove(code string) bool
	List() []*PlanogramPlan
}

// MemoryPlanogramPlanStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramPlanStore struct {
	Items map[string]*PlanogramPlan
	Order []string
}

var _ PlanogramPlanStore = (*MemoryPlanogramPlanStore)(nil)

func (m *MemoryPlanogramPlanStore) Find(code string) (*PlanogramPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramPlanStore) Save(item *PlanogramPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramPlanStore) Remove(code string) bool {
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

func (m *MemoryPlanogramPlanStore) List() []*PlanogramPlan {
	out := []*PlanogramPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramPlanStore() PlanogramPlanStore {
	return &MemoryPlanogramPlanStore{Items: map[string]*PlanogramPlan{}, Order: []string{}}
}

// CachedPlanogramPlanStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramPlanStore struct {
	Inner  PlanogramPlanStore
	Cache  *cache.TTLCache[*PlanogramPlan]
	Hits   int
	Misses int
}

var _ PlanogramPlanStore = (*CachedPlanogramPlanStore)(nil)

func (c *CachedPlanogramPlanStore) Find(code string) (*PlanogramPlan, bool) {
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

func (c *CachedPlanogramPlanStore) Save(item *PlanogramPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramPlanStore) List() []*PlanogramPlan {
	return c.Inner.List()
}

func NewCachedPlanogramPlanStore(inner PlanogramPlanStore, ttl int, clockValue clock.Clock) PlanogramPlanStore {
	return &CachedPlanogramPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramPlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramPlanQuery selects planogram plans. Empty fields match all.
type PlanogramPlanQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PlanogramPlanQuery) Matches(item *PlanogramPlan) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramPlanQuery) Apply(items []*PlanogramPlan) []*PlanogramPlan {
	matched := collections.Filter(items, func(candidate *PlanogramPlan) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramPlans(store PlanogramPlanStore, query *PlanogramPlanQuery) []*PlanogramPlan {
	return query.Apply(store.List())
}

// PlanogramPlanView how screens and exports show a planogram plan.
type PlanogramPlanView struct {
	Code        string
	LabelText   string
	ListPrice   string
	BudgetText  string
	StoreIDText string
	UnitPrice   string
	StatusLabel string
}

func ToPlanogramPlanView(item *PlanogramPlan) *PlanogramPlanView {
	return &PlanogramPlanView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 64),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StoreIDText: item.StoreID,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramPlanViews(items []*PlanogramPlan) []*PlanogramPlanView {
	views := []*PlanogramPlanView{}
	for _, item := range items {
		views = append(views, ToPlanogramPlanView(item))
	}
	return views
}

func SumPlanogramPlanView(view *PlanogramPlanView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedListPrice + parsedBudget + parsedUnitPrice, nil
}

// PlanogramPlanDesk moves planogram plans through their life cycle and keeps a journal of what it did.
type PlanogramPlanDesk struct {
	Store     PlanogramPlanStore
	Validator *PlanogramPlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PlanogramPlanDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramPlanDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram plan %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramPlanStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PlanogramPlanDesk) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram plan %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramPlanStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PlanogramPlanDesk) Audit(cutoff int) int {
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

func NewPlanogramPlanDesk(store PlanogramPlanStore, clockValue clock.Clock) *PlanogramPlanDesk {
	return &PlanogramPlanDesk{
		Store:     store,
		Validator: DefaultPlanogramPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePlanogramPlan runs the default retry policy against a probe that succeeds late.
func ProbePlanogramPlan() int {
	policy := retry.DefaultPolicy("planogram-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PlanogramPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
