package handoverschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedHandoverRequestStatus where a capped handover request is in its life cycle.
type CappedHandoverRequestStatus string

const (
	CappedHandoverRequestStatusOpen     CappedHandoverRequestStatus = "open"
	CappedHandoverRequestStatusInReview CappedHandoverRequestStatus = "in_review"
	CappedHandoverRequestStatusResolved CappedHandoverRequestStatus = "resolved"
	CappedHandoverRequestStatusReopened CappedHandoverRequestStatus = "reopened"
	CappedHandoverRequestStatusArchived CappedHandoverRequestStatus = "archived"
)

// CappedHandoverRequest is a capped handover request. Its code is unique within a tenant.
type CappedHandoverRequest struct {
	Code     string
	Label    string
	Country  string
	EndsAt   int
	Approved bool
	Ceiling  float64
	Weight   float64
	Active   bool
	Status   CappedHandoverRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedHandoverRequest) IsTerminal() bool {
	switch c.Status {
	case CappedHandoverRequestStatusArchived:
		return true
	}
	return false
}

func (c *CappedHandoverRequest) CanMoveTo(next CappedHandoverRequestStatus) bool {
	switch c.Status {
	case CappedHandoverRequestStatusOpen:
		switch next {
		case CappedHandoverRequestStatusInReview, CappedHandoverRequestStatusResolved:
			return true
		}
		return false
	case CappedHandoverRequestStatusInReview:
		return next == CappedHandoverRequestStatusReopened
	case CappedHandoverRequestStatusResolved:
		switch next {
		case CappedHandoverRequestStatusReopened, CappedHandoverRequestStatusArchived:
			return true
		}
		return false
	case CappedHandoverRequestStatusReopened:
		return next == CappedHandoverRequestStatusArchived
	}
	return false
}

func (c *CappedHandoverRequest) MoveTo(next CappedHandoverRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped handover request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedHandoverRequest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CappedHandoverRequest) WeightedLoad() float64 {
	return math.Round((float64(c.EndsAt)+c.Ceiling)*100) / 100
}

func (c *CappedHandoverRequest) Copy() *CappedHandoverRequest {
	return &CappedHandoverRequest{
		Code:     c.Code,
		Label:    c.Label,
		Country:  c.Country,
		EndsAt:   c.EndsAt,
		Approved: c.Approved,
		Ceiling:  c.Ceiling,
		Weight:   c.Weight,
		Active:   c.Active,
		Status:   c.Status,
	}
}

func (c *CappedHandoverRequest) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCappedHandoverRequest starts a capped handover request in status open.
func NewCappedHandoverRequest(code string, label string) *CappedHandoverRequest {
	return &CappedHandoverRequest{
		Code:     code,
		Label:    label,
		Country:  "",
		EndsAt:   0,
		Approved: false,
		Ceiling:  0.0,
		Weight:   0.0,
		Active:   false,
		Status:   CappedHandoverRequestStatusOpen,
	}
}

// CappedHandoverRequestRule is a rule a capped handover request must pass. Check returns its problems, or
// none.
type CappedHandoverRequestRule interface {
	Check(item *CappedHandoverRequest) []string
}

type CappedHandoverRequestLabelLengthRule struct {
	MaxLength int
}

var _ CappedHandoverRequestRule = (*CappedHandoverRequestLabelLengthRule)(nil)

func (c *CappedHandoverRequestLabelLengthRule) Check(item *CappedHandoverRequest) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedHandoverRequestEndsAtRangeRule struct {
	Min int
	Max int
}

var _ CappedHandoverRequestRule = (*CappedHandoverRequestEndsAtRangeRule)(nil)

func (c *CappedHandoverRequestEndsAtRangeRule) Check(item *CappedHandoverRequest) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedHandoverRequestWeightRangeRule struct {
	Min float64
	Max float64
}

var _ CappedHandoverRequestRule = (*CappedHandoverRequestWeightRangeRule)(nil)

func (c *CappedHandoverRequestWeightRangeRule) Check(item *CappedHandoverRequest) []string {
	value := item.Weight
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, c.Max))
	}
	return problems
}

type CappedHandoverRequestCountryLengthRule struct {
	MaxLength int
}

var _ CappedHandoverRequestRule = (*CappedHandoverRequestCountryLengthRule)(nil)

func (c *CappedHandoverRequestCountryLengthRule) Check(item *CappedHandoverRequest) []string {
	size := len(item.Country)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedHandoverRequestCodePrefixRule struct {
	Prefix string
}

var _ CappedHandoverRequestRule = (*CappedHandoverRequestCodePrefixRule)(nil)

func (c *CappedHandoverRequestCodePrefixRule) Check(item *CappedHandoverRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CappedHandoverRequestValidator runs every rule of a capped handover request.
type CappedHandoverRequestValidator struct {
	Rules []CappedHandoverRequestRule
}

func (c *CappedHandoverRequestValidator) Validate(item *CappedHandoverRequest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedHandoverRequestValidator) RequireValid(item *CappedHandoverRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedHandoverRequestValidator) ValidateAll(items []*CappedHandoverRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedHandoverRequestValidator() *CappedHandoverRequestValidator {
	return &CappedHandoverRequestValidator{
		Rules: []CappedHandoverRequestRule{
			&CappedHandoverRequestLabelLengthRule{MaxLength: 86400},
			&CappedHandoverRequestEndsAtRangeRule{Min: 80, Max: 255},
			&CappedHandoverRequestWeightRangeRule{Min: 2.0, Max: 3024.0},
			&CappedHandoverRequestCountryLengthRule{MaxLength: 64},
			&CappedHandoverRequestCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// CappedHandoverRequestStore keeps capped handover requests by code.
type CappedHandoverRequestStore interface {
	Find(code string) (*CappedHandoverRequest, bool)
	Save(item *CappedHandoverRequest)
	Remove(code string) bool
	List() []*CappedHandoverRequest
}

// MemoryCappedHandoverRequestStore keeps records in memory, in the order they were first saved.
type MemoryCappedHandoverRequestStore struct {
	Items map[string]*CappedHandoverRequest
	Order []string
}

var _ CappedHandoverRequestStore = (*MemoryCappedHandoverRequestStore)(nil)

func (m *MemoryCappedHandoverRequestStore) Find(code string) (*CappedHandoverRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedHandoverRequestStore) Save(item *CappedHandoverRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedHandoverRequestStore) Remove(code string) bool {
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

func (m *MemoryCappedHandoverRequestStore) List() []*CappedHandoverRequest {
	out := []*CappedHandoverRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedHandoverRequestStore() CappedHandoverRequestStore {
	return &MemoryCappedHandoverRequestStore{Items: map[string]*CappedHandoverRequest{}, Order: []string{}}
}

// CachedCappedHandoverRequestStore serves reads from a short-lived cache in front of another store.
type CachedCappedHandoverRequestStore struct {
	Inner  CappedHandoverRequestStore
	Cache  *cache.TTLCache[*CappedHandoverRequest]
	Hits   int
	Misses int
}

var _ CappedHandoverRequestStore = (*CachedCappedHandoverRequestStore)(nil)

func (c *CachedCappedHandoverRequestStore) Find(code string) (*CappedHandoverRequest, bool) {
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

func (c *CachedCappedHandoverRequestStore) Save(item *CappedHandoverRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedHandoverRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedHandoverRequestStore) List() []*CappedHandoverRequest {
	return c.Inner.List()
}

func NewCachedCappedHandoverRequestStore(inner CappedHandoverRequestStore, ttl int, clockValue clock.Clock) CappedHandoverRequestStore {
	return &CachedCappedHandoverRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedHandoverRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedHandoverRequestQuery selects capped handover requests. Empty fields match all.
type CappedHandoverRequestQuery struct {
	Country   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (c *CappedHandoverRequestQuery) Matches(item *CappedHandoverRequest) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Weight < c.MinWeight {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedHandoverRequestQuery) Apply(items []*CappedHandoverRequest) []*CappedHandoverRequest {
	matched := collections.Filter(items, func(candidate *CappedHandoverRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedHandoverRequests(store CappedHandoverRequestStore, query *CappedHandoverRequestQuery) []*CappedHandoverRequest {
	return query.Apply(store.List())
}

// CappedHandoverRequestModifier is one step of the capped handover request calculation.
type CappedHandoverRequestModifier interface {
	Describe() string
	Adjust(item *CappedHandoverRequest, value float64) float64
}

type FlaggedCappedHandoverRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedHandoverRequestModifier = (*FlaggedCappedHandoverRequestAdjuster)(nil)

func (f *FlaggedCappedHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedHandoverRequestAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedHandoverRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedHandoverRequestModifier = (*TieredCappedHandoverRequestAdjuster)(nil)

func (tchra *TieredCappedHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tchra.Bounds))
}

func (tchra *TieredCappedHandoverRequestAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	for index := range len(tchra.Bounds) {
		if value <= tchra.Bounds[index] && index < len(tchra.Rates) {
			return value * tchra.Rates[index]
		}
	}
	return value
}

type RoundingCappedHandoverRequestAdjuster struct {
	Step float64
}

var _ CappedHandoverRequestModifier = (*RoundingCappedHandoverRequestAdjuster)(nil)

func (r *RoundingCappedHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedHandoverRequestAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryCappedHandoverRequestAdjuster struct {
	Factors map[string]float64
}

var _ CappedHandoverRequestModifier = (*CountryCappedHandoverRequestAdjuster)(nil)

func (c *CountryCappedHandoverRequestAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCappedHandoverRequestAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCappedHandoverRequestAdjuster struct {
	Minimum float64
}

var _ CappedHandoverRequestModifier = (*MinimumCappedHandoverRequestAdjuster)(nil)

func (m *MinimumCappedHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedHandoverRequestAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CappedHandoverRequestEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ CappedHandoverRequestModifier = (*CappedHandoverRequestEndsAtOffsetAdjuster)(nil)

func (c *CappedHandoverRequestEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", c.Weight)
}

func (c *CappedHandoverRequestEndsAtOffsetAdjuster) Adjust(item *CappedHandoverRequest, value float64) float64 {
	return value + float64(item.EndsAt)*c.Weight
}

// CappedHandoverRequestEngine runs the capped handover request steps in order and keeps a trace of each.
type CappedHandoverRequestEngine struct {
	Steps   []CappedHandoverRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedHandoverRequestEngine) Price(item *CappedHandoverRequest) float64 {
	current := item.WeightedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedHandoverRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedHandoverRequestEngine) EvaluateAll(items []*CappedHandoverRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedHandoverRequestEngine(flagsValue *flags.Registry) *CappedHandoverRequestEngine {
	return &CappedHandoverRequestEngine{
		Steps: []CappedHandoverRequestModifier{
			&FlaggedCappedHandoverRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-handover-request-weighted",
				Percent: -2.0,
			},
			&TieredCappedHandoverRequestAdjuster{
				Bounds: []float64{664.0, 3530.0, 4669.0, 9451.0},
				Rates:  []float64{1.07, 0.91, 0.82, 0.93},
			},
			&RoundingCappedHandoverRequestAdjuster{Step: 0.05},
			&CountryCappedHandoverRequestAdjuster{
				Factors: map[string]float64{"north": 1.13, "south": 1.14, "west": 1.32},
			},
			&MinimumCappedHandoverRequestAdjuster{Minimum: 18.9},
			&CappedHandoverRequestEndsAtOffsetAdjuster{Weight: 1.92},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 98252.2,
	}
}

// CappedHandoverRequestBudgetFit counts how many amounts fit in a budget of 86035.0, in order.
func CappedHandoverRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86035.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCappedHandoverRequest names the band a capped handover request score falls in.
func ClassifyCappedHandoverRequest(score float64) string {
	if score < 8.5 {
		return "ok"
	}
	if score < 41.4 {
		return "low"
	}
	if score < 68.7 {
		return "elevated"
	}
	if score < 82.3 {
		return "critical"
	}
	return "minimal"
}
