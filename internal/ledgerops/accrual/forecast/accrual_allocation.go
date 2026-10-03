package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualAllocationStatus where a accrual allocation is in its life cycle.
type AccrualAllocationStatus string

const (
	AccrualAllocationStatusIdle     AccrualAllocationStatus = "idle"
	AccrualAllocationStatusWarming  AccrualAllocationStatus = "warming"
	AccrualAllocationStatusReady    AccrualAllocationStatus = "ready"
	AccrualAllocationStatusDraining AccrualAllocationStatus = "draining"
	AccrualAllocationStatusStopped  AccrualAllocationStatus = "stopped"
)

// AccrualAllocation is the record of a accrual allocation and its current status.
type AccrualAllocation struct {
	Code       string
	Title      string
	Active     bool
	Archived   bool
	Notes      string
	Category   string
	Attributes map[string]string
	Visible    bool
	Summary    string
	Amount     float64
	Status     AccrualAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualAllocation) IsTerminal() bool {
	switch a.Status {
	case AccrualAllocationStatusStopped:
		return true
	}
	return false
}

func (a *AccrualAllocation) CanMoveTo(next AccrualAllocationStatus) bool {
	switch a.Status {
	case AccrualAllocationStatusIdle:
		return next == AccrualAllocationStatusStopped
	case AccrualAllocationStatusWarming:
		return next == AccrualAllocationStatusReady || next == AccrualAllocationStatusDraining
	case AccrualAllocationStatusReady:
		switch next {
		case AccrualAllocationStatusDraining:
			return true
		}
		return false
	case AccrualAllocationStatusDraining:
		switch next {
		case AccrualAllocationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualAllocation) MoveTo(next AccrualAllocationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual allocation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualAllocation) Label() string {
	return fmt.Sprintf("%v %v", "accrual allocation", a.Code)
}

func (a *AccrualAllocation) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AccrualAllocation) MeasuredValue() float64 {
	return a.Amount
}

func (a *AccrualAllocation) Copy() *AccrualAllocation {
	return &AccrualAllocation{
		Code:       a.Code,
		Title:      a.Title,
		Active:     a.Active,
		Archived:   a.Archived,
		Notes:      a.Notes,
		Category:   a.Category,
		Attributes: a.Attributes,
		Visible:    a.Visible,
		Summary:    a.Summary,
		Amount:     a.Amount,
		Status:     a.Status,
	}
}

func (a *AccrualAllocation) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAccrualAllocation starts a accrual allocation in status idle.
func NewAccrualAllocation(code string, title string) *AccrualAllocation {
	return &AccrualAllocation{
		Code:       code,
		Title:      title,
		Active:     false,
		Archived:   false,
		Notes:      "",
		Category:   "",
		Attributes: map[string]string{},
		Visible:    false,
		Summary:    "",
		Amount:     0.0,
		Status:     AccrualAllocationStatusIdle,
	}
}

// AccrualAllocationRule is a rule a accrual allocation must pass. Check returns its problems, or none.
type AccrualAllocationRule interface {
	Check(item *AccrualAllocation) []string
}

type AccrualAllocationRequiredCategoryRule struct {
	Message string
}

var _ AccrualAllocationRule = (*AccrualAllocationRequiredCategoryRule)(nil)

func (a *AccrualAllocationRequiredCategoryRule) Check(item *AccrualAllocation) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualAllocationAllowedCategoryRule struct {
	Allowed []string
}

var _ AccrualAllocationRule = (*AccrualAllocationAllowedCategoryRule)(nil)

func (a *AccrualAllocationAllowedCategoryRule) Check(item *AccrualAllocation) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is inconsistent", item.Category)}
	}
	return []string{}
}

type AccrualAllocationCategoryLengthRule struct {
	MaxLength int
}

var _ AccrualAllocationRule = (*AccrualAllocationCategoryLengthRule)(nil)

func (a *AccrualAllocationCategoryLengthRule) Check(item *AccrualAllocation) []string {
	size := len(item.Category)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualAllocationValidator runs every rule of a accrual allocation.
type AccrualAllocationValidator struct {
	Rules []AccrualAllocationRule
}

func (a *AccrualAllocationValidator) Validate(item *AccrualAllocation) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualAllocationValidator) RequireValid(item *AccrualAllocation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualAllocationValidator) ValidateAll(items []*AccrualAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualAllocationValidator() *AccrualAllocationValidator {
	return &AccrualAllocationValidator{
		Rules: []AccrualAllocationRule{
			&AccrualAllocationRequiredCategoryRule{Message: "accrual allocation needs a value"},
			&AccrualAllocationAllowedCategoryRule{Allowed: []string{"rolling", "scheduled"}},
			&AccrualAllocationCategoryLengthRule{MaxLength: 16},
		},
	}
}

// AccrualAllocationStore keeps accrual allocations by code.
type AccrualAllocationStore interface {
	Find(code string) (*AccrualAllocation, bool)
	Save(item *AccrualAllocation)
	Remove(code string) bool
	List() []*AccrualAllocation
}

// MemoryAccrualAllocationStore keeps records in memory, in the order they were first saved.
type MemoryAccrualAllocationStore struct {
	Items map[string]*AccrualAllocation
	Order []string
}

var _ AccrualAllocationStore = (*MemoryAccrualAllocationStore)(nil)

func (m *MemoryAccrualAllocationStore) Find(code string) (*AccrualAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualAllocationStore) Save(item *AccrualAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualAllocationStore) Remove(code string) bool {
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

func (m *MemoryAccrualAllocationStore) List() []*AccrualAllocation {
	out := []*AccrualAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualAllocationStore() AccrualAllocationStore {
	return &MemoryAccrualAllocationStore{Items: map[string]*AccrualAllocation{}, Order: []string{}}
}

// CachedAccrualAllocationStore serves reads from a short-lived cache in front of another store.
type CachedAccrualAllocationStore struct {
	Inner  AccrualAllocationStore
	Cache  *cache.TTLCache[*AccrualAllocation]
	Hits   int
	Misses int
}

var _ AccrualAllocationStore = (*CachedAccrualAllocationStore)(nil)

func (c *CachedAccrualAllocationStore) Find(code string) (*AccrualAllocation, bool) {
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

func (c *CachedAccrualAllocationStore) Save(item *AccrualAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualAllocationStore) List() []*AccrualAllocation {
	return c.Inner.List()
}

func NewCachedAccrualAllocationStore(inner AccrualAllocationStore, ttl int, clockValue clock.Clock) AccrualAllocationStore {
	return &CachedAccrualAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualAllocationQuery selects accrual allocations. Empty fields match all.
type AccrualAllocationQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AccrualAllocationQuery) Matches(item *AccrualAllocation) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualAllocationQuery) Apply(items []*AccrualAllocation) []*AccrualAllocation {
	matched := collections.Filter(items, func(candidate *AccrualAllocation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualAllocations(store AccrualAllocationStore, query *AccrualAllocationQuery) []*AccrualAllocation {
	return query.Apply(store.List())
}

// AccrualAllocationAdjuster is one step of the accrual allocation calculation.
type AccrualAllocationAdjuster interface {
	Describe() string
	Adjust(item *AccrualAllocation, value float64) float64
}

type CapAccrualAllocationAdjuster struct {
	Cap float64
}

var _ AccrualAllocationAdjuster = (*CapAccrualAllocationAdjuster)(nil)

func (c *CapAccrualAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualAllocationAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type AccrualAllocationAmountOffsetAdjuster struct {
	Weight float64
}

var _ AccrualAllocationAdjuster = (*AccrualAllocationAmountOffsetAdjuster)(nil)

func (a *AccrualAllocationAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", a.Weight)
}

func (a *AccrualAllocationAmountOffsetAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	return value + item.Amount*a.Weight
}

type TieredAccrualAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualAllocationAdjuster = (*TieredAccrualAllocationAdjuster)(nil)

func (taaa *TieredAccrualAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taaa.Bounds))
}

func (taaa *TieredAccrualAllocationAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	for index := range len(taaa.Bounds) {
		if value <= taaa.Bounds[index] && index < len(taaa.Rates) {
			return value * taaa.Rates[index]
		}
	}
	return value
}

type PercentAccrualAllocationAdjuster struct {
	Percent float64
}

var _ AccrualAllocationAdjuster = (*PercentAccrualAllocationAdjuster)(nil)

func (p *PercentAccrualAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualAllocationAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAccrualAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualAllocationAdjuster = (*FlaggedAccrualAllocationAdjuster)(nil)

func (f *FlaggedAccrualAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualAllocationAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryAccrualAllocationAdjuster struct {
	Factors map[string]float64
}

var _ AccrualAllocationAdjuster = (*CategoryAccrualAllocationAdjuster)(nil)

func (c *CategoryAccrualAllocationAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAccrualAllocationAdjuster) Adjust(item *AccrualAllocation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AccrualAllocationEngine runs the accrual allocation steps in order and keeps a trace of each.
type AccrualAllocationEngine struct {
	Steps   []AccrualAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualAllocationEngine) Evaluate(item *AccrualAllocation) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualAllocationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualAllocationEngine) EvaluateAll(items []*AccrualAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualAllocationEngine(flagsValue *flags.Registry) *AccrualAllocationEngine {
	return &AccrualAllocationEngine{
		Steps: []AccrualAllocationAdjuster{
			&CapAccrualAllocationAdjuster{Cap: 13071.0},
			&AccrualAllocationAmountOffsetAdjuster{Weight: 0.91},
			&TieredAccrualAllocationAdjuster{
				Bounds: []float64{2246.0, 5388.0, 7303.0, 7916.0},
				Rates:  []float64{0.9, 1.19, 0.92, 1.09},
			},
			&PercentAccrualAllocationAdjuster{Percent: 20.1},
			&FlaggedAccrualAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "accrual-allocation-adaptive",
				Percent: 4.6,
			},
			&CategoryAccrualAllocationAdjuster{Factors: map[string]float64{"retail": 0.79}},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 4845.7,
	}
}

// AccrualAllocationView how screens and exports show a accrual allocation.
type AccrualAllocationView struct {
	CodeText     string
	Title        string
	Active       string
	Archived     string
	Notes        string
	CategoryText string
	Visible      string
	Summary      string
	AmountText   string
	StatusLabel  string
}

func ToAccrualAllocationView(item *AccrualAllocation) *AccrualAllocationView {
	return &AccrualAllocationView{
		CodeText:     item.Code,
		Title:        item.Title,
		Active:       fmt.Sprintf("%v", item.Active),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Notes:        item.Notes,
		CategoryText: text.Truncate(item.Category, 80),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Summary:      text.Truncate(item.Summary, 120),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualAllocationViews(items []*AccrualAllocation) []*AccrualAllocationView {
	views := []*AccrualAllocationView{}
	for _, item := range items {
		views = append(views, ToAccrualAllocationView(item))
	}
	return views
}

func SumAccrualAllocationView(view *AccrualAllocationView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// AccrualAllocationManager moves accrual allocations through their life cycle and keeps a journal of what it
// did.
type AccrualAllocationManager struct {
	Store     AccrualAllocationStore
	Validator *AccrualAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualAllocationEngine
}

func (a *AccrualAllocationManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualAllocationManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual allocation %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualAllocationStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AccrualAllocationManager) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual allocation %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualAllocationStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AccrualAllocationManager) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual allocation %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualAllocationManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualAllocationManager(store AccrualAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualAllocationManager {
	return &AccrualAllocationManager{
		Store:     store,
		Validator: DefaultAccrualAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualAllocationEngine(flagsValue),
	}
}

// AccrualAllocationBudgetFit counts how many amounts fit in a budget of 30786.0, in order.
func AccrualAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30786.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AccrualAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AccrualAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func AccrualAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
