package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationSummaryStatus where a localization summary is in its life cycle.
type LocalizationSummaryStatus string

const (
	LocalizationSummaryStatusCreated   LocalizationSummaryStatus = "created"
	LocalizationSummaryStatusValidated LocalizationSummaryStatus = "validated"
	LocalizationSummaryStatusPublished LocalizationSummaryStatus = "published"
	LocalizationSummaryStatusRetired   LocalizationSummaryStatus = "retired"
)

// LocalizationSummary is the record of a localization summary and its current status.
type LocalizationSummary struct {
	Code         string
	Label        string
	StoreID      string
	Archived     bool
	ExpiresAt    int
	Cost         float64
	LeadTimeDays int
	VendorID     string
	Title        string
	WindowDays   int
	Status       LocalizationSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationSummary) IsTerminal() bool {
	switch l.Status {
	case LocalizationSummaryStatusRetired:
		return true
	}
	return false
}

func (l *LocalizationSummary) CanMoveTo(next LocalizationSummaryStatus) bool {
	switch l.Status {
	case LocalizationSummaryStatusCreated:
		switch next {
		case LocalizationSummaryStatusValidated:
			return true
		}
		return false
	case LocalizationSummaryStatusValidated:
		switch next {
		case LocalizationSummaryStatusPublished, LocalizationSummaryStatusRetired:
			return true
		}
		return false
	case LocalizationSummaryStatusPublished:
		return next == LocalizationSummaryStatusRetired
	}
	return false
}

func (l *LocalizationSummary) MoveTo(next LocalizationSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationSummary) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LocalizationSummary) EffectiveVolume() float64 {
	return math.Round((float64(l.LeadTimeDays)-float64(l.ExpiresAt))*100) / 100
}

func (l *LocalizationSummary) Copy() *LocalizationSummary {
	return &LocalizationSummary{
		Code:         l.Code,
		Label:        l.Label,
		StoreID:      l.StoreID,
		Archived:     l.Archived,
		ExpiresAt:    l.ExpiresAt,
		Cost:         l.Cost,
		LeadTimeDays: l.LeadTimeDays,
		VendorID:     l.VendorID,
		Title:        l.Title,
		WindowDays:   l.WindowDays,
		Status:       l.Status,
	}
}

func (l *LocalizationSummary) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLocalizationSummary starts a localization summary in status created.
func NewLocalizationSummary(code string, label string) *LocalizationSummary {
	return &LocalizationSummary{
		Code:         code,
		Label:        label,
		StoreID:      "",
		Archived:     false,
		ExpiresAt:    0,
		Cost:         0.0,
		LeadTimeDays: 0,
		VendorID:     "",
		Title:        "",
		WindowDays:   0,
		Status:       LocalizationSummaryStatusCreated,
	}
}

// LocalizationSummaryRule is a rule a localization summary must pass. Check returns its problems, or none.
type LocalizationSummaryRule interface {
	Check(item *LocalizationSummary) []string
}

type LocalizationSummaryCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationSummaryRule = (*LocalizationSummaryCodeLengthRule)(nil)

func (l *LocalizationSummaryCodeLengthRule) Check(item *LocalizationSummary) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationSummaryWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ LocalizationSummaryRule = (*LocalizationSummaryWindowDaysRangeRule)(nil)

func (l *LocalizationSummaryWindowDaysRangeRule) Check(item *LocalizationSummary) []string {
	value := item.WindowDays
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationSummaryRequiredVendorIDRule struct {
	Message string
}

var _ LocalizationSummaryRule = (*LocalizationSummaryRequiredVendorIDRule)(nil)

func (l *LocalizationSummaryRequiredVendorIDRule) Check(item *LocalizationSummary) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationSummaryStoreIDLengthRule struct {
	MaxLength int
}

var _ LocalizationSummaryRule = (*LocalizationSummaryStoreIDLengthRule)(nil)

func (l *LocalizationSummaryStoreIDLengthRule) Check(item *LocalizationSummary) []string {
	size := len(item.StoreID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationSummaryArchivedGuardRule struct {
	Limit int
}

var _ LocalizationSummaryRule = (*LocalizationSummaryArchivedGuardRule)(nil)

func (l *LocalizationSummaryArchivedGuardRule) Check(item *LocalizationSummary) []string {
	if item.Archived && item.ExpiresAt > l.Limit {
		return []string{fmt.Sprintf("expires at %v exceeds %v while archived", item.ExpiresAt, l.Limit)}
	}
	return []string{}
}

// LocalizationSummaryValidator runs every rule of a localization summary.
type LocalizationSummaryValidator struct {
	Rules []LocalizationSummaryRule
}

func (l *LocalizationSummaryValidator) Validate(item *LocalizationSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationSummaryValidator) RequireValid(item *LocalizationSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationSummaryValidator) ValidateAll(items []*LocalizationSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationSummaryValidator() *LocalizationSummaryValidator {
	return &LocalizationSummaryValidator{
		Rules: []LocalizationSummaryRule{
			&LocalizationSummaryCodeLengthRule{MaxLength: 1000},
			&LocalizationSummaryWindowDaysRangeRule{Min: 16, Max: 86400},
			&LocalizationSummaryRequiredVendorIDRule{Message: "localization summary needs this field"},
			&LocalizationSummaryStoreIDLengthRule{MaxLength: 255},
			&LocalizationSummaryArchivedGuardRule{Limit: 3600},
		},
	}
}

// LocalizationSummaryStore keeps localization summaries by code.
type LocalizationSummaryStore interface {
	Find(code string) (*LocalizationSummary, bool)
	Save(item *LocalizationSummary)
	Remove(code string) bool
	List() []*LocalizationSummary
}

// MemoryLocalizationSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationSummaryStore struct {
	Items map[string]*LocalizationSummary
	Order []string
}

var _ LocalizationSummaryStore = (*MemoryLocalizationSummaryStore)(nil)

func (m *MemoryLocalizationSummaryStore) Find(code string) (*LocalizationSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationSummaryStore) Save(item *LocalizationSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationSummaryStore) Remove(code string) bool {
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

func (m *MemoryLocalizationSummaryStore) List() []*LocalizationSummary {
	out := []*LocalizationSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationSummaryStore() LocalizationSummaryStore {
	return &MemoryLocalizationSummaryStore{Items: map[string]*LocalizationSummary{}, Order: []string{}}
}

// CachedLocalizationSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationSummaryStore struct {
	Inner  LocalizationSummaryStore
	Cache  *cache.TTLCache[*LocalizationSummary]
	Hits   int
	Misses int
}

var _ LocalizationSummaryStore = (*CachedLocalizationSummaryStore)(nil)

func (c *CachedLocalizationSummaryStore) Find(code string) (*LocalizationSummary, bool) {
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

func (c *CachedLocalizationSummaryStore) Save(item *LocalizationSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationSummaryStore) List() []*LocalizationSummary {
	return c.Inner.List()
}

func NewCachedLocalizationSummaryStore(inner LocalizationSummaryStore, ttl int, clockValue clock.Clock) LocalizationSummaryStore {
	return &CachedLocalizationSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationSummaryQuery selects localization summaries. Empty fields match all.
type LocalizationSummaryQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (l *LocalizationSummaryQuery) Matches(item *LocalizationSummary) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Cost < l.MinCost {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationSummaryQuery) Apply(items []*LocalizationSummary) []*LocalizationSummary {
	matched := collections.Filter(items, func(candidate *LocalizationSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationSummaries(store LocalizationSummaryStore, query *LocalizationSummaryQuery) []*LocalizationSummary {
	return query.Apply(store.List())
}

// LocalizationSummaryAdjuster is one step of the localization summary calculation.
type LocalizationSummaryAdjuster interface {
	Describe() string
	Adjust(item *LocalizationSummary, value float64) float64
}

type LabelLocalizationSummaryAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationSummaryAdjuster = (*LabelLocalizationSummaryAdjuster)(nil)

func (l *LabelLocalizationSummaryAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLocalizationSummaryAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLocalizationSummaryAdjuster struct {
	Percent float64
}

var _ LocalizationSummaryAdjuster = (*PercentLocalizationSummaryAdjuster)(nil)

func (p *PercentLocalizationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationSummaryAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLocalizationSummaryAdjuster struct {
	Minimum float64
}

var _ LocalizationSummaryAdjuster = (*MinimumLocalizationSummaryAdjuster)(nil)

func (m *MinimumLocalizationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationSummaryAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocalizationSummaryExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationSummaryAdjuster = (*LocalizationSummaryExpiresAtOffsetAdjuster)(nil)

func (l *LocalizationSummaryExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", l.Weight)
}

func (l *LocalizationSummaryExpiresAtOffsetAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	return value + float64(item.ExpiresAt)*l.Weight
}

type RoundingLocalizationSummaryAdjuster struct {
	Step float64
}

var _ LocalizationSummaryAdjuster = (*RoundingLocalizationSummaryAdjuster)(nil)

func (r *RoundingLocalizationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationSummaryAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapLocalizationSummaryAdjuster struct {
	Cap float64
}

var _ LocalizationSummaryAdjuster = (*CapLocalizationSummaryAdjuster)(nil)

func (c *CapLocalizationSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationSummaryAdjuster) Adjust(item *LocalizationSummary, value float64) float64 {
	return min(value, c.Cap)
}

// LocalizationSummaryEngine runs the localization summary steps in order and keeps a trace of each.
type LocalizationSummaryEngine struct {
	Steps   []LocalizationSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationSummaryEngine) Run(item *LocalizationSummary) float64 {
	current := item.EffectiveVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LocalizationSummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationSummaryEngine) EvaluateAll(items []*LocalizationSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationSummaryEngine() *LocalizationSummaryEngine {
	return &LocalizationSummaryEngine{
		Steps: []LocalizationSummaryAdjuster{
			&LabelLocalizationSummaryAdjuster{Factors: map[string]float64{"north": 1.07, "west": 1.11}},
			&PercentLocalizationSummaryAdjuster{Percent: -16.0},
			&MinimumLocalizationSummaryAdjuster{Minimum: 46.1},
			&LocalizationSummaryExpiresAtOffsetAdjuster{Weight: 0.57},
			&RoundingLocalizationSummaryAdjuster{Step: 5.0},
			&CapLocalizationSummaryAdjuster{Cap: 43964.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 30131.8,
	}
}

// LocalizationSummaryView how screens and exports show a localization summary.
type LocalizationSummaryView struct {
	CodeText       string
	Label          string
	StoreID        string
	Archived       string
	ExpiresAt      string
	Cost           string
	LeadTimeDays   string
	VendorIDText   string
	Title          string
	WindowDaysText string
	StatusLabel    string
}

func ToLocalizationSummaryView(item *LocalizationSummary) *LocalizationSummaryView {
	return &LocalizationSummaryView{
		CodeText:       item.Code,
		Label:          item.Label,
		StoreID:        item.StoreID,
		Archived:       fmt.Sprintf("%v", item.Archived),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		Cost:           strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		VendorIDText:   text.Truncate(item.VendorID, 80),
		Title:          text.Truncate(item.Title, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationSummaryViews(items []*LocalizationSummary) []*LocalizationSummaryView {
	views := []*LocalizationSummaryView{}
	for _, item := range items {
		views = append(views, ToLocalizationSummaryView(item))
	}
	return views
}

func SumLocalizationSummaryView(view *LocalizationSummaryView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedExpiresAt) + parsedCost + float64(parsedLeadTimeDays), nil
}

// LocalizationSummaryReport totals of localization summaries by label.
type LocalizationSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationSummaryReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationSummaryReport(title string, items []*LocalizationSummary, clockValue clock.Clock) *LocalizationSummaryReport {
	groups := collections.GroupBy(items, func(entry *LocalizationSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationSummary) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LocalizationSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeLocalizationSummaryCode puts a localization summary code in its canonical LS- form.
func NormalizeLocalizationSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LS-") {
		return clean
	}
	return fmt.Sprintf("LS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LocalizationSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
