package proposal

import (
	"fmt"
	"math"
	"slices"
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

// ManualEndlessAisleAssignmentStatus where a manual endless aisle assignment is in its life cycle.
type ManualEndlessAisleAssignmentStatus string

const (
	ManualEndlessAisleAssignmentStatusProposed  ManualEndlessAisleAssignmentStatus = "proposed"
	ManualEndlessAisleAssignmentStatusApproved  ManualEndlessAisleAssignmentStatus = "approved"
	ManualEndlessAisleAssignmentStatusRejected  ManualEndlessAisleAssignmentStatus = "rejected"
	ManualEndlessAisleAssignmentStatusWithdrawn ManualEndlessAisleAssignmentStatus = "withdrawn"
)

// ManualEndlessAisleAssignment is a manual endless aisle assignment as the endless aisle team keeps it.
type ManualEndlessAisleAssignment struct {
	Code      string
	Name      string
	Unit      string
	Threshold float64
	Channel   string
	ExpiresAt int
	Status    ManualEndlessAisleAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualEndlessAisleAssignment) IsTerminal() bool {
	switch m.Status {
	case ManualEndlessAisleAssignmentStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualEndlessAisleAssignment) CanMoveTo(next ManualEndlessAisleAssignmentStatus) bool {
	switch m.Status {
	case ManualEndlessAisleAssignmentStatusProposed:
		return next == ManualEndlessAisleAssignmentStatusWithdrawn
	case ManualEndlessAisleAssignmentStatusApproved:
		switch next {
		case ManualEndlessAisleAssignmentStatusRejected, ManualEndlessAisleAssignmentStatusWithdrawn:
			return true
		}
		return false
	case ManualEndlessAisleAssignmentStatusRejected:
		switch next {
		case ManualEndlessAisleAssignmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualEndlessAisleAssignment) MoveTo(next ManualEndlessAisleAssignmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual endless aisle assignment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *ManualEndlessAisleAssignment) Label() string {
	return fmt.Sprintf("%v %v", "manual endless aisle assignment", m.Code)
}

func (m *ManualEndlessAisleAssignment) NetValue() float64 {
	return math.Round(float64(m.ExpiresAt)*m.Threshold*100) / 100
}

func (m *ManualEndlessAisleAssignment) Copy() *ManualEndlessAisleAssignment {
	return &ManualEndlessAisleAssignment{
		Code:      m.Code,
		Name:      m.Name,
		Unit:      m.Unit,
		Threshold: m.Threshold,
		Channel:   m.Channel,
		ExpiresAt: m.ExpiresAt,
		Status:    m.Status,
	}
}

func (m *ManualEndlessAisleAssignment) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewManualEndlessAisleAssignment starts a manual endless aisle assignment in status proposed.
func NewManualEndlessAisleAssignment(code string, name string) *ManualEndlessAisleAssignment {
	return &ManualEndlessAisleAssignment{
		Code:      code,
		Name:      name,
		Unit:      "",
		Threshold: 0.0,
		Channel:   "",
		ExpiresAt: 0,
		Status:    ManualEndlessAisleAssignmentStatusProposed,
	}
}

// ManualEndlessAisleAssignmentRule is a rule a manual endless aisle assignment must pass. Check returns its
// problems, or none.
type ManualEndlessAisleAssignmentRule interface {
	Check(item *ManualEndlessAisleAssignment) []string
}

type ManualEndlessAisleAssignmentUnitLengthRule struct {
	MaxLength int
}

var _ ManualEndlessAisleAssignmentRule = (*ManualEndlessAisleAssignmentUnitLengthRule)(nil)

func (m *ManualEndlessAisleAssignmentUnitLengthRule) Check(item *ManualEndlessAisleAssignment) []string {
	size := len(item.Unit)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualEndlessAisleAssignmentChannelLengthRule struct {
	MaxLength int
}

var _ ManualEndlessAisleAssignmentRule = (*ManualEndlessAisleAssignmentChannelLengthRule)(nil)

func (m *ManualEndlessAisleAssignmentChannelLengthRule) Check(item *ManualEndlessAisleAssignment) []string {
	size := len(item.Channel)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualEndlessAisleAssignmentAllowedChannelRule struct {
	Allowed []string
}

var _ ManualEndlessAisleAssignmentRule = (*ManualEndlessAisleAssignmentAllowedChannelRule)(nil)

func (m *ManualEndlessAisleAssignmentAllowedChannelRule) Check(item *ManualEndlessAisleAssignment) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is above maximum", item.Channel)}
	}
	return []string{}
}

type ManualEndlessAisleAssignmentRequiredChannelRule struct {
	Message string
}

var _ ManualEndlessAisleAssignmentRule = (*ManualEndlessAisleAssignmentRequiredChannelRule)(nil)

func (m *ManualEndlessAisleAssignmentRequiredChannelRule) Check(item *ManualEndlessAisleAssignment) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualEndlessAisleAssignmentRequiredUnitRule struct {
	Message string
}

var _ ManualEndlessAisleAssignmentRule = (*ManualEndlessAisleAssignmentRequiredUnitRule)(nil)

func (m *ManualEndlessAisleAssignmentRequiredUnitRule) Check(item *ManualEndlessAisleAssignment) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualEndlessAisleAssignmentValidator runs every rule of a manual endless aisle assignment.
type ManualEndlessAisleAssignmentValidator struct {
	Rules []ManualEndlessAisleAssignmentRule
}

func (m *ManualEndlessAisleAssignmentValidator) Validate(item *ManualEndlessAisleAssignment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualEndlessAisleAssignmentValidator) RequireValid(item *ManualEndlessAisleAssignment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualEndlessAisleAssignmentValidator) ValidateAll(items []*ManualEndlessAisleAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualEndlessAisleAssignmentValidator() *ManualEndlessAisleAssignmentValidator {
	return &ManualEndlessAisleAssignmentValidator{
		Rules: []ManualEndlessAisleAssignmentRule{
			&ManualEndlessAisleAssignmentUnitLengthRule{MaxLength: 3600},
			&ManualEndlessAisleAssignmentChannelLengthRule{MaxLength: 80},
			&ManualEndlessAisleAssignmentAllowedChannelRule{Allowed: []string{"batched"}},
			&ManualEndlessAisleAssignmentRequiredChannelRule{
				Message: "manual endless aisle assignment needs this field",
			},
			&ManualEndlessAisleAssignmentRequiredUnitRule{
				Message: "manual endless aisle assignment needs a value",
			},
		},
	}
}

// ManualEndlessAisleAssignmentStore keeps manual endless aisle assignments by code.
type ManualEndlessAisleAssignmentStore interface {
	Find(code string) (*ManualEndlessAisleAssignment, bool)
	Save(item *ManualEndlessAisleAssignment)
	Remove(code string) bool
	List() []*ManualEndlessAisleAssignment
}

// MemoryManualEndlessAisleAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryManualEndlessAisleAssignmentStore struct {
	Items map[string]*ManualEndlessAisleAssignment
	Order []string
}

var _ ManualEndlessAisleAssignmentStore = (*MemoryManualEndlessAisleAssignmentStore)(nil)

func (m *MemoryManualEndlessAisleAssignmentStore) Find(code string) (*ManualEndlessAisleAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualEndlessAisleAssignmentStore) Save(item *ManualEndlessAisleAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualEndlessAisleAssignmentStore) Remove(code string) bool {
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

func (m *MemoryManualEndlessAisleAssignmentStore) List() []*ManualEndlessAisleAssignment {
	out := []*ManualEndlessAisleAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualEndlessAisleAssignmentStore() ManualEndlessAisleAssignmentStore {
	return &MemoryManualEndlessAisleAssignmentStore{
		Items: map[string]*ManualEndlessAisleAssignment{},
		Order: []string{},
	}
}

// CachedManualEndlessAisleAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedManualEndlessAisleAssignmentStore struct {
	Inner  ManualEndlessAisleAssignmentStore
	Cache  *cache.TTLCache[*ManualEndlessAisleAssignment]
	Hits   int
	Misses int
}

var _ ManualEndlessAisleAssignmentStore = (*CachedManualEndlessAisleAssignmentStore)(nil)

func (c *CachedManualEndlessAisleAssignmentStore) Find(code string) (*ManualEndlessAisleAssignment, bool) {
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

func (c *CachedManualEndlessAisleAssignmentStore) Save(item *ManualEndlessAisleAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualEndlessAisleAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualEndlessAisleAssignmentStore) List() []*ManualEndlessAisleAssignment {
	return c.Inner.List()
}

func NewCachedManualEndlessAisleAssignmentStore(inner ManualEndlessAisleAssignmentStore, ttl int, clockValue clock.Clock) ManualEndlessAisleAssignmentStore {
	return &CachedManualEndlessAisleAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualEndlessAisleAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualEndlessAisleAssignmentQuery selects manual endless aisle assignments. Empty fields match all.
type ManualEndlessAisleAssignmentQuery struct {
	Unit         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (m *ManualEndlessAisleAssignmentQuery) Matches(item *ManualEndlessAisleAssignment) bool {
	if m.Unit != "" && text.Normalize(item.Unit) != text.Normalize(m.Unit) {
		return false
	}
	if item.ExpiresAt < m.MinExpiresAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualEndlessAisleAssignmentQuery) Apply(items []*ManualEndlessAisleAssignment) []*ManualEndlessAisleAssignment {
	matched := collections.Filter(items, func(candidate *ManualEndlessAisleAssignment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualEndlessAisleAssignments(store ManualEndlessAisleAssignmentStore, query *ManualEndlessAisleAssignmentQuery) []*ManualEndlessAisleAssignment {
	return query.Apply(store.List())
}

// ManualEndlessAisleAssignmentStep is one step of the manual endless aisle assignment calculation.
type ManualEndlessAisleAssignmentStep interface {
	Describe() string
	Adjust(item *ManualEndlessAisleAssignment, value float64) float64
}

type FlaggedManualEndlessAisleAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualEndlessAisleAssignmentStep = (*FlaggedManualEndlessAisleAssignmentAdjuster)(nil)

func (f *FlaggedManualEndlessAisleAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualEndlessAisleAssignmentAdjuster) Adjust(item *ManualEndlessAisleAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualEndlessAisleAssignmentAdjuster struct {
	Cap float64
}

var _ ManualEndlessAisleAssignmentStep = (*CapManualEndlessAisleAssignmentAdjuster)(nil)

func (c *CapManualEndlessAisleAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualEndlessAisleAssignmentAdjuster) Adjust(item *ManualEndlessAisleAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredManualEndlessAisleAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualEndlessAisleAssignmentStep = (*TieredManualEndlessAisleAssignmentAdjuster)(nil)

func (tmeaaa *TieredManualEndlessAisleAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmeaaa.Bounds))
}

func (tmeaaa *TieredManualEndlessAisleAssignmentAdjuster) Adjust(item *ManualEndlessAisleAssignment, value float64) float64 {
	for index := range len(tmeaaa.Bounds) {
		if value <= tmeaaa.Bounds[index] && index < len(tmeaaa.Rates) {
			return value * tmeaaa.Rates[index]
		}
	}
	return value
}

// ManualEndlessAisleAssignmentEngine runs the manual endless aisle assignment steps in order and keeps a
// trace of each.
type ManualEndlessAisleAssignmentEngine struct {
	Steps   []ManualEndlessAisleAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualEndlessAisleAssignmentEngine) Price(item *ManualEndlessAisleAssignment) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualEndlessAisleAssignmentEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualEndlessAisleAssignmentEngine) EvaluateAll(items []*ManualEndlessAisleAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualEndlessAisleAssignmentEngine(flagsValue *flags.Registry) *ManualEndlessAisleAssignmentEngine {
	return &ManualEndlessAisleAssignmentEngine{
		Steps: []ManualEndlessAisleAssignmentStep{
			&FlaggedManualEndlessAisleAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-endless-aisle-assignment-tiered",
				Percent: -8.4,
			},
			&CapManualEndlessAisleAssignmentAdjuster{Cap: 34882.0},
			&TieredManualEndlessAisleAssignmentAdjuster{
				Bounds: []float64{4793.0, 5105.0},
				Rates:  []float64{0.86, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 46155.5,
	}
}

// ManualEndlessAisleAssignmentService moves manual endless aisle assignments through their life cycle and
// keeps a journal of what it did.
type ManualEndlessAisleAssignmentService struct {
	Store     ManualEndlessAisleAssignmentStore
	Validator *ManualEndlessAisleAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualEndlessAisleAssignmentEngine
}

func (m *ManualEndlessAisleAssignmentService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualEndlessAisleAssignmentService) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual endless aisle assignment %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualEndlessAisleAssignmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *ManualEndlessAisleAssignmentService) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual endless aisle assignment %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualEndlessAisleAssignmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *ManualEndlessAisleAssignmentService) Evaluate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual endless aisle assignment %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualEndlessAisleAssignmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewManualEndlessAisleAssignmentService(store ManualEndlessAisleAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualEndlessAisleAssignmentService {
	return &ManualEndlessAisleAssignmentService{
		Store:     store,
		Validator: DefaultManualEndlessAisleAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualEndlessAisleAssignmentEngine(flagsValue),
	}
}

func ManualEndlessAisleAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeManualEndlessAisleAssignment runs the default retry policy against a probe that succeeds late.
func ProbeManualEndlessAisleAssignment() int {
	policy := retry.DefaultPolicy("manual-endless-aisle-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualEndlessAisleAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeManualEndlessAisleAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
