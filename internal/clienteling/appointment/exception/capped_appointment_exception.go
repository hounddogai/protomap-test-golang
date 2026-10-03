// Package exception holds the capped appointment exception records of clienteling's appointment work, and the
// rules, stores, and calculations around them.
package exception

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

// CappedAppointmentExceptionStatus where a capped appointment exception is in its life cycle.
type CappedAppointmentExceptionStatus string

const (
	CappedAppointmentExceptionStatusRequested CappedAppointmentExceptionStatus = "requested"
	CappedAppointmentExceptionStatusGranted   CappedAppointmentExceptionStatus = "granted"
	CappedAppointmentExceptionStatusRevoked   CappedAppointmentExceptionStatus = "revoked"
	CappedAppointmentExceptionStatusExpired   CappedAppointmentExceptionStatus = "expired"
)

// CappedAppointmentException is a capped appointment exception. Its code is unique within a tenant.
type CappedAppointmentException struct {
	Code         string
	Label        string
	Discount     float64
	FloorValue   float64
	ReorderPoint int
	Threshold    float64
	Status       CappedAppointmentExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAppointmentException) IsTerminal() bool {
	switch c.Status {
	case CappedAppointmentExceptionStatusExpired:
		return true
	}
	return false
}

func (c *CappedAppointmentException) CanMoveTo(next CappedAppointmentExceptionStatus) bool {
	switch c.Status {
	case CappedAppointmentExceptionStatusRequested:
		return next == CappedAppointmentExceptionStatusGranted || next == CappedAppointmentExceptionStatusRevoked
	case CappedAppointmentExceptionStatusGranted:
		return next == CappedAppointmentExceptionStatusRevoked || next == CappedAppointmentExceptionStatusExpired
	case CappedAppointmentExceptionStatusRevoked:
		return next == CappedAppointmentExceptionStatusExpired
	}
	return false
}

func (c *CappedAppointmentException) MoveTo(next CappedAppointmentExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped appointment exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedAppointmentException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped appointment exception", c.Code)
}

func (c *CappedAppointmentException) WeightedVolume() float64 {
	return math.Round((c.Threshold-float64(c.ReorderPoint))*100) / 100
}

func (c *CappedAppointmentException) Copy() *CappedAppointmentException {
	return &CappedAppointmentException{
		Code:         c.Code,
		Label:        c.Label,
		Discount:     c.Discount,
		FloorValue:   c.FloorValue,
		ReorderPoint: c.ReorderPoint,
		Threshold:    c.Threshold,
		Status:       c.Status,
	}
}

func (c *CappedAppointmentException) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedAppointmentException starts a capped appointment exception in status requested.
func NewCappedAppointmentException(code string, label string) *CappedAppointmentException {
	return &CappedAppointmentException{
		Code:         code,
		Label:        label,
		Discount:     0.0,
		FloorValue:   0.0,
		ReorderPoint: 0,
		Threshold:    0.0,
		Status:       CappedAppointmentExceptionStatusRequested,
	}
}

// CappedAppointmentExceptionRule is a rule a capped appointment exception must pass. Check returns its
// problems, or none.
type CappedAppointmentExceptionRule interface {
	Check(item *CappedAppointmentException) []string
}

type CappedAppointmentExceptionFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CappedAppointmentExceptionRule = (*CappedAppointmentExceptionFloorValueRangeRule)(nil)

func (c *CappedAppointmentExceptionFloorValueRangeRule) Check(item *CappedAppointmentException) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedAppointmentExceptionRequiredLabelRule struct {
	Message string
}

var _ CappedAppointmentExceptionRule = (*CappedAppointmentExceptionRequiredLabelRule)(nil)

func (c *CappedAppointmentExceptionRequiredLabelRule) Check(item *CappedAppointmentException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedAppointmentExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ CappedAppointmentExceptionRule = (*CappedAppointmentExceptionAllowedCodeRule)(nil)

func (c *CappedAppointmentExceptionAllowedCodeRule) Check(item *CappedAppointmentException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type CappedAppointmentExceptionCodePrefixRule struct {
	Prefix string
}

var _ CappedAppointmentExceptionRule = (*CappedAppointmentExceptionCodePrefixRule)(nil)

func (c *CappedAppointmentExceptionCodePrefixRule) Check(item *CappedAppointmentException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedAppointmentExceptionCodeLengthRule struct {
	MaxLength int
}

var _ CappedAppointmentExceptionRule = (*CappedAppointmentExceptionCodeLengthRule)(nil)

func (c *CappedAppointmentExceptionCodeLengthRule) Check(item *CappedAppointmentException) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedAppointmentExceptionValidator runs every rule of a capped appointment exception.
type CappedAppointmentExceptionValidator struct {
	Rules []CappedAppointmentExceptionRule
}

func (c *CappedAppointmentExceptionValidator) Validate(item *CappedAppointmentException) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedAppointmentExceptionValidator) RequireValid(item *CappedAppointmentException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAppointmentExceptionValidator) ValidateAll(items []*CappedAppointmentException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAppointmentExceptionValidator() *CappedAppointmentExceptionValidator {
	return &CappedAppointmentExceptionValidator{
		Rules: []CappedAppointmentExceptionRule{
			&CappedAppointmentExceptionFloorValueRangeRule{Min: 2.5, Max: 3779.3},
			&CappedAppointmentExceptionRequiredLabelRule{Message: "capped appointment exception needs a value"},
			&CappedAppointmentExceptionAllowedCodeRule{Allowed: []string{"adaptive", "regional"}},
			&CappedAppointmentExceptionCodePrefixRule{Prefix: "ACM"},
			&CappedAppointmentExceptionCodeLengthRule{MaxLength: 80},
		},
	}
}

// CappedAppointmentExceptionStore keeps capped appointment exceptions by code.
type CappedAppointmentExceptionStore interface {
	Find(code string) (*CappedAppointmentException, bool)
	Save(item *CappedAppointmentException)
	Remove(code string) bool
	List() []*CappedAppointmentException
}

// MemoryCappedAppointmentExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCappedAppointmentExceptionStore struct {
	Items map[string]*CappedAppointmentException
	Order []string
}

var _ CappedAppointmentExceptionStore = (*MemoryCappedAppointmentExceptionStore)(nil)

func (m *MemoryCappedAppointmentExceptionStore) Find(code string) (*CappedAppointmentException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedAppointmentExceptionStore) Save(item *CappedAppointmentException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedAppointmentExceptionStore) Remove(code string) bool {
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

func (m *MemoryCappedAppointmentExceptionStore) List() []*CappedAppointmentException {
	out := []*CappedAppointmentException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedAppointmentExceptionStore() CappedAppointmentExceptionStore {
	return &MemoryCappedAppointmentExceptionStore{
		Items: map[string]*CappedAppointmentException{},
		Order: []string{},
	}
}

// CachedCappedAppointmentExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCappedAppointmentExceptionStore struct {
	Inner  CappedAppointmentExceptionStore
	Cache  *cache.TTLCache[*CappedAppointmentException]
	Hits   int
	Misses int
}

var _ CappedAppointmentExceptionStore = (*CachedCappedAppointmentExceptionStore)(nil)

func (c *CachedCappedAppointmentExceptionStore) Find(code string) (*CappedAppointmentException, bool) {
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

func (c *CachedCappedAppointmentExceptionStore) Save(item *CappedAppointmentException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedAppointmentExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedAppointmentExceptionStore) List() []*CappedAppointmentException {
	return c.Inner.List()
}

func NewCachedCappedAppointmentExceptionStore(inner CappedAppointmentExceptionStore, ttl int, clockValue clock.Clock) CappedAppointmentExceptionStore {
	return &CachedCappedAppointmentExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedAppointmentException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedAppointmentExceptionQuery selects capped appointment exceptions. Empty fields match all.
type CappedAppointmentExceptionQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CappedAppointmentExceptionQuery) Matches(item *CappedAppointmentException) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedAppointmentExceptionQuery) Apply(items []*CappedAppointmentException) []*CappedAppointmentException {
	matched := collections.Filter(items, func(candidate *CappedAppointmentException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedAppointmentExceptions(store CappedAppointmentExceptionStore, query *CappedAppointmentExceptionQuery) []*CappedAppointmentException {
	return query.Apply(store.List())
}

// ProbeCappedAppointmentException runs the default retry policy against a probe that succeeds late.
func ProbeCappedAppointmentException() int {
	policy := retry.DefaultPolicy("capped-appointment-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CappedAppointmentExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyCappedAppointmentException names the band a capped appointment exception score falls in.
func ClassifyCappedAppointmentException(score float64) string {
	if score < 9.7 {
		return "elevated"
	}
	if score < 11.2 {
		return "high"
	}
	if score < 64.7 {
		return "low"
	}
	if score < 86.8 {
		return "ok"
	}
	return "medium"
}

// CappedAppointmentExceptionBudgetFit counts how many amounts fit in a budget of 29638.0, in order.
func CappedAppointmentExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29638.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
