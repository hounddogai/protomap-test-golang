package assignment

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

// ChargebackForecastStatus where a chargeback forecast is in its life cycle.
type ChargebackForecastStatus string

const (
	ChargebackForecastStatusCreated   ChargebackForecastStatus = "created"
	ChargebackForecastStatusValidated ChargebackForecastStatus = "validated"
	ChargebackForecastStatusPublished ChargebackForecastStatus = "published"
	ChargebackForecastStatusRetired   ChargebackForecastStatus = "retired"
)

// ChargebackForecast is a chargeback forecast as the chargeback team keeps it.
type ChargebackForecast struct {
	Code       string
	Title      string
	PackSize   int
	EndsAt     int
	WindowDays int
	Limit      int
	ListPrice  float64
	Aisle      string
	OwnerID    string
	Attempts   int
	Status     ChargebackForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackForecast) IsTerminal() bool {
	switch c.Status {
	case ChargebackForecastStatusRetired:
		return true
	}
	return false
}

func (c *ChargebackForecast) CanMoveTo(next ChargebackForecastStatus) bool {
	switch c.Status {
	case ChargebackForecastStatusCreated:
		switch next {
		case ChargebackForecastStatusPublished:
			return true
		}
		return false
	case ChargebackForecastStatusValidated:
		switch next {
		case ChargebackForecastStatusPublished:
			return true
		}
		return false
	case ChargebackForecastStatusPublished:
		return next == ChargebackForecastStatusRetired
	}
	return false
}

func (c *ChargebackForecast) MoveTo(next ChargebackForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackForecast) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *ChargebackForecast) NetTotal() float64 {
	return math.Round((float64(c.PackSize)-float64(c.WindowDays))*100) / 100
}

func (c *ChargebackForecast) Copy() *ChargebackForecast {
	return &ChargebackForecast{
		Code:       c.Code,
		Title:      c.Title,
		PackSize:   c.PackSize,
		EndsAt:     c.EndsAt,
		WindowDays: c.WindowDays,
		Limit:      c.Limit,
		ListPrice:  c.ListPrice,
		Aisle:      c.Aisle,
		OwnerID:    c.OwnerID,
		Attempts:   c.Attempts,
		Status:     c.Status,
	}
}

func (c *ChargebackForecast) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackForecast starts a chargeback forecast in status created.
func NewChargebackForecast(code string, title string) *ChargebackForecast {
	return &ChargebackForecast{
		Code:       code,
		Title:      title,
		PackSize:   0,
		EndsAt:     0,
		WindowDays: 0,
		Limit:      0,
		ListPrice:  0.0,
		Aisle:      "",
		OwnerID:    "",
		Attempts:   0,
		Status:     ChargebackForecastStatusCreated,
	}
}

// ChargebackForecastRule is a rule a chargeback forecast must pass. Check returns its problems, or none.
type ChargebackForecastRule interface {
	Check(item *ChargebackForecast) []string
}

type ChargebackForecastAisleLengthRule struct {
	MaxLength int
}

var _ ChargebackForecastRule = (*ChargebackForecastAisleLengthRule)(nil)

func (c *ChargebackForecastAisleLengthRule) Check(item *ChargebackForecast) []string {
	size := len(item.Aisle)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackForecastCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackForecastRule = (*ChargebackForecastCodeLengthRule)(nil)

func (c *ChargebackForecastCodeLengthRule) Check(item *ChargebackForecast) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackForecastWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ChargebackForecastRule = (*ChargebackForecastWindowDaysRangeRule)(nil)

func (c *ChargebackForecastWindowDaysRangeRule) Check(item *ChargebackForecast) []string {
	value := item.WindowDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackForecastAllowedAisleRule struct {
	Allowed []string
}

var _ ChargebackForecastRule = (*ChargebackForecastAllowedAisleRule)(nil)

func (c *ChargebackForecastAllowedAisleRule) Check(item *ChargebackForecast) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is inconsistent", item.Aisle)}
	}
	return []string{}
}

type ChargebackForecastCodePrefixRule struct {
	Prefix string
}

var _ ChargebackForecastRule = (*ChargebackForecastCodePrefixRule)(nil)

func (c *ChargebackForecastCodePrefixRule) Check(item *ChargebackForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackForecastTitleLengthRule struct {
	MaxLength int
}

var _ ChargebackForecastRule = (*ChargebackForecastTitleLengthRule)(nil)

func (c *ChargebackForecastTitleLengthRule) Check(item *ChargebackForecast) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackForecastValidator runs every rule of a chargeback forecast.
type ChargebackForecastValidator struct {
	Rules []ChargebackForecastRule
}

func (c *ChargebackForecastValidator) Validate(item *ChargebackForecast) []string {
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

func (c *ChargebackForecastValidator) RequireValid(item *ChargebackForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackForecastValidator) ValidateAll(items []*ChargebackForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackForecastValidator() *ChargebackForecastValidator {
	return &ChargebackForecastValidator{
		Rules: []ChargebackForecastRule{
			&ChargebackForecastAisleLengthRule{MaxLength: 80},
			&ChargebackForecastCodeLengthRule{MaxLength: 1000},
			&ChargebackForecastWindowDaysRangeRule{Min: 80, Max: 255},
			&ChargebackForecastAllowedAisleRule{Allowed: []string{"rolling", "adaptive", "global"}},
			&ChargebackForecastCodePrefixRule{Prefix: "OPS"},
			&ChargebackForecastTitleLengthRule{MaxLength: 255},
		},
	}
}

// ChargebackForecastStore keeps chargeback forecasts by code.
type ChargebackForecastStore interface {
	Find(code string) (*ChargebackForecast, bool)
	Save(item *ChargebackForecast)
	Remove(code string) bool
	List() []*ChargebackForecast
}

// MemoryChargebackForecastStore keeps records in memory, in the order they were first saved.
type MemoryChargebackForecastStore struct {
	Items map[string]*ChargebackForecast
	Order []string
}

var _ ChargebackForecastStore = (*MemoryChargebackForecastStore)(nil)

func (m *MemoryChargebackForecastStore) Find(code string) (*ChargebackForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackForecastStore) Save(item *ChargebackForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackForecastStore) Remove(code string) bool {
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

func (m *MemoryChargebackForecastStore) List() []*ChargebackForecast {
	out := []*ChargebackForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackForecastStore() ChargebackForecastStore {
	return &MemoryChargebackForecastStore{Items: map[string]*ChargebackForecast{}, Order: []string{}}
}

// CachedChargebackForecastStore serves reads from a short-lived cache in front of another store.
type CachedChargebackForecastStore struct {
	Inner  ChargebackForecastStore
	Cache  *cache.TTLCache[*ChargebackForecast]
	Hits   int
	Misses int
}

var _ ChargebackForecastStore = (*CachedChargebackForecastStore)(nil)

func (c *CachedChargebackForecastStore) Find(code string) (*ChargebackForecast, bool) {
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

func (c *CachedChargebackForecastStore) Save(item *ChargebackForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackForecastStore) List() []*ChargebackForecast {
	return c.Inner.List()
}

func NewCachedChargebackForecastStore(inner ChargebackForecastStore, ttl int, clockValue clock.Clock) ChargebackForecastStore {
	return &CachedChargebackForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackForecastQuery selects chargeback forecasts. Empty fields match all.
type ChargebackForecastQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (c *ChargebackForecastQuery) Matches(item *ChargebackForecast) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.WindowDays < c.MinWindowDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackForecastQuery) Apply(items []*ChargebackForecast) []*ChargebackForecast {
	matched := collections.Filter(items, func(candidate *ChargebackForecast) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackForecasts(store ChargebackForecastStore, query *ChargebackForecastQuery) []*ChargebackForecast {
	return query.Apply(store.List())
}

// ChargebackForecastAdjuster is one step of the chargeback forecast calculation.
type ChargebackForecastAdjuster interface {
	Describe() string
	Adjust(item *ChargebackForecast, value float64) float64
}

type FlaggedChargebackForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackForecastAdjuster = (*FlaggedChargebackForecastAdjuster)(nil)

func (f *FlaggedChargebackForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackForecastAdjuster) Adjust(item *ChargebackForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredChargebackForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackForecastAdjuster = (*TieredChargebackForecastAdjuster)(nil)

func (tcfa *TieredChargebackForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfa.Bounds))
}

func (tcfa *TieredChargebackForecastAdjuster) Adjust(item *ChargebackForecast, value float64) float64 {
	for index := range len(tcfa.Bounds) {
		if value <= tcfa.Bounds[index] && index < len(tcfa.Rates) {
			return value * tcfa.Rates[index]
		}
	}
	return value
}

type RoundingChargebackForecastAdjuster struct {
	Step float64
}

var _ ChargebackForecastAdjuster = (*RoundingChargebackForecastAdjuster)(nil)

func (r *RoundingChargebackForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackForecastAdjuster) Adjust(item *ChargebackForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentChargebackForecastAdjuster struct {
	Percent float64
}

var _ ChargebackForecastAdjuster = (*PercentChargebackForecastAdjuster)(nil)

func (p *PercentChargebackForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackForecastAdjuster) Adjust(item *ChargebackForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ChargebackForecastEngine runs the chargeback forecast steps in order and keeps a trace of each.
type ChargebackForecastEngine struct {
	Steps   []ChargebackForecastAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackForecastEngine) Compute(item *ChargebackForecast) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackForecastEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackForecastEngine) EvaluateAll(items []*ChargebackForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackForecastEngine(flagsValue *flags.Registry) *ChargebackForecastEngine {
	return &ChargebackForecastEngine{
		Steps: []ChargebackForecastAdjuster{
			&FlaggedChargebackForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-forecast-primary",
				Percent: -2.3,
			},
			&TieredChargebackForecastAdjuster{
				Bounds: []float64{3794.0, 5371.0, 6601.0},
				Rates:  []float64{0.98, 1.17, 0.83},
			},
			&RoundingChargebackForecastAdjuster{Step: 0.05},
			&PercentChargebackForecastAdjuster{Percent: -18.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 53412.3,
	}
}

// ChargebackForecastReport totals of chargeback forecasts by title.
type ChargebackForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackForecastReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildChargebackForecastReport(title string, items []*ChargebackForecast, clockValue clock.Clock) *ChargebackForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ChargebackForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackForecastManager moves chargeback forecasts through their life cycle and keeps a journal of what
// it did.
type ChargebackForecastManager struct {
	Store     ChargebackForecastStore
	Validator *ChargebackForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackForecastEngine
}

func (c *ChargebackForecastManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackForecastManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback forecast %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackForecastStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *ChargebackForecastManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback forecast %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackForecastStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *ChargebackForecastManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback forecast %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackForecastManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChargebackForecastManager(store ChargebackForecastStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackForecastManager {
	return &ChargebackForecastManager{
		Store:     store,
		Validator: DefaultChargebackForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackForecastEngine(flagsValue),
	}
}

// NormalizeChargebackForecastCode puts a chargeback forecast code in its canonical CF- form.
func NormalizeChargebackForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CF-") {
		return clean
	}
	return fmt.Sprintf("CF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeChargebackForecast runs the default retry policy against a probe that succeeds late.
func ProbeChargebackForecast() int {
	policy := retry.DefaultPolicy("chargeback-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeChargebackForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyChargebackForecast names the band a chargeback forecast score falls in.
func ClassifyChargebackForecast(score float64) string {
	if score < 20.4 {
		return "critical"
	}
	if score < 28.8 {
		return "medium"
	}
	if score < 41.7 {
		return "minimal"
	}
	if score < 86.7 {
		return "elevated"
	}
	return "high"
}
