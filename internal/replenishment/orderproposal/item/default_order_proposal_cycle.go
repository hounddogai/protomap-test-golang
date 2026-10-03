package item

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultOrderProposalCycleStatus where a default order proposal cycle is in its life cycle.
type DefaultOrderProposalCycleStatus string

const (
	DefaultOrderProposalCycleStatusDraft     DefaultOrderProposalCycleStatus = "draft"
	DefaultOrderProposalCycleStatusPending   DefaultOrderProposalCycleStatus = "pending"
	DefaultOrderProposalCycleStatusActive    DefaultOrderProposalCycleStatus = "active"
	DefaultOrderProposalCycleStatusSuspended DefaultOrderProposalCycleStatus = "suspended"
	DefaultOrderProposalCycleStatusClosed    DefaultOrderProposalCycleStatus = "closed"
)

// DefaultOrderProposalCycle is a default order proposal cycle. Its code is unique within a tenant.
type DefaultOrderProposalCycle struct {
	Code      string
	Name      string
	Channel   string
	BatchSize int
	PromoCode string
	Segment   string
	Quantity  int
	Status    DefaultOrderProposalCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultOrderProposalCycle) IsTerminal() bool {
	switch d.Status {
	case DefaultOrderProposalCycleStatusClosed:
		return true
	}
	return false
}

func (d *DefaultOrderProposalCycle) CanMoveTo(next DefaultOrderProposalCycleStatus) bool {
	switch d.Status {
	case DefaultOrderProposalCycleStatusDraft:
		switch next {
		case DefaultOrderProposalCycleStatusPending, DefaultOrderProposalCycleStatusClosed:
			return true
		}
		return false
	case DefaultOrderProposalCycleStatusPending:
		return next == DefaultOrderProposalCycleStatusActive || next == DefaultOrderProposalCycleStatusSuspended
	case DefaultOrderProposalCycleStatusActive:
		switch next {
		case DefaultOrderProposalCycleStatusSuspended:
			return true
		}
		return false
	case DefaultOrderProposalCycleStatusSuspended:
		return next == DefaultOrderProposalCycleStatusClosed
	}
	return false
}

func (d *DefaultOrderProposalCycle) MoveTo(next DefaultOrderProposalCycleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default order proposal cycle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultOrderProposalCycle) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultOrderProposalCycle) WeightedExposure() float64 {
	return math.Round(float64(d.BatchSize)*float64(d.Quantity)*100) / 100
}

func (d *DefaultOrderProposalCycle) Copy() *DefaultOrderProposalCycle {
	return &DefaultOrderProposalCycle{
		Code:      d.Code,
		Name:      d.Name,
		Channel:   d.Channel,
		BatchSize: d.BatchSize,
		PromoCode: d.PromoCode,
		Segment:   d.Segment,
		Quantity:  d.Quantity,
		Status:    d.Status,
	}
}

func (d *DefaultOrderProposalCycle) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultOrderProposalCycle starts a default order proposal cycle in status draft.
func NewDefaultOrderProposalCycle(code string, name string) *DefaultOrderProposalCycle {
	return &DefaultOrderProposalCycle{
		Code:      code,
		Name:      name,
		Channel:   "",
		BatchSize: 0,
		PromoCode: "",
		Segment:   "",
		Quantity:  0,
		Status:    DefaultOrderProposalCycleStatusDraft,
	}
}

// DefaultOrderProposalCycleRule is a rule a default order proposal cycle must pass. Check returns its
// problems, or none.
type DefaultOrderProposalCycleRule interface {
	Check(itemValue *DefaultOrderProposalCycle) []string
}

type DefaultOrderProposalCycleCodeLengthRule struct {
	MaxLength int
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCycleCodeLengthRule)(nil)

func (d *DefaultOrderProposalCycleCodeLengthRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	size := len(itemValue.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOrderProposalCycleNameLengthRule struct {
	MaxLength int
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCycleNameLengthRule)(nil)

func (d *DefaultOrderProposalCycleNameLengthRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	size := len(itemValue.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOrderProposalCyclePromoCodeLengthRule struct {
	MaxLength int
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCyclePromoCodeLengthRule)(nil)

func (d *DefaultOrderProposalCyclePromoCodeLengthRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	size := len(itemValue.PromoCode)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOrderProposalCycleChannelLengthRule struct {
	MaxLength int
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCycleChannelLengthRule)(nil)

func (d *DefaultOrderProposalCycleChannelLengthRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	size := len(itemValue.Channel)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOrderProposalCycleQuantityRangeRule struct {
	Min int
	Max int
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCycleQuantityRangeRule)(nil)

func (d *DefaultOrderProposalCycleQuantityRangeRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	value := itemValue.Quantity
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultOrderProposalCycleRequiredPromoCodeRule struct {
	Message string
}

var _ DefaultOrderProposalCycleRule = (*DefaultOrderProposalCycleRequiredPromoCodeRule)(nil)

func (d *DefaultOrderProposalCycleRequiredPromoCodeRule) Check(itemValue *DefaultOrderProposalCycle) []string {
	if strings.TrimSpace(itemValue.PromoCode) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultOrderProposalCycleValidator runs every rule of a default order proposal cycle.
type DefaultOrderProposalCycleValidator struct {
	Rules []DefaultOrderProposalCycleRule
}

func (d *DefaultOrderProposalCycleValidator) Validate(itemValue *DefaultOrderProposalCycle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (d *DefaultOrderProposalCycleValidator) RequireValid(itemValue *DefaultOrderProposalCycle) error {
	problems := d.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultOrderProposalCycleValidator) ValidateAll(items []*DefaultOrderProposalCycle) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := d.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultDefaultOrderProposalCycleValidator() *DefaultOrderProposalCycleValidator {
	return &DefaultOrderProposalCycleValidator{
		Rules: []DefaultOrderProposalCycleRule{
			&DefaultOrderProposalCycleCodeLengthRule{MaxLength: 64},
			&DefaultOrderProposalCycleNameLengthRule{MaxLength: 32},
			&DefaultOrderProposalCyclePromoCodeLengthRule{MaxLength: 1000},
			&DefaultOrderProposalCycleChannelLengthRule{MaxLength: 64},
			&DefaultOrderProposalCycleQuantityRangeRule{Min: 120, Max: 120},
			&DefaultOrderProposalCycleRequiredPromoCodeRule{
				Message: "default order proposal cycle needs a value",
			},
		},
	}
}

// DefaultOrderProposalCycleStore keeps default order proposal cycles by code.
type DefaultOrderProposalCycleStore interface {
	Find(code string) (*DefaultOrderProposalCycle, bool)
	Save(itemValue *DefaultOrderProposalCycle)
	Remove(code string) bool
	List() []*DefaultOrderProposalCycle
}

// MemoryDefaultOrderProposalCycleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultOrderProposalCycleStore struct {
	Items map[string]*DefaultOrderProposalCycle
	Order []string
}

var _ DefaultOrderProposalCycleStore = (*MemoryDefaultOrderProposalCycleStore)(nil)

func (m *MemoryDefaultOrderProposalCycleStore) Find(code string) (*DefaultOrderProposalCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultOrderProposalCycleStore) Save(itemValue *DefaultOrderProposalCycle) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryDefaultOrderProposalCycleStore) Remove(code string) bool {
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

func (m *MemoryDefaultOrderProposalCycleStore) List() []*DefaultOrderProposalCycle {
	out := []*DefaultOrderProposalCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultOrderProposalCycleStore() DefaultOrderProposalCycleStore {
	return &MemoryDefaultOrderProposalCycleStore{
		Items: map[string]*DefaultOrderProposalCycle{},
		Order: []string{},
	}
}

// CachedDefaultOrderProposalCycleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultOrderProposalCycleStore struct {
	Inner  DefaultOrderProposalCycleStore
	Cache  *cache.TTLCache[*DefaultOrderProposalCycle]
	Hits   int
	Misses int
}

var _ DefaultOrderProposalCycleStore = (*CachedDefaultOrderProposalCycleStore)(nil)

func (c *CachedDefaultOrderProposalCycleStore) Find(code string) (*DefaultOrderProposalCycle, bool) {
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

func (c *CachedDefaultOrderProposalCycleStore) Save(itemValue *DefaultOrderProposalCycle) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedDefaultOrderProposalCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultOrderProposalCycleStore) List() []*DefaultOrderProposalCycle {
	return c.Inner.List()
}

func NewCachedDefaultOrderProposalCycleStore(inner DefaultOrderProposalCycleStore, ttl int, clockValue clock.Clock) DefaultOrderProposalCycleStore {
	return &CachedDefaultOrderProposalCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultOrderProposalCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultOrderProposalCycleQuery selects default order proposal cycles. Empty fields match all.
type DefaultOrderProposalCycleQuery struct {
	Channel     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (d *DefaultOrderProposalCycleQuery) Matches(itemValue *DefaultOrderProposalCycle) bool {
	if d.Channel != "" && text.Normalize(itemValue.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if itemValue.Quantity < d.MinQuantity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (d *DefaultOrderProposalCycleQuery) Apply(items []*DefaultOrderProposalCycle) []*DefaultOrderProposalCycle {
	matched := collections.Filter(items, func(candidate *DefaultOrderProposalCycle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultOrderProposalCycles(store DefaultOrderProposalCycleStore, query *DefaultOrderProposalCycleQuery) []*DefaultOrderProposalCycle {
	return query.Apply(store.List())
}

// DefaultOrderProposalCycleReport totals of default order proposal cycles by channel.
type DefaultOrderProposalCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultOrderProposalCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultOrderProposalCycleReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultOrderProposalCycleReport(title string, items []*DefaultOrderProposalCycle, clockValue clock.Clock) *DefaultOrderProposalCycleReport {
	groups := collections.GroupBy(items, func(entry *DefaultOrderProposalCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultOrderProposalCycle) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultOrderProposalCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultOrderProposalCycleService moves default order proposal cycles through their life cycle and keeps a
// journal of what it did.
type DefaultOrderProposalCycleService struct {
	Store     DefaultOrderProposalCycleStore
	Validator *DefaultOrderProposalCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultOrderProposalCycleService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultOrderProposalCycleService) Advance(code string) error {
	itemValue, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default order proposal cycle %v not found", code)
	}
	if err := d.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(DefaultOrderProposalCycleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(itemValue)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultOrderProposalCycleService) Finish(code string, reason string) error {
	itemValue, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default order proposal cycle %v not found", code)
	}
	if itemValue.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(DefaultOrderProposalCycleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(itemValue)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultOrderProposalCycleService) Audit(cutoff int) int {
	changed := 0
	for _, itemValue := range d.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultOrderProposalCycleService(store DefaultOrderProposalCycleStore, clockValue clock.Clock) *DefaultOrderProposalCycleService {
	return &DefaultOrderProposalCycleService{
		Store:     store,
		Validator: DefaultDefaultOrderProposalCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeDefaultOrderProposalCycle runs the default retry policy against a probe that succeeds late.
func ProbeDefaultOrderProposalCycle() int {
	policy := retry.DefaultPolicy("default-order-proposal-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DefaultOrderProposalCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// DefaultOrderProposalCycleBudgetFit counts how many amounts fit in a budget of 79426.0, in order.
func DefaultOrderProposalCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 79426.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DefaultOrderProposalCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
