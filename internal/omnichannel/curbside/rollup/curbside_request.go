package rollup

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

// CurbsideRequestStatus where a curbside request is in its life cycle.
type CurbsideRequestStatus string

const (
	CurbsideRequestStatusProposed  CurbsideRequestStatus = "proposed"
	CurbsideRequestStatusApproved  CurbsideRequestStatus = "approved"
	CurbsideRequestStatusRejected  CurbsideRequestStatus = "rejected"
	CurbsideRequestStatusWithdrawn CurbsideRequestStatus = "withdrawn"
)

// CurbsideRequest is a curbside request as the curbside team keeps it.
type CurbsideRequest struct {
	Code            string
	Label           string
	ExpiresAt       int
	Version         int
	Timezone        string
	Maximum         float64
	Rate            float64
	Weight          float64
	DiscountRate    float64
	DurationMinutes int
	Revision        int
	Status          CurbsideRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideRequest) IsTerminal() bool {
	switch c.Status {
	case CurbsideRequestStatusWithdrawn:
		return true
	}
	return false
}

func (c *CurbsideRequest) CanMoveTo(next CurbsideRequestStatus) bool {
	switch c.Status {
	case CurbsideRequestStatusProposed:
		switch next {
		case CurbsideRequestStatusApproved, CurbsideRequestStatusWithdrawn:
			return true
		}
		return false
	case CurbsideRequestStatusApproved:
		switch next {
		case CurbsideRequestStatusRejected:
			return true
		}
		return false
	case CurbsideRequestStatusRejected:
		return next == CurbsideRequestStatusWithdrawn
	}
	return false
}

func (c *CurbsideRequest) MoveTo(next CurbsideRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *CurbsideRequest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CurbsideRequest) NetExposure() float64 {
	return math.Round((c.Weight+float64(c.ExpiresAt))*100) / 100
}

func (c *CurbsideRequest) Copy() *CurbsideRequest {
	return &CurbsideRequest{
		Code:            c.Code,
		Label:           c.Label,
		ExpiresAt:       c.ExpiresAt,
		Version:         c.Version,
		Timezone:        c.Timezone,
		Maximum:         c.Maximum,
		Rate:            c.Rate,
		Weight:          c.Weight,
		DiscountRate:    c.DiscountRate,
		DurationMinutes: c.DurationMinutes,
		Revision:        c.Revision,
		Status:          c.Status,
	}
}

func (c *CurbsideRequest) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideRequest starts a curbside request in status proposed.
func NewCurbsideRequest(code string, label string) *CurbsideRequest {
	return &CurbsideRequest{
		Code:            code,
		Label:           label,
		ExpiresAt:       0,
		Version:         0,
		Timezone:        "",
		Maximum:         0.0,
		Rate:            0.0,
		Weight:          0.0,
		DiscountRate:    0.0,
		DurationMinutes: 0,
		Revision:        0,
		Status:          CurbsideRequestStatusProposed,
	}
}

// CurbsideRequestRule is a rule a curbside request must pass. Check returns its problems, or none.
type CurbsideRequestRule interface {
	Check(item *CurbsideRequest) []string
}

type CurbsideRequestRateRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideRequestRule = (*CurbsideRequestRateRangeRule)(nil)

func (c *CurbsideRequestRateRangeRule) Check(item *CurbsideRequest) []string {
	value := item.Rate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideRequestMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideRequestRule = (*CurbsideRequestMaximumRangeRule)(nil)

func (c *CurbsideRequestMaximumRangeRule) Check(item *CurbsideRequest) []string {
	value := item.Maximum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideRequestRequiredLabelRule struct {
	Message string
}

var _ CurbsideRequestRule = (*CurbsideRequestRequiredLabelRule)(nil)

func (c *CurbsideRequestRequiredLabelRule) Check(item *CurbsideRequest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideRequestRequiredCodeRule struct {
	Message string
}

var _ CurbsideRequestRule = (*CurbsideRequestRequiredCodeRule)(nil)

func (c *CurbsideRequestRequiredCodeRule) Check(item *CurbsideRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideRequestVersionRangeRule struct {
	Min int
	Max int
}

var _ CurbsideRequestRule = (*CurbsideRequestVersionRangeRule)(nil)

func (c *CurbsideRequestVersionRangeRule) Check(item *CurbsideRequest) []string {
	value := item.Version
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CurbsideRequestAllowedTimezoneRule struct {
	Allowed []string
}

var _ CurbsideRequestRule = (*CurbsideRequestAllowedTimezoneRule)(nil)

func (c *CurbsideRequestAllowedTimezoneRule) Check(item *CurbsideRequest) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is missing", item.Timezone)}
	}
	return []string{}
}

// CurbsideRequestValidator runs every rule of a curbside request.
type CurbsideRequestValidator struct {
	Rules []CurbsideRequestRule
}

func (c *CurbsideRequestValidator) Validate(item *CurbsideRequest) []string {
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

func (c *CurbsideRequestValidator) RequireValid(item *CurbsideRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideRequestValidator) ValidateAll(items []*CurbsideRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideRequestValidator() *CurbsideRequestValidator {
	return &CurbsideRequestValidator{
		Rules: []CurbsideRequestRule{
			&CurbsideRequestRateRangeRule{Min: 6.9, Max: 1187.0},
			&CurbsideRequestMaximumRangeRule{Min: 9.0, Max: 2821.7},
			&CurbsideRequestRequiredLabelRule{Message: "curbside request needs a value"},
			&CurbsideRequestRequiredCodeRule{Message: "curbside request needs a value"},
			&CurbsideRequestVersionRangeRule{Min: 3600, Max: 3600},
			&CurbsideRequestAllowedTimezoneRule{Allowed: []string{"lenient", "strict"}},
		},
	}
}

// CurbsideRequestStore keeps curbside requests by code.
type CurbsideRequestStore interface {
	Find(code string) (*CurbsideRequest, bool)
	Save(item *CurbsideRequest)
	Remove(code string) bool
	List() []*CurbsideRequest
}

// MemoryCurbsideRequestStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideRequestStore struct {
	Items map[string]*CurbsideRequest
	Order []string
}

var _ CurbsideRequestStore = (*MemoryCurbsideRequestStore)(nil)

func (m *MemoryCurbsideRequestStore) Find(code string) (*CurbsideRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideRequestStore) Save(item *CurbsideRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideRequestStore) Remove(code string) bool {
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

func (m *MemoryCurbsideRequestStore) List() []*CurbsideRequest {
	out := []*CurbsideRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideRequestStore() CurbsideRequestStore {
	return &MemoryCurbsideRequestStore{Items: map[string]*CurbsideRequest{}, Order: []string{}}
}

// CachedCurbsideRequestStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideRequestStore struct {
	Inner  CurbsideRequestStore
	Cache  *cache.TTLCache[*CurbsideRequest]
	Hits   int
	Misses int
}

var _ CurbsideRequestStore = (*CachedCurbsideRequestStore)(nil)

func (c *CachedCurbsideRequestStore) Find(code string) (*CurbsideRequest, bool) {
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

func (c *CachedCurbsideRequestStore) Save(item *CurbsideRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideRequestStore) List() []*CurbsideRequest {
	return c.Inner.List()
}

func NewCachedCurbsideRequestStore(inner CurbsideRequestStore, ttl int, clockValue clock.Clock) CurbsideRequestStore {
	return &CachedCurbsideRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideRequestQuery selects curbside requests. Empty fields match all.
type CurbsideRequestQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (c *CurbsideRequestQuery) Matches(item *CurbsideRequest) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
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

func (c *CurbsideRequestQuery) Apply(items []*CurbsideRequest) []*CurbsideRequest {
	matched := collections.Filter(items, func(candidate *CurbsideRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideRequests(store CurbsideRequestStore, query *CurbsideRequestQuery) []*CurbsideRequest {
	return query.Apply(store.List())
}

// CurbsideRequestFactor is one step of the curbside request calculation.
type CurbsideRequestFactor interface {
	Describe() string
	Adjust(item *CurbsideRequest, value float64) float64
}

type MinimumCurbsideRequestAdjuster struct {
	Minimum float64
}

var _ CurbsideRequestFactor = (*MinimumCurbsideRequestAdjuster)(nil)

func (m *MinimumCurbsideRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideRequestAdjuster) Adjust(item *CurbsideRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelCurbsideRequestAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideRequestFactor = (*LabelCurbsideRequestAdjuster)(nil)

func (l *LabelCurbsideRequestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCurbsideRequestAdjuster) Adjust(item *CurbsideRequest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCurbsideRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideRequestFactor = (*FlaggedCurbsideRequestAdjuster)(nil)

func (f *FlaggedCurbsideRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideRequestAdjuster) Adjust(item *CurbsideRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CurbsideRequestEngine runs the curbside request steps in order and keeps a trace of each.
type CurbsideRequestEngine struct {
	Steps   []CurbsideRequestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideRequestEngine) Run(item *CurbsideRequest) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideRequestEngine) EvaluateAll(items []*CurbsideRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCurbsideRequestEngine(flagsValue *flags.Registry) *CurbsideRequestEngine {
	return &CurbsideRequestEngine{
		Steps: []CurbsideRequestFactor{
			&MinimumCurbsideRequestAdjuster{Minimum: 49.1},
			&LabelCurbsideRequestAdjuster{
				Factors: map[string]float64{"north": 1.06, "retail": 0.85, "central": 0.77},
			},
			&FlaggedCurbsideRequestAdjuster{Flags: flagsValue, Flag: "curbside-request-seasonal", Percent: -4.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 79641.3,
	}
}

// CurbsideRequestCoordinator moves curbside requests through their life cycle and keeps a journal of what it
// did.
type CurbsideRequestCoordinator struct {
	Store     CurbsideRequestStore
	Validator *CurbsideRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CurbsideRequestEngine
}

func (c *CurbsideRequestCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideRequestCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside request %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideRequestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CurbsideRequestCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside request %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideRequestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CurbsideRequestCoordinator) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("curbside request %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CurbsideRequestCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideRequestCoordinator(store CurbsideRequestStore, clockValue clock.Clock, flagsValue *flags.Registry) *CurbsideRequestCoordinator {
	return &CurbsideRequestCoordinator{
		Store:     store,
		Validator: DefaultCurbsideRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCurbsideRequestEngine(flagsValue),
	}
}

func CurbsideRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func CurbsideRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CurbsideRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeCurbsideRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
