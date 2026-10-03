// Package variance holds the facing variance records of assortment's facing work, and the rules, stores, and
// calculations around them.
package variance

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

// FacingVarianceStatus where a facing variance is in its life cycle.
type FacingVarianceStatus string

const (
	FacingVarianceStatusIdle     FacingVarianceStatus = "idle"
	FacingVarianceStatusWarming  FacingVarianceStatus = "warming"
	FacingVarianceStatusReady    FacingVarianceStatus = "ready"
	FacingVarianceStatusDraining FacingVarianceStatus = "draining"
	FacingVarianceStatusStopped  FacingVarianceStatus = "stopped"
)

// FacingVariance is the record of a facing variance and its current status.
type FacingVariance struct {
	Code       string
	Title      string
	ListPrice  float64
	Region     string
	Channel    string
	Ratio      float64
	Visible    bool
	Budget     float64
	MarginRate float64
	UpdatedAt  int
	Checksum   string
	Status     FacingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingVariance) IsTerminal() bool {
	switch f.Status {
	case FacingVarianceStatusStopped:
		return true
	}
	return false
}

func (f *FacingVariance) CanMoveTo(next FacingVarianceStatus) bool {
	switch f.Status {
	case FacingVarianceStatusIdle:
		switch next {
		case FacingVarianceStatusDraining:
			return true
		}
		return false
	case FacingVarianceStatusWarming:
		return next == FacingVarianceStatusDraining || next == FacingVarianceStatusStopped
	case FacingVarianceStatusReady:
		switch next {
		case FacingVarianceStatusDraining:
			return true
		}
		return false
	case FacingVarianceStatusDraining:
		return next == FacingVarianceStatusStopped
	}
	return false
}

func (f *FacingVariance) MoveTo(next FacingVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FacingVariance) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FacingVariance) EffectiveLoad() float64 {
	return math.Round(f.Ratio*f.Budget*100) / 100
}

func (f *FacingVariance) Copy() *FacingVariance {
	return &FacingVariance{
		Code:       f.Code,
		Title:      f.Title,
		ListPrice:  f.ListPrice,
		Region:     f.Region,
		Channel:    f.Channel,
		Ratio:      f.Ratio,
		Visible:    f.Visible,
		Budget:     f.Budget,
		MarginRate: f.MarginRate,
		UpdatedAt:  f.UpdatedAt,
		Checksum:   f.Checksum,
		Status:     f.Status,
	}
}

func (f *FacingVariance) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFacingVariance starts a facing variance in status idle.
func NewFacingVariance(code string, title string) *FacingVariance {
	return &FacingVariance{
		Code:       code,
		Title:      title,
		ListPrice:  0.0,
		Region:     "",
		Channel:    "",
		Ratio:      0.0,
		Visible:    false,
		Budget:     0.0,
		MarginRate: 0.0,
		UpdatedAt:  0,
		Checksum:   "",
		Status:     FacingVarianceStatusIdle,
	}
}

// FacingVarianceRule is a rule a facing variance must pass. Check returns its problems, or none.
type FacingVarianceRule interface {
	Check(item *FacingVariance) []string
}

type FacingVarianceBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ FacingVarianceRule = (*FacingVarianceBudgetRangeRule)(nil)

func (f *FacingVarianceBudgetRangeRule) Check(item *FacingVariance) []string {
	value := item.Budget
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingVarianceChannelLengthRule struct {
	MaxLength int
}

var _ FacingVarianceRule = (*FacingVarianceChannelLengthRule)(nil)

func (f *FacingVarianceChannelLengthRule) Check(item *FacingVariance) []string {
	size := len(item.Channel)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingVarianceRequiredRegionRule struct {
	Message string
}

var _ FacingVarianceRule = (*FacingVarianceRequiredRegionRule)(nil)

func (f *FacingVarianceRequiredRegionRule) Check(item *FacingVariance) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingVarianceRequiredTitleRule struct {
	Message string
}

var _ FacingVarianceRule = (*FacingVarianceRequiredTitleRule)(nil)

func (f *FacingVarianceRequiredTitleRule) Check(item *FacingVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingVarianceValidator runs every rule of a facing variance.
type FacingVarianceValidator struct {
	Rules []FacingVarianceRule
}

func (f *FacingVarianceValidator) Validate(item *FacingVariance) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingVarianceValidator) RequireValid(item *FacingVariance) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingVarianceValidator) ValidateAll(items []*FacingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingVarianceValidator() *FacingVarianceValidator {
	return &FacingVarianceValidator{
		Rules: []FacingVarianceRule{
			&FacingVarianceBudgetRangeRule{Min: 6.5, Max: 3866.4},
			&FacingVarianceChannelLengthRule{MaxLength: 86400},
			&FacingVarianceRequiredRegionRule{Message: "facing variance needs an entry"},
			&FacingVarianceRequiredTitleRule{Message: "facing variance needs an entry"},
		},
	}
}

// FacingVarianceStore keeps facing variances by code.
type FacingVarianceStore interface {
	Find(code string) (*FacingVariance, bool)
	Save(item *FacingVariance)
	Remove(code string) bool
	List() []*FacingVariance
}

// MemoryFacingVarianceStore keeps records in memory, in the order they were first saved.
type MemoryFacingVarianceStore struct {
	Items map[string]*FacingVariance
	Order []string
}

var _ FacingVarianceStore = (*MemoryFacingVarianceStore)(nil)

func (m *MemoryFacingVarianceStore) Find(code string) (*FacingVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingVarianceStore) Save(item *FacingVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingVarianceStore) Remove(code string) bool {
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

func (m *MemoryFacingVarianceStore) List() []*FacingVariance {
	out := []*FacingVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingVarianceStore() FacingVarianceStore {
	return &MemoryFacingVarianceStore{Items: map[string]*FacingVariance{}, Order: []string{}}
}

// CachedFacingVarianceStore serves reads from a short-lived cache in front of another store.
type CachedFacingVarianceStore struct {
	Inner  FacingVarianceStore
	Cache  *cache.TTLCache[*FacingVariance]
	Hits   int
	Misses int
}

var _ FacingVarianceStore = (*CachedFacingVarianceStore)(nil)

func (c *CachedFacingVarianceStore) Find(code string) (*FacingVariance, bool) {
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

func (c *CachedFacingVarianceStore) Save(item *FacingVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingVarianceStore) List() []*FacingVariance {
	return c.Inner.List()
}

func NewCachedFacingVarianceStore(inner FacingVarianceStore, ttl int, clockValue clock.Clock) FacingVarianceStore {
	return &CachedFacingVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingVarianceQuery selects facing variances. Empty fields match all.
type FacingVarianceQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (f *FacingVarianceQuery) Matches(item *FacingVariance) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.ListPrice < f.MinListPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingVarianceQuery) Apply(items []*FacingVariance) []*FacingVariance {
	matched := collections.Filter(items, func(candidate *FacingVariance) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingVariances(store FacingVarianceStore, query *FacingVarianceQuery) []*FacingVariance {
	return query.Apply(store.List())
}

// FacingVarianceModifier is one step of the facing variance calculation.
type FacingVarianceModifier interface {
	Describe() string
	Adjust(item *FacingVariance, value float64) float64
}

type CapFacingVarianceAdjuster struct {
	Cap float64
}

var _ FacingVarianceModifier = (*CapFacingVarianceAdjuster)(nil)

func (c *CapFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingVarianceAdjuster) Adjust(item *FacingVariance, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFacingVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingVarianceModifier = (*FlaggedFacingVarianceAdjuster)(nil)

func (f *FlaggedFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingVarianceAdjuster) Adjust(item *FacingVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFacingVarianceAdjuster struct {
	Percent float64
}

var _ FacingVarianceModifier = (*PercentFacingVarianceAdjuster)(nil)

func (p *PercentFacingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingVarianceAdjuster) Adjust(item *FacingVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FacingVarianceEngine runs the facing variance steps in order and keeps a trace of each.
type FacingVarianceEngine struct {
	Steps   []FacingVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingVarianceEngine) Price(item *FacingVariance) float64 {
	current := item.EffectiveLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingVarianceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingVarianceEngine) EvaluateAll(items []*FacingVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFacingVarianceEngine(flagsValue *flags.Registry) *FacingVarianceEngine {
	return &FacingVarianceEngine{
		Steps: []FacingVarianceModifier{
			&CapFacingVarianceAdjuster{Cap: 5222.0},
			&FlaggedFacingVarianceAdjuster{Flags: flagsValue, Flag: "facing-variance-weighted", Percent: -4.2},
			&PercentFacingVarianceAdjuster{Percent: 7.3},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 7939.1,
	}
}

// FacingVarianceWorkflow moves facing variances through their life cycle and keeps a journal of what it did.
type FacingVarianceWorkflow struct {
	Store     FacingVarianceStore
	Validator *FacingVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingVarianceEngine
}

func (f *FacingVarianceWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingVarianceWorkflow) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing variance %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FacingVarianceWorkflow) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing variance %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FacingVarianceWorkflow) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing variance %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingVarianceWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewFacingVarianceWorkflow(store FacingVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingVarianceWorkflow {
	return &FacingVarianceWorkflow{
		Store:     store,
		Validator: DefaultFacingVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingVarianceEngine(flagsValue),
	}
}

func MergeFacingVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFacingVarianceCode puts a facing variance code in its canonical FV- form.
func NormalizeFacingVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FV-") {
		return clean
	}
	return fmt.Sprintf("FV-%v", strings.ReplaceAll(clean, " ", "-"))
}
