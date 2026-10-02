// Package variance holds the commission variance records of marketplace's commission work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionVarianceStatus where a commission variance is in its life cycle.
type CommissionVarianceStatus string

const (
	CommissionVarianceStatusRequested CommissionVarianceStatus = "requested"
	CommissionVarianceStatusGranted   CommissionVarianceStatus = "granted"
	CommissionVarianceStatusRevoked   CommissionVarianceStatus = "revoked"
	CommissionVarianceStatusExpired   CommissionVarianceStatus = "expired"
)

// CommissionVariance is the record of a commission variance and its current status.
type CommissionVariance struct {
	Code            string
	Label           string
	Phone           string
	Minimum         float64
	Visible         bool
	Quantity        int
	DurationMinutes int
	Currency        string
	Status          CommissionVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionVariance) IsTerminal() bool {
	switch c.Status {
	case CommissionVarianceStatusExpired:
		return true
	}
	return false
}

func (c *CommissionVariance) CanMoveTo(next CommissionVarianceStatus) bool {
	switch c.Status {
	case CommissionVarianceStatusRequested:
		return next == CommissionVarianceStatusRevoked
	case CommissionVarianceStatusGranted:
		return next == CommissionVarianceStatusRevoked || next == CommissionVarianceStatusExpired
	case CommissionVarianceStatusRevoked:
		return next == CommissionVarianceStatusExpired
	}
	return false
}

func (c *CommissionVariance) MoveTo(next CommissionVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionVariance) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CommissionVariance) NetVolume() float64 {
	return math.Round((float64(c.DurationMinutes)+float64(c.Quantity))*100) / 100
}

func (c *CommissionVariance) Copy() *CommissionVariance {
	return &CommissionVariance{
		Code:            c.Code,
		Label:           c.Label,
		Phone:           c.Phone,
		Minimum:         c.Minimum,
		Visible:         c.Visible,
		Quantity:        c.Quantity,
		DurationMinutes: c.DurationMinutes,
		Currency:        c.Currency,
		Status:          c.Status,
	}
}

func (c *CommissionVariance) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCommissionVariance starts a commission variance in status requested.
func NewCommissionVariance(code string, label string) *CommissionVariance {
	return &CommissionVariance{
		Code:            code,
		Label:           label,
		Phone:           "",
		Minimum:         0.0,
		Visible:         false,
		Quantity:        0,
		DurationMinutes: 0,
		Currency:        "",
		Status:          CommissionVarianceStatusRequested,
	}
}

// CommissionVarianceRule is a rule a commission variance must pass. Check returns its problems, or none.
type CommissionVarianceRule interface {
	Check(item *CommissionVariance) []string
}

type CommissionVarianceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CommissionVarianceRule = (*CommissionVarianceDurationMinutesRangeRule)(nil)

func (c *CommissionVarianceDurationMinutesRangeRule) Check(item *CommissionVariance) []string {
	value := item.DurationMinutes
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionVariancePhoneLengthRule struct {
	MaxLength int
}

var _ CommissionVarianceRule = (*CommissionVariancePhoneLengthRule)(nil)

func (c *CommissionVariancePhoneLengthRule) Check(item *CommissionVariance) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionVarianceRequiredCodeRule struct {
	Message string
}

var _ CommissionVarianceRule = (*CommissionVarianceRequiredCodeRule)(nil)

func (c *CommissionVarianceRequiredCodeRule) Check(item *CommissionVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionVarianceQuantityRangeRule struct {
	Min int
	Max int
}

var _ CommissionVarianceRule = (*CommissionVarianceQuantityRangeRule)(nil)

func (c *CommissionVarianceQuantityRangeRule) Check(item *CommissionVariance) []string {
	value := item.Quantity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionVarianceAllowedPhoneRule struct {
	Allowed []string
}

var _ CommissionVarianceRule = (*CommissionVarianceAllowedPhoneRule)(nil)

func (c *CommissionVarianceAllowedPhoneRule) Check(item *CommissionVariance) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is inconsistent", item.Phone)}
	}
	return []string{}
}

type CommissionVarianceCodeLengthRule struct {
	MaxLength int
}

var _ CommissionVarianceRule = (*CommissionVarianceCodeLengthRule)(nil)

func (c *CommissionVarianceCodeLengthRule) Check(item *CommissionVariance) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionVarianceValidator runs every rule of a commission variance.
type CommissionVarianceValidator struct {
	Rules []CommissionVarianceRule
}

func (c *CommissionVarianceValidator) Validate(item *CommissionVariance) []string {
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

func (c *CommissionVarianceValidator) RequireValid(item *CommissionVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionVarianceValidator) ValidateAll(items []*CommissionVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionVarianceValidator() *CommissionVarianceValidator {
	return &CommissionVarianceValidator{
		Rules: []CommissionVarianceRule{
			&CommissionVarianceDurationMinutesRangeRule{Min: 120, Max: 1000},
			&CommissionVariancePhoneLengthRule{MaxLength: 1000},
			&CommissionVarianceRequiredCodeRule{Message: "commission variance needs this field"},
			&CommissionVarianceQuantityRangeRule{Min: 1000, Max: 86400},
			&CommissionVarianceAllowedPhoneRule{Allowed: []string{"rolling", "global", "weighted"}},
			&CommissionVarianceCodeLengthRule{MaxLength: 255},
		},
	}
}

// CommissionVarianceStore keeps commission variances by code.
type CommissionVarianceStore interface {
	Find(code string) (*CommissionVariance, bool)
	Save(item *CommissionVariance)
	Remove(code string) bool
	List() []*CommissionVariance
}

// MemoryCommissionVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCommissionVarianceStore struct {
	Items map[string]*CommissionVariance
	Order []string
}

var _ CommissionVarianceStore = (*MemoryCommissionVarianceStore)(nil)

func (m *MemoryCommissionVarianceStore) Find(code string) (*CommissionVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionVarianceStore) Save(item *CommissionVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionVarianceStore) Remove(code string) bool {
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

func (m *MemoryCommissionVarianceStore) List() []*CommissionVariance {
	out := []*CommissionVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionVarianceStore() CommissionVarianceStore {
	return &MemoryCommissionVarianceStore{Items: map[string]*CommissionVariance{}, Order: []string{}}
}

// CachedCommissionVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCommissionVarianceStore struct {
	Inner  CommissionVarianceStore
	Cache  *cache.TTLCache[*CommissionVariance]
	Hits   int
	Misses int
}

var _ CommissionVarianceStore = (*CachedCommissionVarianceStore)(nil)

func (c *CachedCommissionVarianceStore) Find(code string) (*CommissionVariance, bool) {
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

func (c *CachedCommissionVarianceStore) Save(item *CommissionVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionVarianceStore) List() []*CommissionVariance {
	return c.Inner.List()
}

func NewCachedCommissionVarianceStore(inner CommissionVarianceStore, ttl int, clockValue clock.Clock) CommissionVarianceStore {
	return &CachedCommissionVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionVarianceQuery selects commission variances. Empty fields match all.
type CommissionVarianceQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CommissionVarianceQuery) Matches(item *CommissionVariance) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionVarianceQuery) Apply(items []*CommissionVariance) []*CommissionVariance {
	matched := collections.Filter(items, func(candidate *CommissionVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionVariances(store CommissionVarianceStore, query *CommissionVarianceQuery) []*CommissionVariance {
	return query.Apply(store.List())
}

// CommissionVarianceFactor is one step of the commission variance calculation.
type CommissionVarianceFactor interface {
	Describe() string
	Adjust(item *CommissionVariance, value float64) float64
}

type CommissionVarianceQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CommissionVarianceFactor = (*CommissionVarianceQuantityOffsetAdjuster)(nil)

func (c *CommissionVarianceQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CommissionVarianceQuantityOffsetAdjuster) Adjust(item *CommissionVariance, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type CapCommissionVarianceAdjuster struct {
	Cap float64
}

var _ CommissionVarianceFactor = (*CapCommissionVarianceAdjuster)(nil)

func (c *CapCommissionVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionVarianceAdjuster) Adjust(item *CommissionVariance, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCommissionVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionVarianceFactor = (*FlaggedCommissionVarianceAdjuster)(nil)

func (f *FlaggedCommissionVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionVarianceAdjuster) Adjust(item *CommissionVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CommissionVarianceEngine runs the commission variance steps in order and keeps a trace of each.
type CommissionVarianceEngine struct {
	Steps   []CommissionVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionVarianceEngine) Compute(item *CommissionVariance) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionVarianceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionVarianceEngine) EvaluateAll(items []*CommissionVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCommissionVarianceEngine(flagsValue *flags.Registry) *CommissionVarianceEngine {
	return &CommissionVarianceEngine{
		Steps: []CommissionVarianceFactor{
			&CommissionVarianceQuantityOffsetAdjuster{Weight: 0.65},
			&CapCommissionVarianceAdjuster{Cap: 33103.0},
			&FlaggedCommissionVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-variance-adaptive",
				Percent: -0.8,
			},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 23336.9,
	}
}

// CommissionVarianceDesk moves commission variances through their life cycle and keeps a journal of what it
// did.
type CommissionVarianceDesk struct {
	Store     CommissionVarianceStore
	Validator *CommissionVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionVarianceEngine
}

func (c *CommissionVarianceDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionVarianceDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission variance %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionVarianceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CommissionVarianceDesk) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission variance %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionVarianceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CommissionVarianceDesk) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission variance %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionVarianceDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCommissionVarianceDesk(store CommissionVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionVarianceDesk {
	return &CommissionVarianceDesk{
		Store:     store,
		Validator: DefaultCommissionVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionVarianceEngine(flagsValue),
	}
}

func CommissionVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// CommissionVarianceBudgetFit counts how many amounts fit in a budget of 75271.0, in order.
func CommissionVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75271.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCommissionVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
