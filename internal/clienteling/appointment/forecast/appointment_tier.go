package forecast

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

// AppointmentTierStatus where a appointment tier is in its life cycle.
type AppointmentTierStatus string

const (
	AppointmentTierStatusNew     AppointmentTierStatus = "new"
	AppointmentTierStatusQueued  AppointmentTierStatus = "queued"
	AppointmentTierStatusRunning AppointmentTierStatus = "running"
	AppointmentTierStatusDone    AppointmentTierStatus = "done"
	AppointmentTierStatusFailed  AppointmentTierStatus = "failed"
)

// AppointmentTier is one appointment tier, with what the planners need to act on it.
type AppointmentTier struct {
	Code       string
	Label      string
	TaxCode    string
	Segment    string
	VendorID   string
	Visible    bool
	Aisle      string
	MarginRate float64
	Status     AppointmentTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentTier) IsTerminal() bool {
	switch a.Status {
	case AppointmentTierStatusFailed:
		return true
	}
	return false
}

func (a *AppointmentTier) CanMoveTo(next AppointmentTierStatus) bool {
	switch a.Status {
	case AppointmentTierStatusNew:
		return next == AppointmentTierStatusQueued || next == AppointmentTierStatusDone
	case AppointmentTierStatusQueued:
		return next == AppointmentTierStatusRunning || next == AppointmentTierStatusDone
	case AppointmentTierStatusRunning:
		switch next {
		case AppointmentTierStatusFailed:
			return true
		}
		return false
	case AppointmentTierStatusDone:
		switch next {
		case AppointmentTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentTier) MoveTo(next AppointmentTierStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment tier %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentTier) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AppointmentTier) MeasuredValue() float64 {
	return a.MarginRate
}

func (a *AppointmentTier) Copy() *AppointmentTier {
	return &AppointmentTier{
		Code:       a.Code,
		Label:      a.Label,
		TaxCode:    a.TaxCode,
		Segment:    a.Segment,
		VendorID:   a.VendorID,
		Visible:    a.Visible,
		Aisle:      a.Aisle,
		MarginRate: a.MarginRate,
		Status:     a.Status,
	}
}

func (a *AppointmentTier) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAppointmentTier starts a appointment tier in status new.
func NewAppointmentTier(code string, label string) *AppointmentTier {
	return &AppointmentTier{
		Code:       code,
		Label:      label,
		TaxCode:    "",
		Segment:    "",
		VendorID:   "",
		Visible:    false,
		Aisle:      "",
		MarginRate: 0.0,
		Status:     AppointmentTierStatusNew,
	}
}

// AppointmentTierRule is a rule a appointment tier must pass. Check returns its problems, or none.
type AppointmentTierRule interface {
	Check(item *AppointmentTier) []string
}

type AppointmentTierTaxCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentTierRule = (*AppointmentTierTaxCodeLengthRule)(nil)

func (a *AppointmentTierTaxCodeLengthRule) Check(item *AppointmentTier) []string {
	size := len(item.TaxCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentTierVisibleGuardRule struct {
	Limit float64
}

var _ AppointmentTierRule = (*AppointmentTierVisibleGuardRule)(nil)

func (a *AppointmentTierVisibleGuardRule) Check(item *AppointmentTier) []string {
	if item.Visible && item.MarginRate > a.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while visible", item.MarginRate, a.Limit)}
	}
	return []string{}
}

type AppointmentTierLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentTierRule = (*AppointmentTierLabelLengthRule)(nil)

func (a *AppointmentTierLabelLengthRule) Check(item *AppointmentTier) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentTierAllowedTaxCodeRule struct {
	Allowed []string
}

var _ AppointmentTierRule = (*AppointmentTierAllowedTaxCodeRule)(nil)

func (a *AppointmentTierAllowedTaxCodeRule) Check(item *AppointmentTier) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is blocked", item.TaxCode)}
	}
	return []string{}
}

type AppointmentTierRequiredTaxCodeRule struct {
	Message string
}

var _ AppointmentTierRule = (*AppointmentTierRequiredTaxCodeRule)(nil)

func (a *AppointmentTierRequiredTaxCodeRule) Check(item *AppointmentTier) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentTierSegmentLengthRule struct {
	MaxLength int
}

var _ AppointmentTierRule = (*AppointmentTierSegmentLengthRule)(nil)

func (a *AppointmentTierSegmentLengthRule) Check(item *AppointmentTier) []string {
	size := len(item.Segment)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentTierValidator runs every rule of a appointment tier.
type AppointmentTierValidator struct {
	Rules []AppointmentTierRule
}

func (a *AppointmentTierValidator) Validate(item *AppointmentTier) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentTierValidator) RequireValid(item *AppointmentTier) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentTierValidator) ValidateAll(items []*AppointmentTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentTierValidator() *AppointmentTierValidator {
	return &AppointmentTierValidator{
		Rules: []AppointmentTierRule{
			&AppointmentTierTaxCodeLengthRule{MaxLength: 80},
			&AppointmentTierVisibleGuardRule{Limit: 7.0},
			&AppointmentTierLabelLengthRule{MaxLength: 120},
			&AppointmentTierAllowedTaxCodeRule{Allowed: []string{}},
			&AppointmentTierRequiredTaxCodeRule{Message: "appointment tier needs an entry"},
			&AppointmentTierSegmentLengthRule{MaxLength: 16},
		},
	}
}

// AppointmentTierStore keeps appointment tiers by code.
type AppointmentTierStore interface {
	Find(code string) (*AppointmentTier, bool)
	Save(item *AppointmentTier)
	Remove(code string) bool
	List() []*AppointmentTier
}

// MemoryAppointmentTierStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentTierStore struct {
	Items map[string]*AppointmentTier
	Order []string
}

var _ AppointmentTierStore = (*MemoryAppointmentTierStore)(nil)

func (m *MemoryAppointmentTierStore) Find(code string) (*AppointmentTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentTierStore) Save(item *AppointmentTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentTierStore) Remove(code string) bool {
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

func (m *MemoryAppointmentTierStore) List() []*AppointmentTier {
	out := []*AppointmentTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentTierStore() AppointmentTierStore {
	return &MemoryAppointmentTierStore{Items: map[string]*AppointmentTier{}, Order: []string{}}
}

// CachedAppointmentTierStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentTierStore struct {
	Inner  AppointmentTierStore
	Cache  *cache.TTLCache[*AppointmentTier]
	Hits   int
	Misses int
}

var _ AppointmentTierStore = (*CachedAppointmentTierStore)(nil)

func (c *CachedAppointmentTierStore) Find(code string) (*AppointmentTier, bool) {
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

func (c *CachedAppointmentTierStore) Save(item *AppointmentTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentTierStore) List() []*AppointmentTier {
	return c.Inner.List()
}

func NewCachedAppointmentTierStore(inner AppointmentTierStore, ttl int, clockValue clock.Clock) AppointmentTierStore {
	return &CachedAppointmentTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentTier](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentTierQuery selects appointment tiers. Empty fields match all.
type AppointmentTierQuery struct {
	Segment       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (a *AppointmentTierQuery) Matches(item *AppointmentTier) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.MarginRate < a.MinMarginRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentTierQuery) Apply(items []*AppointmentTier) []*AppointmentTier {
	matched := collections.Filter(items, func(candidate *AppointmentTier) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentTiers(store AppointmentTierStore, query *AppointmentTierQuery) []*AppointmentTier {
	return query.Apply(store.List())
}

// AppointmentTierModifier is one step of the appointment tier calculation.
type AppointmentTierModifier interface {
	Describe() string
	Adjust(item *AppointmentTier, value float64) float64
}

type MinimumAppointmentTierAdjuster struct {
	Minimum float64
}

var _ AppointmentTierModifier = (*MinimumAppointmentTierAdjuster)(nil)

func (m *MinimumAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredAppointmentTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentTierModifier = (*TieredAppointmentTierAdjuster)(nil)

func (tata *TieredAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tata.Bounds))
}

func (tata *TieredAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	for index := range len(tata.Bounds) {
		if value <= tata.Bounds[index] && index < len(tata.Rates) {
			return value * tata.Rates[index]
		}
	}
	return value
}

type RoundingAppointmentTierAdjuster struct {
	Step float64
}

var _ AppointmentTierModifier = (*RoundingAppointmentTierAdjuster)(nil)

func (r *RoundingAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAppointmentTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentTierModifier = (*FlaggedAppointmentTierAdjuster)(nil)

func (f *FlaggedAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentAppointmentTierAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentTierModifier = (*SegmentAppointmentTierAdjuster)(nil)

func (s *SegmentAppointmentTierAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAppointmentTierAdjuster struct {
	Percent float64
}

var _ AppointmentTierModifier = (*PercentAppointmentTierAdjuster)(nil)

func (p *PercentAppointmentTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentTierAdjuster) Adjust(item *AppointmentTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AppointmentTierEngine runs the appointment tier steps in order and keeps a trace of each.
type AppointmentTierEngine struct {
	Steps   []AppointmentTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentTierEngine) Compute(item *AppointmentTier) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentTierEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentTierEngine) EvaluateAll(items []*AppointmentTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAppointmentTierEngine(flagsValue *flags.Registry) *AppointmentTierEngine {
	return &AppointmentTierEngine{
		Steps: []AppointmentTierModifier{
			&MinimumAppointmentTierAdjuster{Minimum: 8.2},
			&TieredAppointmentTierAdjuster{Bounds: []float64{6965.0, 9966.0}, Rates: []float64{0.95, 0.97}},
			&RoundingAppointmentTierAdjuster{Step: 0.25},
			&FlaggedAppointmentTierAdjuster{Flags: flagsValue, Flag: "appointment-tier-primary", Percent: -6.3},
			&SegmentAppointmentTierAdjuster{Factors: map[string]float64{"online": 1.39}},
			&PercentAppointmentTierAdjuster{Percent: -20.7},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 5961.5,
	}
}

// AppointmentTierReport totals of appointment tiers by segment.
type AppointmentTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentTierReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentTierReport(title string, items []*AppointmentTier, clockValue clock.Clock) *AppointmentTierReport {
	groups := collections.GroupBy(items, func(entry *AppointmentTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentTier) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AppointmentTierWorkflow moves appointment tiers through their life cycle and keeps a journal of what it
// did.
type AppointmentTierWorkflow struct {
	Store     AppointmentTierStore
	Validator *AppointmentTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentTierEngine
}

func (a *AppointmentTierWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentTierWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment tier %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentTierStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AppointmentTierWorkflow) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment tier %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentTierStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AppointmentTierWorkflow) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment tier %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentTierWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentTierWorkflow(store AppointmentTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentTierWorkflow {
	return &AppointmentTierWorkflow{
		Store:     store,
		Validator: DefaultAppointmentTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentTierEngine(flagsValue),
	}
}

// AppointmentTierBudgetFit counts how many amounts fit in a budget of 49881.0, in order.
func AppointmentTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49881.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AppointmentTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AppointmentTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeAppointmentTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
