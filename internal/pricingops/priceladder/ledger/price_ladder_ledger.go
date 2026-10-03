// Package ledger holds the price ladder ledger records of pricingops's price ladder work, and the rules,
// stores, and calculations around them.
package ledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderLedgerStatus where a price ladder ledger is in its life cycle.
type PriceLadderLedgerStatus string

const (
	PriceLadderLedgerStatusCreated   PriceLadderLedgerStatus = "created"
	PriceLadderLedgerStatusValidated PriceLadderLedgerStatus = "validated"
	PriceLadderLedgerStatusPublished PriceLadderLedgerStatus = "published"
	PriceLadderLedgerStatusRetired   PriceLadderLedgerStatus = "retired"
)

// PriceLadderLedger is a price ladder ledger as the price ladder team keeps it.
type PriceLadderLedger struct {
	Code      string
	Label     string
	UnitPrice float64
	Segment   string
	Checksum  string
	Currency  string
	Visible   bool
	Summary   string
	Region    string
	Discount  float64
	Status    PriceLadderLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderLedger) IsTerminal() bool {
	switch p.Status {
	case PriceLadderLedgerStatusRetired:
		return true
	}
	return false
}

func (p *PriceLadderLedger) CanMoveTo(next PriceLadderLedgerStatus) bool {
	switch p.Status {
	case PriceLadderLedgerStatusCreated:
		return next == PriceLadderLedgerStatusRetired
	case PriceLadderLedgerStatusValidated:
		return next == PriceLadderLedgerStatusPublished || next == PriceLadderLedgerStatusRetired
	case PriceLadderLedgerStatusPublished:
		switch next {
		case PriceLadderLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderLedger) MoveTo(next PriceLadderLedgerStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder ledger %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "price ladder ledger", p.Code)
}

func (p *PriceLadderLedger) AdjustedValue() float64 {
	return math.Round((p.UnitPrice-p.Discount)*100) / 100
}

func (p *PriceLadderLedger) Copy() *PriceLadderLedger {
	return &PriceLadderLedger{
		Code:      p.Code,
		Label:     p.Label,
		UnitPrice: p.UnitPrice,
		Segment:   p.Segment,
		Checksum:  p.Checksum,
		Currency:  p.Currency,
		Visible:   p.Visible,
		Summary:   p.Summary,
		Region:    p.Region,
		Discount:  p.Discount,
		Status:    p.Status,
	}
}

func (p *PriceLadderLedger) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceLadderLedger starts a price ladder ledger in status created.
func NewPriceLadderLedger(code string, label string) *PriceLadderLedger {
	return &PriceLadderLedger{
		Code:      code,
		Label:     label,
		UnitPrice: 0.0,
		Segment:   "",
		Checksum:  "",
		Currency:  "",
		Visible:   false,
		Summary:   "",
		Region:    "",
		Discount:  0.0,
		Status:    PriceLadderLedgerStatusCreated,
	}
}

// PriceLadderLedgerRule is a rule a price ladder ledger must pass. Check returns its problems, or none.
type PriceLadderLedgerRule interface {
	Check(item *PriceLadderLedger) []string
}

type PriceLadderLedgerVisibleGuardRule struct {
	Limit float64
}

var _ PriceLadderLedgerRule = (*PriceLadderLedgerVisibleGuardRule)(nil)

func (p *PriceLadderLedgerVisibleGuardRule) Check(item *PriceLadderLedger) []string {
	if item.Visible && item.UnitPrice > p.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while visible", item.UnitPrice, p.Limit)}
	}
	return []string{}
}

type PriceLadderLedgerLabelLengthRule struct {
	MaxLength int
}

var _ PriceLadderLedgerRule = (*PriceLadderLedgerLabelLengthRule)(nil)

func (p *PriceLadderLedgerLabelLengthRule) Check(item *PriceLadderLedger) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderLedgerUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderLedgerRule = (*PriceLadderLedgerUnitPriceRangeRule)(nil)

func (p *PriceLadderLedgerUnitPriceRangeRule) Check(item *PriceLadderLedger) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderLedgerCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderLedgerRule = (*PriceLadderLedgerCodePrefixRule)(nil)

func (p *PriceLadderLedgerCodePrefixRule) Check(item *PriceLadderLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PriceLadderLedgerValidator runs every rule of a price ladder ledger.
type PriceLadderLedgerValidator struct {
	Rules []PriceLadderLedgerRule
}

func (p *PriceLadderLedgerValidator) Validate(item *PriceLadderLedger) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderLedgerValidator) RequireValid(item *PriceLadderLedger) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderLedgerValidator) ValidateAll(items []*PriceLadderLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderLedgerValidator() *PriceLadderLedgerValidator {
	return &PriceLadderLedgerValidator{
		Rules: []PriceLadderLedgerRule{
			&PriceLadderLedgerVisibleGuardRule{Limit: 5.0},
			&PriceLadderLedgerLabelLengthRule{MaxLength: 1000},
			&PriceLadderLedgerUnitPriceRangeRule{Min: 9.3, Max: 701.0},
			&PriceLadderLedgerCodePrefixRule{Prefix: "Q"},
		},
	}
}

// PriceLadderLedgerStore keeps price ladder ledgers by code.
type PriceLadderLedgerStore interface {
	Find(code string) (*PriceLadderLedger, bool)
	Save(item *PriceLadderLedger)
	Remove(code string) bool
	List() []*PriceLadderLedger
}

// MemoryPriceLadderLedgerStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderLedgerStore struct {
	Items map[string]*PriceLadderLedger
	Order []string
}

var _ PriceLadderLedgerStore = (*MemoryPriceLadderLedgerStore)(nil)

func (m *MemoryPriceLadderLedgerStore) Find(code string) (*PriceLadderLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderLedgerStore) Save(item *PriceLadderLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderLedgerStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderLedgerStore) List() []*PriceLadderLedger {
	out := []*PriceLadderLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderLedgerStore() PriceLadderLedgerStore {
	return &MemoryPriceLadderLedgerStore{Items: map[string]*PriceLadderLedger{}, Order: []string{}}
}

// CachedPriceLadderLedgerStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderLedgerStore struct {
	Inner  PriceLadderLedgerStore
	Cache  *cache.TTLCache[*PriceLadderLedger]
	Hits   int
	Misses int
}

var _ PriceLadderLedgerStore = (*CachedPriceLadderLedgerStore)(nil)

func (c *CachedPriceLadderLedgerStore) Find(code string) (*PriceLadderLedger, bool) {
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

func (c *CachedPriceLadderLedgerStore) Save(item *PriceLadderLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderLedgerStore) List() []*PriceLadderLedger {
	return c.Inner.List()
}

func NewCachedPriceLadderLedgerStore(inner PriceLadderLedgerStore, ttl int, clockValue clock.Clock) PriceLadderLedgerStore {
	return &CachedPriceLadderLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderLedgerQuery selects price ladder ledgers. Empty fields match all.
type PriceLadderLedgerQuery struct {
	Segment      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (p *PriceLadderLedgerQuery) Matches(item *PriceLadderLedger) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.UnitPrice < p.MinUnitPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderLedgerQuery) Apply(items []*PriceLadderLedger) []*PriceLadderLedger {
	matched := collections.Filter(items, func(candidate *PriceLadderLedger) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderLedgers(store PriceLadderLedgerStore, query *PriceLadderLedgerQuery) []*PriceLadderLedger {
	return query.Apply(store.List())
}

// PriceLadderLedgerStep is one step of the price ladder ledger calculation.
type PriceLadderLedgerStep interface {
	Describe() string
	Adjust(item *PriceLadderLedger, value float64) float64
}

type TieredPriceLadderLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderLedgerStep = (*TieredPriceLadderLedgerAdjuster)(nil)

func (tplla *TieredPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplla.Bounds))
}

func (tplla *TieredPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	for index := range len(tplla.Bounds) {
		if value <= tplla.Bounds[index] && index < len(tplla.Rates) {
			return value * tplla.Rates[index]
		}
	}
	return value
}

type RoundingPriceLadderLedgerAdjuster struct {
	Step float64
}

var _ PriceLadderLedgerStep = (*RoundingPriceLadderLedgerAdjuster)(nil)

func (r *RoundingPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPriceLadderLedgerAdjuster struct {
	Cap float64
}

var _ PriceLadderLedgerStep = (*CapPriceLadderLedgerAdjuster)(nil)

func (c *CapPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPriceLadderLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderLedgerStep = (*FlaggedPriceLadderLedgerAdjuster)(nil)

func (f *FlaggedPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceLadderLedgerAdjuster struct {
	Minimum float64
}

var _ PriceLadderLedgerStep = (*MinimumPriceLadderLedgerAdjuster)(nil)

func (m *MinimumPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPriceLadderLedgerAdjuster struct {
	Percent float64
}

var _ PriceLadderLedgerStep = (*PercentPriceLadderLedgerAdjuster)(nil)

func (p *PercentPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderLedgerAdjuster) Adjust(item *PriceLadderLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PriceLadderLedgerEngine runs the price ladder ledger steps in order and keeps a trace of each.
type PriceLadderLedgerEngine struct {
	Steps   []PriceLadderLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderLedgerEngine) Run(item *PriceLadderLedger) float64 {
	current := item.AdjustedValue()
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

func (p *PriceLadderLedgerEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderLedgerEngine) EvaluateAll(items []*PriceLadderLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderLedgerEngine(flagsValue *flags.Registry) *PriceLadderLedgerEngine {
	return &PriceLadderLedgerEngine{
		Steps: []PriceLadderLedgerStep{
			&TieredPriceLadderLedgerAdjuster{Bounds: []float64{6416.0, 9973.0}, Rates: []float64{1.1, 1.08}},
			&RoundingPriceLadderLedgerAdjuster{Step: 0.1},
			&CapPriceLadderLedgerAdjuster{Cap: 44210.0},
			&FlaggedPriceLadderLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-ledger-default",
				Percent: -5.5,
			},
			&MinimumPriceLadderLedgerAdjuster{Minimum: 22.1},
			&PercentPriceLadderLedgerAdjuster{Percent: 18.9},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 53669.5,
	}
}

// PriceLadderLedgerView how screens and exports show a price ladder ledger.
type PriceLadderLedgerView struct {
	CodeText    string
	LabelText   string
	UnitPrice   string
	Segment     string
	Checksum    string
	Currency    string
	Visible     string
	SummaryText string
	Region      string
	Discount    string
	StatusLabel string
}

func ToPriceLadderLedgerView(item *PriceLadderLedger) *PriceLadderLedgerView {
	return &PriceLadderLedgerView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Segment:     item.Segment,
		Checksum:    item.Checksum,
		Currency:    item.Currency,
		Visible:     fmt.Sprintf("%v", item.Visible),
		SummaryText: item.Summary,
		Region:      text.Truncate(item.Region, 40),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderLedgerViews(items []*PriceLadderLedger) []*PriceLadderLedgerView {
	views := []*PriceLadderLedgerView{}
	for _, item := range items {
		views = append(views, ToPriceLadderLedgerView(item))
	}
	return views
}

func SumPriceLadderLedgerView(view *PriceLadderLedgerView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedUnitPrice + parsedDiscount, nil
}

// PriceLadderLedgerReport totals of price ladder ledgers by segment.
type PriceLadderLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderLedgerReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderLedgerReport(title string, items []*PriceLadderLedger, clockValue clock.Clock) *PriceLadderLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &PriceLadderLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceLadderLedgerService moves price ladder ledgers through their life cycle and keeps a journal of what it
// did.
type PriceLadderLedgerService struct {
	Store     PriceLadderLedgerStore
	Validator *PriceLadderLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderLedgerEngine
}

func (p *PriceLadderLedgerService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderLedgerService) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder ledger %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PriceLadderLedgerService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder ledger %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PriceLadderLedgerService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder ledger %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderLedgerService) ReviewStale(cutoff int) int {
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

func NewPriceLadderLedgerService(store PriceLadderLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceLadderLedgerService {
	return &PriceLadderLedgerService{
		Store:     store,
		Validator: DefaultPriceLadderLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderLedgerEngine(flagsValue),
	}
}

// PriceLadderLedgerBudgetFit counts how many amounts fit in a budget of 59344.0, in order.
func PriceLadderLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59344.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePriceLadderLedgerCode puts a price ladder ledger code in its canonical PLL- form.
func NormalizePriceLadderLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLL-") {
		return clean
	}
	return fmt.Sprintf("PLL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PriceLadderLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func PriceLadderLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
