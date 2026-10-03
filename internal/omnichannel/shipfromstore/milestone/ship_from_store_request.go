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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreRequestStatus where a ship from store request is in its life cycle.
type ShipFromStoreRequestStatus string

const (
	ShipFromStoreRequestStatusDraft     ShipFromStoreRequestStatus = "draft"
	ShipFromStoreRequestStatusPending   ShipFromStoreRequestStatus = "pending"
	ShipFromStoreRequestStatusActive    ShipFromStoreRequestStatus = "active"
	ShipFromStoreRequestStatusSuspended ShipFromStoreRequestStatus = "suspended"
	ShipFromStoreRequestStatusClosed    ShipFromStoreRequestStatus = "closed"
)

// ShipFromStoreRequest is one ship from store request, with what the planners need to act on it.
type ShipFromStoreRequest struct {
	Code        string
	Title       string
	Currency    string
	Score       float64
	Discount    float64
	Checksum    string
	ExpiresAt   int
	Segment     string
	ExternalRef string
	Minimum     float64
	Limit       int
	Status      ShipFromStoreRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreRequest) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreRequestStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreRequest) CanMoveTo(next ShipFromStoreRequestStatus) bool {
	switch s.Status {
	case ShipFromStoreRequestStatusDraft:
		switch next {
		case ShipFromStoreRequestStatusSuspended:
			return true
		}
		return false
	case ShipFromStoreRequestStatusPending:
		return next == ShipFromStoreRequestStatusActive || next == ShipFromStoreRequestStatusSuspended
	case ShipFromStoreRequestStatusActive:
		switch next {
		case ShipFromStoreRequestStatusSuspended:
			return true
		}
		return false
	case ShipFromStoreRequestStatusSuspended:
		switch next {
		case ShipFromStoreRequestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreRequest) MoveTo(next ShipFromStoreRequestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store request %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ShipFromStoreRequest) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShipFromStoreRequest) AdjustedTotal() float64 {
	return math.Round(float64(s.ExpiresAt)*s.Discount*100) / 100
}

func (s *ShipFromStoreRequest) Copy() *ShipFromStoreRequest {
	return &ShipFromStoreRequest{
		Code:        s.Code,
		Title:       s.Title,
		Currency:    s.Currency,
		Score:       s.Score,
		Discount:    s.Discount,
		Checksum:    s.Checksum,
		ExpiresAt:   s.ExpiresAt,
		Segment:     s.Segment,
		ExternalRef: s.ExternalRef,
		Minimum:     s.Minimum,
		Limit:       s.Limit,
		Status:      s.Status,
	}
}

func (s *ShipFromStoreRequest) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewShipFromStoreRequest starts a ship from store request in status draft.
func NewShipFromStoreRequest(code string, title string) *ShipFromStoreRequest {
	return &ShipFromStoreRequest{
		Code:        code,
		Title:       title,
		Currency:    "",
		Score:       0.0,
		Discount:    0.0,
		Checksum:    "",
		ExpiresAt:   0,
		Segment:     "",
		ExternalRef: "",
		Minimum:     0.0,
		Limit:       0,
		Status:      ShipFromStoreRequestStatusDraft,
	}
}

// ShipFromStoreRequestRule is a rule a ship from store request must pass. Check returns its problems, or
// none.
type ShipFromStoreRequestRule interface {
	Check(item *ShipFromStoreRequest) []string
}

type ShipFromStoreRequestRequiredTitleRule struct {
	Message string
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestRequiredTitleRule)(nil)

func (s *ShipFromStoreRequestRequiredTitleRule) Check(item *ShipFromStoreRequest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreRequestScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestScoreRangeRule)(nil)

func (s *ShipFromStoreRequestScoreRangeRule) Check(item *ShipFromStoreRequest) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStoreRequestCurrencyLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestCurrencyLengthRule)(nil)

func (s *ShipFromStoreRequestCurrencyLengthRule) Check(item *ShipFromStoreRequest) []string {
	size := len(item.Currency)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreRequestDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestDiscountRangeRule)(nil)

func (s *ShipFromStoreRequestDiscountRangeRule) Check(item *ShipFromStoreRequest) []string {
	value := item.Discount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreRequestRequiredChecksumRule struct {
	Message string
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestRequiredChecksumRule)(nil)

func (s *ShipFromStoreRequestRequiredChecksumRule) Check(item *ShipFromStoreRequest) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreRequestCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreRequestRule = (*ShipFromStoreRequestCodePrefixRule)(nil)

func (s *ShipFromStoreRequestCodePrefixRule) Check(item *ShipFromStoreRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ShipFromStoreRequestValidator runs every rule of a ship from store request.
type ShipFromStoreRequestValidator struct {
	Rules []ShipFromStoreRequestRule
}

func (s *ShipFromStoreRequestValidator) Validate(item *ShipFromStoreRequest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShipFromStoreRequestValidator) RequireValid(item *ShipFromStoreRequest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreRequestValidator) ValidateAll(items []*ShipFromStoreRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreRequestValidator() *ShipFromStoreRequestValidator {
	return &ShipFromStoreRequestValidator{
		Rules: []ShipFromStoreRequestRule{
			&ShipFromStoreRequestRequiredTitleRule{Message: "ship from store request needs this field"},
			&ShipFromStoreRequestScoreRangeRule{Min: 3.2, Max: 3728.8},
			&ShipFromStoreRequestCurrencyLengthRule{MaxLength: 120},
			&ShipFromStoreRequestDiscountRangeRule{Min: 6.6, Max: 2947.4},
			&ShipFromStoreRequestRequiredChecksumRule{Message: "ship from store request needs a value"},
			&ShipFromStoreRequestCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ShipFromStoreRequestStore keeps ship from store requests by code.
type ShipFromStoreRequestStore interface {
	Find(code string) (*ShipFromStoreRequest, bool)
	Save(item *ShipFromStoreRequest)
	Remove(code string) bool
	List() []*ShipFromStoreRequest
}

// MemoryShipFromStoreRequestStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreRequestStore struct {
	Items map[string]*ShipFromStoreRequest
	Order []string
}

var _ ShipFromStoreRequestStore = (*MemoryShipFromStoreRequestStore)(nil)

func (m *MemoryShipFromStoreRequestStore) Find(code string) (*ShipFromStoreRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreRequestStore) Save(item *ShipFromStoreRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreRequestStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreRequestStore) List() []*ShipFromStoreRequest {
	out := []*ShipFromStoreRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreRequestStore() ShipFromStoreRequestStore {
	return &MemoryShipFromStoreRequestStore{Items: map[string]*ShipFromStoreRequest{}, Order: []string{}}
}

// CachedShipFromStoreRequestStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreRequestStore struct {
	Inner  ShipFromStoreRequestStore
	Cache  *cache.TTLCache[*ShipFromStoreRequest]
	Hits   int
	Misses int
}

var _ ShipFromStoreRequestStore = (*CachedShipFromStoreRequestStore)(nil)

func (c *CachedShipFromStoreRequestStore) Find(code string) (*ShipFromStoreRequest, bool) {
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

func (c *CachedShipFromStoreRequestStore) Save(item *ShipFromStoreRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreRequestStore) List() []*ShipFromStoreRequest {
	return c.Inner.List()
}

func NewCachedShipFromStoreRequestStore(inner ShipFromStoreRequestStore, ttl int, clockValue clock.Clock) ShipFromStoreRequestStore {
	return &CachedShipFromStoreRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreRequestQuery selects ship from store requests. Empty fields match all.
type ShipFromStoreRequestQuery struct {
	Segment    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *ShipFromStoreRequestQuery) Matches(item *ShipFromStoreRequest) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreRequestQuery) Apply(items []*ShipFromStoreRequest) []*ShipFromStoreRequest {
	matched := collections.Filter(items, func(candidate *ShipFromStoreRequest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreRequests(store ShipFromStoreRequestStore, query *ShipFromStoreRequestQuery) []*ShipFromStoreRequest {
	return query.Apply(store.List())
}

// ShipFromStoreRequestStep is one step of the ship from store request calculation.
type ShipFromStoreRequestStep interface {
	Describe() string
	Adjust(item *ShipFromStoreRequest, value float64) float64
}

type RoundingShipFromStoreRequestAdjuster struct {
	Step float64
}

var _ ShipFromStoreRequestStep = (*RoundingShipFromStoreRequestAdjuster)(nil)

func (r *RoundingShipFromStoreRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreRequestAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShipFromStoreRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreRequestStep = (*TieredShipFromStoreRequestAdjuster)(nil)

func (tsfsra *TieredShipFromStoreRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsra.Bounds))
}

func (tsfsra *TieredShipFromStoreRequestAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	for index := range len(tsfsra.Bounds) {
		if value <= tsfsra.Bounds[index] && index < len(tsfsra.Rates) {
			return value * tsfsra.Rates[index]
		}
	}
	return value
}

type CapShipFromStoreRequestAdjuster struct {
	Cap float64
}

var _ ShipFromStoreRequestStep = (*CapShipFromStoreRequestAdjuster)(nil)

func (c *CapShipFromStoreRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreRequestAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	return min(value, c.Cap)
}

type SegmentShipFromStoreRequestAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreRequestStep = (*SegmentShipFromStoreRequestAdjuster)(nil)

func (s *SegmentShipFromStoreRequestAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentShipFromStoreRequestAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ShipFromStoreRequestMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreRequestStep = (*ShipFromStoreRequestMinimumOffsetAdjuster)(nil)

func (s *ShipFromStoreRequestMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", s.Weight)
}

func (s *ShipFromStoreRequestMinimumOffsetAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	return value + item.Minimum*s.Weight
}

type MinimumShipFromStoreRequestAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreRequestStep = (*MinimumShipFromStoreRequestAdjuster)(nil)

func (m *MinimumShipFromStoreRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreRequestAdjuster) Adjust(item *ShipFromStoreRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShipFromStoreRequestEngine runs the ship from store request steps in order and keeps a trace of each.
type ShipFromStoreRequestEngine struct {
	Steps   []ShipFromStoreRequestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreRequestEngine) Compute(item *ShipFromStoreRequest) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShipFromStoreRequestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreRequestEngine) EvaluateAll(items []*ShipFromStoreRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShipFromStoreRequestEngine() *ShipFromStoreRequestEngine {
	return &ShipFromStoreRequestEngine{
		Steps: []ShipFromStoreRequestStep{
			&RoundingShipFromStoreRequestAdjuster{Step: 5.0},
			&TieredShipFromStoreRequestAdjuster{Bounds: []float64{5767.0, 6017.0}, Rates: []float64{1.05, 1.1}},
			&CapShipFromStoreRequestAdjuster{Cap: 29407.0},
			&SegmentShipFromStoreRequestAdjuster{
				Factors: map[string]float64{"east": 1.07, "south": 0.78, "retail": 1.33},
			},
			&ShipFromStoreRequestMinimumOffsetAdjuster{Weight: 1.37},
			&MinimumShipFromStoreRequestAdjuster{Minimum: 7.8},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 59901.2,
	}
}

// ShipFromStoreRequestView how screens and exports show a ship from store request.
type ShipFromStoreRequestView struct {
	Code          string
	Title         string
	Currency      string
	Score         string
	Discount      string
	Checksum      string
	ExpiresAtText string
	SegmentText   string
	ExternalRef   string
	Minimum       string
	LimitText     string
	StatusLabel   string
}

func ToShipFromStoreRequestView(item *ShipFromStoreRequest) *ShipFromStoreRequestView {
	return &ShipFromStoreRequestView{
		Code:          item.Code,
		Title:         item.Title,
		Currency:      text.Truncate(item.Currency, 64),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Checksum:      item.Checksum,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		SegmentText:   item.Segment,
		ExternalRef:   text.Truncate(item.ExternalRef, 120),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LimitText:     strconv.Itoa(item.Limit),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreRequestViews(items []*ShipFromStoreRequest) []*ShipFromStoreRequestView {
	views := []*ShipFromStoreRequestView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreRequestView(item))
	}
	return views
}

func SumShipFromStoreRequestView(view *ShipFromStoreRequestView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedScore + parsedDiscount + float64(parsedExpiresAt), nil
}

// ShipFromStoreRequestCoordinator moves ship from store requests through their life cycle and keeps a journal
// of what it did.
type ShipFromStoreRequestCoordinator struct {
	Store     ShipFromStoreRequestStore
	Validator *ShipFromStoreRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreRequestEngine
}

func (s *ShipFromStoreRequestCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreRequestCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store request %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreRequestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShipFromStoreRequestCoordinator) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store request %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreRequestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShipFromStoreRequestCoordinator) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store request %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreRequestCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShipFromStoreRequestCoordinator(store ShipFromStoreRequestStore, clockValue clock.Clock) *ShipFromStoreRequestCoordinator {
	return &ShipFromStoreRequestCoordinator{
		Store:     store,
		Validator: DefaultShipFromStoreRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreRequestEngine(),
	}
}

func ShipFromStoreRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeShipFromStoreRequest runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreRequest() int {
	policy := retry.DefaultPolicy("ship-from-store-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
