// Package adaptivetaskwindow holds the fallback task window records of storeops's task work, and the rules,
// stores, and calculations around them.
package adaptivetaskwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackTaskWindowStatus where a fallback task window is in its life cycle.
type FallbackTaskWindowStatus string

const (
	FallbackTaskWindowStatusNew     FallbackTaskWindowStatus = "new"
	FallbackTaskWindowStatusQueued  FallbackTaskWindowStatus = "queued"
	FallbackTaskWindowStatusRunning FallbackTaskWindowStatus = "running"
	FallbackTaskWindowStatusDone    FallbackTaskWindowStatus = "done"
	FallbackTaskWindowStatusFailed  FallbackTaskWindowStatus = "failed"
)

// FallbackTaskWindow is the record of a fallback task window and its current status.
type FallbackTaskWindow struct {
	Code      string
	Label     string
	Maximum   float64
	TaxCode   string
	Retries   int
	Source    string
	CreatedAt int
	Approved  bool
	Status    FallbackTaskWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackTaskWindow) IsTerminal() bool {
	switch f.Status {
	case FallbackTaskWindowStatusFailed:
		return true
	}
	return false
}

func (f *FallbackTaskWindow) CanMoveTo(next FallbackTaskWindowStatus) bool {
	switch f.Status {
	case FallbackTaskWindowStatusNew:
		return next == FallbackTaskWindowStatusRunning || next == FallbackTaskWindowStatusFailed
	case FallbackTaskWindowStatusQueued:
		return next == FallbackTaskWindowStatusRunning
	case FallbackTaskWindowStatusRunning:
		switch next {
		case FallbackTaskWindowStatusDone:
			return true
		}
		return false
	case FallbackTaskWindowStatusDone:
		switch next {
		case FallbackTaskWindowStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackTaskWindow) MoveTo(next FallbackTaskWindowStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback task window %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackTaskWindow) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FallbackTaskWindow) WeightedExposure() float64 {
	return math.Round((float64(f.CreatedAt)-float64(f.Retries))*100) / 100
}

func (f *FallbackTaskWindow) Copy() *FallbackTaskWindow {
	return &FallbackTaskWindow{
		Code:      f.Code,
		Label:     f.Label,
		Maximum:   f.Maximum,
		TaxCode:   f.TaxCode,
		Retries:   f.Retries,
		Source:    f.Source,
		CreatedAt: f.CreatedAt,
		Approved:  f.Approved,
		Status:    f.Status,
	}
}

func (f *FallbackTaskWindow) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFallbackTaskWindow starts a fallback task window in status new.
func NewFallbackTaskWindow(code string, label string) *FallbackTaskWindow {
	return &FallbackTaskWindow{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		TaxCode:   "",
		Retries:   0,
		Source:    "",
		CreatedAt: 0,
		Approved:  false,
		Status:    FallbackTaskWindowStatusNew,
	}
}

// FallbackTaskWindowRule is a rule a fallback task window must pass. Check returns its problems, or none.
type FallbackTaskWindowRule interface {
	Check(item *FallbackTaskWindow) []string
}

type FallbackTaskWindowMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackTaskWindowRule = (*FallbackTaskWindowMaximumRangeRule)(nil)

func (f *FallbackTaskWindowMaximumRangeRule) Check(item *FallbackTaskWindow) []string {
	value := item.Maximum
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackTaskWindowRequiredTaxCodeRule struct {
	Message string
}

var _ FallbackTaskWindowRule = (*FallbackTaskWindowRequiredTaxCodeRule)(nil)

func (f *FallbackTaskWindowRequiredTaxCodeRule) Check(item *FallbackTaskWindow) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTaskWindowRetriesRangeRule struct {
	Min int
	Max int
}

var _ FallbackTaskWindowRule = (*FallbackTaskWindowRetriesRangeRule)(nil)

func (f *FallbackTaskWindowRetriesRangeRule) Check(item *FallbackTaskWindow) []string {
	value := item.Retries
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackTaskWindowApprovedGuardRule struct {
	Limit float64
}

var _ FallbackTaskWindowRule = (*FallbackTaskWindowApprovedGuardRule)(nil)

func (f *FallbackTaskWindowApprovedGuardRule) Check(item *FallbackTaskWindow) []string {
	if item.Approved && item.Maximum > f.Limit {
		return []string{fmt.Sprintf("maximum %v exceeds %v while approved", item.Maximum, f.Limit)}
	}
	return []string{}
}

type FallbackTaskWindowTaxCodeLengthRule struct {
	MaxLength int
}

var _ FallbackTaskWindowRule = (*FallbackTaskWindowTaxCodeLengthRule)(nil)

func (f *FallbackTaskWindowTaxCodeLengthRule) Check(item *FallbackTaskWindow) []string {
	size := len(item.TaxCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackTaskWindowValidator runs every rule of a fallback task window.
type FallbackTaskWindowValidator struct {
	Rules []FallbackTaskWindowRule
}

func (f *FallbackTaskWindowValidator) Validate(item *FallbackTaskWindow) []string {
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

func (f *FallbackTaskWindowValidator) RequireValid(item *FallbackTaskWindow) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackTaskWindowValidator) ValidateAll(items []*FallbackTaskWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackTaskWindowValidator() *FallbackTaskWindowValidator {
	return &FallbackTaskWindowValidator{
		Rules: []FallbackTaskWindowRule{
			&FallbackTaskWindowMaximumRangeRule{Min: 7.7, Max: 3631.3},
			&FallbackTaskWindowRequiredTaxCodeRule{Message: "fallback task window needs this field"},
			&FallbackTaskWindowRetriesRangeRule{Min: 64, Max: 3600},
			&FallbackTaskWindowApprovedGuardRule{Limit: 5.8},
			&FallbackTaskWindowTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// FallbackTaskWindowStore keeps fallback task windows by code.
type FallbackTaskWindowStore interface {
	Find(code string) (*FallbackTaskWindow, bool)
	Save(item *FallbackTaskWindow)
	Remove(code string) bool
	List() []*FallbackTaskWindow
}

// MemoryFallbackTaskWindowStore keeps records in memory, in the order they were first saved.
type MemoryFallbackTaskWindowStore struct {
	Items map[string]*FallbackTaskWindow
	Order []string
}

var _ FallbackTaskWindowStore = (*MemoryFallbackTaskWindowStore)(nil)

func (m *MemoryFallbackTaskWindowStore) Find(code string) (*FallbackTaskWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackTaskWindowStore) Save(item *FallbackTaskWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackTaskWindowStore) Remove(code string) bool {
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

func (m *MemoryFallbackTaskWindowStore) List() []*FallbackTaskWindow {
	out := []*FallbackTaskWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackTaskWindowStore() FallbackTaskWindowStore {
	return &MemoryFallbackTaskWindowStore{Items: map[string]*FallbackTaskWindow{}, Order: []string{}}
}

// CachedFallbackTaskWindowStore serves reads from a short-lived cache in front of another store.
type CachedFallbackTaskWindowStore struct {
	Inner  FallbackTaskWindowStore
	Cache  *cache.TTLCache[*FallbackTaskWindow]
	Hits   int
	Misses int
}

var _ FallbackTaskWindowStore = (*CachedFallbackTaskWindowStore)(nil)

func (c *CachedFallbackTaskWindowStore) Find(code string) (*FallbackTaskWindow, bool) {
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

func (c *CachedFallbackTaskWindowStore) Save(item *FallbackTaskWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackTaskWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackTaskWindowStore) List() []*FallbackTaskWindow {
	return c.Inner.List()
}

func NewCachedFallbackTaskWindowStore(inner FallbackTaskWindowStore, ttl int, clockValue clock.Clock) FallbackTaskWindowStore {
	return &CachedFallbackTaskWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackTaskWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackTaskWindowQuery selects fallback task windows. Empty fields match all.
type FallbackTaskWindowQuery struct {
	Source       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (f *FallbackTaskWindowQuery) Matches(item *FallbackTaskWindow) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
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

func (f *FallbackTaskWindowQuery) Apply(items []*FallbackTaskWindow) []*FallbackTaskWindow {
	matched := collections.Filter(items, func(candidate *FallbackTaskWindow) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackTaskWindows(store FallbackTaskWindowStore, query *FallbackTaskWindowQuery) []*FallbackTaskWindow {
	return query.Apply(store.List())
}

// FallbackTaskWindowAdjuster is one step of the fallback task window calculation.
type FallbackTaskWindowAdjuster interface {
	Describe() string
	Adjust(item *FallbackTaskWindow, value float64) float64
}

type SourceFallbackTaskWindowAdjuster struct {
	Factors map[string]float64
}

var _ FallbackTaskWindowAdjuster = (*SourceFallbackTaskWindowAdjuster)(nil)

func (s *SourceFallbackTaskWindowAdjuster) Describe() string {
	return "by source"
}

func (s *SourceFallbackTaskWindowAdjuster) Adjust(item *FallbackTaskWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapFallbackTaskWindowAdjuster struct {
	Cap float64
}

var _ FallbackTaskWindowAdjuster = (*CapFallbackTaskWindowAdjuster)(nil)

func (c *CapFallbackTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackTaskWindowAdjuster) Adjust(item *FallbackTaskWindow, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFallbackTaskWindowAdjuster struct {
	Minimum float64
}

var _ FallbackTaskWindowAdjuster = (*MinimumFallbackTaskWindowAdjuster)(nil)

func (m *MinimumFallbackTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackTaskWindowAdjuster) Adjust(item *FallbackTaskWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FallbackTaskWindowEngine runs the fallback task window steps in order and keeps a trace of each.
type FallbackTaskWindowEngine struct {
	Steps   []FallbackTaskWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackTaskWindowEngine) Evaluate(item *FallbackTaskWindow) float64 {
	current := item.WeightedExposure()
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

func (f *FallbackTaskWindowEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackTaskWindowEngine) EvaluateAll(items []*FallbackTaskWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackTaskWindowEngine() *FallbackTaskWindowEngine {
	return &FallbackTaskWindowEngine{
		Steps: []FallbackTaskWindowAdjuster{
			&SourceFallbackTaskWindowAdjuster{Factors: map[string]float64{"central": 1.33}},
			&CapFallbackTaskWindowAdjuster{Cap: 12022.0},
			&MinimumFallbackTaskWindowAdjuster{Minimum: 10.3},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 17950.9,
	}
}

// FallbackTaskWindowView how screens and exports show a fallback task window.
type FallbackTaskWindowView struct {
	Code        string
	Label       string
	MaximumText string
	TaxCodeText string
	Retries     string
	Source      string
	CreatedAt   string
	Approved    string
	StatusLabel string
}

func ToFallbackTaskWindowView(item *FallbackTaskWindow) *FallbackTaskWindowView {
	return &FallbackTaskWindowView{
		Code:        text.Truncate(item.Code, 80),
		Label:       text.Truncate(item.Label, 64),
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		TaxCodeText: item.TaxCode,
		Retries:     strconv.Itoa(item.Retries),
		Source:      item.Source,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Approved:    fmt.Sprintf("%v", item.Approved),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackTaskWindowViews(items []*FallbackTaskWindow) []*FallbackTaskWindowView {
	views := []*FallbackTaskWindowView{}
	for _, item := range items {
		views = append(views, ToFallbackTaskWindowView(item))
	}
	return views
}

func SumFallbackTaskWindowView(view *FallbackTaskWindowView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedMaximum + float64(parsedRetries) + float64(parsedCreatedAt), nil
}

// FallbackTaskWindowBudgetFit counts how many amounts fit in a budget of 59668.0, in order.
func FallbackTaskWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59668.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FallbackTaskWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFallbackTaskWindow runs the default retry policy against a probe that succeeds late.
func ProbeFallbackTaskWindow() int {
	policy := retry.DefaultPolicy("fallback-task-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
