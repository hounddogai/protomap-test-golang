// Package checkpoint holds the funnel checkpoint records of insights's funnel work, and the rules, stores,
// and calculations around them.
package checkpoint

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

// FunnelCheckpointStatus where a funnel checkpoint is in its life cycle.
type FunnelCheckpointStatus string

const (
	FunnelCheckpointStatusOpen     FunnelCheckpointStatus = "open"
	FunnelCheckpointStatusInReview FunnelCheckpointStatus = "in_review"
	FunnelCheckpointStatusResolved FunnelCheckpointStatus = "resolved"
	FunnelCheckpointStatusReopened FunnelCheckpointStatus = "reopened"
	FunnelCheckpointStatusArchived FunnelCheckpointStatus = "archived"
)

// FunnelCheckpoint is the record of a funnel checkpoint and its current status.
type FunnelCheckpoint struct {
	Code       string
	Title      string
	WindowDays int
	Margin     float64
	Ratio      float64
	Unit       string
	Rate       float64
	Status     FunnelCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelCheckpoint) IsTerminal() bool {
	switch f.Status {
	case FunnelCheckpointStatusArchived:
		return true
	}
	return false
}

func (f *FunnelCheckpoint) CanMoveTo(next FunnelCheckpointStatus) bool {
	switch f.Status {
	case FunnelCheckpointStatusOpen:
		return next == FunnelCheckpointStatusInReview || next == FunnelCheckpointStatusReopened
	case FunnelCheckpointStatusInReview:
		return next == FunnelCheckpointStatusResolved
	case FunnelCheckpointStatusResolved:
		return next == FunnelCheckpointStatusArchived
	case FunnelCheckpointStatusReopened:
		switch next {
		case FunnelCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelCheckpoint) MoveTo(next FunnelCheckpointStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel checkpoint %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FunnelCheckpoint) AdjustedVolume() float64 {
	return math.Round((f.Margin-f.Rate)*100) / 100
}

func (f *FunnelCheckpoint) Copy() *FunnelCheckpoint {
	return &FunnelCheckpoint{
		Code:       f.Code,
		Title:      f.Title,
		WindowDays: f.WindowDays,
		Margin:     f.Margin,
		Ratio:      f.Ratio,
		Unit:       f.Unit,
		Rate:       f.Rate,
		Status:     f.Status,
	}
}

func (f *FunnelCheckpoint) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFunnelCheckpoint starts a funnel checkpoint in status open.
func NewFunnelCheckpoint(code string, title string) *FunnelCheckpoint {
	return &FunnelCheckpoint{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Margin:     0.0,
		Ratio:      0.0,
		Unit:       "",
		Rate:       0.0,
		Status:     FunnelCheckpointStatusOpen,
	}
}

// FunnelCheckpointRule is a rule a funnel checkpoint must pass. Check returns its problems, or none.
type FunnelCheckpointRule interface {
	Check(item *FunnelCheckpoint) []string
}

type FunnelCheckpointWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ FunnelCheckpointRule = (*FunnelCheckpointWindowDaysRangeRule)(nil)

func (f *FunnelCheckpointWindowDaysRangeRule) Check(item *FunnelCheckpoint) []string {
	value := item.WindowDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelCheckpointRequiredUnitRule struct {
	Message string
}

var _ FunnelCheckpointRule = (*FunnelCheckpointRequiredUnitRule)(nil)

func (f *FunnelCheckpointRequiredUnitRule) Check(item *FunnelCheckpoint) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelCheckpointCodePrefixRule struct {
	Prefix string
}

var _ FunnelCheckpointRule = (*FunnelCheckpointCodePrefixRule)(nil)

func (f *FunnelCheckpointCodePrefixRule) Check(item *FunnelCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelCheckpointRateRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelCheckpointRule = (*FunnelCheckpointRateRangeRule)(nil)

func (f *FunnelCheckpointRateRangeRule) Check(item *FunnelCheckpoint) []string {
	value := item.Rate
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelCheckpointMarginRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelCheckpointRule = (*FunnelCheckpointMarginRangeRule)(nil)

func (f *FunnelCheckpointMarginRangeRule) Check(item *FunnelCheckpoint) []string {
	value := item.Margin
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ FunnelCheckpointRule = (*FunnelCheckpointTitleLengthRule)(nil)

func (f *FunnelCheckpointTitleLengthRule) Check(item *FunnelCheckpoint) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelCheckpointValidator runs every rule of a funnel checkpoint.
type FunnelCheckpointValidator struct {
	Rules []FunnelCheckpointRule
}

func (f *FunnelCheckpointValidator) Validate(item *FunnelCheckpoint) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelCheckpointValidator) RequireValid(item *FunnelCheckpoint) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelCheckpointValidator) ValidateAll(items []*FunnelCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelCheckpointValidator() *FunnelCheckpointValidator {
	return &FunnelCheckpointValidator{
		Rules: []FunnelCheckpointRule{
			&FunnelCheckpointWindowDaysRangeRule{Min: 32, Max: 64},
			&FunnelCheckpointRequiredUnitRule{Message: "funnel checkpoint needs an entry"},
			&FunnelCheckpointCodePrefixRule{Prefix: "X"},
			&FunnelCheckpointRateRangeRule{Min: 6.9, Max: 3390.5},
			&FunnelCheckpointMarginRangeRule{Min: 2.2, Max: 961.3},
			&FunnelCheckpointTitleLengthRule{MaxLength: 32},
		},
	}
}

// FunnelCheckpointStore keeps funnel checkpoints by code.
type FunnelCheckpointStore interface {
	Find(code string) (*FunnelCheckpoint, bool)
	Save(item *FunnelCheckpoint)
	Remove(code string) bool
	List() []*FunnelCheckpoint
}

// MemoryFunnelCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryFunnelCheckpointStore struct {
	Items map[string]*FunnelCheckpoint
	Order []string
}

var _ FunnelCheckpointStore = (*MemoryFunnelCheckpointStore)(nil)

func (m *MemoryFunnelCheckpointStore) Find(code string) (*FunnelCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelCheckpointStore) Save(item *FunnelCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelCheckpointStore) Remove(code string) bool {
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

func (m *MemoryFunnelCheckpointStore) List() []*FunnelCheckpoint {
	out := []*FunnelCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelCheckpointStore() FunnelCheckpointStore {
	return &MemoryFunnelCheckpointStore{Items: map[string]*FunnelCheckpoint{}, Order: []string{}}
}

// CachedFunnelCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedFunnelCheckpointStore struct {
	Inner  FunnelCheckpointStore
	Cache  *cache.TTLCache[*FunnelCheckpoint]
	Hits   int
	Misses int
}

var _ FunnelCheckpointStore = (*CachedFunnelCheckpointStore)(nil)

func (c *CachedFunnelCheckpointStore) Find(code string) (*FunnelCheckpoint, bool) {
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

func (c *CachedFunnelCheckpointStore) Save(item *FunnelCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelCheckpointStore) List() []*FunnelCheckpoint {
	return c.Inner.List()
}

func NewCachedFunnelCheckpointStore(inner FunnelCheckpointStore, ttl int, clockValue clock.Clock) FunnelCheckpointStore {
	return &CachedFunnelCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelCheckpointQuery selects funnel checkpoints. Empty fields match all.
type FunnelCheckpointQuery struct {
	Unit     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (f *FunnelCheckpointQuery) Matches(item *FunnelCheckpoint) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.Ratio < f.MinRatio {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelCheckpointQuery) Apply(items []*FunnelCheckpoint) []*FunnelCheckpoint {
	matched := collections.Filter(items, func(candidate *FunnelCheckpoint) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelCheckpoints(store FunnelCheckpointStore, query *FunnelCheckpointQuery) []*FunnelCheckpoint {
	return query.Apply(store.List())
}

// FunnelCheckpointView how screens and exports show a funnel checkpoint.
type FunnelCheckpointView struct {
	Code        string
	Title       string
	WindowDays  string
	Margin      string
	Ratio       string
	Unit        string
	RateText    string
	StatusLabel string
}

func ToFunnelCheckpointView(item *FunnelCheckpoint) *FunnelCheckpointView {
	return &FunnelCheckpointView{
		Code:        text.Truncate(item.Code, 120),
		Title:       text.Truncate(item.Title, 80),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Unit:        item.Unit,
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelCheckpointViews(items []*FunnelCheckpoint) []*FunnelCheckpointView {
	views := []*FunnelCheckpointView{}
	for _, item := range items {
		views = append(views, ToFunnelCheckpointView(item))
	}
	return views
}

func SumFunnelCheckpointView(view *FunnelCheckpointView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedWindowDays) + parsedMargin + parsedRatio, nil
}

// FunnelCheckpointReport totals of funnel checkpoints by unit.
type FunnelCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelCheckpointReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"unit", "count", "total", "share"})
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

func BuildFunnelCheckpointReport(title string, items []*FunnelCheckpoint, clockValue clock.Clock) *FunnelCheckpointReport {
	groups := collections.GroupBy(items, func(entry *FunnelCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelCheckpoint) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelCheckpointReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyFunnelCheckpoint names the band a funnel checkpoint score falls in.
func ClassifyFunnelCheckpoint(score float64) string {
	if score < 32.0 {
		return "minimal"
	}
	if score < 68.7 {
		return "ok"
	}
	if score < 75.8 {
		return "critical"
	}
	return "elevated"
}

// ProbeFunnelCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeFunnelCheckpoint() int {
	policy := retry.DefaultPolicy("funnel-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
