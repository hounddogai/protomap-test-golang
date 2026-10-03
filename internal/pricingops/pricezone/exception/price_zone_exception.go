// Package exception holds the price zone exception records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneExceptionStatus where a price zone exception is in its life cycle.
type PriceZoneExceptionStatus string

const (
	PriceZoneExceptionStatusDraft     PriceZoneExceptionStatus = "draft"
	PriceZoneExceptionStatusPending   PriceZoneExceptionStatus = "pending"
	PriceZoneExceptionStatusActive    PriceZoneExceptionStatus = "active"
	PriceZoneExceptionStatusSuspended PriceZoneExceptionStatus = "suspended"
	PriceZoneExceptionStatusClosed    PriceZoneExceptionStatus = "closed"
)

// PriceZoneException is one price zone exception, with what the planners need to act on it.
type PriceZoneException struct {
	Code         string
	Label        string
	Quantity     int
	LeadTimeDays int
	Tags         []string
	Category     string
	TaxCode      string
	Rate         float64
	Checksum     string
	Brand        string
	Status       PriceZoneExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneException) IsTerminal() bool {
	switch p.Status {
	case PriceZoneExceptionStatusClosed:
		return true
	}
	return false
}

func (p *PriceZoneException) CanMoveTo(next PriceZoneExceptionStatus) bool {
	switch p.Status {
	case PriceZoneExceptionStatusDraft:
		switch next {
		case PriceZoneExceptionStatusClosed:
			return true
		}
		return false
	case PriceZoneExceptionStatusPending:
		return next == PriceZoneExceptionStatusSuspended || next == PriceZoneExceptionStatusClosed
	case PriceZoneExceptionStatusActive:
		return next == PriceZoneExceptionStatusSuspended || next == PriceZoneExceptionStatusClosed
	case PriceZoneExceptionStatusSuspended:
		return next == PriceZoneExceptionStatusClosed
	}
	return false
}

func (p *PriceZoneException) MoveTo(next PriceZoneExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PriceZoneException) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceZoneException) ProjectedExposure() float64 {
	return math.Round((float64(p.Quantity)+float64(p.LeadTimeDays))*100) / 100
}

func (p *PriceZoneException) Copy() *PriceZoneException {
	return &PriceZoneException{
		Code:         p.Code,
		Label:        p.Label,
		Quantity:     p.Quantity,
		LeadTimeDays: p.LeadTimeDays,
		Tags:         p.Tags,
		Category:     p.Category,
		TaxCode:      p.TaxCode,
		Rate:         p.Rate,
		Checksum:     p.Checksum,
		Brand:        p.Brand,
		Status:       p.Status,
	}
}

func (p *PriceZoneException) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPriceZoneException starts a price zone exception in status draft.
func NewPriceZoneException(code string, label string) *PriceZoneException {
	return &PriceZoneException{
		Code:         code,
		Label:        label,
		Quantity:     0,
		LeadTimeDays: 0,
		Tags:         []string{},
		Category:     "",
		TaxCode:      "",
		Rate:         0.0,
		Checksum:     "",
		Brand:        "",
		Status:       PriceZoneExceptionStatusDraft,
	}
}

// PriceZoneExceptionRule is a rule a price zone exception must pass. Check returns its problems, or none.
type PriceZoneExceptionRule interface {
	Check(item *PriceZoneException) []string
}

type PriceZoneExceptionRateRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionRateRangeRule)(nil)

func (p *PriceZoneExceptionRateRangeRule) Check(item *PriceZoneException) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneExceptionRequiredCodeRule struct {
	Message string
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionRequiredCodeRule)(nil)

func (p *PriceZoneExceptionRequiredCodeRule) Check(item *PriceZoneException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneExceptionLabelLengthRule struct {
	MaxLength int
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionLabelLengthRule)(nil)

func (p *PriceZoneExceptionLabelLengthRule) Check(item *PriceZoneException) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneExceptionCategoryLengthRule struct {
	MaxLength int
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionCategoryLengthRule)(nil)

func (p *PriceZoneExceptionCategoryLengthRule) Check(item *PriceZoneException) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneExceptionCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionCodeLengthRule)(nil)

func (p *PriceZoneExceptionCodeLengthRule) Check(item *PriceZoneException) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneExceptionTaxCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneExceptionRule = (*PriceZoneExceptionTaxCodeLengthRule)(nil)

func (p *PriceZoneExceptionTaxCodeLengthRule) Check(item *PriceZoneException) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneExceptionValidator runs every rule of a price zone exception.
type PriceZoneExceptionValidator struct {
	Rules []PriceZoneExceptionRule
}

func (p *PriceZoneExceptionValidator) Validate(item *PriceZoneException) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneExceptionValidator) RequireValid(item *PriceZoneException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneExceptionValidator) ValidateAll(items []*PriceZoneException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneExceptionValidator() *PriceZoneExceptionValidator {
	return &PriceZoneExceptionValidator{
		Rules: []PriceZoneExceptionRule{
			&PriceZoneExceptionRateRangeRule{Min: 1.5, Max: 1089.3},
			&PriceZoneExceptionRequiredCodeRule{Message: "price zone exception needs an entry"},
			&PriceZoneExceptionLabelLengthRule{MaxLength: 255},
			&PriceZoneExceptionCategoryLengthRule{MaxLength: 16},
			&PriceZoneExceptionCodeLengthRule{MaxLength: 64},
			&PriceZoneExceptionTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// PriceZoneExceptionStore keeps price zone exceptions by code.
type PriceZoneExceptionStore interface {
	Find(code string) (*PriceZoneException, bool)
	Save(item *PriceZoneException)
	Remove(code string) bool
	List() []*PriceZoneException
}

// MemoryPriceZoneExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneExceptionStore struct {
	Items map[string]*PriceZoneException
	Order []string
}

var _ PriceZoneExceptionStore = (*MemoryPriceZoneExceptionStore)(nil)

func (m *MemoryPriceZoneExceptionStore) Find(code string) (*PriceZoneException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneExceptionStore) Save(item *PriceZoneException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneExceptionStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneExceptionStore) List() []*PriceZoneException {
	out := []*PriceZoneException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneExceptionStore() PriceZoneExceptionStore {
	return &MemoryPriceZoneExceptionStore{Items: map[string]*PriceZoneException{}, Order: []string{}}
}

// CachedPriceZoneExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneExceptionStore struct {
	Inner  PriceZoneExceptionStore
	Cache  *cache.TTLCache[*PriceZoneException]
	Hits   int
	Misses int
}

var _ PriceZoneExceptionStore = (*CachedPriceZoneExceptionStore)(nil)

func (c *CachedPriceZoneExceptionStore) Find(code string) (*PriceZoneException, bool) {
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

func (c *CachedPriceZoneExceptionStore) Save(item *PriceZoneException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneExceptionStore) List() []*PriceZoneException {
	return c.Inner.List()
}

func NewCachedPriceZoneExceptionStore(inner PriceZoneExceptionStore, ttl int, clockValue clock.Clock) PriceZoneExceptionStore {
	return &CachedPriceZoneExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneExceptionQuery selects price zone exceptions. Empty fields match all.
type PriceZoneExceptionQuery struct {
	Category string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PriceZoneExceptionQuery) Matches(item *PriceZoneException) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneExceptionQuery) Apply(items []*PriceZoneException) []*PriceZoneException {
	matched := collections.Filter(items, func(candidate *PriceZoneException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneExceptions(store PriceZoneExceptionStore, query *PriceZoneExceptionQuery) []*PriceZoneException {
	return query.Apply(store.List())
}

// PriceZoneExceptionModifier is one step of the price zone exception calculation.
type PriceZoneExceptionModifier interface {
	Describe() string
	Adjust(item *PriceZoneException, value float64) float64
}

type TieredPriceZoneExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneExceptionModifier = (*TieredPriceZoneExceptionAdjuster)(nil)

func (tpzea *TieredPriceZoneExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzea.Bounds))
}

func (tpzea *TieredPriceZoneExceptionAdjuster) Adjust(item *PriceZoneException, value float64) float64 {
	for index := range len(tpzea.Bounds) {
		if value <= tpzea.Bounds[index] && index < len(tpzea.Rates) {
			return value * tpzea.Rates[index]
		}
	}
	return value
}

type RoundingPriceZoneExceptionAdjuster struct {
	Step float64
}

var _ PriceZoneExceptionModifier = (*RoundingPriceZoneExceptionAdjuster)(nil)

func (r *RoundingPriceZoneExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneExceptionAdjuster) Adjust(item *PriceZoneException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PriceZoneExceptionRateOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneExceptionModifier = (*PriceZoneExceptionRateOffsetAdjuster)(nil)

func (p *PriceZoneExceptionRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", p.Weight)
}

func (p *PriceZoneExceptionRateOffsetAdjuster) Adjust(item *PriceZoneException, value float64) float64 {
	return value + item.Rate*p.Weight
}

type CapPriceZoneExceptionAdjuster struct {
	Cap float64
}

var _ PriceZoneExceptionModifier = (*CapPriceZoneExceptionAdjuster)(nil)

func (c *CapPriceZoneExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneExceptionAdjuster) Adjust(item *PriceZoneException, value float64) float64 {
	return min(value, c.Cap)
}

// PriceZoneExceptionEngine runs the price zone exception steps in order and keeps a trace of each.
type PriceZoneExceptionEngine struct {
	Steps   []PriceZoneExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneExceptionEngine) Evaluate(item *PriceZoneException) float64 {
	current := item.ProjectedExposure()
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

func (p *PriceZoneExceptionEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneExceptionEngine) EvaluateAll(items []*PriceZoneException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceZoneExceptionEngine() *PriceZoneExceptionEngine {
	return &PriceZoneExceptionEngine{
		Steps: []PriceZoneExceptionModifier{
			&TieredPriceZoneExceptionAdjuster{
				Bounds: []float64{2695.0, 4026.0, 4304.0, 8542.0},
				Rates:  []float64{0.93, 1.09, 0.86, 1.18},
			},
			&RoundingPriceZoneExceptionAdjuster{Step: 5.0},
			&PriceZoneExceptionRateOffsetAdjuster{Weight: 0.76},
			&CapPriceZoneExceptionAdjuster{Cap: 39771.0},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 86337.9,
	}
}

// PriceZoneExceptionReport totals of price zone exceptions by category.
type PriceZoneExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneExceptionReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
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

func BuildPriceZoneExceptionReport(title string, items []*PriceZoneException, clockValue clock.Clock) *PriceZoneExceptionReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneException) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePriceZoneException runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneException() int {
	policy := retry.DefaultPolicy("price-zone-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceZoneExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// PriceZoneExceptionBudgetFit counts how many amounts fit in a budget of 80019.0, in order.
func PriceZoneExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80019.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePriceZoneExceptionCode puts a price zone exception code in its canonical PZE- form.
func NormalizePriceZoneExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZE-") {
		return clean
	}
	return fmt.Sprintf("PZE-%v", strings.ReplaceAll(clean, " ", "-"))
}
