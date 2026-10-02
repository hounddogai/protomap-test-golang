// Package plan holds the reconciliation plan records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationPlanStatus where a reconciliation plan is in its life cycle.
type ReconciliationPlanStatus string

const (
	ReconciliationPlanStatusProposed  ReconciliationPlanStatus = "proposed"
	ReconciliationPlanStatusApproved  ReconciliationPlanStatus = "approved"
	ReconciliationPlanStatusRejected  ReconciliationPlanStatus = "rejected"
	ReconciliationPlanStatusWithdrawn ReconciliationPlanStatus = "withdrawn"
)

// ReconciliationPlan is a reconciliation plan as the reconciliation team keeps it.
type ReconciliationPlan struct {
	Code     string
	Label    string
	Reviewer string
	Rate     float64
	PackSize int
	Name     string
	Discount float64
	Channel  string
	Budget   float64
	Status   ReconciliationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationPlan) IsTerminal() bool {
	switch r.Status {
	case ReconciliationPlanStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationPlan) CanMoveTo(next ReconciliationPlanStatus) bool {
	switch r.Status {
	case ReconciliationPlanStatusProposed:
		return next == ReconciliationPlanStatusApproved || next == ReconciliationPlanStatusRejected
	case ReconciliationPlanStatusApproved:
		switch next {
		case ReconciliationPlanStatusWithdrawn:
			return true
		}
		return false
	case ReconciliationPlanStatusRejected:
		switch next {
		case ReconciliationPlanStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationPlan) MoveTo(next ReconciliationPlanStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation plan %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationPlan) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *ReconciliationPlan) AdjustedTotal() float64 {
	return math.Round((r.Budget+float64(r.PackSize))*100) / 100
}

func (r *ReconciliationPlan) Copy() *ReconciliationPlan {
	return &ReconciliationPlan{
		Code:     r.Code,
		Label:    r.Label,
		Reviewer: r.Reviewer,
		Rate:     r.Rate,
		PackSize: r.PackSize,
		Name:     r.Name,
		Discount: r.Discount,
		Channel:  r.Channel,
		Budget:   r.Budget,
		Status:   r.Status,
	}
}

func (r *ReconciliationPlan) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewReconciliationPlan starts a reconciliation plan in status proposed.
func NewReconciliationPlan(code string, label string) *ReconciliationPlan {
	return &ReconciliationPlan{
		Code:     code,
		Label:    label,
		Reviewer: "",
		Rate:     0.0,
		PackSize: 0,
		Name:     "",
		Discount: 0.0,
		Channel:  "",
		Budget:   0.0,
		Status:   ReconciliationPlanStatusProposed,
	}
}

// ReconciliationPlanRule is a rule a reconciliation plan must pass. Check returns its problems, or none.
type ReconciliationPlanRule interface {
	Check(item *ReconciliationPlan) []string
}

type ReconciliationPlanCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationPlanRule = (*ReconciliationPlanCodeLengthRule)(nil)

func (r *ReconciliationPlanCodeLengthRule) Check(item *ReconciliationPlan) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationPlanCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationPlanRule = (*ReconciliationPlanCodePrefixRule)(nil)

func (r *ReconciliationPlanCodePrefixRule) Check(item *ReconciliationPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type ReconciliationPlanNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationPlanRule = (*ReconciliationPlanNameLengthRule)(nil)

func (r *ReconciliationPlanNameLengthRule) Check(item *ReconciliationPlan) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationPlanRequiredCodeRule struct {
	Message string
}

var _ ReconciliationPlanRule = (*ReconciliationPlanRequiredCodeRule)(nil)

func (r *ReconciliationPlanRequiredCodeRule) Check(item *ReconciliationPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationPlanRequiredLabelRule struct {
	Message string
}

var _ ReconciliationPlanRule = (*ReconciliationPlanRequiredLabelRule)(nil)

func (r *ReconciliationPlanRequiredLabelRule) Check(item *ReconciliationPlan) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationPlanValidator runs every rule of a reconciliation plan.
type ReconciliationPlanValidator struct {
	Rules []ReconciliationPlanRule
}

func (r *ReconciliationPlanValidator) Validate(item *ReconciliationPlan) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationPlanValidator) RequireValid(item *ReconciliationPlan) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationPlanValidator) ValidateAll(items []*ReconciliationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationPlanValidator() *ReconciliationPlanValidator {
	return &ReconciliationPlanValidator{
		Rules: []ReconciliationPlanRule{
			&ReconciliationPlanCodeLengthRule{MaxLength: 120},
			&ReconciliationPlanCodePrefixRule{Prefix: "ACM"},
			&ReconciliationPlanNameLengthRule{MaxLength: 64},
			&ReconciliationPlanRequiredCodeRule{Message: "reconciliation plan needs this field"},
			&ReconciliationPlanRequiredLabelRule{Message: "reconciliation plan needs this field"},
		},
	}
}

// ReconciliationPlanStore keeps reconciliation plans by code.
type ReconciliationPlanStore interface {
	Find(code string) (*ReconciliationPlan, bool)
	Save(item *ReconciliationPlan)
	Remove(code string) bool
	List() []*ReconciliationPlan
}

// MemoryReconciliationPlanStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationPlanStore struct {
	Items map[string]*ReconciliationPlan
	Order []string
}

var _ ReconciliationPlanStore = (*MemoryReconciliationPlanStore)(nil)

func (m *MemoryReconciliationPlanStore) Find(code string) (*ReconciliationPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationPlanStore) Save(item *ReconciliationPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationPlanStore) Remove(code string) bool {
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

func (m *MemoryReconciliationPlanStore) List() []*ReconciliationPlan {
	out := []*ReconciliationPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationPlanStore() ReconciliationPlanStore {
	return &MemoryReconciliationPlanStore{Items: map[string]*ReconciliationPlan{}, Order: []string{}}
}

// CachedReconciliationPlanStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationPlanStore struct {
	Inner  ReconciliationPlanStore
	Cache  *cache.TTLCache[*ReconciliationPlan]
	Hits   int
	Misses int
}

var _ ReconciliationPlanStore = (*CachedReconciliationPlanStore)(nil)

func (c *CachedReconciliationPlanStore) Find(code string) (*ReconciliationPlan, bool) {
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

func (c *CachedReconciliationPlanStore) Save(item *ReconciliationPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationPlanStore) List() []*ReconciliationPlan {
	return c.Inner.List()
}

func NewCachedReconciliationPlanStore(inner ReconciliationPlanStore, ttl int, clockValue clock.Clock) ReconciliationPlanStore {
	return &CachedReconciliationPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationPlan](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationPlanQuery selects reconciliation plans. Empty fields match all.
type ReconciliationPlanQuery struct {
	Channel  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *ReconciliationPlanQuery) Matches(item *ReconciliationPlan) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationPlanQuery) Apply(items []*ReconciliationPlan) []*ReconciliationPlan {
	matched := collections.Filter(items, func(candidate *ReconciliationPlan) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationPlans(store ReconciliationPlanStore, query *ReconciliationPlanQuery) []*ReconciliationPlan {
	return query.Apply(store.List())
}

// ReconciliationPlanAdjuster is one step of the reconciliation plan calculation.
type ReconciliationPlanAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationPlan, value float64) float64
}

type ReconciliationPlanRateOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationPlanAdjuster = (*ReconciliationPlanRateOffsetAdjuster)(nil)

func (r *ReconciliationPlanRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", r.Weight)
}

func (r *ReconciliationPlanRateOffsetAdjuster) Adjust(item *ReconciliationPlan, value float64) float64 {
	return value + item.Rate*r.Weight
}

type ChannelReconciliationPlanAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationPlanAdjuster = (*ChannelReconciliationPlanAdjuster)(nil)

func (c *ChannelReconciliationPlanAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelReconciliationPlanAdjuster) Adjust(item *ReconciliationPlan, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumReconciliationPlanAdjuster struct {
	Minimum float64
}

var _ ReconciliationPlanAdjuster = (*MinimumReconciliationPlanAdjuster)(nil)

func (m *MinimumReconciliationPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationPlanAdjuster) Adjust(item *ReconciliationPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapReconciliationPlanAdjuster struct {
	Cap float64
}

var _ ReconciliationPlanAdjuster = (*CapReconciliationPlanAdjuster)(nil)

func (c *CapReconciliationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationPlanAdjuster) Adjust(item *ReconciliationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type TieredReconciliationPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationPlanAdjuster = (*TieredReconciliationPlanAdjuster)(nil)

func (trpa *TieredReconciliationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpa.Bounds))
}

func (trpa *TieredReconciliationPlanAdjuster) Adjust(item *ReconciliationPlan, value float64) float64 {
	for index := range len(trpa.Bounds) {
		if value <= trpa.Bounds[index] && index < len(trpa.Rates) {
			return value * trpa.Rates[index]
		}
	}
	return value
}

// ReconciliationPlanEngine runs the reconciliation plan steps in order and keeps a trace of each.
type ReconciliationPlanEngine struct {
	Steps   []ReconciliationPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationPlanEngine) Price(item *ReconciliationPlan) float64 {
	current := item.AdjustedTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationPlanEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationPlanEngine) EvaluateAll(items []*ReconciliationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationPlanEngine() *ReconciliationPlanEngine {
	return &ReconciliationPlanEngine{
		Steps: []ReconciliationPlanAdjuster{
			&ReconciliationPlanRateOffsetAdjuster{Weight: 0.64},
			&ChannelReconciliationPlanAdjuster{Factors: map[string]float64{"west": 0.83}},
			&MinimumReconciliationPlanAdjuster{Minimum: 21.1},
			&CapReconciliationPlanAdjuster{Cap: 9581.0},
			&TieredReconciliationPlanAdjuster{Bounds: []float64{2371.0, 8036.0}, Rates: []float64{0.84, 0.86}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 57540.0,
	}
}

// ReconciliationPlanView how screens and exports show a reconciliation plan.
type ReconciliationPlanView struct {
	CodeText     string
	Label        string
	ReviewerText string
	Rate         string
	PackSizeText string
	Name         string
	Discount     string
	Channel      string
	BudgetText   string
	StatusLabel  string
}

func ToReconciliationPlanView(item *ReconciliationPlan) *ReconciliationPlanView {
	return &ReconciliationPlanView{
		CodeText:     text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 64),
		ReviewerText: item.Reviewer,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		Name:         item.Name,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Channel:      item.Channel,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationPlanViews(items []*ReconciliationPlan) []*ReconciliationPlanView {
	views := []*ReconciliationPlanView{}
	for _, item := range items {
		views = append(views, ToReconciliationPlanView(item))
	}
	return views
}

func SumReconciliationPlanView(view *ReconciliationPlanView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedRate + float64(parsedPackSize) + parsedDiscount, nil
}

// ReconciliationPlanWorkflow moves reconciliation plans through their life cycle and keeps a journal of what
// it did.
type ReconciliationPlanWorkflow struct {
	Store     ReconciliationPlanStore
	Validator *ReconciliationPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationPlanEngine
}

func (r *ReconciliationPlanWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationPlanWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation plan %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationPlanStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *ReconciliationPlanWorkflow) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation plan %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationPlanStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *ReconciliationPlanWorkflow) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation plan %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationPlanWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationPlanWorkflow(store ReconciliationPlanStore, clockValue clock.Clock) *ReconciliationPlanWorkflow {
	return &ReconciliationPlanWorkflow{
		Store:     store,
		Validator: DefaultReconciliationPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationPlanEngine(),
	}
}

func ReconciliationPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func ReconciliationPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ReconciliationPlanBudgetFit counts how many amounts fit in a budget of 97569.0, in order.
func ReconciliationPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97569.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
