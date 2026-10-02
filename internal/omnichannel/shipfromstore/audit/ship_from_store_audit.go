// Package audit holds the ship from store audit records of omnichannel's ship from store work, and the rules,
// stores, and calculations around them.
package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreAuditStatus where a ship from store audit is in its life cycle.
type ShipFromStoreAuditStatus string

const (
	ShipFromStoreAuditStatusDraft     ShipFromStoreAuditStatus = "draft"
	ShipFromStoreAuditStatusPending   ShipFromStoreAuditStatus = "pending"
	ShipFromStoreAuditStatusActive    ShipFromStoreAuditStatus = "active"
	ShipFromStoreAuditStatusSuspended ShipFromStoreAuditStatus = "suspended"
	ShipFromStoreAuditStatusClosed    ShipFromStoreAuditStatus = "closed"
)

// ShipFromStoreAudit is the record of a ship from store audit and its current status.
type ShipFromStoreAudit struct {
	Code         string
	Label        string
	Segment      string
	Ceiling      float64
	Quantity     int
	ListPrice    float64
	Attempts     int
	ShelfCode    string
	ReorderPoint int
	Priority     int
	Status       ShipFromStoreAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreAudit) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreAuditStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreAudit) CanMoveTo(next ShipFromStoreAuditStatus) bool {
	switch s.Status {
	case ShipFromStoreAuditStatusDraft:
		switch next {
		case ShipFromStoreAuditStatusPending, ShipFromStoreAuditStatusClosed:
			return true
		}
		return false
	case ShipFromStoreAuditStatusPending:
		switch next {
		case ShipFromStoreAuditStatusSuspended:
			return true
		}
		return false
	case ShipFromStoreAuditStatusActive:
		switch next {
		case ShipFromStoreAuditStatusSuspended:
			return true
		}
		return false
	case ShipFromStoreAuditStatusSuspended:
		return next == ShipFromStoreAuditStatusClosed
	}
	return false
}

func (s *ShipFromStoreAudit) MoveTo(next ShipFromStoreAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreAudit) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShipFromStoreAudit) ProjectedTotal() float64 {
	return math.Round((float64(s.Attempts)+s.Ceiling)*100) / 100
}

func (s *ShipFromStoreAudit) Copy() *ShipFromStoreAudit {
	return &ShipFromStoreAudit{
		Code:         s.Code,
		Label:        s.Label,
		Segment:      s.Segment,
		Ceiling:      s.Ceiling,
		Quantity:     s.Quantity,
		ListPrice:    s.ListPrice,
		Attempts:     s.Attempts,
		ShelfCode:    s.ShelfCode,
		ReorderPoint: s.ReorderPoint,
		Priority:     s.Priority,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreAudit) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewShipFromStoreAudit starts a ship from store audit in status draft.
func NewShipFromStoreAudit(code string, label string) *ShipFromStoreAudit {
	return &ShipFromStoreAudit{
		Code:         code,
		Label:        label,
		Segment:      "",
		Ceiling:      0.0,
		Quantity:     0,
		ListPrice:    0.0,
		Attempts:     0,
		ShelfCode:    "",
		ReorderPoint: 0,
		Priority:     0,
		Status:       ShipFromStoreAuditStatusDraft,
	}
}

// ShipFromStoreAuditRule is a rule a ship from store audit must pass. Check returns its problems, or none.
type ShipFromStoreAuditRule interface {
	Check(item *ShipFromStoreAudit) []string
}

type ShipFromStoreAuditCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreAuditRule = (*ShipFromStoreAuditCodeLengthRule)(nil)

func (s *ShipFromStoreAuditCodeLengthRule) Check(item *ShipFromStoreAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreAuditShelfCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreAuditRule = (*ShipFromStoreAuditShelfCodeLengthRule)(nil)

func (s *ShipFromStoreAuditShelfCodeLengthRule) Check(item *ShipFromStoreAudit) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreAuditAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreAuditRule = (*ShipFromStoreAuditAttemptsRangeRule)(nil)

func (s *ShipFromStoreAuditAttemptsRangeRule) Check(item *ShipFromStoreAudit) []string {
	value := item.Attempts
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShipFromStoreAuditValidator runs every rule of a ship from store audit.
type ShipFromStoreAuditValidator struct {
	Rules []ShipFromStoreAuditRule
}

func (s *ShipFromStoreAuditValidator) Validate(item *ShipFromStoreAudit) []string {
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

func (s *ShipFromStoreAuditValidator) RequireValid(item *ShipFromStoreAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreAuditValidator) ValidateAll(items []*ShipFromStoreAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreAuditValidator() *ShipFromStoreAuditValidator {
	return &ShipFromStoreAuditValidator{
		Rules: []ShipFromStoreAuditRule{
			&ShipFromStoreAuditCodeLengthRule{MaxLength: 3600},
			&ShipFromStoreAuditShelfCodeLengthRule{MaxLength: 120},
			&ShipFromStoreAuditAttemptsRangeRule{Min: 80, Max: 3600},
		},
	}
}

// ShipFromStoreAuditStore keeps ship from store audits by code.
type ShipFromStoreAuditStore interface {
	Find(code string) (*ShipFromStoreAudit, bool)
	Save(item *ShipFromStoreAudit)
	Remove(code string) bool
	List() []*ShipFromStoreAudit
}

// MemoryShipFromStoreAuditStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreAuditStore struct {
	Items map[string]*ShipFromStoreAudit
	Order []string
}

var _ ShipFromStoreAuditStore = (*MemoryShipFromStoreAuditStore)(nil)

func (m *MemoryShipFromStoreAuditStore) Find(code string) (*ShipFromStoreAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreAuditStore) Save(item *ShipFromStoreAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreAuditStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreAuditStore) List() []*ShipFromStoreAudit {
	out := []*ShipFromStoreAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreAuditStore() ShipFromStoreAuditStore {
	return &MemoryShipFromStoreAuditStore{Items: map[string]*ShipFromStoreAudit{}, Order: []string{}}
}

// CachedShipFromStoreAuditStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreAuditStore struct {
	Inner  ShipFromStoreAuditStore
	Cache  *cache.TTLCache[*ShipFromStoreAudit]
	Hits   int
	Misses int
}

var _ ShipFromStoreAuditStore = (*CachedShipFromStoreAuditStore)(nil)

func (c *CachedShipFromStoreAuditStore) Find(code string) (*ShipFromStoreAudit, bool) {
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

func (c *CachedShipFromStoreAuditStore) Save(item *ShipFromStoreAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreAuditStore) List() []*ShipFromStoreAudit {
	return c.Inner.List()
}

func NewCachedShipFromStoreAuditStore(inner ShipFromStoreAuditStore, ttl int, clockValue clock.Clock) ShipFromStoreAuditStore {
	return &CachedShipFromStoreAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreAuditQuery selects ship from store audits. Empty fields match all.
type ShipFromStoreAuditQuery struct {
	Segment     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ShipFromStoreAuditQuery) Matches(item *ShipFromStoreAudit) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreAuditQuery) Apply(items []*ShipFromStoreAudit) []*ShipFromStoreAudit {
	matched := collections.Filter(items, func(candidate *ShipFromStoreAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreAudits(store ShipFromStoreAuditStore, query *ShipFromStoreAuditQuery) []*ShipFromStoreAudit {
	return query.Apply(store.List())
}

// ShipFromStoreAuditFactor is one step of the ship from store audit calculation.
type ShipFromStoreAuditFactor interface {
	Describe() string
	Adjust(item *ShipFromStoreAudit, value float64) float64
}

type FlaggedShipFromStoreAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreAuditFactor = (*FlaggedShipFromStoreAuditAdjuster)(nil)

func (f *FlaggedShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingShipFromStoreAuditAdjuster struct {
	Step float64
}

var _ ShipFromStoreAuditFactor = (*RoundingShipFromStoreAuditAdjuster)(nil)

func (r *RoundingShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentShipFromStoreAuditAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreAuditFactor = (*SegmentShipFromStoreAuditAdjuster)(nil)

func (s *SegmentShipFromStoreAuditAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredShipFromStoreAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreAuditFactor = (*TieredShipFromStoreAuditAdjuster)(nil)

func (tsfsaa *TieredShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsaa.Bounds))
}

func (tsfsaa *TieredShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	for index := range len(tsfsaa.Bounds) {
		if value <= tsfsaa.Bounds[index] && index < len(tsfsaa.Rates) {
			return value * tsfsaa.Rates[index]
		}
	}
	return value
}

type MinimumShipFromStoreAuditAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreAuditFactor = (*MinimumShipFromStoreAuditAdjuster)(nil)

func (m *MinimumShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentShipFromStoreAuditAdjuster struct {
	Percent float64
}

var _ ShipFromStoreAuditFactor = (*PercentShipFromStoreAuditAdjuster)(nil)

func (p *PercentShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreAuditAdjuster) Adjust(item *ShipFromStoreAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShipFromStoreAuditEngine runs the ship from store audit steps in order and keeps a trace of each.
type ShipFromStoreAuditEngine struct {
	Steps   []ShipFromStoreAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreAuditEngine) Price(item *ShipFromStoreAudit) float64 {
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

func (s *ShipFromStoreAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreAuditEngine) EvaluateAll(items []*ShipFromStoreAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreAuditEngine(flagsValue *flags.Registry) *ShipFromStoreAuditEngine {
	return &ShipFromStoreAuditEngine{
		Steps: []ShipFromStoreAuditFactor{
			&FlaggedShipFromStoreAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-audit-global",
				Percent: -3.3,
			},
			&RoundingShipFromStoreAuditAdjuster{Step: 5.0},
			&SegmentShipFromStoreAuditAdjuster{Factors: map[string]float64{"central": 1.05, "north": 1.07}},
			&TieredShipFromStoreAuditAdjuster{Bounds: []float64{4958.0, 9208.0}, Rates: []float64{1.0, 1.03}},
			&MinimumShipFromStoreAuditAdjuster{Minimum: 27.9},
			&PercentShipFromStoreAuditAdjuster{Percent: 8.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 22093.5,
	}
}

// ShipFromStoreAuditDesk moves ship from store audits through their life cycle and keeps a journal of what it
// did.
type ShipFromStoreAuditDesk struct {
	Store     ShipFromStoreAuditStore
	Validator *ShipFromStoreAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreAuditEngine
}

func (s *ShipFromStoreAuditDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreAuditDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreAuditStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShipFromStoreAuditDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreAuditStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShipFromStoreAuditDesk) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store audit %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreAuditDesk) Sweep(cutoff int) int {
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

func NewShipFromStoreAuditDesk(store ShipFromStoreAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShipFromStoreAuditDesk {
	return &ShipFromStoreAuditDesk{
		Store:     store,
		Validator: DefaultShipFromStoreAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreAuditEngine(flagsValue),
	}
}

func ShipFromStoreAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeShipFromStoreAudit runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreAudit() int {
	policy := retry.DefaultPolicy("ship-from-store-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
