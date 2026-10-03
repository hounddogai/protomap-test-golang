package batch

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingPriceZoneThresholdStatus where a rolling price zone threshold is in its life cycle.
type RollingPriceZoneThresholdStatus string

const (
	RollingPriceZoneThresholdStatusCreated   RollingPriceZoneThresholdStatus = "created"
	RollingPriceZoneThresholdStatusValidated RollingPriceZoneThresholdStatus = "validated"
	RollingPriceZoneThresholdStatusPublished RollingPriceZoneThresholdStatus = "published"
	RollingPriceZoneThresholdStatusRetired   RollingPriceZoneThresholdStatus = "retired"
)

// RollingPriceZoneThreshold is a rolling price zone threshold as the price zone team keeps it.
type RollingPriceZoneThreshold struct {
	Code            string
	Title           string
	Ratio           float64
	VendorID        string
	DurationMinutes int
	Visible         bool
	Status          RollingPriceZoneThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingPriceZoneThreshold) IsTerminal() bool {
	switch r.Status {
	case RollingPriceZoneThresholdStatusRetired:
		return true
	}
	return false
}

func (r *RollingPriceZoneThreshold) CanMoveTo(next RollingPriceZoneThresholdStatus) bool {
	switch r.Status {
	case RollingPriceZoneThresholdStatusCreated:
		return next == RollingPriceZoneThresholdStatusRetired
	case RollingPriceZoneThresholdStatusValidated:
		return next == RollingPriceZoneThresholdStatusPublished || next == RollingPriceZoneThresholdStatusRetired
	case RollingPriceZoneThresholdStatusPublished:
		return next == RollingPriceZoneThresholdStatusRetired
	}
	return false
}

func (r *RollingPriceZoneThreshold) MoveTo(next RollingPriceZoneThresholdStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling price zone threshold %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingPriceZoneThreshold) Label() string {
	return fmt.Sprintf("%v %v", "rolling price zone threshold", r.Code)
}

func (r *RollingPriceZoneThreshold) ProjectedExposure() float64 {
	return math.Round((r.Ratio+float64(r.DurationMinutes))*100) / 100
}

func (r *RollingPriceZoneThreshold) Copy() *RollingPriceZoneThreshold {
	return &RollingPriceZoneThreshold{
		Code:            r.Code,
		Title:           r.Title,
		Ratio:           r.Ratio,
		VendorID:        r.VendorID,
		DurationMinutes: r.DurationMinutes,
		Visible:         r.Visible,
		Status:          r.Status,
	}
}

func (r *RollingPriceZoneThreshold) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingPriceZoneThreshold starts a rolling price zone threshold in status created.
func NewRollingPriceZoneThreshold(code string, title string) *RollingPriceZoneThreshold {
	return &RollingPriceZoneThreshold{
		Code:            code,
		Title:           title,
		Ratio:           0.0,
		VendorID:        "",
		DurationMinutes: 0,
		Visible:         false,
		Status:          RollingPriceZoneThresholdStatusCreated,
	}
}

// RollingPriceZoneThresholdRule is a rule a rolling price zone threshold must pass. Check returns its
// problems, or none.
type RollingPriceZoneThresholdRule interface {
	Check(item *RollingPriceZoneThreshold) []string
}

type RollingPriceZoneThresholdDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdDurationMinutesRangeRule)(nil)

func (r *RollingPriceZoneThresholdDurationMinutesRangeRule) Check(item *RollingPriceZoneThreshold) []string {
	value := item.DurationMinutes
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingPriceZoneThresholdRequiredVendorIDRule struct {
	Message string
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdRequiredVendorIDRule)(nil)

func (r *RollingPriceZoneThresholdRequiredVendorIDRule) Check(item *RollingPriceZoneThreshold) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPriceZoneThresholdTitleLengthRule struct {
	MaxLength int
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdTitleLengthRule)(nil)

func (r *RollingPriceZoneThresholdTitleLengthRule) Check(item *RollingPriceZoneThreshold) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPriceZoneThresholdRequiredTitleRule struct {
	Message string
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdRequiredTitleRule)(nil)

func (r *RollingPriceZoneThresholdRequiredTitleRule) Check(item *RollingPriceZoneThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPriceZoneThresholdRequiredCodeRule struct {
	Message string
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdRequiredCodeRule)(nil)

func (r *RollingPriceZoneThresholdRequiredCodeRule) Check(item *RollingPriceZoneThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPriceZoneThresholdCodePrefixRule struct {
	Prefix string
}

var _ RollingPriceZoneThresholdRule = (*RollingPriceZoneThresholdCodePrefixRule)(nil)

func (r *RollingPriceZoneThresholdCodePrefixRule) Check(item *RollingPriceZoneThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingPriceZoneThresholdValidator runs every rule of a rolling price zone threshold.
type RollingPriceZoneThresholdValidator struct {
	Rules []RollingPriceZoneThresholdRule
}

func (r *RollingPriceZoneThresholdValidator) Validate(item *RollingPriceZoneThreshold) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingPriceZoneThresholdValidator) RequireValid(item *RollingPriceZoneThreshold) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingPriceZoneThresholdValidator) ValidateAll(items []*RollingPriceZoneThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingPriceZoneThresholdValidator() *RollingPriceZoneThresholdValidator {
	return &RollingPriceZoneThresholdValidator{
		Rules: []RollingPriceZoneThresholdRule{
			&RollingPriceZoneThresholdDurationMinutesRangeRule{Min: 255, Max: 1000},
			&RollingPriceZoneThresholdRequiredVendorIDRule{
				Message: "rolling price zone threshold needs an entry",
			},
			&RollingPriceZoneThresholdTitleLengthRule{MaxLength: 120},
			&RollingPriceZoneThresholdRequiredTitleRule{
				Message: "rolling price zone threshold needs this field",
			},
			&RollingPriceZoneThresholdRequiredCodeRule{Message: "rolling price zone threshold needs an entry"},
			&RollingPriceZoneThresholdCodePrefixRule{Prefix: "X"},
		},
	}
}

// RollingPriceZoneThresholdStore keeps rolling price zone thresholds by code.
type RollingPriceZoneThresholdStore interface {
	Find(code string) (*RollingPriceZoneThreshold, bool)
	Save(item *RollingPriceZoneThreshold)
	Remove(code string) bool
	List() []*RollingPriceZoneThreshold
}

// MemoryRollingPriceZoneThresholdStore keeps records in memory, in the order they were first saved.
type MemoryRollingPriceZoneThresholdStore struct {
	Items map[string]*RollingPriceZoneThreshold
	Order []string
}

var _ RollingPriceZoneThresholdStore = (*MemoryRollingPriceZoneThresholdStore)(nil)

func (m *MemoryRollingPriceZoneThresholdStore) Find(code string) (*RollingPriceZoneThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingPriceZoneThresholdStore) Save(item *RollingPriceZoneThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingPriceZoneThresholdStore) Remove(code string) bool {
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

func (m *MemoryRollingPriceZoneThresholdStore) List() []*RollingPriceZoneThreshold {
	out := []*RollingPriceZoneThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingPriceZoneThresholdStore() RollingPriceZoneThresholdStore {
	return &MemoryRollingPriceZoneThresholdStore{
		Items: map[string]*RollingPriceZoneThreshold{},
		Order: []string{},
	}
}

// CachedRollingPriceZoneThresholdStore serves reads from a short-lived cache in front of another store.
type CachedRollingPriceZoneThresholdStore struct {
	Inner  RollingPriceZoneThresholdStore
	Cache  *cache.TTLCache[*RollingPriceZoneThreshold]
	Hits   int
	Misses int
}

var _ RollingPriceZoneThresholdStore = (*CachedRollingPriceZoneThresholdStore)(nil)

func (c *CachedRollingPriceZoneThresholdStore) Find(code string) (*RollingPriceZoneThreshold, bool) {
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

func (c *CachedRollingPriceZoneThresholdStore) Save(item *RollingPriceZoneThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingPriceZoneThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingPriceZoneThresholdStore) List() []*RollingPriceZoneThreshold {
	return c.Inner.List()
}

func NewCachedRollingPriceZoneThresholdStore(inner RollingPriceZoneThresholdStore, ttl int, clockValue clock.Clock) RollingPriceZoneThresholdStore {
	return &CachedRollingPriceZoneThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingPriceZoneThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingPriceZoneThresholdQuery selects rolling price zone thresholds. Empty fields match all.
type RollingPriceZoneThresholdQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RollingPriceZoneThresholdQuery) Matches(item *RollingPriceZoneThreshold) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingPriceZoneThresholdQuery) Apply(items []*RollingPriceZoneThreshold) []*RollingPriceZoneThreshold {
	matched := collections.Filter(items, func(candidate *RollingPriceZoneThreshold) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingPriceZoneThresholds(store RollingPriceZoneThresholdStore, query *RollingPriceZoneThresholdQuery) []*RollingPriceZoneThreshold {
	return query.Apply(store.List())
}

// RollingPriceZoneThresholdAdjuster is one step of the rolling price zone threshold calculation.
type RollingPriceZoneThresholdAdjuster interface {
	Describe() string
	Adjust(item *RollingPriceZoneThreshold, value float64) float64
}

type RollingPriceZoneThresholdDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ RollingPriceZoneThresholdAdjuster = (*RollingPriceZoneThresholdDurationMinutesOffsetAdjuster)(nil)

func (r *RollingPriceZoneThresholdDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", r.Weight)
}

func (r *RollingPriceZoneThresholdDurationMinutesOffsetAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	return value + float64(item.DurationMinutes)*r.Weight
}

type RoundingRollingPriceZoneThresholdAdjuster struct {
	Step float64
}

var _ RollingPriceZoneThresholdAdjuster = (*RoundingRollingPriceZoneThresholdAdjuster)(nil)

func (r *RoundingRollingPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingPriceZoneThresholdAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRollingPriceZoneThresholdAdjuster struct {
	Cap float64
}

var _ RollingPriceZoneThresholdAdjuster = (*CapRollingPriceZoneThresholdAdjuster)(nil)

func (c *CapRollingPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingPriceZoneThresholdAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRollingPriceZoneThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingPriceZoneThresholdAdjuster = (*TieredRollingPriceZoneThresholdAdjuster)(nil)

func (trpzta *TieredRollingPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpzta.Bounds))
}

func (trpzta *TieredRollingPriceZoneThresholdAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	for index := range len(trpzta.Bounds) {
		if value <= trpzta.Bounds[index] && index < len(trpzta.Rates) {
			return value * trpzta.Rates[index]
		}
	}
	return value
}

type MinimumRollingPriceZoneThresholdAdjuster struct {
	Minimum float64
}

var _ RollingPriceZoneThresholdAdjuster = (*MinimumRollingPriceZoneThresholdAdjuster)(nil)

func (m *MinimumRollingPriceZoneThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingPriceZoneThresholdAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleRollingPriceZoneThresholdAdjuster struct {
	Factors map[string]float64
}

var _ RollingPriceZoneThresholdAdjuster = (*TitleRollingPriceZoneThresholdAdjuster)(nil)

func (trpzta *TitleRollingPriceZoneThresholdAdjuster) Describe() string {
	return "by title"
}

func (trpzta *TitleRollingPriceZoneThresholdAdjuster) Adjust(item *RollingPriceZoneThreshold, value float64) float64 {
	factor, ok := trpzta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RollingPriceZoneThresholdEngine runs the rolling price zone threshold steps in order and keeps a trace of
// each.
type RollingPriceZoneThresholdEngine struct {
	Steps   []RollingPriceZoneThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingPriceZoneThresholdEngine) Compute(item *RollingPriceZoneThreshold) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingPriceZoneThresholdEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingPriceZoneThresholdEngine) EvaluateAll(items []*RollingPriceZoneThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingPriceZoneThresholdEngine() *RollingPriceZoneThresholdEngine {
	return &RollingPriceZoneThresholdEngine{
		Steps: []RollingPriceZoneThresholdAdjuster{
			&RollingPriceZoneThresholdDurationMinutesOffsetAdjuster{Weight: 0.28},
			&RoundingRollingPriceZoneThresholdAdjuster{Step: 0.25},
			&CapRollingPriceZoneThresholdAdjuster{Cap: 4835.0},
			&TieredRollingPriceZoneThresholdAdjuster{
				Bounds: []float64{5714.0, 6759.0},
				Rates:  []float64{1.1, 1.1},
			},
			&MinimumRollingPriceZoneThresholdAdjuster{Minimum: 18.5},
			&TitleRollingPriceZoneThresholdAdjuster{
				Factors: map[string]float64{"north": 1.21, "south": 1.39, "west": 1.29},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 98395.9,
	}
}

// ClassifyRollingPriceZoneThreshold names the band a rolling price zone threshold score falls in.
func ClassifyRollingPriceZoneThreshold(score float64) string {
	if score < 11.0 {
		return "critical"
	}
	if score < 68.4 {
		return "medium"
	}
	return "high"
}

// ProbeRollingPriceZoneThreshold runs the default retry policy against a probe that succeeds late.
func ProbeRollingPriceZoneThreshold() int {
	policy := retry.DefaultPolicy("rolling-price-zone-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RollingPriceZoneThresholdBudgetFit counts how many amounts fit in a budget of 17653.0, in order.
func RollingPriceZoneThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17653.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
