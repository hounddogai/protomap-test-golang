package manifest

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

// CommissionScoreStatus where a commission score is in its life cycle.
type CommissionScoreStatus string

const (
	CommissionScoreStatusPlanned    CommissionScoreStatus = "planned"
	CommissionScoreStatusScheduled  CommissionScoreStatus = "scheduled"
	CommissionScoreStatusInProgress CommissionScoreStatus = "in_progress"
	CommissionScoreStatusCompleted  CommissionScoreStatus = "completed"
	CommissionScoreStatusCancelled  CommissionScoreStatus = "cancelled"
)

// CommissionScore is the record of a commission score and its current status.
type CommissionScore struct {
	Code       string
	Title      string
	Region     string
	UnitPrice  float64
	Discount   float64
	Segment    string
	BasketSize int
	Visible    bool
	Status     CommissionScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionScore) IsTerminal() bool {
	switch c.Status {
	case CommissionScoreStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionScore) CanMoveTo(next CommissionScoreStatus) bool {
	switch c.Status {
	case CommissionScoreStatusPlanned:
		return next == CommissionScoreStatusInProgress || next == CommissionScoreStatusCompleted
	case CommissionScoreStatusScheduled:
		return next == CommissionScoreStatusCompleted || next == CommissionScoreStatusCancelled
	case CommissionScoreStatusInProgress:
		switch next {
		case CommissionScoreStatusCompleted, CommissionScoreStatusCancelled:
			return true
		}
		return false
	case CommissionScoreStatusCompleted:
		return next == CommissionScoreStatusCancelled
	}
	return false
}

func (c *CommissionScore) MoveTo(next CommissionScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionScore) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CommissionScore) WeightedTotal() float64 {
	return math.Round((c.Discount+c.UnitPrice)*100) / 100
}

func (c *CommissionScore) Copy() *CommissionScore {
	return &CommissionScore{
		Code:       c.Code,
		Title:      c.Title,
		Region:     c.Region,
		UnitPrice:  c.UnitPrice,
		Discount:   c.Discount,
		Segment:    c.Segment,
		BasketSize: c.BasketSize,
		Visible:    c.Visible,
		Status:     c.Status,
	}
}

func (c *CommissionScore) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCommissionScore starts a commission score in status planned.
func NewCommissionScore(code string, title string) *CommissionScore {
	return &CommissionScore{
		Code:       code,
		Title:      title,
		Region:     "",
		UnitPrice:  0.0,
		Discount:   0.0,
		Segment:    "",
		BasketSize: 0,
		Visible:    false,
		Status:     CommissionScoreStatusPlanned,
	}
}

// CommissionScoreRule is a rule a commission score must pass. Check returns its problems, or none.
type CommissionScoreRule interface {
	Check(item *CommissionScore) []string
}

type CommissionScoreCodePrefixRule struct {
	Prefix string
}

var _ CommissionScoreRule = (*CommissionScoreCodePrefixRule)(nil)

func (c *CommissionScoreCodePrefixRule) Check(item *CommissionScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionScoreRegionLengthRule struct {
	MaxLength int
}

var _ CommissionScoreRule = (*CommissionScoreRegionLengthRule)(nil)

func (c *CommissionScoreRegionLengthRule) Check(item *CommissionScore) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionScoreBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CommissionScoreRule = (*CommissionScoreBasketSizeRangeRule)(nil)

func (c *CommissionScoreBasketSizeRangeRule) Check(item *CommissionScore) []string {
	value := item.BasketSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionScoreRequiredSegmentRule struct {
	Message string
}

var _ CommissionScoreRule = (*CommissionScoreRequiredSegmentRule)(nil)

func (c *CommissionScoreRequiredSegmentRule) Check(item *CommissionScore) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionScoreRequiredTitleRule struct {
	Message string
}

var _ CommissionScoreRule = (*CommissionScoreRequiredTitleRule)(nil)

func (c *CommissionScoreRequiredTitleRule) Check(item *CommissionScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionScoreValidator runs every rule of a commission score.
type CommissionScoreValidator struct {
	Rules []CommissionScoreRule
}

func (c *CommissionScoreValidator) Validate(item *CommissionScore) []string {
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

func (c *CommissionScoreValidator) RequireValid(item *CommissionScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionScoreValidator) ValidateAll(items []*CommissionScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionScoreValidator() *CommissionScoreValidator {
	return &CommissionScoreValidator{
		Rules: []CommissionScoreRule{
			&CommissionScoreCodePrefixRule{Prefix: "Q"},
			&CommissionScoreRegionLengthRule{MaxLength: 86400},
			&CommissionScoreBasketSizeRangeRule{Min: 32, Max: 32},
			&CommissionScoreRequiredSegmentRule{Message: "commission score needs a value"},
			&CommissionScoreRequiredTitleRule{Message: "commission score needs this field"},
		},
	}
}

// CommissionScoreStore keeps commission scores by code.
type CommissionScoreStore interface {
	Find(code string) (*CommissionScore, bool)
	Save(item *CommissionScore)
	Remove(code string) bool
	List() []*CommissionScore
}

// MemoryCommissionScoreStore keeps records in memory, in the order they were first saved.
type MemoryCommissionScoreStore struct {
	Items map[string]*CommissionScore
	Order []string
}

var _ CommissionScoreStore = (*MemoryCommissionScoreStore)(nil)

func (m *MemoryCommissionScoreStore) Find(code string) (*CommissionScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionScoreStore) Save(item *CommissionScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionScoreStore) Remove(code string) bool {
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

func (m *MemoryCommissionScoreStore) List() []*CommissionScore {
	out := []*CommissionScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionScoreStore() CommissionScoreStore {
	return &MemoryCommissionScoreStore{Items: map[string]*CommissionScore{}, Order: []string{}}
}

// CachedCommissionScoreStore serves reads from a short-lived cache in front of another store.
type CachedCommissionScoreStore struct {
	Inner  CommissionScoreStore
	Cache  *cache.TTLCache[*CommissionScore]
	Hits   int
	Misses int
}

var _ CommissionScoreStore = (*CachedCommissionScoreStore)(nil)

func (c *CachedCommissionScoreStore) Find(code string) (*CommissionScore, bool) {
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

func (c *CachedCommissionScoreStore) Save(item *CommissionScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionScoreStore) List() []*CommissionScore {
	return c.Inner.List()
}

func NewCachedCommissionScoreStore(inner CommissionScoreStore, ttl int, clockValue clock.Clock) CommissionScoreStore {
	return &CachedCommissionScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionScoreQuery selects commission scores. Empty fields match all.
type CommissionScoreQuery struct {
	Region      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CommissionScoreQuery) Matches(item *CommissionScore) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionScoreQuery) Apply(items []*CommissionScore) []*CommissionScore {
	matched := collections.Filter(items, func(candidate *CommissionScore) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionScores(store CommissionScoreStore, query *CommissionScoreQuery) []*CommissionScore {
	return query.Apply(store.List())
}

// CommissionScoreManager moves commission scores through their life cycle and keeps a journal of what it did.
type CommissionScoreManager struct {
	Store     CommissionScoreStore
	Validator *CommissionScoreValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionScoreManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionScoreManager) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission score %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionScoreStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CommissionScoreManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission score %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionScoreStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CommissionScoreManager) Scan(cutoff int) int {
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

func NewCommissionScoreManager(store CommissionScoreStore, clockValue clock.Clock) *CommissionScoreManager {
	return &CommissionScoreManager{
		Store:     store,
		Validator: DefaultCommissionScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CommissionScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeCommissionScoreCode puts a commission score code in its canonical CS- form.
func NormalizeCommissionScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CommissionScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCommissionScore runs the default retry policy against a probe that succeeds late.
func ProbeCommissionScore() int {
	policy := retry.DefaultPolicy("commission-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
