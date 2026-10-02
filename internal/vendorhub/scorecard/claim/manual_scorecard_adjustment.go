package claim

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

// ManualScorecardAdjustmentStatus where a manual scorecard adjustment is in its life cycle.
type ManualScorecardAdjustmentStatus string

const (
	ManualScorecardAdjustmentStatusOpen     ManualScorecardAdjustmentStatus = "open"
	ManualScorecardAdjustmentStatusInReview ManualScorecardAdjustmentStatus = "in_review"
	ManualScorecardAdjustmentStatusResolved ManualScorecardAdjustmentStatus = "resolved"
	ManualScorecardAdjustmentStatusReopened ManualScorecardAdjustmentStatus = "reopened"
	ManualScorecardAdjustmentStatusArchived ManualScorecardAdjustmentStatus = "archived"
)

// ManualScorecardAdjustment is a manual scorecard adjustment. Its code is unique within a tenant.
type ManualScorecardAdjustment struct {
	Code      string
	Label     string
	PromoCode string
	Region    string
	Ratio     float64
	Quantity  int
	CreatedAt int
	Status    ManualScorecardAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualScorecardAdjustment) IsTerminal() bool {
	switch m.Status {
	case ManualScorecardAdjustmentStatusArchived:
		return true
	}
	return false
}

func (m *ManualScorecardAdjustment) CanMoveTo(next ManualScorecardAdjustmentStatus) bool {
	switch m.Status {
	case ManualScorecardAdjustmentStatusOpen:
		switch next {
		case ManualScorecardAdjustmentStatusResolved:
			return true
		}
		return false
	case ManualScorecardAdjustmentStatusInReview:
		switch next {
		case ManualScorecardAdjustmentStatusReopened:
			return true
		}
		return false
	case ManualScorecardAdjustmentStatusResolved:
		switch next {
		case ManualScorecardAdjustmentStatusArchived:
			return true
		}
		return false
	case ManualScorecardAdjustmentStatusReopened:
		return next == ManualScorecardAdjustmentStatusArchived
	}
	return false
}

func (m *ManualScorecardAdjustment) MoveTo(next ManualScorecardAdjustmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual scorecard adjustment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualScorecardAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *ManualScorecardAdjustment) NetExposure() float64 {
	return math.Round((m.Ratio-float64(m.CreatedAt))*100) / 100
}

func (m *ManualScorecardAdjustment) Copy() *ManualScorecardAdjustment {
	return &ManualScorecardAdjustment{
		Code:      m.Code,
		Label:     m.Label,
		PromoCode: m.PromoCode,
		Region:    m.Region,
		Ratio:     m.Ratio,
		Quantity:  m.Quantity,
		CreatedAt: m.CreatedAt,
		Status:    m.Status,
	}
}

func (m *ManualScorecardAdjustment) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualScorecardAdjustment starts a manual scorecard adjustment in status open.
func NewManualScorecardAdjustment(code string, label string) *ManualScorecardAdjustment {
	return &ManualScorecardAdjustment{
		Code:      code,
		Label:     label,
		PromoCode: "",
		Region:    "",
		Ratio:     0.0,
		Quantity:  0,
		CreatedAt: 0,
		Status:    ManualScorecardAdjustmentStatusOpen,
	}
}

// ManualScorecardAdjustmentRule is a rule a manual scorecard adjustment must pass. Check returns its
// problems, or none.
type ManualScorecardAdjustmentRule interface {
	Check(item *ManualScorecardAdjustment) []string
}

type ManualScorecardAdjustmentCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentCreatedAtRangeRule)(nil)

func (m *ManualScorecardAdjustmentCreatedAtRangeRule) Check(item *ManualScorecardAdjustment) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, m.Max))
	}
	return problems
}

type ManualScorecardAdjustmentQuantityRangeRule struct {
	Min int
	Max int
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentQuantityRangeRule)(nil)

func (m *ManualScorecardAdjustmentQuantityRangeRule) Check(item *ManualScorecardAdjustment) []string {
	value := item.Quantity
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, m.Max))
	}
	return problems
}

type ManualScorecardAdjustmentAllowedPromoCodeRule struct {
	Allowed []string
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentAllowedPromoCodeRule)(nil)

func (m *ManualScorecardAdjustmentAllowedPromoCodeRule) Check(item *ManualScorecardAdjustment) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is expired", item.PromoCode)}
	}
	return []string{}
}

type ManualScorecardAdjustmentRequiredRegionRule struct {
	Message string
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentRequiredRegionRule)(nil)

func (m *ManualScorecardAdjustmentRequiredRegionRule) Check(item *ManualScorecardAdjustment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualScorecardAdjustmentRequiredCodeRule struct {
	Message string
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentRequiredCodeRule)(nil)

func (m *ManualScorecardAdjustmentRequiredCodeRule) Check(item *ManualScorecardAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualScorecardAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ ManualScorecardAdjustmentRule = (*ManualScorecardAdjustmentCodePrefixRule)(nil)

func (m *ManualScorecardAdjustmentCodePrefixRule) Check(item *ManualScorecardAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// ManualScorecardAdjustmentValidator runs every rule of a manual scorecard adjustment.
type ManualScorecardAdjustmentValidator struct {
	Rules []ManualScorecardAdjustmentRule
}

func (m *ManualScorecardAdjustmentValidator) Validate(item *ManualScorecardAdjustment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualScorecardAdjustmentValidator) RequireValid(item *ManualScorecardAdjustment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualScorecardAdjustmentValidator) ValidateAll(items []*ManualScorecardAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualScorecardAdjustmentValidator() *ManualScorecardAdjustmentValidator {
	return &ManualScorecardAdjustmentValidator{
		Rules: []ManualScorecardAdjustmentRule{
			&ManualScorecardAdjustmentCreatedAtRangeRule{Min: 1000, Max: 1000},
			&ManualScorecardAdjustmentQuantityRangeRule{Min: 64, Max: 255},
			&ManualScorecardAdjustmentAllowedPromoCodeRule{Allowed: []string{"scheduled", "rolling", "pending"}},
			&ManualScorecardAdjustmentRequiredRegionRule{Message: "manual scorecard adjustment needs a value"},
			&ManualScorecardAdjustmentRequiredCodeRule{Message: "manual scorecard adjustment needs this field"},
			&ManualScorecardAdjustmentCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ManualScorecardAdjustmentStore keeps manual scorecard adjustments by code.
type ManualScorecardAdjustmentStore interface {
	Find(code string) (*ManualScorecardAdjustment, bool)
	Save(item *ManualScorecardAdjustment)
	Remove(code string) bool
	List() []*ManualScorecardAdjustment
}

// MemoryManualScorecardAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryManualScorecardAdjustmentStore struct {
	Items map[string]*ManualScorecardAdjustment
	Order []string
}

var _ ManualScorecardAdjustmentStore = (*MemoryManualScorecardAdjustmentStore)(nil)

func (m *MemoryManualScorecardAdjustmentStore) Find(code string) (*ManualScorecardAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualScorecardAdjustmentStore) Save(item *ManualScorecardAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualScorecardAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryManualScorecardAdjustmentStore) List() []*ManualScorecardAdjustment {
	out := []*ManualScorecardAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualScorecardAdjustmentStore() ManualScorecardAdjustmentStore {
	return &MemoryManualScorecardAdjustmentStore{
		Items: map[string]*ManualScorecardAdjustment{},
		Order: []string{},
	}
}

// CachedManualScorecardAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedManualScorecardAdjustmentStore struct {
	Inner  ManualScorecardAdjustmentStore
	Cache  *cache.TTLCache[*ManualScorecardAdjustment]
	Hits   int
	Misses int
}

var _ ManualScorecardAdjustmentStore = (*CachedManualScorecardAdjustmentStore)(nil)

func (c *CachedManualScorecardAdjustmentStore) Find(code string) (*ManualScorecardAdjustment, bool) {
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

func (c *CachedManualScorecardAdjustmentStore) Save(item *ManualScorecardAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualScorecardAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualScorecardAdjustmentStore) List() []*ManualScorecardAdjustment {
	return c.Inner.List()
}

func NewCachedManualScorecardAdjustmentStore(inner ManualScorecardAdjustmentStore, ttl int, clockValue clock.Clock) ManualScorecardAdjustmentStore {
	return &CachedManualScorecardAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualScorecardAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualScorecardAdjustmentQuery selects manual scorecard adjustments. Empty fields match all.
type ManualScorecardAdjustmentQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *ManualScorecardAdjustmentQuery) Matches(item *ManualScorecardAdjustment) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualScorecardAdjustmentQuery) Apply(items []*ManualScorecardAdjustment) []*ManualScorecardAdjustment {
	matched := collections.Filter(items, func(candidate *ManualScorecardAdjustment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualScorecardAdjustments(store ManualScorecardAdjustmentStore, query *ManualScorecardAdjustmentQuery) []*ManualScorecardAdjustment {
	return query.Apply(store.List())
}

// ManualScorecardAdjustmentAdjuster is one step of the manual scorecard adjustment calculation.
type ManualScorecardAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *ManualScorecardAdjustment, value float64) float64
}

type CapManualScorecardAdjustmentAdjuster struct {
	Cap float64
}

var _ ManualScorecardAdjustmentAdjuster = (*CapManualScorecardAdjustmentAdjuster)(nil)

func (c *CapManualScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualScorecardAdjustmentAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingManualScorecardAdjustmentAdjuster struct {
	Step float64
}

var _ ManualScorecardAdjustmentAdjuster = (*RoundingManualScorecardAdjustmentAdjuster)(nil)

func (r *RoundingManualScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualScorecardAdjustmentAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ManualScorecardAdjustmentRatioOffsetAdjuster struct {
	Weight float64
}

var _ ManualScorecardAdjustmentAdjuster = (*ManualScorecardAdjustmentRatioOffsetAdjuster)(nil)

func (m *ManualScorecardAdjustmentRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", m.Weight)
}

func (m *ManualScorecardAdjustmentRatioOffsetAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	return value + item.Ratio*m.Weight
}

type PercentManualScorecardAdjustmentAdjuster struct {
	Percent float64
}

var _ ManualScorecardAdjustmentAdjuster = (*PercentManualScorecardAdjustmentAdjuster)(nil)

func (p *PercentManualScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualScorecardAdjustmentAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredManualScorecardAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualScorecardAdjustmentAdjuster = (*TieredManualScorecardAdjustmentAdjuster)(nil)

func (tmsaa *TieredManualScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmsaa.Bounds))
}

func (tmsaa *TieredManualScorecardAdjustmentAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	for index := range len(tmsaa.Bounds) {
		if value <= tmsaa.Bounds[index] && index < len(tmsaa.Rates) {
			return value * tmsaa.Rates[index]
		}
	}
	return value
}

type MinimumManualScorecardAdjustmentAdjuster struct {
	Minimum float64
}

var _ ManualScorecardAdjustmentAdjuster = (*MinimumManualScorecardAdjustmentAdjuster)(nil)

func (m *MinimumManualScorecardAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualScorecardAdjustmentAdjuster) Adjust(item *ManualScorecardAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ManualScorecardAdjustmentEngine runs the manual scorecard adjustment steps in order and keeps a trace of
// each.
type ManualScorecardAdjustmentEngine struct {
	Steps   []ManualScorecardAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualScorecardAdjustmentEngine) Run(item *ManualScorecardAdjustment) float64 {
	current := item.NetExposure()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualScorecardAdjustmentEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualScorecardAdjustmentEngine) EvaluateAll(items []*ManualScorecardAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualScorecardAdjustmentEngine() *ManualScorecardAdjustmentEngine {
	return &ManualScorecardAdjustmentEngine{
		Steps: []ManualScorecardAdjustmentAdjuster{
			&CapManualScorecardAdjustmentAdjuster{Cap: 2475.0},
			&RoundingManualScorecardAdjustmentAdjuster{Step: 1.0},
			&ManualScorecardAdjustmentRatioOffsetAdjuster{Weight: 0.34},
			&PercentManualScorecardAdjustmentAdjuster{Percent: -4.0},
			&TieredManualScorecardAdjustmentAdjuster{
				Bounds: []float64{391.0, 8195.0},
				Rates:  []float64{0.99, 0.9},
			},
			&MinimumManualScorecardAdjustmentAdjuster{Minimum: 21.7},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 93830.1,
	}
}

// ManualScorecardAdjustmentReport totals of manual scorecard adjustments by region.
type ManualScorecardAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualScorecardAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualScorecardAdjustmentReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualScorecardAdjustmentReport(title string, items []*ManualScorecardAdjustment, clockValue clock.Clock) *ManualScorecardAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *ManualScorecardAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualScorecardAdjustment) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualScorecardAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualScorecardAdjustmentWorkflow moves manual scorecard adjustments through their life cycle and keeps a
// journal of what it did.
type ManualScorecardAdjustmentWorkflow struct {
	Store     ManualScorecardAdjustmentStore
	Validator *ManualScorecardAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualScorecardAdjustmentEngine
}

func (m *ManualScorecardAdjustmentWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualScorecardAdjustmentWorkflow) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual scorecard adjustment %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualScorecardAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (m *ManualScorecardAdjustmentWorkflow) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual scorecard adjustment %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualScorecardAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (m *ManualScorecardAdjustmentWorkflow) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual scorecard adjustment %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualScorecardAdjustmentWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualScorecardAdjustmentWorkflow(store ManualScorecardAdjustmentStore, clockValue clock.Clock) *ManualScorecardAdjustmentWorkflow {
	return &ManualScorecardAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultManualScorecardAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualScorecardAdjustmentEngine(),
	}
}

// ManualScorecardAdjustmentBudgetFit counts how many amounts fit in a budget of 47726.0, in order.
func ManualScorecardAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47726.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeManualScorecardAdjustmentCode puts a manual scorecard adjustment code in its canonical MSA- form.
func NormalizeManualScorecardAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MSA-") {
		return clean
	}
	return fmt.Sprintf("MSA-%v", strings.ReplaceAll(clean, " ", "-"))
}
