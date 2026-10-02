package audit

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

// ChargebackLedgerStatus where a chargeback ledger is in its life cycle.
type ChargebackLedgerStatus string

const (
	ChargebackLedgerStatusRequested ChargebackLedgerStatus = "requested"
	ChargebackLedgerStatusGranted   ChargebackLedgerStatus = "granted"
	ChargebackLedgerStatusRevoked   ChargebackLedgerStatus = "revoked"
	ChargebackLedgerStatusExpired   ChargebackLedgerStatus = "expired"
)

// ChargebackLedger is one chargeback ledger, with what the planners need to act on it.
type ChargebackLedger struct {
	Code         string
	Label        string
	ListPrice    float64
	Budget       float64
	Limit        int
	Category     string
	Tags         []string
	Capacity     int
	GraceDays    int
	Maximum      float64
	ContactEmail string
	Status       ChargebackLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackLedger) IsTerminal() bool {
	switch c.Status {
	case ChargebackLedgerStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackLedger) CanMoveTo(next ChargebackLedgerStatus) bool {
	switch c.Status {
	case ChargebackLedgerStatusRequested:
		return next == ChargebackLedgerStatusGranted || next == ChargebackLedgerStatusExpired
	case ChargebackLedgerStatusGranted:
		return next == ChargebackLedgerStatusRevoked || next == ChargebackLedgerStatusExpired
	case ChargebackLedgerStatusRevoked:
		switch next {
		case ChargebackLedgerStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackLedger) MoveTo(next ChargebackLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback ledger", c.Code)
}

func (c *ChargebackLedger) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ChargebackLedger) WeightedVolume() float64 {
	return math.Round((c.Budget+float64(c.Capacity))*100) / 100
}

func (c *ChargebackLedger) Copy() *ChargebackLedger {
	return &ChargebackLedger{
		Code:         c.Code,
		Label:        c.Label,
		ListPrice:    c.ListPrice,
		Budget:       c.Budget,
		Limit:        c.Limit,
		Category:     c.Category,
		Tags:         c.Tags,
		Capacity:     c.Capacity,
		GraceDays:    c.GraceDays,
		Maximum:      c.Maximum,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *ChargebackLedger) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChargebackLedger starts a chargeback ledger in status requested.
func NewChargebackLedger(code string, label string) *ChargebackLedger {
	return &ChargebackLedger{
		Code:         code,
		Label:        label,
		ListPrice:    0.0,
		Budget:       0.0,
		Limit:        0,
		Category:     "",
		Tags:         []string{},
		Capacity:     0,
		GraceDays:    0,
		Maximum:      0.0,
		ContactEmail: "",
		Status:       ChargebackLedgerStatusRequested,
	}
}

// ChargebackLedgerRule is a rule a chargeback ledger must pass. Check returns its problems, or none.
type ChargebackLedgerRule interface {
	Check(item *ChargebackLedger) []string
}

type ChargebackLedgerLabelLengthRule struct {
	MaxLength int
}

var _ ChargebackLedgerRule = (*ChargebackLedgerLabelLengthRule)(nil)

func (c *ChargebackLedgerLabelLengthRule) Check(item *ChargebackLedger) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackLedgerCategoryLengthRule struct {
	MaxLength int
}

var _ ChargebackLedgerRule = (*ChargebackLedgerCategoryLengthRule)(nil)

func (c *ChargebackLedgerCategoryLengthRule) Check(item *ChargebackLedger) []string {
	size := len(item.Category)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackLedgerAllowedContactEmailRule struct {
	Allowed []string
}

var _ ChargebackLedgerRule = (*ChargebackLedgerAllowedContactEmailRule)(nil)

func (c *ChargebackLedgerAllowedContactEmailRule) Check(item *ChargebackLedger) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is missing", item.ContactEmail)}
	}
	return []string{}
}

// ChargebackLedgerValidator runs every rule of a chargeback ledger.
type ChargebackLedgerValidator struct {
	Rules []ChargebackLedgerRule
}

func (c *ChargebackLedgerValidator) Validate(item *ChargebackLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackLedgerValidator) RequireValid(item *ChargebackLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackLedgerValidator) ValidateAll(items []*ChargebackLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackLedgerValidator() *ChargebackLedgerValidator {
	return &ChargebackLedgerValidator{
		Rules: []ChargebackLedgerRule{
			&ChargebackLedgerLabelLengthRule{MaxLength: 16},
			&ChargebackLedgerCategoryLengthRule{MaxLength: 255},
			&ChargebackLedgerAllowedContactEmailRule{Allowed: []string{"weighted", "primary", "primary"}},
		},
	}
}

// ChargebackLedgerStore keeps chargeback ledgers by code.
type ChargebackLedgerStore interface {
	Find(code string) (*ChargebackLedger, bool)
	Save(item *ChargebackLedger)
	Remove(code string) bool
	List() []*ChargebackLedger
}

// MemoryChargebackLedgerStore keeps records in memory, in the order they were first saved.
type MemoryChargebackLedgerStore struct {
	Items map[string]*ChargebackLedger
	Order []string
}

var _ ChargebackLedgerStore = (*MemoryChargebackLedgerStore)(nil)

func (m *MemoryChargebackLedgerStore) Find(code string) (*ChargebackLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackLedgerStore) Save(item *ChargebackLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackLedgerStore) Remove(code string) bool {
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

func (m *MemoryChargebackLedgerStore) List() []*ChargebackLedger {
	out := []*ChargebackLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackLedgerStore() ChargebackLedgerStore {
	return &MemoryChargebackLedgerStore{Items: map[string]*ChargebackLedger{}, Order: []string{}}
}

// CachedChargebackLedgerStore serves reads from a short-lived cache in front of another store.
type CachedChargebackLedgerStore struct {
	Inner  ChargebackLedgerStore
	Cache  *cache.TTLCache[*ChargebackLedger]
	Hits   int
	Misses int
}

var _ ChargebackLedgerStore = (*CachedChargebackLedgerStore)(nil)

func (c *CachedChargebackLedgerStore) Find(code string) (*ChargebackLedger, bool) {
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

func (c *CachedChargebackLedgerStore) Save(item *ChargebackLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackLedgerStore) List() []*ChargebackLedger {
	return c.Inner.List()
}

func NewCachedChargebackLedgerStore(inner ChargebackLedgerStore, ttl int, clockValue clock.Clock) ChargebackLedgerStore {
	return &CachedChargebackLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackLedgerQuery selects chargeback ledgers. Empty fields match all.
type ChargebackLedgerQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *ChargebackLedgerQuery) Matches(item *ChargebackLedger) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackLedgerQuery) Apply(items []*ChargebackLedger) []*ChargebackLedger {
	matched := collections.Filter(items, func(candidate *ChargebackLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackLedgers(store ChargebackLedgerStore, query *ChargebackLedgerQuery) []*ChargebackLedger {
	return query.Apply(store.List())
}

// ChargebackLedgerManager moves chargeback ledgers through their life cycle and keeps a journal of what it
// did.
type ChargebackLedgerManager struct {
	Store     ChargebackLedgerStore
	Validator *ChargebackLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChargebackLedgerManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackLedgerManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback ledger %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackLedgerStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChargebackLedgerManager) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback ledger %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackLedgerStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChargebackLedgerManager) ReviewStale(cutoff int) int {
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

func NewChargebackLedgerManager(store ChargebackLedgerStore, clockValue clock.Clock) *ChargebackLedgerManager {
	return &ChargebackLedgerManager{
		Store:     store,
		Validator: DefaultChargebackLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ChargebackLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeChargebackLedgerCode puts a chargeback ledger code in its canonical CL- form.
func NormalizeChargebackLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CL-") {
		return clean
	}
	return fmt.Sprintf("CL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeChargebackLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
