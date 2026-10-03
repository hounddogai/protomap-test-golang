package review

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceDigestStatus where a variance digest is in its life cycle.
type VarianceDigestStatus string

const (
	VarianceDigestStatusOpen     VarianceDigestStatus = "open"
	VarianceDigestStatusInReview VarianceDigestStatus = "in_review"
	VarianceDigestStatusResolved VarianceDigestStatus = "resolved"
	VarianceDigestStatusReopened VarianceDigestStatus = "reopened"
	VarianceDigestStatusArchived VarianceDigestStatus = "archived"
)

// VarianceDigest is a variance digest as the variance team keeps it.
type VarianceDigest struct {
	Code       string
	Name       string
	Budget     float64
	Margin     float64
	Revision   int
	Attributes map[string]string
	PromoCode  string
	Reviewer   string
	Status     VarianceDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceDigest) IsTerminal() bool {
	switch v.Status {
	case VarianceDigestStatusArchived:
		return true
	}
	return false
}

func (v *VarianceDigest) CanMoveTo(next VarianceDigestStatus) bool {
	switch v.Status {
	case VarianceDigestStatusOpen:
		return next == VarianceDigestStatusReopened
	case VarianceDigestStatusInReview:
		return next == VarianceDigestStatusArchived
	case VarianceDigestStatusResolved:
		return next == VarianceDigestStatusReopened || next == VarianceDigestStatusArchived
	case VarianceDigestStatusReopened:
		switch next {
		case VarianceDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceDigest) MoveTo(next VarianceDigestStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance digest %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.Revision += 1
	return nil
}

func (v *VarianceDigest) Label() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Name)
}

func (v *VarianceDigest) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceDigest) EffectiveValue() float64 {
	return math.Round(v.Budget*v.Margin*100) / 100
}

func (v *VarianceDigest) Copy() *VarianceDigest {
	return &VarianceDigest{
		Code:       v.Code,
		Name:       v.Name,
		Budget:     v.Budget,
		Margin:     v.Margin,
		Revision:   v.Revision,
		Attributes: v.Attributes,
		PromoCode:  v.PromoCode,
		Reviewer:   v.Reviewer,
		Status:     v.Status,
	}
}

func (v *VarianceDigest) GroupKey() string {
	return text.Normalize(v.Name)
}

// NewVarianceDigest starts a variance digest in status open.
func NewVarianceDigest(code string, name string) *VarianceDigest {
	return &VarianceDigest{
		Code:       code,
		Name:       name,
		Budget:     0.0,
		Margin:     0.0,
		Revision:   0,
		Attributes: map[string]string{},
		PromoCode:  "",
		Reviewer:   "",
		Status:     VarianceDigestStatusOpen,
	}
}

// VarianceDigestRule is a rule a variance digest must pass. Check returns its problems, or none.
type VarianceDigestRule interface {
	Check(item *VarianceDigest) []string
}

type VarianceDigestRequiredCodeRule struct {
	Message string
}

var _ VarianceDigestRule = (*VarianceDigestRequiredCodeRule)(nil)

func (v *VarianceDigestRequiredCodeRule) Check(item *VarianceDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceDigestPromoCodeLengthRule struct {
	MaxLength int
}

var _ VarianceDigestRule = (*VarianceDigestPromoCodeLengthRule)(nil)

func (v *VarianceDigestPromoCodeLengthRule) Check(item *VarianceDigest) []string {
	size := len(item.PromoCode)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceDigestRevisionRangeRule struct {
	Min int
	Max int
}

var _ VarianceDigestRule = (*VarianceDigestRevisionRangeRule)(nil)

func (v *VarianceDigestRevisionRangeRule) Check(item *VarianceDigest) []string {
	value := item.Revision
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceDigestAllowedReviewerRule struct {
	Allowed []string
}

var _ VarianceDigestRule = (*VarianceDigestAllowedReviewerRule)(nil)

func (v *VarianceDigestAllowedReviewerRule) Check(item *VarianceDigest) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is above maximum", item.Reviewer)}
	}
	return []string{}
}

type VarianceDigestNameLengthRule struct {
	MaxLength int
}

var _ VarianceDigestRule = (*VarianceDigestNameLengthRule)(nil)

func (v *VarianceDigestNameLengthRule) Check(item *VarianceDigest) []string {
	size := len(item.Name)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceDigestValidator runs every rule of a variance digest.
type VarianceDigestValidator struct {
	Rules []VarianceDigestRule
}

func (v *VarianceDigestValidator) Validate(item *VarianceDigest) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceDigestValidator) RequireValid(item *VarianceDigest) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceDigestValidator) ValidateAll(items []*VarianceDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceDigestValidator() *VarianceDigestValidator {
	return &VarianceDigestValidator{
		Rules: []VarianceDigestRule{
			&VarianceDigestRequiredCodeRule{Message: "variance digest needs this field"},
			&VarianceDigestPromoCodeLengthRule{MaxLength: 3600},
			&VarianceDigestRevisionRangeRule{Min: 16, Max: 1000},
			&VarianceDigestAllowedReviewerRule{Allowed: []string{"capped", "batched"}},
			&VarianceDigestNameLengthRule{MaxLength: 3600},
		},
	}
}

// VarianceDigestStore keeps variance digests by code.
type VarianceDigestStore interface {
	Find(code string) (*VarianceDigest, bool)
	Save(item *VarianceDigest)
	Remove(code string) bool
	List() []*VarianceDigest
}

// MemoryVarianceDigestStore keeps records in memory, in the order they were first saved.
type MemoryVarianceDigestStore struct {
	Items map[string]*VarianceDigest
	Order []string
}

var _ VarianceDigestStore = (*MemoryVarianceDigestStore)(nil)

func (m *MemoryVarianceDigestStore) Find(code string) (*VarianceDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceDigestStore) Save(item *VarianceDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceDigestStore) Remove(code string) bool {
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

func (m *MemoryVarianceDigestStore) List() []*VarianceDigest {
	out := []*VarianceDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceDigestStore() VarianceDigestStore {
	return &MemoryVarianceDigestStore{Items: map[string]*VarianceDigest{}, Order: []string{}}
}

// CachedVarianceDigestStore serves reads from a short-lived cache in front of another store.
type CachedVarianceDigestStore struct {
	Inner  VarianceDigestStore
	Cache  *cache.TTLCache[*VarianceDigest]
	Hits   int
	Misses int
}

var _ VarianceDigestStore = (*CachedVarianceDigestStore)(nil)

func (c *CachedVarianceDigestStore) Find(code string) (*VarianceDigest, bool) {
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

func (c *CachedVarianceDigestStore) Save(item *VarianceDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceDigestStore) List() []*VarianceDigest {
	return c.Inner.List()
}

func NewCachedVarianceDigestStore(inner VarianceDigestStore, ttl int, clockValue clock.Clock) VarianceDigestStore {
	return &CachedVarianceDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceDigestQuery selects variance digests. Empty fields match all.
type VarianceDigestQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (v *VarianceDigestQuery) Matches(item *VarianceDigest) bool {
	if v.Name != "" && text.Normalize(item.Name) != text.Normalize(v.Name) {
		return false
	}
	if item.Revision < v.MinRevision {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceDigestQuery) Apply(items []*VarianceDigest) []*VarianceDigest {
	matched := collections.Filter(items, func(candidate *VarianceDigest) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceDigests(store VarianceDigestStore, query *VarianceDigestQuery) []*VarianceDigest {
	return query.Apply(store.List())
}

// VarianceDigestStep is one step of the variance digest calculation.
type VarianceDigestStep interface {
	Describe() string
	Adjust(item *VarianceDigest, value float64) float64
}

type CapVarianceDigestAdjuster struct {
	Cap float64
}

var _ VarianceDigestStep = (*CapVarianceDigestAdjuster)(nil)

func (c *CapVarianceDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceDigestAdjuster) Adjust(item *VarianceDigest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentVarianceDigestAdjuster struct {
	Percent float64
}

var _ VarianceDigestStep = (*PercentVarianceDigestAdjuster)(nil)

func (p *PercentVarianceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceDigestAdjuster) Adjust(item *VarianceDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingVarianceDigestAdjuster struct {
	Step float64
}

var _ VarianceDigestStep = (*RoundingVarianceDigestAdjuster)(nil)

func (r *RoundingVarianceDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceDigestAdjuster) Adjust(item *VarianceDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedVarianceDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceDigestStep = (*FlaggedVarianceDigestAdjuster)(nil)

func (f *FlaggedVarianceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceDigestAdjuster) Adjust(item *VarianceDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// VarianceDigestEngine runs the variance digest steps in order and keeps a trace of each.
type VarianceDigestEngine struct {
	Steps   []VarianceDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceDigestEngine) Evaluate(item *VarianceDigest) float64 {
	current := item.EffectiveValue()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceDigestEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceDigestEngine) EvaluateAll(items []*VarianceDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVarianceDigestEngine(flagsValue *flags.Registry) *VarianceDigestEngine {
	return &VarianceDigestEngine{
		Steps: []VarianceDigestStep{
			&CapVarianceDigestAdjuster{Cap: 34048.0},
			&PercentVarianceDigestAdjuster{Percent: -8.3},
			&RoundingVarianceDigestAdjuster{Step: 5.0},
			&FlaggedVarianceDigestAdjuster{Flags: flagsValue, Flag: "variance-digest-global", Percent: 8.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 67047.4,
	}
}

// VarianceDigestCoordinator moves variance digests through their life cycle and keeps a journal of what it
// did.
type VarianceDigestCoordinator struct {
	Store     VarianceDigestStore
	Validator *VarianceDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceDigestEngine
}

func (v *VarianceDigestCoordinator) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceDigestCoordinator) Submit(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance digest %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceDigestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (v *VarianceDigestCoordinator) Close(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance digest %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceDigestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (v *VarianceDigestCoordinator) Score(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance digest %v not found", code)
	}
	result := v.Engine.Evaluate(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceDigestCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceDigestCoordinator(store VarianceDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *VarianceDigestCoordinator {
	return &VarianceDigestCoordinator{
		Store:     store,
		Validator: DefaultVarianceDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceDigestEngine(flagsValue),
	}
}

func VarianceDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeVarianceDigestCode puts a variance digest code in its canonical VD- form.
func NormalizeVarianceDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VD-") {
		return clean
	}
	return fmt.Sprintf("VD-%v", strings.ReplaceAll(clean, " ", "-"))
}
