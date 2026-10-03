package schedule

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

// FacingTargetStatus where a facing target is in its life cycle.
type FacingTargetStatus string

const (
	FacingTargetStatusPlanned    FacingTargetStatus = "planned"
	FacingTargetStatusScheduled  FacingTargetStatus = "scheduled"
	FacingTargetStatusInProgress FacingTargetStatus = "in_progress"
	FacingTargetStatusCompleted  FacingTargetStatus = "completed"
	FacingTargetStatusCancelled  FacingTargetStatus = "cancelled"
)

// FacingTarget is a facing target as the facing team keeps it.
type FacingTarget struct {
	Code      string
	Title     string
	Score     float64
	UnitPrice float64
	Channel   string
	Region    string
	Retries   int
	Maximum   float64
	Status    FacingTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingTarget) IsTerminal() bool {
	switch f.Status {
	case FacingTargetStatusCancelled:
		return true
	}
	return false
}

func (f *FacingTarget) CanMoveTo(next FacingTargetStatus) bool {
	switch f.Status {
	case FacingTargetStatusPlanned:
		switch next {
		case FacingTargetStatusCancelled:
			return true
		}
		return false
	case FacingTargetStatusScheduled:
		switch next {
		case FacingTargetStatusInProgress, FacingTargetStatusCancelled:
			return true
		}
		return false
	case FacingTargetStatusInProgress:
		switch next {
		case FacingTargetStatusCompleted, FacingTargetStatusCancelled:
			return true
		}
		return false
	case FacingTargetStatusCompleted:
		switch next {
		case FacingTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FacingTarget) MoveTo(next FacingTargetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing target %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingTarget) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FacingTarget) AdjustedLoad() float64 {
	return math.Round(f.UnitPrice*f.Maximum*100) / 100
}

func (f *FacingTarget) Copy() *FacingTarget {
	return &FacingTarget{
		Code:      f.Code,
		Title:     f.Title,
		Score:     f.Score,
		UnitPrice: f.UnitPrice,
		Channel:   f.Channel,
		Region:    f.Region,
		Retries:   f.Retries,
		Maximum:   f.Maximum,
		Status:    f.Status,
	}
}

func (f *FacingTarget) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFacingTarget starts a facing target in status planned.
func NewFacingTarget(code string, title string) *FacingTarget {
	return &FacingTarget{
		Code:      code,
		Title:     title,
		Score:     0.0,
		UnitPrice: 0.0,
		Channel:   "",
		Region:    "",
		Retries:   0,
		Maximum:   0.0,
		Status:    FacingTargetStatusPlanned,
	}
}

// FacingTargetRule is a rule a facing target must pass. Check returns its problems, or none.
type FacingTargetRule interface {
	Check(item *FacingTarget) []string
}

type FacingTargetRequiredRegionRule struct {
	Message string
}

var _ FacingTargetRule = (*FacingTargetRequiredRegionRule)(nil)

func (f *FacingTargetRequiredRegionRule) Check(item *FacingTarget) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingTargetCodeLengthRule struct {
	MaxLength int
}

var _ FacingTargetRule = (*FacingTargetCodeLengthRule)(nil)

func (f *FacingTargetCodeLengthRule) Check(item *FacingTarget) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingTargetUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FacingTargetRule = (*FacingTargetUnitPriceRangeRule)(nil)

func (f *FacingTargetUnitPriceRangeRule) Check(item *FacingTarget) []string {
	value := item.UnitPrice
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingTargetAllowedTitleRule struct {
	Allowed []string
}

var _ FacingTargetRule = (*FacingTargetAllowedTitleRule)(nil)

func (f *FacingTargetAllowedTitleRule) Check(item *FacingTarget) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type FacingTargetRequiredChannelRule struct {
	Message string
}

var _ FacingTargetRule = (*FacingTargetRequiredChannelRule)(nil)

func (f *FacingTargetRequiredChannelRule) Check(item *FacingTarget) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingTargetValidator runs every rule of a facing target.
type FacingTargetValidator struct {
	Rules []FacingTargetRule
}

func (f *FacingTargetValidator) Validate(item *FacingTarget) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingTargetValidator) RequireValid(item *FacingTarget) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingTargetValidator) ValidateAll(items []*FacingTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingTargetValidator() *FacingTargetValidator {
	return &FacingTargetValidator{
		Rules: []FacingTargetRule{
			&FacingTargetRequiredRegionRule{Message: "facing target needs an entry"},
			&FacingTargetCodeLengthRule{MaxLength: 120},
			&FacingTargetUnitPriceRangeRule{Min: 3.5, Max: 4747.6},
			&FacingTargetAllowedTitleRule{Allowed: []string{"seasonal", "scheduled", "scheduled"}},
			&FacingTargetRequiredChannelRule{Message: "facing target needs a value"},
		},
	}
}

// FacingTargetStore keeps facing targets by code.
type FacingTargetStore interface {
	Find(code string) (*FacingTarget, bool)
	Save(item *FacingTarget)
	Remove(code string) bool
	List() []*FacingTarget
}

// MemoryFacingTargetStore keeps records in memory, in the order they were first saved.
type MemoryFacingTargetStore struct {
	Items map[string]*FacingTarget
	Order []string
}

var _ FacingTargetStore = (*MemoryFacingTargetStore)(nil)

func (m *MemoryFacingTargetStore) Find(code string) (*FacingTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingTargetStore) Save(item *FacingTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingTargetStore) Remove(code string) bool {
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

func (m *MemoryFacingTargetStore) List() []*FacingTarget {
	out := []*FacingTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingTargetStore() FacingTargetStore {
	return &MemoryFacingTargetStore{Items: map[string]*FacingTarget{}, Order: []string{}}
}

// CachedFacingTargetStore serves reads from a short-lived cache in front of another store.
type CachedFacingTargetStore struct {
	Inner  FacingTargetStore
	Cache  *cache.TTLCache[*FacingTarget]
	Hits   int
	Misses int
}

var _ FacingTargetStore = (*CachedFacingTargetStore)(nil)

func (c *CachedFacingTargetStore) Find(code string) (*FacingTarget, bool) {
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

func (c *CachedFacingTargetStore) Save(item *FacingTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingTargetStore) List() []*FacingTarget {
	return c.Inner.List()
}

func NewCachedFacingTargetStore(inner FacingTargetStore, ttl int, clockValue clock.Clock) FacingTargetStore {
	return &CachedFacingTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingTargetQuery selects facing targets. Empty fields match all.
type FacingTargetQuery struct {
	Channel    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FacingTargetQuery) Matches(item *FacingTarget) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingTargetQuery) Apply(items []*FacingTarget) []*FacingTarget {
	matched := collections.Filter(items, func(candidate *FacingTarget) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingTargets(store FacingTargetStore, query *FacingTargetQuery) []*FacingTarget {
	return query.Apply(store.List())
}

// FacingTargetFactor is one step of the facing target calculation.
type FacingTargetFactor interface {
	Describe() string
	Adjust(item *FacingTarget, value float64) float64
}

type CapFacingTargetAdjuster struct {
	Cap float64
}

var _ FacingTargetFactor = (*CapFacingTargetAdjuster)(nil)

func (c *CapFacingTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingTargetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFacingTargetAdjuster struct {
	Percent float64
}

var _ FacingTargetFactor = (*PercentFacingTargetAdjuster)(nil)

func (p *PercentFacingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingTargetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FacingTargetScoreOffsetAdjuster struct {
	Weight float64
}

var _ FacingTargetFactor = (*FacingTargetScoreOffsetAdjuster)(nil)

func (f *FacingTargetScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", f.Weight)
}

func (f *FacingTargetScoreOffsetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	return value + item.Score*f.Weight
}

type TieredFacingTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingTargetFactor = (*TieredFacingTargetAdjuster)(nil)

func (tfta *TieredFacingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfta.Bounds))
}

func (tfta *TieredFacingTargetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	for index := range len(tfta.Bounds) {
		if value <= tfta.Bounds[index] && index < len(tfta.Rates) {
			return value * tfta.Rates[index]
		}
	}
	return value
}

type ChannelFacingTargetAdjuster struct {
	Factors map[string]float64
}

var _ FacingTargetFactor = (*ChannelFacingTargetAdjuster)(nil)

func (c *ChannelFacingTargetAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelFacingTargetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFacingTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingTargetFactor = (*FlaggedFacingTargetAdjuster)(nil)

func (f *FlaggedFacingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingTargetAdjuster) Adjust(item *FacingTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FacingTargetEngine runs the facing target steps in order and keeps a trace of each.
type FacingTargetEngine struct {
	Steps   []FacingTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingTargetEngine) Price(item *FacingTarget) float64 {
	current := item.AdjustedLoad()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FacingTargetEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingTargetEngine) EvaluateAll(items []*FacingTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFacingTargetEngine(flagsValue *flags.Registry) *FacingTargetEngine {
	return &FacingTargetEngine{
		Steps: []FacingTargetFactor{
			&CapFacingTargetAdjuster{Cap: 14186.0},
			&PercentFacingTargetAdjuster{Percent: -9.9},
			&FacingTargetScoreOffsetAdjuster{Weight: 1.24},
			&TieredFacingTargetAdjuster{Bounds: []float64{730.0, 7191.0}, Rates: []float64{0.96, 0.81}},
			&ChannelFacingTargetAdjuster{Factors: map[string]float64{"online": 1.3, "north": 0.7}},
			&FlaggedFacingTargetAdjuster{Flags: flagsValue, Flag: "facing-target-rolling", Percent: 6.9},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 37639.0,
	}
}

// FacingTargetService moves facing targets through their life cycle and keeps a journal of what it did.
type FacingTargetService struct {
	Store     FacingTargetStore
	Validator *FacingTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingTargetEngine
}

func (f *FacingTargetService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingTargetService) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing target %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingTargetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FacingTargetService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing target %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingTargetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FacingTargetService) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing target %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingTargetService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingTargetService(store FacingTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingTargetService {
	return &FacingTargetService{
		Store:     store,
		Validator: DefaultFacingTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingTargetEngine(flagsValue),
	}
}

func FacingTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFacingTarget runs the default retry policy against a probe that succeeds late.
func ProbeFacingTarget() int {
	policy := retry.DefaultPolicy("facing-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
