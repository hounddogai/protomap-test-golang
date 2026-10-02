package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteForecastStatus where a competitor quote forecast is in its life cycle.
type CompetitorQuoteForecastStatus string

const (
	CompetitorQuoteForecastStatusNew     CompetitorQuoteForecastStatus = "new"
	CompetitorQuoteForecastStatusQueued  CompetitorQuoteForecastStatus = "queued"
	CompetitorQuoteForecastStatusRunning CompetitorQuoteForecastStatus = "running"
	CompetitorQuoteForecastStatusDone    CompetitorQuoteForecastStatus = "done"
	CompetitorQuoteForecastStatusFailed  CompetitorQuoteForecastStatus = "failed"
)

// CompetitorQuoteForecast is a competitor quote forecast. Its code is unique within a tenant.
type CompetitorQuoteForecast struct {
	Code      string
	Label     string
	TaxCode   string
	Retries   int
	Locale    string
	CreatedAt int
	Score     float64
	Sequence  int
	Capacity  int
	Approved  bool
	Status    CompetitorQuoteForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteForecast) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteForecastStatusFailed:
		return true
	}
	return false
}

func (c *CompetitorQuoteForecast) CanMoveTo(next CompetitorQuoteForecastStatus) bool {
	switch c.Status {
	case CompetitorQuoteForecastStatusNew:
		return next == CompetitorQuoteForecastStatusFailed
	case CompetitorQuoteForecastStatusQueued:
		return next == CompetitorQuoteForecastStatusRunning
	case CompetitorQuoteForecastStatusRunning:
		switch next {
		case CompetitorQuoteForecastStatusDone, CompetitorQuoteForecastStatusFailed:
			return true
		}
		return false
	case CompetitorQuoteForecastStatusDone:
		switch next {
		case CompetitorQuoteForecastStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteForecast) MoveTo(next CompetitorQuoteForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteForecast) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CompetitorQuoteForecast) WeightedExposure() float64 {
	return math.Round(float64(c.Sequence)*float64(c.Capacity)*100) / 100
}

func (c *CompetitorQuoteForecast) Copy() *CompetitorQuoteForecast {
	return &CompetitorQuoteForecast{
		Code:      c.Code,
		Label:     c.Label,
		TaxCode:   c.TaxCode,
		Retries:   c.Retries,
		Locale:    c.Locale,
		CreatedAt: c.CreatedAt,
		Score:     c.Score,
		Sequence:  c.Sequence,
		Capacity:  c.Capacity,
		Approved:  c.Approved,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteForecast) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCompetitorQuoteForecast starts a competitor quote forecast in status new.
func NewCompetitorQuoteForecast(code string, label string) *CompetitorQuoteForecast {
	return &CompetitorQuoteForecast{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		Retries:   0,
		Locale:    "",
		CreatedAt: 0,
		Score:     0.0,
		Sequence:  0,
		Capacity:  0,
		Approved:  false,
		Status:    CompetitorQuoteForecastStatusNew,
	}
}

// CompetitorQuoteForecastRule is a rule a competitor quote forecast must pass. Check returns its problems, or
// none.
type CompetitorQuoteForecastRule interface {
	Check(item *CompetitorQuoteForecast) []string
}

type CompetitorQuoteForecastCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastCreatedAtRangeRule)(nil)

func (c *CompetitorQuoteForecastCreatedAtRangeRule) Check(item *CompetitorQuoteForecast) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteForecastCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastCodePrefixRule)(nil)

func (c *CompetitorQuoteForecastCodePrefixRule) Check(item *CompetitorQuoteForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteForecastTaxCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastTaxCodeLengthRule)(nil)

func (c *CompetitorQuoteForecastTaxCodeLengthRule) Check(item *CompetitorQuoteForecast) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteForecastApprovedGuardRule struct {
	Limit int
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastApprovedGuardRule)(nil)

func (c *CompetitorQuoteForecastApprovedGuardRule) Check(item *CompetitorQuoteForecast) []string {
	if item.Approved && item.Retries > c.Limit {
		return []string{fmt.Sprintf("retries %v exceeds %v while approved", item.Retries, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteForecastScoreRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastScoreRangeRule)(nil)

func (c *CompetitorQuoteForecastScoreRangeRule) Check(item *CompetitorQuoteForecast) []string {
	value := item.Score
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteForecastSequenceRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteForecastRule = (*CompetitorQuoteForecastSequenceRangeRule)(nil)

func (c *CompetitorQuoteForecastSequenceRangeRule) Check(item *CompetitorQuoteForecast) []string {
	value := item.Sequence
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, c.Max))
	}
	return problems
}

// CompetitorQuoteForecastValidator runs every rule of a competitor quote forecast.
type CompetitorQuoteForecastValidator struct {
	Rules []CompetitorQuoteForecastRule
}

func (c *CompetitorQuoteForecastValidator) Validate(item *CompetitorQuoteForecast) []string {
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

func (c *CompetitorQuoteForecastValidator) RequireValid(item *CompetitorQuoteForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteForecastValidator) ValidateAll(items []*CompetitorQuoteForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteForecastValidator() *CompetitorQuoteForecastValidator {
	return &CompetitorQuoteForecastValidator{
		Rules: []CompetitorQuoteForecastRule{
			&CompetitorQuoteForecastCreatedAtRangeRule{Min: 80, Max: 86400},
			&CompetitorQuoteForecastCodePrefixRule{Prefix: "OPS"},
			&CompetitorQuoteForecastTaxCodeLengthRule{MaxLength: 80},
			&CompetitorQuoteForecastApprovedGuardRule{Limit: 120},
			&CompetitorQuoteForecastScoreRangeRule{Min: 1.3, Max: 2445.5},
			&CompetitorQuoteForecastSequenceRangeRule{Min: 64, Max: 255},
		},
	}
}

// CompetitorQuoteForecastStore keeps competitor quote forecasts by code.
type CompetitorQuoteForecastStore interface {
	Find(code string) (*CompetitorQuoteForecast, bool)
	Save(item *CompetitorQuoteForecast)
	Remove(code string) bool
	List() []*CompetitorQuoteForecast
}

// MemoryCompetitorQuoteForecastStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteForecastStore struct {
	Items map[string]*CompetitorQuoteForecast
	Order []string
}

var _ CompetitorQuoteForecastStore = (*MemoryCompetitorQuoteForecastStore)(nil)

func (m *MemoryCompetitorQuoteForecastStore) Find(code string) (*CompetitorQuoteForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteForecastStore) Save(item *CompetitorQuoteForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteForecastStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteForecastStore) List() []*CompetitorQuoteForecast {
	out := []*CompetitorQuoteForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteForecastStore() CompetitorQuoteForecastStore {
	return &MemoryCompetitorQuoteForecastStore{Items: map[string]*CompetitorQuoteForecast{}, Order: []string{}}
}

// CachedCompetitorQuoteForecastStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteForecastStore struct {
	Inner  CompetitorQuoteForecastStore
	Cache  *cache.TTLCache[*CompetitorQuoteForecast]
	Hits   int
	Misses int
}

var _ CompetitorQuoteForecastStore = (*CachedCompetitorQuoteForecastStore)(nil)

func (c *CachedCompetitorQuoteForecastStore) Find(code string) (*CompetitorQuoteForecast, bool) {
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

func (c *CachedCompetitorQuoteForecastStore) Save(item *CompetitorQuoteForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteForecastStore) List() []*CompetitorQuoteForecast {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteForecastStore(inner CompetitorQuoteForecastStore, ttl int, clockValue clock.Clock) CompetitorQuoteForecastStore {
	return &CachedCompetitorQuoteForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteForecastQuery selects competitor quote forecasts. Empty fields match all.
type CompetitorQuoteForecastQuery struct {
	Locale       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteForecastQuery) Matches(item *CompetitorQuoteForecast) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteForecastQuery) Apply(items []*CompetitorQuoteForecast) []*CompetitorQuoteForecast {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteForecast) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteForecasts(store CompetitorQuoteForecastStore, query *CompetitorQuoteForecastQuery) []*CompetitorQuoteForecast {
	return query.Apply(store.List())
}

// CompetitorQuoteForecastReport totals of competitor quote forecasts by locale.
type CompetitorQuoteForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteForecastReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildCompetitorQuoteForecastReport(title string, items []*CompetitorQuoteForecast, clockValue clock.Clock) *CompetitorQuoteForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &CompetitorQuoteForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteForecastManager moves competitor quote forecasts through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteForecastManager struct {
	Store     CompetitorQuoteForecastStore
	Validator *CompetitorQuoteForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CompetitorQuoteForecastManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteForecastManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote forecast %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteForecastStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CompetitorQuoteForecastManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote forecast %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteForecastStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteForecastManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewCompetitorQuoteForecastManager(store CompetitorQuoteForecastStore, clockValue clock.Clock) *CompetitorQuoteForecastManager {
	return &CompetitorQuoteForecastManager{
		Store:     store,
		Validator: DefaultCompetitorQuoteForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CompetitorQuoteForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeCompetitorQuoteForecast runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteForecast() int {
	policy := retry.DefaultPolicy("competitor-quote-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CompetitorQuoteForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
