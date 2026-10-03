// Package template holds the capped localization template records of assortment's localization work, and the
// rules, stores, and calculations around them.
package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedLocalizationTemplateStatus where a capped localization template is in its life cycle.
type CappedLocalizationTemplateStatus string

const (
	CappedLocalizationTemplateStatusPlanned    CappedLocalizationTemplateStatus = "planned"
	CappedLocalizationTemplateStatusScheduled  CappedLocalizationTemplateStatus = "scheduled"
	CappedLocalizationTemplateStatusInProgress CappedLocalizationTemplateStatus = "in_progress"
	CappedLocalizationTemplateStatusCompleted  CappedLocalizationTemplateStatus = "completed"
	CappedLocalizationTemplateStatusCancelled  CappedLocalizationTemplateStatus = "cancelled"
)

// CappedLocalizationTemplate is the record of a capped localization template and its current status.
type CappedLocalizationTemplate struct {
	Code      string
	Title     string
	SKU       string
	Visible   bool
	Rate      float64
	BatchSize int
	Limit     int
	Sequence  int
	Country   string
	ShelfCode string
	Status    CappedLocalizationTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedLocalizationTemplate) IsTerminal() bool {
	switch c.Status {
	case CappedLocalizationTemplateStatusCancelled:
		return true
	}
	return false
}

func (c *CappedLocalizationTemplate) CanMoveTo(next CappedLocalizationTemplateStatus) bool {
	switch c.Status {
	case CappedLocalizationTemplateStatusPlanned:
		switch next {
		case CappedLocalizationTemplateStatusScheduled:
			return true
		}
		return false
	case CappedLocalizationTemplateStatusScheduled:
		switch next {
		case CappedLocalizationTemplateStatusInProgress, CappedLocalizationTemplateStatusCancelled:
			return true
		}
		return false
	case CappedLocalizationTemplateStatusInProgress:
		switch next {
		case CappedLocalizationTemplateStatusCompleted, CappedLocalizationTemplateStatusCancelled:
			return true
		}
		return false
	case CappedLocalizationTemplateStatusCompleted:
		return next == CappedLocalizationTemplateStatusCancelled
	}
	return false
}

func (c *CappedLocalizationTemplate) MoveTo(next CappedLocalizationTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped localization template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedLocalizationTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CappedLocalizationTemplate) EffectiveExposure() float64 {
	return math.Round(float64(c.Limit)*c.Rate*100) / 100
}

func (c *CappedLocalizationTemplate) Copy() *CappedLocalizationTemplate {
	return &CappedLocalizationTemplate{
		Code:      c.Code,
		Title:     c.Title,
		SKU:       c.SKU,
		Visible:   c.Visible,
		Rate:      c.Rate,
		BatchSize: c.BatchSize,
		Limit:     c.Limit,
		Sequence:  c.Sequence,
		Country:   c.Country,
		ShelfCode: c.ShelfCode,
		Status:    c.Status,
	}
}

func (c *CappedLocalizationTemplate) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCappedLocalizationTemplate starts a capped localization template in status planned.
func NewCappedLocalizationTemplate(code string, title string) *CappedLocalizationTemplate {
	return &CappedLocalizationTemplate{
		Code:      code,
		Title:     title,
		SKU:       "",
		Visible:   false,
		Rate:      0.0,
		BatchSize: 0,
		Limit:     0,
		Sequence:  0,
		Country:   "",
		ShelfCode: "",
		Status:    CappedLocalizationTemplateStatusPlanned,
	}
}

// CappedLocalizationTemplateStore keeps capped localization templates by code.
type CappedLocalizationTemplateStore interface {
	Find(code string) (*CappedLocalizationTemplate, bool)
	Save(item *CappedLocalizationTemplate)
	Remove(code string) bool
	List() []*CappedLocalizationTemplate
}

// MemoryCappedLocalizationTemplateStore keeps records in memory, in the order they were first saved.
type MemoryCappedLocalizationTemplateStore struct {
	Items map[string]*CappedLocalizationTemplate
	Order []string
}

var _ CappedLocalizationTemplateStore = (*MemoryCappedLocalizationTemplateStore)(nil)

func (m *MemoryCappedLocalizationTemplateStore) Find(code string) (*CappedLocalizationTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedLocalizationTemplateStore) Save(item *CappedLocalizationTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedLocalizationTemplateStore) Remove(code string) bool {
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

func (m *MemoryCappedLocalizationTemplateStore) List() []*CappedLocalizationTemplate {
	out := []*CappedLocalizationTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedLocalizationTemplateStore() CappedLocalizationTemplateStore {
	return &MemoryCappedLocalizationTemplateStore{
		Items: map[string]*CappedLocalizationTemplate{},
		Order: []string{},
	}
}

// CachedCappedLocalizationTemplateStore serves reads from a short-lived cache in front of another store.
type CachedCappedLocalizationTemplateStore struct {
	Inner  CappedLocalizationTemplateStore
	Cache  *cache.TTLCache[*CappedLocalizationTemplate]
	Hits   int
	Misses int
}

var _ CappedLocalizationTemplateStore = (*CachedCappedLocalizationTemplateStore)(nil)

func (c *CachedCappedLocalizationTemplateStore) Find(code string) (*CappedLocalizationTemplate, bool) {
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

func (c *CachedCappedLocalizationTemplateStore) Save(item *CappedLocalizationTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedLocalizationTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedLocalizationTemplateStore) List() []*CappedLocalizationTemplate {
	return c.Inner.List()
}

func NewCachedCappedLocalizationTemplateStore(inner CappedLocalizationTemplateStore, ttl int, clockValue clock.Clock) CappedLocalizationTemplateStore {
	return &CachedCappedLocalizationTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedLocalizationTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedLocalizationTemplateQuery selects capped localization templates. Empty fields match all.
type CappedLocalizationTemplateQuery struct {
	Country      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (c *CappedLocalizationTemplateQuery) Matches(item *CappedLocalizationTemplate) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.BatchSize < c.MinBatchSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedLocalizationTemplateQuery) Apply(items []*CappedLocalizationTemplate) []*CappedLocalizationTemplate {
	matched := collections.Filter(items, func(candidate *CappedLocalizationTemplate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedLocalizationTemplates(store CappedLocalizationTemplateStore, query *CappedLocalizationTemplateQuery) []*CappedLocalizationTemplate {
	return query.Apply(store.List())
}

// CappedLocalizationTemplateAdjuster is one step of the capped localization template calculation.
type CappedLocalizationTemplateAdjuster interface {
	Describe() string
	Adjust(item *CappedLocalizationTemplate, value float64) float64
}

type CountryCappedLocalizationTemplateAdjuster struct {
	Factors map[string]float64
}

var _ CappedLocalizationTemplateAdjuster = (*CountryCappedLocalizationTemplateAdjuster)(nil)

func (c *CountryCappedLocalizationTemplateAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingCappedLocalizationTemplateAdjuster struct {
	Step float64
}

var _ CappedLocalizationTemplateAdjuster = (*RoundingCappedLocalizationTemplateAdjuster)(nil)

func (r *RoundingCappedLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCappedLocalizationTemplateAdjuster struct {
	Percent float64
}

var _ CappedLocalizationTemplateAdjuster = (*PercentCappedLocalizationTemplateAdjuster)(nil)

func (p *PercentCappedLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCappedLocalizationTemplateAdjuster struct {
	Cap float64
}

var _ CappedLocalizationTemplateAdjuster = (*CapCappedLocalizationTemplateAdjuster)(nil)

func (c *CapCappedLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCappedLocalizationTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedLocalizationTemplateAdjuster = (*FlaggedCappedLocalizationTemplateAdjuster)(nil)

func (f *FlaggedCappedLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCappedLocalizationTemplateAdjuster struct {
	Minimum float64
}

var _ CappedLocalizationTemplateAdjuster = (*MinimumCappedLocalizationTemplateAdjuster)(nil)

func (m *MinimumCappedLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedLocalizationTemplateAdjuster) Adjust(item *CappedLocalizationTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedLocalizationTemplateEngine runs the capped localization template steps in order and keeps a trace of
// each.
type CappedLocalizationTemplateEngine struct {
	Steps   []CappedLocalizationTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedLocalizationTemplateEngine) Evaluate(item *CappedLocalizationTemplate) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedLocalizationTemplateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedLocalizationTemplateEngine) EvaluateAll(items []*CappedLocalizationTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedLocalizationTemplateEngine(flagsValue *flags.Registry) *CappedLocalizationTemplateEngine {
	return &CappedLocalizationTemplateEngine{
		Steps: []CappedLocalizationTemplateAdjuster{
			&CountryCappedLocalizationTemplateAdjuster{
				Factors: map[string]float64{"retail": 1.26, "south": 1.17, "central": 1.35},
			},
			&RoundingCappedLocalizationTemplateAdjuster{Step: 0.25},
			&PercentCappedLocalizationTemplateAdjuster{Percent: -4.3},
			&CapCappedLocalizationTemplateAdjuster{Cap: 15495.0},
			&FlaggedCappedLocalizationTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-localization-template-legacy",
				Percent: -5.6,
			},
			&MinimumCappedLocalizationTemplateAdjuster{Minimum: 31.5},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 69230.5,
	}
}

// CappedLocalizationTemplateView how screens and exports show a capped localization template.
type CappedLocalizationTemplateView struct {
	Code        string
	TitleText   string
	SKU         string
	VisibleText string
	RateText    string
	BatchSize   string
	Limit       string
	Sequence    string
	Country     string
	ShelfCode   string
	StatusLabel string
}

func ToCappedLocalizationTemplateView(item *CappedLocalizationTemplate) *CappedLocalizationTemplateView {
	return &CappedLocalizationTemplateView{
		Code:        item.Code,
		TitleText:   item.Title,
		SKU:         item.SKU,
		VisibleText: fmt.Sprintf("%v", item.Visible),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Limit:       strconv.Itoa(item.Limit),
		Sequence:    strconv.Itoa(item.Sequence),
		Country:     item.Country,
		ShelfCode:   text.Truncate(item.ShelfCode, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedLocalizationTemplateViews(items []*CappedLocalizationTemplate) []*CappedLocalizationTemplateView {
	views := []*CappedLocalizationTemplateView{}
	for _, item := range items {
		views = append(views, ToCappedLocalizationTemplateView(item))
	}
	return views
}

func SumCappedLocalizationTemplateView(view *CappedLocalizationTemplateView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedRate + float64(parsedBatchSize) + float64(parsedLimit), nil
}

// CappedLocalizationTemplateReport totals of capped localization templates by country.
type CappedLocalizationTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedLocalizationTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedLocalizationTemplateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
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

func BuildCappedLocalizationTemplateReport(title string, items []*CappedLocalizationTemplate, clockValue clock.Clock) *CappedLocalizationTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &CappedLocalizationTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeCappedLocalizationTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CappedLocalizationTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ProbeCappedLocalizationTemplate runs the default retry policy against a probe that succeeds late.
func ProbeCappedLocalizationTemplate() int {
	policy := retry.DefaultPolicy("capped-localization-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
