package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualFacingAssignmentStatus where a manual facing assignment is in its life cycle.
type ManualFacingAssignmentStatus string

const (
	ManualFacingAssignmentStatusPlanned    ManualFacingAssignmentStatus = "planned"
	ManualFacingAssignmentStatusScheduled  ManualFacingAssignmentStatus = "scheduled"
	ManualFacingAssignmentStatusInProgress ManualFacingAssignmentStatus = "in_progress"
	ManualFacingAssignmentStatusCompleted  ManualFacingAssignmentStatus = "completed"
	ManualFacingAssignmentStatusCancelled  ManualFacingAssignmentStatus = "cancelled"
)

// ManualFacingAssignment is a manual facing assignment. Its code is unique within a tenant.
type ManualFacingAssignment struct {
	Code      string
	Label     string
	CreatedAt int
	VendorID  string
	Quantity  int
	Sequence  int
	UnitPrice float64
	Status    ManualFacingAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualFacingAssignment) IsTerminal() bool {
	switch m.Status {
	case ManualFacingAssignmentStatusCancelled:
		return true
	}
	return false
}

func (m *ManualFacingAssignment) CanMoveTo(next ManualFacingAssignmentStatus) bool {
	switch m.Status {
	case ManualFacingAssignmentStatusPlanned:
		return next == ManualFacingAssignmentStatusScheduled || next == ManualFacingAssignmentStatusCancelled
	case ManualFacingAssignmentStatusScheduled:
		switch next {
		case ManualFacingAssignmentStatusCancelled:
			return true
		}
		return false
	case ManualFacingAssignmentStatusInProgress:
		switch next {
		case ManualFacingAssignmentStatusCompleted, ManualFacingAssignmentStatusCancelled:
			return true
		}
		return false
	case ManualFacingAssignmentStatusCompleted:
		switch next {
		case ManualFacingAssignmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *ManualFacingAssignment) MoveTo(next ManualFacingAssignmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual facing assignment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualFacingAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *ManualFacingAssignment) AdjustedValue() float64 {
	return math.Round(float64(m.Sequence)*float64(m.CreatedAt)*100) / 100
}

func (m *ManualFacingAssignment) Copy() *ManualFacingAssignment {
	return &ManualFacingAssignment{
		Code:      m.Code,
		Label:     m.Label,
		CreatedAt: m.CreatedAt,
		VendorID:  m.VendorID,
		Quantity:  m.Quantity,
		Sequence:  m.Sequence,
		UnitPrice: m.UnitPrice,
		Status:    m.Status,
	}
}

func (m *ManualFacingAssignment) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualFacingAssignment starts a manual facing assignment in status planned.
func NewManualFacingAssignment(code string, label string) *ManualFacingAssignment {
	return &ManualFacingAssignment{
		Code:      code,
		Label:     label,
		CreatedAt: 0,
		VendorID:  "",
		Quantity:  0,
		Sequence:  0,
		UnitPrice: 0.0,
		Status:    ManualFacingAssignmentStatusPlanned,
	}
}

// ManualFacingAssignmentRule is a rule a manual facing assignment must pass. Check returns its problems, or
// none.
type ManualFacingAssignmentRule interface {
	Check(item *ManualFacingAssignment) []string
}

type ManualFacingAssignmentRequiredVendorIDRule struct {
	Message string
}

var _ ManualFacingAssignmentRule = (*ManualFacingAssignmentRequiredVendorIDRule)(nil)

func (m *ManualFacingAssignmentRequiredVendorIDRule) Check(item *ManualFacingAssignment) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualFacingAssignmentCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualFacingAssignmentRule = (*ManualFacingAssignmentCreatedAtRangeRule)(nil)

func (m *ManualFacingAssignmentCreatedAtRangeRule) Check(item *ManualFacingAssignment) []string {
	value := item.CreatedAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualFacingAssignmentVendorIDLengthRule struct {
	MaxLength int
}

var _ ManualFacingAssignmentRule = (*ManualFacingAssignmentVendorIDLengthRule)(nil)

func (m *ManualFacingAssignmentVendorIDLengthRule) Check(item *ManualFacingAssignment) []string {
	size := len(item.VendorID)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualFacingAssignmentValidator runs every rule of a manual facing assignment.
type ManualFacingAssignmentValidator struct {
	Rules []ManualFacingAssignmentRule
}

func (m *ManualFacingAssignmentValidator) Validate(item *ManualFacingAssignment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualFacingAssignmentValidator) RequireValid(item *ManualFacingAssignment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualFacingAssignmentValidator) ValidateAll(items []*ManualFacingAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualFacingAssignmentValidator() *ManualFacingAssignmentValidator {
	return &ManualFacingAssignmentValidator{
		Rules: []ManualFacingAssignmentRule{
			&ManualFacingAssignmentRequiredVendorIDRule{Message: "manual facing assignment needs an entry"},
			&ManualFacingAssignmentCreatedAtRangeRule{Min: 64, Max: 255},
			&ManualFacingAssignmentVendorIDLengthRule{MaxLength: 86400},
		},
	}
}

// ManualFacingAssignmentStore keeps manual facing assignments by code.
type ManualFacingAssignmentStore interface {
	Find(code string) (*ManualFacingAssignment, bool)
	Save(item *ManualFacingAssignment)
	Remove(code string) bool
	List() []*ManualFacingAssignment
}

// MemoryManualFacingAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryManualFacingAssignmentStore struct {
	Items map[string]*ManualFacingAssignment
	Order []string
}

var _ ManualFacingAssignmentStore = (*MemoryManualFacingAssignmentStore)(nil)

func (m *MemoryManualFacingAssignmentStore) Find(code string) (*ManualFacingAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualFacingAssignmentStore) Save(item *ManualFacingAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualFacingAssignmentStore) Remove(code string) bool {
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

func (m *MemoryManualFacingAssignmentStore) List() []*ManualFacingAssignment {
	out := []*ManualFacingAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualFacingAssignmentStore() ManualFacingAssignmentStore {
	return &MemoryManualFacingAssignmentStore{Items: map[string]*ManualFacingAssignment{}, Order: []string{}}
}

// CachedManualFacingAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedManualFacingAssignmentStore struct {
	Inner  ManualFacingAssignmentStore
	Cache  *cache.TTLCache[*ManualFacingAssignment]
	Hits   int
	Misses int
}

var _ ManualFacingAssignmentStore = (*CachedManualFacingAssignmentStore)(nil)

func (c *CachedManualFacingAssignmentStore) Find(code string) (*ManualFacingAssignment, bool) {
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

func (c *CachedManualFacingAssignmentStore) Save(item *ManualFacingAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualFacingAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualFacingAssignmentStore) List() []*ManualFacingAssignment {
	return c.Inner.List()
}

func NewCachedManualFacingAssignmentStore(inner ManualFacingAssignmentStore, ttl int, clockValue clock.Clock) ManualFacingAssignmentStore {
	return &CachedManualFacingAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualFacingAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualFacingAssignmentQuery selects manual facing assignments. Empty fields match all.
type ManualFacingAssignmentQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (m *ManualFacingAssignmentQuery) Matches(item *ManualFacingAssignment) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Sequence < m.MinSequence {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualFacingAssignmentQuery) Apply(items []*ManualFacingAssignment) []*ManualFacingAssignment {
	matched := collections.Filter(items, func(candidate *ManualFacingAssignment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualFacingAssignments(store ManualFacingAssignmentStore, query *ManualFacingAssignmentQuery) []*ManualFacingAssignment {
	return query.Apply(store.List())
}

// ManualFacingAssignmentStep is one step of the manual facing assignment calculation.
type ManualFacingAssignmentStep interface {
	Describe() string
	Adjust(item *ManualFacingAssignment, value float64) float64
}

type MinimumManualFacingAssignmentAdjuster struct {
	Minimum float64
}

var _ ManualFacingAssignmentStep = (*MinimumManualFacingAssignmentAdjuster)(nil)

func (m *MinimumManualFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualFacingAssignmentAdjuster) Adjust(item *ManualFacingAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingManualFacingAssignmentAdjuster struct {
	Step float64
}

var _ ManualFacingAssignmentStep = (*RoundingManualFacingAssignmentAdjuster)(nil)

func (r *RoundingManualFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualFacingAssignmentAdjuster) Adjust(item *ManualFacingAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedManualFacingAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualFacingAssignmentStep = (*FlaggedManualFacingAssignmentAdjuster)(nil)

func (f *FlaggedManualFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualFacingAssignmentAdjuster) Adjust(item *ManualFacingAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualFacingAssignmentEngine runs the manual facing assignment steps in order and keeps a trace of each.
type ManualFacingAssignmentEngine struct {
	Steps   []ManualFacingAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualFacingAssignmentEngine) Compute(item *ManualFacingAssignment) float64 {
	current := item.AdjustedValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualFacingAssignmentEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualFacingAssignmentEngine) EvaluateAll(items []*ManualFacingAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualFacingAssignmentEngine(flagsValue *flags.Registry) *ManualFacingAssignmentEngine {
	return &ManualFacingAssignmentEngine{
		Steps: []ManualFacingAssignmentStep{
			&MinimumManualFacingAssignmentAdjuster{Minimum: 12.2},
			&RoundingManualFacingAssignmentAdjuster{Step: 0.5},
			&FlaggedManualFacingAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-facing-assignment-adaptive",
				Percent: -3.2,
			},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 4189.9,
	}
}

// ManualFacingAssignmentView how screens and exports show a manual facing assignment.
type ManualFacingAssignmentView struct {
	Code        string
	LabelText   string
	CreatedAt   string
	VendorID    string
	Quantity    string
	Sequence    string
	UnitPrice   string
	StatusLabel string
}

func ToManualFacingAssignmentView(item *ManualFacingAssignment) *ManualFacingAssignmentView {
	return &ManualFacingAssignmentView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 120),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		VendorID:    item.VendorID,
		Quantity:    strconv.Itoa(item.Quantity),
		Sequence:    strconv.Itoa(item.Sequence),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualFacingAssignmentViews(items []*ManualFacingAssignment) []*ManualFacingAssignmentView {
	views := []*ManualFacingAssignmentView{}
	for _, item := range items {
		views = append(views, ToManualFacingAssignmentView(item))
	}
	return views
}

func SumManualFacingAssignmentView(view *ManualFacingAssignmentView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedQuantity) + float64(parsedSequence), nil
}

// ManualFacingAssignmentWorkflow moves manual facing assignments through their life cycle and keeps a journal
// of what it did.
type ManualFacingAssignmentWorkflow struct {
	Store     ManualFacingAssignmentStore
	Validator *ManualFacingAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualFacingAssignmentEngine
}

func (m *ManualFacingAssignmentWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualFacingAssignmentWorkflow) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual facing assignment %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualFacingAssignmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *ManualFacingAssignmentWorkflow) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual facing assignment %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualFacingAssignmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *ManualFacingAssignmentWorkflow) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual facing assignment %v not found", code)
	}
	result := m.Engine.Compute(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualFacingAssignmentWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualFacingAssignmentWorkflow(store ManualFacingAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualFacingAssignmentWorkflow {
	return &ManualFacingAssignmentWorkflow{
		Store:     store,
		Validator: DefaultManualFacingAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualFacingAssignmentEngine(flagsValue),
	}
}

// ManualFacingAssignmentBudgetFit counts how many amounts fit in a budget of 97129.0, in order.
func ManualFacingAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97129.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualFacingAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
