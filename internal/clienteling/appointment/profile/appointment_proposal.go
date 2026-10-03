package profile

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

// AppointmentProposalStatus where a appointment proposal is in its life cycle.
type AppointmentProposalStatus string

const (
	AppointmentProposalStatusIdle     AppointmentProposalStatus = "idle"
	AppointmentProposalStatusWarming  AppointmentProposalStatus = "warming"
	AppointmentProposalStatusReady    AppointmentProposalStatus = "ready"
	AppointmentProposalStatusDraining AppointmentProposalStatus = "draining"
	AppointmentProposalStatusStopped  AppointmentProposalStatus = "stopped"
)

// AppointmentProposal is one appointment proposal, with what the planners need to act on it.
type AppointmentProposal struct {
	Code         string
	Label        string
	ListPrice    float64
	Capacity     int
	Archived     bool
	Reviewer     string
	VendorID     string
	Quantity     int
	LeadTimeDays int
	Timezone     string
	Status       AppointmentProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentProposal) IsTerminal() bool {
	switch a.Status {
	case AppointmentProposalStatusStopped:
		return true
	}
	return false
}

func (a *AppointmentProposal) CanMoveTo(next AppointmentProposalStatus) bool {
	switch a.Status {
	case AppointmentProposalStatusIdle:
		switch next {
		case AppointmentProposalStatusWarming:
			return true
		}
		return false
	case AppointmentProposalStatusWarming:
		return next == AppointmentProposalStatusReady
	case AppointmentProposalStatusReady:
		return next == AppointmentProposalStatusDraining
	case AppointmentProposalStatusDraining:
		return next == AppointmentProposalStatusStopped
	}
	return false
}

func (a *AppointmentProposal) MoveTo(next AppointmentProposalStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment proposal %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentProposal) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AppointmentProposal) ProjectedExposure() float64 {
	return math.Round((a.ListPrice+float64(a.Capacity))*100) / 100
}

func (a *AppointmentProposal) Copy() *AppointmentProposal {
	return &AppointmentProposal{
		Code:         a.Code,
		Label:        a.Label,
		ListPrice:    a.ListPrice,
		Capacity:     a.Capacity,
		Archived:     a.Archived,
		Reviewer:     a.Reviewer,
		VendorID:     a.VendorID,
		Quantity:     a.Quantity,
		LeadTimeDays: a.LeadTimeDays,
		Timezone:     a.Timezone,
		Status:       a.Status,
	}
}

func (a *AppointmentProposal) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentProposal starts a appointment proposal in status idle.
func NewAppointmentProposal(code string, label string) *AppointmentProposal {
	return &AppointmentProposal{
		Code:         code,
		Label:        label,
		ListPrice:    0.0,
		Capacity:     0,
		Archived:     false,
		Reviewer:     "",
		VendorID:     "",
		Quantity:     0,
		LeadTimeDays: 0,
		Timezone:     "",
		Status:       AppointmentProposalStatusIdle,
	}
}

// AppointmentProposalRule is a rule a appointment proposal must pass. Check returns its problems, or none.
type AppointmentProposalRule interface {
	Check(item *AppointmentProposal) []string
}

type AppointmentProposalLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentProposalRule = (*AppointmentProposalLabelLengthRule)(nil)

func (a *AppointmentProposalLabelLengthRule) Check(item *AppointmentProposal) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentProposalVendorIDLengthRule struct {
	MaxLength int
}

var _ AppointmentProposalRule = (*AppointmentProposalVendorIDLengthRule)(nil)

func (a *AppointmentProposalVendorIDLengthRule) Check(item *AppointmentProposal) []string {
	size := len(item.VendorID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentProposalRequiredVendorIDRule struct {
	Message string
}

var _ AppointmentProposalRule = (*AppointmentProposalRequiredVendorIDRule)(nil)

func (a *AppointmentProposalRequiredVendorIDRule) Check(item *AppointmentProposal) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentProposalQuantityRangeRule struct {
	Min int
	Max int
}

var _ AppointmentProposalRule = (*AppointmentProposalQuantityRangeRule)(nil)

func (a *AppointmentProposalQuantityRangeRule) Check(item *AppointmentProposal) []string {
	value := item.Quantity
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentProposalAllowedTimezoneRule struct {
	Allowed []string
}

var _ AppointmentProposalRule = (*AppointmentProposalAllowedTimezoneRule)(nil)

func (a *AppointmentProposalAllowedTimezoneRule) Check(item *AppointmentProposal) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is not allowed", item.Timezone)}
	}
	return []string{}
}

// AppointmentProposalValidator runs every rule of a appointment proposal.
type AppointmentProposalValidator struct {
	Rules []AppointmentProposalRule
}

func (a *AppointmentProposalValidator) Validate(item *AppointmentProposal) []string {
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

func (a *AppointmentProposalValidator) RequireValid(item *AppointmentProposal) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentProposalValidator) ValidateAll(items []*AppointmentProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentProposalValidator() *AppointmentProposalValidator {
	return &AppointmentProposalValidator{
		Rules: []AppointmentProposalRule{
			&AppointmentProposalLabelLengthRule{MaxLength: 64},
			&AppointmentProposalVendorIDLengthRule{MaxLength: 80},
			&AppointmentProposalRequiredVendorIDRule{Message: "appointment proposal needs a value"},
			&AppointmentProposalQuantityRangeRule{Min: 1000, Max: 86400},
			&AppointmentProposalAllowedTimezoneRule{Allowed: []string{"lenient"}},
		},
	}
}

// AppointmentProposalStore keeps appointment proposals by code.
type AppointmentProposalStore interface {
	Find(code string) (*AppointmentProposal, bool)
	Save(item *AppointmentProposal)
	Remove(code string) bool
	List() []*AppointmentProposal
}

// MemoryAppointmentProposalStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentProposalStore struct {
	Items map[string]*AppointmentProposal
	Order []string
}

var _ AppointmentProposalStore = (*MemoryAppointmentProposalStore)(nil)

func (m *MemoryAppointmentProposalStore) Find(code string) (*AppointmentProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentProposalStore) Save(item *AppointmentProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentProposalStore) Remove(code string) bool {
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

func (m *MemoryAppointmentProposalStore) List() []*AppointmentProposal {
	out := []*AppointmentProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentProposalStore() AppointmentProposalStore {
	return &MemoryAppointmentProposalStore{Items: map[string]*AppointmentProposal{}, Order: []string{}}
}

// CachedAppointmentProposalStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentProposalStore struct {
	Inner  AppointmentProposalStore
	Cache  *cache.TTLCache[*AppointmentProposal]
	Hits   int
	Misses int
}

var _ AppointmentProposalStore = (*CachedAppointmentProposalStore)(nil)

func (c *CachedAppointmentProposalStore) Find(code string) (*AppointmentProposal, bool) {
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

func (c *CachedAppointmentProposalStore) Save(item *AppointmentProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentProposalStore) List() []*AppointmentProposal {
	return c.Inner.List()
}

func NewCachedAppointmentProposalStore(inner AppointmentProposalStore, ttl int, clockValue clock.Clock) AppointmentProposalStore {
	return &CachedAppointmentProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentProposalQuery selects appointment proposals. Empty fields match all.
type AppointmentProposalQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (a *AppointmentProposalQuery) Matches(item *AppointmentProposal) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Quantity < a.MinQuantity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentProposalQuery) Apply(items []*AppointmentProposal) []*AppointmentProposal {
	matched := collections.Filter(items, func(candidate *AppointmentProposal) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentProposals(store AppointmentProposalStore, query *AppointmentProposalQuery) []*AppointmentProposal {
	return query.Apply(store.List())
}

// AppointmentProposalFactor is one step of the appointment proposal calculation.
type AppointmentProposalFactor interface {
	Describe() string
	Adjust(item *AppointmentProposal, value float64) float64
}

type FlaggedAppointmentProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentProposalFactor = (*FlaggedAppointmentProposalAdjuster)(nil)

func (f *FlaggedAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentProposalAdjuster) Adjust(item *AppointmentProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAppointmentProposalAdjuster struct {
	Minimum float64
}

var _ AppointmentProposalFactor = (*MinimumAppointmentProposalAdjuster)(nil)

func (m *MinimumAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentProposalAdjuster) Adjust(item *AppointmentProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAppointmentProposalAdjuster struct {
	Percent float64
}

var _ AppointmentProposalFactor = (*PercentAppointmentProposalAdjuster)(nil)

func (p *PercentAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentProposalAdjuster) Adjust(item *AppointmentProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAppointmentProposalAdjuster struct {
	Step float64
}

var _ AppointmentProposalFactor = (*RoundingAppointmentProposalAdjuster)(nil)

func (r *RoundingAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentProposalAdjuster) Adjust(item *AppointmentProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AppointmentProposalEngine runs the appointment proposal steps in order and keeps a trace of each.
type AppointmentProposalEngine struct {
	Steps   []AppointmentProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentProposalEngine) Compute(item *AppointmentProposal) float64 {
	current := item.ProjectedExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentProposalEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentProposalEngine) EvaluateAll(items []*AppointmentProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAppointmentProposalEngine(flagsValue *flags.Registry) *AppointmentProposalEngine {
	return &AppointmentProposalEngine{
		Steps: []AppointmentProposalFactor{
			&FlaggedAppointmentProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-proposal-adaptive",
				Percent: 4.6,
			},
			&MinimumAppointmentProposalAdjuster{Minimum: 32.5},
			&PercentAppointmentProposalAdjuster{Percent: -1.9},
			&RoundingAppointmentProposalAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 69649.4,
	}
}

// AppointmentProposalView how screens and exports show a appointment proposal.
type AppointmentProposalView struct {
	CodeText     string
	Label        string
	ListPrice    string
	CapacityText string
	Archived     string
	ReviewerText string
	VendorID     string
	QuantityText string
	LeadTimeDays string
	Timezone     string
	StatusLabel  string
}

func ToAppointmentProposalView(item *AppointmentProposal) *AppointmentProposalView {
	return &AppointmentProposalView{
		CodeText:     item.Code,
		Label:        item.Label,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Archived:     fmt.Sprintf("%v", item.Archived),
		ReviewerText: text.Truncate(item.Reviewer, 40),
		VendorID:     item.VendorID,
		QuantityText: strconv.Itoa(item.Quantity),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentProposalViews(items []*AppointmentProposal) []*AppointmentProposalView {
	views := []*AppointmentProposalView{}
	for _, item := range items {
		views = append(views, ToAppointmentProposalView(item))
	}
	return views
}

func SumAppointmentProposalView(view *AppointmentProposalView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedListPrice + float64(parsedCapacity) + float64(parsedQuantity), nil
}

// AppointmentProposalWorkflow moves appointment proposals through their life cycle and keeps a journal of
// what it did.
type AppointmentProposalWorkflow struct {
	Store     AppointmentProposalStore
	Validator *AppointmentProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentProposalEngine
}

func (a *AppointmentProposalWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentProposalWorkflow) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment proposal %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentProposalStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AppointmentProposalWorkflow) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment proposal %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentProposalStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AppointmentProposalWorkflow) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment proposal %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentProposalWorkflow) Audit(cutoff int) int {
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

func NewAppointmentProposalWorkflow(store AppointmentProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentProposalWorkflow {
	return &AppointmentProposalWorkflow{
		Store:     store,
		Validator: DefaultAppointmentProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentProposalEngine(flagsValue),
	}
}

// NormalizeAppointmentProposalCode puts a appointment proposal code in its canonical AP- form.
func NormalizeAppointmentProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AP-") {
		return clean
	}
	return fmt.Sprintf("AP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AppointmentProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
