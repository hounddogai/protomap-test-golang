// Package shrinkpreference holds the lenient shrink preference records of storeops's shrink work, and the
// rules, stores, and calculations around them.
package shrinkpreference

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientShrinkPreferenceStatus where a lenient shrink preference is in its life cycle.
type LenientShrinkPreferenceStatus string

const (
	LenientShrinkPreferenceStatusCreated   LenientShrinkPreferenceStatus = "created"
	LenientShrinkPreferenceStatusValidated LenientShrinkPreferenceStatus = "validated"
	LenientShrinkPreferenceStatusPublished LenientShrinkPreferenceStatus = "published"
	LenientShrinkPreferenceStatusRetired   LenientShrinkPreferenceStatus = "retired"
)

// LenientShrinkPreference is the record of a lenient shrink preference and its current status.
type LenientShrinkPreference struct {
	Code       string
	Name       string
	BasketSize int
	WindowDays int
	PromoCode  string
	Minimum    float64
	SKU        string
	Attempts   int
	Aisle      string
	Status     LenientShrinkPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientShrinkPreference) IsTerminal() bool {
	switch l.Status {
	case LenientShrinkPreferenceStatusRetired:
		return true
	}
	return false
}

func (l *LenientShrinkPreference) CanMoveTo(next LenientShrinkPreferenceStatus) bool {
	switch l.Status {
	case LenientShrinkPreferenceStatusCreated:
		switch next {
		case LenientShrinkPreferenceStatusValidated, LenientShrinkPreferenceStatusPublished:
			return true
		}
		return false
	case LenientShrinkPreferenceStatusValidated:
		switch next {
		case LenientShrinkPreferenceStatusRetired:
			return true
		}
		return false
	case LenientShrinkPreferenceStatusPublished:
		switch next {
		case LenientShrinkPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientShrinkPreference) MoveTo(next LenientShrinkPreferenceStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient shrink preference %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientShrinkPreference) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LenientShrinkPreference) WeightedExposure() float64 {
	return math.Round(l.Minimum*float64(l.Attempts)*100) / 100
}

func (l *LenientShrinkPreference) Copy() *LenientShrinkPreference {
	return &LenientShrinkPreference{
		Code:       l.Code,
		Name:       l.Name,
		BasketSize: l.BasketSize,
		WindowDays: l.WindowDays,
		PromoCode:  l.PromoCode,
		Minimum:    l.Minimum,
		SKU:        l.SKU,
		Attempts:   l.Attempts,
		Aisle:      l.Aisle,
		Status:     l.Status,
	}
}

func (l *LenientShrinkPreference) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientShrinkPreference starts a lenient shrink preference in status created.
func NewLenientShrinkPreference(code string, name string) *LenientShrinkPreference {
	return &LenientShrinkPreference{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		WindowDays: 0,
		PromoCode:  "",
		Minimum:    0.0,
		SKU:        "",
		Attempts:   0,
		Aisle:      "",
		Status:     LenientShrinkPreferenceStatusCreated,
	}
}

// LenientShrinkPreferenceRule is a rule a lenient shrink preference must pass. Check returns its problems, or
// none.
type LenientShrinkPreferenceRule interface {
	Check(item *LenientShrinkPreference) []string
}

type LenientShrinkPreferenceRequiredSKURule struct {
	Message string
}

var _ LenientShrinkPreferenceRule = (*LenientShrinkPreferenceRequiredSKURule)(nil)

func (l *LenientShrinkPreferenceRequiredSKURule) Check(item *LenientShrinkPreference) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShrinkPreferenceNameLengthRule struct {
	MaxLength int
}

var _ LenientShrinkPreferenceRule = (*LenientShrinkPreferenceNameLengthRule)(nil)

func (l *LenientShrinkPreferenceNameLengthRule) Check(item *LenientShrinkPreference) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShrinkPreferenceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ LenientShrinkPreferenceRule = (*LenientShrinkPreferenceAttemptsRangeRule)(nil)

func (l *LenientShrinkPreferenceAttemptsRangeRule) Check(item *LenientShrinkPreference) []string {
	value := item.Attempts
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientShrinkPreferenceValidator runs every rule of a lenient shrink preference.
type LenientShrinkPreferenceValidator struct {
	Rules []LenientShrinkPreferenceRule
}

func (l *LenientShrinkPreferenceValidator) Validate(item *LenientShrinkPreference) []string {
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

func (l *LenientShrinkPreferenceValidator) RequireValid(item *LenientShrinkPreference) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientShrinkPreferenceValidator) ValidateAll(items []*LenientShrinkPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientShrinkPreferenceValidator() *LenientShrinkPreferenceValidator {
	return &LenientShrinkPreferenceValidator{
		Rules: []LenientShrinkPreferenceRule{
			&LenientShrinkPreferenceRequiredSKURule{Message: "lenient shrink preference needs this field"},
			&LenientShrinkPreferenceNameLengthRule{MaxLength: 86400},
			&LenientShrinkPreferenceAttemptsRangeRule{Min: 255, Max: 86400},
		},
	}
}

// LenientShrinkPreferenceStore keeps lenient shrink preferences by code.
type LenientShrinkPreferenceStore interface {
	Find(code string) (*LenientShrinkPreference, bool)
	Save(item *LenientShrinkPreference)
	Remove(code string) bool
	List() []*LenientShrinkPreference
}

// MemoryLenientShrinkPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryLenientShrinkPreferenceStore struct {
	Items map[string]*LenientShrinkPreference
	Order []string
}

var _ LenientShrinkPreferenceStore = (*MemoryLenientShrinkPreferenceStore)(nil)

func (m *MemoryLenientShrinkPreferenceStore) Find(code string) (*LenientShrinkPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientShrinkPreferenceStore) Save(item *LenientShrinkPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientShrinkPreferenceStore) Remove(code string) bool {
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

func (m *MemoryLenientShrinkPreferenceStore) List() []*LenientShrinkPreference {
	out := []*LenientShrinkPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientShrinkPreferenceStore() LenientShrinkPreferenceStore {
	return &MemoryLenientShrinkPreferenceStore{Items: map[string]*LenientShrinkPreference{}, Order: []string{}}
}

// CachedLenientShrinkPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedLenientShrinkPreferenceStore struct {
	Inner  LenientShrinkPreferenceStore
	Cache  *cache.TTLCache[*LenientShrinkPreference]
	Hits   int
	Misses int
}

var _ LenientShrinkPreferenceStore = (*CachedLenientShrinkPreferenceStore)(nil)

func (c *CachedLenientShrinkPreferenceStore) Find(code string) (*LenientShrinkPreference, bool) {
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

func (c *CachedLenientShrinkPreferenceStore) Save(item *LenientShrinkPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientShrinkPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientShrinkPreferenceStore) List() []*LenientShrinkPreference {
	return c.Inner.List()
}

func NewCachedLenientShrinkPreferenceStore(inner LenientShrinkPreferenceStore, ttl int, clockValue clock.Clock) LenientShrinkPreferenceStore {
	return &CachedLenientShrinkPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientShrinkPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientShrinkPreferenceQuery selects lenient shrink preferences. Empty fields match all.
type LenientShrinkPreferenceQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (l *LenientShrinkPreferenceQuery) Matches(item *LenientShrinkPreference) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.BasketSize < l.MinBasketSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientShrinkPreferenceQuery) Apply(items []*LenientShrinkPreference) []*LenientShrinkPreference {
	matched := collections.Filter(items, func(candidate *LenientShrinkPreference) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientShrinkPreferences(store LenientShrinkPreferenceStore, query *LenientShrinkPreferenceQuery) []*LenientShrinkPreference {
	return query.Apply(store.List())
}

// LenientShrinkPreferenceModifier is one step of the lenient shrink preference calculation.
type LenientShrinkPreferenceModifier interface {
	Describe() string
	Adjust(item *LenientShrinkPreference, value float64) float64
}

type RoundingLenientShrinkPreferenceAdjuster struct {
	Step float64
}

var _ LenientShrinkPreferenceModifier = (*RoundingLenientShrinkPreferenceAdjuster)(nil)

func (r *RoundingLenientShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientShrinkPreferenceAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLenientShrinkPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientShrinkPreferenceModifier = (*TieredLenientShrinkPreferenceAdjuster)(nil)

func (tlspa *TieredLenientShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlspa.Bounds))
}

func (tlspa *TieredLenientShrinkPreferenceAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	for index := range len(tlspa.Bounds) {
		if value <= tlspa.Bounds[index] && index < len(tlspa.Rates) {
			return value * tlspa.Rates[index]
		}
	}
	return value
}

type NameLenientShrinkPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ LenientShrinkPreferenceModifier = (*NameLenientShrinkPreferenceAdjuster)(nil)

func (n *NameLenientShrinkPreferenceAdjuster) Describe() string {
	return "by name"
}

func (n *NameLenientShrinkPreferenceAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedLenientShrinkPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientShrinkPreferenceModifier = (*FlaggedLenientShrinkPreferenceAdjuster)(nil)

func (f *FlaggedLenientShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientShrinkPreferenceAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLenientShrinkPreferenceAdjuster struct {
	Percent float64
}

var _ LenientShrinkPreferenceModifier = (*PercentLenientShrinkPreferenceAdjuster)(nil)

func (p *PercentLenientShrinkPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientShrinkPreferenceAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LenientShrinkPreferenceWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ LenientShrinkPreferenceModifier = (*LenientShrinkPreferenceWindowDaysOffsetAdjuster)(nil)

func (l *LenientShrinkPreferenceWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", l.Weight)
}

func (l *LenientShrinkPreferenceWindowDaysOffsetAdjuster) Adjust(item *LenientShrinkPreference, value float64) float64 {
	return value + float64(item.WindowDays)*l.Weight
}

// LenientShrinkPreferenceEngine runs the lenient shrink preference steps in order and keeps a trace of each.
type LenientShrinkPreferenceEngine struct {
	Steps   []LenientShrinkPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientShrinkPreferenceEngine) Price(item *LenientShrinkPreference) float64 {
	current := item.WeightedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientShrinkPreferenceEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientShrinkPreferenceEngine) EvaluateAll(items []*LenientShrinkPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientShrinkPreferenceEngine(flagsValue *flags.Registry) *LenientShrinkPreferenceEngine {
	return &LenientShrinkPreferenceEngine{
		Steps: []LenientShrinkPreferenceModifier{
			&RoundingLenientShrinkPreferenceAdjuster{Step: 0.25},
			&TieredLenientShrinkPreferenceAdjuster{
				Bounds: []float64{364.0, 5955.0, 7613.0, 8003.0},
				Rates:  []float64{1.05, 0.87, 1.07, 0.98},
			},
			&NameLenientShrinkPreferenceAdjuster{
				Factors: map[string]float64{"central": 1.33, "retail": 1.26, "west": 1.32},
			},
			&FlaggedLenientShrinkPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-shrink-preference-default",
				Percent: -2.0,
			},
			&PercentLenientShrinkPreferenceAdjuster{Percent: 19.5},
			&LenientShrinkPreferenceWindowDaysOffsetAdjuster{Weight: 0.47},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 5590.2,
	}
}

// LenientShrinkPreferenceView how screens and exports show a lenient shrink preference.
type LenientShrinkPreferenceView struct {
	Code           string
	Name           string
	BasketSizeText string
	WindowDays     string
	PromoCode      string
	MinimumText    string
	SKU            string
	Attempts       string
	Aisle          string
	StatusLabel    string
}

func ToLenientShrinkPreferenceView(item *LenientShrinkPreference) *LenientShrinkPreferenceView {
	return &LenientShrinkPreferenceView{
		Code:           item.Code,
		Name:           text.Truncate(item.Name, 80),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		WindowDays:     strconv.Itoa(item.WindowDays),
		PromoCode:      text.Truncate(item.PromoCode, 80),
		MinimumText:    strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		SKU:            text.Truncate(item.SKU, 120),
		Attempts:       strconv.Itoa(item.Attempts),
		Aisle:          text.Truncate(item.Aisle, 120),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLenientShrinkPreferenceViews(items []*LenientShrinkPreference) []*LenientShrinkPreferenceView {
	views := []*LenientShrinkPreferenceView{}
	for _, item := range items {
		views = append(views, ToLenientShrinkPreferenceView(item))
	}
	return views
}

func SumLenientShrinkPreferenceView(view *LenientShrinkPreferenceView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedWindowDays) + parsedMinimum, nil
}

func MergeLenientShrinkPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeLenientShrinkPreference runs the default retry policy against a probe that succeeds late.
func ProbeLenientShrinkPreference() int {
	policy := retry.DefaultPolicy("lenient-shrink-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
