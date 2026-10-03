package mapping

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

// CompetitorQuoteQuotaStatus where a competitor quote quota is in its life cycle.
type CompetitorQuoteQuotaStatus string

const (
	CompetitorQuoteQuotaStatusDraft     CompetitorQuoteQuotaStatus = "draft"
	CompetitorQuoteQuotaStatusPending   CompetitorQuoteQuotaStatus = "pending"
	CompetitorQuoteQuotaStatusActive    CompetitorQuoteQuotaStatus = "active"
	CompetitorQuoteQuotaStatusSuspended CompetitorQuoteQuotaStatus = "suspended"
	CompetitorQuoteQuotaStatusClosed    CompetitorQuoteQuotaStatus = "closed"
)

// CompetitorQuoteQuota is one competitor quote quota, with what the planners need to act on it.
type CompetitorQuoteQuota struct {
	Code            string
	Name            string
	Tags            []string
	Maximum         float64
	DurationMinutes int
	Margin          float64
	Source          string
	Discount        float64
	Status          CompetitorQuoteQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteQuota) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteQuotaStatusClosed:
		return true
	}
	return false
}

func (c *CompetitorQuoteQuota) CanMoveTo(next CompetitorQuoteQuotaStatus) bool {
	switch c.Status {
	case CompetitorQuoteQuotaStatusDraft:
		switch next {
		case CompetitorQuoteQuotaStatusPending:
			return true
		}
		return false
	case CompetitorQuoteQuotaStatusPending:
		switch next {
		case CompetitorQuoteQuotaStatusSuspended:
			return true
		}
		return false
	case CompetitorQuoteQuotaStatusActive:
		return next == CompetitorQuoteQuotaStatusSuspended || next == CompetitorQuoteQuotaStatusClosed
	case CompetitorQuoteQuotaStatusSuspended:
		switch next {
		case CompetitorQuoteQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteQuota) MoveTo(next CompetitorQuoteQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteQuota) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CompetitorQuoteQuota) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CompetitorQuoteQuota) NetExposure() float64 {
	return math.Round((c.Discount+c.Margin)*100) / 100
}

func (c *CompetitorQuoteQuota) Copy() *CompetitorQuoteQuota {
	return &CompetitorQuoteQuota{
		Code:            c.Code,
		Name:            c.Name,
		Tags:            c.Tags,
		Maximum:         c.Maximum,
		DurationMinutes: c.DurationMinutes,
		Margin:          c.Margin,
		Source:          c.Source,
		Discount:        c.Discount,
		Status:          c.Status,
	}
}

func (c *CompetitorQuoteQuota) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCompetitorQuoteQuota starts a competitor quote quota in status draft.
func NewCompetitorQuoteQuota(code string, name string) *CompetitorQuoteQuota {
	return &CompetitorQuoteQuota{
		Code:            code,
		Name:            name,
		Tags:            []string{},
		Maximum:         0.0,
		DurationMinutes: 0,
		Margin:          0.0,
		Source:          "",
		Discount:        0.0,
		Status:          CompetitorQuoteQuotaStatusDraft,
	}
}

// CompetitorQuoteQuotaRule is a rule a competitor quote quota must pass. Check returns its problems, or none.
type CompetitorQuoteQuotaRule interface {
	Check(item *CompetitorQuoteQuota) []string
}

type CompetitorQuoteQuotaMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaMaximumRangeRule)(nil)

func (c *CompetitorQuoteQuotaMaximumRangeRule) Check(item *CompetitorQuoteQuota) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteQuotaDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaDurationMinutesRangeRule)(nil)

func (c *CompetitorQuoteQuotaDurationMinutesRangeRule) Check(item *CompetitorQuoteQuota) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteQuotaCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaCodeLengthRule)(nil)

func (c *CompetitorQuoteQuotaCodeLengthRule) Check(item *CompetitorQuoteQuota) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteQuotaNameLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaNameLengthRule)(nil)

func (c *CompetitorQuoteQuotaNameLengthRule) Check(item *CompetitorQuoteQuota) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteQuotaAllowedCodeRule struct {
	Allowed []string
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaAllowedCodeRule)(nil)

func (c *CompetitorQuoteQuotaAllowedCodeRule) Check(item *CompetitorQuoteQuota) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type CompetitorQuoteQuotaDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteQuotaRule = (*CompetitorQuoteQuotaDiscountRangeRule)(nil)

func (c *CompetitorQuoteQuotaDiscountRangeRule) Check(item *CompetitorQuoteQuota) []string {
	value := item.Discount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CompetitorQuoteQuotaValidator runs every rule of a competitor quote quota.
type CompetitorQuoteQuotaValidator struct {
	Rules []CompetitorQuoteQuotaRule
}

func (c *CompetitorQuoteQuotaValidator) Validate(item *CompetitorQuoteQuota) []string {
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

func (c *CompetitorQuoteQuotaValidator) RequireValid(item *CompetitorQuoteQuota) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteQuotaValidator) ValidateAll(items []*CompetitorQuoteQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteQuotaValidator() *CompetitorQuoteQuotaValidator {
	return &CompetitorQuoteQuotaValidator{
		Rules: []CompetitorQuoteQuotaRule{
			&CompetitorQuoteQuotaMaximumRangeRule{Min: 5.8, Max: 1409.7},
			&CompetitorQuoteQuotaDurationMinutesRangeRule{Min: 1000, Max: 86400},
			&CompetitorQuoteQuotaCodeLengthRule{MaxLength: 32},
			&CompetitorQuoteQuotaNameLengthRule{MaxLength: 80},
			&CompetitorQuoteQuotaAllowedCodeRule{Allowed: []string{"regional", "seasonal", "lenient"}},
			&CompetitorQuoteQuotaDiscountRangeRule{Min: 9.1, Max: 1053.7},
		},
	}
}

// CompetitorQuoteQuotaStore keeps competitor quote quotas by code.
type CompetitorQuoteQuotaStore interface {
	Find(code string) (*CompetitorQuoteQuota, bool)
	Save(item *CompetitorQuoteQuota)
	Remove(code string) bool
	List() []*CompetitorQuoteQuota
}

// MemoryCompetitorQuoteQuotaStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteQuotaStore struct {
	Items map[string]*CompetitorQuoteQuota
	Order []string
}

var _ CompetitorQuoteQuotaStore = (*MemoryCompetitorQuoteQuotaStore)(nil)

func (m *MemoryCompetitorQuoteQuotaStore) Find(code string) (*CompetitorQuoteQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteQuotaStore) Save(item *CompetitorQuoteQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteQuotaStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteQuotaStore) List() []*CompetitorQuoteQuota {
	out := []*CompetitorQuoteQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteQuotaStore() CompetitorQuoteQuotaStore {
	return &MemoryCompetitorQuoteQuotaStore{Items: map[string]*CompetitorQuoteQuota{}, Order: []string{}}
}

// CachedCompetitorQuoteQuotaStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteQuotaStore struct {
	Inner  CompetitorQuoteQuotaStore
	Cache  *cache.TTLCache[*CompetitorQuoteQuota]
	Hits   int
	Misses int
}

var _ CompetitorQuoteQuotaStore = (*CachedCompetitorQuoteQuotaStore)(nil)

func (c *CachedCompetitorQuoteQuotaStore) Find(code string) (*CompetitorQuoteQuota, bool) {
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

func (c *CachedCompetitorQuoteQuotaStore) Save(item *CompetitorQuoteQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteQuotaStore) List() []*CompetitorQuoteQuota {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteQuotaStore(inner CompetitorQuoteQuotaStore, ttl int, clockValue clock.Clock) CompetitorQuoteQuotaStore {
	return &CachedCompetitorQuoteQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteQuotaQuery selects competitor quote quotas. Empty fields match all.
type CompetitorQuoteQuotaQuery struct {
	Source    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteQuotaQuery) Matches(item *CompetitorQuoteQuota) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteQuotaQuery) Apply(items []*CompetitorQuoteQuota) []*CompetitorQuoteQuota {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteQuota) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteQuotas(store CompetitorQuoteQuotaStore, query *CompetitorQuoteQuotaQuery) []*CompetitorQuoteQuota {
	return query.Apply(store.List())
}

// CompetitorQuoteQuotaAdjuster is one step of the competitor quote quota calculation.
type CompetitorQuoteQuotaAdjuster interface {
	Describe() string
	Adjust(item *CompetitorQuoteQuota, value float64) float64
}

type SourceCompetitorQuoteQuotaAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteQuotaAdjuster = (*SourceCompetitorQuoteQuotaAdjuster)(nil)

func (s *SourceCompetitorQuoteQuotaAdjuster) Describe() string {
	return "by source"
}

func (s *SourceCompetitorQuoteQuotaAdjuster) Adjust(item *CompetitorQuoteQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCompetitorQuoteQuotaAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteQuotaAdjuster = (*MinimumCompetitorQuoteQuotaAdjuster)(nil)

func (m *MinimumCompetitorQuoteQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteQuotaAdjuster) Adjust(item *CompetitorQuoteQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCompetitorQuoteQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteQuotaAdjuster = (*TieredCompetitorQuoteQuotaAdjuster)(nil)

func (tcqqa *TieredCompetitorQuoteQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqqa.Bounds))
}

func (tcqqa *TieredCompetitorQuoteQuotaAdjuster) Adjust(item *CompetitorQuoteQuota, value float64) float64 {
	for index := range len(tcqqa.Bounds) {
		if value <= tcqqa.Bounds[index] && index < len(tcqqa.Rates) {
			return value * tcqqa.Rates[index]
		}
	}
	return value
}

type FlaggedCompetitorQuoteQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteQuotaAdjuster = (*FlaggedCompetitorQuoteQuotaAdjuster)(nil)

func (f *FlaggedCompetitorQuoteQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteQuotaAdjuster) Adjust(item *CompetitorQuoteQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CompetitorQuoteQuotaEngine runs the competitor quote quota steps in order and keeps a trace of each.
type CompetitorQuoteQuotaEngine struct {
	Steps   []CompetitorQuoteQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteQuotaEngine) Compute(item *CompetitorQuoteQuota) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteQuotaEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteQuotaEngine) EvaluateAll(items []*CompetitorQuoteQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteQuotaEngine(flagsValue *flags.Registry) *CompetitorQuoteQuotaEngine {
	return &CompetitorQuoteQuotaEngine{
		Steps: []CompetitorQuoteQuotaAdjuster{
			&SourceCompetitorQuoteQuotaAdjuster{
				Factors: map[string]float64{"north": 0.87, "central": 1.31, "east": 1.12},
			},
			&MinimumCompetitorQuoteQuotaAdjuster{Minimum: 32.2},
			&TieredCompetitorQuoteQuotaAdjuster{
				Bounds: []float64{4135.0, 6807.0, 8889.0},
				Rates:  []float64{1.17, 1.06, 0.87},
			},
			&FlaggedCompetitorQuoteQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-quota-scheduled",
				Percent: 8.5,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 43953.5,
	}
}

// CompetitorQuoteQuotaView how screens and exports show a competitor quote quota.
type CompetitorQuoteQuotaView struct {
	Code            string
	Name            string
	Maximum         string
	DurationMinutes string
	MarginText      string
	Source          string
	DiscountText    string
	StatusLabel     string
}

func ToCompetitorQuoteQuotaView(item *CompetitorQuoteQuota) *CompetitorQuoteQuotaView {
	return &CompetitorQuoteQuotaView{
		Code:            text.Truncate(item.Code, 80),
		Name:            item.Name,
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		MarginText:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Source:          item.Source,
		DiscountText:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteQuotaViews(items []*CompetitorQuoteQuota) []*CompetitorQuoteQuotaView {
	views := []*CompetitorQuoteQuotaView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteQuotaView(item))
	}
	return views
}

func SumCompetitorQuoteQuotaView(view *CompetitorQuoteQuotaView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMaximum + float64(parsedDurationMinutes) + parsedMargin, nil
}

// CompetitorQuoteQuotaReport totals of competitor quote quotas by source.
type CompetitorQuoteQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteQuotaReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildCompetitorQuoteQuotaReport(title string, items []*CompetitorQuoteQuota, clockValue clock.Clock) *CompetitorQuoteQuotaReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteQuota) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CompetitorQuoteQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// CompetitorQuoteQuotaBudgetFit counts how many amounts fit in a budget of 28724.0, in order.
func CompetitorQuoteQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 28724.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
