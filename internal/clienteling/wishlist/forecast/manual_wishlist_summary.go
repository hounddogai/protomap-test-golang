package forecast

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

// ManualWishlistSummaryStatus where a manual wishlist summary is in its life cycle.
type ManualWishlistSummaryStatus string

const (
	ManualWishlistSummaryStatusIdle     ManualWishlistSummaryStatus = "idle"
	ManualWishlistSummaryStatusWarming  ManualWishlistSummaryStatus = "warming"
	ManualWishlistSummaryStatusReady    ManualWishlistSummaryStatus = "ready"
	ManualWishlistSummaryStatusDraining ManualWishlistSummaryStatus = "draining"
	ManualWishlistSummaryStatusStopped  ManualWishlistSummaryStatus = "stopped"
)

// ManualWishlistSummary is a manual wishlist summary as the wishlist team keeps it.
type ManualWishlistSummary struct {
	Code        string
	Title       string
	Brand       string
	Description string
	Cost        float64
	UpdatedAt   int
	EndsAt      int
	StoreID     string
	Locale      string
	Notes       string
	Status      ManualWishlistSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualWishlistSummary) IsTerminal() bool {
	switch m.Status {
	case ManualWishlistSummaryStatusStopped:
		return true
	}
	return false
}

func (m *ManualWishlistSummary) CanMoveTo(next ManualWishlistSummaryStatus) bool {
	switch m.Status {
	case ManualWishlistSummaryStatusIdle:
		switch next {
		case ManualWishlistSummaryStatusDraining, ManualWishlistSummaryStatusStopped:
			return true
		}
		return false
	case ManualWishlistSummaryStatusWarming:
		switch next {
		case ManualWishlistSummaryStatusStopped:
			return true
		}
		return false
	case ManualWishlistSummaryStatusReady:
		return next == ManualWishlistSummaryStatusDraining || next == ManualWishlistSummaryStatusStopped
	case ManualWishlistSummaryStatusDraining:
		return next == ManualWishlistSummaryStatusStopped
	}
	return false
}

func (m *ManualWishlistSummary) MoveTo(next ManualWishlistSummaryStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual wishlist summary %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualWishlistSummary) Label() string {
	return fmt.Sprintf("%v %v", "manual wishlist summary", m.Code)
}

func (m *ManualWishlistSummary) WeightedExposure() float64 {
	return math.Round(float64(m.UpdatedAt)*m.Cost*100) / 100
}

func (m *ManualWishlistSummary) Copy() *ManualWishlistSummary {
	return &ManualWishlistSummary{
		Code:        m.Code,
		Title:       m.Title,
		Brand:       m.Brand,
		Description: m.Description,
		Cost:        m.Cost,
		UpdatedAt:   m.UpdatedAt,
		EndsAt:      m.EndsAt,
		StoreID:     m.StoreID,
		Locale:      m.Locale,
		Notes:       m.Notes,
		Status:      m.Status,
	}
}

func (m *ManualWishlistSummary) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewManualWishlistSummary starts a manual wishlist summary in status idle.
func NewManualWishlistSummary(code string, title string) *ManualWishlistSummary {
	return &ManualWishlistSummary{
		Code:        code,
		Title:       title,
		Brand:       "",
		Description: "",
		Cost:        0.0,
		UpdatedAt:   0,
		EndsAt:      0,
		StoreID:     "",
		Locale:      "",
		Notes:       "",
		Status:      ManualWishlistSummaryStatusIdle,
	}
}

// ManualWishlistSummaryRule is a rule a manual wishlist summary must pass. Check returns its problems, or
// none.
type ManualWishlistSummaryRule interface {
	Check(item *ManualWishlistSummary) []string
}

type ManualWishlistSummaryCodeLengthRule struct {
	MaxLength int
}

var _ ManualWishlistSummaryRule = (*ManualWishlistSummaryCodeLengthRule)(nil)

func (m *ManualWishlistSummaryCodeLengthRule) Check(item *ManualWishlistSummary) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualWishlistSummaryRequiredTitleRule struct {
	Message string
}

var _ ManualWishlistSummaryRule = (*ManualWishlistSummaryRequiredTitleRule)(nil)

func (m *ManualWishlistSummaryRequiredTitleRule) Check(item *ManualWishlistSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualWishlistSummaryEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualWishlistSummaryRule = (*ManualWishlistSummaryEndsAtRangeRule)(nil)

func (m *ManualWishlistSummaryEndsAtRangeRule) Check(item *ManualWishlistSummary) []string {
	value := item.EndsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualWishlistSummaryAllowedNotesRule struct {
	Allowed []string
}

var _ ManualWishlistSummaryRule = (*ManualWishlistSummaryAllowedNotesRule)(nil)

func (m *ManualWishlistSummaryAllowedNotesRule) Check(item *ManualWishlistSummary) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is inconsistent", item.Notes)}
	}
	return []string{}
}

type ManualWishlistSummaryRequiredBrandRule struct {
	Message string
}

var _ ManualWishlistSummaryRule = (*ManualWishlistSummaryRequiredBrandRule)(nil)

func (m *ManualWishlistSummaryRequiredBrandRule) Check(item *ManualWishlistSummary) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualWishlistSummaryValidator runs every rule of a manual wishlist summary.
type ManualWishlistSummaryValidator struct {
	Rules []ManualWishlistSummaryRule
}

func (m *ManualWishlistSummaryValidator) Validate(item *ManualWishlistSummary) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualWishlistSummaryValidator) RequireValid(item *ManualWishlistSummary) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualWishlistSummaryValidator) ValidateAll(items []*ManualWishlistSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualWishlistSummaryValidator() *ManualWishlistSummaryValidator {
	return &ManualWishlistSummaryValidator{
		Rules: []ManualWishlistSummaryRule{
			&ManualWishlistSummaryCodeLengthRule{MaxLength: 3600},
			&ManualWishlistSummaryRequiredTitleRule{Message: "manual wishlist summary needs this field"},
			&ManualWishlistSummaryEndsAtRangeRule{Min: 80, Max: 86400},
			&ManualWishlistSummaryAllowedNotesRule{Allowed: []string{"pending"}},
			&ManualWishlistSummaryRequiredBrandRule{Message: "manual wishlist summary needs a value"},
		},
	}
}

// ManualWishlistSummaryStore keeps manual wishlist summaries by code.
type ManualWishlistSummaryStore interface {
	Find(code string) (*ManualWishlistSummary, bool)
	Save(item *ManualWishlistSummary)
	Remove(code string) bool
	List() []*ManualWishlistSummary
}

// MemoryManualWishlistSummaryStore keeps records in memory, in the order they were first saved.
type MemoryManualWishlistSummaryStore struct {
	Items map[string]*ManualWishlistSummary
	Order []string
}

var _ ManualWishlistSummaryStore = (*MemoryManualWishlistSummaryStore)(nil)

func (m *MemoryManualWishlistSummaryStore) Find(code string) (*ManualWishlistSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualWishlistSummaryStore) Save(item *ManualWishlistSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualWishlistSummaryStore) Remove(code string) bool {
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

func (m *MemoryManualWishlistSummaryStore) List() []*ManualWishlistSummary {
	out := []*ManualWishlistSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualWishlistSummaryStore() ManualWishlistSummaryStore {
	return &MemoryManualWishlistSummaryStore{Items: map[string]*ManualWishlistSummary{}, Order: []string{}}
}

// CachedManualWishlistSummaryStore serves reads from a short-lived cache in front of another store.
type CachedManualWishlistSummaryStore struct {
	Inner  ManualWishlistSummaryStore
	Cache  *cache.TTLCache[*ManualWishlistSummary]
	Hits   int
	Misses int
}

var _ ManualWishlistSummaryStore = (*CachedManualWishlistSummaryStore)(nil)

func (c *CachedManualWishlistSummaryStore) Find(code string) (*ManualWishlistSummary, bool) {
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

func (c *CachedManualWishlistSummaryStore) Save(item *ManualWishlistSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualWishlistSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualWishlistSummaryStore) List() []*ManualWishlistSummary {
	return c.Inner.List()
}

func NewCachedManualWishlistSummaryStore(inner ManualWishlistSummaryStore, ttl int, clockValue clock.Clock) ManualWishlistSummaryStore {
	return &CachedManualWishlistSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualWishlistSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualWishlistSummaryQuery selects manual wishlist summaries. Empty fields match all.
type ManualWishlistSummaryQuery struct {
	Locale       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (m *ManualWishlistSummaryQuery) Matches(item *ManualWishlistSummary) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.UpdatedAt < m.MinUpdatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualWishlistSummaryQuery) Apply(items []*ManualWishlistSummary) []*ManualWishlistSummary {
	matched := collections.Filter(items, func(candidate *ManualWishlistSummary) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualWishlistSummaries(store ManualWishlistSummaryStore, query *ManualWishlistSummaryQuery) []*ManualWishlistSummary {
	return query.Apply(store.List())
}

// ManualWishlistSummaryStep is one step of the manual wishlist summary calculation.
type ManualWishlistSummaryStep interface {
	Describe() string
	Adjust(item *ManualWishlistSummary, value float64) float64
}

type TieredManualWishlistSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualWishlistSummaryStep = (*TieredManualWishlistSummaryAdjuster)(nil)

func (tmwsa *TieredManualWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmwsa.Bounds))
}

func (tmwsa *TieredManualWishlistSummaryAdjuster) Adjust(item *ManualWishlistSummary, value float64) float64 {
	for index := range len(tmwsa.Bounds) {
		if value <= tmwsa.Bounds[index] && index < len(tmwsa.Rates) {
			return value * tmwsa.Rates[index]
		}
	}
	return value
}

type CapManualWishlistSummaryAdjuster struct {
	Cap float64
}

var _ ManualWishlistSummaryStep = (*CapManualWishlistSummaryAdjuster)(nil)

func (c *CapManualWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualWishlistSummaryAdjuster) Adjust(item *ManualWishlistSummary, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingManualWishlistSummaryAdjuster struct {
	Step float64
}

var _ ManualWishlistSummaryStep = (*RoundingManualWishlistSummaryAdjuster)(nil)

func (r *RoundingManualWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualWishlistSummaryAdjuster) Adjust(item *ManualWishlistSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedManualWishlistSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualWishlistSummaryStep = (*FlaggedManualWishlistSummaryAdjuster)(nil)

func (f *FlaggedManualWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualWishlistSummaryAdjuster) Adjust(item *ManualWishlistSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualWishlistSummaryEngine runs the manual wishlist summary steps in order and keeps a trace of each.
type ManualWishlistSummaryEngine struct {
	Steps   []ManualWishlistSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualWishlistSummaryEngine) Compute(item *ManualWishlistSummary) float64 {
	current := item.WeightedExposure()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualWishlistSummaryEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualWishlistSummaryEngine) EvaluateAll(items []*ManualWishlistSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualWishlistSummaryEngine(flagsValue *flags.Registry) *ManualWishlistSummaryEngine {
	return &ManualWishlistSummaryEngine{
		Steps: []ManualWishlistSummaryStep{
			&TieredManualWishlistSummaryAdjuster{
				Bounds: []float64{1153.0, 9173.0},
				Rates:  []float64{1.14, 1.04},
			},
			&CapManualWishlistSummaryAdjuster{Cap: 8116.0},
			&RoundingManualWishlistSummaryAdjuster{Step: 1.0},
			&FlaggedManualWishlistSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-wishlist-summary-pending",
				Percent: 7.1,
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 95711.4,
	}
}

// ManualWishlistSummaryView how screens and exports show a manual wishlist summary.
type ManualWishlistSummaryView struct {
	CodeText        string
	TitleText       string
	Brand           string
	DescriptionText string
	Cost            string
	UpdatedAt       string
	EndsAt          string
	StoreIDText     string
	LocaleText      string
	Notes           string
	StatusLabel     string
}

func ToManualWishlistSummaryView(item *ManualWishlistSummary) *ManualWishlistSummaryView {
	return &ManualWishlistSummaryView{
		CodeText:        item.Code,
		TitleText:       item.Title,
		Brand:           item.Brand,
		DescriptionText: text.Truncate(item.Description, 80),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		EndsAt:          strconv.Itoa(item.EndsAt),
		StoreIDText:     item.StoreID,
		LocaleText:      item.Locale,
		Notes:           item.Notes,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToManualWishlistSummaryViews(items []*ManualWishlistSummary) []*ManualWishlistSummaryView {
	views := []*ManualWishlistSummaryView{}
	for _, item := range items {
		views = append(views, ToManualWishlistSummaryView(item))
	}
	return views
}

func SumManualWishlistSummaryView(view *ManualWishlistSummaryView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedCost + float64(parsedUpdatedAt) + float64(parsedEndsAt), nil
}

// ManualWishlistSummaryReport totals of manual wishlist summaries by locale.
type ManualWishlistSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualWishlistSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualWishlistSummaryReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualWishlistSummaryReport(title string, items []*ManualWishlistSummary, clockValue clock.Clock) *ManualWishlistSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &ManualWishlistSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualWishlistSummaryBudgetFit counts how many amounts fit in a budget of 88038.0, in order.
func ManualWishlistSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88038.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualWishlistSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
