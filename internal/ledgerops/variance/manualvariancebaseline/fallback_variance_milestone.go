package manualvariancebaseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackVarianceMilestoneStatus where a fallback variance milestone is in its life cycle.
type FallbackVarianceMilestoneStatus string

const (
	FallbackVarianceMilestoneStatusRequested FallbackVarianceMilestoneStatus = "requested"
	FallbackVarianceMilestoneStatusGranted   FallbackVarianceMilestoneStatus = "granted"
	FallbackVarianceMilestoneStatusRevoked   FallbackVarianceMilestoneStatus = "revoked"
	FallbackVarianceMilestoneStatusExpired   FallbackVarianceMilestoneStatus = "expired"
)

// FallbackVarianceMilestone is a fallback variance milestone as the variance team keeps it.
type FallbackVarianceMilestone struct {
	Code         string
	Label        string
	Timezone     string
	Country      string
	ContactEmail string
	FloorValue   float64
	Rate         float64
	SKU          string
	UpdatedAt    int
	Sequence     int
	Capacity     int
	Status       FallbackVarianceMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackVarianceMilestone) IsTerminal() bool {
	switch f.Status {
	case FallbackVarianceMilestoneStatusExpired:
		return true
	}
	return false
}

func (f *FallbackVarianceMilestone) CanMoveTo(next FallbackVarianceMilestoneStatus) bool {
	switch f.Status {
	case FallbackVarianceMilestoneStatusRequested:
		return next == FallbackVarianceMilestoneStatusGranted
	case FallbackVarianceMilestoneStatusGranted:
		return next == FallbackVarianceMilestoneStatusRevoked || next == FallbackVarianceMilestoneStatusExpired
	case FallbackVarianceMilestoneStatusRevoked:
		return next == FallbackVarianceMilestoneStatusExpired
	}
	return false
}

func (f *FallbackVarianceMilestone) MoveTo(next FallbackVarianceMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback variance milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackVarianceMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FallbackVarianceMilestone) ProjectedTotal() float64 {
	return math.Round((float64(f.Capacity)-f.FloorValue)*100) / 100
}

func (f *FallbackVarianceMilestone) Copy() *FallbackVarianceMilestone {
	return &FallbackVarianceMilestone{
		Code:         f.Code,
		Label:        f.Label,
		Timezone:     f.Timezone,
		Country:      f.Country,
		ContactEmail: f.ContactEmail,
		FloorValue:   f.FloorValue,
		Rate:         f.Rate,
		SKU:          f.SKU,
		UpdatedAt:    f.UpdatedAt,
		Sequence:     f.Sequence,
		Capacity:     f.Capacity,
		Status:       f.Status,
	}
}

func (f *FallbackVarianceMilestone) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackVarianceMilestone starts a fallback variance milestone in status requested.
func NewFallbackVarianceMilestone(code string, label string) *FallbackVarianceMilestone {
	return &FallbackVarianceMilestone{
		Code:         code,
		Label:        label,
		Timezone:     "",
		Country:      "",
		ContactEmail: "",
		FloorValue:   0.0,
		Rate:         0.0,
		SKU:          "",
		UpdatedAt:    0,
		Sequence:     0,
		Capacity:     0,
		Status:       FallbackVarianceMilestoneStatusRequested,
	}
}

// FallbackVarianceMilestoneRule is a rule a fallback variance milestone must pass. Check returns its
// problems, or none.
type FallbackVarianceMilestoneRule interface {
	Check(item *FallbackVarianceMilestone) []string
}

type FallbackVarianceMilestoneFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneFloorValueRangeRule)(nil)

func (f *FallbackVarianceMilestoneFloorValueRangeRule) Check(item *FallbackVarianceMilestone) []string {
	value := item.FloorValue
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackVarianceMilestoneRequiredCountryRule struct {
	Message string
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneRequiredCountryRule)(nil)

func (f *FallbackVarianceMilestoneRequiredCountryRule) Check(item *FallbackVarianceMilestone) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackVarianceMilestoneSequenceRangeRule struct {
	Min int
	Max int
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneSequenceRangeRule)(nil)

func (f *FallbackVarianceMilestoneSequenceRangeRule) Check(item *FallbackVarianceMilestone) []string {
	value := item.Sequence
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackVarianceMilestoneTimezoneLengthRule struct {
	MaxLength int
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneTimezoneLengthRule)(nil)

func (f *FallbackVarianceMilestoneTimezoneLengthRule) Check(item *FallbackVarianceMilestone) []string {
	size := len(item.Timezone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackVarianceMilestoneCountryLengthRule struct {
	MaxLength int
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneCountryLengthRule)(nil)

func (f *FallbackVarianceMilestoneCountryLengthRule) Check(item *FallbackVarianceMilestone) []string {
	size := len(item.Country)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackVarianceMilestoneRequiredCodeRule struct {
	Message string
}

var _ FallbackVarianceMilestoneRule = (*FallbackVarianceMilestoneRequiredCodeRule)(nil)

func (f *FallbackVarianceMilestoneRequiredCodeRule) Check(item *FallbackVarianceMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackVarianceMilestoneValidator runs every rule of a fallback variance milestone.
type FallbackVarianceMilestoneValidator struct {
	Rules []FallbackVarianceMilestoneRule
}

func (f *FallbackVarianceMilestoneValidator) Validate(item *FallbackVarianceMilestone) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackVarianceMilestoneValidator) RequireValid(item *FallbackVarianceMilestone) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackVarianceMilestoneValidator) ValidateAll(items []*FallbackVarianceMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackVarianceMilestoneValidator() *FallbackVarianceMilestoneValidator {
	return &FallbackVarianceMilestoneValidator{
		Rules: []FallbackVarianceMilestoneRule{
			&FallbackVarianceMilestoneFloorValueRangeRule{Min: 7.7, Max: 3831.1},
			&FallbackVarianceMilestoneRequiredCountryRule{Message: "fallback variance milestone needs an entry"},
			&FallbackVarianceMilestoneSequenceRangeRule{Min: 120, Max: 86400},
			&FallbackVarianceMilestoneTimezoneLengthRule{MaxLength: 32},
			&FallbackVarianceMilestoneCountryLengthRule{MaxLength: 120},
			&FallbackVarianceMilestoneRequiredCodeRule{Message: "fallback variance milestone needs an entry"},
		},
	}
}

// FallbackVarianceMilestoneStore keeps fallback variance milestones by code.
type FallbackVarianceMilestoneStore interface {
	Find(code string) (*FallbackVarianceMilestone, bool)
	Save(item *FallbackVarianceMilestone)
	Remove(code string) bool
	List() []*FallbackVarianceMilestone
}

// MemoryFallbackVarianceMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFallbackVarianceMilestoneStore struct {
	Items map[string]*FallbackVarianceMilestone
	Order []string
}

var _ FallbackVarianceMilestoneStore = (*MemoryFallbackVarianceMilestoneStore)(nil)

func (m *MemoryFallbackVarianceMilestoneStore) Find(code string) (*FallbackVarianceMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackVarianceMilestoneStore) Save(item *FallbackVarianceMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackVarianceMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFallbackVarianceMilestoneStore) List() []*FallbackVarianceMilestone {
	out := []*FallbackVarianceMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackVarianceMilestoneStore() FallbackVarianceMilestoneStore {
	return &MemoryFallbackVarianceMilestoneStore{
		Items: map[string]*FallbackVarianceMilestone{},
		Order: []string{},
	}
}

// CachedFallbackVarianceMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFallbackVarianceMilestoneStore struct {
	Inner  FallbackVarianceMilestoneStore
	Cache  *cache.TTLCache[*FallbackVarianceMilestone]
	Hits   int
	Misses int
}

var _ FallbackVarianceMilestoneStore = (*CachedFallbackVarianceMilestoneStore)(nil)

func (c *CachedFallbackVarianceMilestoneStore) Find(code string) (*FallbackVarianceMilestone, bool) {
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

func (c *CachedFallbackVarianceMilestoneStore) Save(item *FallbackVarianceMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackVarianceMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackVarianceMilestoneStore) List() []*FallbackVarianceMilestone {
	return c.Inner.List()
}

func NewCachedFallbackVarianceMilestoneStore(inner FallbackVarianceMilestoneStore, ttl int, clockValue clock.Clock) FallbackVarianceMilestoneStore {
	return &CachedFallbackVarianceMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackVarianceMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackVarianceMilestoneQuery selects fallback variance milestones. Empty fields match all.
type FallbackVarianceMilestoneQuery struct {
	Country     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *FallbackVarianceMilestoneQuery) Matches(item *FallbackVarianceMilestone) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackVarianceMilestoneQuery) Apply(items []*FallbackVarianceMilestone) []*FallbackVarianceMilestone {
	matched := collections.Filter(items, func(candidate *FallbackVarianceMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackVarianceMilestones(store FallbackVarianceMilestoneStore, query *FallbackVarianceMilestoneQuery) []*FallbackVarianceMilestone {
	return query.Apply(store.List())
}

// FallbackVarianceMilestoneStep is one step of the fallback variance milestone calculation.
type FallbackVarianceMilestoneStep interface {
	Describe() string
	Adjust(item *FallbackVarianceMilestone, value float64) float64
}

type FlaggedFallbackVarianceMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackVarianceMilestoneStep = (*FlaggedFallbackVarianceMilestoneAdjuster)(nil)

func (f *FlaggedFallbackVarianceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackVarianceMilestoneAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumFallbackVarianceMilestoneAdjuster struct {
	Minimum float64
}

var _ FallbackVarianceMilestoneStep = (*MinimumFallbackVarianceMilestoneAdjuster)(nil)

func (m *MinimumFallbackVarianceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackVarianceMilestoneAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredFallbackVarianceMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackVarianceMilestoneStep = (*TieredFallbackVarianceMilestoneAdjuster)(nil)

func (tfvma *TieredFallbackVarianceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfvma.Bounds))
}

func (tfvma *TieredFallbackVarianceMilestoneAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	for index := range len(tfvma.Bounds) {
		if value <= tfvma.Bounds[index] && index < len(tfvma.Rates) {
			return value * tfvma.Rates[index]
		}
	}
	return value
}

type RoundingFallbackVarianceMilestoneAdjuster struct {
	Step float64
}

var _ FallbackVarianceMilestoneStep = (*RoundingFallbackVarianceMilestoneAdjuster)(nil)

func (r *RoundingFallbackVarianceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackVarianceMilestoneAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFallbackVarianceMilestoneAdjuster struct {
	Cap float64
}

var _ FallbackVarianceMilestoneStep = (*CapFallbackVarianceMilestoneAdjuster)(nil)

func (c *CapFallbackVarianceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackVarianceMilestoneAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type FallbackVarianceMilestoneSequenceOffsetAdjuster struct {
	Weight float64
}

var _ FallbackVarianceMilestoneStep = (*FallbackVarianceMilestoneSequenceOffsetAdjuster)(nil)

func (f *FallbackVarianceMilestoneSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", f.Weight)
}

func (f *FallbackVarianceMilestoneSequenceOffsetAdjuster) Adjust(item *FallbackVarianceMilestone, value float64) float64 {
	return value + float64(item.Sequence)*f.Weight
}

// FallbackVarianceMilestoneEngine runs the fallback variance milestone steps in order and keeps a trace of
// each.
type FallbackVarianceMilestoneEngine struct {
	Steps   []FallbackVarianceMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackVarianceMilestoneEngine) Price(item *FallbackVarianceMilestone) float64 {
	current := item.ProjectedTotal()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackVarianceMilestoneEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackVarianceMilestoneEngine) EvaluateAll(items []*FallbackVarianceMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackVarianceMilestoneEngine(flagsValue *flags.Registry) *FallbackVarianceMilestoneEngine {
	return &FallbackVarianceMilestoneEngine{
		Steps: []FallbackVarianceMilestoneStep{
			&FlaggedFallbackVarianceMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-variance-milestone-tiered",
				Percent: -0.4,
			},
			&MinimumFallbackVarianceMilestoneAdjuster{Minimum: 43.5},
			&TieredFallbackVarianceMilestoneAdjuster{
				Bounds: []float64{2543.0, 7189.0, 8715.0, 9523.0},
				Rates:  []float64{1.12, 0.85, 1.1, 0.93},
			},
			&RoundingFallbackVarianceMilestoneAdjuster{Step: 0.05},
			&CapFallbackVarianceMilestoneAdjuster{Cap: 44830.0},
			&FallbackVarianceMilestoneSequenceOffsetAdjuster{Weight: 1.63},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 93274.3,
	}
}

// FallbackVarianceMilestoneView how screens and exports show a fallback variance milestone.
type FallbackVarianceMilestoneView struct {
	Code         string
	Label        string
	Timezone     string
	Country      string
	ContactEmail string
	FloorValue   string
	RateText     string
	SKU          string
	UpdatedAt    string
	SequenceText string
	Capacity     string
	StatusLabel  string
}

func ToFallbackVarianceMilestoneView(item *FallbackVarianceMilestone) *FallbackVarianceMilestoneView {
	return &FallbackVarianceMilestoneView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		Timezone:     item.Timezone,
		Country:      item.Country,
		ContactEmail: text.Truncate(item.ContactEmail, 40),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		SKU:          item.SKU,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		SequenceText: strconv.Itoa(item.Sequence),
		Capacity:     strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackVarianceMilestoneViews(items []*FallbackVarianceMilestone) []*FallbackVarianceMilestoneView {
	views := []*FallbackVarianceMilestoneView{}
	for _, item := range items {
		views = append(views, ToFallbackVarianceMilestoneView(item))
	}
	return views
}

func SumFallbackVarianceMilestoneView(view *FallbackVarianceMilestoneView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedFloorValue + parsedRate + float64(parsedUpdatedAt), nil
}

// FallbackVarianceMilestoneReport totals of fallback variance milestones by country.
type FallbackVarianceMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackVarianceMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackVarianceMilestoneReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackVarianceMilestoneReport(title string, items []*FallbackVarianceMilestone, clockValue clock.Clock) *FallbackVarianceMilestoneReport {
	groups := collections.GroupBy(items, func(entry *FallbackVarianceMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackVarianceMilestone) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackVarianceMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackVarianceMilestoneManager moves fallback variance milestones through their life cycle and keeps a
// journal of what it did.
type FallbackVarianceMilestoneManager struct {
	Store     FallbackVarianceMilestoneStore
	Validator *FallbackVarianceMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackVarianceMilestoneEngine
}

func (f *FallbackVarianceMilestoneManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackVarianceMilestoneManager) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback variance milestone %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackVarianceMilestoneStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FallbackVarianceMilestoneManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback variance milestone %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackVarianceMilestoneStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FallbackVarianceMilestoneManager) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback variance milestone %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackVarianceMilestoneManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackVarianceMilestoneManager(store FallbackVarianceMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackVarianceMilestoneManager {
	return &FallbackVarianceMilestoneManager{
		Store:     store,
		Validator: DefaultFallbackVarianceMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackVarianceMilestoneEngine(flagsValue),
	}
}

func MergeFallbackVarianceMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackVarianceMilestoneBudgetFit counts how many amounts fit in a budget of 99146.0, in order.
func FallbackVarianceMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99146.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackVarianceMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFallbackVarianceMilestone runs the default retry policy against a probe that succeeds late.
func ProbeFallbackVarianceMilestone() int {
	policy := retry.DefaultPolicy("fallback-variance-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
