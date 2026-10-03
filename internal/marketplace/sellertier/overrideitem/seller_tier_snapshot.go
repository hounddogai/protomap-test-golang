package overrideitem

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

// SellerTierSnapshotStatus where a seller tier snapshot is in its life cycle.
type SellerTierSnapshotStatus string

const (
	SellerTierSnapshotStatusRequested SellerTierSnapshotStatus = "requested"
	SellerTierSnapshotStatusGranted   SellerTierSnapshotStatus = "granted"
	SellerTierSnapshotStatusRevoked   SellerTierSnapshotStatus = "revoked"
	SellerTierSnapshotStatusExpired   SellerTierSnapshotStatus = "expired"
)

// SellerTierSnapshot is the record of a seller tier snapshot and its current status.
type SellerTierSnapshot struct {
	Code       string
	Title      string
	Pinned     bool
	Revision   int
	BasketSize int
	Country    string
	Status     SellerTierSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierSnapshot) IsTerminal() bool {
	switch s.Status {
	case SellerTierSnapshotStatusExpired:
		return true
	}
	return false
}

func (s *SellerTierSnapshot) CanMoveTo(next SellerTierSnapshotStatus) bool {
	switch s.Status {
	case SellerTierSnapshotStatusRequested:
		return next == SellerTierSnapshotStatusRevoked || next == SellerTierSnapshotStatusExpired
	case SellerTierSnapshotStatusGranted:
		return next == SellerTierSnapshotStatusRevoked || next == SellerTierSnapshotStatusExpired
	case SellerTierSnapshotStatusRevoked:
		switch next {
		case SellerTierSnapshotStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierSnapshot) MoveTo(next SellerTierSnapshotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier snapshot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SellerTierSnapshot) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *SellerTierSnapshot) NetLoad() float64 {
	return math.Round((float64(s.Revision)-float64(s.BasketSize))*100) / 100
}

func (s *SellerTierSnapshot) Copy() *SellerTierSnapshot {
	return &SellerTierSnapshot{
		Code:       s.Code,
		Title:      s.Title,
		Pinned:     s.Pinned,
		Revision:   s.Revision,
		BasketSize: s.BasketSize,
		Country:    s.Country,
		Status:     s.Status,
	}
}

func (s *SellerTierSnapshot) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSellerTierSnapshot starts a seller tier snapshot in status requested.
func NewSellerTierSnapshot(code string, title string) *SellerTierSnapshot {
	return &SellerTierSnapshot{
		Code:       code,
		Title:      title,
		Pinned:     false,
		Revision:   0,
		BasketSize: 0,
		Country:    "",
		Status:     SellerTierSnapshotStatusRequested,
	}
}

// SellerTierSnapshotRule is a rule a seller tier snapshot must pass. Check returns its problems, or none.
type SellerTierSnapshotRule interface {
	Check(item *SellerTierSnapshot) []string
}

type SellerTierSnapshotBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotBasketSizeRangeRule)(nil)

func (s *SellerTierSnapshotBasketSizeRangeRule) Check(item *SellerTierSnapshot) []string {
	value := item.BasketSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierSnapshotRequiredTitleRule struct {
	Message string
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotRequiredTitleRule)(nil)

func (s *SellerTierSnapshotRequiredTitleRule) Check(item *SellerTierSnapshot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierSnapshotPinnedGuardRule struct {
	Limit int
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotPinnedGuardRule)(nil)

func (s *SellerTierSnapshotPinnedGuardRule) Check(item *SellerTierSnapshot) []string {
	if item.Pinned && item.Revision > s.Limit {
		return []string{fmt.Sprintf("revision %v exceeds %v while pinned", item.Revision, s.Limit)}
	}
	return []string{}
}

type SellerTierSnapshotRequiredCodeRule struct {
	Message string
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotRequiredCodeRule)(nil)

func (s *SellerTierSnapshotRequiredCodeRule) Check(item *SellerTierSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierSnapshotRevisionRangeRule struct {
	Min int
	Max int
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotRevisionRangeRule)(nil)

func (s *SellerTierSnapshotRevisionRangeRule) Check(item *SellerTierSnapshot) []string {
	value := item.Revision
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierSnapshotAllowedCodeRule struct {
	Allowed []string
}

var _ SellerTierSnapshotRule = (*SellerTierSnapshotAllowedCodeRule)(nil)

func (s *SellerTierSnapshotAllowedCodeRule) Check(item *SellerTierSnapshot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// SellerTierSnapshotValidator runs every rule of a seller tier snapshot.
type SellerTierSnapshotValidator struct {
	Rules []SellerTierSnapshotRule
}

func (s *SellerTierSnapshotValidator) Validate(item *SellerTierSnapshot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierSnapshotValidator) RequireValid(item *SellerTierSnapshot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierSnapshotValidator) ValidateAll(items []*SellerTierSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierSnapshotValidator() *SellerTierSnapshotValidator {
	return &SellerTierSnapshotValidator{
		Rules: []SellerTierSnapshotRule{
			&SellerTierSnapshotBasketSizeRangeRule{Min: 80, Max: 120},
			&SellerTierSnapshotRequiredTitleRule{Message: "seller tier snapshot needs a value"},
			&SellerTierSnapshotPinnedGuardRule{Limit: 1000},
			&SellerTierSnapshotRequiredCodeRule{Message: "seller tier snapshot needs this field"},
			&SellerTierSnapshotRevisionRangeRule{Min: 64, Max: 64},
			&SellerTierSnapshotAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// SellerTierSnapshotStore keeps seller tier snapshots by code.
type SellerTierSnapshotStore interface {
	Find(code string) (*SellerTierSnapshot, bool)
	Save(item *SellerTierSnapshot)
	Remove(code string) bool
	List() []*SellerTierSnapshot
}

// MemorySellerTierSnapshotStore keeps records in memory, in the order they were first saved.
type MemorySellerTierSnapshotStore struct {
	Items map[string]*SellerTierSnapshot
	Order []string
}

var _ SellerTierSnapshotStore = (*MemorySellerTierSnapshotStore)(nil)

func (m *MemorySellerTierSnapshotStore) Find(code string) (*SellerTierSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierSnapshotStore) Save(item *SellerTierSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierSnapshotStore) Remove(code string) bool {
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

func (m *MemorySellerTierSnapshotStore) List() []*SellerTierSnapshot {
	out := []*SellerTierSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierSnapshotStore() SellerTierSnapshotStore {
	return &MemorySellerTierSnapshotStore{Items: map[string]*SellerTierSnapshot{}, Order: []string{}}
}

// CachedSellerTierSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierSnapshotStore struct {
	Inner  SellerTierSnapshotStore
	Cache  *cache.TTLCache[*SellerTierSnapshot]
	Hits   int
	Misses int
}

var _ SellerTierSnapshotStore = (*CachedSellerTierSnapshotStore)(nil)

func (c *CachedSellerTierSnapshotStore) Find(code string) (*SellerTierSnapshot, bool) {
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

func (c *CachedSellerTierSnapshotStore) Save(item *SellerTierSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierSnapshotStore) List() []*SellerTierSnapshot {
	return c.Inner.List()
}

func NewCachedSellerTierSnapshotStore(inner SellerTierSnapshotStore, ttl int, clockValue clock.Clock) SellerTierSnapshotStore {
	return &CachedSellerTierSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierSnapshotQuery selects seller tier snapshots. Empty fields match all.
type SellerTierSnapshotQuery struct {
	Country     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *SellerTierSnapshotQuery) Matches(item *SellerTierSnapshot) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierSnapshotQuery) Apply(items []*SellerTierSnapshot) []*SellerTierSnapshot {
	matched := collections.Filter(items, func(candidate *SellerTierSnapshot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierSnapshots(store SellerTierSnapshotStore, query *SellerTierSnapshotQuery) []*SellerTierSnapshot {
	return query.Apply(store.List())
}

// SellerTierSnapshotStep is one step of the seller tier snapshot calculation.
type SellerTierSnapshotStep interface {
	Describe() string
	Adjust(item *SellerTierSnapshot, value float64) float64
}

type CountrySellerTierSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierSnapshotStep = (*CountrySellerTierSnapshotAdjuster)(nil)

func (c *CountrySellerTierSnapshotAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySellerTierSnapshotAdjuster) Adjust(item *SellerTierSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSellerTierSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierSnapshotStep = (*TieredSellerTierSnapshotAdjuster)(nil)

func (tstsa *TieredSellerTierSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstsa.Bounds))
}

func (tstsa *TieredSellerTierSnapshotAdjuster) Adjust(item *SellerTierSnapshot, value float64) float64 {
	for index := range len(tstsa.Bounds) {
		if value <= tstsa.Bounds[index] && index < len(tstsa.Rates) {
			return value * tstsa.Rates[index]
		}
	}
	return value
}

type FlaggedSellerTierSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierSnapshotStep = (*FlaggedSellerTierSnapshotAdjuster)(nil)

func (f *FlaggedSellerTierSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierSnapshotAdjuster) Adjust(item *SellerTierSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSellerTierSnapshotAdjuster struct {
	Minimum float64
}

var _ SellerTierSnapshotStep = (*MinimumSellerTierSnapshotAdjuster)(nil)

func (m *MinimumSellerTierSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierSnapshotAdjuster) Adjust(item *SellerTierSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSellerTierSnapshotAdjuster struct {
	Percent float64
}

var _ SellerTierSnapshotStep = (*PercentSellerTierSnapshotAdjuster)(nil)

func (p *PercentSellerTierSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierSnapshotAdjuster) Adjust(item *SellerTierSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SellerTierSnapshotEngine runs the seller tier snapshot steps in order and keeps a trace of each.
type SellerTierSnapshotEngine struct {
	Steps   []SellerTierSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierSnapshotEngine) Run(item *SellerTierSnapshot) float64 {
	current := item.NetLoad()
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

func (s *SellerTierSnapshotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierSnapshotEngine) EvaluateAll(items []*SellerTierSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSellerTierSnapshotEngine(flagsValue *flags.Registry) *SellerTierSnapshotEngine {
	return &SellerTierSnapshotEngine{
		Steps: []SellerTierSnapshotStep{
			&CountrySellerTierSnapshotAdjuster{
				Factors: map[string]float64{"online": 1.26, "north": 0.97, "south": 1.34},
			},
			&TieredSellerTierSnapshotAdjuster{Bounds: []float64{4786.0, 5336.0}, Rates: []float64{0.87, 0.91}},
			&FlaggedSellerTierSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-snapshot-strict",
				Percent: 8.2,
			},
			&MinimumSellerTierSnapshotAdjuster{Minimum: 24.4},
			&PercentSellerTierSnapshotAdjuster{Percent: 12.1},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 69909.7,
	}
}

// SellerTierSnapshotService moves seller tier snapshots through their life cycle and keeps a journal of what
// it did.
type SellerTierSnapshotService struct {
	Store     SellerTierSnapshotStore
	Validator *SellerTierSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierSnapshotEngine
}

func (s *SellerTierSnapshotService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierSnapshotService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier snapshot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierSnapshotStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SellerTierSnapshotService) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier snapshot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierSnapshotStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SellerTierSnapshotService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier snapshot %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierSnapshotService) Audit(cutoff int) int {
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

func NewSellerTierSnapshotService(store SellerTierSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierSnapshotService {
	return &SellerTierSnapshotService{
		Store:     store,
		Validator: DefaultSellerTierSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierSnapshotEngine(flagsValue),
	}
}

// ProbeSellerTierSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierSnapshot() int {
	policy := retry.DefaultPolicy("seller-tier-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SellerTierSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
