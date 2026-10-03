// Package preference holds the seller tier preference records of marketplace's seller tier work, and the
// rules, stores, and calculations around them.
package preference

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

// SellerTierPreferenceStatus where a seller tier preference is in its life cycle.
type SellerTierPreferenceStatus string

const (
	SellerTierPreferenceStatusPlanned    SellerTierPreferenceStatus = "planned"
	SellerTierPreferenceStatusScheduled  SellerTierPreferenceStatus = "scheduled"
	SellerTierPreferenceStatusInProgress SellerTierPreferenceStatus = "in_progress"
	SellerTierPreferenceStatusCompleted  SellerTierPreferenceStatus = "completed"
	SellerTierPreferenceStatusCancelled  SellerTierPreferenceStatus = "cancelled"
)

// SellerTierPreference is a seller tier preference. Its code is unique within a tenant.
type SellerTierPreference struct {
	Code     string
	Name     string
	Version  int
	Active   bool
	Sequence int
	Pinned   bool
	Status   SellerTierPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierPreference) IsTerminal() bool {
	switch s.Status {
	case SellerTierPreferenceStatusCancelled:
		return true
	}
	return false
}

func (s *SellerTierPreference) CanMoveTo(next SellerTierPreferenceStatus) bool {
	switch s.Status {
	case SellerTierPreferenceStatusPlanned:
		switch next {
		case SellerTierPreferenceStatusCompleted:
			return true
		}
		return false
	case SellerTierPreferenceStatusScheduled:
		switch next {
		case SellerTierPreferenceStatusCompleted:
			return true
		}
		return false
	case SellerTierPreferenceStatusInProgress:
		return next == SellerTierPreferenceStatusCompleted
	case SellerTierPreferenceStatusCompleted:
		return next == SellerTierPreferenceStatusCancelled
	}
	return false
}

func (s *SellerTierPreference) MoveTo(next SellerTierPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *SellerTierPreference) Label() string {
	return fmt.Sprintf("%v %v", "seller tier preference", s.Code)
}

func (s *SellerTierPreference) ProjectedTotal() float64 {
	return math.Round((float64(s.Version)+float64(s.Sequence))*100) / 100
}

func (s *SellerTierPreference) Copy() *SellerTierPreference {
	return &SellerTierPreference{
		Code:     s.Code,
		Name:     s.Name,
		Version:  s.Version,
		Active:   s.Active,
		Sequence: s.Sequence,
		Pinned:   s.Pinned,
		Status:   s.Status,
	}
}

func (s *SellerTierPreference) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSellerTierPreference starts a seller tier preference in status planned.
func NewSellerTierPreference(code string, name string) *SellerTierPreference {
	return &SellerTierPreference{
		Code:     code,
		Name:     name,
		Version:  0,
		Active:   false,
		Sequence: 0,
		Pinned:   false,
		Status:   SellerTierPreferenceStatusPlanned,
	}
}

// SellerTierPreferenceRule is a rule a seller tier preference must pass. Check returns its problems, or none.
type SellerTierPreferenceRule interface {
	Check(item *SellerTierPreference) []string
}

type SellerTierPreferenceActiveGuardRule struct {
	Limit int
}

var _ SellerTierPreferenceRule = (*SellerTierPreferenceActiveGuardRule)(nil)

func (s *SellerTierPreferenceActiveGuardRule) Check(item *SellerTierPreference) []string {
	if item.Active && item.Version > s.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while active", item.Version, s.Limit)}
	}
	return []string{}
}

type SellerTierPreferenceVersionRangeRule struct {
	Min int
	Max int
}

var _ SellerTierPreferenceRule = (*SellerTierPreferenceVersionRangeRule)(nil)

func (s *SellerTierPreferenceVersionRangeRule) Check(item *SellerTierPreference) []string {
	value := item.Version
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierPreferenceCodePrefixRule struct {
	Prefix string
}

var _ SellerTierPreferenceRule = (*SellerTierPreferenceCodePrefixRule)(nil)

func (s *SellerTierPreferenceCodePrefixRule) Check(item *SellerTierPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierPreferenceRequiredCodeRule struct {
	Message string
}

var _ SellerTierPreferenceRule = (*SellerTierPreferenceRequiredCodeRule)(nil)

func (s *SellerTierPreferenceRequiredCodeRule) Check(item *SellerTierPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierPreferenceRule = (*SellerTierPreferenceCodeLengthRule)(nil)

func (s *SellerTierPreferenceCodeLengthRule) Check(item *SellerTierPreference) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierPreferenceValidator runs every rule of a seller tier preference.
type SellerTierPreferenceValidator struct {
	Rules []SellerTierPreferenceRule
}

func (s *SellerTierPreferenceValidator) Validate(item *SellerTierPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierPreferenceValidator) RequireValid(item *SellerTierPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierPreferenceValidator) ValidateAll(items []*SellerTierPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierPreferenceValidator() *SellerTierPreferenceValidator {
	return &SellerTierPreferenceValidator{
		Rules: []SellerTierPreferenceRule{
			&SellerTierPreferenceActiveGuardRule{Limit: 1000},
			&SellerTierPreferenceVersionRangeRule{Min: 16, Max: 64},
			&SellerTierPreferenceCodePrefixRule{Prefix: "Q"},
			&SellerTierPreferenceRequiredCodeRule{Message: "seller tier preference needs a value"},
			&SellerTierPreferenceCodeLengthRule{MaxLength: 120},
		},
	}
}

// SellerTierPreferenceStore keeps seller tier preferences by code.
type SellerTierPreferenceStore interface {
	Find(code string) (*SellerTierPreference, bool)
	Save(item *SellerTierPreference)
	Remove(code string) bool
	List() []*SellerTierPreference
}

// MemorySellerTierPreferenceStore keeps records in memory, in the order they were first saved.
type MemorySellerTierPreferenceStore struct {
	Items map[string]*SellerTierPreference
	Order []string
}

var _ SellerTierPreferenceStore = (*MemorySellerTierPreferenceStore)(nil)

func (m *MemorySellerTierPreferenceStore) Find(code string) (*SellerTierPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierPreferenceStore) Save(item *SellerTierPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierPreferenceStore) Remove(code string) bool {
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

func (m *MemorySellerTierPreferenceStore) List() []*SellerTierPreference {
	out := []*SellerTierPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierPreferenceStore() SellerTierPreferenceStore {
	return &MemorySellerTierPreferenceStore{Items: map[string]*SellerTierPreference{}, Order: []string{}}
}

// CachedSellerTierPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierPreferenceStore struct {
	Inner  SellerTierPreferenceStore
	Cache  *cache.TTLCache[*SellerTierPreference]
	Hits   int
	Misses int
}

var _ SellerTierPreferenceStore = (*CachedSellerTierPreferenceStore)(nil)

func (c *CachedSellerTierPreferenceStore) Find(code string) (*SellerTierPreference, bool) {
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

func (c *CachedSellerTierPreferenceStore) Save(item *SellerTierPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierPreferenceStore) List() []*SellerTierPreference {
	return c.Inner.List()
}

func NewCachedSellerTierPreferenceStore(inner SellerTierPreferenceStore, ttl int, clockValue clock.Clock) SellerTierPreferenceStore {
	return &CachedSellerTierPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierPreferenceQuery selects seller tier preferences. Empty fields match all.
type SellerTierPreferenceQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *SellerTierPreferenceQuery) Matches(item *SellerTierPreference) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierPreferenceQuery) Apply(items []*SellerTierPreference) []*SellerTierPreference {
	matched := collections.Filter(items, func(candidate *SellerTierPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierPreferences(store SellerTierPreferenceStore, query *SellerTierPreferenceQuery) []*SellerTierPreference {
	return query.Apply(store.List())
}

// SellerTierPreferenceStep is one step of the seller tier preference calculation.
type SellerTierPreferenceStep interface {
	Describe() string
	Adjust(item *SellerTierPreference, value float64) float64
}

type PercentSellerTierPreferenceAdjuster struct {
	Percent float64
}

var _ SellerTierPreferenceStep = (*PercentSellerTierPreferenceAdjuster)(nil)

func (p *PercentSellerTierPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierPreferenceAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameSellerTierPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierPreferenceStep = (*NameSellerTierPreferenceAdjuster)(nil)

func (n *NameSellerTierPreferenceAdjuster) Describe() string {
	return "by name"
}

func (n *NameSellerTierPreferenceAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSellerTierPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierPreferenceStep = (*TieredSellerTierPreferenceAdjuster)(nil)

func (tstpa *TieredSellerTierPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstpa.Bounds))
}

func (tstpa *TieredSellerTierPreferenceAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	for index := range len(tstpa.Bounds) {
		if value <= tstpa.Bounds[index] && index < len(tstpa.Rates) {
			return value * tstpa.Rates[index]
		}
	}
	return value
}

type CapSellerTierPreferenceAdjuster struct {
	Cap float64
}

var _ SellerTierPreferenceStep = (*CapSellerTierPreferenceAdjuster)(nil)

func (c *CapSellerTierPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierPreferenceAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	return min(value, c.Cap)
}

type SellerTierPreferenceSequenceOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierPreferenceStep = (*SellerTierPreferenceSequenceOffsetAdjuster)(nil)

func (s *SellerTierPreferenceSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", s.Weight)
}

func (s *SellerTierPreferenceSequenceOffsetAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	return value + float64(item.Sequence)*s.Weight
}

type MinimumSellerTierPreferenceAdjuster struct {
	Minimum float64
}

var _ SellerTierPreferenceStep = (*MinimumSellerTierPreferenceAdjuster)(nil)

func (m *MinimumSellerTierPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierPreferenceAdjuster) Adjust(item *SellerTierPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SellerTierPreferenceEngine runs the seller tier preference steps in order and keeps a trace of each.
type SellerTierPreferenceEngine struct {
	Steps   []SellerTierPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierPreferenceEngine) Evaluate(item *SellerTierPreference) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SellerTierPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierPreferenceEngine) EvaluateAll(items []*SellerTierPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierPreferenceEngine() *SellerTierPreferenceEngine {
	return &SellerTierPreferenceEngine{
		Steps: []SellerTierPreferenceStep{
			&PercentSellerTierPreferenceAdjuster{Percent: 23.0},
			&NameSellerTierPreferenceAdjuster{Factors: map[string]float64{"online": 0.83, "east": 1.02}},
			&TieredSellerTierPreferenceAdjuster{
				Bounds: []float64{2585.0, 3643.0, 8241.0, 9385.0},
				Rates:  []float64{0.97, 1.03, 1.01, 0.89},
			},
			&CapSellerTierPreferenceAdjuster{Cap: 25079.0},
			&SellerTierPreferenceSequenceOffsetAdjuster{Weight: 1.49},
			&MinimumSellerTierPreferenceAdjuster{Minimum: 26.8},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 15703.0,
	}
}

// SellerTierPreferenceView how screens and exports show a seller tier preference.
type SellerTierPreferenceView struct {
	Code        string
	Name        string
	Version     string
	Active      string
	Sequence    string
	Pinned      string
	StatusLabel string
}

func ToSellerTierPreferenceView(item *SellerTierPreference) *SellerTierPreferenceView {
	return &SellerTierPreferenceView{
		Code:        text.Truncate(item.Code, 64),
		Name:        item.Name,
		Version:     strconv.Itoa(item.Version),
		Active:      fmt.Sprintf("%v", item.Active),
		Sequence:    strconv.Itoa(item.Sequence),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierPreferenceViews(items []*SellerTierPreference) []*SellerTierPreferenceView {
	views := []*SellerTierPreferenceView{}
	for _, item := range items {
		views = append(views, ToSellerTierPreferenceView(item))
	}
	return views
}

func SumSellerTierPreferenceView(view *SellerTierPreferenceView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedVersion) + float64(parsedSequence), nil
}

// SellerTierPreferenceManager moves seller tier preferences through their life cycle and keeps a journal of
// what it did.
type SellerTierPreferenceManager struct {
	Store     SellerTierPreferenceStore
	Validator *SellerTierPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierPreferenceEngine
}

func (s *SellerTierPreferenceManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierPreferenceManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier preference %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierPreferenceStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SellerTierPreferenceManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier preference %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierPreferenceStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SellerTierPreferenceManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier preference %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierPreferenceManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSellerTierPreferenceManager(store SellerTierPreferenceStore, clockValue clock.Clock) *SellerTierPreferenceManager {
	return &SellerTierPreferenceManager{
		Store:     store,
		Validator: DefaultSellerTierPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierPreferenceEngine(),
	}
}

// ProbeSellerTierPreference runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierPreference() int {
	policy := retry.DefaultPolicy("seller-tier-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeSellerTierPreferenceCode puts a seller tier preference code in its canonical STP- form.
func NormalizeSellerTierPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STP-") {
		return clean
	}
	return fmt.Sprintf("STP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// SellerTierPreferenceBudgetFit counts how many amounts fit in a budget of 54158.0, in order.
func SellerTierPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54158.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
