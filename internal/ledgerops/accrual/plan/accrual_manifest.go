package plan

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

// AccrualManifestStatus where a accrual manifest is in its life cycle.
type AccrualManifestStatus string

const (
	AccrualManifestStatusProposed  AccrualManifestStatus = "proposed"
	AccrualManifestStatusApproved  AccrualManifestStatus = "approved"
	AccrualManifestStatusRejected  AccrualManifestStatus = "rejected"
	AccrualManifestStatusWithdrawn AccrualManifestStatus = "withdrawn"
)

// AccrualManifest is a accrual manifest. Its code is unique within a tenant.
type AccrualManifest struct {
	Code            string
	Label           string
	Brand           string
	DurationMinutes int
	WindowDays      int
	Margin          float64
	Retries         int
	ShelfCode       string
	Active          bool
	Status          AccrualManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualManifest) IsTerminal() bool {
	switch a.Status {
	case AccrualManifestStatusWithdrawn:
		return true
	}
	return false
}

func (a *AccrualManifest) CanMoveTo(next AccrualManifestStatus) bool {
	switch a.Status {
	case AccrualManifestStatusProposed:
		switch next {
		case AccrualManifestStatusApproved, AccrualManifestStatusWithdrawn:
			return true
		}
		return false
	case AccrualManifestStatusApproved:
		return next == AccrualManifestStatusWithdrawn
	case AccrualManifestStatusRejected:
		return next == AccrualManifestStatusWithdrawn
	}
	return false
}

func (a *AccrualManifest) MoveTo(next AccrualManifestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual manifest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual manifest", a.Code)
}

func (a *AccrualManifest) WeightedValue() float64 {
	return math.Round(float64(a.DurationMinutes)*a.Margin*100) / 100
}

func (a *AccrualManifest) Copy() *AccrualManifest {
	return &AccrualManifest{
		Code:            a.Code,
		Label:           a.Label,
		Brand:           a.Brand,
		DurationMinutes: a.DurationMinutes,
		WindowDays:      a.WindowDays,
		Margin:          a.Margin,
		Retries:         a.Retries,
		ShelfCode:       a.ShelfCode,
		Active:          a.Active,
		Status:          a.Status,
	}
}

func (a *AccrualManifest) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualManifest starts a accrual manifest in status proposed.
func NewAccrualManifest(code string, label string) *AccrualManifest {
	return &AccrualManifest{
		Code:            code,
		Label:           label,
		Brand:           "",
		DurationMinutes: 0,
		WindowDays:      0,
		Margin:          0.0,
		Retries:         0,
		ShelfCode:       "",
		Active:          false,
		Status:          AccrualManifestStatusProposed,
	}
}

// AccrualManifestRule is a rule a accrual manifest must pass. Check returns its problems, or none.
type AccrualManifestRule interface {
	Check(item *AccrualManifest) []string
}

type AccrualManifestMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualManifestRule = (*AccrualManifestMarginRangeRule)(nil)

func (a *AccrualManifestMarginRangeRule) Check(item *AccrualManifest) []string {
	value := item.Margin
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualManifestRequiredCodeRule struct {
	Message string
}

var _ AccrualManifestRule = (*AccrualManifestRequiredCodeRule)(nil)

func (a *AccrualManifestRequiredCodeRule) Check(item *AccrualManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualManifestLabelLengthRule struct {
	MaxLength int
}

var _ AccrualManifestRule = (*AccrualManifestLabelLengthRule)(nil)

func (a *AccrualManifestLabelLengthRule) Check(item *AccrualManifest) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualManifestValidator runs every rule of a accrual manifest.
type AccrualManifestValidator struct {
	Rules []AccrualManifestRule
}

func (a *AccrualManifestValidator) Validate(item *AccrualManifest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualManifestValidator) RequireValid(item *AccrualManifest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualManifestValidator) ValidateAll(items []*AccrualManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualManifestValidator() *AccrualManifestValidator {
	return &AccrualManifestValidator{
		Rules: []AccrualManifestRule{
			&AccrualManifestMarginRangeRule{Min: 0.5, Max: 1947.1},
			&AccrualManifestRequiredCodeRule{Message: "accrual manifest needs this field"},
			&AccrualManifestLabelLengthRule{MaxLength: 1000},
		},
	}
}

// AccrualManifestStore keeps accrual manifests by code.
type AccrualManifestStore interface {
	Find(code string) (*AccrualManifest, bool)
	Save(item *AccrualManifest)
	Remove(code string) bool
	List() []*AccrualManifest
}

// MemoryAccrualManifestStore keeps records in memory, in the order they were first saved.
type MemoryAccrualManifestStore struct {
	Items map[string]*AccrualManifest
	Order []string
}

var _ AccrualManifestStore = (*MemoryAccrualManifestStore)(nil)

func (m *MemoryAccrualManifestStore) Find(code string) (*AccrualManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualManifestStore) Save(item *AccrualManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualManifestStore) Remove(code string) bool {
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

func (m *MemoryAccrualManifestStore) List() []*AccrualManifest {
	out := []*AccrualManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualManifestStore() AccrualManifestStore {
	return &MemoryAccrualManifestStore{Items: map[string]*AccrualManifest{}, Order: []string{}}
}

// CachedAccrualManifestStore serves reads from a short-lived cache in front of another store.
type CachedAccrualManifestStore struct {
	Inner  AccrualManifestStore
	Cache  *cache.TTLCache[*AccrualManifest]
	Hits   int
	Misses int
}

var _ AccrualManifestStore = (*CachedAccrualManifestStore)(nil)

func (c *CachedAccrualManifestStore) Find(code string) (*AccrualManifest, bool) {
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

func (c *CachedAccrualManifestStore) Save(item *AccrualManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualManifestStore) List() []*AccrualManifest {
	return c.Inner.List()
}

func NewCachedAccrualManifestStore(inner AccrualManifestStore, ttl int, clockValue clock.Clock) AccrualManifestStore {
	return &CachedAccrualManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualManifestQuery selects accrual manifests. Empty fields match all.
type AccrualManifestQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (a *AccrualManifestQuery) Matches(item *AccrualManifest) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Margin < a.MinMargin {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualManifestQuery) Apply(items []*AccrualManifest) []*AccrualManifest {
	matched := collections.Filter(items, func(candidate *AccrualManifest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualManifests(store AccrualManifestStore, query *AccrualManifestQuery) []*AccrualManifest {
	return query.Apply(store.List())
}

// AccrualManifestAdjuster is one step of the accrual manifest calculation.
type AccrualManifestAdjuster interface {
	Describe() string
	Adjust(item *AccrualManifest, value float64) float64
}

type RoundingAccrualManifestAdjuster struct {
	Step float64
}

var _ AccrualManifestAdjuster = (*RoundingAccrualManifestAdjuster)(nil)

func (r *RoundingAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualManifestAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentAccrualManifestAdjuster struct {
	Percent float64
}

var _ AccrualManifestAdjuster = (*PercentAccrualManifestAdjuster)(nil)

func (p *PercentAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualManifestAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAccrualManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualManifestAdjuster = (*TieredAccrualManifestAdjuster)(nil)

func (tama *TieredAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tama.Bounds))
}

func (tama *TieredAccrualManifestAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	for index := range len(tama.Bounds) {
		if value <= tama.Bounds[index] && index < len(tama.Rates) {
			return value * tama.Rates[index]
		}
	}
	return value
}

type CapAccrualManifestAdjuster struct {
	Cap float64
}

var _ AccrualManifestAdjuster = (*CapAccrualManifestAdjuster)(nil)

func (c *CapAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualManifestAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAccrualManifestAdjuster struct {
	Minimum float64
}

var _ AccrualManifestAdjuster = (*MinimumAccrualManifestAdjuster)(nil)

func (m *MinimumAccrualManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualManifestAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type AccrualManifestMarginOffsetAdjuster struct {
	Weight float64
}

var _ AccrualManifestAdjuster = (*AccrualManifestMarginOffsetAdjuster)(nil)

func (a *AccrualManifestMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", a.Weight)
}

func (a *AccrualManifestMarginOffsetAdjuster) Adjust(item *AccrualManifest, value float64) float64 {
	return value + item.Margin*a.Weight
}

// AccrualManifestEngine runs the accrual manifest steps in order and keeps a trace of each.
type AccrualManifestEngine struct {
	Steps   []AccrualManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualManifestEngine) Compute(item *AccrualManifest) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualManifestEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualManifestEngine) EvaluateAll(items []*AccrualManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualManifestEngine() *AccrualManifestEngine {
	return &AccrualManifestEngine{
		Steps: []AccrualManifestAdjuster{
			&RoundingAccrualManifestAdjuster{Step: 0.5},
			&PercentAccrualManifestAdjuster{Percent: -22.9},
			&TieredAccrualManifestAdjuster{Bounds: []float64{2061.0, 2580.0}, Rates: []float64{0.85, 1.07}},
			&CapAccrualManifestAdjuster{Cap: 19015.0},
			&MinimumAccrualManifestAdjuster{Minimum: 20.8},
			&AccrualManifestMarginOffsetAdjuster{Weight: 0.81},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 44743.6,
	}
}

// AccrualManifestReport totals of accrual manifests by label.
type AccrualManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualManifestReport) Render() string {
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

func BuildAccrualManifestReport(title string, items []*AccrualManifest, clockValue clock.Clock) *AccrualManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &AccrualManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualManifestDesk moves accrual manifests through their life cycle and keeps a journal of what it did.
type AccrualManifestDesk struct {
	Store     AccrualManifestStore
	Validator *AccrualManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualManifestEngine
}

func (a *AccrualManifestDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualManifestDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual manifest %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualManifestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AccrualManifestDesk) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual manifest %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualManifestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AccrualManifestDesk) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual manifest %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualManifestDesk) Scan(cutoff int) int {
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

func NewAccrualManifestDesk(store AccrualManifestStore, clockValue clock.Clock) *AccrualManifestDesk {
	return &AccrualManifestDesk{
		Store:     store,
		Validator: DefaultAccrualManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualManifestEngine(),
	}
}

// ClassifyAccrualManifest names the band a accrual manifest score falls in.
func ClassifyAccrualManifest(score float64) string {
	if score < 36.9 {
		return "critical"
	}
	if score < 63.1 {
		return "elevated"
	}
	if score < 87.7 {
		return "ok"
	}
	return "medium"
}

func MergeAccrualManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AccrualManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
