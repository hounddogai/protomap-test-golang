package schedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualFacingGroupStatus where a manual facing group is in its life cycle.
type ManualFacingGroupStatus string

const (
	ManualFacingGroupStatusRequested ManualFacingGroupStatus = "requested"
	ManualFacingGroupStatusGranted   ManualFacingGroupStatus = "granted"
	ManualFacingGroupStatusRevoked   ManualFacingGroupStatus = "revoked"
	ManualFacingGroupStatusExpired   ManualFacingGroupStatus = "expired"
)

// ManualFacingGroup is one manual facing group, with what the planners need to act on it.
type ManualFacingGroup struct {
	Code      string
	Label     string
	TaxCode   string
	Name      string
	Budget    float64
	Title     string
	Attempts  int
	GraceDays int
	UpdatedAt int
	StartsAt  int
	Status    ManualFacingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualFacingGroup) IsTerminal() bool {
	switch m.Status {
	case ManualFacingGroupStatusExpired:
		return true
	}
	return false
}

func (m *ManualFacingGroup) CanMoveTo(next ManualFacingGroupStatus) bool {
	switch m.Status {
	case ManualFacingGroupStatusRequested:
		return next == ManualFacingGroupStatusRevoked
	case ManualFacingGroupStatusGranted:
		return next == ManualFacingGroupStatusRevoked || next == ManualFacingGroupStatusExpired
	case ManualFacingGroupStatusRevoked:
		return next == ManualFacingGroupStatusExpired
	}
	return false
}

func (m *ManualFacingGroup) MoveTo(next ManualFacingGroupStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual facing group %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualFacingGroup) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Label)
}

func (m *ManualFacingGroup) ProjectedValue() float64 {
	return math.Round((m.Budget+float64(m.Attempts))*100) / 100
}

func (m *ManualFacingGroup) Copy() *ManualFacingGroup {
	return &ManualFacingGroup{
		Code:      m.Code,
		Label:     m.Label,
		TaxCode:   m.TaxCode,
		Name:      m.Name,
		Budget:    m.Budget,
		Title:     m.Title,
		Attempts:  m.Attempts,
		GraceDays: m.GraceDays,
		UpdatedAt: m.UpdatedAt,
		StartsAt:  m.StartsAt,
		Status:    m.Status,
	}
}

func (m *ManualFacingGroup) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualFacingGroup starts a manual facing group in status requested.
func NewManualFacingGroup(code string, label string) *ManualFacingGroup {
	return &ManualFacingGroup{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		Name:      "",
		Budget:    0.0,
		Title:     "",
		Attempts:  0,
		GraceDays: 0,
		UpdatedAt: 0,
		StartsAt:  0,
		Status:    ManualFacingGroupStatusRequested,
	}
}

// ManualFacingGroupRule is a rule a manual facing group must pass. Check returns its problems, or none.
type ManualFacingGroupRule interface {
	Check(item *ManualFacingGroup) []string
}

type ManualFacingGroupAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ManualFacingGroupRule = (*ManualFacingGroupAttemptsRangeRule)(nil)

func (m *ManualFacingGroupAttemptsRangeRule) Check(item *ManualFacingGroup) []string {
	value := item.Attempts
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualFacingGroupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ManualFacingGroupRule = (*ManualFacingGroupBudgetRangeRule)(nil)

func (m *ManualFacingGroupBudgetRangeRule) Check(item *ManualFacingGroup) []string {
	value := item.Budget
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualFacingGroupLabelLengthRule struct {
	MaxLength int
}

var _ ManualFacingGroupRule = (*ManualFacingGroupLabelLengthRule)(nil)

func (m *ManualFacingGroupLabelLengthRule) Check(item *ManualFacingGroup) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualFacingGroupRequiredLabelRule struct {
	Message string
}

var _ ManualFacingGroupRule = (*ManualFacingGroupRequiredLabelRule)(nil)

func (m *ManualFacingGroupRequiredLabelRule) Check(item *ManualFacingGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualFacingGroupUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualFacingGroupRule = (*ManualFacingGroupUpdatedAtRangeRule)(nil)

func (m *ManualFacingGroupUpdatedAtRangeRule) Check(item *ManualFacingGroup) []string {
	value := item.UpdatedAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualFacingGroupRequiredTaxCodeRule struct {
	Message string
}

var _ ManualFacingGroupRule = (*ManualFacingGroupRequiredTaxCodeRule)(nil)

func (m *ManualFacingGroupRequiredTaxCodeRule) Check(item *ManualFacingGroup) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualFacingGroupValidator runs every rule of a manual facing group.
type ManualFacingGroupValidator struct {
	Rules []ManualFacingGroupRule
}

func (m *ManualFacingGroupValidator) Validate(item *ManualFacingGroup) []string {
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

func (m *ManualFacingGroupValidator) RequireValid(item *ManualFacingGroup) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualFacingGroupValidator) ValidateAll(items []*ManualFacingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualFacingGroupValidator() *ManualFacingGroupValidator {
	return &ManualFacingGroupValidator{
		Rules: []ManualFacingGroupRule{
			&ManualFacingGroupAttemptsRangeRule{Min: 80, Max: 3600},
			&ManualFacingGroupBudgetRangeRule{Min: 1.1, Max: 1459.7},
			&ManualFacingGroupLabelLengthRule{MaxLength: 120},
			&ManualFacingGroupRequiredLabelRule{Message: "manual facing group needs this field"},
			&ManualFacingGroupUpdatedAtRangeRule{Min: 32, Max: 32},
			&ManualFacingGroupRequiredTaxCodeRule{Message: "manual facing group needs an entry"},
		},
	}
}

// ManualFacingGroupStore keeps manual facing groups by code.
type ManualFacingGroupStore interface {
	Find(code string) (*ManualFacingGroup, bool)
	Save(item *ManualFacingGroup)
	Remove(code string) bool
	List() []*ManualFacingGroup
}

// MemoryManualFacingGroupStore keeps records in memory, in the order they were first saved.
type MemoryManualFacingGroupStore struct {
	Items map[string]*ManualFacingGroup
	Order []string
}

var _ ManualFacingGroupStore = (*MemoryManualFacingGroupStore)(nil)

func (m *MemoryManualFacingGroupStore) Find(code string) (*ManualFacingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualFacingGroupStore) Save(item *ManualFacingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualFacingGroupStore) Remove(code string) bool {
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

func (m *MemoryManualFacingGroupStore) List() []*ManualFacingGroup {
	out := []*ManualFacingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualFacingGroupStore() ManualFacingGroupStore {
	return &MemoryManualFacingGroupStore{Items: map[string]*ManualFacingGroup{}, Order: []string{}}
}

// CachedManualFacingGroupStore serves reads from a short-lived cache in front of another store.
type CachedManualFacingGroupStore struct {
	Inner  ManualFacingGroupStore
	Cache  *cache.TTLCache[*ManualFacingGroup]
	Hits   int
	Misses int
}

var _ ManualFacingGroupStore = (*CachedManualFacingGroupStore)(nil)

func (c *CachedManualFacingGroupStore) Find(code string) (*ManualFacingGroup, bool) {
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

func (c *CachedManualFacingGroupStore) Save(item *ManualFacingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualFacingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualFacingGroupStore) List() []*ManualFacingGroup {
	return c.Inner.List()
}

func NewCachedManualFacingGroupStore(inner ManualFacingGroupStore, ttl int, clockValue clock.Clock) ManualFacingGroupStore {
	return &CachedManualFacingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualFacingGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualFacingGroupQuery selects manual facing groups. Empty fields match all.
type ManualFacingGroupQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (m *ManualFacingGroupQuery) Matches(item *ManualFacingGroup) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Attempts < m.MinAttempts {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualFacingGroupQuery) Apply(items []*ManualFacingGroup) []*ManualFacingGroup {
	matched := collections.Filter(items, func(candidate *ManualFacingGroup) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualFacingGroups(store ManualFacingGroupStore, query *ManualFacingGroupQuery) []*ManualFacingGroup {
	return query.Apply(store.List())
}

// ManualFacingGroupStep is one step of the manual facing group calculation.
type ManualFacingGroupStep interface {
	Describe() string
	Adjust(item *ManualFacingGroup, value float64) float64
}

type RoundingManualFacingGroupAdjuster struct {
	Step float64
}

var _ ManualFacingGroupStep = (*RoundingManualFacingGroupAdjuster)(nil)

func (r *RoundingManualFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualFacingGroupAdjuster) Adjust(item *ManualFacingGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredManualFacingGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualFacingGroupStep = (*TieredManualFacingGroupAdjuster)(nil)

func (tmfga *TieredManualFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmfga.Bounds))
}

func (tmfga *TieredManualFacingGroupAdjuster) Adjust(item *ManualFacingGroup, value float64) float64 {
	for index := range len(tmfga.Bounds) {
		if value <= tmfga.Bounds[index] && index < len(tmfga.Rates) {
			return value * tmfga.Rates[index]
		}
	}
	return value
}

type MinimumManualFacingGroupAdjuster struct {
	Minimum float64
}

var _ ManualFacingGroupStep = (*MinimumManualFacingGroupAdjuster)(nil)

func (m *MinimumManualFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualFacingGroupAdjuster) Adjust(item *ManualFacingGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapManualFacingGroupAdjuster struct {
	Cap float64
}

var _ ManualFacingGroupStep = (*CapManualFacingGroupAdjuster)(nil)

func (c *CapManualFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualFacingGroupAdjuster) Adjust(item *ManualFacingGroup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedManualFacingGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualFacingGroupStep = (*FlaggedManualFacingGroupAdjuster)(nil)

func (f *FlaggedManualFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualFacingGroupAdjuster) Adjust(item *ManualFacingGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualFacingGroupEngine runs the manual facing group steps in order and keeps a trace of each.
type ManualFacingGroupEngine struct {
	Steps   []ManualFacingGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualFacingGroupEngine) Evaluate(item *ManualFacingGroup) float64 {
	current := item.ProjectedValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualFacingGroupEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualFacingGroupEngine) EvaluateAll(items []*ManualFacingGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualFacingGroupEngine(flagsValue *flags.Registry) *ManualFacingGroupEngine {
	return &ManualFacingGroupEngine{
		Steps: []ManualFacingGroupStep{
			&RoundingManualFacingGroupAdjuster{Step: 0.1},
			&TieredManualFacingGroupAdjuster{Bounds: []float64{5217.0, 9236.0}, Rates: []float64{1.08, 1.18}},
			&MinimumManualFacingGroupAdjuster{Minimum: 43.7},
			&CapManualFacingGroupAdjuster{Cap: 3349.0},
			&FlaggedManualFacingGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-facing-group-tiered",
				Percent: -3.8,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 44411.1,
	}
}

// ManualFacingGroupView how screens and exports show a manual facing group.
type ManualFacingGroupView struct {
	Code        string
	LabelText   string
	TaxCode     string
	NameText    string
	Budget      string
	TitleText   string
	Attempts    string
	GraceDays   string
	UpdatedAt   string
	StartsAt    string
	StatusLabel string
}

func ToManualFacingGroupView(item *ManualFacingGroup) *ManualFacingGroupView {
	return &ManualFacingGroupView{
		Code:        item.Code,
		LabelText:   item.Label,
		TaxCode:     text.Truncate(item.TaxCode, 120),
		NameText:    item.Name,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TitleText:   item.Title,
		Attempts:    strconv.Itoa(item.Attempts),
		GraceDays:   strconv.Itoa(item.GraceDays),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StartsAt:    strconv.Itoa(item.StartsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualFacingGroupViews(items []*ManualFacingGroup) []*ManualFacingGroupView {
	views := []*ManualFacingGroupView{}
	for _, item := range items {
		views = append(views, ToManualFacingGroupView(item))
	}
	return views
}

func SumManualFacingGroupView(view *ManualFacingGroupView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedBudget + float64(parsedAttempts) + float64(parsedGraceDays), nil
}

// ManualFacingGroupWorkflow moves manual facing groups through their life cycle and keeps a journal of what
// it did.
type ManualFacingGroupWorkflow struct {
	Store     ManualFacingGroupStore
	Validator *ManualFacingGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualFacingGroupEngine
}

func (m *ManualFacingGroupWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualFacingGroupWorkflow) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual facing group %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualFacingGroupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (m *ManualFacingGroupWorkflow) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual facing group %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualFacingGroupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (m *ManualFacingGroupWorkflow) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual facing group %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualFacingGroupWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewManualFacingGroupWorkflow(store ManualFacingGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualFacingGroupWorkflow {
	return &ManualFacingGroupWorkflow{
		Store:     store,
		Validator: DefaultManualFacingGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualFacingGroupEngine(flagsValue),
	}
}

// ProbeManualFacingGroup runs the default retry policy against a probe that succeeds late.
func ProbeManualFacingGroup() int {
	policy := retry.DefaultPolicy("manual-facing-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualFacingGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
