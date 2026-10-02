// Package cappedbasketwindow holds the fallback basket window records of insights's basket work, and the
// rules, stores, and calculations around them.
package cappedbasketwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackBasketWindowStatus where a fallback basket window is in its life cycle.
type FallbackBasketWindowStatus string

const (
	FallbackBasketWindowStatusPlanned    FallbackBasketWindowStatus = "planned"
	FallbackBasketWindowStatusScheduled  FallbackBasketWindowStatus = "scheduled"
	FallbackBasketWindowStatusInProgress FallbackBasketWindowStatus = "in_progress"
	FallbackBasketWindowStatusCompleted  FallbackBasketWindowStatus = "completed"
	FallbackBasketWindowStatusCancelled  FallbackBasketWindowStatus = "cancelled"
)

// FallbackBasketWindow is the record of a fallback basket window and its current status.
type FallbackBasketWindow struct {
	Code         string
	Label        string
	Attributes   map[string]string
	SKU          string
	Currency     string
	ReorderPoint int
	Checksum     string
	EndsAt       int
	Status       FallbackBasketWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackBasketWindow) IsTerminal() bool {
	switch f.Status {
	case FallbackBasketWindowStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackBasketWindow) CanMoveTo(next FallbackBasketWindowStatus) bool {
	switch f.Status {
	case FallbackBasketWindowStatusPlanned:
		switch next {
		case FallbackBasketWindowStatusCompleted, FallbackBasketWindowStatusCancelled:
			return true
		}
		return false
	case FallbackBasketWindowStatusScheduled:
		return next == FallbackBasketWindowStatusCompleted || next == FallbackBasketWindowStatusCancelled
	case FallbackBasketWindowStatusInProgress:
		switch next {
		case FallbackBasketWindowStatusCompleted, FallbackBasketWindowStatusCancelled:
			return true
		}
		return false
	case FallbackBasketWindowStatusCompleted:
		return next == FallbackBasketWindowStatusCancelled
	}
	return false
}

func (f *FallbackBasketWindow) MoveTo(next FallbackBasketWindowStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback basket window %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackBasketWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FallbackBasketWindow) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackBasketWindow) WeightedVolume() float64 {
	return math.Round(float64(f.ReorderPoint)*float64(f.EndsAt)*100) / 100
}

func (f *FallbackBasketWindow) Copy() *FallbackBasketWindow {
	return &FallbackBasketWindow{
		Code:         f.Code,
		Label:        f.Label,
		Attributes:   f.Attributes,
		SKU:          f.SKU,
		Currency:     f.Currency,
		ReorderPoint: f.ReorderPoint,
		Checksum:     f.Checksum,
		EndsAt:       f.EndsAt,
		Status:       f.Status,
	}
}

func (f *FallbackBasketWindow) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackBasketWindow starts a fallback basket window in status planned.
func NewFallbackBasketWindow(code string, label string) *FallbackBasketWindow {
	return &FallbackBasketWindow{
		Code:         code,
		Label:        label,
		Attributes:   map[string]string{},
		SKU:          "",
		Currency:     "",
		ReorderPoint: 0,
		Checksum:     "",
		EndsAt:       0,
		Status:       FallbackBasketWindowStatusPlanned,
	}
}

// FallbackBasketWindowRule is a rule a fallback basket window must pass. Check returns its problems, or none.
type FallbackBasketWindowRule interface {
	Check(item *FallbackBasketWindow) []string
}

type FallbackBasketWindowRequiredCurrencyRule struct {
	Message string
}

var _ FallbackBasketWindowRule = (*FallbackBasketWindowRequiredCurrencyRule)(nil)

func (f *FallbackBasketWindowRequiredCurrencyRule) Check(item *FallbackBasketWindow) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackBasketWindowCodeLengthRule struct {
	MaxLength int
}

var _ FallbackBasketWindowRule = (*FallbackBasketWindowCodeLengthRule)(nil)

func (f *FallbackBasketWindowCodeLengthRule) Check(item *FallbackBasketWindow) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackBasketWindowAllowedCurrencyRule struct {
	Allowed []string
}

var _ FallbackBasketWindowRule = (*FallbackBasketWindowAllowedCurrencyRule)(nil)

func (f *FallbackBasketWindowAllowedCurrencyRule) Check(item *FallbackBasketWindow) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is duplicated", item.Currency)}
	}
	return []string{}
}

type FallbackBasketWindowRequiredCodeRule struct {
	Message string
}

var _ FallbackBasketWindowRule = (*FallbackBasketWindowRequiredCodeRule)(nil)

func (f *FallbackBasketWindowRequiredCodeRule) Check(item *FallbackBasketWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackBasketWindowCurrencyLengthRule struct {
	MaxLength int
}

var _ FallbackBasketWindowRule = (*FallbackBasketWindowCurrencyLengthRule)(nil)

func (f *FallbackBasketWindowCurrencyLengthRule) Check(item *FallbackBasketWindow) []string {
	size := len(item.Currency)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackBasketWindowValidator runs every rule of a fallback basket window.
type FallbackBasketWindowValidator struct {
	Rules []FallbackBasketWindowRule
}

func (f *FallbackBasketWindowValidator) Validate(item *FallbackBasketWindow) []string {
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

func (f *FallbackBasketWindowValidator) RequireValid(item *FallbackBasketWindow) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackBasketWindowValidator) ValidateAll(items []*FallbackBasketWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackBasketWindowValidator() *FallbackBasketWindowValidator {
	return &FallbackBasketWindowValidator{
		Rules: []FallbackBasketWindowRule{
			&FallbackBasketWindowRequiredCurrencyRule{Message: "fallback basket window needs an entry"},
			&FallbackBasketWindowCodeLengthRule{MaxLength: 16},
			&FallbackBasketWindowAllowedCurrencyRule{Allowed: []string{}},
			&FallbackBasketWindowRequiredCodeRule{Message: "fallback basket window needs a value"},
			&FallbackBasketWindowCurrencyLengthRule{MaxLength: 1000},
		},
	}
}

// FallbackBasketWindowStore keeps fallback basket windows by code.
type FallbackBasketWindowStore interface {
	Find(code string) (*FallbackBasketWindow, bool)
	Save(item *FallbackBasketWindow)
	Remove(code string) bool
	List() []*FallbackBasketWindow
}

// MemoryFallbackBasketWindowStore keeps records in memory, in the order they were first saved.
type MemoryFallbackBasketWindowStore struct {
	Items map[string]*FallbackBasketWindow
	Order []string
}

var _ FallbackBasketWindowStore = (*MemoryFallbackBasketWindowStore)(nil)

func (m *MemoryFallbackBasketWindowStore) Find(code string) (*FallbackBasketWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackBasketWindowStore) Save(item *FallbackBasketWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackBasketWindowStore) Remove(code string) bool {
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

func (m *MemoryFallbackBasketWindowStore) List() []*FallbackBasketWindow {
	out := []*FallbackBasketWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackBasketWindowStore() FallbackBasketWindowStore {
	return &MemoryFallbackBasketWindowStore{Items: map[string]*FallbackBasketWindow{}, Order: []string{}}
}

// CachedFallbackBasketWindowStore serves reads from a short-lived cache in front of another store.
type CachedFallbackBasketWindowStore struct {
	Inner  FallbackBasketWindowStore
	Cache  *cache.TTLCache[*FallbackBasketWindow]
	Hits   int
	Misses int
}

var _ FallbackBasketWindowStore = (*CachedFallbackBasketWindowStore)(nil)

func (c *CachedFallbackBasketWindowStore) Find(code string) (*FallbackBasketWindow, bool) {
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

func (c *CachedFallbackBasketWindowStore) Save(item *FallbackBasketWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackBasketWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackBasketWindowStore) List() []*FallbackBasketWindow {
	return c.Inner.List()
}

func NewCachedFallbackBasketWindowStore(inner FallbackBasketWindowStore, ttl int, clockValue clock.Clock) FallbackBasketWindowStore {
	return &CachedFallbackBasketWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackBasketWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackBasketWindowQuery selects fallback basket windows. Empty fields match all.
type FallbackBasketWindowQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (f *FallbackBasketWindowQuery) Matches(item *FallbackBasketWindow) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.EndsAt < f.MinEndsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackBasketWindowQuery) Apply(items []*FallbackBasketWindow) []*FallbackBasketWindow {
	matched := collections.Filter(items, func(candidate *FallbackBasketWindow) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackBasketWindows(store FallbackBasketWindowStore, query *FallbackBasketWindowQuery) []*FallbackBasketWindow {
	return query.Apply(store.List())
}

// FallbackBasketWindowModifier is one step of the fallback basket window calculation.
type FallbackBasketWindowModifier interface {
	Describe() string
	Adjust(item *FallbackBasketWindow, value float64) float64
}

type FallbackBasketWindowReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ FallbackBasketWindowModifier = (*FallbackBasketWindowReorderPointOffsetAdjuster)(nil)

func (f *FallbackBasketWindowReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", f.Weight)
}

func (f *FallbackBasketWindowReorderPointOffsetAdjuster) Adjust(item *FallbackBasketWindow, value float64) float64 {
	return value + float64(item.ReorderPoint)*f.Weight
}

type FlaggedFallbackBasketWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackBasketWindowModifier = (*FlaggedFallbackBasketWindowAdjuster)(nil)

func (f *FlaggedFallbackBasketWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackBasketWindowAdjuster) Adjust(item *FallbackBasketWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelFallbackBasketWindowAdjuster struct {
	Factors map[string]float64
}

var _ FallbackBasketWindowModifier = (*LabelFallbackBasketWindowAdjuster)(nil)

func (l *LabelFallbackBasketWindowAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFallbackBasketWindowAdjuster) Adjust(item *FallbackBasketWindow, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FallbackBasketWindowEngine runs the fallback basket window steps in order and keeps a trace of each.
type FallbackBasketWindowEngine struct {
	Steps   []FallbackBasketWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackBasketWindowEngine) Price(item *FallbackBasketWindow) float64 {
	current := item.WeightedVolume()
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

func (f *FallbackBasketWindowEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackBasketWindowEngine) EvaluateAll(items []*FallbackBasketWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackBasketWindowEngine(flagsValue *flags.Registry) *FallbackBasketWindowEngine {
	return &FallbackBasketWindowEngine{
		Steps: []FallbackBasketWindowModifier{
			&FallbackBasketWindowReorderPointOffsetAdjuster{Weight: 1.89},
			&FlaggedFallbackBasketWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-basket-window-global",
				Percent: 5.8,
			},
			&LabelFallbackBasketWindowAdjuster{
				Factors: map[string]float64{"retail": 1.07, "south": 1.16, "central": 0.81},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 54674.2,
	}
}

// FallbackBasketWindowView how screens and exports show a fallback basket window.
type FallbackBasketWindowView struct {
	Code         string
	LabelText    string
	SKU          string
	Currency     string
	ReorderPoint string
	ChecksumText string
	EndsAt       string
	StatusLabel  string
}

func ToFallbackBasketWindowView(item *FallbackBasketWindow) *FallbackBasketWindowView {
	return &FallbackBasketWindowView{
		Code:         text.Truncate(item.Code, 120),
		LabelText:    item.Label,
		SKU:          item.SKU,
		Currency:     text.Truncate(item.Currency, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		ChecksumText: text.Truncate(item.Checksum, 80),
		EndsAt:       strconv.Itoa(item.EndsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackBasketWindowViews(items []*FallbackBasketWindow) []*FallbackBasketWindowView {
	views := []*FallbackBasketWindowView{}
	for _, item := range items {
		views = append(views, ToFallbackBasketWindowView(item))
	}
	return views
}

func SumFallbackBasketWindowView(view *FallbackBasketWindowView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedEndsAt), nil
}

// FallbackBasketWindowBudgetFit counts how many amounts fit in a budget of 25372.0, in order.
func FallbackBasketWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25372.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFallbackBasketWindow names the band a fallback basket window score falls in.
func ClassifyFallbackBasketWindow(score float64) string {
	if score < 49.1 {
		return "low"
	}
	if score < 77.9 {
		return "critical"
	}
	return "elevated"
}

// ProbeFallbackBasketWindow runs the default retry policy against a probe that succeeds late.
func ProbeFallbackBasketWindow() int {
	policy := retry.DefaultPolicy("fallback-basket-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackBasketWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
