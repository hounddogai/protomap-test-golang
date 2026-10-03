package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateRequestStatus where a rebate request is in its life cycle.
type RebateRequestStatus string

const (
	RebateRequestStatusNew     RebateRequestStatus = "new"
	RebateRequestStatusQueued  RebateRequestStatus = "queued"
	RebateRequestStatusRunning RebateRequestStatus = "running"
	RebateRequestStatusDone    RebateRequestStatus = "done"
	RebateRequestStatusFailed  RebateRequestStatus = "failed"
)

// RebateRequest is the record of a rebate request and its current status.
type RebateRequest struct {
	Code      string
	Name      string
	PromoCode string
	PackSize  int
	Approved  bool
	Reviewer  string
	Category  string
	GraceDays int
	Active    bool
	Cost      float64
	Country   string
	Status    RebateRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateRequest) IsTerminal() bool {
	switch r.Status {
	case RebateRequestStatusFailed:
		return true
	}
	return false
}

func (r *RebateRequest) CanMoveTo(next RebateRequestStatus) bool {
	switch r.Status {
	case RebateRequestStatusNew:
		switch next {
		case RebateRequestStatusDone:
			return true
		}
		return false
	case RebateRequestStatusQueued:
		return next == RebateRequestStatusRunning || next == RebateRequestStatusDone
	case RebateRequestStatusRunning:
		switch next {
		case RebateRequestStatusFailed:
			return true
		}
		return false
	case RebateRequestStatusDone:
		switch next {
		case RebateRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RebateRequest) MoveTo(next RebateRequestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate request %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateRequest) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RebateRequest) NetExposure() float64 {
	return math.Round(float64(r.GraceDays)*r.Cost*100) / 100
}

func (r *RebateRequest) Copy() *RebateRequest {
	return &RebateRequest{
		Code:      r.Code,
		Name:      r.Name,
		PromoCode: r.PromoCode,
		PackSize:  r.PackSize,
		Approved:  r.Approved,
		Reviewer:  r.Reviewer,
		Category:  r.Category,
		GraceDays: r.GraceDays,
		Active:    r.Active,
		Cost:      r.Cost,
		Country:   r.Country,
		Status:    r.Status,
	}
}

func (r *RebateRequest) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRebateRequest starts a rebate request in status new.
func NewRebateRequest(code string, name string) *RebateRequest {
	return &RebateRequest{
		Code:      code,
		Name:      name,
		PromoCode: "",
		PackSize:  0,
		Approved:  false,
		Reviewer:  "",
		Category:  "",
		GraceDays: 0,
		Active:    false,
		Cost:      0.0,
		Country:   "",
		Status:    RebateRequestStatusNew,
	}
}

// RebateRequestRule is a rule a rebate request must pass. Check returns its problems, or none.
type RebateRequestRule interface {
	Check(item *RebateRequest) []string
}

type RebateRequestCodeLengthRule struct {
	MaxLength int
}

var _ RebateRequestRule = (*RebateRequestCodeLengthRule)(nil)

func (r *RebateRequestCodeLengthRule) Check(item *RebateRequest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateRequestPromoCodeLengthRule struct {
	MaxLength int
}

var _ RebateRequestRule = (*RebateRequestPromoCodeLengthRule)(nil)

func (r *RebateRequestPromoCodeLengthRule) Check(item *RebateRequest) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateRequestCodePrefixRule struct {
	Prefix string
}

var _ RebateRequestRule = (*RebateRequestCodePrefixRule)(nil)

func (r *RebateRequestCodePrefixRule) Check(item *RebateRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateRequestRequiredReviewerRule struct {
	Message string
}

var _ RebateRequestRule = (*RebateRequestRequiredReviewerRule)(nil)

func (r *RebateRequestRequiredReviewerRule) Check(item *RebateRequest) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebateRequestValidator runs every rule of a rebate request.
type RebateRequestValidator struct {
	Rules []RebateRequestRule
}

func (r *RebateRequestValidator) Validate(item *RebateRequest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateRequestValidator) RequireValid(item *RebateRequest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateRequestValidator) ValidateAll(items []*RebateRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateRequestValidator() *RebateRequestValidator {
	return &RebateRequestValidator{
		Rules: []RebateRequestRule{
			&RebateRequestCodeLengthRule{MaxLength: 255},
			&RebateRequestPromoCodeLengthRule{MaxLength: 1000},
			&RebateRequestCodePrefixRule{Prefix: "X"},
			&RebateRequestRequiredReviewerRule{Message: "rebate request needs this field"},
		},
	}
}

// RebateRequestStore keeps rebate requests by code.
type RebateRequestStore interface {
	Find(code string) (*RebateRequest, bool)
	Save(item *RebateRequest)
	Remove(code string) bool
	List() []*RebateRequest
}

// MemoryRebateRequestStore keeps records in memory, in the order they were first saved.
type MemoryRebateRequestStore struct {
	Items map[string]*RebateRequest
	Order []string
}

var _ RebateRequestStore = (*MemoryRebateRequestStore)(nil)

func (m *MemoryRebateRequestStore) Find(code string) (*RebateRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateRequestStore) Save(item *RebateRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateRequestStore) Remove(code string) bool {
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

func (m *MemoryRebateRequestStore) List() []*RebateRequest {
	out := []*RebateRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateRequestStore() RebateRequestStore {
	return &MemoryRebateRequestStore{Items: map[string]*RebateRequest{}, Order: []string{}}
}

// CachedRebateRequestStore serves reads from a short-lived cache in front of another store.
type CachedRebateRequestStore struct {
	Inner  RebateRequestStore
	Cache  *cache.TTLCache[*RebateRequest]
	Hits   int
	Misses int
}

var _ RebateRequestStore = (*CachedRebateRequestStore)(nil)

func (c *CachedRebateRequestStore) Find(code string) (*RebateRequest, bool) {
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

func (c *CachedRebateRequestStore) Save(item *RebateRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateRequestStore) List() []*RebateRequest {
	return c.Inner.List()
}

func NewCachedRebateRequestStore(inner RebateRequestStore, ttl int, clockValue clock.Clock) RebateRequestStore {
	return &CachedRebateRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateRequestQuery selects rebate requests. Empty fields match all.
type RebateRequestQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RebateRequestQuery) Matches(item *RebateRequest) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateRequestQuery) Apply(items []*RebateRequest) []*RebateRequest {
	matched := collections.Filter(items, func(candidate *RebateRequest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateRequests(store RebateRequestStore, query *RebateRequestQuery) []*RebateRequest {
	return query.Apply(store.List())
}

// RebateRequestAdjuster is one step of the rebate request calculation.
type RebateRequestAdjuster interface {
	Describe() string
	Adjust(item *RebateRequest, value float64) float64
}

type RoundingRebateRequestAdjuster struct {
	Step float64
}

var _ RebateRequestAdjuster = (*RoundingRebateRequestAdjuster)(nil)

func (r *RoundingRebateRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateRequestAdjuster) Adjust(item *RebateRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RebateRequestCostOffsetAdjuster struct {
	Weight float64
}

var _ RebateRequestAdjuster = (*RebateRequestCostOffsetAdjuster)(nil)

func (r *RebateRequestCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RebateRequestCostOffsetAdjuster) Adjust(item *RebateRequest, value float64) float64 {
	return value + item.Cost*r.Weight
}

type PercentRebateRequestAdjuster struct {
	Percent float64
}

var _ RebateRequestAdjuster = (*PercentRebateRequestAdjuster)(nil)

func (p *PercentRebateRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateRequestAdjuster) Adjust(item *RebateRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RebateRequestEngine runs the rebate request steps in order and keeps a trace of each.
type RebateRequestEngine struct {
	Steps   []RebateRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateRequestEngine) Price(item *RebateRequest) float64 {
	current := item.NetExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateRequestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateRequestEngine) EvaluateAll(items []*RebateRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebateRequestEngine() *RebateRequestEngine {
	return &RebateRequestEngine{
		Steps: []RebateRequestAdjuster{
			&RoundingRebateRequestAdjuster{Step: 0.1},
			&RebateRequestCostOffsetAdjuster{Weight: 1.89},
			&PercentRebateRequestAdjuster{Percent: 24.6},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 83505.7,
	}
}

func RebateRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func RebateRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// RebateRequestBudgetFit counts how many amounts fit in a budget of 86772.0, in order.
func RebateRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86772.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
