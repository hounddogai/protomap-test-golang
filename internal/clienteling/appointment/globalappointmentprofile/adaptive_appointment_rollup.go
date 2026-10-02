package globalappointmentprofile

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

// AdaptiveAppointmentRollupStatus where a adaptive appointment rollup is in its life cycle.
type AdaptiveAppointmentRollupStatus string

const (
	AdaptiveAppointmentRollupStatusIdle     AdaptiveAppointmentRollupStatus = "idle"
	AdaptiveAppointmentRollupStatusWarming  AdaptiveAppointmentRollupStatus = "warming"
	AdaptiveAppointmentRollupStatusReady    AdaptiveAppointmentRollupStatus = "ready"
	AdaptiveAppointmentRollupStatusDraining AdaptiveAppointmentRollupStatus = "draining"
	AdaptiveAppointmentRollupStatusStopped  AdaptiveAppointmentRollupStatus = "stopped"
)

// AdaptiveAppointmentRollup is a adaptive appointment rollup. Its code is unique within a tenant.
type AdaptiveAppointmentRollup struct {
	Code       string
	Label      string
	Sequence   int
	MarginRate float64
	TaxCode    string
	Score      float64
	Cost       float64
	Limit      int
	GraceDays  int
	VendorID   string
	Status     AdaptiveAppointmentRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAppointmentRollup) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAppointmentRollupStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveAppointmentRollup) CanMoveTo(next AdaptiveAppointmentRollupStatus) bool {
	switch a.Status {
	case AdaptiveAppointmentRollupStatusIdle:
		return next == AdaptiveAppointmentRollupStatusStopped
	case AdaptiveAppointmentRollupStatusWarming:
		switch next {
		case AdaptiveAppointmentRollupStatusDraining:
			return true
		}
		return false
	case AdaptiveAppointmentRollupStatusReady:
		switch next {
		case AdaptiveAppointmentRollupStatusDraining, AdaptiveAppointmentRollupStatusStopped:
			return true
		}
		return false
	case AdaptiveAppointmentRollupStatusDraining:
		return next == AdaptiveAppointmentRollupStatusStopped
	}
	return false
}

func (a *AdaptiveAppointmentRollup) MoveTo(next AdaptiveAppointmentRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive appointment rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAppointmentRollup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AdaptiveAppointmentRollup) AdjustedLoad() float64 {
	return math.Round(a.Score*float64(a.Limit)*100) / 100
}

func (a *AdaptiveAppointmentRollup) Copy() *AdaptiveAppointmentRollup {
	return &AdaptiveAppointmentRollup{
		Code:       a.Code,
		Label:      a.Label,
		Sequence:   a.Sequence,
		MarginRate: a.MarginRate,
		TaxCode:    a.TaxCode,
		Score:      a.Score,
		Cost:       a.Cost,
		Limit:      a.Limit,
		GraceDays:  a.GraceDays,
		VendorID:   a.VendorID,
		Status:     a.Status,
	}
}

func (a *AdaptiveAppointmentRollup) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveAppointmentRollup starts a adaptive appointment rollup in status idle.
func NewAdaptiveAppointmentRollup(code string, label string) *AdaptiveAppointmentRollup {
	return &AdaptiveAppointmentRollup{
		Code:       code,
		Label:      label,
		Sequence:   0,
		MarginRate: 0.0,
		TaxCode:    "",
		Score:      0.0,
		Cost:       0.0,
		Limit:      0,
		GraceDays:  0,
		VendorID:   "",
		Status:     AdaptiveAppointmentRollupStatusIdle,
	}
}

// AdaptiveAppointmentRollupRule is a rule a adaptive appointment rollup must pass. Check returns its
// problems, or none.
type AdaptiveAppointmentRollupRule interface {
	Check(item *AdaptiveAppointmentRollup) []string
}

type AdaptiveAppointmentRollupCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveAppointmentRollupRule = (*AdaptiveAppointmentRollupCodeLengthRule)(nil)

func (a *AdaptiveAppointmentRollupCodeLengthRule) Check(item *AdaptiveAppointmentRollup) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveAppointmentRollupCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveAppointmentRollupRule = (*AdaptiveAppointmentRollupCodePrefixRule)(nil)

func (a *AdaptiveAppointmentRollupCodePrefixRule) Check(item *AdaptiveAppointmentRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveAppointmentRollupRequiredVendorIDRule struct {
	Message string
}

var _ AdaptiveAppointmentRollupRule = (*AdaptiveAppointmentRollupRequiredVendorIDRule)(nil)

func (a *AdaptiveAppointmentRollupRequiredVendorIDRule) Check(item *AdaptiveAppointmentRollup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveAppointmentRollupVendorIDLengthRule struct {
	MaxLength int
}

var _ AdaptiveAppointmentRollupRule = (*AdaptiveAppointmentRollupVendorIDLengthRule)(nil)

func (a *AdaptiveAppointmentRollupVendorIDLengthRule) Check(item *AdaptiveAppointmentRollup) []string {
	size := len(item.VendorID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveAppointmentRollupValidator runs every rule of a adaptive appointment rollup.
type AdaptiveAppointmentRollupValidator struct {
	Rules []AdaptiveAppointmentRollupRule
}

func (a *AdaptiveAppointmentRollupValidator) Validate(item *AdaptiveAppointmentRollup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveAppointmentRollupValidator) RequireValid(item *AdaptiveAppointmentRollup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveAppointmentRollupValidator) ValidateAll(items []*AdaptiveAppointmentRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveAppointmentRollupValidator() *AdaptiveAppointmentRollupValidator {
	return &AdaptiveAppointmentRollupValidator{
		Rules: []AdaptiveAppointmentRollupRule{
			&AdaptiveAppointmentRollupCodeLengthRule{MaxLength: 3600},
			&AdaptiveAppointmentRollupCodePrefixRule{Prefix: "Q"},
			&AdaptiveAppointmentRollupRequiredVendorIDRule{Message: "adaptive appointment rollup needs a value"},
			&AdaptiveAppointmentRollupVendorIDLengthRule{MaxLength: 64},
		},
	}
}

// AdaptiveAppointmentRollupStore keeps adaptive appointment rollups by code.
type AdaptiveAppointmentRollupStore interface {
	Find(code string) (*AdaptiveAppointmentRollup, bool)
	Save(item *AdaptiveAppointmentRollup)
	Remove(code string) bool
	List() []*AdaptiveAppointmentRollup
}

// MemoryAdaptiveAppointmentRollupStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAppointmentRollupStore struct {
	Items map[string]*AdaptiveAppointmentRollup
	Order []string
}

var _ AdaptiveAppointmentRollupStore = (*MemoryAdaptiveAppointmentRollupStore)(nil)

func (m *MemoryAdaptiveAppointmentRollupStore) Find(code string) (*AdaptiveAppointmentRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAppointmentRollupStore) Save(item *AdaptiveAppointmentRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAppointmentRollupStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAppointmentRollupStore) List() []*AdaptiveAppointmentRollup {
	out := []*AdaptiveAppointmentRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAppointmentRollupStore() AdaptiveAppointmentRollupStore {
	return &MemoryAdaptiveAppointmentRollupStore{
		Items: map[string]*AdaptiveAppointmentRollup{},
		Order: []string{},
	}
}

// CachedAdaptiveAppointmentRollupStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAppointmentRollupStore struct {
	Inner  AdaptiveAppointmentRollupStore
	Cache  *cache.TTLCache[*AdaptiveAppointmentRollup]
	Hits   int
	Misses int
}

var _ AdaptiveAppointmentRollupStore = (*CachedAdaptiveAppointmentRollupStore)(nil)

func (c *CachedAdaptiveAppointmentRollupStore) Find(code string) (*AdaptiveAppointmentRollup, bool) {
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

func (c *CachedAdaptiveAppointmentRollupStore) Save(item *AdaptiveAppointmentRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAppointmentRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAppointmentRollupStore) List() []*AdaptiveAppointmentRollup {
	return c.Inner.List()
}

func NewCachedAdaptiveAppointmentRollupStore(inner AdaptiveAppointmentRollupStore, ttl int, clockValue clock.Clock) AdaptiveAppointmentRollupStore {
	return &CachedAdaptiveAppointmentRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAppointmentRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAppointmentRollupQuery selects adaptive appointment rollups. Empty fields match all.
type AdaptiveAppointmentRollupQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AdaptiveAppointmentRollupQuery) Matches(item *AdaptiveAppointmentRollup) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAppointmentRollupQuery) Apply(items []*AdaptiveAppointmentRollup) []*AdaptiveAppointmentRollup {
	matched := collections.Filter(items, func(candidate *AdaptiveAppointmentRollup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAppointmentRollups(store AdaptiveAppointmentRollupStore, query *AdaptiveAppointmentRollupQuery) []*AdaptiveAppointmentRollup {
	return query.Apply(store.List())
}

// AdaptiveAppointmentRollupModifier is one step of the adaptive appointment rollup calculation.
type AdaptiveAppointmentRollupModifier interface {
	Describe() string
	Adjust(item *AdaptiveAppointmentRollup, value float64) float64
}

type TieredAdaptiveAppointmentRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveAppointmentRollupModifier = (*TieredAdaptiveAppointmentRollupAdjuster)(nil)

func (taara *TieredAdaptiveAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taara.Bounds))
}

func (taara *TieredAdaptiveAppointmentRollupAdjuster) Adjust(item *AdaptiveAppointmentRollup, value float64) float64 {
	for index := range len(taara.Bounds) {
		if value <= taara.Bounds[index] && index < len(taara.Rates) {
			return value * taara.Rates[index]
		}
	}
	return value
}

type MinimumAdaptiveAppointmentRollupAdjuster struct {
	Minimum float64
}

var _ AdaptiveAppointmentRollupModifier = (*MinimumAdaptiveAppointmentRollupAdjuster)(nil)

func (m *MinimumAdaptiveAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveAppointmentRollupAdjuster) Adjust(item *AdaptiveAppointmentRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingAdaptiveAppointmentRollupAdjuster struct {
	Step float64
}

var _ AdaptiveAppointmentRollupModifier = (*RoundingAdaptiveAppointmentRollupAdjuster)(nil)

func (r *RoundingAdaptiveAppointmentRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveAppointmentRollupAdjuster) Adjust(item *AdaptiveAppointmentRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AdaptiveAppointmentRollupEngine runs the adaptive appointment rollup steps in order and keeps a trace of
// each.
type AdaptiveAppointmentRollupEngine struct {
	Steps   []AdaptiveAppointmentRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveAppointmentRollupEngine) Run(item *AdaptiveAppointmentRollup) float64 {
	current := item.AdjustedLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveAppointmentRollupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveAppointmentRollupEngine) EvaluateAll(items []*AdaptiveAppointmentRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveAppointmentRollupEngine() *AdaptiveAppointmentRollupEngine {
	return &AdaptiveAppointmentRollupEngine{
		Steps: []AdaptiveAppointmentRollupModifier{
			&TieredAdaptiveAppointmentRollupAdjuster{
				Bounds: []float64{3563.0, 4421.0, 7211.0, 9675.0},
				Rates:  []float64{0.96, 1.03, 0.87, 1.0},
			},
			&MinimumAdaptiveAppointmentRollupAdjuster{Minimum: 37.6},
			&RoundingAdaptiveAppointmentRollupAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 24519.0,
	}
}

// AdaptiveAppointmentRollupReport totals of adaptive appointment rollups by label.
type AdaptiveAppointmentRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveAppointmentRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveAppointmentRollupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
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

func BuildAdaptiveAppointmentRollupReport(title string, items []*AdaptiveAppointmentRollup, clockValue clock.Clock) *AdaptiveAppointmentRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &AdaptiveAppointmentRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveAppointmentRollupService moves adaptive appointment rollups through their life cycle and keeps a
// journal of what it did.
type AdaptiveAppointmentRollupService struct {
	Store     AdaptiveAppointmentRollupStore
	Validator *AdaptiveAppointmentRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveAppointmentRollupEngine
}

func (a *AdaptiveAppointmentRollupService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveAppointmentRollupService) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive appointment rollup %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveAppointmentRollupStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AdaptiveAppointmentRollupService) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive appointment rollup %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveAppointmentRollupStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AdaptiveAppointmentRollupService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive appointment rollup %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveAppointmentRollupService) Audit(cutoff int) int {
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

func NewAdaptiveAppointmentRollupService(store AdaptiveAppointmentRollupStore, clockValue clock.Clock) *AdaptiveAppointmentRollupService {
	return &AdaptiveAppointmentRollupService{
		Store:     store,
		Validator: DefaultAdaptiveAppointmentRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveAppointmentRollupEngine(),
	}
}

func AdaptiveAppointmentRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func AdaptiveAppointmentRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MergeAdaptiveAppointmentRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
