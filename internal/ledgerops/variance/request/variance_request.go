// Package request holds the variance request records of ledgerops's variance work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceRequestStatus where a variance request is in its life cycle.
type VarianceRequestStatus string

const (
	VarianceRequestStatusCreated   VarianceRequestStatus = "created"
	VarianceRequestStatusValidated VarianceRequestStatus = "validated"
	VarianceRequestStatusPublished VarianceRequestStatus = "published"
	VarianceRequestStatusRetired   VarianceRequestStatus = "retired"
)

// VarianceRequest is a variance request as the variance team keeps it.
type VarianceRequest struct {
	Code         string
	Name         string
	ReorderPoint int
	Region       string
	ExternalRef  string
	Status       VarianceRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceRequest) IsTerminal() bool {
	switch v.Status {
	case VarianceRequestStatusRetired:
		return true
	}
	return false
}

func (v *VarianceRequest) CanMoveTo(next VarianceRequestStatus) bool {
	switch v.Status {
	case VarianceRequestStatusCreated:
		switch next {
		case VarianceRequestStatusValidated, VarianceRequestStatusRetired:
			return true
		}
		return false
	case VarianceRequestStatusValidated:
		return next == VarianceRequestStatusPublished || next == VarianceRequestStatusRetired
	case VarianceRequestStatusPublished:
		return next == VarianceRequestStatusRetired
	}
	return false
}

func (v *VarianceRequest) MoveTo(next VarianceRequestStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance request %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceRequest) Label() string {
	return fmt.Sprintf("%v [%v]", v.Code, v.Name)
}

func (v *VarianceRequest) MeasuredValue() float64 {
	return float64(v.ReorderPoint)
}

func (v *VarianceRequest) Copy() *VarianceRequest {
	return &VarianceRequest{
		Code:         v.Code,
		Name:         v.Name,
		ReorderPoint: v.ReorderPoint,
		Region:       v.Region,
		ExternalRef:  v.ExternalRef,
		Status:       v.Status,
	}
}

func (v *VarianceRequest) GroupKey() string {
	return text.Normalize(v.Region)
}

// NewVarianceRequest starts a variance request in status created.
func NewVarianceRequest(code string, name string) *VarianceRequest {
	return &VarianceRequest{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Region:       "",
		ExternalRef:  "",
		Status:       VarianceRequestStatusCreated,
	}
}

// VarianceRequestRule is a rule a variance request must pass. Check returns its problems, or none.
type VarianceRequestRule interface {
	Check(item *VarianceRequest) []string
}

type VarianceRequestCodeLengthRule struct {
	MaxLength int
}

var _ VarianceRequestRule = (*VarianceRequestCodeLengthRule)(nil)

func (v *VarianceRequestCodeLengthRule) Check(item *VarianceRequest) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceRequestExternalRefLengthRule struct {
	MaxLength int
}

var _ VarianceRequestRule = (*VarianceRequestExternalRefLengthRule)(nil)

func (v *VarianceRequestExternalRefLengthRule) Check(item *VarianceRequest) []string {
	size := len(item.ExternalRef)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceRequestReorderPointRangeRule struct {
	Min int
	Max int
}

var _ VarianceRequestRule = (*VarianceRequestReorderPointRangeRule)(nil)

func (v *VarianceRequestReorderPointRangeRule) Check(item *VarianceRequest) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceRequestAllowedNameRule struct {
	Allowed []string
}

var _ VarianceRequestRule = (*VarianceRequestAllowedNameRule)(nil)

func (v *VarianceRequestAllowedNameRule) Check(item *VarianceRequest) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type VarianceRequestRequiredExternalRefRule struct {
	Message string
}

var _ VarianceRequestRule = (*VarianceRequestRequiredExternalRefRule)(nil)

func (v *VarianceRequestRequiredExternalRefRule) Check(item *VarianceRequest) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{v.Message}
	}
	return []string{}
}

// VarianceRequestValidator runs every rule of a variance request.
type VarianceRequestValidator struct {
	Rules []VarianceRequestRule
}

func (v *VarianceRequestValidator) Validate(item *VarianceRequest) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceRequestValidator) RequireValid(item *VarianceRequest) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceRequestValidator) ValidateAll(items []*VarianceRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceRequestValidator() *VarianceRequestValidator {
	return &VarianceRequestValidator{
		Rules: []VarianceRequestRule{
			&VarianceRequestCodeLengthRule{MaxLength: 32},
			&VarianceRequestExternalRefLengthRule{MaxLength: 64},
			&VarianceRequestReorderPointRangeRule{Min: 120, Max: 255},
			&VarianceRequestAllowedNameRule{Allowed: []string{}},
			&VarianceRequestRequiredExternalRefRule{Message: "variance request needs a value"},
		},
	}
}

// VarianceRequestStore keeps variance requests by code.
type VarianceRequestStore interface {
	Find(code string) (*VarianceRequest, bool)
	Save(item *VarianceRequest)
	Remove(code string) bool
	List() []*VarianceRequest
}

// MemoryVarianceRequestStore keeps records in memory, in the order they were first saved.
type MemoryVarianceRequestStore struct {
	Items map[string]*VarianceRequest
	Order []string
}

var _ VarianceRequestStore = (*MemoryVarianceRequestStore)(nil)

func (m *MemoryVarianceRequestStore) Find(code string) (*VarianceRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceRequestStore) Save(item *VarianceRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceRequestStore) Remove(code string) bool {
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

func (m *MemoryVarianceRequestStore) List() []*VarianceRequest {
	out := []*VarianceRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceRequestStore() VarianceRequestStore {
	return &MemoryVarianceRequestStore{Items: map[string]*VarianceRequest{}, Order: []string{}}
}

// CachedVarianceRequestStore serves reads from a short-lived cache in front of another store.
type CachedVarianceRequestStore struct {
	Inner  VarianceRequestStore
	Cache  *cache.TTLCache[*VarianceRequest]
	Hits   int
	Misses int
}

var _ VarianceRequestStore = (*CachedVarianceRequestStore)(nil)

func (c *CachedVarianceRequestStore) Find(code string) (*VarianceRequest, bool) {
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

func (c *CachedVarianceRequestStore) Save(item *VarianceRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceRequestStore) List() []*VarianceRequest {
	return c.Inner.List()
}

func NewCachedVarianceRequestStore(inner VarianceRequestStore, ttl int, clockValue clock.Clock) VarianceRequestStore {
	return &CachedVarianceRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceRequestQuery selects variance requests. Empty fields match all.
type VarianceRequestQuery struct {
	Region          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (v *VarianceRequestQuery) Matches(item *VarianceRequest) bool {
	if v.Region != "" && text.Normalize(item.Region) != text.Normalize(v.Region) {
		return false
	}
	if item.ReorderPoint < v.MinReorderPoint {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceRequestQuery) Apply(items []*VarianceRequest) []*VarianceRequest {
	matched := collections.Filter(items, func(candidate *VarianceRequest) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceRequests(store VarianceRequestStore, query *VarianceRequestQuery) []*VarianceRequest {
	return query.Apply(store.List())
}

// VarianceRequestModifier is one step of the variance request calculation.
type VarianceRequestModifier interface {
	Describe() string
	Adjust(item *VarianceRequest, value float64) float64
}

type VarianceRequestReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ VarianceRequestModifier = (*VarianceRequestReorderPointOffsetAdjuster)(nil)

func (v *VarianceRequestReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", v.Weight)
}

func (v *VarianceRequestReorderPointOffsetAdjuster) Adjust(item *VarianceRequest, value float64) float64 {
	return value + float64(item.ReorderPoint)*v.Weight
}

type MinimumVarianceRequestAdjuster struct {
	Minimum float64
}

var _ VarianceRequestModifier = (*MinimumVarianceRequestAdjuster)(nil)

func (m *MinimumVarianceRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceRequestAdjuster) Adjust(item *VarianceRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentVarianceRequestAdjuster struct {
	Percent float64
}

var _ VarianceRequestModifier = (*PercentVarianceRequestAdjuster)(nil)

func (p *PercentVarianceRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceRequestAdjuster) Adjust(item *VarianceRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapVarianceRequestAdjuster struct {
	Cap float64
}

var _ VarianceRequestModifier = (*CapVarianceRequestAdjuster)(nil)

func (c *CapVarianceRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceRequestAdjuster) Adjust(item *VarianceRequest, value float64) float64 {
	return min(value, c.Cap)
}

// VarianceRequestEngine runs the variance request steps in order and keeps a trace of each.
type VarianceRequestEngine struct {
	Steps   []VarianceRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceRequestEngine) Compute(item *VarianceRequest) float64 {
	current := item.MeasuredValue()
	v.Trace = []string{}
	for index := range len(v.Steps) {
		step := v.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			v.Trace = append(v.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < v.Floor {
		return v.Floor
	}
	if current > v.Ceiling {
		return v.Ceiling
	}
	return current
}

func (v *VarianceRequestEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceRequestEngine) EvaluateAll(items []*VarianceRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Compute(item)
	}
	return results
}

func DefaultVarianceRequestEngine() *VarianceRequestEngine {
	return &VarianceRequestEngine{
		Steps: []VarianceRequestModifier{
			&VarianceRequestReorderPointOffsetAdjuster{Weight: 0.02},
			&MinimumVarianceRequestAdjuster{Minimum: 11.7},
			&PercentVarianceRequestAdjuster{Percent: -24.1},
			&CapVarianceRequestAdjuster{Cap: 25568.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 55550.1,
	}
}

// VarianceRequestWorkflow moves variance requests through their life cycle and keeps a journal of what it
// did.
type VarianceRequestWorkflow struct {
	Store     VarianceRequestStore
	Validator *VarianceRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceRequestEngine
}

func (v *VarianceRequestWorkflow) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceRequestWorkflow) Submit(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance request %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (v *VarianceRequestWorkflow) Retire(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance request %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (v *VarianceRequestWorkflow) Estimate(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance request %v not found", code)
	}
	result := v.Engine.Compute(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceRequestWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceRequestWorkflow(store VarianceRequestStore, clockValue clock.Clock) *VarianceRequestWorkflow {
	return &VarianceRequestWorkflow{
		Store:     store,
		Validator: DefaultVarianceRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceRequestEngine(),
	}
}

// VarianceRequestBudgetFit counts how many amounts fit in a budget of 89354.0, in order.
func VarianceRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89354.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func VarianceRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeVarianceRequestCode puts a variance request code in its canonical VR- form.
func NormalizeVarianceRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VR-") {
		return clean
	}
	return fmt.Sprintf("VR-%v", strings.ReplaceAll(clean, " ", "-"))
}
