package rule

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

// PendingDelistingProfileStatus where a pending delisting profile is in its life cycle.
type PendingDelistingProfileStatus string

const (
	PendingDelistingProfileStatusPlanned    PendingDelistingProfileStatus = "planned"
	PendingDelistingProfileStatusScheduled  PendingDelistingProfileStatus = "scheduled"
	PendingDelistingProfileStatusInProgress PendingDelistingProfileStatus = "in_progress"
	PendingDelistingProfileStatusCompleted  PendingDelistingProfileStatus = "completed"
	PendingDelistingProfileStatusCancelled  PendingDelistingProfileStatus = "cancelled"
)

// PendingDelistingProfile is a pending delisting profile. Its code is unique within a tenant.
type PendingDelistingProfile struct {
	Code      string
	Name      string
	Channel   string
	Threshold float64
	Sequence  int
	Discount  float64
	Country   string
	Locale    string
	Cost      float64
	Label     string
	Status    PendingDelistingProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingDelistingProfile) IsTerminal() bool {
	switch p.Status {
	case PendingDelistingProfileStatusCancelled:
		return true
	}
	return false
}

func (p *PendingDelistingProfile) CanMoveTo(next PendingDelistingProfileStatus) bool {
	switch p.Status {
	case PendingDelistingProfileStatusPlanned:
		switch next {
		case PendingDelistingProfileStatusScheduled, PendingDelistingProfileStatusInProgress:
			return true
		}
		return false
	case PendingDelistingProfileStatusScheduled:
		switch next {
		case PendingDelistingProfileStatusInProgress, PendingDelistingProfileStatusCompleted:
			return true
		}
		return false
	case PendingDelistingProfileStatusInProgress:
		return next == PendingDelistingProfileStatusCompleted || next == PendingDelistingProfileStatusCancelled
	case PendingDelistingProfileStatusCompleted:
		switch next {
		case PendingDelistingProfileStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PendingDelistingProfile) MoveTo(next PendingDelistingProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending delisting profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingDelistingProfile) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PendingDelistingProfile) ProjectedLoad() float64 {
	return math.Round((p.Cost-p.Discount)*100) / 100
}

func (p *PendingDelistingProfile) Copy() *PendingDelistingProfile {
	return &PendingDelistingProfile{
		Code:      p.Code,
		Name:      p.Name,
		Channel:   p.Channel,
		Threshold: p.Threshold,
		Sequence:  p.Sequence,
		Discount:  p.Discount,
		Country:   p.Country,
		Locale:    p.Locale,
		Cost:      p.Cost,
		Label:     p.Label,
		Status:    p.Status,
	}
}

func (p *PendingDelistingProfile) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPendingDelistingProfile starts a pending delisting profile in status planned.
func NewPendingDelistingProfile(code string, name string) *PendingDelistingProfile {
	return &PendingDelistingProfile{
		Code:      code,
		Name:      name,
		Channel:   "",
		Threshold: 0.0,
		Sequence:  0,
		Discount:  0.0,
		Country:   "",
		Locale:    "",
		Cost:      0.0,
		Label:     "",
		Status:    PendingDelistingProfileStatusPlanned,
	}
}

// PendingDelistingProfileRule is a rule a pending delisting profile must pass. Check returns its problems, or
// none.
type PendingDelistingProfileRule interface {
	Check(item *PendingDelistingProfile) []string
}

type PendingDelistingProfileSequenceRangeRule struct {
	Min int
	Max int
}

var _ PendingDelistingProfileRule = (*PendingDelistingProfileSequenceRangeRule)(nil)

func (p *PendingDelistingProfileSequenceRangeRule) Check(item *PendingDelistingProfile) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingDelistingProfileCountryLengthRule struct {
	MaxLength int
}

var _ PendingDelistingProfileRule = (*PendingDelistingProfileCountryLengthRule)(nil)

func (p *PendingDelistingProfileCountryLengthRule) Check(item *PendingDelistingProfile) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingDelistingProfileChannelLengthRule struct {
	MaxLength int
}

var _ PendingDelistingProfileRule = (*PendingDelistingProfileChannelLengthRule)(nil)

func (p *PendingDelistingProfileChannelLengthRule) Check(item *PendingDelistingProfile) []string {
	size := len(item.Channel)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingDelistingProfileValidator runs every rule of a pending delisting profile.
type PendingDelistingProfileValidator struct {
	Rules []PendingDelistingProfileRule
}

func (p *PendingDelistingProfileValidator) Validate(item *PendingDelistingProfile) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingDelistingProfileValidator) RequireValid(item *PendingDelistingProfile) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingDelistingProfileValidator) ValidateAll(items []*PendingDelistingProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingDelistingProfileValidator() *PendingDelistingProfileValidator {
	return &PendingDelistingProfileValidator{
		Rules: []PendingDelistingProfileRule{
			&PendingDelistingProfileSequenceRangeRule{Min: 80, Max: 120},
			&PendingDelistingProfileCountryLengthRule{MaxLength: 86400},
			&PendingDelistingProfileChannelLengthRule{MaxLength: 80},
		},
	}
}

// PendingDelistingProfileStore keeps pending delisting profiles by code.
type PendingDelistingProfileStore interface {
	Find(code string) (*PendingDelistingProfile, bool)
	Save(item *PendingDelistingProfile)
	Remove(code string) bool
	List() []*PendingDelistingProfile
}

// MemoryPendingDelistingProfileStore keeps records in memory, in the order they were first saved.
type MemoryPendingDelistingProfileStore struct {
	Items map[string]*PendingDelistingProfile
	Order []string
}

var _ PendingDelistingProfileStore = (*MemoryPendingDelistingProfileStore)(nil)

func (m *MemoryPendingDelistingProfileStore) Find(code string) (*PendingDelistingProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingDelistingProfileStore) Save(item *PendingDelistingProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingDelistingProfileStore) Remove(code string) bool {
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

func (m *MemoryPendingDelistingProfileStore) List() []*PendingDelistingProfile {
	out := []*PendingDelistingProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingDelistingProfileStore() PendingDelistingProfileStore {
	return &MemoryPendingDelistingProfileStore{Items: map[string]*PendingDelistingProfile{}, Order: []string{}}
}

// CachedPendingDelistingProfileStore serves reads from a short-lived cache in front of another store.
type CachedPendingDelistingProfileStore struct {
	Inner  PendingDelistingProfileStore
	Cache  *cache.TTLCache[*PendingDelistingProfile]
	Hits   int
	Misses int
}

var _ PendingDelistingProfileStore = (*CachedPendingDelistingProfileStore)(nil)

func (c *CachedPendingDelistingProfileStore) Find(code string) (*PendingDelistingProfile, bool) {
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

func (c *CachedPendingDelistingProfileStore) Save(item *PendingDelistingProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingDelistingProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingDelistingProfileStore) List() []*PendingDelistingProfile {
	return c.Inner.List()
}

func NewCachedPendingDelistingProfileStore(inner PendingDelistingProfileStore, ttl int, clockValue clock.Clock) PendingDelistingProfileStore {
	return &CachedPendingDelistingProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingDelistingProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingDelistingProfileQuery selects pending delisting profiles. Empty fields match all.
type PendingDelistingProfileQuery struct {
	Channel     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (p *PendingDelistingProfileQuery) Matches(item *PendingDelistingProfile) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.Sequence < p.MinSequence {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingDelistingProfileQuery) Apply(items []*PendingDelistingProfile) []*PendingDelistingProfile {
	matched := collections.Filter(items, func(candidate *PendingDelistingProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingDelistingProfiles(store PendingDelistingProfileStore, query *PendingDelistingProfileQuery) []*PendingDelistingProfile {
	return query.Apply(store.List())
}

// PendingDelistingProfileFactor is one step of the pending delisting profile calculation.
type PendingDelistingProfileFactor interface {
	Describe() string
	Adjust(item *PendingDelistingProfile, value float64) float64
}

type ChannelPendingDelistingProfileAdjuster struct {
	Factors map[string]float64
}

var _ PendingDelistingProfileFactor = (*ChannelPendingDelistingProfileAdjuster)(nil)

func (c *ChannelPendingDelistingProfileAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelPendingDelistingProfileAdjuster) Adjust(item *PendingDelistingProfile, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPendingDelistingProfileAdjuster struct {
	Step float64
}

var _ PendingDelistingProfileFactor = (*RoundingPendingDelistingProfileAdjuster)(nil)

func (r *RoundingPendingDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingDelistingProfileAdjuster) Adjust(item *PendingDelistingProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPendingDelistingProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingDelistingProfileFactor = (*FlaggedPendingDelistingProfileAdjuster)(nil)

func (f *FlaggedPendingDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingDelistingProfileAdjuster) Adjust(item *PendingDelistingProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPendingDelistingProfileAdjuster struct {
	Cap float64
}

var _ PendingDelistingProfileFactor = (*CapPendingDelistingProfileAdjuster)(nil)

func (c *CapPendingDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingDelistingProfileAdjuster) Adjust(item *PendingDelistingProfile, value float64) float64 {
	return min(value, c.Cap)
}

// PendingDelistingProfileEngine runs the pending delisting profile steps in order and keeps a trace of each.
type PendingDelistingProfileEngine struct {
	Steps   []PendingDelistingProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingDelistingProfileEngine) Run(item *PendingDelistingProfile) float64 {
	current := item.ProjectedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingDelistingProfileEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingDelistingProfileEngine) EvaluateAll(items []*PendingDelistingProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingDelistingProfileEngine(flagsValue *flags.Registry) *PendingDelistingProfileEngine {
	return &PendingDelistingProfileEngine{
		Steps: []PendingDelistingProfileFactor{
			&ChannelPendingDelistingProfileAdjuster{
				Factors: map[string]float64{"north": 0.76, "central": 0.81, "west": 0.91},
			},
			&RoundingPendingDelistingProfileAdjuster{Step: 0.1},
			&FlaggedPendingDelistingProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-delisting-profile-scheduled",
				Percent: -9.4,
			},
			&CapPendingDelistingProfileAdjuster{Cap: 22682.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 3022.7,
	}
}

// PendingDelistingProfileWorkflow moves pending delisting profiles through their life cycle and keeps a
// journal of what it did.
type PendingDelistingProfileWorkflow struct {
	Store     PendingDelistingProfileStore
	Validator *PendingDelistingProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingDelistingProfileEngine
}

func (p *PendingDelistingProfileWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingDelistingProfileWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending delisting profile %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingDelistingProfileStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PendingDelistingProfileWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending delisting profile %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingDelistingProfileStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PendingDelistingProfileWorkflow) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending delisting profile %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingDelistingProfileWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingDelistingProfileWorkflow(store PendingDelistingProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingDelistingProfileWorkflow {
	return &PendingDelistingProfileWorkflow{
		Store:     store,
		Validator: DefaultPendingDelistingProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingDelistingProfileEngine(flagsValue),
	}
}

func PendingDelistingProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbePendingDelistingProfile runs the default retry policy against a probe that succeeds late.
func ProbePendingDelistingProfile() int {
	policy := retry.DefaultPolicy("pending-delisting-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PendingDelistingProfileBudgetFit counts how many amounts fit in a budget of 81955.0, in order.
func PendingDelistingProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81955.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePendingDelistingProfileCode puts a pending delisting profile code in its canonical PDP- form.
func NormalizePendingDelistingProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PDP-") {
		return clean
	}
	return fmt.Sprintf("PDP-%v", strings.ReplaceAll(clean, " ", "-"))
}
