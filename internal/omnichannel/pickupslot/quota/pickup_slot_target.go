package quota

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

// PickupSlotTargetStatus where a pickup slot target is in its life cycle.
type PickupSlotTargetStatus string

const (
	PickupSlotTargetStatusRequested PickupSlotTargetStatus = "requested"
	PickupSlotTargetStatusGranted   PickupSlotTargetStatus = "granted"
	PickupSlotTargetStatusRevoked   PickupSlotTargetStatus = "revoked"
	PickupSlotTargetStatusExpired   PickupSlotTargetStatus = "expired"
)

// PickupSlotTarget is a pickup slot target. Its code is unique within a tenant.
type PickupSlotTarget struct {
	Code      string
	Name      string
	Currency  string
	UpdatedAt int
	SKU       string
	Tags      []string
	Status    PickupSlotTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotTarget) IsTerminal() bool {
	switch p.Status {
	case PickupSlotTargetStatusExpired:
		return true
	}
	return false
}

func (p *PickupSlotTarget) CanMoveTo(next PickupSlotTargetStatus) bool {
	switch p.Status {
	case PickupSlotTargetStatusRequested:
		switch next {
		case PickupSlotTargetStatusGranted:
			return true
		}
		return false
	case PickupSlotTargetStatusGranted:
		switch next {
		case PickupSlotTargetStatusRevoked, PickupSlotTargetStatusExpired:
			return true
		}
		return false
	case PickupSlotTargetStatusRevoked:
		return next == PickupSlotTargetStatusExpired
	}
	return false
}

func (p *PickupSlotTarget) MoveTo(next PickupSlotTargetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot target %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotTarget) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot target", p.Code)
}

func (p *PickupSlotTarget) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PickupSlotTarget) MeasuredValue() float64 {
	return float64(p.UpdatedAt)
}

func (p *PickupSlotTarget) Copy() *PickupSlotTarget {
	return &PickupSlotTarget{
		Code:      p.Code,
		Name:      p.Name,
		Currency:  p.Currency,
		UpdatedAt: p.UpdatedAt,
		SKU:       p.SKU,
		Tags:      p.Tags,
		Status:    p.Status,
	}
}

func (p *PickupSlotTarget) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotTarget starts a pickup slot target in status requested.
func NewPickupSlotTarget(code string, name string) *PickupSlotTarget {
	return &PickupSlotTarget{
		Code:      code,
		Name:      name,
		Currency:  "",
		UpdatedAt: 0,
		SKU:       "",
		Tags:      []string{},
		Status:    PickupSlotTargetStatusRequested,
	}
}

// PickupSlotTargetRule is a rule a pickup slot target must pass. Check returns its problems, or none.
type PickupSlotTargetRule interface {
	Check(item *PickupSlotTarget) []string
}

type PickupSlotTargetCurrencyLengthRule struct {
	MaxLength int
}

var _ PickupSlotTargetRule = (*PickupSlotTargetCurrencyLengthRule)(nil)

func (p *PickupSlotTargetCurrencyLengthRule) Check(item *PickupSlotTarget) []string {
	size := len(item.Currency)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotTargetRequiredCodeRule struct {
	Message string
}

var _ PickupSlotTargetRule = (*PickupSlotTargetRequiredCodeRule)(nil)

func (p *PickupSlotTargetRequiredCodeRule) Check(item *PickupSlotTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotTargetSKULengthRule struct {
	MaxLength int
}

var _ PickupSlotTargetRule = (*PickupSlotTargetSKULengthRule)(nil)

func (p *PickupSlotTargetSKULengthRule) Check(item *PickupSlotTarget) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotTargetValidator runs every rule of a pickup slot target.
type PickupSlotTargetValidator struct {
	Rules []PickupSlotTargetRule
}

func (p *PickupSlotTargetValidator) Validate(item *PickupSlotTarget) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotTargetValidator) RequireValid(item *PickupSlotTarget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotTargetValidator) ValidateAll(items []*PickupSlotTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotTargetValidator() *PickupSlotTargetValidator {
	return &PickupSlotTargetValidator{
		Rules: []PickupSlotTargetRule{
			&PickupSlotTargetCurrencyLengthRule{MaxLength: 1000},
			&PickupSlotTargetRequiredCodeRule{Message: "pickup slot target needs this field"},
			&PickupSlotTargetSKULengthRule{MaxLength: 1000},
		},
	}
}

// PickupSlotTargetStore keeps pickup slot targets by code.
type PickupSlotTargetStore interface {
	Find(code string) (*PickupSlotTarget, bool)
	Save(item *PickupSlotTarget)
	Remove(code string) bool
	List() []*PickupSlotTarget
}

// MemoryPickupSlotTargetStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotTargetStore struct {
	Items map[string]*PickupSlotTarget
	Order []string
}

var _ PickupSlotTargetStore = (*MemoryPickupSlotTargetStore)(nil)

func (m *MemoryPickupSlotTargetStore) Find(code string) (*PickupSlotTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotTargetStore) Save(item *PickupSlotTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotTargetStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotTargetStore) List() []*PickupSlotTarget {
	out := []*PickupSlotTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotTargetStore() PickupSlotTargetStore {
	return &MemoryPickupSlotTargetStore{Items: map[string]*PickupSlotTarget{}, Order: []string{}}
}

// CachedPickupSlotTargetStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotTargetStore struct {
	Inner  PickupSlotTargetStore
	Cache  *cache.TTLCache[*PickupSlotTarget]
	Hits   int
	Misses int
}

var _ PickupSlotTargetStore = (*CachedPickupSlotTargetStore)(nil)

func (c *CachedPickupSlotTargetStore) Find(code string) (*PickupSlotTarget, bool) {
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

func (c *CachedPickupSlotTargetStore) Save(item *PickupSlotTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotTargetStore) List() []*PickupSlotTarget {
	return c.Inner.List()
}

func NewCachedPickupSlotTargetStore(inner PickupSlotTargetStore, ttl int, clockValue clock.Clock) PickupSlotTargetStore {
	return &CachedPickupSlotTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotTargetQuery selects pickup slot targets. Empty fields match all.
type PickupSlotTargetQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PickupSlotTargetQuery) Matches(item *PickupSlotTarget) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotTargetQuery) Apply(items []*PickupSlotTarget) []*PickupSlotTarget {
	matched := collections.Filter(items, func(candidate *PickupSlotTarget) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotTargets(store PickupSlotTargetStore, query *PickupSlotTargetQuery) []*PickupSlotTarget {
	return query.Apply(store.List())
}

// PickupSlotTargetView how screens and exports show a pickup slot target.
type PickupSlotTargetView struct {
	CodeText    string
	Name        string
	Currency    string
	UpdatedAt   string
	SKU         string
	StatusLabel string
}

func ToPickupSlotTargetView(item *PickupSlotTarget) *PickupSlotTargetView {
	return &PickupSlotTargetView{
		CodeText:    item.Code,
		Name:        item.Name,
		Currency:    item.Currency,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotTargetViews(items []*PickupSlotTarget) []*PickupSlotTargetView {
	views := []*PickupSlotTargetView{}
	for _, item := range items {
		views = append(views, ToPickupSlotTargetView(item))
	}
	return views
}

func SumPickupSlotTargetView(view *PickupSlotTargetView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedUpdatedAt), nil
}

// PickupSlotTargetDesk moves pickup slot targets through their life cycle and keeps a journal of what it did.
type PickupSlotTargetDesk struct {
	Store     PickupSlotTargetStore
	Validator *PickupSlotTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotTargetDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotTargetDesk) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot target %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotTargetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PickupSlotTargetDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot target %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotTargetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PickupSlotTargetDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotTargetDesk(store PickupSlotTargetStore, clockValue clock.Clock) *PickupSlotTargetDesk {
	return &PickupSlotTargetDesk{
		Store:     store,
		Validator: DefaultPickupSlotTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PickupSlotTargetBudgetFit counts how many amounts fit in a budget of 6524.0, in order.
func PickupSlotTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 6524.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePickupSlotTarget runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotTarget() int {
	policy := retry.DefaultPolicy("pickup-slot-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
