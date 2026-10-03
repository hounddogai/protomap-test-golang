package qualityrollup

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryListingQualityBatchStatus where a primary listing quality batch is in its life cycle.
type PrimaryListingQualityBatchStatus string

const (
	PrimaryListingQualityBatchStatusProposed  PrimaryListingQualityBatchStatus = "proposed"
	PrimaryListingQualityBatchStatusApproved  PrimaryListingQualityBatchStatus = "approved"
	PrimaryListingQualityBatchStatusRejected  PrimaryListingQualityBatchStatus = "rejected"
	PrimaryListingQualityBatchStatusWithdrawn PrimaryListingQualityBatchStatus = "withdrawn"
)

// PrimaryListingQualityBatch is a primary listing quality batch as the listing quality team keeps it.
type PrimaryListingQualityBatch struct {
	Code            string
	Name            string
	Unit            string
	Discount        float64
	DurationMinutes int
	Approved        bool
	DiscountRate    float64
	Timezone        string
	ExternalRef     string
	StartsAt        int
	Margin          float64
	Status          PrimaryListingQualityBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryListingQualityBatch) IsTerminal() bool {
	switch p.Status {
	case PrimaryListingQualityBatchStatusWithdrawn:
		return true
	}
	return false
}

func (p *PrimaryListingQualityBatch) CanMoveTo(next PrimaryListingQualityBatchStatus) bool {
	switch p.Status {
	case PrimaryListingQualityBatchStatusProposed:
		return next == PrimaryListingQualityBatchStatusApproved || next == PrimaryListingQualityBatchStatusWithdrawn
	case PrimaryListingQualityBatchStatusApproved:
		switch next {
		case PrimaryListingQualityBatchStatusRejected, PrimaryListingQualityBatchStatusWithdrawn:
			return true
		}
		return false
	case PrimaryListingQualityBatchStatusRejected:
		return next == PrimaryListingQualityBatchStatusWithdrawn
	}
	return false
}

func (p *PrimaryListingQualityBatch) MoveTo(next PrimaryListingQualityBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary listing quality batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryListingQualityBatch) Label() string {
	return fmt.Sprintf("%v %v", "primary listing quality batch", p.Code)
}

func (p *PrimaryListingQualityBatch) NetLoad() float64 {
	return math.Round(float64(p.StartsAt)*p.DiscountRate*100) / 100
}

func (p *PrimaryListingQualityBatch) Copy() *PrimaryListingQualityBatch {
	return &PrimaryListingQualityBatch{
		Code:            p.Code,
		Name:            p.Name,
		Unit:            p.Unit,
		Discount:        p.Discount,
		DurationMinutes: p.DurationMinutes,
		Approved:        p.Approved,
		DiscountRate:    p.DiscountRate,
		Timezone:        p.Timezone,
		ExternalRef:     p.ExternalRef,
		StartsAt:        p.StartsAt,
		Margin:          p.Margin,
		Status:          p.Status,
	}
}

func (p *PrimaryListingQualityBatch) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPrimaryListingQualityBatch starts a primary listing quality batch in status proposed.
func NewPrimaryListingQualityBatch(code string, name string) *PrimaryListingQualityBatch {
	return &PrimaryListingQualityBatch{
		Code:            code,
		Name:            name,
		Unit:            "",
		Discount:        0.0,
		DurationMinutes: 0,
		Approved:        false,
		DiscountRate:    0.0,
		Timezone:        "",
		ExternalRef:     "",
		StartsAt:        0,
		Margin:          0.0,
		Status:          PrimaryListingQualityBatchStatusProposed,
	}
}

// PrimaryListingQualityBatchRule is a rule a primary listing quality batch must pass. Check returns its
// problems, or none.
type PrimaryListingQualityBatchRule interface {
	Check(item *PrimaryListingQualityBatch) []string
}

type PrimaryListingQualityBatchNameLengthRule struct {
	MaxLength int
}

var _ PrimaryListingQualityBatchRule = (*PrimaryListingQualityBatchNameLengthRule)(nil)

func (p *PrimaryListingQualityBatchNameLengthRule) Check(item *PrimaryListingQualityBatch) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryListingQualityBatchApprovedGuardRule struct {
	Limit float64
}

var _ PrimaryListingQualityBatchRule = (*PrimaryListingQualityBatchApprovedGuardRule)(nil)

func (p *PrimaryListingQualityBatchApprovedGuardRule) Check(item *PrimaryListingQualityBatch) []string {
	if item.Approved && item.Discount > p.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while approved", item.Discount, p.Limit)}
	}
	return []string{}
}

type PrimaryListingQualityBatchTimezoneLengthRule struct {
	MaxLength int
}

var _ PrimaryListingQualityBatchRule = (*PrimaryListingQualityBatchTimezoneLengthRule)(nil)

func (p *PrimaryListingQualityBatchTimezoneLengthRule) Check(item *PrimaryListingQualityBatch) []string {
	size := len(item.Timezone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryListingQualityBatchRequiredTimezoneRule struct {
	Message string
}

var _ PrimaryListingQualityBatchRule = (*PrimaryListingQualityBatchRequiredTimezoneRule)(nil)

func (p *PrimaryListingQualityBatchRequiredTimezoneRule) Check(item *PrimaryListingQualityBatch) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryListingQualityBatchValidator runs every rule of a primary listing quality batch.
type PrimaryListingQualityBatchValidator struct {
	Rules []PrimaryListingQualityBatchRule
}

func (p *PrimaryListingQualityBatchValidator) Validate(item *PrimaryListingQualityBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryListingQualityBatchValidator) RequireValid(item *PrimaryListingQualityBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryListingQualityBatchValidator) ValidateAll(items []*PrimaryListingQualityBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryListingQualityBatchValidator() *PrimaryListingQualityBatchValidator {
	return &PrimaryListingQualityBatchValidator{
		Rules: []PrimaryListingQualityBatchRule{
			&PrimaryListingQualityBatchNameLengthRule{MaxLength: 255},
			&PrimaryListingQualityBatchApprovedGuardRule{Limit: 7.5},
			&PrimaryListingQualityBatchTimezoneLengthRule{MaxLength: 32},
			&PrimaryListingQualityBatchRequiredTimezoneRule{
				Message: "primary listing quality batch needs this field",
			},
		},
	}
}

// PrimaryListingQualityBatchStore keeps primary listing quality batches by code.
type PrimaryListingQualityBatchStore interface {
	Find(code string) (*PrimaryListingQualityBatch, bool)
	Save(item *PrimaryListingQualityBatch)
	Remove(code string) bool
	List() []*PrimaryListingQualityBatch
}

// MemoryPrimaryListingQualityBatchStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryListingQualityBatchStore struct {
	Items map[string]*PrimaryListingQualityBatch
	Order []string
}

var _ PrimaryListingQualityBatchStore = (*MemoryPrimaryListingQualityBatchStore)(nil)

func (m *MemoryPrimaryListingQualityBatchStore) Find(code string) (*PrimaryListingQualityBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryListingQualityBatchStore) Save(item *PrimaryListingQualityBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryListingQualityBatchStore) Remove(code string) bool {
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

func (m *MemoryPrimaryListingQualityBatchStore) List() []*PrimaryListingQualityBatch {
	out := []*PrimaryListingQualityBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryListingQualityBatchStore() PrimaryListingQualityBatchStore {
	return &MemoryPrimaryListingQualityBatchStore{
		Items: map[string]*PrimaryListingQualityBatch{},
		Order: []string{},
	}
}

// CachedPrimaryListingQualityBatchStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryListingQualityBatchStore struct {
	Inner  PrimaryListingQualityBatchStore
	Cache  *cache.TTLCache[*PrimaryListingQualityBatch]
	Hits   int
	Misses int
}

var _ PrimaryListingQualityBatchStore = (*CachedPrimaryListingQualityBatchStore)(nil)

func (c *CachedPrimaryListingQualityBatchStore) Find(code string) (*PrimaryListingQualityBatch, bool) {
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

func (c *CachedPrimaryListingQualityBatchStore) Save(item *PrimaryListingQualityBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryListingQualityBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryListingQualityBatchStore) List() []*PrimaryListingQualityBatch {
	return c.Inner.List()
}

func NewCachedPrimaryListingQualityBatchStore(inner PrimaryListingQualityBatchStore, ttl int, clockValue clock.Clock) PrimaryListingQualityBatchStore {
	return &CachedPrimaryListingQualityBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryListingQualityBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryListingQualityBatchQuery selects primary listing quality batches. Empty fields match all.
type PrimaryListingQualityBatchQuery struct {
	Unit        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PrimaryListingQualityBatchQuery) Matches(item *PrimaryListingQualityBatch) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryListingQualityBatchQuery) Apply(items []*PrimaryListingQualityBatch) []*PrimaryListingQualityBatch {
	matched := collections.Filter(items, func(candidate *PrimaryListingQualityBatch) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryListingQualityBatches(store PrimaryListingQualityBatchStore, query *PrimaryListingQualityBatchQuery) []*PrimaryListingQualityBatch {
	return query.Apply(store.List())
}

// PrimaryListingQualityBatchAdjuster is one step of the primary listing quality batch calculation.
type PrimaryListingQualityBatchAdjuster interface {
	Describe() string
	Adjust(item *PrimaryListingQualityBatch, value float64) float64
}

type RoundingPrimaryListingQualityBatchAdjuster struct {
	Step float64
}

var _ PrimaryListingQualityBatchAdjuster = (*RoundingPrimaryListingQualityBatchAdjuster)(nil)

func (r *RoundingPrimaryListingQualityBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryListingQualityBatchAdjuster) Adjust(item *PrimaryListingQualityBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PrimaryListingQualityBatchDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryListingQualityBatchAdjuster = (*PrimaryListingQualityBatchDiscountRateOffsetAdjuster)(nil)

func (p *PrimaryListingQualityBatchDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", p.Weight)
}

func (p *PrimaryListingQualityBatchDiscountRateOffsetAdjuster) Adjust(item *PrimaryListingQualityBatch, value float64) float64 {
	return value + item.DiscountRate*p.Weight
}

type PercentPrimaryListingQualityBatchAdjuster struct {
	Percent float64
}

var _ PrimaryListingQualityBatchAdjuster = (*PercentPrimaryListingQualityBatchAdjuster)(nil)

func (p *PercentPrimaryListingQualityBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryListingQualityBatchAdjuster) Adjust(item *PrimaryListingQualityBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPrimaryListingQualityBatchAdjuster struct {
	Minimum float64
}

var _ PrimaryListingQualityBatchAdjuster = (*MinimumPrimaryListingQualityBatchAdjuster)(nil)

func (m *MinimumPrimaryListingQualityBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryListingQualityBatchAdjuster) Adjust(item *PrimaryListingQualityBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PrimaryListingQualityBatchEngine runs the primary listing quality batch steps in order and keeps a trace of
// each.
type PrimaryListingQualityBatchEngine struct {
	Steps   []PrimaryListingQualityBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryListingQualityBatchEngine) Compute(item *PrimaryListingQualityBatch) float64 {
	current := item.NetLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryListingQualityBatchEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryListingQualityBatchEngine) EvaluateAll(items []*PrimaryListingQualityBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryListingQualityBatchEngine() *PrimaryListingQualityBatchEngine {
	return &PrimaryListingQualityBatchEngine{
		Steps: []PrimaryListingQualityBatchAdjuster{
			&RoundingPrimaryListingQualityBatchAdjuster{Step: 0.05},
			&PrimaryListingQualityBatchDiscountRateOffsetAdjuster{Weight: 0.52},
			&PercentPrimaryListingQualityBatchAdjuster{Percent: 20.0},
			&MinimumPrimaryListingQualityBatchAdjuster{Minimum: 24.8},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 37218.9,
	}
}

// PrimaryListingQualityBatchReport totals of primary listing quality batches by unit.
type PrimaryListingQualityBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryListingQualityBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryListingQualityBatchReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPrimaryListingQualityBatchReport(title string, items []*PrimaryListingQualityBatch, clockValue clock.Clock) *PrimaryListingQualityBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &PrimaryListingQualityBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryListingQualityBatchBudgetFit counts how many amounts fit in a budget of 18278.0, in order.
func PrimaryListingQualityBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18278.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryListingQualityBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizePrimaryListingQualityBatchCode puts a primary listing quality batch code in its canonical PLQB-
// form.
func NormalizePrimaryListingQualityBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLQB-") {
		return clean
	}
	return fmt.Sprintf("PLQB-%v", strings.ReplaceAll(clean, " ", "-"))
}
