package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualProposalStatus where a accrual proposal is in its life cycle.
type AccrualProposalStatus string

const (
	AccrualProposalStatusDraft     AccrualProposalStatus = "draft"
	AccrualProposalStatusPending   AccrualProposalStatus = "pending"
	AccrualProposalStatusActive    AccrualProposalStatus = "active"
	AccrualProposalStatusSuspended AccrualProposalStatus = "suspended"
	AccrualProposalStatusClosed    AccrualProposalStatus = "closed"
)

// AccrualProposal is a accrual proposal. Its code is unique within a tenant.
type AccrualProposal struct {
	Code         string
	Title        string
	UnitPrice    float64
	OwnerID      string
	Priority     int
	DiscountRate float64
	LeadTimeDays int
	Region       string
	Status       AccrualProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualProposal) IsTerminal() bool {
	switch a.Status {
	case AccrualProposalStatusClosed:
		return true
	}
	return false
}

func (a *AccrualProposal) CanMoveTo(next AccrualProposalStatus) bool {
	switch a.Status {
	case AccrualProposalStatusDraft:
		switch next {
		case AccrualProposalStatusPending, AccrualProposalStatusActive:
			return true
		}
		return false
	case AccrualProposalStatusPending:
		switch next {
		case AccrualProposalStatusActive:
			return true
		}
		return false
	case AccrualProposalStatusActive:
		switch next {
		case AccrualProposalStatusClosed:
			return true
		}
		return false
	case AccrualProposalStatusSuspended:
		switch next {
		case AccrualProposalStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualProposal) MoveTo(next AccrualProposalStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual proposal %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualProposal) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AccrualProposal) WeightedExposure() float64 {
	return math.Round((a.UnitPrice+float64(a.Priority))*100) / 100
}

func (a *AccrualProposal) Copy() *AccrualProposal {
	return &AccrualProposal{
		Code:         a.Code,
		Title:        a.Title,
		UnitPrice:    a.UnitPrice,
		OwnerID:      a.OwnerID,
		Priority:     a.Priority,
		DiscountRate: a.DiscountRate,
		LeadTimeDays: a.LeadTimeDays,
		Region:       a.Region,
		Status:       a.Status,
	}
}

func (a *AccrualProposal) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAccrualProposal starts a accrual proposal in status draft.
func NewAccrualProposal(code string, title string) *AccrualProposal {
	return &AccrualProposal{
		Code:         code,
		Title:        title,
		UnitPrice:    0.0,
		OwnerID:      "",
		Priority:     0,
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Region:       "",
		Status:       AccrualProposalStatusDraft,
	}
}

// AccrualProposalRule is a rule a accrual proposal must pass. Check returns its problems, or none.
type AccrualProposalRule interface {
	Check(item *AccrualProposal) []string
}

type AccrualProposalLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ AccrualProposalRule = (*AccrualProposalLeadTimeDaysRangeRule)(nil)

func (a *AccrualProposalLeadTimeDaysRangeRule) Check(item *AccrualProposal) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualProposalRequiredCodeRule struct {
	Message string
}

var _ AccrualProposalRule = (*AccrualProposalRequiredCodeRule)(nil)

func (a *AccrualProposalRequiredCodeRule) Check(item *AccrualProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualProposalPriorityRangeRule struct {
	Min int
	Max int
}

var _ AccrualProposalRule = (*AccrualProposalPriorityRangeRule)(nil)

func (a *AccrualProposalPriorityRangeRule) Check(item *AccrualProposal) []string {
	value := item.Priority
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualProposalAllowedRegionRule struct {
	Allowed []string
}

var _ AccrualProposalRule = (*AccrualProposalAllowedRegionRule)(nil)

func (a *AccrualProposalAllowedRegionRule) Check(item *AccrualProposal) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is blocked", item.Region)}
	}
	return []string{}
}

type AccrualProposalDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualProposalRule = (*AccrualProposalDiscountRateRangeRule)(nil)

func (a *AccrualProposalDiscountRateRangeRule) Check(item *AccrualProposal) []string {
	value := item.DiscountRate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualProposalValidator runs every rule of a accrual proposal.
type AccrualProposalValidator struct {
	Rules []AccrualProposalRule
}

func (a *AccrualProposalValidator) Validate(item *AccrualProposal) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualProposalValidator) RequireValid(item *AccrualProposal) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualProposalValidator) ValidateAll(items []*AccrualProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualProposalValidator() *AccrualProposalValidator {
	return &AccrualProposalValidator{
		Rules: []AccrualProposalRule{
			&AccrualProposalLeadTimeDaysRangeRule{Min: 64, Max: 3600},
			&AccrualProposalRequiredCodeRule{Message: "accrual proposal needs a value"},
			&AccrualProposalPriorityRangeRule{Min: 120, Max: 3600},
			&AccrualProposalAllowedRegionRule{Allowed: []string{"primary", "regional"}},
			&AccrualProposalDiscountRateRangeRule{Min: 8.2, Max: 445.4},
		},
	}
}

// AccrualProposalStore keeps accrual proposals by code.
type AccrualProposalStore interface {
	Find(code string) (*AccrualProposal, bool)
	Save(item *AccrualProposal)
	Remove(code string) bool
	List() []*AccrualProposal
}

// MemoryAccrualProposalStore keeps records in memory, in the order they were first saved.
type MemoryAccrualProposalStore struct {
	Items map[string]*AccrualProposal
	Order []string
}

var _ AccrualProposalStore = (*MemoryAccrualProposalStore)(nil)

func (m *MemoryAccrualProposalStore) Find(code string) (*AccrualProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualProposalStore) Save(item *AccrualProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualProposalStore) Remove(code string) bool {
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

func (m *MemoryAccrualProposalStore) List() []*AccrualProposal {
	out := []*AccrualProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualProposalStore() AccrualProposalStore {
	return &MemoryAccrualProposalStore{Items: map[string]*AccrualProposal{}, Order: []string{}}
}

// CachedAccrualProposalStore serves reads from a short-lived cache in front of another store.
type CachedAccrualProposalStore struct {
	Inner  AccrualProposalStore
	Cache  *cache.TTLCache[*AccrualProposal]
	Hits   int
	Misses int
}

var _ AccrualProposalStore = (*CachedAccrualProposalStore)(nil)

func (c *CachedAccrualProposalStore) Find(code string) (*AccrualProposal, bool) {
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

func (c *CachedAccrualProposalStore) Save(item *AccrualProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualProposalStore) List() []*AccrualProposal {
	return c.Inner.List()
}

func NewCachedAccrualProposalStore(inner AccrualProposalStore, ttl int, clockValue clock.Clock) AccrualProposalStore {
	return &CachedAccrualProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualProposalQuery selects accrual proposals. Empty fields match all.
type AccrualProposalQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (a *AccrualProposalQuery) Matches(item *AccrualProposal) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.DiscountRate < a.MinDiscountRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualProposalQuery) Apply(items []*AccrualProposal) []*AccrualProposal {
	matched := collections.Filter(items, func(candidate *AccrualProposal) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualProposals(store AccrualProposalStore, query *AccrualProposalQuery) []*AccrualProposal {
	return query.Apply(store.List())
}

// AccrualProposalModifier is one step of the accrual proposal calculation.
type AccrualProposalModifier interface {
	Describe() string
	Adjust(item *AccrualProposal, value float64) float64
}

type AccrualProposalPriorityOffsetAdjuster struct {
	Weight float64
}

var _ AccrualProposalModifier = (*AccrualProposalPriorityOffsetAdjuster)(nil)

func (a *AccrualProposalPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", a.Weight)
}

func (a *AccrualProposalPriorityOffsetAdjuster) Adjust(item *AccrualProposal, value float64) float64 {
	return value + float64(item.Priority)*a.Weight
}

type TieredAccrualProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualProposalModifier = (*TieredAccrualProposalAdjuster)(nil)

func (tapa *TieredAccrualProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tapa.Bounds))
}

func (tapa *TieredAccrualProposalAdjuster) Adjust(item *AccrualProposal, value float64) float64 {
	for index := range len(tapa.Bounds) {
		if value <= tapa.Bounds[index] && index < len(tapa.Rates) {
			return value * tapa.Rates[index]
		}
	}
	return value
}

type PercentAccrualProposalAdjuster struct {
	Percent float64
}

var _ AccrualProposalModifier = (*PercentAccrualProposalAdjuster)(nil)

func (p *PercentAccrualProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualProposalAdjuster) Adjust(item *AccrualProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAccrualProposalAdjuster struct {
	Cap float64
}

var _ AccrualProposalModifier = (*CapAccrualProposalAdjuster)(nil)

func (c *CapAccrualProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualProposalAdjuster) Adjust(item *AccrualProposal, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAccrualProposalAdjuster struct {
	Minimum float64
}

var _ AccrualProposalModifier = (*MinimumAccrualProposalAdjuster)(nil)

func (m *MinimumAccrualProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualProposalAdjuster) Adjust(item *AccrualProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AccrualProposalEngine runs the accrual proposal steps in order and keeps a trace of each.
type AccrualProposalEngine struct {
	Steps   []AccrualProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualProposalEngine) Compute(item *AccrualProposal) float64 {
	current := item.WeightedExposure()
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

func (a *AccrualProposalEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualProposalEngine) EvaluateAll(items []*AccrualProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualProposalEngine() *AccrualProposalEngine {
	return &AccrualProposalEngine{
		Steps: []AccrualProposalModifier{
			&AccrualProposalPriorityOffsetAdjuster{Weight: 1.92},
			&TieredAccrualProposalAdjuster{
				Bounds: []float64{745.0, 901.0, 1596.0, 2000.0},
				Rates:  []float64{1.19, 1.15, 1.18, 1.12},
			},
			&PercentAccrualProposalAdjuster{Percent: -2.0},
			&CapAccrualProposalAdjuster{Cap: 42509.0},
			&MinimumAccrualProposalAdjuster{Minimum: 34.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 26003.6,
	}
}

// AccrualProposalView how screens and exports show a accrual proposal.
type AccrualProposalView struct {
	CodeText         string
	Title            string
	UnitPrice        string
	OwnerIDText      string
	Priority         string
	DiscountRateText string
	LeadTimeDaysText string
	Region           string
	StatusLabel      string
}

func ToAccrualProposalView(item *AccrualProposal) *AccrualProposalView {
	return &AccrualProposalView{
		CodeText:         item.Code,
		Title:            text.Truncate(item.Title, 120),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		OwnerIDText:      item.OwnerID,
		Priority:         strconv.Itoa(item.Priority),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Region:           item.Region,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualProposalViews(items []*AccrualProposal) []*AccrualProposalView {
	views := []*AccrualProposalView{}
	for _, item := range items {
		views = append(views, ToAccrualProposalView(item))
	}
	return views
}

func SumAccrualProposalView(view *AccrualProposalView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedUnitPrice + float64(parsedPriority) + parsedDiscountRate, nil
}

// AccrualProposalManager moves accrual proposals through their life cycle and keeps a journal of what it did.
type AccrualProposalManager struct {
	Store     AccrualProposalStore
	Validator *AccrualProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualProposalEngine
}

func (a *AccrualProposalManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualProposalManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual proposal %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualProposalStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AccrualProposalManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual proposal %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualProposalStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AccrualProposalManager) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual proposal %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualProposalManager) ReviewStale(cutoff int) int {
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

func NewAccrualProposalManager(store AccrualProposalStore, clockValue clock.Clock) *AccrualProposalManager {
	return &AccrualProposalManager{
		Store:     store,
		Validator: DefaultAccrualProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualProposalEngine(),
	}
}

// AccrualProposalBudgetFit counts how many amounts fit in a budget of 99500.0, in order.
func AccrualProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99500.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeAccrualProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAccrualProposal runs the default retry policy against a probe that succeeds late.
func ProbeAccrualProposal() int {
	policy := retry.DefaultPolicy("accrual-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
