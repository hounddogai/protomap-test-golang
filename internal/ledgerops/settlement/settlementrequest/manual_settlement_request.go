// Package settlementrequest holds the manual settlement request records of ledgerops's settlement work, and
// the rules, stores, and calculations around them.
package settlementrequest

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

// ManualSettlementRequestStatus where a manual settlement request is in its life cycle.
type ManualSettlementRequestStatus string

const (
	ManualSettlementRequestStatusCreated   ManualSettlementRequestStatus = "created"
	ManualSettlementRequestStatusValidated ManualSettlementRequestStatus = "validated"
	ManualSettlementRequestStatusPublished ManualSettlementRequestStatus = "published"
	ManualSettlementRequestStatusRetired   ManualSettlementRequestStatus = "retired"
)

// ManualSettlementRequest is a manual settlement request as the settlement team keeps it.
type ManualSettlementRequest struct {
	Code      string
	Name      string
	Segment   string
	Active    bool
	Reviewer  string
	Approved  bool
	UnitPrice float64
	Status    ManualSettlementRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualSettlementRequest) IsTerminal() bool {
	switch m.Status {
	case ManualSettlementRequestStatusRetired:
		return true
	}
	return false
}

func (m *ManualSettlementRequest) CanMoveTo(next ManualSettlementRequestStatus) bool {
	switch m.Status {
	case ManualSettlementRequestStatusCreated:
		return next == ManualSettlementRequestStatusValidated || next == ManualSettlementRequestStatusPublished
	case ManualSettlementRequestStatusValidated:
		switch next {
		case ManualSettlementRequestStatusPublished, ManualSettlementRequestStatusRetired:
			return true
		}
		return false
	case ManualSettlementRequestStatusPublished:
		return next == ManualSettlementRequestStatusRetired
	}
	return false
}

func (m *ManualSettlementRequest) MoveTo(next ManualSettlementRequestStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual settlement request %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualSettlementRequest) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *ManualSettlementRequest) MeasuredValue() float64 {
	return m.UnitPrice
}

func (m *ManualSettlementRequest) Copy() *ManualSettlementRequest {
	return &ManualSettlementRequest{
		Code:      m.Code,
		Name:      m.Name,
		Segment:   m.Segment,
		Active:    m.Active,
		Reviewer:  m.Reviewer,
		Approved:  m.Approved,
		UnitPrice: m.UnitPrice,
		Status:    m.Status,
	}
}

func (m *ManualSettlementRequest) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewManualSettlementRequest starts a manual settlement request in status created.
func NewManualSettlementRequest(code string, name string) *ManualSettlementRequest {
	return &ManualSettlementRequest{
		Code:      code,
		Name:      name,
		Segment:   "",
		Active:    false,
		Reviewer:  "",
		Approved:  false,
		UnitPrice: 0.0,
		Status:    ManualSettlementRequestStatusCreated,
	}
}

// ManualSettlementRequestRule is a rule a manual settlement request must pass. Check returns its problems, or
// none.
type ManualSettlementRequestRule interface {
	Check(item *ManualSettlementRequest) []string
}

type ManualSettlementRequestSegmentLengthRule struct {
	MaxLength int
}

var _ ManualSettlementRequestRule = (*ManualSettlementRequestSegmentLengthRule)(nil)

func (m *ManualSettlementRequestSegmentLengthRule) Check(item *ManualSettlementRequest) []string {
	size := len(item.Segment)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualSettlementRequestUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ManualSettlementRequestRule = (*ManualSettlementRequestUnitPriceRangeRule)(nil)

func (m *ManualSettlementRequestUnitPriceRangeRule) Check(item *ManualSettlementRequest) []string {
	value := item.UnitPrice
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualSettlementRequestActiveGuardRule struct {
	Limit float64
}

var _ ManualSettlementRequestRule = (*ManualSettlementRequestActiveGuardRule)(nil)

func (m *ManualSettlementRequestActiveGuardRule) Check(item *ManualSettlementRequest) []string {
	if item.Active && item.UnitPrice > m.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while active", item.UnitPrice, m.Limit)}
	}
	return []string{}
}

type ManualSettlementRequestCodePrefixRule struct {
	Prefix string
}

var _ ManualSettlementRequestRule = (*ManualSettlementRequestCodePrefixRule)(nil)

func (m *ManualSettlementRequestCodePrefixRule) Check(item *ManualSettlementRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualSettlementRequestReviewerLengthRule struct {
	MaxLength int
}

var _ ManualSettlementRequestRule = (*ManualSettlementRequestReviewerLengthRule)(nil)

func (m *ManualSettlementRequestReviewerLengthRule) Check(item *ManualSettlementRequest) []string {
	size := len(item.Reviewer)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualSettlementRequestValidator runs every rule of a manual settlement request.
type ManualSettlementRequestValidator struct {
	Rules []ManualSettlementRequestRule
}

func (m *ManualSettlementRequestValidator) Validate(item *ManualSettlementRequest) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualSettlementRequestValidator) RequireValid(item *ManualSettlementRequest) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualSettlementRequestValidator) ValidateAll(items []*ManualSettlementRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualSettlementRequestValidator() *ManualSettlementRequestValidator {
	return &ManualSettlementRequestValidator{
		Rules: []ManualSettlementRequestRule{
			&ManualSettlementRequestSegmentLengthRule{MaxLength: 80},
			&ManualSettlementRequestUnitPriceRangeRule{Min: 6.0, Max: 404.3},
			&ManualSettlementRequestActiveGuardRule{Limit: 7.5},
			&ManualSettlementRequestCodePrefixRule{Prefix: "X"},
			&ManualSettlementRequestReviewerLengthRule{MaxLength: 3600},
		},
	}
}

// ManualSettlementRequestStore keeps manual settlement requests by code.
type ManualSettlementRequestStore interface {
	Find(code string) (*ManualSettlementRequest, bool)
	Save(item *ManualSettlementRequest)
	Remove(code string) bool
	List() []*ManualSettlementRequest
}

// MemoryManualSettlementRequestStore keeps records in memory, in the order they were first saved.
type MemoryManualSettlementRequestStore struct {
	Items map[string]*ManualSettlementRequest
	Order []string
}

var _ ManualSettlementRequestStore = (*MemoryManualSettlementRequestStore)(nil)

func (m *MemoryManualSettlementRequestStore) Find(code string) (*ManualSettlementRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualSettlementRequestStore) Save(item *ManualSettlementRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualSettlementRequestStore) Remove(code string) bool {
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

func (m *MemoryManualSettlementRequestStore) List() []*ManualSettlementRequest {
	out := []*ManualSettlementRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualSettlementRequestStore() ManualSettlementRequestStore {
	return &MemoryManualSettlementRequestStore{Items: map[string]*ManualSettlementRequest{}, Order: []string{}}
}

// CachedManualSettlementRequestStore serves reads from a short-lived cache in front of another store.
type CachedManualSettlementRequestStore struct {
	Inner  ManualSettlementRequestStore
	Cache  *cache.TTLCache[*ManualSettlementRequest]
	Hits   int
	Misses int
}

var _ ManualSettlementRequestStore = (*CachedManualSettlementRequestStore)(nil)

func (c *CachedManualSettlementRequestStore) Find(code string) (*ManualSettlementRequest, bool) {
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

func (c *CachedManualSettlementRequestStore) Save(item *ManualSettlementRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualSettlementRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualSettlementRequestStore) List() []*ManualSettlementRequest {
	return c.Inner.List()
}

func NewCachedManualSettlementRequestStore(inner ManualSettlementRequestStore, ttl int, clockValue clock.Clock) ManualSettlementRequestStore {
	return &CachedManualSettlementRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualSettlementRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualSettlementRequestQuery selects manual settlement requests. Empty fields match all.
type ManualSettlementRequestQuery struct {
	Segment      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (m *ManualSettlementRequestQuery) Matches(item *ManualSettlementRequest) bool {
	if m.Segment != "" && text.Normalize(item.Segment) != text.Normalize(m.Segment) {
		return false
	}
	if item.UnitPrice < m.MinUnitPrice {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualSettlementRequestQuery) Apply(items []*ManualSettlementRequest) []*ManualSettlementRequest {
	matched := collections.Filter(items, func(candidate *ManualSettlementRequest) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualSettlementRequests(store ManualSettlementRequestStore, query *ManualSettlementRequestQuery) []*ManualSettlementRequest {
	return query.Apply(store.List())
}

// ManualSettlementRequestAdjuster is one step of the manual settlement request calculation.
type ManualSettlementRequestAdjuster interface {
	Describe() string
	Adjust(item *ManualSettlementRequest, value float64) float64
}

type CapManualSettlementRequestAdjuster struct {
	Cap float64
}

var _ ManualSettlementRequestAdjuster = (*CapManualSettlementRequestAdjuster)(nil)

func (c *CapManualSettlementRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualSettlementRequestAdjuster) Adjust(item *ManualSettlementRequest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredManualSettlementRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualSettlementRequestAdjuster = (*TieredManualSettlementRequestAdjuster)(nil)

func (tmsra *TieredManualSettlementRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmsra.Bounds))
}

func (tmsra *TieredManualSettlementRequestAdjuster) Adjust(item *ManualSettlementRequest, value float64) float64 {
	for index := range len(tmsra.Bounds) {
		if value <= tmsra.Bounds[index] && index < len(tmsra.Rates) {
			return value * tmsra.Rates[index]
		}
	}
	return value
}

type PercentManualSettlementRequestAdjuster struct {
	Percent float64
}

var _ ManualSettlementRequestAdjuster = (*PercentManualSettlementRequestAdjuster)(nil)

func (p *PercentManualSettlementRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualSettlementRequestAdjuster) Adjust(item *ManualSettlementRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualSettlementRequestEngine runs the manual settlement request steps in order and keeps a trace of each.
type ManualSettlementRequestEngine struct {
	Steps   []ManualSettlementRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualSettlementRequestEngine) Evaluate(item *ManualSettlementRequest) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualSettlementRequestEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualSettlementRequestEngine) EvaluateAll(items []*ManualSettlementRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualSettlementRequestEngine() *ManualSettlementRequestEngine {
	return &ManualSettlementRequestEngine{
		Steps: []ManualSettlementRequestAdjuster{
			&CapManualSettlementRequestAdjuster{Cap: 22780.0},
			&TieredManualSettlementRequestAdjuster{
				Bounds: []float64{2754.0, 6518.0},
				Rates:  []float64{1.14, 1.14},
			},
			&PercentManualSettlementRequestAdjuster{Percent: -19.6},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 88248.5,
	}
}

// ManualSettlementRequestView how screens and exports show a manual settlement request.
type ManualSettlementRequestView struct {
	Code        string
	NameText    string
	SegmentText string
	ActiveText  string
	Reviewer    string
	Approved    string
	UnitPrice   string
	StatusLabel string
}

func ToManualSettlementRequestView(item *ManualSettlementRequest) *ManualSettlementRequestView {
	return &ManualSettlementRequestView{
		Code:        item.Code,
		NameText:    item.Name,
		SegmentText: item.Segment,
		ActiveText:  fmt.Sprintf("%v", item.Active),
		Reviewer:    item.Reviewer,
		Approved:    fmt.Sprintf("%v", item.Approved),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualSettlementRequestViews(items []*ManualSettlementRequest) []*ManualSettlementRequestView {
	views := []*ManualSettlementRequestView{}
	for _, item := range items {
		views = append(views, ToManualSettlementRequestView(item))
	}
	return views
}

func SumManualSettlementRequestView(view *ManualSettlementRequestView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// ManualSettlementRequestWorkflow moves manual settlement requests through their life cycle and keeps a
// journal of what it did.
type ManualSettlementRequestWorkflow struct {
	Store     ManualSettlementRequestStore
	Validator *ManualSettlementRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualSettlementRequestEngine
}

func (m *ManualSettlementRequestWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualSettlementRequestWorkflow) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual settlement request %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualSettlementRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *ManualSettlementRequestWorkflow) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual settlement request %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualSettlementRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *ManualSettlementRequestWorkflow) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual settlement request %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualSettlementRequestWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualSettlementRequestWorkflow(store ManualSettlementRequestStore, clockValue clock.Clock) *ManualSettlementRequestWorkflow {
	return &ManualSettlementRequestWorkflow{
		Store:     store,
		Validator: DefaultManualSettlementRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualSettlementRequestEngine(),
	}
}

func MergeManualSettlementRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ManualSettlementRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
