package tieredpreferenceestimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceRollupStatus where a preference rollup is in its life cycle.
type PreferenceRollupStatus string

const (
	PreferenceRollupStatusProposed  PreferenceRollupStatus = "proposed"
	PreferenceRollupStatusApproved  PreferenceRollupStatus = "approved"
	PreferenceRollupStatusRejected  PreferenceRollupStatus = "rejected"
	PreferenceRollupStatusWithdrawn PreferenceRollupStatus = "withdrawn"
)

// PreferenceRollup is a preference rollup as the preference team keeps it.
type PreferenceRollup struct {
	Code       string
	Title      string
	MarginRate float64
	GraceDays  int
	FloorValue float64
	Unit       string
	UnitPrice  float64
	Reviewer   string
	Archived   bool
	Label      string
	ShelfCode  string
	Status     PreferenceRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceRollup) IsTerminal() bool {
	switch p.Status {
	case PreferenceRollupStatusWithdrawn:
		return true
	}
	return false
}

func (p *PreferenceRollup) CanMoveTo(next PreferenceRollupStatus) bool {
	switch p.Status {
	case PreferenceRollupStatusProposed:
		switch next {
		case PreferenceRollupStatusRejected, PreferenceRollupStatusWithdrawn:
			return true
		}
		return false
	case PreferenceRollupStatusApproved:
		return next == PreferenceRollupStatusRejected || next == PreferenceRollupStatusWithdrawn
	case PreferenceRollupStatusRejected:
		return next == PreferenceRollupStatusWithdrawn
	}
	return false
}

func (p *PreferenceRollup) MoveTo(next PreferenceRollupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference rollup %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "preference rollup", p.Code)
}

func (p *PreferenceRollup) WeightedTotal() float64 {
	return math.Round((p.UnitPrice+float64(p.GraceDays))*100) / 100
}

func (p *PreferenceRollup) Copy() *PreferenceRollup {
	return &PreferenceRollup{
		Code:       p.Code,
		Title:      p.Title,
		MarginRate: p.MarginRate,
		GraceDays:  p.GraceDays,
		FloorValue: p.FloorValue,
		Unit:       p.Unit,
		UnitPrice:  p.UnitPrice,
		Reviewer:   p.Reviewer,
		Archived:   p.Archived,
		Label:      p.Label,
		ShelfCode:  p.ShelfCode,
		Status:     p.Status,
	}
}

func (p *PreferenceRollup) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPreferenceRollup starts a preference rollup in status proposed.
func NewPreferenceRollup(code string, title string) *PreferenceRollup {
	return &PreferenceRollup{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		GraceDays:  0,
		FloorValue: 0.0,
		Unit:       "",
		UnitPrice:  0.0,
		Reviewer:   "",
		Archived:   false,
		Label:      "",
		ShelfCode:  "",
		Status:     PreferenceRollupStatusProposed,
	}
}

// PreferenceRollupRule is a rule a preference rollup must pass. Check returns its problems, or none.
type PreferenceRollupRule interface {
	Check(item *PreferenceRollup) []string
}

type PreferenceRollupCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceRollupRule = (*PreferenceRollupCodeLengthRule)(nil)

func (p *PreferenceRollupCodeLengthRule) Check(item *PreferenceRollup) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceRollupCodePrefixRule struct {
	Prefix string
}

var _ PreferenceRollupRule = (*PreferenceRollupCodePrefixRule)(nil)

func (p *PreferenceRollupCodePrefixRule) Check(item *PreferenceRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PreferenceRollupArchivedGuardRule struct {
	Limit float64
}

var _ PreferenceRollupRule = (*PreferenceRollupArchivedGuardRule)(nil)

func (p *PreferenceRollupArchivedGuardRule) Check(item *PreferenceRollup) []string {
	if item.Archived && item.MarginRate > p.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while archived", item.MarginRate, p.Limit)}
	}
	return []string{}
}

type PreferenceRollupUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceRollupRule = (*PreferenceRollupUnitPriceRangeRule)(nil)

func (p *PreferenceRollupUnitPriceRangeRule) Check(item *PreferenceRollup) []string {
	value := item.UnitPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PreferenceRollupValidator runs every rule of a preference rollup.
type PreferenceRollupValidator struct {
	Rules []PreferenceRollupRule
}

func (p *PreferenceRollupValidator) Validate(item *PreferenceRollup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceRollupValidator) RequireValid(item *PreferenceRollup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceRollupValidator) ValidateAll(items []*PreferenceRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceRollupValidator() *PreferenceRollupValidator {
	return &PreferenceRollupValidator{
		Rules: []PreferenceRollupRule{
			&PreferenceRollupCodeLengthRule{MaxLength: 86400},
			&PreferenceRollupCodePrefixRule{Prefix: "OPS"},
			&PreferenceRollupArchivedGuardRule{Limit: 4.4},
			&PreferenceRollupUnitPriceRangeRule{Min: 1.0, Max: 1524.2},
		},
	}
}

// PreferenceRollupStore keeps preference rollups by code.
type PreferenceRollupStore interface {
	Find(code string) (*PreferenceRollup, bool)
	Save(item *PreferenceRollup)
	Remove(code string) bool
	List() []*PreferenceRollup
}

// MemoryPreferenceRollupStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceRollupStore struct {
	Items map[string]*PreferenceRollup
	Order []string
}

var _ PreferenceRollupStore = (*MemoryPreferenceRollupStore)(nil)

func (m *MemoryPreferenceRollupStore) Find(code string) (*PreferenceRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceRollupStore) Save(item *PreferenceRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceRollupStore) Remove(code string) bool {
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

func (m *MemoryPreferenceRollupStore) List() []*PreferenceRollup {
	out := []*PreferenceRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceRollupStore() PreferenceRollupStore {
	return &MemoryPreferenceRollupStore{Items: map[string]*PreferenceRollup{}, Order: []string{}}
}

// CachedPreferenceRollupStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceRollupStore struct {
	Inner  PreferenceRollupStore
	Cache  *cache.TTLCache[*PreferenceRollup]
	Hits   int
	Misses int
}

var _ PreferenceRollupStore = (*CachedPreferenceRollupStore)(nil)

func (c *CachedPreferenceRollupStore) Find(code string) (*PreferenceRollup, bool) {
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

func (c *CachedPreferenceRollupStore) Save(item *PreferenceRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceRollupStore) List() []*PreferenceRollup {
	return c.Inner.List()
}

func NewCachedPreferenceRollupStore(inner PreferenceRollupStore, ttl int, clockValue clock.Clock) PreferenceRollupStore {
	return &CachedPreferenceRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceRollupQuery selects preference rollups. Empty fields match all.
type PreferenceRollupQuery struct {
	Unit         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PreferenceRollupQuery) Matches(item *PreferenceRollup) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceRollupQuery) Apply(items []*PreferenceRollup) []*PreferenceRollup {
	matched := collections.Filter(items, func(candidate *PreferenceRollup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceRollups(store PreferenceRollupStore, query *PreferenceRollupQuery) []*PreferenceRollup {
	return query.Apply(store.List())
}

// PreferenceRollupFactor is one step of the preference rollup calculation.
type PreferenceRollupFactor interface {
	Describe() string
	Adjust(item *PreferenceRollup, value float64) float64
}

type FlaggedPreferenceRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceRollupFactor = (*FlaggedPreferenceRollupAdjuster)(nil)

func (f *FlaggedPreferenceRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceRollupAdjuster) Adjust(item *PreferenceRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPreferenceRollupAdjuster struct {
	Percent float64
}

var _ PreferenceRollupFactor = (*PercentPreferenceRollupAdjuster)(nil)

func (p *PercentPreferenceRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceRollupAdjuster) Adjust(item *PreferenceRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPreferenceRollupAdjuster struct {
	Step float64
}

var _ PreferenceRollupFactor = (*RoundingPreferenceRollupAdjuster)(nil)

func (r *RoundingPreferenceRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceRollupAdjuster) Adjust(item *PreferenceRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPreferenceRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceRollupFactor = (*TieredPreferenceRollupAdjuster)(nil)

func (tpra *TieredPreferenceRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpra.Bounds))
}

func (tpra *TieredPreferenceRollupAdjuster) Adjust(item *PreferenceRollup, value float64) float64 {
	for index := range len(tpra.Bounds) {
		if value <= tpra.Bounds[index] && index < len(tpra.Rates) {
			return value * tpra.Rates[index]
		}
	}
	return value
}

// PreferenceRollupEngine runs the preference rollup steps in order and keeps a trace of each.
type PreferenceRollupEngine struct {
	Steps   []PreferenceRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceRollupEngine) Compute(item *PreferenceRollup) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PreferenceRollupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceRollupEngine) EvaluateAll(items []*PreferenceRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferenceRollupEngine(flagsValue *flags.Registry) *PreferenceRollupEngine {
	return &PreferenceRollupEngine{
		Steps: []PreferenceRollupFactor{
			&FlaggedPreferenceRollupAdjuster{Flags: flagsValue, Flag: "preference-rollup-global", Percent: 9.9},
			&PercentPreferenceRollupAdjuster{Percent: -16.9},
			&RoundingPreferenceRollupAdjuster{Step: 1.0},
			&TieredPreferenceRollupAdjuster{
				Bounds: []float64{1984.0, 3411.0, 4296.0, 4593.0},
				Rates:  []float64{1.11, 1.08, 1.05, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 30146.8,
	}
}

// PreferenceRollupView how screens and exports show a preference rollup.
type PreferenceRollupView struct {
	CodeText      string
	Title         string
	MarginRate    string
	GraceDaysText string
	FloorValue    string
	Unit          string
	UnitPriceText string
	Reviewer      string
	ArchivedText  string
	Label         string
	ShelfCode     string
	StatusLabel   string
}

func ToPreferenceRollupView(item *PreferenceRollup) *PreferenceRollupView {
	return &PreferenceRollupView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 120),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Unit:          text.Truncate(item.Unit, 120),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Reviewer:      item.Reviewer,
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		Label:         text.Truncate(item.Label, 64),
		ShelfCode:     item.ShelfCode,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceRollupViews(items []*PreferenceRollup) []*PreferenceRollupView {
	views := []*PreferenceRollupView{}
	for _, item := range items {
		views = append(views, ToPreferenceRollupView(item))
	}
	return views
}

func SumPreferenceRollupView(view *PreferenceRollupView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedMarginRate + float64(parsedGraceDays) + parsedFloorValue, nil
}

// PreferenceRollupWorkflow moves preference rollups through their life cycle and keeps a journal of what it
// did.
type PreferenceRollupWorkflow struct {
	Store     PreferenceRollupStore
	Validator *PreferenceRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferenceRollupEngine
}

func (p *PreferenceRollupWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceRollupWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference rollup %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceRollupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PreferenceRollupWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference rollup %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceRollupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PreferenceRollupWorkflow) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference rollup %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferenceRollupWorkflow) Sweep(cutoff int) int {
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

func NewPreferenceRollupWorkflow(store PreferenceRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferenceRollupWorkflow {
	return &PreferenceRollupWorkflow{
		Store:     store,
		Validator: DefaultPreferenceRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferenceRollupEngine(flagsValue),
	}
}

// PreferenceRollupBudgetFit counts how many amounts fit in a budget of 33251.0, in order.
func PreferenceRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33251.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PreferenceRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
