// Package milestone holds the fallback elasticity milestone records of pricingops's elasticity work, and the
// rules, stores, and calculations around them.
package milestone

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

// FallbackElasticityMilestoneStatus where a fallback elasticity milestone is in its life cycle.
type FallbackElasticityMilestoneStatus string

const (
	FallbackElasticityMilestoneStatusOpen     FallbackElasticityMilestoneStatus = "open"
	FallbackElasticityMilestoneStatusInReview FallbackElasticityMilestoneStatus = "in_review"
	FallbackElasticityMilestoneStatusResolved FallbackElasticityMilestoneStatus = "resolved"
	FallbackElasticityMilestoneStatusReopened FallbackElasticityMilestoneStatus = "reopened"
	FallbackElasticityMilestoneStatusArchived FallbackElasticityMilestoneStatus = "archived"
)

// FallbackElasticityMilestone is the record of a fallback elasticity milestone and its current status.
type FallbackElasticityMilestone struct {
	Code       string
	Title      string
	Minimum    float64
	Attributes map[string]string
	VendorID   string
	ExpiresAt  int
	Ratio      float64
	Unit       string
	StoreID    string
	Status     FallbackElasticityMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackElasticityMilestone) IsTerminal() bool {
	switch f.Status {
	case FallbackElasticityMilestoneStatusArchived:
		return true
	}
	return false
}

func (f *FallbackElasticityMilestone) CanMoveTo(next FallbackElasticityMilestoneStatus) bool {
	switch f.Status {
	case FallbackElasticityMilestoneStatusOpen:
		return next == FallbackElasticityMilestoneStatusInReview || next == FallbackElasticityMilestoneStatusArchived
	case FallbackElasticityMilestoneStatusInReview:
		return next == FallbackElasticityMilestoneStatusReopened
	case FallbackElasticityMilestoneStatusResolved:
		switch next {
		case FallbackElasticityMilestoneStatusArchived:
			return true
		}
		return false
	case FallbackElasticityMilestoneStatusReopened:
		switch next {
		case FallbackElasticityMilestoneStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackElasticityMilestone) MoveTo(next FallbackElasticityMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback elasticity milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackElasticityMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Title)
}

func (f *FallbackElasticityMilestone) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackElasticityMilestone) AdjustedExposure() float64 {
	return math.Round(float64(f.ExpiresAt)*f.Minimum*100) / 100
}

func (f *FallbackElasticityMilestone) Copy() *FallbackElasticityMilestone {
	return &FallbackElasticityMilestone{
		Code:       f.Code,
		Title:      f.Title,
		Minimum:    f.Minimum,
		Attributes: f.Attributes,
		VendorID:   f.VendorID,
		ExpiresAt:  f.ExpiresAt,
		Ratio:      f.Ratio,
		Unit:       f.Unit,
		StoreID:    f.StoreID,
		Status:     f.Status,
	}
}

func (f *FallbackElasticityMilestone) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFallbackElasticityMilestone starts a fallback elasticity milestone in status open.
func NewFallbackElasticityMilestone(code string, title string) *FallbackElasticityMilestone {
	return &FallbackElasticityMilestone{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		Attributes: map[string]string{},
		VendorID:   "",
		ExpiresAt:  0,
		Ratio:      0.0,
		Unit:       "",
		StoreID:    "",
		Status:     FallbackElasticityMilestoneStatusOpen,
	}
}

// FallbackElasticityMilestoneRule is a rule a fallback elasticity milestone must pass. Check returns its
// problems, or none.
type FallbackElasticityMilestoneRule interface {
	Check(item *FallbackElasticityMilestone) []string
}

type FallbackElasticityMilestoneRequiredCodeRule struct {
	Message string
}

var _ FallbackElasticityMilestoneRule = (*FallbackElasticityMilestoneRequiredCodeRule)(nil)

func (f *FallbackElasticityMilestoneRequiredCodeRule) Check(item *FallbackElasticityMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackElasticityMilestoneRatioRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackElasticityMilestoneRule = (*FallbackElasticityMilestoneRatioRangeRule)(nil)

func (f *FallbackElasticityMilestoneRatioRangeRule) Check(item *FallbackElasticityMilestone) []string {
	value := item.Ratio
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackElasticityMilestoneRequiredTitleRule struct {
	Message string
}

var _ FallbackElasticityMilestoneRule = (*FallbackElasticityMilestoneRequiredTitleRule)(nil)

func (f *FallbackElasticityMilestoneRequiredTitleRule) Check(item *FallbackElasticityMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackElasticityMilestoneMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackElasticityMilestoneRule = (*FallbackElasticityMilestoneMinimumRangeRule)(nil)

func (f *FallbackElasticityMilestoneMinimumRangeRule) Check(item *FallbackElasticityMilestone) []string {
	value := item.Minimum
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackElasticityMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ FallbackElasticityMilestoneRule = (*FallbackElasticityMilestoneCodeLengthRule)(nil)

func (f *FallbackElasticityMilestoneCodeLengthRule) Check(item *FallbackElasticityMilestone) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackElasticityMilestoneValidator runs every rule of a fallback elasticity milestone.
type FallbackElasticityMilestoneValidator struct {
	Rules []FallbackElasticityMilestoneRule
}

func (f *FallbackElasticityMilestoneValidator) Validate(item *FallbackElasticityMilestone) []string {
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

func (f *FallbackElasticityMilestoneValidator) RequireValid(item *FallbackElasticityMilestone) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackElasticityMilestoneValidator) ValidateAll(items []*FallbackElasticityMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackElasticityMilestoneValidator() *FallbackElasticityMilestoneValidator {
	return &FallbackElasticityMilestoneValidator{
		Rules: []FallbackElasticityMilestoneRule{
			&FallbackElasticityMilestoneRequiredCodeRule{
				Message: "fallback elasticity milestone needs this field",
			},
			&FallbackElasticityMilestoneRatioRangeRule{Min: 0.1, Max: 2647.8},
			&FallbackElasticityMilestoneRequiredTitleRule{
				Message: "fallback elasticity milestone needs a value",
			},
			&FallbackElasticityMilestoneMinimumRangeRule{Min: 2.8, Max: 1108.7},
			&FallbackElasticityMilestoneCodeLengthRule{MaxLength: 3600},
		},
	}
}

// FallbackElasticityMilestoneStore keeps fallback elasticity milestones by code.
type FallbackElasticityMilestoneStore interface {
	Find(code string) (*FallbackElasticityMilestone, bool)
	Save(item *FallbackElasticityMilestone)
	Remove(code string) bool
	List() []*FallbackElasticityMilestone
}

// MemoryFallbackElasticityMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFallbackElasticityMilestoneStore struct {
	Items map[string]*FallbackElasticityMilestone
	Order []string
}

var _ FallbackElasticityMilestoneStore = (*MemoryFallbackElasticityMilestoneStore)(nil)

func (m *MemoryFallbackElasticityMilestoneStore) Find(code string) (*FallbackElasticityMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackElasticityMilestoneStore) Save(item *FallbackElasticityMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackElasticityMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFallbackElasticityMilestoneStore) List() []*FallbackElasticityMilestone {
	out := []*FallbackElasticityMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackElasticityMilestoneStore() FallbackElasticityMilestoneStore {
	return &MemoryFallbackElasticityMilestoneStore{
		Items: map[string]*FallbackElasticityMilestone{},
		Order: []string{},
	}
}

// CachedFallbackElasticityMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFallbackElasticityMilestoneStore struct {
	Inner  FallbackElasticityMilestoneStore
	Cache  *cache.TTLCache[*FallbackElasticityMilestone]
	Hits   int
	Misses int
}

var _ FallbackElasticityMilestoneStore = (*CachedFallbackElasticityMilestoneStore)(nil)

func (c *CachedFallbackElasticityMilestoneStore) Find(code string) (*FallbackElasticityMilestone, bool) {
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

func (c *CachedFallbackElasticityMilestoneStore) Save(item *FallbackElasticityMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackElasticityMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackElasticityMilestoneStore) List() []*FallbackElasticityMilestone {
	return c.Inner.List()
}

func NewCachedFallbackElasticityMilestoneStore(inner FallbackElasticityMilestoneStore, ttl int, clockValue clock.Clock) FallbackElasticityMilestoneStore {
	return &CachedFallbackElasticityMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackElasticityMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackElasticityMilestoneQuery selects fallback elasticity milestones. Empty fields match all.
type FallbackElasticityMilestoneQuery struct {
	Unit         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (f *FallbackElasticityMilestoneQuery) Matches(item *FallbackElasticityMilestone) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.ExpiresAt < f.MinExpiresAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackElasticityMilestoneQuery) Apply(items []*FallbackElasticityMilestone) []*FallbackElasticityMilestone {
	matched := collections.Filter(items, func(candidate *FallbackElasticityMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackElasticityMilestones(store FallbackElasticityMilestoneStore, query *FallbackElasticityMilestoneQuery) []*FallbackElasticityMilestone {
	return query.Apply(store.List())
}

// FallbackElasticityMilestoneFactor is one step of the fallback elasticity milestone calculation.
type FallbackElasticityMilestoneFactor interface {
	Describe() string
	Adjust(item *FallbackElasticityMilestone, value float64) float64
}

type TieredFallbackElasticityMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackElasticityMilestoneFactor = (*TieredFallbackElasticityMilestoneAdjuster)(nil)

func (tfema *TieredFallbackElasticityMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfema.Bounds))
}

func (tfema *TieredFallbackElasticityMilestoneAdjuster) Adjust(item *FallbackElasticityMilestone, value float64) float64 {
	for index := range len(tfema.Bounds) {
		if value <= tfema.Bounds[index] && index < len(tfema.Rates) {
			return value * tfema.Rates[index]
		}
	}
	return value
}

type UnitFallbackElasticityMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ FallbackElasticityMilestoneFactor = (*UnitFallbackElasticityMilestoneAdjuster)(nil)

func (u *UnitFallbackElasticityMilestoneAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitFallbackElasticityMilestoneAdjuster) Adjust(item *FallbackElasticityMilestone, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFallbackElasticityMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackElasticityMilestoneFactor = (*FlaggedFallbackElasticityMilestoneAdjuster)(nil)

func (f *FlaggedFallbackElasticityMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackElasticityMilestoneAdjuster) Adjust(item *FallbackElasticityMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFallbackElasticityMilestoneAdjuster struct {
	Percent float64
}

var _ FallbackElasticityMilestoneFactor = (*PercentFallbackElasticityMilestoneAdjuster)(nil)

func (p *PercentFallbackElasticityMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackElasticityMilestoneAdjuster) Adjust(item *FallbackElasticityMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackElasticityMilestoneEngine runs the fallback elasticity milestone steps in order and keeps a trace
// of each.
type FallbackElasticityMilestoneEngine struct {
	Steps   []FallbackElasticityMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackElasticityMilestoneEngine) Evaluate(item *FallbackElasticityMilestone) float64 {
	current := item.AdjustedExposure()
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

func (f *FallbackElasticityMilestoneEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackElasticityMilestoneEngine) EvaluateAll(items []*FallbackElasticityMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackElasticityMilestoneEngine(flagsValue *flags.Registry) *FallbackElasticityMilestoneEngine {
	return &FallbackElasticityMilestoneEngine{
		Steps: []FallbackElasticityMilestoneFactor{
			&TieredFallbackElasticityMilestoneAdjuster{
				Bounds: []float64{1256.0, 3727.0, 8191.0},
				Rates:  []float64{1.19, 1.19, 1.19},
			},
			&UnitFallbackElasticityMilestoneAdjuster{
				Factors: map[string]float64{"west": 1.31, "retail": 0.77, "south": 1.37},
			},
			&FlaggedFallbackElasticityMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-elasticity-milestone-primary",
				Percent: -2.9,
			},
			&PercentFallbackElasticityMilestoneAdjuster{Percent: -10.5},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 99517.5,
	}
}

// FallbackElasticityMilestoneView how screens and exports show a fallback elasticity milestone.
type FallbackElasticityMilestoneView struct {
	CodeText    string
	Title       string
	MinimumText string
	VendorID    string
	ExpiresAt   string
	Ratio       string
	Unit        string
	StoreIDText string
	StatusLabel string
}

func ToFallbackElasticityMilestoneView(item *FallbackElasticityMilestone) *FallbackElasticityMilestoneView {
	return &FallbackElasticityMilestoneView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       item.Title,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		VendorID:    text.Truncate(item.VendorID, 80),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Unit:        item.Unit,
		StoreIDText: item.StoreID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackElasticityMilestoneViews(items []*FallbackElasticityMilestone) []*FallbackElasticityMilestoneView {
	views := []*FallbackElasticityMilestoneView{}
	for _, item := range items {
		views = append(views, ToFallbackElasticityMilestoneView(item))
	}
	return views
}

func SumFallbackElasticityMilestoneView(view *FallbackElasticityMilestoneView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMinimum + float64(parsedExpiresAt) + parsedRatio, nil
}

// ProbeFallbackElasticityMilestone runs the default retry policy against a probe that succeeds late.
func ProbeFallbackElasticityMilestone() int {
	policy := retry.DefaultPolicy("fallback-elasticity-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackElasticityMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// FallbackElasticityMilestoneBudgetFit counts how many amounts fit in a budget of 93800.0, in order.
func FallbackElasticityMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93800.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFallbackElasticityMilestone names the band a fallback elasticity milestone score falls in.
func ClassifyFallbackElasticityMilestone(score float64) string {
	if score < 40.6 {
		return "minimal"
	}
	if score < 55.8 {
		return "elevated"
	}
	if score < 66.5 {
		return "ok"
	}
	if score < 79.6 {
		return "watch"
	}
	return "low"
}
