package variance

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

// OnboardingReviewStatus where a onboarding review is in its life cycle.
type OnboardingReviewStatus string

const (
	OnboardingReviewStatusIdle     OnboardingReviewStatus = "idle"
	OnboardingReviewStatusWarming  OnboardingReviewStatus = "warming"
	OnboardingReviewStatusReady    OnboardingReviewStatus = "ready"
	OnboardingReviewStatusDraining OnboardingReviewStatus = "draining"
	OnboardingReviewStatusStopped  OnboardingReviewStatus = "stopped"
)

// OnboardingReview is the record of a onboarding review and its current status.
type OnboardingReview struct {
	Code     string
	Title    string
	Cost     float64
	Channel  string
	Timezone string
	Sequence int
	Phone    string
	Discount float64
	Status   OnboardingReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingReview) IsTerminal() bool {
	switch o.Status {
	case OnboardingReviewStatusStopped:
		return true
	}
	return false
}

func (o *OnboardingReview) CanMoveTo(next OnboardingReviewStatus) bool {
	switch o.Status {
	case OnboardingReviewStatusIdle:
		switch next {
		case OnboardingReviewStatusWarming, OnboardingReviewStatusStopped:
			return true
		}
		return false
	case OnboardingReviewStatusWarming:
		return next == OnboardingReviewStatusReady
	case OnboardingReviewStatusReady:
		switch next {
		case OnboardingReviewStatusDraining, OnboardingReviewStatusStopped:
			return true
		}
		return false
	case OnboardingReviewStatusDraining:
		return next == OnboardingReviewStatusStopped
	}
	return false
}

func (o *OnboardingReview) MoveTo(next OnboardingReviewStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding review %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingReview) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OnboardingReview) WeightedTotal() float64 {
	return math.Round((o.Cost-float64(o.Sequence))*100) / 100
}

func (o *OnboardingReview) Copy() *OnboardingReview {
	return &OnboardingReview{
		Code:     o.Code,
		Title:    o.Title,
		Cost:     o.Cost,
		Channel:  o.Channel,
		Timezone: o.Timezone,
		Sequence: o.Sequence,
		Phone:    o.Phone,
		Discount: o.Discount,
		Status:   o.Status,
	}
}

func (o *OnboardingReview) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOnboardingReview starts a onboarding review in status idle.
func NewOnboardingReview(code string, title string) *OnboardingReview {
	return &OnboardingReview{
		Code:     code,
		Title:    title,
		Cost:     0.0,
		Channel:  "",
		Timezone: "",
		Sequence: 0,
		Phone:    "",
		Discount: 0.0,
		Status:   OnboardingReviewStatusIdle,
	}
}

// OnboardingReviewRule is a rule a onboarding review must pass. Check returns its problems, or none.
type OnboardingReviewRule interface {
	Check(item *OnboardingReview) []string
}

type OnboardingReviewRequiredChannelRule struct {
	Message string
}

var _ OnboardingReviewRule = (*OnboardingReviewRequiredChannelRule)(nil)

func (o *OnboardingReviewRequiredChannelRule) Check(item *OnboardingReview) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingReviewChannelLengthRule struct {
	MaxLength int
}

var _ OnboardingReviewRule = (*OnboardingReviewChannelLengthRule)(nil)

func (o *OnboardingReviewChannelLengthRule) Check(item *OnboardingReview) []string {
	size := len(item.Channel)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingReviewDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingReviewRule = (*OnboardingReviewDiscountRangeRule)(nil)

func (o *OnboardingReviewDiscountRangeRule) Check(item *OnboardingReview) []string {
	value := item.Discount
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingReviewTitleLengthRule struct {
	MaxLength int
}

var _ OnboardingReviewRule = (*OnboardingReviewTitleLengthRule)(nil)

func (o *OnboardingReviewTitleLengthRule) Check(item *OnboardingReview) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingReviewSequenceRangeRule struct {
	Min int
	Max int
}

var _ OnboardingReviewRule = (*OnboardingReviewSequenceRangeRule)(nil)

func (o *OnboardingReviewSequenceRangeRule) Check(item *OnboardingReview) []string {
	value := item.Sequence
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingReviewValidator runs every rule of a onboarding review.
type OnboardingReviewValidator struct {
	Rules []OnboardingReviewRule
}

func (o *OnboardingReviewValidator) Validate(item *OnboardingReview) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingReviewValidator) RequireValid(item *OnboardingReview) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingReviewValidator) ValidateAll(items []*OnboardingReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingReviewValidator() *OnboardingReviewValidator {
	return &OnboardingReviewValidator{
		Rules: []OnboardingReviewRule{
			&OnboardingReviewRequiredChannelRule{Message: "onboarding review needs a value"},
			&OnboardingReviewChannelLengthRule{MaxLength: 86400},
			&OnboardingReviewDiscountRangeRule{Min: 2.8, Max: 3216.8},
			&OnboardingReviewTitleLengthRule{MaxLength: 3600},
			&OnboardingReviewSequenceRangeRule{Min: 64, Max: 255},
		},
	}
}

// OnboardingReviewStore keeps onboarding reviews by code.
type OnboardingReviewStore interface {
	Find(code string) (*OnboardingReview, bool)
	Save(item *OnboardingReview)
	Remove(code string) bool
	List() []*OnboardingReview
}

// MemoryOnboardingReviewStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingReviewStore struct {
	Items map[string]*OnboardingReview
	Order []string
}

var _ OnboardingReviewStore = (*MemoryOnboardingReviewStore)(nil)

func (m *MemoryOnboardingReviewStore) Find(code string) (*OnboardingReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingReviewStore) Save(item *OnboardingReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingReviewStore) Remove(code string) bool {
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

func (m *MemoryOnboardingReviewStore) List() []*OnboardingReview {
	out := []*OnboardingReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingReviewStore() OnboardingReviewStore {
	return &MemoryOnboardingReviewStore{Items: map[string]*OnboardingReview{}, Order: []string{}}
}

// CachedOnboardingReviewStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingReviewStore struct {
	Inner  OnboardingReviewStore
	Cache  *cache.TTLCache[*OnboardingReview]
	Hits   int
	Misses int
}

var _ OnboardingReviewStore = (*CachedOnboardingReviewStore)(nil)

func (c *CachedOnboardingReviewStore) Find(code string) (*OnboardingReview, bool) {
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

func (c *CachedOnboardingReviewStore) Save(item *OnboardingReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingReviewStore) List() []*OnboardingReview {
	return c.Inner.List()
}

func NewCachedOnboardingReviewStore(inner OnboardingReviewStore, ttl int, clockValue clock.Clock) OnboardingReviewStore {
	return &CachedOnboardingReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingReview](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingReviewQuery selects onboarding reviews. Empty fields match all.
type OnboardingReviewQuery struct {
	Channel     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (o *OnboardingReviewQuery) Matches(item *OnboardingReview) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.Discount < o.MinDiscount {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingReviewQuery) Apply(items []*OnboardingReview) []*OnboardingReview {
	matched := collections.Filter(items, func(candidate *OnboardingReview) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingReviews(store OnboardingReviewStore, query *OnboardingReviewQuery) []*OnboardingReview {
	return query.Apply(store.List())
}

// OnboardingReviewModifier is one step of the onboarding review calculation.
type OnboardingReviewModifier interface {
	Describe() string
	Adjust(item *OnboardingReview, value float64) float64
}

type TieredOnboardingReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingReviewModifier = (*TieredOnboardingReviewAdjuster)(nil)

func (tora *TieredOnboardingReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tora.Bounds))
}

func (tora *TieredOnboardingReviewAdjuster) Adjust(item *OnboardingReview, value float64) float64 {
	for index := range len(tora.Bounds) {
		if value <= tora.Bounds[index] && index < len(tora.Rates) {
			return value * tora.Rates[index]
		}
	}
	return value
}

type FlaggedOnboardingReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingReviewModifier = (*FlaggedOnboardingReviewAdjuster)(nil)

func (f *FlaggedOnboardingReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingReviewAdjuster) Adjust(item *OnboardingReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingOnboardingReviewAdjuster struct {
	Step float64
}

var _ OnboardingReviewModifier = (*RoundingOnboardingReviewAdjuster)(nil)

func (r *RoundingOnboardingReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingReviewAdjuster) Adjust(item *OnboardingReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OnboardingReviewEngine runs the onboarding review steps in order and keeps a trace of each.
type OnboardingReviewEngine struct {
	Steps   []OnboardingReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingReviewEngine) Compute(item *OnboardingReview) float64 {
	current := item.WeightedTotal()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingReviewEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingReviewEngine) EvaluateAll(items []*OnboardingReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingReviewEngine(flagsValue *flags.Registry) *OnboardingReviewEngine {
	return &OnboardingReviewEngine{
		Steps: []OnboardingReviewModifier{
			&TieredOnboardingReviewAdjuster{Bounds: []float64{8056.0, 8977.0}, Rates: []float64{0.92, 0.98}},
			&FlaggedOnboardingReviewAdjuster{Flags: flagsValue, Flag: "onboarding-review-strict", Percent: 8.0},
			&RoundingOnboardingReviewAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 68649.7,
	}
}

// OnboardingReviewManager moves onboarding reviews through their life cycle and keeps a journal of what it
// did.
type OnboardingReviewManager struct {
	Store     OnboardingReviewStore
	Validator *OnboardingReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingReviewEngine
}

func (o *OnboardingReviewManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingReviewManager) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding review %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingReviewStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (o *OnboardingReviewManager) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding review %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingReviewStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (o *OnboardingReviewManager) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding review %v not found", code)
	}
	result := o.Engine.Compute(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingReviewManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingReviewManager(store OnboardingReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *OnboardingReviewManager {
	return &OnboardingReviewManager{
		Store:     store,
		Validator: DefaultOnboardingReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingReviewEngine(flagsValue),
	}
}

// ClassifyOnboardingReview names the band a onboarding review score falls in.
func ClassifyOnboardingReview(score float64) string {
	if score < 11.9 {
		return "watch"
	}
	if score < 17.4 {
		return "elevated"
	}
	if score < 24.8 {
		return "ok"
	}
	if score < 61.6 {
		return "critical"
	}
	return "high"
}

func OnboardingReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func OnboardingReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeOnboardingReview runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingReview() int {
	policy := retry.DefaultPolicy("onboarding-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
