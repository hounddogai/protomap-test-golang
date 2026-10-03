package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackTransferSegmentStatus where a fallback transfer segment is in its life cycle.
type FallbackTransferSegmentStatus string

const (
	FallbackTransferSegmentStatusNew     FallbackTransferSegmentStatus = "new"
	FallbackTransferSegmentStatusQueued  FallbackTransferSegmentStatus = "queued"
	FallbackTransferSegmentStatusRunning FallbackTransferSegmentStatus = "running"
	FallbackTransferSegmentStatusDone    FallbackTransferSegmentStatus = "done"
	FallbackTransferSegmentStatusFailed  FallbackTransferSegmentStatus = "failed"
)

// FallbackTransferSegment is the record of a fallback transfer segment and its current status.
type FallbackTransferSegment struct {
	Code         string
	Name         string
	OwnerID      string
	DiscountRate float64
	Minimum      float64
	Limit        int
	Timezone     string
	ShelfCode    string
	Status       FallbackTransferSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackTransferSegment) IsTerminal() bool {
	switch f.Status {
	case FallbackTransferSegmentStatusFailed:
		return true
	}
	return false
}

func (f *FallbackTransferSegment) CanMoveTo(next FallbackTransferSegmentStatus) bool {
	switch f.Status {
	case FallbackTransferSegmentStatusNew:
		switch next {
		case FallbackTransferSegmentStatusRunning, FallbackTransferSegmentStatusFailed:
			return true
		}
		return false
	case FallbackTransferSegmentStatusQueued:
		switch next {
		case FallbackTransferSegmentStatusDone:
			return true
		}
		return false
	case FallbackTransferSegmentStatusRunning:
		switch next {
		case FallbackTransferSegmentStatusDone, FallbackTransferSegmentStatusFailed:
			return true
		}
		return false
	case FallbackTransferSegmentStatusDone:
		return next == FallbackTransferSegmentStatusFailed
	}
	return false
}

func (f *FallbackTransferSegment) MoveTo(next FallbackTransferSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback transfer segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackTransferSegment) Label() string {
	return fmt.Sprintf("%v %v", "fallback transfer segment", f.Code)
}

func (f *FallbackTransferSegment) EffectiveExposure() float64 {
	return math.Round((f.Minimum+f.DiscountRate)*100) / 100
}

func (f *FallbackTransferSegment) Copy() *FallbackTransferSegment {
	return &FallbackTransferSegment{
		Code:         f.Code,
		Name:         f.Name,
		OwnerID:      f.OwnerID,
		DiscountRate: f.DiscountRate,
		Minimum:      f.Minimum,
		Limit:        f.Limit,
		Timezone:     f.Timezone,
		ShelfCode:    f.ShelfCode,
		Status:       f.Status,
	}
}

func (f *FallbackTransferSegment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackTransferSegment starts a fallback transfer segment in status new.
func NewFallbackTransferSegment(code string, name string) *FallbackTransferSegment {
	return &FallbackTransferSegment{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		DiscountRate: 0.0,
		Minimum:      0.0,
		Limit:        0,
		Timezone:     "",
		ShelfCode:    "",
		Status:       FallbackTransferSegmentStatusNew,
	}
}

// FallbackTransferSegmentRule is a rule a fallback transfer segment must pass. Check returns its problems, or
// none.
type FallbackTransferSegmentRule interface {
	Check(item *FallbackTransferSegment) []string
}

type FallbackTransferSegmentRequiredOwnerIDRule struct {
	Message string
}

var _ FallbackTransferSegmentRule = (*FallbackTransferSegmentRequiredOwnerIDRule)(nil)

func (f *FallbackTransferSegmentRequiredOwnerIDRule) Check(item *FallbackTransferSegment) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTransferSegmentCodeLengthRule struct {
	MaxLength int
}

var _ FallbackTransferSegmentRule = (*FallbackTransferSegmentCodeLengthRule)(nil)

func (f *FallbackTransferSegmentCodeLengthRule) Check(item *FallbackTransferSegment) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTransferSegmentNameLengthRule struct {
	MaxLength int
}

var _ FallbackTransferSegmentRule = (*FallbackTransferSegmentNameLengthRule)(nil)

func (f *FallbackTransferSegmentNameLengthRule) Check(item *FallbackTransferSegment) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTransferSegmentRequiredNameRule struct {
	Message string
}

var _ FallbackTransferSegmentRule = (*FallbackTransferSegmentRequiredNameRule)(nil)

func (f *FallbackTransferSegmentRequiredNameRule) Check(item *FallbackTransferSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTransferSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ FallbackTransferSegmentRule = (*FallbackTransferSegmentAllowedCodeRule)(nil)

func (f *FallbackTransferSegmentAllowedCodeRule) Check(item *FallbackTransferSegment) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

// FallbackTransferSegmentValidator runs every rule of a fallback transfer segment.
type FallbackTransferSegmentValidator struct {
	Rules []FallbackTransferSegmentRule
}

func (f *FallbackTransferSegmentValidator) Validate(item *FallbackTransferSegment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackTransferSegmentValidator) RequireValid(item *FallbackTransferSegment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackTransferSegmentValidator) ValidateAll(items []*FallbackTransferSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackTransferSegmentValidator() *FallbackTransferSegmentValidator {
	return &FallbackTransferSegmentValidator{
		Rules: []FallbackTransferSegmentRule{
			&FallbackTransferSegmentRequiredOwnerIDRule{Message: "fallback transfer segment needs an entry"},
			&FallbackTransferSegmentCodeLengthRule{MaxLength: 1000},
			&FallbackTransferSegmentNameLengthRule{MaxLength: 86400},
			&FallbackTransferSegmentRequiredNameRule{Message: "fallback transfer segment needs a value"},
			&FallbackTransferSegmentAllowedCodeRule{Allowed: []string{"weighted", "weighted"}},
		},
	}
}

// FallbackTransferSegmentStore keeps fallback transfer segments by code.
type FallbackTransferSegmentStore interface {
	Find(code string) (*FallbackTransferSegment, bool)
	Save(item *FallbackTransferSegment)
	Remove(code string) bool
	List() []*FallbackTransferSegment
}

// MemoryFallbackTransferSegmentStore keeps records in memory, in the order they were first saved.
type MemoryFallbackTransferSegmentStore struct {
	Items map[string]*FallbackTransferSegment
	Order []string
}

var _ FallbackTransferSegmentStore = (*MemoryFallbackTransferSegmentStore)(nil)

func (m *MemoryFallbackTransferSegmentStore) Find(code string) (*FallbackTransferSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackTransferSegmentStore) Save(item *FallbackTransferSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackTransferSegmentStore) Remove(code string) bool {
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

func (m *MemoryFallbackTransferSegmentStore) List() []*FallbackTransferSegment {
	out := []*FallbackTransferSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackTransferSegmentStore() FallbackTransferSegmentStore {
	return &MemoryFallbackTransferSegmentStore{Items: map[string]*FallbackTransferSegment{}, Order: []string{}}
}

// CachedFallbackTransferSegmentStore serves reads from a short-lived cache in front of another store.
type CachedFallbackTransferSegmentStore struct {
	Inner  FallbackTransferSegmentStore
	Cache  *cache.TTLCache[*FallbackTransferSegment]
	Hits   int
	Misses int
}

var _ FallbackTransferSegmentStore = (*CachedFallbackTransferSegmentStore)(nil)

func (c *CachedFallbackTransferSegmentStore) Find(code string) (*FallbackTransferSegment, bool) {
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

func (c *CachedFallbackTransferSegmentStore) Save(item *FallbackTransferSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackTransferSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackTransferSegmentStore) List() []*FallbackTransferSegment {
	return c.Inner.List()
}

func NewCachedFallbackTransferSegmentStore(inner FallbackTransferSegmentStore, ttl int, clockValue clock.Clock) FallbackTransferSegmentStore {
	return &CachedFallbackTransferSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackTransferSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackTransferSegmentQuery selects fallback transfer segments. Empty fields match all.
type FallbackTransferSegmentQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FallbackTransferSegmentQuery) Matches(item *FallbackTransferSegment) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackTransferSegmentQuery) Apply(items []*FallbackTransferSegment) []*FallbackTransferSegment {
	matched := collections.Filter(items, func(candidate *FallbackTransferSegment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackTransferSegments(store FallbackTransferSegmentStore, query *FallbackTransferSegmentQuery) []*FallbackTransferSegment {
	return query.Apply(store.List())
}

// FallbackTransferSegmentFactor is one step of the fallback transfer segment calculation.
type FallbackTransferSegmentFactor interface {
	Describe() string
	Adjust(item *FallbackTransferSegment, value float64) float64
}

type FallbackTransferSegmentMinimumOffsetAdjuster struct {
	Weight float64
}

var _ FallbackTransferSegmentFactor = (*FallbackTransferSegmentMinimumOffsetAdjuster)(nil)

func (f *FallbackTransferSegmentMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", f.Weight)
}

func (f *FallbackTransferSegmentMinimumOffsetAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	return value + item.Minimum*f.Weight
}

type MinimumFallbackTransferSegmentAdjuster struct {
	Minimum float64
}

var _ FallbackTransferSegmentFactor = (*MinimumFallbackTransferSegmentAdjuster)(nil)

func (m *MinimumFallbackTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackTransferSegmentAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingFallbackTransferSegmentAdjuster struct {
	Step float64
}

var _ FallbackTransferSegmentFactor = (*RoundingFallbackTransferSegmentAdjuster)(nil)

func (r *RoundingFallbackTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackTransferSegmentAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredFallbackTransferSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackTransferSegmentFactor = (*TieredFallbackTransferSegmentAdjuster)(nil)

func (tftsa *TieredFallbackTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tftsa.Bounds))
}

func (tftsa *TieredFallbackTransferSegmentAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	for index := range len(tftsa.Bounds) {
		if value <= tftsa.Bounds[index] && index < len(tftsa.Rates) {
			return value * tftsa.Rates[index]
		}
	}
	return value
}

type CapFallbackTransferSegmentAdjuster struct {
	Cap float64
}

var _ FallbackTransferSegmentFactor = (*CapFallbackTransferSegmentAdjuster)(nil)

func (c *CapFallbackTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackTransferSegmentAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFallbackTransferSegmentAdjuster struct {
	Percent float64
}

var _ FallbackTransferSegmentFactor = (*PercentFallbackTransferSegmentAdjuster)(nil)

func (p *PercentFallbackTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackTransferSegmentAdjuster) Adjust(item *FallbackTransferSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackTransferSegmentEngine runs the fallback transfer segment steps in order and keeps a trace of each.
type FallbackTransferSegmentEngine struct {
	Steps   []FallbackTransferSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackTransferSegmentEngine) Compute(item *FallbackTransferSegment) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackTransferSegmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackTransferSegmentEngine) EvaluateAll(items []*FallbackTransferSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackTransferSegmentEngine() *FallbackTransferSegmentEngine {
	return &FallbackTransferSegmentEngine{
		Steps: []FallbackTransferSegmentFactor{
			&FallbackTransferSegmentMinimumOffsetAdjuster{Weight: 1.45},
			&MinimumFallbackTransferSegmentAdjuster{Minimum: 35.7},
			&RoundingFallbackTransferSegmentAdjuster{Step: 0.5},
			&TieredFallbackTransferSegmentAdjuster{
				Bounds: []float64{5196.0, 5250.0},
				Rates:  []float64{1.12, 0.96},
			},
			&CapFallbackTransferSegmentAdjuster{Cap: 2490.0},
			&PercentFallbackTransferSegmentAdjuster{Percent: -11.4},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 30686.4,
	}
}

// FallbackTransferSegmentView how screens and exports show a fallback transfer segment.
type FallbackTransferSegmentView struct {
	CodeText     string
	Name         string
	OwnerIDText  string
	DiscountRate string
	MinimumText  string
	LimitText    string
	Timezone     string
	ShelfCode    string
	StatusLabel  string
}

func ToFallbackTransferSegmentView(item *FallbackTransferSegment) *FallbackTransferSegmentView {
	return &FallbackTransferSegmentView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 80),
		OwnerIDText:  item.OwnerID,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		MinimumText:  strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LimitText:    strconv.Itoa(item.Limit),
		Timezone:     text.Truncate(item.Timezone, 64),
		ShelfCode:    item.ShelfCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackTransferSegmentViews(items []*FallbackTransferSegment) []*FallbackTransferSegmentView {
	views := []*FallbackTransferSegmentView{}
	for _, item := range items {
		views = append(views, ToFallbackTransferSegmentView(item))
	}
	return views
}

func SumFallbackTransferSegmentView(view *FallbackTransferSegmentView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedDiscountRate + parsedMinimum + float64(parsedLimit), nil
}

// NormalizeFallbackTransferSegmentCode puts a fallback transfer segment code in its canonical FTS- form.
func NormalizeFallbackTransferSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FTS-") {
		return clean
	}
	return fmt.Sprintf("FTS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFallbackTransferSegment runs the default retry policy against a probe that succeeds late.
func ProbeFallbackTransferSegment() int {
	policy := retry.DefaultPolicy("fallback-transfer-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FallbackTransferSegmentBudgetFit counts how many amounts fit in a budget of 36223.0, in order.
func FallbackTransferSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36223.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
