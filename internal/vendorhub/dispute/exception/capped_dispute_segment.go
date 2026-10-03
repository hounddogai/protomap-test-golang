package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedDisputeSegmentStatus where a capped dispute segment is in its life cycle.
type CappedDisputeSegmentStatus string

const (
	CappedDisputeSegmentStatusRequested CappedDisputeSegmentStatus = "requested"
	CappedDisputeSegmentStatusGranted   CappedDisputeSegmentStatus = "granted"
	CappedDisputeSegmentStatusRevoked   CappedDisputeSegmentStatus = "revoked"
	CappedDisputeSegmentStatusExpired   CappedDisputeSegmentStatus = "expired"
)

// CappedDisputeSegment is one capped dispute segment, with what the planners need to act on it.
type CappedDisputeSegment struct {
	Code      string
	Label     string
	Approved  bool
	Aisle     string
	Title     string
	Amount    float64
	Channel   string
	UnitPrice float64
	Score     float64
	Brand     string
	Status    CappedDisputeSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedDisputeSegment) IsTerminal() bool {
	switch c.Status {
	case CappedDisputeSegmentStatusExpired:
		return true
	}
	return false
}

func (c *CappedDisputeSegment) CanMoveTo(next CappedDisputeSegmentStatus) bool {
	switch c.Status {
	case CappedDisputeSegmentStatusRequested:
		return next == CappedDisputeSegmentStatusRevoked
	case CappedDisputeSegmentStatusGranted:
		switch next {
		case CappedDisputeSegmentStatusRevoked, CappedDisputeSegmentStatusExpired:
			return true
		}
		return false
	case CappedDisputeSegmentStatusRevoked:
		switch next {
		case CappedDisputeSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedDisputeSegment) MoveTo(next CappedDisputeSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped dispute segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedDisputeSegment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CappedDisputeSegment) EffectiveValue() float64 {
	return math.Round((c.UnitPrice+c.Score)*100) / 100
}

func (c *CappedDisputeSegment) Copy() *CappedDisputeSegment {
	return &CappedDisputeSegment{
		Code:      c.Code,
		Label:     c.Label,
		Approved:  c.Approved,
		Aisle:     c.Aisle,
		Title:     c.Title,
		Amount:    c.Amount,
		Channel:   c.Channel,
		UnitPrice: c.UnitPrice,
		Score:     c.Score,
		Brand:     c.Brand,
		Status:    c.Status,
	}
}

func (c *CappedDisputeSegment) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCappedDisputeSegment starts a capped dispute segment in status requested.
func NewCappedDisputeSegment(code string, label string) *CappedDisputeSegment {
	return &CappedDisputeSegment{
		Code:      code,
		Label:     label,
		Approved:  false,
		Aisle:     "",
		Title:     "",
		Amount:    0.0,
		Channel:   "",
		UnitPrice: 0.0,
		Score:     0.0,
		Brand:     "",
		Status:    CappedDisputeSegmentStatusRequested,
	}
}

// CappedDisputeSegmentRule is a rule a capped dispute segment must pass. Check returns its problems, or none.
type CappedDisputeSegmentRule interface {
	Check(item *CappedDisputeSegment) []string
}

type CappedDisputeSegmentRequiredLabelRule struct {
	Message string
}

var _ CappedDisputeSegmentRule = (*CappedDisputeSegmentRequiredLabelRule)(nil)

func (c *CappedDisputeSegmentRequiredLabelRule) Check(item *CappedDisputeSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedDisputeSegmentAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CappedDisputeSegmentRule = (*CappedDisputeSegmentAmountRangeRule)(nil)

func (c *CappedDisputeSegmentAmountRangeRule) Check(item *CappedDisputeSegment) []string {
	value := item.Amount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedDisputeSegmentCodeLengthRule struct {
	MaxLength int
}

var _ CappedDisputeSegmentRule = (*CappedDisputeSegmentCodeLengthRule)(nil)

func (c *CappedDisputeSegmentCodeLengthRule) Check(item *CappedDisputeSegment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedDisputeSegmentApprovedGuardRule struct {
	Limit float64
}

var _ CappedDisputeSegmentRule = (*CappedDisputeSegmentApprovedGuardRule)(nil)

func (c *CappedDisputeSegmentApprovedGuardRule) Check(item *CappedDisputeSegment) []string {
	if item.Approved && item.Amount > c.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while approved", item.Amount, c.Limit)}
	}
	return []string{}
}

// CappedDisputeSegmentValidator runs every rule of a capped dispute segment.
type CappedDisputeSegmentValidator struct {
	Rules []CappedDisputeSegmentRule
}

func (c *CappedDisputeSegmentValidator) Validate(item *CappedDisputeSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedDisputeSegmentValidator) RequireValid(item *CappedDisputeSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedDisputeSegmentValidator) ValidateAll(items []*CappedDisputeSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedDisputeSegmentValidator() *CappedDisputeSegmentValidator {
	return &CappedDisputeSegmentValidator{
		Rules: []CappedDisputeSegmentRule{
			&CappedDisputeSegmentRequiredLabelRule{Message: "capped dispute segment needs this field"},
			&CappedDisputeSegmentAmountRangeRule{Min: 2.5, Max: 4878.6},
			&CappedDisputeSegmentCodeLengthRule{MaxLength: 255},
			&CappedDisputeSegmentApprovedGuardRule{Limit: 1.0},
		},
	}
}

// CappedDisputeSegmentStore keeps capped dispute segments by code.
type CappedDisputeSegmentStore interface {
	Find(code string) (*CappedDisputeSegment, bool)
	Save(item *CappedDisputeSegment)
	Remove(code string) bool
	List() []*CappedDisputeSegment
}

// MemoryCappedDisputeSegmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedDisputeSegmentStore struct {
	Items map[string]*CappedDisputeSegment
	Order []string
}

var _ CappedDisputeSegmentStore = (*MemoryCappedDisputeSegmentStore)(nil)

func (m *MemoryCappedDisputeSegmentStore) Find(code string) (*CappedDisputeSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedDisputeSegmentStore) Save(item *CappedDisputeSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedDisputeSegmentStore) Remove(code string) bool {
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

func (m *MemoryCappedDisputeSegmentStore) List() []*CappedDisputeSegment {
	out := []*CappedDisputeSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedDisputeSegmentStore() CappedDisputeSegmentStore {
	return &MemoryCappedDisputeSegmentStore{Items: map[string]*CappedDisputeSegment{}, Order: []string{}}
}

// CachedCappedDisputeSegmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedDisputeSegmentStore struct {
	Inner  CappedDisputeSegmentStore
	Cache  *cache.TTLCache[*CappedDisputeSegment]
	Hits   int
	Misses int
}

var _ CappedDisputeSegmentStore = (*CachedCappedDisputeSegmentStore)(nil)

func (c *CachedCappedDisputeSegmentStore) Find(code string) (*CappedDisputeSegment, bool) {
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

func (c *CachedCappedDisputeSegmentStore) Save(item *CappedDisputeSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedDisputeSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedDisputeSegmentStore) List() []*CappedDisputeSegment {
	return c.Inner.List()
}

func NewCachedCappedDisputeSegmentStore(inner CappedDisputeSegmentStore, ttl int, clockValue clock.Clock) CappedDisputeSegmentStore {
	return &CachedCappedDisputeSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedDisputeSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedDisputeSegmentQuery selects capped dispute segments. Empty fields match all.
type CappedDisputeSegmentQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CappedDisputeSegmentQuery) Matches(item *CappedDisputeSegment) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedDisputeSegmentQuery) Apply(items []*CappedDisputeSegment) []*CappedDisputeSegment {
	matched := collections.Filter(items, func(candidate *CappedDisputeSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedDisputeSegments(store CappedDisputeSegmentStore, query *CappedDisputeSegmentQuery) []*CappedDisputeSegment {
	return query.Apply(store.List())
}

// CappedDisputeSegmentWorkflow moves capped dispute segments through their life cycle and keeps a journal of
// what it did.
type CappedDisputeSegmentWorkflow struct {
	Store     CappedDisputeSegmentStore
	Validator *CappedDisputeSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedDisputeSegmentWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedDisputeSegmentWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped dispute segment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedDisputeSegmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CappedDisputeSegmentWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped dispute segment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedDisputeSegmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CappedDisputeSegmentWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewCappedDisputeSegmentWorkflow(store CappedDisputeSegmentStore, clockValue clock.Clock) *CappedDisputeSegmentWorkflow {
	return &CappedDisputeSegmentWorkflow{
		Store:     store,
		Validator: DefaultCappedDisputeSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// CappedDisputeSegmentBudgetFit counts how many amounts fit in a budget of 9279.0, in order.
func CappedDisputeSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9279.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCappedDisputeSegmentCode puts a capped dispute segment code in its canonical CDS- form.
func NormalizeCappedDisputeSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDS-") {
		return clean
	}
	return fmt.Sprintf("CDS-%v", strings.ReplaceAll(clean, " ", "-"))
}
