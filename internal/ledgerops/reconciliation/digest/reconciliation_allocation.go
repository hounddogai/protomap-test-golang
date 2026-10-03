package digest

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

// ReconciliationAllocationStatus where a reconciliation allocation is in its life cycle.
type ReconciliationAllocationStatus string

const (
	ReconciliationAllocationStatusProposed  ReconciliationAllocationStatus = "proposed"
	ReconciliationAllocationStatusApproved  ReconciliationAllocationStatus = "approved"
	ReconciliationAllocationStatusRejected  ReconciliationAllocationStatus = "rejected"
	ReconciliationAllocationStatusWithdrawn ReconciliationAllocationStatus = "withdrawn"
)

// ReconciliationAllocation is one reconciliation allocation, with what the planners need to act on it.
type ReconciliationAllocation struct {
	Code        string
	Name        string
	WindowDays  int
	Description string
	Notes       string
	Status      ReconciliationAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationAllocation) IsTerminal() bool {
	switch r.Status {
	case ReconciliationAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationAllocation) CanMoveTo(next ReconciliationAllocationStatus) bool {
	switch r.Status {
	case ReconciliationAllocationStatusProposed:
		return next == ReconciliationAllocationStatusWithdrawn
	case ReconciliationAllocationStatusApproved:
		switch next {
		case ReconciliationAllocationStatusRejected, ReconciliationAllocationStatusWithdrawn:
			return true
		}
		return false
	case ReconciliationAllocationStatusRejected:
		switch next {
		case ReconciliationAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationAllocation) MoveTo(next ReconciliationAllocationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation allocation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationAllocation) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation allocation", r.Code)
}

func (r *ReconciliationAllocation) MeasuredValue() float64 {
	return float64(r.WindowDays)
}

func (r *ReconciliationAllocation) Copy() *ReconciliationAllocation {
	return &ReconciliationAllocation{
		Code:        r.Code,
		Name:        r.Name,
		WindowDays:  r.WindowDays,
		Description: r.Description,
		Notes:       r.Notes,
		Status:      r.Status,
	}
}

func (r *ReconciliationAllocation) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationAllocation starts a reconciliation allocation in status proposed.
func NewReconciliationAllocation(code string, name string) *ReconciliationAllocation {
	return &ReconciliationAllocation{
		Code:        code,
		Name:        name,
		WindowDays:  0,
		Description: "",
		Notes:       "",
		Status:      ReconciliationAllocationStatusProposed,
	}
}

// ReconciliationAllocationRule is a rule a reconciliation allocation must pass. Check returns its problems,
// or none.
type ReconciliationAllocationRule interface {
	Check(item *ReconciliationAllocation) []string
}

type ReconciliationAllocationRequiredNameRule struct {
	Message string
}

var _ ReconciliationAllocationRule = (*ReconciliationAllocationRequiredNameRule)(nil)

func (r *ReconciliationAllocationRequiredNameRule) Check(item *ReconciliationAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationAllocationNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationAllocationRule = (*ReconciliationAllocationNameLengthRule)(nil)

func (r *ReconciliationAllocationNameLengthRule) Check(item *ReconciliationAllocation) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAllocationDescriptionLengthRule struct {
	MaxLength int
}

var _ ReconciliationAllocationRule = (*ReconciliationAllocationDescriptionLengthRule)(nil)

func (r *ReconciliationAllocationDescriptionLengthRule) Check(item *ReconciliationAllocation) []string {
	size := len(item.Description)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAllocationNotesLengthRule struct {
	MaxLength int
}

var _ ReconciliationAllocationRule = (*ReconciliationAllocationNotesLengthRule)(nil)

func (r *ReconciliationAllocationNotesLengthRule) Check(item *ReconciliationAllocation) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationAllocationCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationAllocationRule = (*ReconciliationAllocationCodePrefixRule)(nil)

func (r *ReconciliationAllocationCodePrefixRule) Check(item *ReconciliationAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// ReconciliationAllocationValidator runs every rule of a reconciliation allocation.
type ReconciliationAllocationValidator struct {
	Rules []ReconciliationAllocationRule
}

func (r *ReconciliationAllocationValidator) Validate(item *ReconciliationAllocation) []string {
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

func (r *ReconciliationAllocationValidator) RequireValid(item *ReconciliationAllocation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationAllocationValidator) ValidateAll(items []*ReconciliationAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationAllocationValidator() *ReconciliationAllocationValidator {
	return &ReconciliationAllocationValidator{
		Rules: []ReconciliationAllocationRule{
			&ReconciliationAllocationRequiredNameRule{Message: "reconciliation allocation needs this field"},
			&ReconciliationAllocationNameLengthRule{MaxLength: 64},
			&ReconciliationAllocationDescriptionLengthRule{MaxLength: 120},
			&ReconciliationAllocationNotesLengthRule{MaxLength: 64},
			&ReconciliationAllocationCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ReconciliationAllocationStore keeps reconciliation allocations by code.
type ReconciliationAllocationStore interface {
	Find(code string) (*ReconciliationAllocation, bool)
	Save(item *ReconciliationAllocation)
	Remove(code string) bool
	List() []*ReconciliationAllocation
}

// MemoryReconciliationAllocationStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationAllocationStore struct {
	Items map[string]*ReconciliationAllocation
	Order []string
}

var _ ReconciliationAllocationStore = (*MemoryReconciliationAllocationStore)(nil)

func (m *MemoryReconciliationAllocationStore) Find(code string) (*ReconciliationAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationAllocationStore) Save(item *ReconciliationAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationAllocationStore) Remove(code string) bool {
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

func (m *MemoryReconciliationAllocationStore) List() []*ReconciliationAllocation {
	out := []*ReconciliationAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationAllocationStore() ReconciliationAllocationStore {
	return &MemoryReconciliationAllocationStore{
		Items: map[string]*ReconciliationAllocation{},
		Order: []string{},
	}
}

// CachedReconciliationAllocationStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationAllocationStore struct {
	Inner  ReconciliationAllocationStore
	Cache  *cache.TTLCache[*ReconciliationAllocation]
	Hits   int
	Misses int
}

var _ ReconciliationAllocationStore = (*CachedReconciliationAllocationStore)(nil)

func (c *CachedReconciliationAllocationStore) Find(code string) (*ReconciliationAllocation, bool) {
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

func (c *CachedReconciliationAllocationStore) Save(item *ReconciliationAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationAllocationStore) List() []*ReconciliationAllocation {
	return c.Inner.List()
}

func NewCachedReconciliationAllocationStore(inner ReconciliationAllocationStore, ttl int, clockValue clock.Clock) ReconciliationAllocationStore {
	return &CachedReconciliationAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationAllocationQuery selects reconciliation allocations. Empty fields match all.
type ReconciliationAllocationQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *ReconciliationAllocationQuery) Matches(item *ReconciliationAllocation) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationAllocationQuery) Apply(items []*ReconciliationAllocation) []*ReconciliationAllocation {
	matched := collections.Filter(items, func(candidate *ReconciliationAllocation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationAllocations(store ReconciliationAllocationStore, query *ReconciliationAllocationQuery) []*ReconciliationAllocation {
	return query.Apply(store.List())
}

// ReconciliationAllocationFactor is one step of the reconciliation allocation calculation.
type ReconciliationAllocationFactor interface {
	Describe() string
	Adjust(item *ReconciliationAllocation, value float64) float64
}

type TieredReconciliationAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationAllocationFactor = (*TieredReconciliationAllocationAdjuster)(nil)

func (traa *TieredReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(traa.Bounds))
}

func (traa *TieredReconciliationAllocationAdjuster) Adjust(item *ReconciliationAllocation, value float64) float64 {
	for index := range len(traa.Bounds) {
		if value <= traa.Bounds[index] && index < len(traa.Rates) {
			return value * traa.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationAllocationAdjuster struct {
	Step float64
}

var _ ReconciliationAllocationFactor = (*RoundingReconciliationAllocationAdjuster)(nil)

func (r *RoundingReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationAllocationAdjuster) Adjust(item *ReconciliationAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedReconciliationAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationAllocationFactor = (*FlaggedReconciliationAllocationAdjuster)(nil)

func (f *FlaggedReconciliationAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationAllocationAdjuster) Adjust(item *ReconciliationAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ReconciliationAllocationEngine runs the reconciliation allocation steps in order and keeps a trace of each.
type ReconciliationAllocationEngine struct {
	Steps   []ReconciliationAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationAllocationEngine) Compute(item *ReconciliationAllocation) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationAllocationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationAllocationEngine) EvaluateAll(items []*ReconciliationAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultReconciliationAllocationEngine(flagsValue *flags.Registry) *ReconciliationAllocationEngine {
	return &ReconciliationAllocationEngine{
		Steps: []ReconciliationAllocationFactor{
			&TieredReconciliationAllocationAdjuster{
				Bounds: []float64{4868.0, 9645.0},
				Rates:  []float64{1.0, 0.91},
			},
			&RoundingReconciliationAllocationAdjuster{Step: 0.1},
			&FlaggedReconciliationAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-allocation-adaptive",
				Percent: 5.6,
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 58538.7,
	}
}

// ReconciliationAllocationView how screens and exports show a reconciliation allocation.
type ReconciliationAllocationView struct {
	CodeText    string
	Name        string
	WindowDays  string
	Description string
	NotesText   string
	StatusLabel string
}

func ToReconciliationAllocationView(item *ReconciliationAllocation) *ReconciliationAllocationView {
	return &ReconciliationAllocationView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        text.Truncate(item.Name, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Description: item.Description,
		NotesText:   text.Truncate(item.Notes, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationAllocationViews(items []*ReconciliationAllocation) []*ReconciliationAllocationView {
	views := []*ReconciliationAllocationView{}
	for _, item := range items {
		views = append(views, ToReconciliationAllocationView(item))
	}
	return views
}

func SumReconciliationAllocationView(view *ReconciliationAllocationView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// ReconciliationAllocationCoordinator moves reconciliation allocations through their life cycle and keeps a
// journal of what it did.
type ReconciliationAllocationCoordinator struct {
	Store     ReconciliationAllocationStore
	Validator *ReconciliationAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationAllocationEngine
}

func (r *ReconciliationAllocationCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationAllocationCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation allocation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *ReconciliationAllocationCoordinator) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation allocation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *ReconciliationAllocationCoordinator) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation allocation %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationAllocationCoordinator) Scan(cutoff int) int {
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

func NewReconciliationAllocationCoordinator(store ReconciliationAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *ReconciliationAllocationCoordinator {
	return &ReconciliationAllocationCoordinator{
		Store:     store,
		Validator: DefaultReconciliationAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationAllocationEngine(flagsValue),
	}
}

func ReconciliationAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeReconciliationAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ReconciliationAllocationBudgetFit counts how many amounts fit in a budget of 90727.0, in order.
func ReconciliationAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90727.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
