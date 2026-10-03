// Package request holds the forecast run request records of replenishment's forecast run work, and the rules,
// stores, and calculations around them.
package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunRequestStatus where a forecast run request is in its life cycle.
type ForecastRunRequestStatus string

const (
	ForecastRunRequestStatusDraft     ForecastRunRequestStatus = "draft"
	ForecastRunRequestStatusPending   ForecastRunRequestStatus = "pending"
	ForecastRunRequestStatusActive    ForecastRunRequestStatus = "active"
	ForecastRunRequestStatusSuspended ForecastRunRequestStatus = "suspended"
	ForecastRunRequestStatusClosed    ForecastRunRequestStatus = "closed"
)

// ForecastRunRequest is one forecast run request, with what the planners need to act on it.
type ForecastRunRequest struct {
	Code      string
	Name      string
	EndsAt    int
	StoreID   string
	BatchSize int
	Pinned    bool
	Budget    float64
	Segment   string
	Threshold float64
	Status    ForecastRunRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunRequest) IsTerminal() bool {
	switch f.Status {
	case ForecastRunRequestStatusClosed:
		return true
	}
	return false
}

func (f *ForecastRunRequest) CanMoveTo(next ForecastRunRequestStatus) bool {
	switch f.Status {
	case ForecastRunRequestStatusDraft:
		switch next {
		case ForecastRunRequestStatusActive, ForecastRunRequestStatusSuspended:
			return true
		}
		return false
	case ForecastRunRequestStatusPending:
		return next == ForecastRunRequestStatusClosed
	case ForecastRunRequestStatusActive:
		return next == ForecastRunRequestStatusSuspended
	case ForecastRunRequestStatusSuspended:
		return next == ForecastRunRequestStatusClosed
	}
	return false
}

func (f *ForecastRunRequest) MoveTo(next ForecastRunRequestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run request %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunRequest) Label() string {
	return fmt.Sprintf("%v %v", "forecast run request", f.Code)
}

func (f *ForecastRunRequest) EffectiveExposure() float64 {
	return math.Round(f.Threshold*float64(f.EndsAt)*100) / 100
}

func (f *ForecastRunRequest) Copy() *ForecastRunRequest {
	return &ForecastRunRequest{
		Code:      f.Code,
		Name:      f.Name,
		EndsAt:    f.EndsAt,
		StoreID:   f.StoreID,
		BatchSize: f.BatchSize,
		Pinned:    f.Pinned,
		Budget:    f.Budget,
		Segment:   f.Segment,
		Threshold: f.Threshold,
		Status:    f.Status,
	}
}

func (f *ForecastRunRequest) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewForecastRunRequest starts a forecast run request in status draft.
func NewForecastRunRequest(code string, name string) *ForecastRunRequest {
	return &ForecastRunRequest{
		Code:      code,
		Name:      name,
		EndsAt:    0,
		StoreID:   "",
		BatchSize: 0,
		Pinned:    false,
		Budget:    0.0,
		Segment:   "",
		Threshold: 0.0,
		Status:    ForecastRunRequestStatusDraft,
	}
}

// ForecastRunRequestRule is a rule a forecast run request must pass. Check returns its problems, or none.
type ForecastRunRequestRule interface {
	Check(item *ForecastRunRequest) []string
}

type ForecastRunRequestNameLengthRule struct {
	MaxLength int
}

var _ ForecastRunRequestRule = (*ForecastRunRequestNameLengthRule)(nil)

func (f *ForecastRunRequestNameLengthRule) Check(item *ForecastRunRequest) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunRequestRequiredNameRule struct {
	Message string
}

var _ ForecastRunRequestRule = (*ForecastRunRequestRequiredNameRule)(nil)

func (f *ForecastRunRequestRequiredNameRule) Check(item *ForecastRunRequest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunRequestEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ForecastRunRequestRule = (*ForecastRunRequestEndsAtRangeRule)(nil)

func (f *ForecastRunRequestEndsAtRangeRule) Check(item *ForecastRunRequest) []string {
	value := item.EndsAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, f.Max))
	}
	return problems
}

// ForecastRunRequestValidator runs every rule of a forecast run request.
type ForecastRunRequestValidator struct {
	Rules []ForecastRunRequestRule
}

func (f *ForecastRunRequestValidator) Validate(item *ForecastRunRequest) []string {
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

func (f *ForecastRunRequestValidator) RequireValid(item *ForecastRunRequest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunRequestValidator) ValidateAll(items []*ForecastRunRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunRequestValidator() *ForecastRunRequestValidator {
	return &ForecastRunRequestValidator{
		Rules: []ForecastRunRequestRule{
			&ForecastRunRequestNameLengthRule{MaxLength: 16},
			&ForecastRunRequestRequiredNameRule{Message: "forecast run request needs a value"},
			&ForecastRunRequestEndsAtRangeRule{Min: 120, Max: 86400},
		},
	}
}

// ForecastRunRequestStore keeps forecast run requests by code.
type ForecastRunRequestStore interface {
	Find(code string) (*ForecastRunRequest, bool)
	Save(item *ForecastRunRequest)
	Remove(code string) bool
	List() []*ForecastRunRequest
}

// MemoryForecastRunRequestStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunRequestStore struct {
	Items map[string]*ForecastRunRequest
	Order []string
}

var _ ForecastRunRequestStore = (*MemoryForecastRunRequestStore)(nil)

func (m *MemoryForecastRunRequestStore) Find(code string) (*ForecastRunRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunRequestStore) Save(item *ForecastRunRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunRequestStore) Remove(code string) bool {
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

func (m *MemoryForecastRunRequestStore) List() []*ForecastRunRequest {
	out := []*ForecastRunRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunRequestStore() ForecastRunRequestStore {
	return &MemoryForecastRunRequestStore{Items: map[string]*ForecastRunRequest{}, Order: []string{}}
}

// CachedForecastRunRequestStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunRequestStore struct {
	Inner  ForecastRunRequestStore
	Cache  *cache.TTLCache[*ForecastRunRequest]
	Hits   int
	Misses int
}

var _ ForecastRunRequestStore = (*CachedForecastRunRequestStore)(nil)

func (c *CachedForecastRunRequestStore) Find(code string) (*ForecastRunRequest, bool) {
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

func (c *CachedForecastRunRequestStore) Save(item *ForecastRunRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunRequestStore) List() []*ForecastRunRequest {
	return c.Inner.List()
}

func NewCachedForecastRunRequestStore(inner ForecastRunRequestStore, ttl int, clockValue clock.Clock) ForecastRunRequestStore {
	return &CachedForecastRunRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunRequest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunRequestQuery selects forecast run requests. Empty fields match all.
type ForecastRunRequestQuery struct {
	Segment      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (f *ForecastRunRequestQuery) Matches(item *ForecastRunRequest) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Threshold < f.MinThreshold {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunRequestQuery) Apply(items []*ForecastRunRequest) []*ForecastRunRequest {
	matched := collections.Filter(items, func(candidate *ForecastRunRequest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunRequests(store ForecastRunRequestStore, query *ForecastRunRequestQuery) []*ForecastRunRequest {
	return query.Apply(store.List())
}

// ForecastRunRequestView how screens and exports show a forecast run request.
type ForecastRunRequestView struct {
	CodeText    string
	Name        string
	EndsAt      string
	StoreID     string
	BatchSize   string
	PinnedText  string
	Budget      string
	Segment     string
	Threshold   string
	StatusLabel string
}

func ToForecastRunRequestView(item *ForecastRunRequest) *ForecastRunRequestView {
	return &ForecastRunRequestView{
		CodeText:    item.Code,
		Name:        item.Name,
		EndsAt:      strconv.Itoa(item.EndsAt),
		StoreID:     item.StoreID,
		BatchSize:   strconv.Itoa(item.BatchSize),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Segment:     text.Truncate(item.Segment, 120),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunRequestViews(items []*ForecastRunRequest) []*ForecastRunRequestView {
	views := []*ForecastRunRequestView{}
	for _, item := range items {
		views = append(views, ToForecastRunRequestView(item))
	}
	return views
}

func SumForecastRunRequestView(view *ForecastRunRequestView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedBatchSize) + parsedBudget, nil
}

// ForecastRunRequestWorkflow moves forecast run requests through their life cycle and keeps a journal of what
// it did.
type ForecastRunRequestWorkflow struct {
	Store     ForecastRunRequestStore
	Validator *ForecastRunRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *ForecastRunRequestWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunRequestWorkflow) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run request %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunRequestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *ForecastRunRequestWorkflow) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run request %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunRequestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *ForecastRunRequestWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewForecastRunRequestWorkflow(store ForecastRunRequestStore, clockValue clock.Clock) *ForecastRunRequestWorkflow {
	return &ForecastRunRequestWorkflow{
		Store:     store,
		Validator: DefaultForecastRunRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeForecastRunRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ForecastRunRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ForecastRunRequestBudgetFit counts how many amounts fit in a budget of 70794.0, in order.
func ForecastRunRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70794.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ForecastRunRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
