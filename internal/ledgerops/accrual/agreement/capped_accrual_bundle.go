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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedAccrualBundleStatus where a capped accrual bundle is in its life cycle.
type CappedAccrualBundleStatus string

const (
	CappedAccrualBundleStatusDraft     CappedAccrualBundleStatus = "draft"
	CappedAccrualBundleStatusPending   CappedAccrualBundleStatus = "pending"
	CappedAccrualBundleStatusActive    CappedAccrualBundleStatus = "active"
	CappedAccrualBundleStatusSuspended CappedAccrualBundleStatus = "suspended"
	CappedAccrualBundleStatusClosed    CappedAccrualBundleStatus = "closed"
)

// CappedAccrualBundle is one capped accrual bundle, with what the planners need to act on it.
type CappedAccrualBundle struct {
	Code   string
	Name   string
	Cost   float64
	Ratio  float64
	Tags   []string
	Status CappedAccrualBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAccrualBundle) IsTerminal() bool {
	switch c.Status {
	case CappedAccrualBundleStatusClosed:
		return true
	}
	return false
}

func (c *CappedAccrualBundle) CanMoveTo(next CappedAccrualBundleStatus) bool {
	switch c.Status {
	case CappedAccrualBundleStatusDraft:
		switch next {
		case CappedAccrualBundleStatusSuspended:
			return true
		}
		return false
	case CappedAccrualBundleStatusPending:
		switch next {
		case CappedAccrualBundleStatusActive, CappedAccrualBundleStatusSuspended:
			return true
		}
		return false
	case CappedAccrualBundleStatusActive:
		switch next {
		case CappedAccrualBundleStatusSuspended, CappedAccrualBundleStatusClosed:
			return true
		}
		return false
	case CappedAccrualBundleStatusSuspended:
		switch next {
		case CappedAccrualBundleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedAccrualBundle) MoveTo(next CappedAccrualBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped accrual bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedAccrualBundle) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CappedAccrualBundle) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedAccrualBundle) WeightedExposure() float64 {
	return math.Round(c.Ratio*c.Cost*100) / 100
}

func (c *CappedAccrualBundle) Copy() *CappedAccrualBundle {
	return &CappedAccrualBundle{
		Code:   c.Code,
		Name:   c.Name,
		Cost:   c.Cost,
		Ratio:  c.Ratio,
		Tags:   c.Tags,
		Status: c.Status,
	}
}

func (c *CappedAccrualBundle) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedAccrualBundle starts a capped accrual bundle in status draft.
func NewCappedAccrualBundle(code string, name string) *CappedAccrualBundle {
	return &CappedAccrualBundle{
		Code:   code,
		Name:   name,
		Cost:   0.0,
		Ratio:  0.0,
		Tags:   []string{},
		Status: CappedAccrualBundleStatusDraft,
	}
}

// CappedAccrualBundleRule is a rule a capped accrual bundle must pass. Check returns its problems, or none.
type CappedAccrualBundleRule interface {
	Check(item *CappedAccrualBundle) []string
}

type CappedAccrualBundleCodeLengthRule struct {
	MaxLength int
}

var _ CappedAccrualBundleRule = (*CappedAccrualBundleCodeLengthRule)(nil)

func (c *CappedAccrualBundleCodeLengthRule) Check(item *CappedAccrualBundle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAccrualBundleNameLengthRule struct {
	MaxLength int
}

var _ CappedAccrualBundleRule = (*CappedAccrualBundleNameLengthRule)(nil)

func (c *CappedAccrualBundleNameLengthRule) Check(item *CappedAccrualBundle) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAccrualBundleAllowedCodeRule struct {
	Allowed []string
}

var _ CappedAccrualBundleRule = (*CappedAccrualBundleAllowedCodeRule)(nil)

func (c *CappedAccrualBundleAllowedCodeRule) Check(item *CappedAccrualBundle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// CappedAccrualBundleValidator runs every rule of a capped accrual bundle.
type CappedAccrualBundleValidator struct {
	Rules []CappedAccrualBundleRule
}

func (c *CappedAccrualBundleValidator) Validate(item *CappedAccrualBundle) []string {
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

func (c *CappedAccrualBundleValidator) RequireValid(item *CappedAccrualBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAccrualBundleValidator) ValidateAll(items []*CappedAccrualBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAccrualBundleValidator() *CappedAccrualBundleValidator {
	return &CappedAccrualBundleValidator{
		Rules: []CappedAccrualBundleRule{
			&CappedAccrualBundleCodeLengthRule{MaxLength: 16},
			&CappedAccrualBundleNameLengthRule{MaxLength: 120},
			&CappedAccrualBundleAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// CappedAccrualBundleStore keeps capped accrual bundles by code.
type CappedAccrualBundleStore interface {
	Find(code string) (*CappedAccrualBundle, bool)
	Save(item *CappedAccrualBundle)
	Remove(code string) bool
	List() []*CappedAccrualBundle
}

// MemoryCappedAccrualBundleStore keeps records in memory, in the order they were first saved.
type MemoryCappedAccrualBundleStore struct {
	Items map[string]*CappedAccrualBundle
	Order []string
}

var _ CappedAccrualBundleStore = (*MemoryCappedAccrualBundleStore)(nil)

func (m *MemoryCappedAccrualBundleStore) Find(code string) (*CappedAccrualBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedAccrualBundleStore) Save(item *CappedAccrualBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedAccrualBundleStore) Remove(code string) bool {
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

func (m *MemoryCappedAccrualBundleStore) List() []*CappedAccrualBundle {
	out := []*CappedAccrualBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedAccrualBundleStore() CappedAccrualBundleStore {
	return &MemoryCappedAccrualBundleStore{Items: map[string]*CappedAccrualBundle{}, Order: []string{}}
}

// CachedCappedAccrualBundleStore serves reads from a short-lived cache in front of another store.
type CachedCappedAccrualBundleStore struct {
	Inner  CappedAccrualBundleStore
	Cache  *cache.TTLCache[*CappedAccrualBundle]
	Hits   int
	Misses int
}

var _ CappedAccrualBundleStore = (*CachedCappedAccrualBundleStore)(nil)

func (c *CachedCappedAccrualBundleStore) Find(code string) (*CappedAccrualBundle, bool) {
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

func (c *CachedCappedAccrualBundleStore) Save(item *CappedAccrualBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedAccrualBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedAccrualBundleStore) List() []*CappedAccrualBundle {
	return c.Inner.List()
}

func NewCachedCappedAccrualBundleStore(inner CappedAccrualBundleStore, ttl int, clockValue clock.Clock) CappedAccrualBundleStore {
	return &CachedCappedAccrualBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedAccrualBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedAccrualBundleQuery selects capped accrual bundles. Empty fields match all.
type CappedAccrualBundleQuery struct {
	Name     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CappedAccrualBundleQuery) Matches(item *CappedAccrualBundle) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedAccrualBundleQuery) Apply(items []*CappedAccrualBundle) []*CappedAccrualBundle {
	matched := collections.Filter(items, func(candidate *CappedAccrualBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedAccrualBundles(store CappedAccrualBundleStore, query *CappedAccrualBundleQuery) []*CappedAccrualBundle {
	return query.Apply(store.List())
}

// CappedAccrualBundleAdjuster is one step of the capped accrual bundle calculation.
type CappedAccrualBundleAdjuster interface {
	Describe() string
	Adjust(item *CappedAccrualBundle, value float64) float64
}

type CappedAccrualBundleCostOffsetAdjuster struct {
	Weight float64
}

var _ CappedAccrualBundleAdjuster = (*CappedAccrualBundleCostOffsetAdjuster)(nil)

func (c *CappedAccrualBundleCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", c.Weight)
}

func (c *CappedAccrualBundleCostOffsetAdjuster) Adjust(item *CappedAccrualBundle, value float64) float64 {
	return value + item.Cost*c.Weight
}

type PercentCappedAccrualBundleAdjuster struct {
	Percent float64
}

var _ CappedAccrualBundleAdjuster = (*PercentCappedAccrualBundleAdjuster)(nil)

func (p *PercentCappedAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedAccrualBundleAdjuster) Adjust(item *CappedAccrualBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCappedAccrualBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedAccrualBundleAdjuster = (*FlaggedCappedAccrualBundleAdjuster)(nil)

func (f *FlaggedCappedAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedAccrualBundleAdjuster) Adjust(item *CappedAccrualBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedAccrualBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedAccrualBundleAdjuster = (*TieredCappedAccrualBundleAdjuster)(nil)

func (tcaba *TieredCappedAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaba.Bounds))
}

func (tcaba *TieredCappedAccrualBundleAdjuster) Adjust(item *CappedAccrualBundle, value float64) float64 {
	for index := range len(tcaba.Bounds) {
		if value <= tcaba.Bounds[index] && index < len(tcaba.Rates) {
			return value * tcaba.Rates[index]
		}
	}
	return value
}

// CappedAccrualBundleEngine runs the capped accrual bundle steps in order and keeps a trace of each.
type CappedAccrualBundleEngine struct {
	Steps   []CappedAccrualBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedAccrualBundleEngine) Price(item *CappedAccrualBundle) float64 {
	current := item.WeightedExposure()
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

func (c *CappedAccrualBundleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedAccrualBundleEngine) EvaluateAll(items []*CappedAccrualBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedAccrualBundleEngine(flagsValue *flags.Registry) *CappedAccrualBundleEngine {
	return &CappedAccrualBundleEngine{
		Steps: []CappedAccrualBundleAdjuster{
			&CappedAccrualBundleCostOffsetAdjuster{Weight: 1.87},
			&PercentCappedAccrualBundleAdjuster{Percent: 21.7},
			&FlaggedCappedAccrualBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-accrual-bundle-primary",
				Percent: 3.7,
			},
			&TieredCappedAccrualBundleAdjuster{Bounds: []float64{115.0, 8379.0}, Rates: []float64{0.87, 0.92}},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 35709.4,
	}
}

// CappedAccrualBundleCoordinator moves capped accrual bundles through their life cycle and keeps a journal of
// what it did.
type CappedAccrualBundleCoordinator struct {
	Store     CappedAccrualBundleStore
	Validator *CappedAccrualBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedAccrualBundleEngine
}

func (c *CappedAccrualBundleCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedAccrualBundleCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped accrual bundle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedAccrualBundleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CappedAccrualBundleCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped accrual bundle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedAccrualBundleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CappedAccrualBundleCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped accrual bundle %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedAccrualBundleCoordinator) ReviewStale(cutoff int) int {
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

func NewCappedAccrualBundleCoordinator(store CappedAccrualBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedAccrualBundleCoordinator {
	return &CappedAccrualBundleCoordinator{
		Store:     store,
		Validator: DefaultCappedAccrualBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedAccrualBundleEngine(flagsValue),
	}
}

// NormalizeCappedAccrualBundleCode puts a capped accrual bundle code in its canonical CAB- form.
func NormalizeCappedAccrualBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CAB-") {
		return clean
	}
	return fmt.Sprintf("CAB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CappedAccrualBundleBudgetFit counts how many amounts fit in a budget of 42883.0, in order.
func CappedAccrualBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42883.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
