// Package variance holds the fallback pickup slot variance records of omnichannel's pickup slot work, and the
// rules, stores, and calculations around them.
package variance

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

// FallbackPickupSlotVarianceStatus where a fallback pickup slot variance is in its life cycle.
type FallbackPickupSlotVarianceStatus string

const (
	FallbackPickupSlotVarianceStatusDraft     FallbackPickupSlotVarianceStatus = "draft"
	FallbackPickupSlotVarianceStatusPending   FallbackPickupSlotVarianceStatus = "pending"
	FallbackPickupSlotVarianceStatusActive    FallbackPickupSlotVarianceStatus = "active"
	FallbackPickupSlotVarianceStatusSuspended FallbackPickupSlotVarianceStatus = "suspended"
	FallbackPickupSlotVarianceStatusClosed    FallbackPickupSlotVarianceStatus = "closed"
)

// FallbackPickupSlotVariance is a fallback pickup slot variance. Its code is unique within a tenant.
type FallbackPickupSlotVariance struct {
	Code       string
	Label      string
	Attempts   int
	WindowDays int
	Threshold  float64
	Segment    string
	Visible    bool
	TaxCode    string
	Status     FallbackPickupSlotVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPickupSlotVariance) IsTerminal() bool {
	switch f.Status {
	case FallbackPickupSlotVarianceStatusClosed:
		return true
	}
	return false
}

func (f *FallbackPickupSlotVariance) CanMoveTo(next FallbackPickupSlotVarianceStatus) bool {
	switch f.Status {
	case FallbackPickupSlotVarianceStatusDraft:
		return next == FallbackPickupSlotVarianceStatusSuspended
	case FallbackPickupSlotVarianceStatusPending:
		return next == FallbackPickupSlotVarianceStatusClosed
	case FallbackPickupSlotVarianceStatusActive:
		switch next {
		case FallbackPickupSlotVarianceStatusSuspended:
			return true
		}
		return false
	case FallbackPickupSlotVarianceStatusSuspended:
		return next == FallbackPickupSlotVarianceStatusClosed
	}
	return false
}

func (f *FallbackPickupSlotVariance) MoveTo(next FallbackPickupSlotVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback pickup slot variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackPickupSlotVariance) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FallbackPickupSlotVariance) NetTotal() float64 {
	return math.Round(f.Threshold*float64(f.WindowDays)*100) / 100
}

func (f *FallbackPickupSlotVariance) Copy() *FallbackPickupSlotVariance {
	return &FallbackPickupSlotVariance{
		Code:       f.Code,
		Label:      f.Label,
		Attempts:   f.Attempts,
		WindowDays: f.WindowDays,
		Threshold:  f.Threshold,
		Segment:    f.Segment,
		Visible:    f.Visible,
		TaxCode:    f.TaxCode,
		Status:     f.Status,
	}
}

func (f *FallbackPickupSlotVariance) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackPickupSlotVariance starts a fallback pickup slot variance in status draft.
func NewFallbackPickupSlotVariance(code string, label string) *FallbackPickupSlotVariance {
	return &FallbackPickupSlotVariance{
		Code:       code,
		Label:      label,
		Attempts:   0,
		WindowDays: 0,
		Threshold:  0.0,
		Segment:    "",
		Visible:    false,
		TaxCode:    "",
		Status:     FallbackPickupSlotVarianceStatusDraft,
	}
}

// FallbackPickupSlotVarianceRule is a rule a fallback pickup slot variance must pass. Check returns its
// problems, or none.
type FallbackPickupSlotVarianceRule interface {
	Check(item *FallbackPickupSlotVariance) []string
}

type FallbackPickupSlotVarianceThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackPickupSlotVarianceRule = (*FallbackPickupSlotVarianceThresholdRangeRule)(nil)

func (f *FallbackPickupSlotVarianceThresholdRangeRule) Check(item *FallbackPickupSlotVariance) []string {
	value := item.Threshold
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackPickupSlotVarianceRequiredSegmentRule struct {
	Message string
}

var _ FallbackPickupSlotVarianceRule = (*FallbackPickupSlotVarianceRequiredSegmentRule)(nil)

func (f *FallbackPickupSlotVarianceRequiredSegmentRule) Check(item *FallbackPickupSlotVariance) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPickupSlotVarianceRequiredTaxCodeRule struct {
	Message string
}

var _ FallbackPickupSlotVarianceRule = (*FallbackPickupSlotVarianceRequiredTaxCodeRule)(nil)

func (f *FallbackPickupSlotVarianceRequiredTaxCodeRule) Check(item *FallbackPickupSlotVariance) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPickupSlotVarianceCodePrefixRule struct {
	Prefix string
}

var _ FallbackPickupSlotVarianceRule = (*FallbackPickupSlotVarianceCodePrefixRule)(nil)

func (f *FallbackPickupSlotVarianceCodePrefixRule) Check(item *FallbackPickupSlotVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackPickupSlotVarianceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FallbackPickupSlotVarianceRule = (*FallbackPickupSlotVarianceAttemptsRangeRule)(nil)

func (f *FallbackPickupSlotVarianceAttemptsRangeRule) Check(item *FallbackPickupSlotVariance) []string {
	value := item.Attempts
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackPickupSlotVarianceValidator runs every rule of a fallback pickup slot variance.
type FallbackPickupSlotVarianceValidator struct {
	Rules []FallbackPickupSlotVarianceRule
}

func (f *FallbackPickupSlotVarianceValidator) Validate(item *FallbackPickupSlotVariance) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackPickupSlotVarianceValidator) RequireValid(item *FallbackPickupSlotVariance) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPickupSlotVarianceValidator) ValidateAll(items []*FallbackPickupSlotVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPickupSlotVarianceValidator() *FallbackPickupSlotVarianceValidator {
	return &FallbackPickupSlotVarianceValidator{
		Rules: []FallbackPickupSlotVarianceRule{
			&FallbackPickupSlotVarianceThresholdRangeRule{Min: 9.1, Max: 4336.6},
			&FallbackPickupSlotVarianceRequiredSegmentRule{
				Message: "fallback pickup slot variance needs this field",
			},
			&FallbackPickupSlotVarianceRequiredTaxCodeRule{
				Message: "fallback pickup slot variance needs this field",
			},
			&FallbackPickupSlotVarianceCodePrefixRule{Prefix: "REF"},
			&FallbackPickupSlotVarianceAttemptsRangeRule{Min: 86400, Max: 86400},
		},
	}
}

// FallbackPickupSlotVarianceStore keeps fallback pickup slot variances by code.
type FallbackPickupSlotVarianceStore interface {
	Find(code string) (*FallbackPickupSlotVariance, bool)
	Save(item *FallbackPickupSlotVariance)
	Remove(code string) bool
	List() []*FallbackPickupSlotVariance
}

// MemoryFallbackPickupSlotVarianceStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPickupSlotVarianceStore struct {
	Items map[string]*FallbackPickupSlotVariance
	Order []string
}

var _ FallbackPickupSlotVarianceStore = (*MemoryFallbackPickupSlotVarianceStore)(nil)

func (m *MemoryFallbackPickupSlotVarianceStore) Find(code string) (*FallbackPickupSlotVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPickupSlotVarianceStore) Save(item *FallbackPickupSlotVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPickupSlotVarianceStore) Remove(code string) bool {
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

func (m *MemoryFallbackPickupSlotVarianceStore) List() []*FallbackPickupSlotVariance {
	out := []*FallbackPickupSlotVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPickupSlotVarianceStore() FallbackPickupSlotVarianceStore {
	return &MemoryFallbackPickupSlotVarianceStore{
		Items: map[string]*FallbackPickupSlotVariance{},
		Order: []string{},
	}
}

// CachedFallbackPickupSlotVarianceStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPickupSlotVarianceStore struct {
	Inner  FallbackPickupSlotVarianceStore
	Cache  *cache.TTLCache[*FallbackPickupSlotVariance]
	Hits   int
	Misses int
}

var _ FallbackPickupSlotVarianceStore = (*CachedFallbackPickupSlotVarianceStore)(nil)

func (c *CachedFallbackPickupSlotVarianceStore) Find(code string) (*FallbackPickupSlotVariance, bool) {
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

func (c *CachedFallbackPickupSlotVarianceStore) Save(item *FallbackPickupSlotVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPickupSlotVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPickupSlotVarianceStore) List() []*FallbackPickupSlotVariance {
	return c.Inner.List()
}

func NewCachedFallbackPickupSlotVarianceStore(inner FallbackPickupSlotVarianceStore, ttl int, clockValue clock.Clock) FallbackPickupSlotVarianceStore {
	return &CachedFallbackPickupSlotVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPickupSlotVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPickupSlotVarianceQuery selects fallback pickup slot variances. Empty fields match all.
type FallbackPickupSlotVarianceQuery struct {
	Segment       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (f *FallbackPickupSlotVarianceQuery) Matches(item *FallbackPickupSlotVariance) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.WindowDays < f.MinWindowDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPickupSlotVarianceQuery) Apply(items []*FallbackPickupSlotVariance) []*FallbackPickupSlotVariance {
	matched := collections.Filter(items, func(candidate *FallbackPickupSlotVariance) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPickupSlotVariances(store FallbackPickupSlotVarianceStore, query *FallbackPickupSlotVarianceQuery) []*FallbackPickupSlotVariance {
	return query.Apply(store.List())
}

// FallbackPickupSlotVarianceFactor is one step of the fallback pickup slot variance calculation.
type FallbackPickupSlotVarianceFactor interface {
	Describe() string
	Adjust(item *FallbackPickupSlotVariance, value float64) float64
}

type MinimumFallbackPickupSlotVarianceAdjuster struct {
	Minimum float64
}

var _ FallbackPickupSlotVarianceFactor = (*MinimumFallbackPickupSlotVarianceAdjuster)(nil)

func (m *MinimumFallbackPickupSlotVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackPickupSlotVarianceAdjuster) Adjust(item *FallbackPickupSlotVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentFallbackPickupSlotVarianceAdjuster struct {
	Factors map[string]float64
}

var _ FallbackPickupSlotVarianceFactor = (*SegmentFallbackPickupSlotVarianceAdjuster)(nil)

func (s *SegmentFallbackPickupSlotVarianceAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFallbackPickupSlotVarianceAdjuster) Adjust(item *FallbackPickupSlotVariance, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingFallbackPickupSlotVarianceAdjuster struct {
	Step float64
}

var _ FallbackPickupSlotVarianceFactor = (*RoundingFallbackPickupSlotVarianceAdjuster)(nil)

func (r *RoundingFallbackPickupSlotVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackPickupSlotVarianceAdjuster) Adjust(item *FallbackPickupSlotVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackPickupSlotVarianceEngine runs the fallback pickup slot variance steps in order and keeps a trace of
// each.
type FallbackPickupSlotVarianceEngine struct {
	Steps   []FallbackPickupSlotVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackPickupSlotVarianceEngine) Run(item *FallbackPickupSlotVariance) float64 {
	current := item.NetTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackPickupSlotVarianceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackPickupSlotVarianceEngine) EvaluateAll(items []*FallbackPickupSlotVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackPickupSlotVarianceEngine() *FallbackPickupSlotVarianceEngine {
	return &FallbackPickupSlotVarianceEngine{
		Steps: []FallbackPickupSlotVarianceFactor{
			&MinimumFallbackPickupSlotVarianceAdjuster{Minimum: 21.7},
			&SegmentFallbackPickupSlotVarianceAdjuster{
				Factors: map[string]float64{"central": 1.13, "north": 1.4, "online": 1.39},
			},
			&RoundingFallbackPickupSlotVarianceAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 24374.4,
	}
}

// FallbackPickupSlotVarianceView how screens and exports show a fallback pickup slot variance.
type FallbackPickupSlotVarianceView struct {
	CodeText     string
	LabelText    string
	AttemptsText string
	WindowDays   string
	Threshold    string
	SegmentText  string
	Visible      string
	TaxCode      string
	StatusLabel  string
}

func ToFallbackPickupSlotVarianceView(item *FallbackPickupSlotVariance) *FallbackPickupSlotVarianceView {
	return &FallbackPickupSlotVarianceView{
		CodeText:     item.Code,
		LabelText:    text.Truncate(item.Label, 40),
		AttemptsText: strconv.Itoa(item.Attempts),
		WindowDays:   strconv.Itoa(item.WindowDays),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		SegmentText:  item.Segment,
		Visible:      fmt.Sprintf("%v", item.Visible),
		TaxCode:      item.TaxCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackPickupSlotVarianceViews(items []*FallbackPickupSlotVariance) []*FallbackPickupSlotVarianceView {
	views := []*FallbackPickupSlotVarianceView{}
	for _, item := range items {
		views = append(views, ToFallbackPickupSlotVarianceView(item))
	}
	return views
}

func SumFallbackPickupSlotVarianceView(view *FallbackPickupSlotVarianceView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedWindowDays) + parsedThreshold, nil
}

// FallbackPickupSlotVarianceDesk moves fallback pickup slot variances through their life cycle and keeps a
// journal of what it did.
type FallbackPickupSlotVarianceDesk struct {
	Store     FallbackPickupSlotVarianceStore
	Validator *FallbackPickupSlotVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackPickupSlotVarianceEngine
}

func (f *FallbackPickupSlotVarianceDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackPickupSlotVarianceDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback pickup slot variance %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackPickupSlotVarianceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *FallbackPickupSlotVarianceDesk) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback pickup slot variance %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackPickupSlotVarianceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *FallbackPickupSlotVarianceDesk) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback pickup slot variance %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackPickupSlotVarianceDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackPickupSlotVarianceDesk(store FallbackPickupSlotVarianceStore, clockValue clock.Clock) *FallbackPickupSlotVarianceDesk {
	return &FallbackPickupSlotVarianceDesk{
		Store:     store,
		Validator: DefaultFallbackPickupSlotVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackPickupSlotVarianceEngine(),
	}
}

// NormalizeFallbackPickupSlotVarianceCode puts a fallback pickup slot variance code in its canonical FPSV-
// form.
func NormalizeFallbackPickupSlotVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FPSV-") {
		return clean
	}
	return fmt.Sprintf("FPSV-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyFallbackPickupSlotVariance names the band a fallback pickup slot variance score falls in.
func ClassifyFallbackPickupSlotVariance(score float64) string {
	if score < 12.7 {
		return "critical"
	}
	if score < 38.5 {
		return "high"
	}
	if score < 86.4 {
		return "medium"
	}
	return "elevated"
}

func FallbackPickupSlotVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func FallbackPickupSlotVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
