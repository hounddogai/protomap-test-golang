package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunSummaryStatus where a forecast run summary is in its life cycle.
type ForecastRunSummaryStatus string

const (
	ForecastRunSummaryStatusNew     ForecastRunSummaryStatus = "new"
	ForecastRunSummaryStatusQueued  ForecastRunSummaryStatus = "queued"
	ForecastRunSummaryStatusRunning ForecastRunSummaryStatus = "running"
	ForecastRunSummaryStatusDone    ForecastRunSummaryStatus = "done"
	ForecastRunSummaryStatusFailed  ForecastRunSummaryStatus = "failed"
)

// ForecastRunSummary is one forecast run summary, with what the planners need to act on it.
type ForecastRunSummary struct {
	Code         string
	Name         string
	GraceDays    int
	Amount       float64
	ReorderPoint int
	FloorValue   float64
	StoreID      string
	ExpiresAt    int
	Status       ForecastRunSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunSummary) IsTerminal() bool {
	switch f.Status {
	case ForecastRunSummaryStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunSummary) CanMoveTo(next ForecastRunSummaryStatus) bool {
	switch f.Status {
	case ForecastRunSummaryStatusNew:
		return next == ForecastRunSummaryStatusQueued || next == ForecastRunSummaryStatusFailed
	case ForecastRunSummaryStatusQueued:
		switch next {
		case ForecastRunSummaryStatusRunning:
			return true
		}
		return false
	case ForecastRunSummaryStatusRunning:
		return next == ForecastRunSummaryStatusDone || next == ForecastRunSummaryStatusFailed
	case ForecastRunSummaryStatusDone:
		return next == ForecastRunSummaryStatusFailed
	}
	return false
}

func (f *ForecastRunSummary) MoveTo(next ForecastRunSummaryStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run summary %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunSummary) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *ForecastRunSummary) EffectiveExposure() float64 {
	return math.Round((f.Amount+float64(f.ExpiresAt))*100) / 100
}

func (f *ForecastRunSummary) Copy() *ForecastRunSummary {
	return &ForecastRunSummary{
		Code:         f.Code,
		Name:         f.Name,
		GraceDays:    f.GraceDays,
		Amount:       f.Amount,
		ReorderPoint: f.ReorderPoint,
		FloorValue:   f.FloorValue,
		StoreID:      f.StoreID,
		ExpiresAt:    f.ExpiresAt,
		Status:       f.Status,
	}
}

func (f *ForecastRunSummary) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunSummary starts a forecast run summary in status new.
func NewForecastRunSummary(code string, name string) *ForecastRunSummary {
	return &ForecastRunSummary{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Amount:       0.0,
		ReorderPoint: 0,
		FloorValue:   0.0,
		StoreID:      "",
		ExpiresAt:    0,
		Status:       ForecastRunSummaryStatusNew,
	}
}

// ForecastRunSummaryRule is a rule a forecast run summary must pass. Check returns its problems, or none.
type ForecastRunSummaryRule interface {
	Check(item *ForecastRunSummary) []string
}

type ForecastRunSummaryCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunSummaryRule = (*ForecastRunSummaryCodePrefixRule)(nil)

func (f *ForecastRunSummaryCodePrefixRule) Check(item *ForecastRunSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunSummaryFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunSummaryRule = (*ForecastRunSummaryFloorValueRangeRule)(nil)

func (f *ForecastRunSummaryFloorValueRangeRule) Check(item *ForecastRunSummary) []string {
	value := item.FloorValue
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunSummaryAllowedStoreIDRule struct {
	Allowed []string
}

var _ ForecastRunSummaryRule = (*ForecastRunSummaryAllowedStoreIDRule)(nil)

func (f *ForecastRunSummaryAllowedStoreIDRule) Check(item *ForecastRunSummary) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is too long", item.StoreID)}
	}
	return []string{}
}

type ForecastRunSummaryReorderPointRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunSummaryRule = (*ForecastRunSummaryReorderPointRangeRule)(nil)

func (f *ForecastRunSummaryReorderPointRangeRule) Check(item *ForecastRunSummary) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunSummaryRequiredNameRule struct {
	Message string
}

var _ ForecastRunSummaryRule = (*ForecastRunSummaryRequiredNameRule)(nil)

func (f *ForecastRunSummaryRequiredNameRule) Check(item *ForecastRunSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// ForecastRunSummaryValidator runs every rule of a forecast run summary.
type ForecastRunSummaryValidator struct {
	Rules []ForecastRunSummaryRule
}

func (f *ForecastRunSummaryValidator) Validate(item *ForecastRunSummary) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunSummaryValidator) RequireValid(item *ForecastRunSummary) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunSummaryValidator) ValidateAll(items []*ForecastRunSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunSummaryValidator() *ForecastRunSummaryValidator {
	return &ForecastRunSummaryValidator{
		Rules: []ForecastRunSummaryRule{
			&ForecastRunSummaryCodePrefixRule{Prefix: "REF"},
			&ForecastRunSummaryFloorValueRangeRule{Min: 4.0, Max: 4507.6},
			&ForecastRunSummaryAllowedStoreIDRule{Allowed: []string{"capped", "global"}},
			&ForecastRunSummaryReorderPointRangeRule{Min: 1000, Max: 3600},
			&ForecastRunSummaryRequiredNameRule{Message: "forecast run summary needs an entry"},
		},
	}
}

// ForecastRunSummaryStore keeps forecast run summaries by code.
type ForecastRunSummaryStore interface {
	Find(code string) (*ForecastRunSummary, bool)
	Save(item *ForecastRunSummary)
	Remove(code string) bool
	List() []*ForecastRunSummary
}

// MemoryForecastRunSummaryStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunSummaryStore struct {
	Items map[string]*ForecastRunSummary
	Order []string
}

var _ ForecastRunSummaryStore = (*MemoryForecastRunSummaryStore)(nil)

func (m *MemoryForecastRunSummaryStore) Find(code string) (*ForecastRunSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunSummaryStore) Save(item *ForecastRunSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunSummaryStore) Remove(code string) bool {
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

func (m *MemoryForecastRunSummaryStore) List() []*ForecastRunSummary {
	out := []*ForecastRunSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunSummaryStore() ForecastRunSummaryStore {
	return &MemoryForecastRunSummaryStore{Items: map[string]*ForecastRunSummary{}, Order: []string{}}
}

// CachedForecastRunSummaryStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunSummaryStore struct {
	Inner  ForecastRunSummaryStore
	Cache  *cache.TTLCache[*ForecastRunSummary]
	Hits   int
	Misses int
}

var _ ForecastRunSummaryStore = (*CachedForecastRunSummaryStore)(nil)

func (c *CachedForecastRunSummaryStore) Find(code string) (*ForecastRunSummary, bool) {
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

func (c *CachedForecastRunSummaryStore) Save(item *ForecastRunSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunSummaryStore) List() []*ForecastRunSummary {
	return c.Inner.List()
}

func NewCachedForecastRunSummaryStore(inner ForecastRunSummaryStore, ttl int, clockValue clock.Clock) ForecastRunSummaryStore {
	return &CachedForecastRunSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunSummaryQuery selects forecast run summaries. Empty fields match all.
type ForecastRunSummaryQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (f *ForecastRunSummaryQuery) Matches(item *ForecastRunSummary) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.ReorderPoint < f.MinReorderPoint {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunSummaryQuery) Apply(items []*ForecastRunSummary) []*ForecastRunSummary {
	matched := collections.Filter(items, func(candidate *ForecastRunSummary) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunSummaries(store ForecastRunSummaryStore, query *ForecastRunSummaryQuery) []*ForecastRunSummary {
	return query.Apply(store.List())
}

// ForecastRunSummaryFactor is one step of the forecast run summary calculation.
type ForecastRunSummaryFactor interface {
	Describe() string
	Adjust(item *ForecastRunSummary, value float64) float64
}

type CapForecastRunSummaryAdjuster struct {
	Cap float64
}

var _ ForecastRunSummaryFactor = (*CapForecastRunSummaryAdjuster)(nil)

func (c *CapForecastRunSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunSummaryAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	return min(value, c.Cap)
}

type NameForecastRunSummaryAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunSummaryFactor = (*NameForecastRunSummaryAdjuster)(nil)

func (n *NameForecastRunSummaryAdjuster) Describe() string {
	return "by name"
}

func (n *NameForecastRunSummaryAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedForecastRunSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunSummaryFactor = (*FlaggedForecastRunSummaryAdjuster)(nil)

func (f *FlaggedForecastRunSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunSummaryAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredForecastRunSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunSummaryFactor = (*TieredForecastRunSummaryAdjuster)(nil)

func (tfrsa *TieredForecastRunSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrsa.Bounds))
}

func (tfrsa *TieredForecastRunSummaryAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	for index := range len(tfrsa.Bounds) {
		if value <= tfrsa.Bounds[index] && index < len(tfrsa.Rates) {
			return value * tfrsa.Rates[index]
		}
	}
	return value
}

type ForecastRunSummaryReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunSummaryFactor = (*ForecastRunSummaryReorderPointOffsetAdjuster)(nil)

func (f *ForecastRunSummaryReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", f.Weight)
}

func (f *ForecastRunSummaryReorderPointOffsetAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	return value + float64(item.ReorderPoint)*f.Weight
}

type MinimumForecastRunSummaryAdjuster struct {
	Minimum float64
}

var _ ForecastRunSummaryFactor = (*MinimumForecastRunSummaryAdjuster)(nil)

func (m *MinimumForecastRunSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunSummaryAdjuster) Adjust(item *ForecastRunSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ForecastRunSummaryEngine runs the forecast run summary steps in order and keeps a trace of each.
type ForecastRunSummaryEngine struct {
	Steps   []ForecastRunSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunSummaryEngine) Price(item *ForecastRunSummary) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunSummaryEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunSummaryEngine) EvaluateAll(items []*ForecastRunSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultForecastRunSummaryEngine(flagsValue *flags.Registry) *ForecastRunSummaryEngine {
	return &ForecastRunSummaryEngine{
		Steps: []ForecastRunSummaryFactor{
			&CapForecastRunSummaryAdjuster{Cap: 580.0},
			&NameForecastRunSummaryAdjuster{Factors: map[string]float64{"north": 1.16}},
			&FlaggedForecastRunSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-summary-weighted",
				Percent: 1.8,
			},
			&TieredForecastRunSummaryAdjuster{
				Bounds: []float64{1076.0, 2960.0, 6613.0, 9897.0},
				Rates:  []float64{0.83, 0.86, 1.05, 1.09},
			},
			&ForecastRunSummaryReorderPointOffsetAdjuster{Weight: 1.67},
			&MinimumForecastRunSummaryAdjuster{Minimum: 18.9},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 85421.6,
	}
}

// ForecastRunSummaryView how screens and exports show a forecast run summary.
type ForecastRunSummaryView struct {
	Code           string
	Name           string
	GraceDays      string
	AmountText     string
	ReorderPoint   string
	FloorValueText string
	StoreID        string
	ExpiresAt      string
	StatusLabel    string
}

func ToForecastRunSummaryView(item *ForecastRunSummary) *ForecastRunSummaryView {
	return &ForecastRunSummaryView{
		Code:           item.Code,
		Name:           item.Name,
		GraceDays:      strconv.Itoa(item.GraceDays),
		AmountText:     strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StoreID:        text.Truncate(item.StoreID, 64),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunSummaryViews(items []*ForecastRunSummary) []*ForecastRunSummaryView {
	views := []*ForecastRunSummaryView{}
	for _, item := range items {
		views = append(views, ToForecastRunSummaryView(item))
	}
	return views
}

func SumForecastRunSummaryView(view *ForecastRunSummaryView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedGraceDays) + parsedAmount + float64(parsedReorderPoint), nil
}

// ForecastRunSummaryReport totals of forecast run summaries by name.
type ForecastRunSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunSummaryReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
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

func BuildForecastRunSummaryReport(title string, items []*ForecastRunSummary, clockValue clock.Clock) *ForecastRunSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &ForecastRunSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunSummaryService moves forecast run summaries through their life cycle and keeps a journal of what
// it did.
type ForecastRunSummaryService struct {
	Store     ForecastRunSummaryStore
	Validator *ForecastRunSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunSummaryEngine
}

func (f *ForecastRunSummaryService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunSummaryService) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run summary %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunSummaryStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *ForecastRunSummaryService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run summary %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunSummaryStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *ForecastRunSummaryService) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run summary %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunSummaryService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewForecastRunSummaryService(store ForecastRunSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *ForecastRunSummaryService {
	return &ForecastRunSummaryService{
		Store:     store,
		Validator: DefaultForecastRunSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunSummaryEngine(flagsValue),
	}
}

func MergeForecastRunSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ForecastRunSummaryBudgetFit counts how many amounts fit in a budget of 14281.0, in order.
func ForecastRunSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14281.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
