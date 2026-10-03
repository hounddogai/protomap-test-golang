// Package draft holds the onboarding draft records of vendorhub's onboarding work, and the rules, stores, and
// calculations around them.
package draft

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

// OnboardingDraftStatus where a onboarding draft is in its life cycle.
type OnboardingDraftStatus string

const (
	OnboardingDraftStatusOpen     OnboardingDraftStatus = "open"
	OnboardingDraftStatusInReview OnboardingDraftStatus = "in_review"
	OnboardingDraftStatusResolved OnboardingDraftStatus = "resolved"
	OnboardingDraftStatusReopened OnboardingDraftStatus = "reopened"
	OnboardingDraftStatusArchived OnboardingDraftStatus = "archived"
)

// OnboardingDraft is a onboarding draft. Its code is unique within a tenant.
type OnboardingDraft struct {
	Code       string
	Label      string
	TaxCode    string
	Visible    bool
	Category   string
	MarginRate float64
	ListPrice  float64
	CreatedAt  int
	Cost       float64
	Timezone   string
	Status     OnboardingDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingDraft) IsTerminal() bool {
	switch o.Status {
	case OnboardingDraftStatusArchived:
		return true
	}
	return false
}

func (o *OnboardingDraft) CanMoveTo(next OnboardingDraftStatus) bool {
	switch o.Status {
	case OnboardingDraftStatusOpen:
		return next == OnboardingDraftStatusArchived
	case OnboardingDraftStatusInReview:
		switch next {
		case OnboardingDraftStatusResolved, OnboardingDraftStatusReopened:
			return true
		}
		return false
	case OnboardingDraftStatusResolved:
		switch next {
		case OnboardingDraftStatusReopened:
			return true
		}
		return false
	case OnboardingDraftStatusReopened:
		return next == OnboardingDraftStatusArchived
	}
	return false
}

func (o *OnboardingDraft) MoveTo(next OnboardingDraftStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding draft %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "onboarding draft", o.Code)
}

func (o *OnboardingDraft) EffectiveLoad() float64 {
	return math.Round((o.ListPrice-o.MarginRate)*100) / 100
}

func (o *OnboardingDraft) Copy() *OnboardingDraft {
	return &OnboardingDraft{
		Code:       o.Code,
		Label:      o.Label,
		TaxCode:    o.TaxCode,
		Visible:    o.Visible,
		Category:   o.Category,
		MarginRate: o.MarginRate,
		ListPrice:  o.ListPrice,
		CreatedAt:  o.CreatedAt,
		Cost:       o.Cost,
		Timezone:   o.Timezone,
		Status:     o.Status,
	}
}

func (o *OnboardingDraft) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOnboardingDraft starts a onboarding draft in status open.
func NewOnboardingDraft(code string, label string) *OnboardingDraft {
	return &OnboardingDraft{
		Code:       code,
		Label:      label,
		TaxCode:    "",
		Visible:    false,
		Category:   "",
		MarginRate: 0.0,
		ListPrice:  0.0,
		CreatedAt:  0,
		Cost:       0.0,
		Timezone:   "",
		Status:     OnboardingDraftStatusOpen,
	}
}

// OnboardingDraftRule is a rule a onboarding draft must pass. Check returns its problems, or none.
type OnboardingDraftRule interface {
	Check(item *OnboardingDraft) []string
}

type OnboardingDraftRequiredTaxCodeRule struct {
	Message string
}

var _ OnboardingDraftRule = (*OnboardingDraftRequiredTaxCodeRule)(nil)

func (o *OnboardingDraftRequiredTaxCodeRule) Check(item *OnboardingDraft) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingDraftLabelLengthRule struct {
	MaxLength int
}

var _ OnboardingDraftRule = (*OnboardingDraftLabelLengthRule)(nil)

func (o *OnboardingDraftLabelLengthRule) Check(item *OnboardingDraft) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingDraftCodePrefixRule struct {
	Prefix string
}

var _ OnboardingDraftRule = (*OnboardingDraftCodePrefixRule)(nil)

func (o *OnboardingDraftCodePrefixRule) Check(item *OnboardingDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingDraftCategoryLengthRule struct {
	MaxLength int
}

var _ OnboardingDraftRule = (*OnboardingDraftCategoryLengthRule)(nil)

func (o *OnboardingDraftCategoryLengthRule) Check(item *OnboardingDraft) []string {
	size := len(item.Category)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingDraftMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingDraftRule = (*OnboardingDraftMarginRateRangeRule)(nil)

func (o *OnboardingDraftMarginRateRangeRule) Check(item *OnboardingDraft) []string {
	value := item.MarginRate
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingDraftCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingDraftRule = (*OnboardingDraftCodeLengthRule)(nil)

func (o *OnboardingDraftCodeLengthRule) Check(item *OnboardingDraft) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OnboardingDraftValidator runs every rule of a onboarding draft.
type OnboardingDraftValidator struct {
	Rules []OnboardingDraftRule
}

func (o *OnboardingDraftValidator) Validate(item *OnboardingDraft) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingDraftValidator) RequireValid(item *OnboardingDraft) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingDraftValidator) ValidateAll(items []*OnboardingDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingDraftValidator() *OnboardingDraftValidator {
	return &OnboardingDraftValidator{
		Rules: []OnboardingDraftRule{
			&OnboardingDraftRequiredTaxCodeRule{Message: "onboarding draft needs an entry"},
			&OnboardingDraftLabelLengthRule{MaxLength: 32},
			&OnboardingDraftCodePrefixRule{Prefix: "X"},
			&OnboardingDraftCategoryLengthRule{MaxLength: 86400},
			&OnboardingDraftMarginRateRangeRule{Min: 5.5, Max: 4618.9},
			&OnboardingDraftCodeLengthRule{MaxLength: 3600},
		},
	}
}

// OnboardingDraftStore keeps onboarding drafts by code.
type OnboardingDraftStore interface {
	Find(code string) (*OnboardingDraft, bool)
	Save(item *OnboardingDraft)
	Remove(code string) bool
	List() []*OnboardingDraft
}

// MemoryOnboardingDraftStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingDraftStore struct {
	Items map[string]*OnboardingDraft
	Order []string
}

var _ OnboardingDraftStore = (*MemoryOnboardingDraftStore)(nil)

func (m *MemoryOnboardingDraftStore) Find(code string) (*OnboardingDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingDraftStore) Save(item *OnboardingDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingDraftStore) Remove(code string) bool {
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

func (m *MemoryOnboardingDraftStore) List() []*OnboardingDraft {
	out := []*OnboardingDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingDraftStore() OnboardingDraftStore {
	return &MemoryOnboardingDraftStore{Items: map[string]*OnboardingDraft{}, Order: []string{}}
}

// CachedOnboardingDraftStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingDraftStore struct {
	Inner  OnboardingDraftStore
	Cache  *cache.TTLCache[*OnboardingDraft]
	Hits   int
	Misses int
}

var _ OnboardingDraftStore = (*CachedOnboardingDraftStore)(nil)

func (c *CachedOnboardingDraftStore) Find(code string) (*OnboardingDraft, bool) {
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

func (c *CachedOnboardingDraftStore) Save(item *OnboardingDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingDraftStore) List() []*OnboardingDraft {
	return c.Inner.List()
}

func NewCachedOnboardingDraftStore(inner OnboardingDraftStore, ttl int, clockValue clock.Clock) OnboardingDraftStore {
	return &CachedOnboardingDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingDraftQuery selects onboarding drafts. Empty fields match all.
type OnboardingDraftQuery struct {
	Category string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (o *OnboardingDraftQuery) Matches(item *OnboardingDraft) bool {
	if o.Category != "" && text.Normalize(item.Category) != text.Normalize(o.Category) {
		return false
	}
	if item.Cost < o.MinCost {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingDraftQuery) Apply(items []*OnboardingDraft) []*OnboardingDraft {
	matched := collections.Filter(items, func(candidate *OnboardingDraft) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingDrafts(store OnboardingDraftStore, query *OnboardingDraftQuery) []*OnboardingDraft {
	return query.Apply(store.List())
}

// OnboardingDraftStep is one step of the onboarding draft calculation.
type OnboardingDraftStep interface {
	Describe() string
	Adjust(item *OnboardingDraft, value float64) float64
}

type CategoryOnboardingDraftAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingDraftStep = (*CategoryOnboardingDraftAdjuster)(nil)

func (c *CategoryOnboardingDraftAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryOnboardingDraftAdjuster) Adjust(item *OnboardingDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumOnboardingDraftAdjuster struct {
	Minimum float64
}

var _ OnboardingDraftStep = (*MinimumOnboardingDraftAdjuster)(nil)

func (m *MinimumOnboardingDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingDraftAdjuster) Adjust(item *OnboardingDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedOnboardingDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingDraftStep = (*FlaggedOnboardingDraftAdjuster)(nil)

func (f *FlaggedOnboardingDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingDraftAdjuster) Adjust(item *OnboardingDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OnboardingDraftEngine runs the onboarding draft steps in order and keeps a trace of each.
type OnboardingDraftEngine struct {
	Steps   []OnboardingDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingDraftEngine) Compute(item *OnboardingDraft) float64 {
	current := item.EffectiveLoad()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingDraftEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingDraftEngine) EvaluateAll(items []*OnboardingDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingDraftEngine(flagsValue *flags.Registry) *OnboardingDraftEngine {
	return &OnboardingDraftEngine{
		Steps: []OnboardingDraftStep{
			&CategoryOnboardingDraftAdjuster{Factors: map[string]float64{"retail": 1.25, "central": 1.29}},
			&MinimumOnboardingDraftAdjuster{Minimum: 20.8},
			&FlaggedOnboardingDraftAdjuster{Flags: flagsValue, Flag: "onboarding-draft-tiered", Percent: 7.1},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 37002.9,
	}
}

// OnboardingDraftView how screens and exports show a onboarding draft.
type OnboardingDraftView struct {
	Code        string
	Label       string
	TaxCodeText string
	Visible     string
	Category    string
	MarginRate  string
	ListPrice   string
	CreatedAt   string
	Cost        string
	Timezone    string
	StatusLabel string
}

func ToOnboardingDraftView(item *OnboardingDraft) *OnboardingDraftView {
	return &OnboardingDraftView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 64),
		TaxCodeText: text.Truncate(item.TaxCode, 80),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Category:    item.Category,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingDraftViews(items []*OnboardingDraft) []*OnboardingDraftView {
	views := []*OnboardingDraftView{}
	for _, item := range items {
		views = append(views, ToOnboardingDraftView(item))
	}
	return views
}

func SumOnboardingDraftView(view *OnboardingDraftView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedMarginRate + parsedListPrice + float64(parsedCreatedAt), nil
}

// OnboardingDraftReport totals of onboarding drafts by category.
type OnboardingDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingDraftReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingDraftReport(title string, items []*OnboardingDraft, clockValue clock.Clock) *OnboardingDraftReport {
	groups := collections.GroupBy(items, func(entry *OnboardingDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingDraft) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyOnboardingDraft names the band a onboarding draft score falls in.
func ClassifyOnboardingDraft(score float64) string {
	if score < 57.7 {
		return "elevated"
	}
	if score < 60.5 {
		return "critical"
	}
	if score < 93.1 {
		return "low"
	}
	return "medium"
}

// OnboardingDraftBudgetFit counts how many amounts fit in a budget of 15760.0, in order.
func OnboardingDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15760.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
