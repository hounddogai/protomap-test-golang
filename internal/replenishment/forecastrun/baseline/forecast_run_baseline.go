// Package baseline holds the forecast run baseline records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package baseline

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

// ForecastRunBaselineStatus where a forecast run baseline is in its life cycle.
type ForecastRunBaselineStatus string

const (
	ForecastRunBaselineStatusCreated   ForecastRunBaselineStatus = "created"
	ForecastRunBaselineStatusValidated ForecastRunBaselineStatus = "validated"
	ForecastRunBaselineStatusPublished ForecastRunBaselineStatus = "published"
	ForecastRunBaselineStatusRetired   ForecastRunBaselineStatus = "retired"
)

// ForecastRunBaseline is the record of a forecast run baseline and its current status.
type ForecastRunBaseline struct {
	Code         string
	Name         string
	Checksum     string
	DiscountRate float64
	Label        string
	CreatedAt    int
	Cost         float64
	Status       ForecastRunBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunBaseline) IsTerminal() bool {
	switch f.Status {
	case ForecastRunBaselineStatusRetired:
		return true
	}
	return false
}

func (f *ForecastRunBaseline) CanMoveTo(next ForecastRunBaselineStatus) bool {
	switch f.Status {
	case ForecastRunBaselineStatusCreated:
		switch next {
		case ForecastRunBaselineStatusPublished, ForecastRunBaselineStatusRetired:
			return true
		}
		return false
	case ForecastRunBaselineStatusValidated:
		switch next {
		case ForecastRunBaselineStatusPublished, ForecastRunBaselineStatusRetired:
			return true
		}
		return false
	case ForecastRunBaselineStatusPublished:
		return next == ForecastRunBaselineStatusRetired
	}
	return false
}

func (f *ForecastRunBaseline) MoveTo(next ForecastRunBaselineStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run baseline %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *ForecastRunBaseline) WeightedExposure() float64 {
	return math.Round((f.DiscountRate-float64(f.CreatedAt))*100) / 100
}

func (f *ForecastRunBaseline) Copy() *ForecastRunBaseline {
	return &ForecastRunBaseline{
		Code:         f.Code,
		Name:         f.Name,
		Checksum:     f.Checksum,
		DiscountRate: f.DiscountRate,
		Label:        f.Label,
		CreatedAt:    f.CreatedAt,
		Cost:         f.Cost,
		Status:       f.Status,
	}
}

func (f *ForecastRunBaseline) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunBaseline starts a forecast run baseline in status created.
func NewForecastRunBaseline(code string, name string) *ForecastRunBaseline {
	return &ForecastRunBaseline{
		Code:         code,
		Name:         name,
		Checksum:     "",
		DiscountRate: 0.0,
		Label:        "",
		CreatedAt:    0,
		Cost:         0.0,
		Status:       ForecastRunBaselineStatusCreated,
	}
}

// ForecastRunBaselineRule is a rule a forecast run baseline must pass. Check returns its problems, or none.
type ForecastRunBaselineRule interface {
	Check(item *ForecastRunBaseline) []string
}

type ForecastRunBaselineRequiredLabelRule struct {
	Message string
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineRequiredLabelRule)(nil)

func (f *ForecastRunBaselineRequiredLabelRule) Check(item *ForecastRunBaseline) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineAllowedCodeRule)(nil)

func (f *ForecastRunBaselineAllowedCodeRule) Check(item *ForecastRunBaseline) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type ForecastRunBaselineNameLengthRule struct {
	MaxLength int
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineNameLengthRule)(nil)

func (f *ForecastRunBaselineNameLengthRule) Check(item *ForecastRunBaseline) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunBaselineCostRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineCostRangeRule)(nil)

func (f *ForecastRunBaselineCostRangeRule) Check(item *ForecastRunBaseline) []string {
	value := item.Cost
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunBaselineDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineDiscountRateRangeRule)(nil)

func (f *ForecastRunBaselineDiscountRateRangeRule) Check(item *ForecastRunBaseline) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, f.Max))
	}
	return problems
}

type ForecastRunBaselineCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunBaselineRule = (*ForecastRunBaselineCodePrefixRule)(nil)

func (f *ForecastRunBaselineCodePrefixRule) Check(item *ForecastRunBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// ForecastRunBaselineValidator runs every rule of a forecast run baseline.
type ForecastRunBaselineValidator struct {
	Rules []ForecastRunBaselineRule
}

func (f *ForecastRunBaselineValidator) Validate(item *ForecastRunBaseline) []string {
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

func (f *ForecastRunBaselineValidator) RequireValid(item *ForecastRunBaseline) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunBaselineValidator) ValidateAll(items []*ForecastRunBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunBaselineValidator() *ForecastRunBaselineValidator {
	return &ForecastRunBaselineValidator{
		Rules: []ForecastRunBaselineRule{
			&ForecastRunBaselineRequiredLabelRule{Message: "forecast run baseline needs an entry"},
			&ForecastRunBaselineAllowedCodeRule{Allowed: []string{"rolling", "default", "default"}},
			&ForecastRunBaselineNameLengthRule{MaxLength: 1000},
			&ForecastRunBaselineCostRangeRule{Min: 4.4, Max: 3107.0},
			&ForecastRunBaselineDiscountRateRangeRule{Min: 9.5, Max: 3009.6},
			&ForecastRunBaselineCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ForecastRunBaselineStore keeps forecast run baselines by code.
type ForecastRunBaselineStore interface {
	Find(code string) (*ForecastRunBaseline, bool)
	Save(item *ForecastRunBaseline)
	Remove(code string) bool
	List() []*ForecastRunBaseline
}

// MemoryForecastRunBaselineStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunBaselineStore struct {
	Items map[string]*ForecastRunBaseline
	Order []string
}

var _ ForecastRunBaselineStore = (*MemoryForecastRunBaselineStore)(nil)

func (m *MemoryForecastRunBaselineStore) Find(code string) (*ForecastRunBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunBaselineStore) Save(item *ForecastRunBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunBaselineStore) Remove(code string) bool {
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

func (m *MemoryForecastRunBaselineStore) List() []*ForecastRunBaseline {
	out := []*ForecastRunBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunBaselineStore() ForecastRunBaselineStore {
	return &MemoryForecastRunBaselineStore{Items: map[string]*ForecastRunBaseline{}, Order: []string{}}
}

// CachedForecastRunBaselineStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunBaselineStore struct {
	Inner  ForecastRunBaselineStore
	Cache  *cache.TTLCache[*ForecastRunBaseline]
	Hits   int
	Misses int
}

var _ ForecastRunBaselineStore = (*CachedForecastRunBaselineStore)(nil)

func (c *CachedForecastRunBaselineStore) Find(code string) (*ForecastRunBaseline, bool) {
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

func (c *CachedForecastRunBaselineStore) Save(item *ForecastRunBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunBaselineStore) List() []*ForecastRunBaseline {
	return c.Inner.List()
}

func NewCachedForecastRunBaselineStore(inner ForecastRunBaselineStore, ttl int, clockValue clock.Clock) ForecastRunBaselineStore {
	return &CachedForecastRunBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunBaselineQuery selects forecast run baselines. Empty fields match all.
type ForecastRunBaselineQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (f *ForecastRunBaselineQuery) Matches(item *ForecastRunBaseline) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.CreatedAt < f.MinCreatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunBaselineQuery) Apply(items []*ForecastRunBaseline) []*ForecastRunBaseline {
	matched := collections.Filter(items, func(candidate *ForecastRunBaseline) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunBaselines(store ForecastRunBaselineStore, query *ForecastRunBaselineQuery) []*ForecastRunBaseline {
	return query.Apply(store.List())
}

// ForecastRunBaselineView how screens and exports show a forecast run baseline.
type ForecastRunBaselineView struct {
	CodeText         string
	Name             string
	ChecksumText     string
	DiscountRateText string
	Label            string
	CreatedAtText    string
	Cost             string
	StatusLabel      string
}

func ToForecastRunBaselineView(item *ForecastRunBaseline) *ForecastRunBaselineView {
	return &ForecastRunBaselineView{
		CodeText:         item.Code,
		Name:             item.Name,
		ChecksumText:     item.Checksum,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Label:            text.Truncate(item.Label, 40),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunBaselineViews(items []*ForecastRunBaseline) []*ForecastRunBaselineView {
	views := []*ForecastRunBaselineView{}
	for _, item := range items {
		views = append(views, ToForecastRunBaselineView(item))
	}
	return views
}

func SumForecastRunBaselineView(view *ForecastRunBaselineView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedDiscountRate + float64(parsedCreatedAt) + parsedCost, nil
}

// ForecastRunBaselineReport totals of forecast run baselines by name.
type ForecastRunBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunBaselineReport) Render() string {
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

func BuildForecastRunBaselineReport(title string, items []*ForecastRunBaseline, clockValue clock.Clock) *ForecastRunBaselineReport {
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
	return &ForecastRunBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ForecastRunBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ForecastRunBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ForecastRunBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeForecastRunBaselineCode puts a forecast run baseline code in its canonical FRB- form.
func NormalizeForecastRunBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRB-") {
		return clean
	}
	return fmt.Sprintf("FRB-%v", strings.ReplaceAll(clean, " ", "-"))
}
