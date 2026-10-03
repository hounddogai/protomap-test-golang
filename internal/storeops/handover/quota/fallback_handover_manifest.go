package quota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackHandoverManifestStatus where a fallback handover manifest is in its life cycle.
type FallbackHandoverManifestStatus string

const (
	FallbackHandoverManifestStatusOpen     FallbackHandoverManifestStatus = "open"
	FallbackHandoverManifestStatusInReview FallbackHandoverManifestStatus = "in_review"
	FallbackHandoverManifestStatusResolved FallbackHandoverManifestStatus = "resolved"
	FallbackHandoverManifestStatusReopened FallbackHandoverManifestStatus = "reopened"
	FallbackHandoverManifestStatusArchived FallbackHandoverManifestStatus = "archived"
)

// FallbackHandoverManifest is a fallback handover manifest as the handover team keeps it.
type FallbackHandoverManifest struct {
	Code      string
	Name      string
	Label     string
	Segment   string
	EndsAt    int
	Retries   int
	Discount  float64
	ListPrice float64
	UnitPrice float64
	Status    FallbackHandoverManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackHandoverManifest) IsTerminal() bool {
	switch f.Status {
	case FallbackHandoverManifestStatusArchived:
		return true
	}
	return false
}

func (f *FallbackHandoverManifest) CanMoveTo(next FallbackHandoverManifestStatus) bool {
	switch f.Status {
	case FallbackHandoverManifestStatusOpen:
		return next == FallbackHandoverManifestStatusInReview
	case FallbackHandoverManifestStatusInReview:
		return next == FallbackHandoverManifestStatusResolved
	case FallbackHandoverManifestStatusResolved:
		switch next {
		case FallbackHandoverManifestStatusReopened, FallbackHandoverManifestStatusArchived:
			return true
		}
		return false
	case FallbackHandoverManifestStatusReopened:
		return next == FallbackHandoverManifestStatusArchived
	}
	return false
}

func (f *FallbackHandoverManifest) MoveTo(next FallbackHandoverManifestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback handover manifest %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackHandoverManifest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FallbackHandoverManifest) EffectiveValue() float64 {
	return math.Round((f.UnitPrice-float64(f.Retries))*100) / 100
}

func (f *FallbackHandoverManifest) Copy() *FallbackHandoverManifest {
	return &FallbackHandoverManifest{
		Code:      f.Code,
		Name:      f.Name,
		Label:     f.Label,
		Segment:   f.Segment,
		EndsAt:    f.EndsAt,
		Retries:   f.Retries,
		Discount:  f.Discount,
		ListPrice: f.ListPrice,
		UnitPrice: f.UnitPrice,
		Status:    f.Status,
	}
}

func (f *FallbackHandoverManifest) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackHandoverManifest starts a fallback handover manifest in status open.
func NewFallbackHandoverManifest(code string, name string) *FallbackHandoverManifest {
	return &FallbackHandoverManifest{
		Code:      code,
		Name:      name,
		Label:     "",
		Segment:   "",
		EndsAt:    0,
		Retries:   0,
		Discount:  0.0,
		ListPrice: 0.0,
		UnitPrice: 0.0,
		Status:    FallbackHandoverManifestStatusOpen,
	}
}

// FallbackHandoverManifestRule is a rule a fallback handover manifest must pass. Check returns its problems,
// or none.
type FallbackHandoverManifestRule interface {
	Check(item *FallbackHandoverManifest) []string
}

type FallbackHandoverManifestDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackHandoverManifestRule = (*FallbackHandoverManifestDiscountRangeRule)(nil)

func (f *FallbackHandoverManifestDiscountRangeRule) Check(item *FallbackHandoverManifest) []string {
	value := item.Discount
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackHandoverManifestRetriesRangeRule struct {
	Min int
	Max int
}

var _ FallbackHandoverManifestRule = (*FallbackHandoverManifestRetriesRangeRule)(nil)

func (f *FallbackHandoverManifestRetriesRangeRule) Check(item *FallbackHandoverManifest) []string {
	value := item.Retries
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackHandoverManifestLabelLengthRule struct {
	MaxLength int
}

var _ FallbackHandoverManifestRule = (*FallbackHandoverManifestLabelLengthRule)(nil)

func (f *FallbackHandoverManifestLabelLengthRule) Check(item *FallbackHandoverManifest) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackHandoverManifestEndsAtRangeRule struct {
	Min int
	Max int
}

var _ FallbackHandoverManifestRule = (*FallbackHandoverManifestEndsAtRangeRule)(nil)

func (f *FallbackHandoverManifestEndsAtRangeRule) Check(item *FallbackHandoverManifest) []string {
	value := item.EndsAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackHandoverManifestValidator runs every rule of a fallback handover manifest.
type FallbackHandoverManifestValidator struct {
	Rules []FallbackHandoverManifestRule
}

func (f *FallbackHandoverManifestValidator) Validate(item *FallbackHandoverManifest) []string {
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

func (f *FallbackHandoverManifestValidator) RequireValid(item *FallbackHandoverManifest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackHandoverManifestValidator) ValidateAll(items []*FallbackHandoverManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackHandoverManifestValidator() *FallbackHandoverManifestValidator {
	return &FallbackHandoverManifestValidator{
		Rules: []FallbackHandoverManifestRule{
			&FallbackHandoverManifestDiscountRangeRule{Min: 4.4, Max: 1072.6},
			&FallbackHandoverManifestRetriesRangeRule{Min: 16, Max: 32},
			&FallbackHandoverManifestLabelLengthRule{MaxLength: 3600},
			&FallbackHandoverManifestEndsAtRangeRule{Min: 120, Max: 3600},
		},
	}
}

// FallbackHandoverManifestStore keeps fallback handover manifests by code.
type FallbackHandoverManifestStore interface {
	Find(code string) (*FallbackHandoverManifest, bool)
	Save(item *FallbackHandoverManifest)
	Remove(code string) bool
	List() []*FallbackHandoverManifest
}

// MemoryFallbackHandoverManifestStore keeps records in memory, in the order they were first saved.
type MemoryFallbackHandoverManifestStore struct {
	Items map[string]*FallbackHandoverManifest
	Order []string
}

var _ FallbackHandoverManifestStore = (*MemoryFallbackHandoverManifestStore)(nil)

func (m *MemoryFallbackHandoverManifestStore) Find(code string) (*FallbackHandoverManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackHandoverManifestStore) Save(item *FallbackHandoverManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackHandoverManifestStore) Remove(code string) bool {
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

func (m *MemoryFallbackHandoverManifestStore) List() []*FallbackHandoverManifest {
	out := []*FallbackHandoverManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackHandoverManifestStore() FallbackHandoverManifestStore {
	return &MemoryFallbackHandoverManifestStore{
		Items: map[string]*FallbackHandoverManifest{},
		Order: []string{},
	}
}

// CachedFallbackHandoverManifestStore serves reads from a short-lived cache in front of another store.
type CachedFallbackHandoverManifestStore struct {
	Inner  FallbackHandoverManifestStore
	Cache  *cache.TTLCache[*FallbackHandoverManifest]
	Hits   int
	Misses int
}

var _ FallbackHandoverManifestStore = (*CachedFallbackHandoverManifestStore)(nil)

func (c *CachedFallbackHandoverManifestStore) Find(code string) (*FallbackHandoverManifest, bool) {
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

func (c *CachedFallbackHandoverManifestStore) Save(item *FallbackHandoverManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackHandoverManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackHandoverManifestStore) List() []*FallbackHandoverManifest {
	return c.Inner.List()
}

func NewCachedFallbackHandoverManifestStore(inner FallbackHandoverManifestStore, ttl int, clockValue clock.Clock) FallbackHandoverManifestStore {
	return &CachedFallbackHandoverManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackHandoverManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackHandoverManifestQuery selects fallback handover manifests. Empty fields match all.
type FallbackHandoverManifestQuery struct {
	Segment    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FallbackHandoverManifestQuery) Matches(item *FallbackHandoverManifest) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackHandoverManifestQuery) Apply(items []*FallbackHandoverManifest) []*FallbackHandoverManifest {
	matched := collections.Filter(items, func(candidate *FallbackHandoverManifest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackHandoverManifests(store FallbackHandoverManifestStore, query *FallbackHandoverManifestQuery) []*FallbackHandoverManifest {
	return query.Apply(store.List())
}

// FallbackHandoverManifestFactor is one step of the fallback handover manifest calculation.
type FallbackHandoverManifestFactor interface {
	Describe() string
	Adjust(item *FallbackHandoverManifest, value float64) float64
}

type MinimumFallbackHandoverManifestAdjuster struct {
	Minimum float64
}

var _ FallbackHandoverManifestFactor = (*MinimumFallbackHandoverManifestAdjuster)(nil)

func (m *MinimumFallbackHandoverManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackHandoverManifestAdjuster) Adjust(item *FallbackHandoverManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentFallbackHandoverManifestAdjuster struct {
	Factors map[string]float64
}

var _ FallbackHandoverManifestFactor = (*SegmentFallbackHandoverManifestAdjuster)(nil)

func (s *SegmentFallbackHandoverManifestAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFallbackHandoverManifestAdjuster) Adjust(item *FallbackHandoverManifest, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingFallbackHandoverManifestAdjuster struct {
	Step float64
}

var _ FallbackHandoverManifestFactor = (*RoundingFallbackHandoverManifestAdjuster)(nil)

func (r *RoundingFallbackHandoverManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackHandoverManifestAdjuster) Adjust(item *FallbackHandoverManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FallbackHandoverManifestDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FallbackHandoverManifestFactor = (*FallbackHandoverManifestDiscountOffsetAdjuster)(nil)

func (f *FallbackHandoverManifestDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FallbackHandoverManifestDiscountOffsetAdjuster) Adjust(item *FallbackHandoverManifest, value float64) float64 {
	return value + item.Discount*f.Weight
}

type PercentFallbackHandoverManifestAdjuster struct {
	Percent float64
}

var _ FallbackHandoverManifestFactor = (*PercentFallbackHandoverManifestAdjuster)(nil)

func (p *PercentFallbackHandoverManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackHandoverManifestAdjuster) Adjust(item *FallbackHandoverManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackHandoverManifestEngine runs the fallback handover manifest steps in order and keeps a trace of
// each.
type FallbackHandoverManifestEngine struct {
	Steps   []FallbackHandoverManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackHandoverManifestEngine) Run(item *FallbackHandoverManifest) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackHandoverManifestEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackHandoverManifestEngine) EvaluateAll(items []*FallbackHandoverManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackHandoverManifestEngine() *FallbackHandoverManifestEngine {
	return &FallbackHandoverManifestEngine{
		Steps: []FallbackHandoverManifestFactor{
			&MinimumFallbackHandoverManifestAdjuster{Minimum: 30.5},
			&SegmentFallbackHandoverManifestAdjuster{Factors: map[string]float64{"east": 0.92}},
			&RoundingFallbackHandoverManifestAdjuster{Step: 0.5},
			&FallbackHandoverManifestDiscountOffsetAdjuster{Weight: 1.34},
			&PercentFallbackHandoverManifestAdjuster{Percent: 12.9},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 28707.1,
	}
}

// FallbackHandoverManifestView how screens and exports show a fallback handover manifest.
type FallbackHandoverManifestView struct {
	Code        string
	Name        string
	Label       string
	Segment     string
	EndsAt      string
	Retries     string
	Discount    string
	ListPrice   string
	UnitPrice   string
	StatusLabel string
}

func ToFallbackHandoverManifestView(item *FallbackHandoverManifest) *FallbackHandoverManifestView {
	return &FallbackHandoverManifestView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		Label:       item.Label,
		Segment:     item.Segment,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Retries:     strconv.Itoa(item.Retries),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackHandoverManifestViews(items []*FallbackHandoverManifest) []*FallbackHandoverManifestView {
	views := []*FallbackHandoverManifestView{}
	for _, item := range items {
		views = append(views, ToFallbackHandoverManifestView(item))
	}
	return views
}

func SumFallbackHandoverManifestView(view *FallbackHandoverManifestView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRetries) + parsedDiscount, nil
}

// ClassifyFallbackHandoverManifest names the band a fallback handover manifest score falls in.
func ClassifyFallbackHandoverManifest(score float64) string {
	if score < 10.3 {
		return "medium"
	}
	if score < 24.5 {
		return "minimal"
	}
	if score < 81.2 {
		return "watch"
	}
	if score < 87.8 {
		return "ok"
	}
	return "high"
}

// FallbackHandoverManifestBudgetFit counts how many amounts fit in a budget of 47944.0, in order.
func FallbackHandoverManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47944.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFallbackHandoverManifestCode puts a fallback handover manifest code in its canonical FHM- form.
func NormalizeFallbackHandoverManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FHM-") {
		return clean
	}
	return fmt.Sprintf("FHM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFallbackHandoverManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
