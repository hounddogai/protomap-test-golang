package digest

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

// LegacyPlanogramAgreementStatus where a legacy planogram agreement is in its life cycle.
type LegacyPlanogramAgreementStatus string

const (
	LegacyPlanogramAgreementStatusOpen     LegacyPlanogramAgreementStatus = "open"
	LegacyPlanogramAgreementStatusInReview LegacyPlanogramAgreementStatus = "in_review"
	LegacyPlanogramAgreementStatusResolved LegacyPlanogramAgreementStatus = "resolved"
	LegacyPlanogramAgreementStatusReopened LegacyPlanogramAgreementStatus = "reopened"
	LegacyPlanogramAgreementStatusArchived LegacyPlanogramAgreementStatus = "archived"
)

// LegacyPlanogramAgreement is one legacy planogram agreement, with what the planners need to act on it.
type LegacyPlanogramAgreement struct {
	Code         string
	Name         string
	OwnerID      string
	DiscountRate float64
	Timezone     string
	Minimum      float64
	StoreID      string
	ExternalRef  string
	Threshold    float64
	UpdatedAt    int
	Attributes   map[string]string
	Status       LegacyPlanogramAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyPlanogramAgreement) IsTerminal() bool {
	switch l.Status {
	case LegacyPlanogramAgreementStatusArchived:
		return true
	}
	return false
}

func (l *LegacyPlanogramAgreement) CanMoveTo(next LegacyPlanogramAgreementStatus) bool {
	switch l.Status {
	case LegacyPlanogramAgreementStatusOpen:
		switch next {
		case LegacyPlanogramAgreementStatusResolved, LegacyPlanogramAgreementStatusReopened:
			return true
		}
		return false
	case LegacyPlanogramAgreementStatusInReview:
		return next == LegacyPlanogramAgreementStatusArchived
	case LegacyPlanogramAgreementStatusResolved:
		switch next {
		case LegacyPlanogramAgreementStatusReopened:
			return true
		}
		return false
	case LegacyPlanogramAgreementStatusReopened:
		switch next {
		case LegacyPlanogramAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyPlanogramAgreement) MoveTo(next LegacyPlanogramAgreementStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy planogram agreement %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyPlanogramAgreement) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyPlanogramAgreement) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyPlanogramAgreement) ProjectedTotal() float64 {
	return math.Round(l.DiscountRate*l.Minimum*100) / 100
}

func (l *LegacyPlanogramAgreement) Copy() *LegacyPlanogramAgreement {
	return &LegacyPlanogramAgreement{
		Code:         l.Code,
		Name:         l.Name,
		OwnerID:      l.OwnerID,
		DiscountRate: l.DiscountRate,
		Timezone:     l.Timezone,
		Minimum:      l.Minimum,
		StoreID:      l.StoreID,
		ExternalRef:  l.ExternalRef,
		Threshold:    l.Threshold,
		UpdatedAt:    l.UpdatedAt,
		Attributes:   l.Attributes,
		Status:       l.Status,
	}
}

func (l *LegacyPlanogramAgreement) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyPlanogramAgreement starts a legacy planogram agreement in status open.
func NewLegacyPlanogramAgreement(code string, name string) *LegacyPlanogramAgreement {
	return &LegacyPlanogramAgreement{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		DiscountRate: 0.0,
		Timezone:     "",
		Minimum:      0.0,
		StoreID:      "",
		ExternalRef:  "",
		Threshold:    0.0,
		UpdatedAt:    0,
		Attributes:   map[string]string{},
		Status:       LegacyPlanogramAgreementStatusOpen,
	}
}

// LegacyPlanogramAgreementRule is a rule a legacy planogram agreement must pass. Check returns its problems,
// or none.
type LegacyPlanogramAgreementRule interface {
	Check(item *LegacyPlanogramAgreement) []string
}

type LegacyPlanogramAgreementDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyPlanogramAgreementRule = (*LegacyPlanogramAgreementDiscountRateRangeRule)(nil)

func (l *LegacyPlanogramAgreementDiscountRateRangeRule) Check(item *LegacyPlanogramAgreement) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyPlanogramAgreementAllowedOwnerIDRule struct {
	Allowed []string
}

var _ LegacyPlanogramAgreementRule = (*LegacyPlanogramAgreementAllowedOwnerIDRule)(nil)

func (l *LegacyPlanogramAgreementAllowedOwnerIDRule) Check(item *LegacyPlanogramAgreement) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is too long", item.OwnerID)}
	}
	return []string{}
}

type LegacyPlanogramAgreementRequiredTimezoneRule struct {
	Message string
}

var _ LegacyPlanogramAgreementRule = (*LegacyPlanogramAgreementRequiredTimezoneRule)(nil)

func (l *LegacyPlanogramAgreementRequiredTimezoneRule) Check(item *LegacyPlanogramAgreement) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyPlanogramAgreementTimezoneLengthRule struct {
	MaxLength int
}

var _ LegacyPlanogramAgreementRule = (*LegacyPlanogramAgreementTimezoneLengthRule)(nil)

func (l *LegacyPlanogramAgreementTimezoneLengthRule) Check(item *LegacyPlanogramAgreement) []string {
	size := len(item.Timezone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPlanogramAgreementCodeLengthRule struct {
	MaxLength int
}

var _ LegacyPlanogramAgreementRule = (*LegacyPlanogramAgreementCodeLengthRule)(nil)

func (l *LegacyPlanogramAgreementCodeLengthRule) Check(item *LegacyPlanogramAgreement) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyPlanogramAgreementValidator runs every rule of a legacy planogram agreement.
type LegacyPlanogramAgreementValidator struct {
	Rules []LegacyPlanogramAgreementRule
}

func (l *LegacyPlanogramAgreementValidator) Validate(item *LegacyPlanogramAgreement) []string {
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

func (l *LegacyPlanogramAgreementValidator) RequireValid(item *LegacyPlanogramAgreement) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyPlanogramAgreementValidator) ValidateAll(items []*LegacyPlanogramAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyPlanogramAgreementValidator() *LegacyPlanogramAgreementValidator {
	return &LegacyPlanogramAgreementValidator{
		Rules: []LegacyPlanogramAgreementRule{
			&LegacyPlanogramAgreementDiscountRateRangeRule{Min: 5.1, Max: 4299.7},
			&LegacyPlanogramAgreementAllowedOwnerIDRule{Allowed: []string{"primary", "primary"}},
			&LegacyPlanogramAgreementRequiredTimezoneRule{Message: "legacy planogram agreement needs a value"},
			&LegacyPlanogramAgreementTimezoneLengthRule{MaxLength: 80},
			&LegacyPlanogramAgreementCodeLengthRule{MaxLength: 16},
		},
	}
}

// LegacyPlanogramAgreementStore keeps legacy planogram agreements by code.
type LegacyPlanogramAgreementStore interface {
	Find(code string) (*LegacyPlanogramAgreement, bool)
	Save(item *LegacyPlanogramAgreement)
	Remove(code string) bool
	List() []*LegacyPlanogramAgreement
}

// MemoryLegacyPlanogramAgreementStore keeps records in memory, in the order they were first saved.
type MemoryLegacyPlanogramAgreementStore struct {
	Items map[string]*LegacyPlanogramAgreement
	Order []string
}

var _ LegacyPlanogramAgreementStore = (*MemoryLegacyPlanogramAgreementStore)(nil)

func (m *MemoryLegacyPlanogramAgreementStore) Find(code string) (*LegacyPlanogramAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyPlanogramAgreementStore) Save(item *LegacyPlanogramAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyPlanogramAgreementStore) Remove(code string) bool {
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

func (m *MemoryLegacyPlanogramAgreementStore) List() []*LegacyPlanogramAgreement {
	out := []*LegacyPlanogramAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyPlanogramAgreementStore() LegacyPlanogramAgreementStore {
	return &MemoryLegacyPlanogramAgreementStore{
		Items: map[string]*LegacyPlanogramAgreement{},
		Order: []string{},
	}
}

// CachedLegacyPlanogramAgreementStore serves reads from a short-lived cache in front of another store.
type CachedLegacyPlanogramAgreementStore struct {
	Inner  LegacyPlanogramAgreementStore
	Cache  *cache.TTLCache[*LegacyPlanogramAgreement]
	Hits   int
	Misses int
}

var _ LegacyPlanogramAgreementStore = (*CachedLegacyPlanogramAgreementStore)(nil)

func (c *CachedLegacyPlanogramAgreementStore) Find(code string) (*LegacyPlanogramAgreement, bool) {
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

func (c *CachedLegacyPlanogramAgreementStore) Save(item *LegacyPlanogramAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyPlanogramAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyPlanogramAgreementStore) List() []*LegacyPlanogramAgreement {
	return c.Inner.List()
}

func NewCachedLegacyPlanogramAgreementStore(inner LegacyPlanogramAgreementStore, ttl int, clockValue clock.Clock) LegacyPlanogramAgreementStore {
	return &CachedLegacyPlanogramAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyPlanogramAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyPlanogramAgreementQuery selects legacy planogram agreements. Empty fields match all.
type LegacyPlanogramAgreementQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (l *LegacyPlanogramAgreementQuery) Matches(item *LegacyPlanogramAgreement) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Minimum < l.MinMinimum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyPlanogramAgreementQuery) Apply(items []*LegacyPlanogramAgreement) []*LegacyPlanogramAgreement {
	matched := collections.Filter(items, func(candidate *LegacyPlanogramAgreement) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyPlanogramAgreements(store LegacyPlanogramAgreementStore, query *LegacyPlanogramAgreementQuery) []*LegacyPlanogramAgreement {
	return query.Apply(store.List())
}

// LegacyPlanogramAgreementAdjuster is one step of the legacy planogram agreement calculation.
type LegacyPlanogramAgreementAdjuster interface {
	Describe() string
	Adjust(item *LegacyPlanogramAgreement, value float64) float64
}

type RoundingLegacyPlanogramAgreementAdjuster struct {
	Step float64
}

var _ LegacyPlanogramAgreementAdjuster = (*RoundingLegacyPlanogramAgreementAdjuster)(nil)

func (r *RoundingLegacyPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyPlanogramAgreementAdjuster) Adjust(item *LegacyPlanogramAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapLegacyPlanogramAgreementAdjuster struct {
	Cap float64
}

var _ LegacyPlanogramAgreementAdjuster = (*CapLegacyPlanogramAgreementAdjuster)(nil)

func (c *CapLegacyPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyPlanogramAgreementAdjuster) Adjust(item *LegacyPlanogramAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type NameLegacyPlanogramAgreementAdjuster struct {
	Factors map[string]float64
}

var _ LegacyPlanogramAgreementAdjuster = (*NameLegacyPlanogramAgreementAdjuster)(nil)

func (n *NameLegacyPlanogramAgreementAdjuster) Describe() string {
	return "by name"
}

func (n *NameLegacyPlanogramAgreementAdjuster) Adjust(item *LegacyPlanogramAgreement, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLegacyPlanogramAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyPlanogramAgreementAdjuster = (*TieredLegacyPlanogramAgreementAdjuster)(nil)

func (tlpaa *TieredLegacyPlanogramAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpaa.Bounds))
}

func (tlpaa *TieredLegacyPlanogramAgreementAdjuster) Adjust(item *LegacyPlanogramAgreement, value float64) float64 {
	for index := range len(tlpaa.Bounds) {
		if value <= tlpaa.Bounds[index] && index < len(tlpaa.Rates) {
			return value * tlpaa.Rates[index]
		}
	}
	return value
}

// LegacyPlanogramAgreementEngine runs the legacy planogram agreement steps in order and keeps a trace of
// each.
type LegacyPlanogramAgreementEngine struct {
	Steps   []LegacyPlanogramAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyPlanogramAgreementEngine) Evaluate(item *LegacyPlanogramAgreement) float64 {
	current := item.ProjectedTotal()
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

func (l *LegacyPlanogramAgreementEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyPlanogramAgreementEngine) EvaluateAll(items []*LegacyPlanogramAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyPlanogramAgreementEngine() *LegacyPlanogramAgreementEngine {
	return &LegacyPlanogramAgreementEngine{
		Steps: []LegacyPlanogramAgreementAdjuster{
			&RoundingLegacyPlanogramAgreementAdjuster{Step: 1.0},
			&CapLegacyPlanogramAgreementAdjuster{Cap: 23483.0},
			&NameLegacyPlanogramAgreementAdjuster{Factors: map[string]float64{"south": 1.34, "online": 1.09}},
			&TieredLegacyPlanogramAgreementAdjuster{
				Bounds: []float64{4701.0, 6242.0, 7182.0},
				Rates:  []float64{0.99, 0.92, 1.19},
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 82444.6,
	}
}

// LegacyPlanogramAgreementView how screens and exports show a legacy planogram agreement.
type LegacyPlanogramAgreementView struct {
	CodeText         string
	NameText         string
	OwnerID          string
	DiscountRateText string
	Timezone         string
	Minimum          string
	StoreID          string
	ExternalRefText  string
	Threshold        string
	UpdatedAt        string
	StatusLabel      string
}

func ToLegacyPlanogramAgreementView(item *LegacyPlanogramAgreement) *LegacyPlanogramAgreementView {
	return &LegacyPlanogramAgreementView{
		CodeText:         item.Code,
		NameText:         item.Name,
		OwnerID:          text.Truncate(item.OwnerID, 40),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Timezone:         item.Timezone,
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StoreID:          text.Truncate(item.StoreID, 40),
		ExternalRefText:  item.ExternalRef,
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyPlanogramAgreementViews(items []*LegacyPlanogramAgreement) []*LegacyPlanogramAgreementView {
	views := []*LegacyPlanogramAgreementView{}
	for _, item := range items {
		views = append(views, ToLegacyPlanogramAgreementView(item))
	}
	return views
}

func SumLegacyPlanogramAgreementView(view *LegacyPlanogramAgreementView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedDiscountRate + parsedMinimum + parsedThreshold, nil
}

// LegacyPlanogramAgreementReport totals of legacy planogram agreements by name.
type LegacyPlanogramAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyPlanogramAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyPlanogramAgreementReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLegacyPlanogramAgreementReport(title string, items []*LegacyPlanogramAgreement, clockValue clock.Clock) *LegacyPlanogramAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &LegacyPlanogramAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLegacyPlanogramAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LegacyPlanogramAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// LegacyPlanogramAgreementBudgetFit counts how many amounts fit in a budget of 85987.0, in order.
func LegacyPlanogramAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85987.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LegacyPlanogramAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
