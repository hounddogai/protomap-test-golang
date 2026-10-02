// Package exception holds the commission exception records of marketplace's commission work, and the rules,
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionExceptionStatus where a commission exception is in its life cycle.
type CommissionExceptionStatus string

const (
	CommissionExceptionStatusIdle     CommissionExceptionStatus = "idle"
	CommissionExceptionStatusWarming  CommissionExceptionStatus = "warming"
	CommissionExceptionStatusReady    CommissionExceptionStatus = "ready"
	CommissionExceptionStatusDraining CommissionExceptionStatus = "draining"
	CommissionExceptionStatusStopped  CommissionExceptionStatus = "stopped"
)

// CommissionException is a commission exception as the commission team keeps it.
type CommissionException struct {
	Code         string
	Label        string
	Archived     bool
	Unit         string
	StoreID      string
	Weight       float64
	ContactEmail string
	Amount       float64
	Attributes   map[string]string
	Priority     int
	Status       CommissionExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionException) IsTerminal() bool {
	switch c.Status {
	case CommissionExceptionStatusStopped:
		return true
	}
	return false
}

func (c *CommissionException) CanMoveTo(next CommissionExceptionStatus) bool {
	switch c.Status {
	case CommissionExceptionStatusIdle:
		switch next {
		case CommissionExceptionStatusReady:
			return true
		}
		return false
	case CommissionExceptionStatusWarming:
		return next == CommissionExceptionStatusReady || next == CommissionExceptionStatusStopped
	case CommissionExceptionStatusReady:
		switch next {
		case CommissionExceptionStatusDraining:
			return true
		}
		return false
	case CommissionExceptionStatusDraining:
		switch next {
		case CommissionExceptionStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionException) MoveTo(next CommissionExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionException) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CommissionException) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CommissionException) WeightedValue() float64 {
	return math.Round((c.Weight-c.Amount)*100) / 100
}

func (c *CommissionException) Copy() *CommissionException {
	return &CommissionException{
		Code:         c.Code,
		Label:        c.Label,
		Archived:     c.Archived,
		Unit:         c.Unit,
		StoreID:      c.StoreID,
		Weight:       c.Weight,
		ContactEmail: c.ContactEmail,
		Amount:       c.Amount,
		Attributes:   c.Attributes,
		Priority:     c.Priority,
		Status:       c.Status,
	}
}

func (c *CommissionException) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCommissionException starts a commission exception in status idle.
func NewCommissionException(code string, label string) *CommissionException {
	return &CommissionException{
		Code:         code,
		Label:        label,
		Archived:     false,
		Unit:         "",
		StoreID:      "",
		Weight:       0.0,
		ContactEmail: "",
		Amount:       0.0,
		Attributes:   map[string]string{},
		Priority:     0,
		Status:       CommissionExceptionStatusIdle,
	}
}

// CommissionExceptionRule is a rule a commission exception must pass. Check returns its problems, or none.
type CommissionExceptionRule interface {
	Check(item *CommissionException) []string
}

type CommissionExceptionAllowedUnitRule struct {
	Allowed []string
}

var _ CommissionExceptionRule = (*CommissionExceptionAllowedUnitRule)(nil)

func (c *CommissionExceptionAllowedUnitRule) Check(item *CommissionException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is expired", item.Unit)}
	}
	return []string{}
}

type CommissionExceptionRequiredLabelRule struct {
	Message string
}

var _ CommissionExceptionRule = (*CommissionExceptionRequiredLabelRule)(nil)

func (c *CommissionExceptionRequiredLabelRule) Check(item *CommissionException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionExceptionStoreIDLengthRule struct {
	MaxLength int
}

var _ CommissionExceptionRule = (*CommissionExceptionStoreIDLengthRule)(nil)

func (c *CommissionExceptionStoreIDLengthRule) Check(item *CommissionException) []string {
	size := len(item.StoreID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionExceptionUnitLengthRule struct {
	MaxLength int
}

var _ CommissionExceptionRule = (*CommissionExceptionUnitLengthRule)(nil)

func (c *CommissionExceptionUnitLengthRule) Check(item *CommissionException) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionExceptionValidator runs every rule of a commission exception.
type CommissionExceptionValidator struct {
	Rules []CommissionExceptionRule
}

func (c *CommissionExceptionValidator) Validate(item *CommissionException) []string {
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

func (c *CommissionExceptionValidator) RequireValid(item *CommissionException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionExceptionValidator) ValidateAll(items []*CommissionException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionExceptionValidator() *CommissionExceptionValidator {
	return &CommissionExceptionValidator{
		Rules: []CommissionExceptionRule{
			&CommissionExceptionAllowedUnitRule{Allowed: []string{}},
			&CommissionExceptionRequiredLabelRule{Message: "commission exception needs this field"},
			&CommissionExceptionStoreIDLengthRule{MaxLength: 3600},
			&CommissionExceptionUnitLengthRule{MaxLength: 16},
		},
	}
}

// CommissionExceptionStore keeps commission exceptions by code.
type CommissionExceptionStore interface {
	Find(code string) (*CommissionException, bool)
	Save(item *CommissionException)
	Remove(code string) bool
	List() []*CommissionException
}

// MemoryCommissionExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCommissionExceptionStore struct {
	Items map[string]*CommissionException
	Order []string
}

var _ CommissionExceptionStore = (*MemoryCommissionExceptionStore)(nil)

func (m *MemoryCommissionExceptionStore) Find(code string) (*CommissionException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionExceptionStore) Save(item *CommissionException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionExceptionStore) Remove(code string) bool {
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

func (m *MemoryCommissionExceptionStore) List() []*CommissionException {
	out := []*CommissionException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionExceptionStore() CommissionExceptionStore {
	return &MemoryCommissionExceptionStore{Items: map[string]*CommissionException{}, Order: []string{}}
}

// CachedCommissionExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCommissionExceptionStore struct {
	Inner  CommissionExceptionStore
	Cache  *cache.TTLCache[*CommissionException]
	Hits   int
	Misses int
}

var _ CommissionExceptionStore = (*CachedCommissionExceptionStore)(nil)

func (c *CachedCommissionExceptionStore) Find(code string) (*CommissionException, bool) {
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

func (c *CachedCommissionExceptionStore) Save(item *CommissionException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionExceptionStore) List() []*CommissionException {
	return c.Inner.List()
}

func NewCachedCommissionExceptionStore(inner CommissionExceptionStore, ttl int, clockValue clock.Clock) CommissionExceptionStore {
	return &CachedCommissionExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionExceptionQuery selects commission exceptions. Empty fields match all.
type CommissionExceptionQuery struct {
	Unit      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (c *CommissionExceptionQuery) Matches(item *CommissionException) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Weight < c.MinWeight {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionExceptionQuery) Apply(items []*CommissionException) []*CommissionException {
	matched := collections.Filter(items, func(candidate *CommissionException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionExceptions(store CommissionExceptionStore, query *CommissionExceptionQuery) []*CommissionException {
	return query.Apply(store.List())
}

// CommissionExceptionAdjuster is one step of the commission exception calculation.
type CommissionExceptionAdjuster interface {
	Describe() string
	Adjust(item *CommissionException, value float64) float64
}

type MinimumCommissionExceptionAdjuster struct {
	Minimum float64
}

var _ CommissionExceptionAdjuster = (*MinimumCommissionExceptionAdjuster)(nil)

func (m *MinimumCommissionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionExceptionAdjuster) Adjust(item *CommissionException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCommissionExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionExceptionAdjuster = (*FlaggedCommissionExceptionAdjuster)(nil)

func (f *FlaggedCommissionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionExceptionAdjuster) Adjust(item *CommissionException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCommissionExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionExceptionAdjuster = (*TieredCommissionExceptionAdjuster)(nil)

func (tcea *TieredCommissionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcea.Bounds))
}

func (tcea *TieredCommissionExceptionAdjuster) Adjust(item *CommissionException, value float64) float64 {
	for index := range len(tcea.Bounds) {
		if value <= tcea.Bounds[index] && index < len(tcea.Rates) {
			return value * tcea.Rates[index]
		}
	}
	return value
}

type PercentCommissionExceptionAdjuster struct {
	Percent float64
}

var _ CommissionExceptionAdjuster = (*PercentCommissionExceptionAdjuster)(nil)

func (p *PercentCommissionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionExceptionAdjuster) Adjust(item *CommissionException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingCommissionExceptionAdjuster struct {
	Step float64
}

var _ CommissionExceptionAdjuster = (*RoundingCommissionExceptionAdjuster)(nil)

func (r *RoundingCommissionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionExceptionAdjuster) Adjust(item *CommissionException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CommissionExceptionWeightOffsetAdjuster struct {
	Weight float64
}

var _ CommissionExceptionAdjuster = (*CommissionExceptionWeightOffsetAdjuster)(nil)

func (c *CommissionExceptionWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", c.Weight)
}

func (c *CommissionExceptionWeightOffsetAdjuster) Adjust(item *CommissionException, value float64) float64 {
	return value + item.Weight*c.Weight
}

// CommissionExceptionEngine runs the commission exception steps in order and keeps a trace of each.
type CommissionExceptionEngine struct {
	Steps   []CommissionExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionExceptionEngine) Price(item *CommissionException) float64 {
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

func (c *CommissionExceptionEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionExceptionEngine) EvaluateAll(items []*CommissionException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionExceptionEngine(flagsValue *flags.Registry) *CommissionExceptionEngine {
	return &CommissionExceptionEngine{
		Steps: []CommissionExceptionAdjuster{
			&MinimumCommissionExceptionAdjuster{Minimum: 14.5},
			&FlaggedCommissionExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-exception-rolling",
				Percent: -3.8,
			},
			&TieredCommissionExceptionAdjuster{
				Bounds: []float64{800.0, 5045.0, 6265.0, 7148.0},
				Rates:  []float64{1.1, 0.98, 0.93, 1.03},
			},
			&PercentCommissionExceptionAdjuster{Percent: -0.4},
			&RoundingCommissionExceptionAdjuster{Step: 0.25},
			&CommissionExceptionWeightOffsetAdjuster{Weight: 1.34},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 93268.9,
	}
}

// CommissionExceptionReport totals of commission exceptions by unit.
type CommissionExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionExceptionReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionExceptionReport(title string, items []*CommissionException, clockValue clock.Clock) *CommissionExceptionReport {
	groups := collections.GroupBy(items, func(entry *CommissionException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionException) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeCommissionExceptionCode puts a commission exception code in its canonical CE- form.
func NormalizeCommissionExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CE-") {
		return clean
	}
	return fmt.Sprintf("CE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CommissionExceptionBudgetFit counts how many amounts fit in a budget of 77133.0, in order.
func CommissionExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77133.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCommissionException names the band a commission exception score falls in.
func ClassifyCommissionException(score float64) string {
	if score < 74.5 {
		return "elevated"
	}
	if score < 75.5 {
		return "high"
	}
	if score < 94.0 {
		return "low"
	}
	return "critical"
}
