package tier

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

// CompetitorQuoteAssignmentStatus where a competitor quote assignment is in its life cycle.
type CompetitorQuoteAssignmentStatus string

const (
	CompetitorQuoteAssignmentStatusOpen     CompetitorQuoteAssignmentStatus = "open"
	CompetitorQuoteAssignmentStatusInReview CompetitorQuoteAssignmentStatus = "in_review"
	CompetitorQuoteAssignmentStatusResolved CompetitorQuoteAssignmentStatus = "resolved"
	CompetitorQuoteAssignmentStatusReopened CompetitorQuoteAssignmentStatus = "reopened"
	CompetitorQuoteAssignmentStatusArchived CompetitorQuoteAssignmentStatus = "archived"
)

// CompetitorQuoteAssignment is the record of a competitor quote assignment and its current status.
type CompetitorQuoteAssignment struct {
	Code     string
	Label    string
	Approved bool
	Amount   float64
	TaxCode  string
	Visible  bool
	Region   string
	Name     string
	Status   CompetitorQuoteAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteAssignment) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteAssignmentStatusArchived:
		return true
	}
	return false
}

func (c *CompetitorQuoteAssignment) CanMoveTo(next CompetitorQuoteAssignmentStatus) bool {
	switch c.Status {
	case CompetitorQuoteAssignmentStatusOpen:
		return next == CompetitorQuoteAssignmentStatusInReview
	case CompetitorQuoteAssignmentStatusInReview:
		switch next {
		case CompetitorQuoteAssignmentStatusReopened:
			return true
		}
		return false
	case CompetitorQuoteAssignmentStatusResolved:
		switch next {
		case CompetitorQuoteAssignmentStatusReopened:
			return true
		}
		return false
	case CompetitorQuoteAssignmentStatusReopened:
		return next == CompetitorQuoteAssignmentStatusArchived
	}
	return false
}

func (c *CompetitorQuoteAssignment) MoveTo(next CompetitorQuoteAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CompetitorQuoteAssignment) MeasuredValue() float64 {
	return c.Amount
}

func (c *CompetitorQuoteAssignment) Copy() *CompetitorQuoteAssignment {
	return &CompetitorQuoteAssignment{
		Code:     c.Code,
		Label:    c.Label,
		Approved: c.Approved,
		Amount:   c.Amount,
		TaxCode:  c.TaxCode,
		Visible:  c.Visible,
		Region:   c.Region,
		Name:     c.Name,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteAssignment) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCompetitorQuoteAssignment starts a competitor quote assignment in status open.
func NewCompetitorQuoteAssignment(code string, label string) *CompetitorQuoteAssignment {
	return &CompetitorQuoteAssignment{
		Code:     code,
		Label:    label,
		Approved: false,
		Amount:   0.0,
		TaxCode:  "",
		Visible:  false,
		Region:   "",
		Name:     "",
		Status:   CompetitorQuoteAssignmentStatusOpen,
	}
}

// CompetitorQuoteAssignmentRule is a rule a competitor quote assignment must pass. Check returns its
// problems, or none.
type CompetitorQuoteAssignmentRule interface {
	Check(item *CompetitorQuoteAssignment) []string
}

type CompetitorQuoteAssignmentRequiredTaxCodeRule struct {
	Message string
}

var _ CompetitorQuoteAssignmentRule = (*CompetitorQuoteAssignmentRequiredTaxCodeRule)(nil)

func (c *CompetitorQuoteAssignmentRequiredTaxCodeRule) Check(item *CompetitorQuoteAssignment) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteAssignmentRegionLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteAssignmentRule = (*CompetitorQuoteAssignmentRegionLengthRule)(nil)

func (c *CompetitorQuoteAssignmentRegionLengthRule) Check(item *CompetitorQuoteAssignment) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteAssignmentCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteAssignmentRule = (*CompetitorQuoteAssignmentCodePrefixRule)(nil)

func (c *CompetitorQuoteAssignmentCodePrefixRule) Check(item *CompetitorQuoteAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CompetitorQuoteAssignmentValidator runs every rule of a competitor quote assignment.
type CompetitorQuoteAssignmentValidator struct {
	Rules []CompetitorQuoteAssignmentRule
}

func (c *CompetitorQuoteAssignmentValidator) Validate(item *CompetitorQuoteAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteAssignmentValidator) RequireValid(item *CompetitorQuoteAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteAssignmentValidator) ValidateAll(items []*CompetitorQuoteAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteAssignmentValidator() *CompetitorQuoteAssignmentValidator {
	return &CompetitorQuoteAssignmentValidator{
		Rules: []CompetitorQuoteAssignmentRule{
			&CompetitorQuoteAssignmentRequiredTaxCodeRule{Message: "competitor quote assignment needs an entry"},
			&CompetitorQuoteAssignmentRegionLengthRule{MaxLength: 255},
			&CompetitorQuoteAssignmentCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// CompetitorQuoteAssignmentStore keeps competitor quote assignments by code.
type CompetitorQuoteAssignmentStore interface {
	Find(code string) (*CompetitorQuoteAssignment, bool)
	Save(item *CompetitorQuoteAssignment)
	Remove(code string) bool
	List() []*CompetitorQuoteAssignment
}

// MemoryCompetitorQuoteAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteAssignmentStore struct {
	Items map[string]*CompetitorQuoteAssignment
	Order []string
}

var _ CompetitorQuoteAssignmentStore = (*MemoryCompetitorQuoteAssignmentStore)(nil)

func (m *MemoryCompetitorQuoteAssignmentStore) Find(code string) (*CompetitorQuoteAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteAssignmentStore) Save(item *CompetitorQuoteAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteAssignmentStore) List() []*CompetitorQuoteAssignment {
	out := []*CompetitorQuoteAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteAssignmentStore() CompetitorQuoteAssignmentStore {
	return &MemoryCompetitorQuoteAssignmentStore{
		Items: map[string]*CompetitorQuoteAssignment{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteAssignmentStore struct {
	Inner  CompetitorQuoteAssignmentStore
	Cache  *cache.TTLCache[*CompetitorQuoteAssignment]
	Hits   int
	Misses int
}

var _ CompetitorQuoteAssignmentStore = (*CachedCompetitorQuoteAssignmentStore)(nil)

func (c *CachedCompetitorQuoteAssignmentStore) Find(code string) (*CompetitorQuoteAssignment, bool) {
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

func (c *CachedCompetitorQuoteAssignmentStore) Save(item *CompetitorQuoteAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteAssignmentStore) List() []*CompetitorQuoteAssignment {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteAssignmentStore(inner CompetitorQuoteAssignmentStore, ttl int, clockValue clock.Clock) CompetitorQuoteAssignmentStore {
	return &CachedCompetitorQuoteAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteAssignmentQuery selects competitor quote assignments. Empty fields match all.
type CompetitorQuoteAssignmentQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteAssignmentQuery) Matches(item *CompetitorQuoteAssignment) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteAssignmentQuery) Apply(items []*CompetitorQuoteAssignment) []*CompetitorQuoteAssignment {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteAssignments(store CompetitorQuoteAssignmentStore, query *CompetitorQuoteAssignmentQuery) []*CompetitorQuoteAssignment {
	return query.Apply(store.List())
}

// CompetitorQuoteAssignmentManager moves competitor quote assignments through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteAssignmentManager struct {
	Store     CompetitorQuoteAssignmentStore
	Validator *CompetitorQuoteAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CompetitorQuoteAssignmentManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteAssignmentManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote assignment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CompetitorQuoteAssignmentManager) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote assignment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteAssignmentManager) Scan(cutoff int) int {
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

func NewCompetitorQuoteAssignmentManager(store CompetitorQuoteAssignmentStore, clockValue clock.Clock) *CompetitorQuoteAssignmentManager {
	return &CompetitorQuoteAssignmentManager{
		Store:     store,
		Validator: DefaultCompetitorQuoteAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CompetitorQuoteAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CompetitorQuoteAssignmentBudgetFit counts how many amounts fit in a budget of 17330.0, in order.
func CompetitorQuoteAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17330.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCompetitorQuoteAssignmentCode puts a competitor quote assignment code in its canonical CQA- form.
func NormalizeCompetitorQuoteAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQA-") {
		return clean
	}
	return fmt.Sprintf("CQA-%v", strings.ReplaceAll(clean, " ", "-"))
}
