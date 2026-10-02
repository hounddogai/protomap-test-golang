package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideSlotStatus where a curbside slot is in its life cycle.
type CurbsideSlotStatus string

const (
	CurbsideSlotStatusOpen     CurbsideSlotStatus = "open"
	CurbsideSlotStatusInReview CurbsideSlotStatus = "in_review"
	CurbsideSlotStatusResolved CurbsideSlotStatus = "resolved"
	CurbsideSlotStatusReopened CurbsideSlotStatus = "reopened"
	CurbsideSlotStatusArchived CurbsideSlotStatus = "archived"
)

// CurbsideSlot is the record of a curbside slot and its current status.
type CurbsideSlot struct {
	Code     string
	Name     string
	Margin   float64
	Timezone string
	TaxCode  string
	EndsAt   int
	Status   CurbsideSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideSlot) IsTerminal() bool {
	switch c.Status {
	case CurbsideSlotStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideSlot) CanMoveTo(next CurbsideSlotStatus) bool {
	switch c.Status {
	case CurbsideSlotStatusOpen:
		return next == CurbsideSlotStatusInReview || next == CurbsideSlotStatusArchived
	case CurbsideSlotStatusInReview:
		switch next {
		case CurbsideSlotStatusReopened:
			return true
		}
		return false
	case CurbsideSlotStatusResolved:
		return next == CurbsideSlotStatusArchived
	case CurbsideSlotStatusReopened:
		return next == CurbsideSlotStatusArchived
	}
	return false
}

func (c *CurbsideSlot) MoveTo(next CurbsideSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideSlot) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CurbsideSlot) WeightedValue() float64 {
	return math.Round((float64(c.EndsAt)+c.Margin)*100) / 100
}

func (c *CurbsideSlot) Copy() *CurbsideSlot {
	return &CurbsideSlot{
		Code:     c.Code,
		Name:     c.Name,
		Margin:   c.Margin,
		Timezone: c.Timezone,
		TaxCode:  c.TaxCode,
		EndsAt:   c.EndsAt,
		Status:   c.Status,
	}
}

func (c *CurbsideSlot) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCurbsideSlot starts a curbside slot in status open.
func NewCurbsideSlot(code string, name string) *CurbsideSlot {
	return &CurbsideSlot{
		Code:     code,
		Name:     name,
		Margin:   0.0,
		Timezone: "",
		TaxCode:  "",
		EndsAt:   0,
		Status:   CurbsideSlotStatusOpen,
	}
}

// CurbsideSlotRule is a rule a curbside slot must pass. Check returns its problems, or none.
type CurbsideSlotRule interface {
	Check(item *CurbsideSlot) []string
}

type CurbsideSlotCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideSlotRule = (*CurbsideSlotCodeLengthRule)(nil)

func (c *CurbsideSlotCodeLengthRule) Check(item *CurbsideSlot) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideSlotRequiredCodeRule struct {
	Message string
}

var _ CurbsideSlotRule = (*CurbsideSlotRequiredCodeRule)(nil)

func (c *CurbsideSlotRequiredCodeRule) Check(item *CurbsideSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideSlotNameLengthRule struct {
	MaxLength int
}

var _ CurbsideSlotRule = (*CurbsideSlotNameLengthRule)(nil)

func (c *CurbsideSlotNameLengthRule) Check(item *CurbsideSlot) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideSlotAllowedTaxCodeRule struct {
	Allowed []string
}

var _ CurbsideSlotRule = (*CurbsideSlotAllowedTaxCodeRule)(nil)

func (c *CurbsideSlotAllowedTaxCodeRule) Check(item *CurbsideSlot) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is unknown", item.TaxCode)}
	}
	return []string{}
}

type CurbsideSlotRequiredNameRule struct {
	Message string
}

var _ CurbsideSlotRule = (*CurbsideSlotRequiredNameRule)(nil)

func (c *CurbsideSlotRequiredNameRule) Check(item *CurbsideSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideSlotRequiredTaxCodeRule struct {
	Message string
}

var _ CurbsideSlotRule = (*CurbsideSlotRequiredTaxCodeRule)(nil)

func (c *CurbsideSlotRequiredTaxCodeRule) Check(item *CurbsideSlot) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideSlotValidator runs every rule of a curbside slot.
type CurbsideSlotValidator struct {
	Rules []CurbsideSlotRule
}

func (c *CurbsideSlotValidator) Validate(item *CurbsideSlot) []string {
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

func (c *CurbsideSlotValidator) RequireValid(item *CurbsideSlot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideSlotValidator) ValidateAll(items []*CurbsideSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideSlotValidator() *CurbsideSlotValidator {
	return &CurbsideSlotValidator{
		Rules: []CurbsideSlotRule{
			&CurbsideSlotCodeLengthRule{MaxLength: 1000},
			&CurbsideSlotRequiredCodeRule{Message: "curbside slot needs a value"},
			&CurbsideSlotNameLengthRule{MaxLength: 16},
			&CurbsideSlotAllowedTaxCodeRule{Allowed: []string{"rolling", "default", "default"}},
			&CurbsideSlotRequiredNameRule{Message: "curbside slot needs a value"},
			&CurbsideSlotRequiredTaxCodeRule{Message: "curbside slot needs a value"},
		},
	}
}

// CurbsideSlotStore keeps curbside slots by code.
type CurbsideSlotStore interface {
	Find(code string) (*CurbsideSlot, bool)
	Save(item *CurbsideSlot)
	Remove(code string) bool
	List() []*CurbsideSlot
}

// MemoryCurbsideSlotStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideSlotStore struct {
	Items map[string]*CurbsideSlot
	Order []string
}

var _ CurbsideSlotStore = (*MemoryCurbsideSlotStore)(nil)

func (m *MemoryCurbsideSlotStore) Find(code string) (*CurbsideSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideSlotStore) Save(item *CurbsideSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideSlotStore) Remove(code string) bool {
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

func (m *MemoryCurbsideSlotStore) List() []*CurbsideSlot {
	out := []*CurbsideSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideSlotStore() CurbsideSlotStore {
	return &MemoryCurbsideSlotStore{Items: map[string]*CurbsideSlot{}, Order: []string{}}
}

// CachedCurbsideSlotStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideSlotStore struct {
	Inner  CurbsideSlotStore
	Cache  *cache.TTLCache[*CurbsideSlot]
	Hits   int
	Misses int
}

var _ CurbsideSlotStore = (*CachedCurbsideSlotStore)(nil)

func (c *CachedCurbsideSlotStore) Find(code string) (*CurbsideSlot, bool) {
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

func (c *CachedCurbsideSlotStore) Save(item *CurbsideSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideSlotStore) List() []*CurbsideSlot {
	return c.Inner.List()
}

func NewCachedCurbsideSlotStore(inner CurbsideSlotStore, ttl int, clockValue clock.Clock) CurbsideSlotStore {
	return &CachedCurbsideSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideSlotQuery selects curbside slots. Empty fields match all.
type CurbsideSlotQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CurbsideSlotQuery) Matches(item *CurbsideSlot) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideSlotQuery) Apply(items []*CurbsideSlot) []*CurbsideSlot {
	matched := collections.Filter(items, func(candidate *CurbsideSlot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideSlots(store CurbsideSlotStore, query *CurbsideSlotQuery) []*CurbsideSlot {
	return query.Apply(store.List())
}

// CurbsideSlotFactor is one step of the curbside slot calculation.
type CurbsideSlotFactor interface {
	Describe() string
	Adjust(item *CurbsideSlot, value float64) float64
}

type PercentCurbsideSlotAdjuster struct {
	Percent float64
}

var _ CurbsideSlotFactor = (*PercentCurbsideSlotAdjuster)(nil)

func (p *PercentCurbsideSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideSlotAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCurbsideSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideSlotFactor = (*FlaggedCurbsideSlotAdjuster)(nil)

func (f *FlaggedCurbsideSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideSlotAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCurbsideSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideSlotFactor = (*TieredCurbsideSlotAdjuster)(nil)

func (tcsa *TieredCurbsideSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredCurbsideSlotAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type CurbsideSlotEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideSlotFactor = (*CurbsideSlotEndsAtOffsetAdjuster)(nil)

func (c *CurbsideSlotEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", c.Weight)
}

func (c *CurbsideSlotEndsAtOffsetAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	return value + float64(item.EndsAt)*c.Weight
}

type CapCurbsideSlotAdjuster struct {
	Cap float64
}

var _ CurbsideSlotFactor = (*CapCurbsideSlotAdjuster)(nil)

func (c *CapCurbsideSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideSlotAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCurbsideSlotAdjuster struct {
	Minimum float64
}

var _ CurbsideSlotFactor = (*MinimumCurbsideSlotAdjuster)(nil)

func (m *MinimumCurbsideSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideSlotAdjuster) Adjust(item *CurbsideSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CurbsideSlotEngine runs the curbside slot steps in order and keeps a trace of each.
type CurbsideSlotEngine struct {
	Steps   []CurbsideSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideSlotEngine) Evaluate(item *CurbsideSlot) float64 {
	current := item.WeightedValue()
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

func (c *CurbsideSlotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideSlotEngine) EvaluateAll(items []*CurbsideSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideSlotEngine(flagsValue *flags.Registry) *CurbsideSlotEngine {
	return &CurbsideSlotEngine{
		Steps: []CurbsideSlotFactor{
			&PercentCurbsideSlotAdjuster{Percent: 3.3},
			&FlaggedCurbsideSlotAdjuster{Flags: flagsValue, Flag: "curbside-slot-manual", Percent: -7.5},
			&TieredCurbsideSlotAdjuster{
				Bounds: []float64{2821.0, 4464.0, 9282.0},
				Rates:  []float64{1.02, 0.8, 1.01},
			},
			&CurbsideSlotEndsAtOffsetAdjuster{Weight: 0.75},
			&CapCurbsideSlotAdjuster{Cap: 17271.0},
			&MinimumCurbsideSlotAdjuster{Minimum: 13.6},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 58912.9,
	}
}

// CurbsideSlotView how screens and exports show a curbside slot.
type CurbsideSlotView struct {
	Code        string
	NameText    string
	MarginText  string
	Timezone    string
	TaxCode     string
	EndsAtText  string
	StatusLabel string
}

func ToCurbsideSlotView(item *CurbsideSlot) *CurbsideSlotView {
	return &CurbsideSlotView{
		Code:        text.Truncate(item.Code, 40),
		NameText:    item.Name,
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 80),
		TaxCode:     item.TaxCode,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideSlotViews(items []*CurbsideSlot) []*CurbsideSlotView {
	views := []*CurbsideSlotView{}
	for _, item := range items {
		views = append(views, ToCurbsideSlotView(item))
	}
	return views
}

func SumCurbsideSlotView(view *CurbsideSlotView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMargin + float64(parsedEndsAt), nil
}

// CurbsideSlotCoordinator moves curbside slots through their life cycle and keeps a journal of what it did.
type CurbsideSlotCoordinator struct {
	Store     CurbsideSlotStore
	Validator *CurbsideSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CurbsideSlotEngine
}

func (c *CurbsideSlotCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideSlotCoordinator) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside slot %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideSlotStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CurbsideSlotCoordinator) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside slot %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideSlotStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CurbsideSlotCoordinator) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("curbside slot %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CurbsideSlotCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewCurbsideSlotCoordinator(store CurbsideSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *CurbsideSlotCoordinator {
	return &CurbsideSlotCoordinator{
		Store:     store,
		Validator: DefaultCurbsideSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCurbsideSlotEngine(flagsValue),
	}
}

// CurbsideSlotBudgetFit counts how many amounts fit in a budget of 66303.0, in order.
func CurbsideSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66303.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CurbsideSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeCurbsideSlotCode puts a curbside slot code in its canonical CS- form.
func NormalizeCurbsideSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CurbsideSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
