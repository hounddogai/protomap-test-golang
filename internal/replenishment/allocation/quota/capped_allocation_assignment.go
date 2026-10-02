package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedAllocationAssignmentStatus where a capped allocation assignment is in its life cycle.
type CappedAllocationAssignmentStatus string

const (
	CappedAllocationAssignmentStatusNew     CappedAllocationAssignmentStatus = "new"
	CappedAllocationAssignmentStatusQueued  CappedAllocationAssignmentStatus = "queued"
	CappedAllocationAssignmentStatusRunning CappedAllocationAssignmentStatus = "running"
	CappedAllocationAssignmentStatusDone    CappedAllocationAssignmentStatus = "done"
	CappedAllocationAssignmentStatusFailed  CappedAllocationAssignmentStatus = "failed"
)

// CappedAllocationAssignment is one capped allocation assignment, with what the planners need to act on it.
type CappedAllocationAssignment struct {
	Code       string
	Title      string
	Segment    string
	StartsAt   int
	ExpiresAt  int
	OwnerID    string
	Budget     float64
	Unit       string
	MarginRate float64
	UpdatedAt  int
	Status     CappedAllocationAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAllocationAssignment) IsTerminal() bool {
	switch c.Status {
	case CappedAllocationAssignmentStatusFailed:
		return true
	}
	return false
}

func (c *CappedAllocationAssignment) CanMoveTo(next CappedAllocationAssignmentStatus) bool {
	switch c.Status {
	case CappedAllocationAssignmentStatusNew:
		switch next {
		case CappedAllocationAssignmentStatusRunning, CappedAllocationAssignmentStatusFailed:
			return true
		}
		return false
	case CappedAllocationAssignmentStatusQueued:
		switch next {
		case CappedAllocationAssignmentStatusRunning, CappedAllocationAssignmentStatusDone:
			return true
		}
		return false
	case CappedAllocationAssignmentStatusRunning:
		return next == CappedAllocationAssignmentStatusDone
	case CappedAllocationAssignmentStatusDone:
		return next == CappedAllocationAssignmentStatusFailed
	}
	return false
}

func (c *CappedAllocationAssignment) MoveTo(next CappedAllocationAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped allocation assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedAllocationAssignment) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CappedAllocationAssignment) AdjustedTotal() float64 {
	return math.Round(float64(c.UpdatedAt)*c.Budget*100) / 100
}

func (c *CappedAllocationAssignment) Copy() *CappedAllocationAssignment {
	return &CappedAllocationAssignment{
		Code:       c.Code,
		Title:      c.Title,
		Segment:    c.Segment,
		StartsAt:   c.StartsAt,
		ExpiresAt:  c.ExpiresAt,
		OwnerID:    c.OwnerID,
		Budget:     c.Budget,
		Unit:       c.Unit,
		MarginRate: c.MarginRate,
		UpdatedAt:  c.UpdatedAt,
		Status:     c.Status,
	}
}

func (c *CappedAllocationAssignment) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCappedAllocationAssignment starts a capped allocation assignment in status new.
func NewCappedAllocationAssignment(code string, title string) *CappedAllocationAssignment {
	return &CappedAllocationAssignment{
		Code:       code,
		Title:      title,
		Segment:    "",
		StartsAt:   0,
		ExpiresAt:  0,
		OwnerID:    "",
		Budget:     0.0,
		Unit:       "",
		MarginRate: 0.0,
		UpdatedAt:  0,
		Status:     CappedAllocationAssignmentStatusNew,
	}
}

// CappedAllocationAssignmentRule is a rule a capped allocation assignment must pass. Check returns its
// problems, or none.
type CappedAllocationAssignmentRule interface {
	Check(item *CappedAllocationAssignment) []string
}

type CappedAllocationAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ CappedAllocationAssignmentRule = (*CappedAllocationAssignmentCodeLengthRule)(nil)

func (c *CappedAllocationAssignmentCodeLengthRule) Check(item *CappedAllocationAssignment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAllocationAssignmentOwnerIDLengthRule struct {
	MaxLength int
}

var _ CappedAllocationAssignmentRule = (*CappedAllocationAssignmentOwnerIDLengthRule)(nil)

func (c *CappedAllocationAssignmentOwnerIDLengthRule) Check(item *CappedAllocationAssignment) []string {
	size := len(item.OwnerID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAllocationAssignmentRequiredSegmentRule struct {
	Message string
}

var _ CappedAllocationAssignmentRule = (*CappedAllocationAssignmentRequiredSegmentRule)(nil)

func (c *CappedAllocationAssignmentRequiredSegmentRule) Check(item *CappedAllocationAssignment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedAllocationAssignmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ CappedAllocationAssignmentRule = (*CappedAllocationAssignmentStartsAtRangeRule)(nil)

func (c *CappedAllocationAssignmentStartsAtRangeRule) Check(item *CappedAllocationAssignment) []string {
	value := item.StartsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedAllocationAssignmentTitleLengthRule struct {
	MaxLength int
}

var _ CappedAllocationAssignmentRule = (*CappedAllocationAssignmentTitleLengthRule)(nil)

func (c *CappedAllocationAssignmentTitleLengthRule) Check(item *CappedAllocationAssignment) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedAllocationAssignmentValidator runs every rule of a capped allocation assignment.
type CappedAllocationAssignmentValidator struct {
	Rules []CappedAllocationAssignmentRule
}

func (c *CappedAllocationAssignmentValidator) Validate(item *CappedAllocationAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedAllocationAssignmentValidator) RequireValid(item *CappedAllocationAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAllocationAssignmentValidator) ValidateAll(items []*CappedAllocationAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAllocationAssignmentValidator() *CappedAllocationAssignmentValidator {
	return &CappedAllocationAssignmentValidator{
		Rules: []CappedAllocationAssignmentRule{
			&CappedAllocationAssignmentCodeLengthRule{MaxLength: 120},
			&CappedAllocationAssignmentOwnerIDLengthRule{MaxLength: 16},
			&CappedAllocationAssignmentRequiredSegmentRule{
				Message: "capped allocation assignment needs an entry",
			},
			&CappedAllocationAssignmentStartsAtRangeRule{Min: 16, Max: 64},
			&CappedAllocationAssignmentTitleLengthRule{MaxLength: 3600},
		},
	}
}

// CappedAllocationAssignmentStore keeps capped allocation assignments by code.
type CappedAllocationAssignmentStore interface {
	Find(code string) (*CappedAllocationAssignment, bool)
	Save(item *CappedAllocationAssignment)
	Remove(code string) bool
	List() []*CappedAllocationAssignment
}

// MemoryCappedAllocationAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedAllocationAssignmentStore struct {
	Items map[string]*CappedAllocationAssignment
	Order []string
}

var _ CappedAllocationAssignmentStore = (*MemoryCappedAllocationAssignmentStore)(nil)

func (m *MemoryCappedAllocationAssignmentStore) Find(code string) (*CappedAllocationAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedAllocationAssignmentStore) Save(item *CappedAllocationAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedAllocationAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCappedAllocationAssignmentStore) List() []*CappedAllocationAssignment {
	out := []*CappedAllocationAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedAllocationAssignmentStore() CappedAllocationAssignmentStore {
	return &MemoryCappedAllocationAssignmentStore{
		Items: map[string]*CappedAllocationAssignment{},
		Order: []string{},
	}
}

// CachedCappedAllocationAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedAllocationAssignmentStore struct {
	Inner  CappedAllocationAssignmentStore
	Cache  *cache.TTLCache[*CappedAllocationAssignment]
	Hits   int
	Misses int
}

var _ CappedAllocationAssignmentStore = (*CachedCappedAllocationAssignmentStore)(nil)

func (c *CachedCappedAllocationAssignmentStore) Find(code string) (*CappedAllocationAssignment, bool) {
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

func (c *CachedCappedAllocationAssignmentStore) Save(item *CappedAllocationAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedAllocationAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedAllocationAssignmentStore) List() []*CappedAllocationAssignment {
	return c.Inner.List()
}

func NewCachedCappedAllocationAssignmentStore(inner CappedAllocationAssignmentStore, ttl int, clockValue clock.Clock) CappedAllocationAssignmentStore {
	return &CachedCappedAllocationAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedAllocationAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedAllocationAssignmentQuery selects capped allocation assignments. Empty fields match all.
type CappedAllocationAssignmentQuery struct {
	Segment      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *CappedAllocationAssignmentQuery) Matches(item *CappedAllocationAssignment) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedAllocationAssignmentQuery) Apply(items []*CappedAllocationAssignment) []*CappedAllocationAssignment {
	matched := collections.Filter(items, func(candidate *CappedAllocationAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedAllocationAssignments(store CappedAllocationAssignmentStore, query *CappedAllocationAssignmentQuery) []*CappedAllocationAssignment {
	return query.Apply(store.List())
}

// CappedAllocationAssignmentFactor is one step of the capped allocation assignment calculation.
type CappedAllocationAssignmentFactor interface {
	Describe() string
	Adjust(item *CappedAllocationAssignment, value float64) float64
}

type CappedAllocationAssignmentBudgetOffsetAdjuster struct {
	Weight float64
}

var _ CappedAllocationAssignmentFactor = (*CappedAllocationAssignmentBudgetOffsetAdjuster)(nil)

func (c *CappedAllocationAssignmentBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", c.Weight)
}

func (c *CappedAllocationAssignmentBudgetOffsetAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	return value + item.Budget*c.Weight
}

type SegmentCappedAllocationAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ CappedAllocationAssignmentFactor = (*SegmentCappedAllocationAssignmentAdjuster)(nil)

func (s *SegmentCappedAllocationAssignmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentCappedAllocationAssignmentAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCappedAllocationAssignmentAdjuster struct {
	Minimum float64
}

var _ CappedAllocationAssignmentFactor = (*MinimumCappedAllocationAssignmentAdjuster)(nil)

func (m *MinimumCappedAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedAllocationAssignmentAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedAllocationAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedAllocationAssignmentFactor = (*FlaggedCappedAllocationAssignmentAdjuster)(nil)

func (f *FlaggedCappedAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedAllocationAssignmentAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedAllocationAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedAllocationAssignmentFactor = (*TieredCappedAllocationAssignmentAdjuster)(nil)

func (tcaaa *TieredCappedAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaaa.Bounds))
}

func (tcaaa *TieredCappedAllocationAssignmentAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	for index := range len(tcaaa.Bounds) {
		if value <= tcaaa.Bounds[index] && index < len(tcaaa.Rates) {
			return value * tcaaa.Rates[index]
		}
	}
	return value
}

type CapCappedAllocationAssignmentAdjuster struct {
	Cap float64
}

var _ CappedAllocationAssignmentFactor = (*CapCappedAllocationAssignmentAdjuster)(nil)

func (c *CapCappedAllocationAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedAllocationAssignmentAdjuster) Adjust(item *CappedAllocationAssignment, value float64) float64 {
	return min(value, c.Cap)
}

// CappedAllocationAssignmentEngine runs the capped allocation assignment steps in order and keeps a trace of
// each.
type CappedAllocationAssignmentEngine struct {
	Steps   []CappedAllocationAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedAllocationAssignmentEngine) Evaluate(item *CappedAllocationAssignment) float64 {
	current := item.AdjustedTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedAllocationAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedAllocationAssignmentEngine) EvaluateAll(items []*CappedAllocationAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedAllocationAssignmentEngine(flagsValue *flags.Registry) *CappedAllocationAssignmentEngine {
	return &CappedAllocationAssignmentEngine{
		Steps: []CappedAllocationAssignmentFactor{
			&CappedAllocationAssignmentBudgetOffsetAdjuster{Weight: 0.05},
			&SegmentCappedAllocationAssignmentAdjuster{Factors: map[string]float64{"retail": 0.74}},
			&MinimumCappedAllocationAssignmentAdjuster{Minimum: 11.6},
			&FlaggedCappedAllocationAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-allocation-assignment-fallback",
				Percent: -5.9,
			},
			&TieredCappedAllocationAssignmentAdjuster{
				Bounds: []float64{5485.0, 5934.0},
				Rates:  []float64{0.92, 0.94},
			},
			&CapCappedAllocationAssignmentAdjuster{Cap: 10830.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 70283.8,
	}
}

// CappedAllocationAssignmentService moves capped allocation assignments through their life cycle and keeps a
// journal of what it did.
type CappedAllocationAssignmentService struct {
	Store     CappedAllocationAssignmentStore
	Validator *CappedAllocationAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedAllocationAssignmentEngine
}

func (c *CappedAllocationAssignmentService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedAllocationAssignmentService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped allocation assignment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedAllocationAssignmentStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CappedAllocationAssignmentService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped allocation assignment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedAllocationAssignmentStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CappedAllocationAssignmentService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped allocation assignment %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedAllocationAssignmentService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedAllocationAssignmentService(store CappedAllocationAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedAllocationAssignmentService {
	return &CappedAllocationAssignmentService{
		Store:     store,
		Validator: DefaultCappedAllocationAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedAllocationAssignmentEngine(flagsValue),
	}
}

func CappedAllocationAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// CappedAllocationAssignmentBudgetFit counts how many amounts fit in a budget of 79069.0, in order.
func CappedAllocationAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 79069.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
