// Package adjustment holds the seller tier adjustment records of marketplace's seller tier work, and the
// rules, stores, and calculations around them.
package adjustment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierAdjustmentStatus where a seller tier adjustment is in its life cycle.
type SellerTierAdjustmentStatus string

const (
	SellerTierAdjustmentStatusProposed  SellerTierAdjustmentStatus = "proposed"
	SellerTierAdjustmentStatusApproved  SellerTierAdjustmentStatus = "approved"
	SellerTierAdjustmentStatusRejected  SellerTierAdjustmentStatus = "rejected"
	SellerTierAdjustmentStatusWithdrawn SellerTierAdjustmentStatus = "withdrawn"
)

// SellerTierAdjustment is one seller tier adjustment, with what the planners need to act on it.
type SellerTierAdjustment struct {
	Code    string
	Label   string
	Minimum float64
	Source  string
	Phone   string
	Status  SellerTierAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierAdjustment) IsTerminal() bool {
	switch s.Status {
	case SellerTierAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (s *SellerTierAdjustment) CanMoveTo(next SellerTierAdjustmentStatus) bool {
	switch s.Status {
	case SellerTierAdjustmentStatusProposed:
		switch next {
		case SellerTierAdjustmentStatusApproved, SellerTierAdjustmentStatusRejected:
			return true
		}
		return false
	case SellerTierAdjustmentStatusApproved:
		switch next {
		case SellerTierAdjustmentStatusRejected, SellerTierAdjustmentStatusWithdrawn:
			return true
		}
		return false
	case SellerTierAdjustmentStatusRejected:
		return next == SellerTierAdjustmentStatusWithdrawn
	}
	return false
}

func (s *SellerTierAdjustment) MoveTo(next SellerTierAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SellerTierAdjustment) MeasuredValue() float64 {
	return s.Minimum
}

func (s *SellerTierAdjustment) Copy() *SellerTierAdjustment {
	return &SellerTierAdjustment{
		Code:    s.Code,
		Label:   s.Label,
		Minimum: s.Minimum,
		Source:  s.Source,
		Phone:   s.Phone,
		Status:  s.Status,
	}
}

func (s *SellerTierAdjustment) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSellerTierAdjustment starts a seller tier adjustment in status proposed.
func NewSellerTierAdjustment(code string, label string) *SellerTierAdjustment {
	return &SellerTierAdjustment{
		Code:    code,
		Label:   label,
		Minimum: 0.0,
		Source:  "",
		Phone:   "",
		Status:  SellerTierAdjustmentStatusProposed,
	}
}

// SellerTierAdjustmentRule is a rule a seller tier adjustment must pass. Check returns its problems, or none.
type SellerTierAdjustmentRule interface {
	Check(item *SellerTierAdjustment) []string
}

type SellerTierAdjustmentSourceLengthRule struct {
	MaxLength int
}

var _ SellerTierAdjustmentRule = (*SellerTierAdjustmentSourceLengthRule)(nil)

func (s *SellerTierAdjustmentSourceLengthRule) Check(item *SellerTierAdjustment) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAdjustmentMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierAdjustmentRule = (*SellerTierAdjustmentMinimumRangeRule)(nil)

func (s *SellerTierAdjustmentMinimumRangeRule) Check(item *SellerTierAdjustment) []string {
	value := item.Minimum
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierAdjustmentPhoneLengthRule struct {
	MaxLength int
}

var _ SellerTierAdjustmentRule = (*SellerTierAdjustmentPhoneLengthRule)(nil)

func (s *SellerTierAdjustmentPhoneLengthRule) Check(item *SellerTierAdjustment) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAdjustmentRequiredSourceRule struct {
	Message string
}

var _ SellerTierAdjustmentRule = (*SellerTierAdjustmentRequiredSourceRule)(nil)

func (s *SellerTierAdjustmentRequiredSourceRule) Check(item *SellerTierAdjustment) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierAdjustmentRequiredLabelRule struct {
	Message string
}

var _ SellerTierAdjustmentRule = (*SellerTierAdjustmentRequiredLabelRule)(nil)

func (s *SellerTierAdjustmentRequiredLabelRule) Check(item *SellerTierAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierAdjustmentValidator runs every rule of a seller tier adjustment.
type SellerTierAdjustmentValidator struct {
	Rules []SellerTierAdjustmentRule
}

func (s *SellerTierAdjustmentValidator) Validate(item *SellerTierAdjustment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierAdjustmentValidator) RequireValid(item *SellerTierAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierAdjustmentValidator) ValidateAll(items []*SellerTierAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierAdjustmentValidator() *SellerTierAdjustmentValidator {
	return &SellerTierAdjustmentValidator{
		Rules: []SellerTierAdjustmentRule{
			&SellerTierAdjustmentSourceLengthRule{MaxLength: 3600},
			&SellerTierAdjustmentMinimumRangeRule{Min: 9.8, Max: 1492.9},
			&SellerTierAdjustmentPhoneLengthRule{MaxLength: 16},
			&SellerTierAdjustmentRequiredSourceRule{Message: "seller tier adjustment needs an entry"},
			&SellerTierAdjustmentRequiredLabelRule{Message: "seller tier adjustment needs a value"},
		},
	}
}

// SellerTierAdjustmentStore keeps seller tier adjustments by code.
type SellerTierAdjustmentStore interface {
	Find(code string) (*SellerTierAdjustment, bool)
	Save(item *SellerTierAdjustment)
	Remove(code string) bool
	List() []*SellerTierAdjustment
}

// MemorySellerTierAdjustmentStore keeps records in memory, in the order they were first saved.
type MemorySellerTierAdjustmentStore struct {
	Items map[string]*SellerTierAdjustment
	Order []string
}

var _ SellerTierAdjustmentStore = (*MemorySellerTierAdjustmentStore)(nil)

func (m *MemorySellerTierAdjustmentStore) Find(code string) (*SellerTierAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierAdjustmentStore) Save(item *SellerTierAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierAdjustmentStore) Remove(code string) bool {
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

func (m *MemorySellerTierAdjustmentStore) List() []*SellerTierAdjustment {
	out := []*SellerTierAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierAdjustmentStore() SellerTierAdjustmentStore {
	return &MemorySellerTierAdjustmentStore{Items: map[string]*SellerTierAdjustment{}, Order: []string{}}
}

// CachedSellerTierAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierAdjustmentStore struct {
	Inner  SellerTierAdjustmentStore
	Cache  *cache.TTLCache[*SellerTierAdjustment]
	Hits   int
	Misses int
}

var _ SellerTierAdjustmentStore = (*CachedSellerTierAdjustmentStore)(nil)

func (c *CachedSellerTierAdjustmentStore) Find(code string) (*SellerTierAdjustment, bool) {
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

func (c *CachedSellerTierAdjustmentStore) Save(item *SellerTierAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierAdjustmentStore) List() []*SellerTierAdjustment {
	return c.Inner.List()
}

func NewCachedSellerTierAdjustmentStore(inner SellerTierAdjustmentStore, ttl int, clockValue clock.Clock) SellerTierAdjustmentStore {
	return &CachedSellerTierAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierAdjustmentQuery selects seller tier adjustments. Empty fields match all.
type SellerTierAdjustmentQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *SellerTierAdjustmentQuery) Matches(item *SellerTierAdjustment) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierAdjustmentQuery) Apply(items []*SellerTierAdjustment) []*SellerTierAdjustment {
	matched := collections.Filter(items, func(candidate *SellerTierAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierAdjustments(store SellerTierAdjustmentStore, query *SellerTierAdjustmentQuery) []*SellerTierAdjustment {
	return query.Apply(store.List())
}

// SellerTierAdjustmentFactor is one step of the seller tier adjustment calculation.
type SellerTierAdjustmentFactor interface {
	Describe() string
	Adjust(item *SellerTierAdjustment, value float64) float64
}

type RoundingSellerTierAdjustmentAdjuster struct {
	Step float64
}

var _ SellerTierAdjustmentFactor = (*RoundingSellerTierAdjustmentAdjuster)(nil)

func (r *RoundingSellerTierAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierAdjustmentAdjuster) Adjust(item *SellerTierAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSellerTierAdjustmentAdjuster struct {
	Percent float64
}

var _ SellerTierAdjustmentFactor = (*PercentSellerTierAdjustmentAdjuster)(nil)

func (p *PercentSellerTierAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierAdjustmentAdjuster) Adjust(item *SellerTierAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SellerTierAdjustmentMinimumOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierAdjustmentFactor = (*SellerTierAdjustmentMinimumOffsetAdjuster)(nil)

func (s *SellerTierAdjustmentMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", s.Weight)
}

func (s *SellerTierAdjustmentMinimumOffsetAdjuster) Adjust(item *SellerTierAdjustment, value float64) float64 {
	return value + item.Minimum*s.Weight
}

type CapSellerTierAdjustmentAdjuster struct {
	Cap float64
}

var _ SellerTierAdjustmentFactor = (*CapSellerTierAdjustmentAdjuster)(nil)

func (c *CapSellerTierAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierAdjustmentAdjuster) Adjust(item *SellerTierAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// SellerTierAdjustmentEngine runs the seller tier adjustment steps in order and keeps a trace of each.
type SellerTierAdjustmentEngine struct {
	Steps   []SellerTierAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierAdjustmentEngine) Price(item *SellerTierAdjustment) float64 {
	current := item.MeasuredValue()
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

func (s *SellerTierAdjustmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierAdjustmentEngine) EvaluateAll(items []*SellerTierAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierAdjustmentEngine() *SellerTierAdjustmentEngine {
	return &SellerTierAdjustmentEngine{
		Steps: []SellerTierAdjustmentFactor{
			&RoundingSellerTierAdjustmentAdjuster{Step: 0.5},
			&PercentSellerTierAdjustmentAdjuster{Percent: 2.9},
			&SellerTierAdjustmentMinimumOffsetAdjuster{Weight: 0.94},
			&CapSellerTierAdjustmentAdjuster{Cap: 25519.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 7665.9,
	}
}

// SellerTierAdjustmentReport totals of seller tier adjustments by source.
type SellerTierAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierAdjustmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierAdjustmentReport(title string, items []*SellerTierAdjustment, clockValue clock.Clock) *SellerTierAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SellerTierAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SellerTierAdjustmentDesk moves seller tier adjustments through their life cycle and keeps a journal of what
// it did.
type SellerTierAdjustmentDesk struct {
	Store     SellerTierAdjustmentStore
	Validator *SellerTierAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierAdjustmentEngine
}

func (s *SellerTierAdjustmentDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierAdjustmentDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier adjustment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierAdjustmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *SellerTierAdjustmentDesk) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier adjustment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierAdjustmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *SellerTierAdjustmentDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier adjustment %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierAdjustmentDesk) Audit(cutoff int) int {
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

func NewSellerTierAdjustmentDesk(store SellerTierAdjustmentStore, clockValue clock.Clock) *SellerTierAdjustmentDesk {
	return &SellerTierAdjustmentDesk{
		Store:     store,
		Validator: DefaultSellerTierAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierAdjustmentEngine(),
	}
}

func MergeSellerTierAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SellerTierAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeSellerTierAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierAdjustment() int {
	policy := retry.DefaultPolicy("seller-tier-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
