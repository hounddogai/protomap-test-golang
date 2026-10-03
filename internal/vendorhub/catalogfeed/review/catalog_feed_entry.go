package review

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedEntryStatus where a catalog feed entry is in its life cycle.
type CatalogFeedEntryStatus string

const (
	CatalogFeedEntryStatusNew     CatalogFeedEntryStatus = "new"
	CatalogFeedEntryStatusQueued  CatalogFeedEntryStatus = "queued"
	CatalogFeedEntryStatusRunning CatalogFeedEntryStatus = "running"
	CatalogFeedEntryStatusDone    CatalogFeedEntryStatus = "done"
	CatalogFeedEntryStatusFailed  CatalogFeedEntryStatus = "failed"
)

// CatalogFeedEntry is a catalog feed entry. Its code is unique within a tenant.
type CatalogFeedEntry struct {
	Code       string
	Label      string
	Revision   int
	BasketSize int
	Retries    int
	Timezone   string
	Status     CatalogFeedEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedEntry) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedEntryStatusFailed:
		return true
	}
	return false
}

func (c *CatalogFeedEntry) CanMoveTo(next CatalogFeedEntryStatus) bool {
	switch c.Status {
	case CatalogFeedEntryStatusNew:
		return next == CatalogFeedEntryStatusQueued || next == CatalogFeedEntryStatusFailed
	case CatalogFeedEntryStatusQueued:
		switch next {
		case CatalogFeedEntryStatusFailed:
			return true
		}
		return false
	case CatalogFeedEntryStatusRunning:
		switch next {
		case CatalogFeedEntryStatusDone, CatalogFeedEntryStatusFailed:
			return true
		}
		return false
	case CatalogFeedEntryStatusDone:
		switch next {
		case CatalogFeedEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedEntry) MoveTo(next CatalogFeedEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CatalogFeedEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "catalog feed entry", c.Code)
}

func (c *CatalogFeedEntry) AdjustedValue() float64 {
	return math.Round((float64(c.BasketSize)-float64(c.Revision))*100) / 100
}

func (c *CatalogFeedEntry) Copy() *CatalogFeedEntry {
	return &CatalogFeedEntry{
		Code:       c.Code,
		Label:      c.Label,
		Revision:   c.Revision,
		BasketSize: c.BasketSize,
		Retries:    c.Retries,
		Timezone:   c.Timezone,
		Status:     c.Status,
	}
}

func (c *CatalogFeedEntry) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedEntry starts a catalog feed entry in status new.
func NewCatalogFeedEntry(code string, label string) *CatalogFeedEntry {
	return &CatalogFeedEntry{
		Code:       code,
		Label:      label,
		Revision:   0,
		BasketSize: 0,
		Retries:    0,
		Timezone:   "",
		Status:     CatalogFeedEntryStatusNew,
	}
}

// CatalogFeedEntryRule is a rule a catalog feed entry must pass. Check returns its problems, or none.
type CatalogFeedEntryRule interface {
	Check(item *CatalogFeedEntry) []string
}

type CatalogFeedEntryRequiredTimezoneRule struct {
	Message string
}

var _ CatalogFeedEntryRule = (*CatalogFeedEntryRequiredTimezoneRule)(nil)

func (c *CatalogFeedEntryRequiredTimezoneRule) Check(item *CatalogFeedEntry) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedEntryBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedEntryRule = (*CatalogFeedEntryBasketSizeRangeRule)(nil)

func (c *CatalogFeedEntryBasketSizeRangeRule) Check(item *CatalogFeedEntry) []string {
	value := item.BasketSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedEntryTimezoneLengthRule struct {
	MaxLength int
}

var _ CatalogFeedEntryRule = (*CatalogFeedEntryTimezoneLengthRule)(nil)

func (c *CatalogFeedEntryTimezoneLengthRule) Check(item *CatalogFeedEntry) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedEntryValidator runs every rule of a catalog feed entry.
type CatalogFeedEntryValidator struct {
	Rules []CatalogFeedEntryRule
}

func (c *CatalogFeedEntryValidator) Validate(item *CatalogFeedEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedEntryValidator) RequireValid(item *CatalogFeedEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedEntryValidator) ValidateAll(items []*CatalogFeedEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedEntryValidator() *CatalogFeedEntryValidator {
	return &CatalogFeedEntryValidator{
		Rules: []CatalogFeedEntryRule{
			&CatalogFeedEntryRequiredTimezoneRule{Message: "catalog feed entry needs an entry"},
			&CatalogFeedEntryBasketSizeRangeRule{Min: 80, Max: 1000},
			&CatalogFeedEntryTimezoneLengthRule{MaxLength: 3600},
		},
	}
}

// CatalogFeedEntryStore keeps catalog feed entries by code.
type CatalogFeedEntryStore interface {
	Find(code string) (*CatalogFeedEntry, bool)
	Save(item *CatalogFeedEntry)
	Remove(code string) bool
	List() []*CatalogFeedEntry
}

// MemoryCatalogFeedEntryStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedEntryStore struct {
	Items map[string]*CatalogFeedEntry
	Order []string
}

var _ CatalogFeedEntryStore = (*MemoryCatalogFeedEntryStore)(nil)

func (m *MemoryCatalogFeedEntryStore) Find(code string) (*CatalogFeedEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedEntryStore) Save(item *CatalogFeedEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedEntryStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedEntryStore) List() []*CatalogFeedEntry {
	out := []*CatalogFeedEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedEntryStore() CatalogFeedEntryStore {
	return &MemoryCatalogFeedEntryStore{Items: map[string]*CatalogFeedEntry{}, Order: []string{}}
}

// CachedCatalogFeedEntryStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedEntryStore struct {
	Inner  CatalogFeedEntryStore
	Cache  *cache.TTLCache[*CatalogFeedEntry]
	Hits   int
	Misses int
}

var _ CatalogFeedEntryStore = (*CachedCatalogFeedEntryStore)(nil)

func (c *CachedCatalogFeedEntryStore) Find(code string) (*CatalogFeedEntry, bool) {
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

func (c *CachedCatalogFeedEntryStore) Save(item *CatalogFeedEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedEntryStore) List() []*CatalogFeedEntry {
	return c.Inner.List()
}

func NewCachedCatalogFeedEntryStore(inner CatalogFeedEntryStore, ttl int, clockValue clock.Clock) CatalogFeedEntryStore {
	return &CachedCatalogFeedEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedEntryQuery selects catalog feed entries. Empty fields match all.
type CatalogFeedEntryQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (c *CatalogFeedEntryQuery) Matches(item *CatalogFeedEntry) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Retries < c.MinRetries {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedEntryQuery) Apply(items []*CatalogFeedEntry) []*CatalogFeedEntry {
	matched := collections.Filter(items, func(candidate *CatalogFeedEntry) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedEntries(store CatalogFeedEntryStore, query *CatalogFeedEntryQuery) []*CatalogFeedEntry {
	return query.Apply(store.List())
}

// CatalogFeedEntryAdjuster is one step of the catalog feed entry calculation.
type CatalogFeedEntryAdjuster interface {
	Describe() string
	Adjust(item *CatalogFeedEntry, value float64) float64
}

type PercentCatalogFeedEntryAdjuster struct {
	Percent float64
}

var _ CatalogFeedEntryAdjuster = (*PercentCatalogFeedEntryAdjuster)(nil)

func (p *PercentCatalogFeedEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedEntryAdjuster) Adjust(item *CatalogFeedEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingCatalogFeedEntryAdjuster struct {
	Step float64
}

var _ CatalogFeedEntryAdjuster = (*RoundingCatalogFeedEntryAdjuster)(nil)

func (r *RoundingCatalogFeedEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedEntryAdjuster) Adjust(item *CatalogFeedEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCatalogFeedEntryAdjuster struct {
	Cap float64
}

var _ CatalogFeedEntryAdjuster = (*CapCatalogFeedEntryAdjuster)(nil)

func (c *CapCatalogFeedEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedEntryAdjuster) Adjust(item *CatalogFeedEntry, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCatalogFeedEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedEntryAdjuster = (*TieredCatalogFeedEntryAdjuster)(nil)

func (tcfea *TieredCatalogFeedEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfea.Bounds))
}

func (tcfea *TieredCatalogFeedEntryAdjuster) Adjust(item *CatalogFeedEntry, value float64) float64 {
	for index := range len(tcfea.Bounds) {
		if value <= tcfea.Bounds[index] && index < len(tcfea.Rates) {
			return value * tcfea.Rates[index]
		}
	}
	return value
}

// CatalogFeedEntryEngine runs the catalog feed entry steps in order and keeps a trace of each.
type CatalogFeedEntryEngine struct {
	Steps   []CatalogFeedEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedEntryEngine) Evaluate(item *CatalogFeedEntry) float64 {
	current := item.AdjustedValue()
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

func (c *CatalogFeedEntryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedEntryEngine) EvaluateAll(items []*CatalogFeedEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedEntryEngine() *CatalogFeedEntryEngine {
	return &CatalogFeedEntryEngine{
		Steps: []CatalogFeedEntryAdjuster{
			&PercentCatalogFeedEntryAdjuster{Percent: -9.4},
			&RoundingCatalogFeedEntryAdjuster{Step: 5.0},
			&CapCatalogFeedEntryAdjuster{Cap: 4604.0},
			&TieredCatalogFeedEntryAdjuster{
				Bounds: []float64{1607.0, 3322.0, 4804.0, 5912.0},
				Rates:  []float64{1.08, 1.05, 0.8, 1.16},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 62991.1,
	}
}

// CatalogFeedEntryView how screens and exports show a catalog feed entry.
type CatalogFeedEntryView struct {
	Code         string
	Label        string
	RevisionText string
	BasketSize   string
	RetriesText  string
	Timezone     string
	StatusLabel  string
}

func ToCatalogFeedEntryView(item *CatalogFeedEntry) *CatalogFeedEntryView {
	return &CatalogFeedEntryView{
		Code:         text.Truncate(item.Code, 40),
		Label:        text.Truncate(item.Label, 120),
		RevisionText: strconv.Itoa(item.Revision),
		BasketSize:   strconv.Itoa(item.BasketSize),
		RetriesText:  strconv.Itoa(item.Retries),
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedEntryViews(items []*CatalogFeedEntry) []*CatalogFeedEntryView {
	views := []*CatalogFeedEntryView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedEntryView(item))
	}
	return views
}

func SumCatalogFeedEntryView(view *CatalogFeedEntryView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRevision) + float64(parsedBasketSize) + float64(parsedRetries), nil
}

// CatalogFeedEntryReport totals of catalog feed entries by label.
type CatalogFeedEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedEntryReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCatalogFeedEntryReport(title string, items []*CatalogFeedEntry, clockValue clock.Clock) *CatalogFeedEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &CatalogFeedEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeCatalogFeedEntry runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedEntry() int {
	policy := retry.DefaultPolicy("catalog-feed-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CatalogFeedEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
