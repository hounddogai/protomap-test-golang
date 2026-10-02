package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationThresholdStatus where a localization threshold is in its life cycle.
type LocalizationThresholdStatus string

const (
	LocalizationThresholdStatusOpen     LocalizationThresholdStatus = "open"
	LocalizationThresholdStatusInReview LocalizationThresholdStatus = "in_review"
	LocalizationThresholdStatusResolved LocalizationThresholdStatus = "resolved"
	LocalizationThresholdStatusReopened LocalizationThresholdStatus = "reopened"
	LocalizationThresholdStatusArchived LocalizationThresholdStatus = "archived"
)

// LocalizationThreshold is the record of a localization threshold and its current status.
type LocalizationThreshold struct {
	Code      string
	Title     string
	PackSize  int
	Archived  bool
	Weight    float64
	Threshold float64
	Brand     string
	ListPrice float64
	Status    LocalizationThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationThreshold) IsTerminal() bool {
	switch l.Status {
	case LocalizationThresholdStatusArchived:
		return true
	}
	return false
}

func (l *LocalizationThreshold) CanMoveTo(next LocalizationThresholdStatus) bool {
	switch l.Status {
	case LocalizationThresholdStatusOpen:
		return next == LocalizationThresholdStatusInReview || next == LocalizationThresholdStatusArchived
	case LocalizationThresholdStatusInReview:
		switch next {
		case LocalizationThresholdStatusReopened:
			return true
		}
		return false
	case LocalizationThresholdStatusResolved:
		return next == LocalizationThresholdStatusReopened || next == LocalizationThresholdStatusArchived
	case LocalizationThresholdStatusReopened:
		return next == LocalizationThresholdStatusArchived
	}
	return false
}

func (l *LocalizationThreshold) MoveTo(next LocalizationThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationThreshold) Label() string {
	return fmt.Sprintf("%v %v", "localization threshold", l.Code)
}

func (l *LocalizationThreshold) WeightedExposure() float64 {
	return math.Round((float64(l.PackSize)-l.Weight)*100) / 100
}

func (l *LocalizationThreshold) Copy() *LocalizationThreshold {
	return &LocalizationThreshold{
		Code:      l.Code,
		Title:     l.Title,
		PackSize:  l.PackSize,
		Archived:  l.Archived,
		Weight:    l.Weight,
		Threshold: l.Threshold,
		Brand:     l.Brand,
		ListPrice: l.ListPrice,
		Status:    l.Status,
	}
}

func (l *LocalizationThreshold) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLocalizationThreshold starts a localization threshold in status open.
func NewLocalizationThreshold(code string, title string) *LocalizationThreshold {
	return &LocalizationThreshold{
		Code:      code,
		Title:     title,
		PackSize:  0,
		Archived:  false,
		Weight:    0.0,
		Threshold: 0.0,
		Brand:     "",
		ListPrice: 0.0,
		Status:    LocalizationThresholdStatusOpen,
	}
}

// LocalizationThresholdRule is a rule a localization threshold must pass. Check returns its problems, or
// none.
type LocalizationThresholdRule interface {
	Check(item *LocalizationThreshold) []string
}

type LocalizationThresholdWeightRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationThresholdRule = (*LocalizationThresholdWeightRangeRule)(nil)

func (l *LocalizationThresholdWeightRangeRule) Check(item *LocalizationThreshold) []string {
	value := item.Weight
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationThresholdListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationThresholdRule = (*LocalizationThresholdListPriceRangeRule)(nil)

func (l *LocalizationThresholdListPriceRangeRule) Check(item *LocalizationThreshold) []string {
	value := item.ListPrice
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationThresholdPackSizeRangeRule struct {
	Min int
	Max int
}

var _ LocalizationThresholdRule = (*LocalizationThresholdPackSizeRangeRule)(nil)

func (l *LocalizationThresholdPackSizeRangeRule) Check(item *LocalizationThreshold) []string {
	value := item.PackSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationThresholdBrandLengthRule struct {
	MaxLength int
}

var _ LocalizationThresholdRule = (*LocalizationThresholdBrandLengthRule)(nil)

func (l *LocalizationThresholdBrandLengthRule) Check(item *LocalizationThreshold) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationThresholdRequiredBrandRule struct {
	Message string
}

var _ LocalizationThresholdRule = (*LocalizationThresholdRequiredBrandRule)(nil)

func (l *LocalizationThresholdRequiredBrandRule) Check(item *LocalizationThreshold) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationThresholdValidator runs every rule of a localization threshold.
type LocalizationThresholdValidator struct {
	Rules []LocalizationThresholdRule
}

func (l *LocalizationThresholdValidator) Validate(item *LocalizationThreshold) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationThresholdValidator) RequireValid(item *LocalizationThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationThresholdValidator) ValidateAll(items []*LocalizationThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationThresholdValidator() *LocalizationThresholdValidator {
	return &LocalizationThresholdValidator{
		Rules: []LocalizationThresholdRule{
			&LocalizationThresholdWeightRangeRule{Min: 1.9, Max: 3958.5},
			&LocalizationThresholdListPriceRangeRule{Min: 0.8, Max: 2215.3},
			&LocalizationThresholdPackSizeRangeRule{Min: 120, Max: 3600},
			&LocalizationThresholdBrandLengthRule{MaxLength: 32},
			&LocalizationThresholdRequiredBrandRule{Message: "localization threshold needs this field"},
		},
	}
}

// LocalizationThresholdStore keeps localization thresholds by code.
type LocalizationThresholdStore interface {
	Find(code string) (*LocalizationThreshold, bool)
	Save(item *LocalizationThreshold)
	Remove(code string) bool
	List() []*LocalizationThreshold
}

// MemoryLocalizationThresholdStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationThresholdStore struct {
	Items map[string]*LocalizationThreshold
	Order []string
}

var _ LocalizationThresholdStore = (*MemoryLocalizationThresholdStore)(nil)

func (m *MemoryLocalizationThresholdStore) Find(code string) (*LocalizationThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationThresholdStore) Save(item *LocalizationThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationThresholdStore) Remove(code string) bool {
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

func (m *MemoryLocalizationThresholdStore) List() []*LocalizationThreshold {
	out := []*LocalizationThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationThresholdStore() LocalizationThresholdStore {
	return &MemoryLocalizationThresholdStore{Items: map[string]*LocalizationThreshold{}, Order: []string{}}
}

// CachedLocalizationThresholdStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationThresholdStore struct {
	Inner  LocalizationThresholdStore
	Cache  *cache.TTLCache[*LocalizationThreshold]
	Hits   int
	Misses int
}

var _ LocalizationThresholdStore = (*CachedLocalizationThresholdStore)(nil)

func (c *CachedLocalizationThresholdStore) Find(code string) (*LocalizationThreshold, bool) {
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

func (c *CachedLocalizationThresholdStore) Save(item *LocalizationThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationThresholdStore) List() []*LocalizationThreshold {
	return c.Inner.List()
}

func NewCachedLocalizationThresholdStore(inner LocalizationThresholdStore, ttl int, clockValue clock.Clock) LocalizationThresholdStore {
	return &CachedLocalizationThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationThresholdQuery selects localization thresholds. Empty fields match all.
type LocalizationThresholdQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LocalizationThresholdQuery) Matches(item *LocalizationThreshold) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationThresholdQuery) Apply(items []*LocalizationThreshold) []*LocalizationThreshold {
	matched := collections.Filter(items, func(candidate *LocalizationThreshold) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationThresholds(store LocalizationThresholdStore, query *LocalizationThresholdQuery) []*LocalizationThreshold {
	return query.Apply(store.List())
}

// LocalizationThresholdFactor is one step of the localization threshold calculation.
type LocalizationThresholdFactor interface {
	Describe() string
	Adjust(item *LocalizationThreshold, value float64) float64
}

type PercentLocalizationThresholdAdjuster struct {
	Percent float64
}

var _ LocalizationThresholdFactor = (*PercentLocalizationThresholdAdjuster)(nil)

func (p *PercentLocalizationThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationThresholdAdjuster) Adjust(item *LocalizationThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLocalizationThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationThresholdFactor = (*TieredLocalizationThresholdAdjuster)(nil)

func (tlta *TieredLocalizationThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlta.Bounds))
}

func (tlta *TieredLocalizationThresholdAdjuster) Adjust(item *LocalizationThreshold, value float64) float64 {
	for index := range len(tlta.Bounds) {
		if value <= tlta.Bounds[index] && index < len(tlta.Rates) {
			return value * tlta.Rates[index]
		}
	}
	return value
}

type RoundingLocalizationThresholdAdjuster struct {
	Step float64
}

var _ LocalizationThresholdFactor = (*RoundingLocalizationThresholdAdjuster)(nil)

func (r *RoundingLocalizationThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationThresholdAdjuster) Adjust(item *LocalizationThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LocalizationThresholdEngine runs the localization threshold steps in order and keeps a trace of each.
type LocalizationThresholdEngine struct {
	Steps   []LocalizationThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationThresholdEngine) Run(item *LocalizationThreshold) float64 {
	current := item.WeightedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationThresholdEngine) EvaluateAll(items []*LocalizationThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationThresholdEngine() *LocalizationThresholdEngine {
	return &LocalizationThresholdEngine{
		Steps: []LocalizationThresholdFactor{
			&PercentLocalizationThresholdAdjuster{Percent: 16.9},
			&TieredLocalizationThresholdAdjuster{
				Bounds: []float64{1032.0, 4188.0, 8467.0},
				Rates:  []float64{1.07, 1.07, 0.96},
			},
			&RoundingLocalizationThresholdAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 42198.5,
	}
}

// LocalizationThresholdView how screens and exports show a localization threshold.
type LocalizationThresholdView struct {
	Code        string
	TitleText   string
	PackSize    string
	Archived    string
	WeightText  string
	Threshold   string
	Brand       string
	ListPrice   string
	StatusLabel string
}

func ToLocalizationThresholdView(item *LocalizationThreshold) *LocalizationThresholdView {
	return &LocalizationThresholdView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 40),
		PackSize:    strconv.Itoa(item.PackSize),
		Archived:    fmt.Sprintf("%v", item.Archived),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Brand:       item.Brand,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationThresholdViews(items []*LocalizationThreshold) []*LocalizationThresholdView {
	views := []*LocalizationThresholdView{}
	for _, item := range items {
		views = append(views, ToLocalizationThresholdView(item))
	}
	return views
}

func SumLocalizationThresholdView(view *LocalizationThresholdView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedPackSize) + parsedWeight + parsedThreshold, nil
}

func LocalizationThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func LocalizationThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
