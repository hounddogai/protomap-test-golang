package agreement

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

// AdaptiveTaskProposalStatus where a adaptive task proposal is in its life cycle.
type AdaptiveTaskProposalStatus string

const (
	AdaptiveTaskProposalStatusOpen     AdaptiveTaskProposalStatus = "open"
	AdaptiveTaskProposalStatusInReview AdaptiveTaskProposalStatus = "in_review"
	AdaptiveTaskProposalStatusResolved AdaptiveTaskProposalStatus = "resolved"
	AdaptiveTaskProposalStatusReopened AdaptiveTaskProposalStatus = "reopened"
	AdaptiveTaskProposalStatusArchived AdaptiveTaskProposalStatus = "archived"
)

// AdaptiveTaskProposal is a adaptive task proposal. Its code is unique within a tenant.
type AdaptiveTaskProposal struct {
	Code      string
	Label     string
	Checksum  string
	Approved  bool
	Amount    float64
	Active    bool
	PromoCode string
	Capacity  int
	SKU       string
	Name      string
	Status    AdaptiveTaskProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveTaskProposal) IsTerminal() bool {
	switch a.Status {
	case AdaptiveTaskProposalStatusArchived:
		return true
	}
	return false
}

func (a *AdaptiveTaskProposal) CanMoveTo(next AdaptiveTaskProposalStatus) bool {
	switch a.Status {
	case AdaptiveTaskProposalStatusOpen:
		switch next {
		case AdaptiveTaskProposalStatusInReview, AdaptiveTaskProposalStatusResolved:
			return true
		}
		return false
	case AdaptiveTaskProposalStatusInReview:
		switch next {
		case AdaptiveTaskProposalStatusResolved:
			return true
		}
		return false
	case AdaptiveTaskProposalStatusResolved:
		switch next {
		case AdaptiveTaskProposalStatusArchived:
			return true
		}
		return false
	case AdaptiveTaskProposalStatusReopened:
		switch next {
		case AdaptiveTaskProposalStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveTaskProposal) MoveTo(next AdaptiveTaskProposalStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive task proposal %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveTaskProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AdaptiveTaskProposal) NetExposure() float64 {
	return math.Round((a.Amount-float64(a.Capacity))*100) / 100
}

func (a *AdaptiveTaskProposal) Copy() *AdaptiveTaskProposal {
	return &AdaptiveTaskProposal{
		Code:      a.Code,
		Label:     a.Label,
		Checksum:  a.Checksum,
		Approved:  a.Approved,
		Amount:    a.Amount,
		Active:    a.Active,
		PromoCode: a.PromoCode,
		Capacity:  a.Capacity,
		SKU:       a.SKU,
		Name:      a.Name,
		Status:    a.Status,
	}
}

func (a *AdaptiveTaskProposal) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveTaskProposal starts a adaptive task proposal in status open.
func NewAdaptiveTaskProposal(code string, label string) *AdaptiveTaskProposal {
	return &AdaptiveTaskProposal{
		Code:      code,
		Label:     label,
		Checksum:  "",
		Approved:  false,
		Amount:    0.0,
		Active:    false,
		PromoCode: "",
		Capacity:  0,
		SKU:       "",
		Name:      "",
		Status:    AdaptiveTaskProposalStatusOpen,
	}
}

// AdaptiveTaskProposalRule is a rule a adaptive task proposal must pass. Check returns its problems, or none.
type AdaptiveTaskProposalRule interface {
	Check(item *AdaptiveTaskProposal) []string
}

type AdaptiveTaskProposalAmountRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveTaskProposalRule = (*AdaptiveTaskProposalAmountRangeRule)(nil)

func (a *AdaptiveTaskProposalAmountRangeRule) Check(item *AdaptiveTaskProposal) []string {
	value := item.Amount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveTaskProposalChecksumLengthRule struct {
	MaxLength int
}

var _ AdaptiveTaskProposalRule = (*AdaptiveTaskProposalChecksumLengthRule)(nil)

func (a *AdaptiveTaskProposalChecksumLengthRule) Check(item *AdaptiveTaskProposal) []string {
	size := len(item.Checksum)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTaskProposalCapacityRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveTaskProposalRule = (*AdaptiveTaskProposalCapacityRangeRule)(nil)

func (a *AdaptiveTaskProposalCapacityRangeRule) Check(item *AdaptiveTaskProposal) []string {
	value := item.Capacity
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveTaskProposalValidator runs every rule of a adaptive task proposal.
type AdaptiveTaskProposalValidator struct {
	Rules []AdaptiveTaskProposalRule
}

func (a *AdaptiveTaskProposalValidator) Validate(item *AdaptiveTaskProposal) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveTaskProposalValidator) RequireValid(item *AdaptiveTaskProposal) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveTaskProposalValidator) ValidateAll(items []*AdaptiveTaskProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveTaskProposalValidator() *AdaptiveTaskProposalValidator {
	return &AdaptiveTaskProposalValidator{
		Rules: []AdaptiveTaskProposalRule{
			&AdaptiveTaskProposalAmountRangeRule{Min: 9.9, Max: 1582.7},
			&AdaptiveTaskProposalChecksumLengthRule{MaxLength: 3600},
			&AdaptiveTaskProposalCapacityRangeRule{Min: 64, Max: 86400},
		},
	}
}

// AdaptiveTaskProposalStore keeps adaptive task proposals by code.
type AdaptiveTaskProposalStore interface {
	Find(code string) (*AdaptiveTaskProposal, bool)
	Save(item *AdaptiveTaskProposal)
	Remove(code string) bool
	List() []*AdaptiveTaskProposal
}

// MemoryAdaptiveTaskProposalStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveTaskProposalStore struct {
	Items map[string]*AdaptiveTaskProposal
	Order []string
}

var _ AdaptiveTaskProposalStore = (*MemoryAdaptiveTaskProposalStore)(nil)

func (m *MemoryAdaptiveTaskProposalStore) Find(code string) (*AdaptiveTaskProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveTaskProposalStore) Save(item *AdaptiveTaskProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveTaskProposalStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveTaskProposalStore) List() []*AdaptiveTaskProposal {
	out := []*AdaptiveTaskProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveTaskProposalStore() AdaptiveTaskProposalStore {
	return &MemoryAdaptiveTaskProposalStore{Items: map[string]*AdaptiveTaskProposal{}, Order: []string{}}
}

// CachedAdaptiveTaskProposalStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveTaskProposalStore struct {
	Inner  AdaptiveTaskProposalStore
	Cache  *cache.TTLCache[*AdaptiveTaskProposal]
	Hits   int
	Misses int
}

var _ AdaptiveTaskProposalStore = (*CachedAdaptiveTaskProposalStore)(nil)

func (c *CachedAdaptiveTaskProposalStore) Find(code string) (*AdaptiveTaskProposal, bool) {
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

func (c *CachedAdaptiveTaskProposalStore) Save(item *AdaptiveTaskProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveTaskProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveTaskProposalStore) List() []*AdaptiveTaskProposal {
	return c.Inner.List()
}

func NewCachedAdaptiveTaskProposalStore(inner AdaptiveTaskProposalStore, ttl int, clockValue clock.Clock) AdaptiveTaskProposalStore {
	return &CachedAdaptiveTaskProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveTaskProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveTaskProposalQuery selects adaptive task proposals. Empty fields match all.
type AdaptiveTaskProposalQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveTaskProposalQuery) Matches(item *AdaptiveTaskProposal) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Capacity < a.MinCapacity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveTaskProposalQuery) Apply(items []*AdaptiveTaskProposal) []*AdaptiveTaskProposal {
	matched := collections.Filter(items, func(candidate *AdaptiveTaskProposal) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveTaskProposals(store AdaptiveTaskProposalStore, query *AdaptiveTaskProposalQuery) []*AdaptiveTaskProposal {
	return query.Apply(store.List())
}

// AdaptiveTaskProposalAdjuster is one step of the adaptive task proposal calculation.
type AdaptiveTaskProposalAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveTaskProposal, value float64) float64
}

type RoundingAdaptiveTaskProposalAdjuster struct {
	Step float64
}

var _ AdaptiveTaskProposalAdjuster = (*RoundingAdaptiveTaskProposalAdjuster)(nil)

func (r *RoundingAdaptiveTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveTaskProposalAdjuster) Adjust(item *AdaptiveTaskProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptiveTaskProposalAdjuster struct {
	Minimum float64
}

var _ AdaptiveTaskProposalAdjuster = (*MinimumAdaptiveTaskProposalAdjuster)(nil)

func (m *MinimumAdaptiveTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveTaskProposalAdjuster) Adjust(item *AdaptiveTaskProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAdaptiveTaskProposalAdjuster struct {
	Cap float64
}

var _ AdaptiveTaskProposalAdjuster = (*CapAdaptiveTaskProposalAdjuster)(nil)

func (c *CapAdaptiveTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveTaskProposalAdjuster) Adjust(item *AdaptiveTaskProposal, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAdaptiveTaskProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveTaskProposalAdjuster = (*FlaggedAdaptiveTaskProposalAdjuster)(nil)

func (f *FlaggedAdaptiveTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveTaskProposalAdjuster) Adjust(item *AdaptiveTaskProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentAdaptiveTaskProposalAdjuster struct {
	Percent float64
}

var _ AdaptiveTaskProposalAdjuster = (*PercentAdaptiveTaskProposalAdjuster)(nil)

func (p *PercentAdaptiveTaskProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveTaskProposalAdjuster) Adjust(item *AdaptiveTaskProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptiveTaskProposalEngine runs the adaptive task proposal steps in order and keeps a trace of each.
type AdaptiveTaskProposalEngine struct {
	Steps   []AdaptiveTaskProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveTaskProposalEngine) Run(item *AdaptiveTaskProposal) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveTaskProposalEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveTaskProposalEngine) EvaluateAll(items []*AdaptiveTaskProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveTaskProposalEngine(flagsValue *flags.Registry) *AdaptiveTaskProposalEngine {
	return &AdaptiveTaskProposalEngine{
		Steps: []AdaptiveTaskProposalAdjuster{
			&RoundingAdaptiveTaskProposalAdjuster{Step: 0.25},
			&MinimumAdaptiveTaskProposalAdjuster{Minimum: 40.3},
			&CapAdaptiveTaskProposalAdjuster{Cap: 1240.0},
			&FlaggedAdaptiveTaskProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-task-proposal-default",
				Percent: 7.9,
			},
			&PercentAdaptiveTaskProposalAdjuster{Percent: -15.9},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 59598.4,
	}
}

// AdaptiveTaskProposalCoordinator moves adaptive task proposals through their life cycle and keeps a journal
// of what it did.
type AdaptiveTaskProposalCoordinator struct {
	Store     AdaptiveTaskProposalStore
	Validator *AdaptiveTaskProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveTaskProposalEngine
}

func (a *AdaptiveTaskProposalCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveTaskProposalCoordinator) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive task proposal %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveTaskProposalStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AdaptiveTaskProposalCoordinator) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive task proposal %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveTaskProposalStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AdaptiveTaskProposalCoordinator) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive task proposal %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveTaskProposalCoordinator) Sweep(cutoff int) int {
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

func NewAdaptiveTaskProposalCoordinator(store AdaptiveTaskProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *AdaptiveTaskProposalCoordinator {
	return &AdaptiveTaskProposalCoordinator{
		Store:     store,
		Validator: DefaultAdaptiveTaskProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveTaskProposalEngine(flagsValue),
	}
}

func AdaptiveTaskProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeAdaptiveTaskProposal runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveTaskProposal() int {
	policy := retry.DefaultPolicy("adaptive-task-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAdaptiveTaskProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
