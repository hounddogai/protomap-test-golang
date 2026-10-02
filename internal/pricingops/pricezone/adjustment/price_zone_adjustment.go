// Package adjustment holds the price zone adjustment records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneAdjustmentStatus where a price zone adjustment is in its life cycle.
type PriceZoneAdjustmentStatus string

const (
	PriceZoneAdjustmentStatusProposed  PriceZoneAdjustmentStatus = "proposed"
	PriceZoneAdjustmentStatusApproved  PriceZoneAdjustmentStatus = "approved"
	PriceZoneAdjustmentStatusRejected  PriceZoneAdjustmentStatus = "rejected"
	PriceZoneAdjustmentStatusWithdrawn PriceZoneAdjustmentStatus = "withdrawn"
)

// PriceZoneAdjustment is a price zone adjustment as the price zone team keeps it.
type PriceZoneAdjustment struct {
	Code       string
	Label      string
	Amount     float64
	Discount   float64
	WindowDays int
	VendorID   string
	Status     PriceZoneAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneAdjustment) IsTerminal() bool {
	switch p.Status {
	case PriceZoneAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneAdjustment) CanMoveTo(next PriceZoneAdjustmentStatus) bool {
	switch p.Status {
	case PriceZoneAdjustmentStatusProposed:
		return next == PriceZoneAdjustmentStatusApproved
	case PriceZoneAdjustmentStatusApproved:
		switch next {
		case PriceZoneAdjustmentStatusWithdrawn:
			return true
		}
		return false
	case PriceZoneAdjustmentStatusRejected:
		return next == PriceZoneAdjustmentStatusWithdrawn
	}
	return false
}

func (p *PriceZoneAdjustment) MoveTo(next PriceZoneAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceZoneAdjustment) AdjustedLoad() float64 {
	return math.Round(p.Discount*float64(p.WindowDays)*100) / 100
}

func (p *PriceZoneAdjustment) Copy() *PriceZoneAdjustment {
	return &PriceZoneAdjustment{
		Code:       p.Code,
		Label:      p.Label,
		Amount:     p.Amount,
		Discount:   p.Discount,
		WindowDays: p.WindowDays,
		VendorID:   p.VendorID,
		Status:     p.Status,
	}
}

func (p *PriceZoneAdjustment) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceZoneAdjustment starts a price zone adjustment in status proposed.
func NewPriceZoneAdjustment(code string, label string) *PriceZoneAdjustment {
	return &PriceZoneAdjustment{
		Code:       code,
		Label:      label,
		Amount:     0.0,
		Discount:   0.0,
		WindowDays: 0,
		VendorID:   "",
		Status:     PriceZoneAdjustmentStatusProposed,
	}
}

// PriceZoneAdjustmentRule is a rule a price zone adjustment must pass. Check returns its problems, or none.
type PriceZoneAdjustmentRule interface {
	Check(item *PriceZoneAdjustment) []string
}

type PriceZoneAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneAdjustmentRule = (*PriceZoneAdjustmentCodeLengthRule)(nil)

func (p *PriceZoneAdjustmentCodeLengthRule) Check(item *PriceZoneAdjustment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ PriceZoneAdjustmentRule = (*PriceZoneAdjustmentLabelLengthRule)(nil)

func (p *PriceZoneAdjustmentLabelLengthRule) Check(item *PriceZoneAdjustment) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAdjustmentRequiredLabelRule struct {
	Message string
}

var _ PriceZoneAdjustmentRule = (*PriceZoneAdjustmentRequiredLabelRule)(nil)

func (p *PriceZoneAdjustmentRequiredLabelRule) Check(item *PriceZoneAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneAdjustmentAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneAdjustmentRule = (*PriceZoneAdjustmentAmountRangeRule)(nil)

func (p *PriceZoneAdjustmentAmountRangeRule) Check(item *PriceZoneAdjustment) []string {
	value := item.Amount
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceZoneAdjustmentValidator runs every rule of a price zone adjustment.
type PriceZoneAdjustmentValidator struct {
	Rules []PriceZoneAdjustmentRule
}

func (p *PriceZoneAdjustmentValidator) Validate(item *PriceZoneAdjustment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneAdjustmentValidator) RequireValid(item *PriceZoneAdjustment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneAdjustmentValidator) ValidateAll(items []*PriceZoneAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneAdjustmentValidator() *PriceZoneAdjustmentValidator {
	return &PriceZoneAdjustmentValidator{
		Rules: []PriceZoneAdjustmentRule{
			&PriceZoneAdjustmentCodeLengthRule{MaxLength: 80},
			&PriceZoneAdjustmentLabelLengthRule{MaxLength: 86400},
			&PriceZoneAdjustmentRequiredLabelRule{Message: "price zone adjustment needs an entry"},
			&PriceZoneAdjustmentAmountRangeRule{Min: 0.2, Max: 4006.6},
		},
	}
}

// PriceZoneAdjustmentStore keeps price zone adjustments by code.
type PriceZoneAdjustmentStore interface {
	Find(code string) (*PriceZoneAdjustment, bool)
	Save(item *PriceZoneAdjustment)
	Remove(code string) bool
	List() []*PriceZoneAdjustment
}

// MemoryPriceZoneAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneAdjustmentStore struct {
	Items map[string]*PriceZoneAdjustment
	Order []string
}

var _ PriceZoneAdjustmentStore = (*MemoryPriceZoneAdjustmentStore)(nil)

func (m *MemoryPriceZoneAdjustmentStore) Find(code string) (*PriceZoneAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneAdjustmentStore) Save(item *PriceZoneAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneAdjustmentStore) List() []*PriceZoneAdjustment {
	out := []*PriceZoneAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneAdjustmentStore() PriceZoneAdjustmentStore {
	return &MemoryPriceZoneAdjustmentStore{Items: map[string]*PriceZoneAdjustment{}, Order: []string{}}
}

// CachedPriceZoneAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneAdjustmentStore struct {
	Inner  PriceZoneAdjustmentStore
	Cache  *cache.TTLCache[*PriceZoneAdjustment]
	Hits   int
	Misses int
}

var _ PriceZoneAdjustmentStore = (*CachedPriceZoneAdjustmentStore)(nil)

func (c *CachedPriceZoneAdjustmentStore) Find(code string) (*PriceZoneAdjustment, bool) {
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

func (c *CachedPriceZoneAdjustmentStore) Save(item *PriceZoneAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneAdjustmentStore) List() []*PriceZoneAdjustment {
	return c.Inner.List()
}

func NewCachedPriceZoneAdjustmentStore(inner PriceZoneAdjustmentStore, ttl int, clockValue clock.Clock) PriceZoneAdjustmentStore {
	return &CachedPriceZoneAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneAdjustmentQuery selects price zone adjustments. Empty fields match all.
type PriceZoneAdjustmentQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PriceZoneAdjustmentQuery) Matches(item *PriceZoneAdjustment) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneAdjustmentQuery) Apply(items []*PriceZoneAdjustment) []*PriceZoneAdjustment {
	matched := collections.Filter(items, func(candidate *PriceZoneAdjustment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneAdjustments(store PriceZoneAdjustmentStore, query *PriceZoneAdjustmentQuery) []*PriceZoneAdjustment {
	return query.Apply(store.List())
}

// PriceZoneAdjustmentFactor is one step of the price zone adjustment calculation.
type PriceZoneAdjustmentFactor interface {
	Describe() string
	Adjust(item *PriceZoneAdjustment, value float64) float64
}

type PercentPriceZoneAdjustmentAdjuster struct {
	Percent float64
}

var _ PriceZoneAdjustmentFactor = (*PercentPriceZoneAdjustmentAdjuster)(nil)

func (p *PercentPriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneAdjustmentAdjuster) Adjust(item *PriceZoneAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPriceZoneAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneAdjustmentFactor = (*TieredPriceZoneAdjustmentAdjuster)(nil)

func (tpzaa *TieredPriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzaa.Bounds))
}

func (tpzaa *TieredPriceZoneAdjustmentAdjuster) Adjust(item *PriceZoneAdjustment, value float64) float64 {
	for index := range len(tpzaa.Bounds) {
		if value <= tpzaa.Bounds[index] && index < len(tpzaa.Rates) {
			return value * tpzaa.Rates[index]
		}
	}
	return value
}

type RoundingPriceZoneAdjustmentAdjuster struct {
	Step float64
}

var _ PriceZoneAdjustmentFactor = (*RoundingPriceZoneAdjustmentAdjuster)(nil)

func (r *RoundingPriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneAdjustmentAdjuster) Adjust(item *PriceZoneAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPriceZoneAdjustmentAdjuster struct {
	Cap float64
}

var _ PriceZoneAdjustmentFactor = (*CapPriceZoneAdjustmentAdjuster)(nil)

func (c *CapPriceZoneAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneAdjustmentAdjuster) Adjust(item *PriceZoneAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type PriceZoneAdjustmentAmountOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneAdjustmentFactor = (*PriceZoneAdjustmentAmountOffsetAdjuster)(nil)

func (p *PriceZoneAdjustmentAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", p.Weight)
}

func (p *PriceZoneAdjustmentAmountOffsetAdjuster) Adjust(item *PriceZoneAdjustment, value float64) float64 {
	return value + item.Amount*p.Weight
}

// PriceZoneAdjustmentEngine runs the price zone adjustment steps in order and keeps a trace of each.
type PriceZoneAdjustmentEngine struct {
	Steps   []PriceZoneAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneAdjustmentEngine) Compute(item *PriceZoneAdjustment) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneAdjustmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneAdjustmentEngine) EvaluateAll(items []*PriceZoneAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneAdjustmentEngine() *PriceZoneAdjustmentEngine {
	return &PriceZoneAdjustmentEngine{
		Steps: []PriceZoneAdjustmentFactor{
			&PercentPriceZoneAdjustmentAdjuster{Percent: -24.3},
			&TieredPriceZoneAdjustmentAdjuster{Bounds: []float64{1894.0, 5871.0}, Rates: []float64{1.07, 1.18}},
			&RoundingPriceZoneAdjustmentAdjuster{Step: 5.0},
			&CapPriceZoneAdjustmentAdjuster{Cap: 48076.0},
			&PriceZoneAdjustmentAmountOffsetAdjuster{Weight: 0.42},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 32654.5,
	}
}

// PriceZoneAdjustmentReport totals of price zone adjustments by label.
type PriceZoneAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneAdjustmentReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPriceZoneAdjustmentReport(title string, items []*PriceZoneAdjustment, clockValue clock.Clock) *PriceZoneAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &PriceZoneAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceZoneAdjustmentDesk moves price zone adjustments through their life cycle and keeps a journal of what
// it did.
type PriceZoneAdjustmentDesk struct {
	Store     PriceZoneAdjustmentStore
	Validator *PriceZoneAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneAdjustmentEngine
}

func (p *PriceZoneAdjustmentDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneAdjustmentDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone adjustment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneAdjustmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PriceZoneAdjustmentDesk) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone adjustment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneAdjustmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PriceZoneAdjustmentDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone adjustment %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneAdjustmentDesk) ReviewStale(cutoff int) int {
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

func NewPriceZoneAdjustmentDesk(store PriceZoneAdjustmentStore, clockValue clock.Clock) *PriceZoneAdjustmentDesk {
	return &PriceZoneAdjustmentDesk{
		Store:     store,
		Validator: DefaultPriceZoneAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneAdjustmentEngine(),
	}
}

func PriceZoneAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyPriceZoneAdjustment names the band a price zone adjustment score falls in.
func ClassifyPriceZoneAdjustment(score float64) string {
	if score < 23.7 {
		return "low"
	}
	if score < 29.4 {
		return "medium"
	}
	if score < 50.3 {
		return "critical"
	}
	if score < 96.3 {
		return "ok"
	}
	return "elevated"
}

func PriceZoneAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// NormalizePriceZoneAdjustmentCode puts a price zone adjustment code in its canonical PZA- form.
func NormalizePriceZoneAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZA-") {
		return clean
	}
	return fmt.Sprintf("PZA-%v", strings.ReplaceAll(clean, " ", "-"))
}
