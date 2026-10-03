// Package request holds the commission request records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package request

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

// CommissionRequestStatus where a commission request is in its life cycle.
type CommissionRequestStatus string

const (
	CommissionRequestStatusRequested CommissionRequestStatus = "requested"
	CommissionRequestStatusGranted   CommissionRequestStatus = "granted"
	CommissionRequestStatusRevoked   CommissionRequestStatus = "revoked"
	CommissionRequestStatusExpired   CommissionRequestStatus = "expired"
)

// CommissionRequest is a commission request as the commission team keeps it.
type CommissionRequest struct {
	Code       string
	Name       string
	WindowDays int
	Minimum    float64
	TaxCode    string
	Margin     float64
	Aisle      string
	Quantity   int
	Threshold  float64
	OwnerID    string
	Status     CommissionRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionRequest) IsTerminal() bool {
	switch c.Status {
	case CommissionRequestStatusExpired:
		return true
	}
	return false
}

func (c *CommissionRequest) CanMoveTo(next CommissionRequestStatus) bool {
	switch c.Status {
	case CommissionRequestStatusRequested:
		switch next {
		case CommissionRequestStatusRevoked:
			return true
		}
		return false
	case CommissionRequestStatusGranted:
		return next == CommissionRequestStatusRevoked || next == CommissionRequestStatusExpired
	case CommissionRequestStatusRevoked:
		switch next {
		case CommissionRequestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionRequest) MoveTo(next CommissionRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionRequest) Label() string {
	return fmt.Sprintf("%v %v", "commission request", c.Code)
}

func (c *CommissionRequest) ProjectedVolume() float64 {
	return math.Round((float64(c.WindowDays)+c.Margin)*100) / 100
}

func (c *CommissionRequest) Copy() *CommissionRequest {
	return &CommissionRequest{
		Code:       c.Code,
		Name:       c.Name,
		WindowDays: c.WindowDays,
		Minimum:    c.Minimum,
		TaxCode:    c.TaxCode,
		Margin:     c.Margin,
		Aisle:      c.Aisle,
		Quantity:   c.Quantity,
		Threshold:  c.Threshold,
		OwnerID:    c.OwnerID,
		Status:     c.Status,
	}
}

func (c *CommissionRequest) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionRequest starts a commission request in status requested.
func NewCommissionRequest(code string, name string) *CommissionRequest {
	return &CommissionRequest{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Minimum:    0.0,
		TaxCode:    "",
		Margin:     0.0,
		Aisle:      "",
		Quantity:   0,
		Threshold:  0.0,
		OwnerID:    "",
		Status:     CommissionRequestStatusRequested,
	}
}

// CommissionRequestRule is a rule a commission request must pass. Check returns its problems, or none.
type CommissionRequestRule interface {
	Check(item *CommissionRequest) []string
}

type CommissionRequestCodePrefixRule struct {
	Prefix string
}

var _ CommissionRequestRule = (*CommissionRequestCodePrefixRule)(nil)

func (c *CommissionRequestCodePrefixRule) Check(item *CommissionRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionRequestQuantityRangeRule struct {
	Min int
	Max int
}

var _ CommissionRequestRule = (*CommissionRequestQuantityRangeRule)(nil)

func (c *CommissionRequestQuantityRangeRule) Check(item *CommissionRequest) []string {
	value := item.Quantity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionRequestRequiredNameRule struct {
	Message string
}

var _ CommissionRequestRule = (*CommissionRequestRequiredNameRule)(nil)

func (c *CommissionRequestRequiredNameRule) Check(item *CommissionRequest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionRequestRequiredAisleRule struct {
	Message string
}

var _ CommissionRequestRule = (*CommissionRequestRequiredAisleRule)(nil)

func (c *CommissionRequestRequiredAisleRule) Check(item *CommissionRequest) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionRequestValidator runs every rule of a commission request.
type CommissionRequestValidator struct {
	Rules []CommissionRequestRule
}

func (c *CommissionRequestValidator) Validate(item *CommissionRequest) []string {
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

func (c *CommissionRequestValidator) RequireValid(item *CommissionRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionRequestValidator) ValidateAll(items []*CommissionRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionRequestValidator() *CommissionRequestValidator {
	return &CommissionRequestValidator{
		Rules: []CommissionRequestRule{
			&CommissionRequestCodePrefixRule{Prefix: "Q"},
			&CommissionRequestQuantityRangeRule{Min: 32, Max: 32},
			&CommissionRequestRequiredNameRule{Message: "commission request needs this field"},
			&CommissionRequestRequiredAisleRule{Message: "commission request needs an entry"},
		},
	}
}

// CommissionRequestStore keeps commission requests by code.
type CommissionRequestStore interface {
	Find(code string) (*CommissionRequest, bool)
	Save(item *CommissionRequest)
	Remove(code string) bool
	List() []*CommissionRequest
}

// MemoryCommissionRequestStore keeps records in memory, in the order they were first saved.
type MemoryCommissionRequestStore struct {
	Items map[string]*CommissionRequest
	Order []string
}

var _ CommissionRequestStore = (*MemoryCommissionRequestStore)(nil)

func (m *MemoryCommissionRequestStore) Find(code string) (*CommissionRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionRequestStore) Save(item *CommissionRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionRequestStore) Remove(code string) bool {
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

func (m *MemoryCommissionRequestStore) List() []*CommissionRequest {
	out := []*CommissionRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionRequestStore() CommissionRequestStore {
	return &MemoryCommissionRequestStore{Items: map[string]*CommissionRequest{}, Order: []string{}}
}

// CachedCommissionRequestStore serves reads from a short-lived cache in front of another store.
type CachedCommissionRequestStore struct {
	Inner  CommissionRequestStore
	Cache  *cache.TTLCache[*CommissionRequest]
	Hits   int
	Misses int
}

var _ CommissionRequestStore = (*CachedCommissionRequestStore)(nil)

func (c *CachedCommissionRequestStore) Find(code string) (*CommissionRequest, bool) {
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

func (c *CachedCommissionRequestStore) Save(item *CommissionRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionRequestStore) List() []*CommissionRequest {
	return c.Inner.List()
}

func NewCachedCommissionRequestStore(inner CommissionRequestStore, ttl int, clockValue clock.Clock) CommissionRequestStore {
	return &CachedCommissionRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionRequestQuery selects commission requests. Empty fields match all.
type CommissionRequestQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CommissionRequestQuery) Matches(item *CommissionRequest) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionRequestQuery) Apply(items []*CommissionRequest) []*CommissionRequest {
	matched := collections.Filter(items, func(candidate *CommissionRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionRequests(store CommissionRequestStore, query *CommissionRequestQuery) []*CommissionRequest {
	return query.Apply(store.List())
}

// CommissionRequestStep is one step of the commission request calculation.
type CommissionRequestStep interface {
	Describe() string
	Adjust(item *CommissionRequest, value float64) float64
}

type TieredCommissionRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionRequestStep = (*TieredCommissionRequestAdjuster)(nil)

func (tcra *TieredCommissionRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredCommissionRequestAdjuster) Adjust(item *CommissionRequest, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type CommissionRequestWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ CommissionRequestStep = (*CommissionRequestWindowDaysOffsetAdjuster)(nil)

func (c *CommissionRequestWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", c.Weight)
}

func (c *CommissionRequestWindowDaysOffsetAdjuster) Adjust(item *CommissionRequest, value float64) float64 {
	return value + float64(item.WindowDays)*c.Weight
}

type PercentCommissionRequestAdjuster struct {
	Percent float64
}

var _ CommissionRequestStep = (*PercentCommissionRequestAdjuster)(nil)

func (p *PercentCommissionRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionRequestAdjuster) Adjust(item *CommissionRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCommissionRequestAdjuster struct {
	Minimum float64
}

var _ CommissionRequestStep = (*MinimumCommissionRequestAdjuster)(nil)

func (m *MinimumCommissionRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionRequestAdjuster) Adjust(item *CommissionRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCommissionRequestAdjuster struct {
	Cap float64
}

var _ CommissionRequestStep = (*CapCommissionRequestAdjuster)(nil)

func (c *CapCommissionRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionRequestAdjuster) Adjust(item *CommissionRequest, value float64) float64 {
	return min(value, c.Cap)
}

// CommissionRequestEngine runs the commission request steps in order and keeps a trace of each.
type CommissionRequestEngine struct {
	Steps   []CommissionRequestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionRequestEngine) Run(item *CommissionRequest) float64 {
	current := item.ProjectedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionRequestEngine) EvaluateAll(items []*CommissionRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCommissionRequestEngine() *CommissionRequestEngine {
	return &CommissionRequestEngine{
		Steps: []CommissionRequestStep{
			&TieredCommissionRequestAdjuster{Bounds: []float64{322.0, 9442.0}, Rates: []float64{1.19, 1.04}},
			&CommissionRequestWindowDaysOffsetAdjuster{Weight: 0.59},
			&PercentCommissionRequestAdjuster{Percent: 17.4},
			&MinimumCommissionRequestAdjuster{Minimum: 5.1},
			&CapCommissionRequestAdjuster{Cap: 32574.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 36957.1,
	}
}

func CommissionRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeCommissionRequestCode puts a commission request code in its canonical CR- form.
func NormalizeCommissionRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeCommissionRequest runs the default retry policy against a probe that succeeds late.
func ProbeCommissionRequest() int {
	policy := retry.DefaultPolicy("commission-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CommissionRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
