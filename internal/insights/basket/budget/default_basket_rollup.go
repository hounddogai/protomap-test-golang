package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultBasketRollupStatus where a default basket rollup is in its life cycle.
type DefaultBasketRollupStatus string

const (
	DefaultBasketRollupStatusProposed  DefaultBasketRollupStatus = "proposed"
	DefaultBasketRollupStatusApproved  DefaultBasketRollupStatus = "approved"
	DefaultBasketRollupStatusRejected  DefaultBasketRollupStatus = "rejected"
	DefaultBasketRollupStatusWithdrawn DefaultBasketRollupStatus = "withdrawn"
)

// DefaultBasketRollup is a default basket rollup. Its code is unique within a tenant.
type DefaultBasketRollup struct {
	Code         string
	Label        string
	SKU          string
	ListPrice    float64
	Channel      string
	LeadTimeDays int
	CreatedAt    int
	Status       DefaultBasketRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultBasketRollup) IsTerminal() bool {
	switch d.Status {
	case DefaultBasketRollupStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultBasketRollup) CanMoveTo(next DefaultBasketRollupStatus) bool {
	switch d.Status {
	case DefaultBasketRollupStatusProposed:
		return next == DefaultBasketRollupStatusApproved || next == DefaultBasketRollupStatusRejected
	case DefaultBasketRollupStatusApproved:
		switch next {
		case DefaultBasketRollupStatusRejected, DefaultBasketRollupStatusWithdrawn:
			return true
		}
		return false
	case DefaultBasketRollupStatusRejected:
		return next == DefaultBasketRollupStatusWithdrawn
	}
	return false
}

func (d *DefaultBasketRollup) MoveTo(next DefaultBasketRollupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default basket rollup %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultBasketRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default basket rollup", d.Code)
}

func (d *DefaultBasketRollup) WeightedLoad() float64 {
	return math.Round((float64(d.CreatedAt)-d.ListPrice)*100) / 100
}

func (d *DefaultBasketRollup) Copy() *DefaultBasketRollup {
	return &DefaultBasketRollup{
		Code:         d.Code,
		Label:        d.Label,
		SKU:          d.SKU,
		ListPrice:    d.ListPrice,
		Channel:      d.Channel,
		LeadTimeDays: d.LeadTimeDays,
		CreatedAt:    d.CreatedAt,
		Status:       d.Status,
	}
}

func (d *DefaultBasketRollup) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultBasketRollup starts a default basket rollup in status proposed.
func NewDefaultBasketRollup(code string, label string) *DefaultBasketRollup {
	return &DefaultBasketRollup{
		Code:         code,
		Label:        label,
		SKU:          "",
		ListPrice:    0.0,
		Channel:      "",
		LeadTimeDays: 0,
		CreatedAt:    0,
		Status:       DefaultBasketRollupStatusProposed,
	}
}

// DefaultBasketRollupRule is a rule a default basket rollup must pass. Check returns its problems, or none.
type DefaultBasketRollupRule interface {
	Check(item *DefaultBasketRollup) []string
}

type DefaultBasketRollupAllowedSKURule struct {
	Allowed []string
}

var _ DefaultBasketRollupRule = (*DefaultBasketRollupAllowedSKURule)(nil)

func (d *DefaultBasketRollupAllowedSKURule) Check(item *DefaultBasketRollup) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is out of range", item.SKU)}
	}
	return []string{}
}

type DefaultBasketRollupSKULengthRule struct {
	MaxLength int
}

var _ DefaultBasketRollupRule = (*DefaultBasketRollupSKULengthRule)(nil)

func (d *DefaultBasketRollupSKULengthRule) Check(item *DefaultBasketRollup) []string {
	size := len(item.SKU)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultBasketRollupRequiredLabelRule struct {
	Message string
}

var _ DefaultBasketRollupRule = (*DefaultBasketRollupRequiredLabelRule)(nil)

func (d *DefaultBasketRollupRequiredLabelRule) Check(item *DefaultBasketRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultBasketRollupValidator runs every rule of a default basket rollup.
type DefaultBasketRollupValidator struct {
	Rules []DefaultBasketRollupRule
}

func (d *DefaultBasketRollupValidator) Validate(item *DefaultBasketRollup) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultBasketRollupValidator) RequireValid(item *DefaultBasketRollup) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultBasketRollupValidator) ValidateAll(items []*DefaultBasketRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultBasketRollupValidator() *DefaultBasketRollupValidator {
	return &DefaultBasketRollupValidator{
		Rules: []DefaultBasketRollupRule{
			&DefaultBasketRollupAllowedSKURule{Allowed: []string{"batched", "tiered", "default"}},
			&DefaultBasketRollupSKULengthRule{MaxLength: 3600},
			&DefaultBasketRollupRequiredLabelRule{Message: "default basket rollup needs a value"},
		},
	}
}

// DefaultBasketRollupStore keeps default basket rollups by code.
type DefaultBasketRollupStore interface {
	Find(code string) (*DefaultBasketRollup, bool)
	Save(item *DefaultBasketRollup)
	Remove(code string) bool
	List() []*DefaultBasketRollup
}

// MemoryDefaultBasketRollupStore keeps records in memory, in the order they were first saved.
type MemoryDefaultBasketRollupStore struct {
	Items map[string]*DefaultBasketRollup
	Order []string
}

var _ DefaultBasketRollupStore = (*MemoryDefaultBasketRollupStore)(nil)

func (m *MemoryDefaultBasketRollupStore) Find(code string) (*DefaultBasketRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultBasketRollupStore) Save(item *DefaultBasketRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultBasketRollupStore) Remove(code string) bool {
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

func (m *MemoryDefaultBasketRollupStore) List() []*DefaultBasketRollup {
	out := []*DefaultBasketRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultBasketRollupStore() DefaultBasketRollupStore {
	return &MemoryDefaultBasketRollupStore{Items: map[string]*DefaultBasketRollup{}, Order: []string{}}
}

// CachedDefaultBasketRollupStore serves reads from a short-lived cache in front of another store.
type CachedDefaultBasketRollupStore struct {
	Inner  DefaultBasketRollupStore
	Cache  *cache.TTLCache[*DefaultBasketRollup]
	Hits   int
	Misses int
}

var _ DefaultBasketRollupStore = (*CachedDefaultBasketRollupStore)(nil)

func (c *CachedDefaultBasketRollupStore) Find(code string) (*DefaultBasketRollup, bool) {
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

func (c *CachedDefaultBasketRollupStore) Save(item *DefaultBasketRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultBasketRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultBasketRollupStore) List() []*DefaultBasketRollup {
	return c.Inner.List()
}

func NewCachedDefaultBasketRollupStore(inner DefaultBasketRollupStore, ttl int, clockValue clock.Clock) DefaultBasketRollupStore {
	return &CachedDefaultBasketRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultBasketRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultBasketRollupQuery selects default basket rollups. Empty fields match all.
type DefaultBasketRollupQuery struct {
	Channel         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DefaultBasketRollupQuery) Matches(item *DefaultBasketRollup) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultBasketRollupQuery) Apply(items []*DefaultBasketRollup) []*DefaultBasketRollup {
	matched := collections.Filter(items, func(candidate *DefaultBasketRollup) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultBasketRollups(store DefaultBasketRollupStore, query *DefaultBasketRollupQuery) []*DefaultBasketRollup {
	return query.Apply(store.List())
}

// DefaultBasketRollupCoordinator moves default basket rollups through their life cycle and keeps a journal of
// what it did.
type DefaultBasketRollupCoordinator struct {
	Store     DefaultBasketRollupStore
	Validator *DefaultBasketRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultBasketRollupCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultBasketRollupCoordinator) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default basket rollup %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultBasketRollupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DefaultBasketRollupCoordinator) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default basket rollup %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultBasketRollupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DefaultBasketRollupCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultBasketRollupCoordinator(store DefaultBasketRollupStore, clockValue clock.Clock) *DefaultBasketRollupCoordinator {
	return &DefaultBasketRollupCoordinator{
		Store:     store,
		Validator: DefaultDefaultBasketRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeDefaultBasketRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDefaultBasketRollup names the band a default basket rollup score falls in.
func ClassifyDefaultBasketRollup(score float64) string {
	if score < 61.7 {
		return "low"
	}
	if score < 71.5 {
		return "minimal"
	}
	if score < 93.0 {
		return "medium"
	}
	return "high"
}

// NormalizeDefaultBasketRollupCode puts a default basket rollup code in its canonical DBR- form.
func NormalizeDefaultBasketRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DBR-") {
		return clean
	}
	return fmt.Sprintf("DBR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeDefaultBasketRollup runs the default retry policy against a probe that succeeds late.
func ProbeDefaultBasketRollup() int {
	policy := retry.DefaultPolicy("default-basket-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
