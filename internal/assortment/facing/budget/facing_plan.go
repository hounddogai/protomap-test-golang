package budget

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

// FacingPlanStatus where a facing plan is in its life cycle.
type FacingPlanStatus string

const (
	FacingPlanStatusIdle     FacingPlanStatus = "idle"
	FacingPlanStatusWarming  FacingPlanStatus = "warming"
	FacingPlanStatusReady    FacingPlanStatus = "ready"
	FacingPlanStatusDraining FacingPlanStatus = "draining"
	FacingPlanStatusStopped  FacingPlanStatus = "stopped"
)

// FacingPlan is a facing plan as the facing team keeps it.
type FacingPlan struct {
	Code            string
	Label           string
	Attributes      map[string]string
	Region          string
	TaxCode         string
	DurationMinutes int
	Channel         string
	Brand           string
	Status          FacingPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingPlan) IsTerminal() bool {
	switch f.Status {
	case FacingPlanStatusStopped:
		return true
	}
	return false
}

func (f *FacingPlan) CanMoveTo(next FacingPlanStatus) bool {
	switch f.Status {
	case FacingPlanStatusIdle:
		switch next {
		case FacingPlanStatusWarming:
			return true
		}
		return false
	case FacingPlanStatusWarming:
		switch next {
		case FacingPlanStatusStopped:
			return true
		}
		return false
	case FacingPlanStatusReady:
		switch next {
		case FacingPlanStatusDraining, FacingPlanStatusStopped:
			return true
		}
		return false
	case FacingPlanStatusDraining:
		return next == FacingPlanStatusStopped
	}
	return false
}

func (f *FacingPlan) MoveTo(next FacingPlanStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing plan %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingPlan) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FacingPlan) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FacingPlan) MeasuredValue() float64 {
	return float64(f.DurationMinutes)
}

func (f *FacingPlan) Copy() *FacingPlan {
	return &FacingPlan{
		Code:            f.Code,
		Label:           f.Label,
		Attributes:      f.Attributes,
		Region:          f.Region,
		TaxCode:         f.TaxCode,
		DurationMinutes: f.DurationMinutes,
		Channel:         f.Channel,
		Brand:           f.Brand,
		Status:          f.Status,
	}
}

func (f *FacingPlan) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFacingPlan starts a facing plan in status idle.
func NewFacingPlan(code string, label string) *FacingPlan {
	return &FacingPlan{
		Code:            code,
		Label:           label,
		Attributes:      map[string]string{},
		Region:          "",
		TaxCode:         "",
		DurationMinutes: 0,
		Channel:         "",
		Brand:           "",
		Status:          FacingPlanStatusIdle,
	}
}

// FacingPlanRule is a rule a facing plan must pass. Check returns its problems, or none.
type FacingPlanRule interface {
	Check(item *FacingPlan) []string
}

type FacingPlanAllowedTaxCodeRule struct {
	Allowed []string
}

var _ FacingPlanRule = (*FacingPlanAllowedTaxCodeRule)(nil)

func (f *FacingPlanAllowedTaxCodeRule) Check(item *FacingPlan) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type FacingPlanRequiredTaxCodeRule struct {
	Message string
}

var _ FacingPlanRule = (*FacingPlanRequiredTaxCodeRule)(nil)

func (f *FacingPlanRequiredTaxCodeRule) Check(item *FacingPlan) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingPlanRequiredRegionRule struct {
	Message string
}

var _ FacingPlanRule = (*FacingPlanRequiredRegionRule)(nil)

func (f *FacingPlanRequiredRegionRule) Check(item *FacingPlan) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingPlanValidator runs every rule of a facing plan.
type FacingPlanValidator struct {
	Rules []FacingPlanRule
}

func (f *FacingPlanValidator) Validate(item *FacingPlan) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingPlanValidator) RequireValid(item *FacingPlan) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingPlanValidator) ValidateAll(items []*FacingPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingPlanValidator() *FacingPlanValidator {
	return &FacingPlanValidator{
		Rules: []FacingPlanRule{
			&FacingPlanAllowedTaxCodeRule{Allowed: []string{"legacy", "pending"}},
			&FacingPlanRequiredTaxCodeRule{Message: "facing plan needs a value"},
			&FacingPlanRequiredRegionRule{Message: "facing plan needs a value"},
		},
	}
}

// FacingPlanStore keeps facing plans by code.
type FacingPlanStore interface {
	Find(code string) (*FacingPlan, bool)
	Save(item *FacingPlan)
	Remove(code string) bool
	List() []*FacingPlan
}

// MemoryFacingPlanStore keeps records in memory, in the order they were first saved.
type MemoryFacingPlanStore struct {
	Items map[string]*FacingPlan
	Order []string
}

var _ FacingPlanStore = (*MemoryFacingPlanStore)(nil)

func (m *MemoryFacingPlanStore) Find(code string) (*FacingPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingPlanStore) Save(item *FacingPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingPlanStore) Remove(code string) bool {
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

func (m *MemoryFacingPlanStore) List() []*FacingPlan {
	out := []*FacingPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingPlanStore() FacingPlanStore {
	return &MemoryFacingPlanStore{Items: map[string]*FacingPlan{}, Order: []string{}}
}

// CachedFacingPlanStore serves reads from a short-lived cache in front of another store.
type CachedFacingPlanStore struct {
	Inner  FacingPlanStore
	Cache  *cache.TTLCache[*FacingPlan]
	Hits   int
	Misses int
}

var _ FacingPlanStore = (*CachedFacingPlanStore)(nil)

func (c *CachedFacingPlanStore) Find(code string) (*FacingPlan, bool) {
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

func (c *CachedFacingPlanStore) Save(item *FacingPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingPlanStore) List() []*FacingPlan {
	return c.Inner.List()
}

func NewCachedFacingPlanStore(inner FacingPlanStore, ttl int, clockValue clock.Clock) FacingPlanStore {
	return &CachedFacingPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingPlanQuery selects facing plans. Empty fields match all.
type FacingPlanQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (f *FacingPlanQuery) Matches(item *FacingPlan) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.DurationMinutes < f.MinDurationMinutes {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingPlanQuery) Apply(items []*FacingPlan) []*FacingPlan {
	matched := collections.Filter(items, func(candidate *FacingPlan) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingPlans(store FacingPlanStore, query *FacingPlanQuery) []*FacingPlan {
	return query.Apply(store.List())
}

// FacingPlanAdjuster is one step of the facing plan calculation.
type FacingPlanAdjuster interface {
	Describe() string
	Adjust(item *FacingPlan, value float64) float64
}

type CapFacingPlanAdjuster struct {
	Cap float64
}

var _ FacingPlanAdjuster = (*CapFacingPlanAdjuster)(nil)

func (c *CapFacingPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingPlanAdjuster) Adjust(item *FacingPlan, value float64) float64 {
	return min(value, c.Cap)
}

type FacingPlanDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ FacingPlanAdjuster = (*FacingPlanDurationMinutesOffsetAdjuster)(nil)

func (f *FacingPlanDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", f.Weight)
}

func (f *FacingPlanDurationMinutesOffsetAdjuster) Adjust(item *FacingPlan, value float64) float64 {
	return value + float64(item.DurationMinutes)*f.Weight
}

type FlaggedFacingPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingPlanAdjuster = (*FlaggedFacingPlanAdjuster)(nil)

func (f *FlaggedFacingPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingPlanAdjuster) Adjust(item *FacingPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFacingPlanAdjuster struct {
	Step float64
}

var _ FacingPlanAdjuster = (*RoundingFacingPlanAdjuster)(nil)

func (r *RoundingFacingPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingPlanAdjuster) Adjust(item *FacingPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFacingPlanAdjuster struct {
	Minimum float64
}

var _ FacingPlanAdjuster = (*MinimumFacingPlanAdjuster)(nil)

func (m *MinimumFacingPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingPlanAdjuster) Adjust(item *FacingPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FacingPlanEngine runs the facing plan steps in order and keeps a trace of each.
type FacingPlanEngine struct {
	Steps   []FacingPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingPlanEngine) Compute(item *FacingPlan) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingPlanEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingPlanEngine) EvaluateAll(items []*FacingPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingPlanEngine(flagsValue *flags.Registry) *FacingPlanEngine {
	return &FacingPlanEngine{
		Steps: []FacingPlanAdjuster{
			&CapFacingPlanAdjuster{Cap: 46680.0},
			&FacingPlanDurationMinutesOffsetAdjuster{Weight: 1.86},
			&FlaggedFacingPlanAdjuster{Flags: flagsValue, Flag: "facing-plan-batched", Percent: 6.8},
			&RoundingFacingPlanAdjuster{Step: 0.1},
			&MinimumFacingPlanAdjuster{Minimum: 34.5},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 7048.9,
	}
}

// FacingPlanView how screens and exports show a facing plan.
type FacingPlanView struct {
	CodeText        string
	LabelText       string
	RegionText      string
	TaxCode         string
	DurationMinutes string
	Channel         string
	Brand           string
	StatusLabel     string
}

func ToFacingPlanView(item *FacingPlan) *FacingPlanView {
	return &FacingPlanView{
		CodeText:        item.Code,
		LabelText:       item.Label,
		RegionText:      item.Region,
		TaxCode:         text.Truncate(item.TaxCode, 80),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Channel:         item.Channel,
		Brand:           item.Brand,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFacingPlanViews(items []*FacingPlan) []*FacingPlanView {
	views := []*FacingPlanView{}
	for _, item := range items {
		views = append(views, ToFacingPlanView(item))
	}
	return views
}

func SumFacingPlanView(view *FacingPlanView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

// FacingPlanManager moves facing plans through their life cycle and keeps a journal of what it did.
type FacingPlanManager struct {
	Store     FacingPlanStore
	Validator *FacingPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingPlanEngine
}

func (f *FacingPlanManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingPlanManager) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing plan %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingPlanStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FacingPlanManager) Complete(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing plan %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingPlanStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FacingPlanManager) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing plan %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingPlanManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingPlanManager(store FacingPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingPlanManager {
	return &FacingPlanManager{
		Store:     store,
		Validator: DefaultFacingPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingPlanEngine(flagsValue),
	}
}

func FacingPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func FacingPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FacingPlanBudgetFit counts how many amounts fit in a budget of 81942.0, in order.
func FacingPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81942.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
