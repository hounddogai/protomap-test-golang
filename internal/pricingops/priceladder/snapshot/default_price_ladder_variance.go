package snapshot

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPriceLadderVarianceStatus where a default price ladder variance is in its life cycle.
type DefaultPriceLadderVarianceStatus string

const (
	DefaultPriceLadderVarianceStatusDraft     DefaultPriceLadderVarianceStatus = "draft"
	DefaultPriceLadderVarianceStatusPending   DefaultPriceLadderVarianceStatus = "pending"
	DefaultPriceLadderVarianceStatusActive    DefaultPriceLadderVarianceStatus = "active"
	DefaultPriceLadderVarianceStatusSuspended DefaultPriceLadderVarianceStatus = "suspended"
	DefaultPriceLadderVarianceStatusClosed    DefaultPriceLadderVarianceStatus = "closed"
)

// DefaultPriceLadderVariance is one default price ladder variance, with what the planners need to act on it.
type DefaultPriceLadderVariance struct {
	Code       string
	Label      string
	Threshold  float64
	ExpiresAt  int
	MarginRate float64
	Amount     float64
	PackSize   int
	ListPrice  float64
	Attempts   int
	Unit       string
	Status     DefaultPriceLadderVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPriceLadderVariance) IsTerminal() bool {
	switch d.Status {
	case DefaultPriceLadderVarianceStatusClosed:
		return true
	}
	return false
}

func (d *DefaultPriceLadderVariance) CanMoveTo(next DefaultPriceLadderVarianceStatus) bool {
	switch d.Status {
	case DefaultPriceLadderVarianceStatusDraft:
		return next == DefaultPriceLadderVarianceStatusActive || next == DefaultPriceLadderVarianceStatusSuspended
	case DefaultPriceLadderVarianceStatusPending:
		return next == DefaultPriceLadderVarianceStatusClosed
	case DefaultPriceLadderVarianceStatusActive:
		switch next {
		case DefaultPriceLadderVarianceStatusSuspended:
			return true
		}
		return false
	case DefaultPriceLadderVarianceStatusSuspended:
		switch next {
		case DefaultPriceLadderVarianceStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultPriceLadderVariance) MoveTo(next DefaultPriceLadderVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default price ladder variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPriceLadderVariance) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DefaultPriceLadderVariance) AdjustedVolume() float64 {
	return math.Round((d.ListPrice+d.Amount)*100) / 100
}

func (d *DefaultPriceLadderVariance) Copy() *DefaultPriceLadderVariance {
	return &DefaultPriceLadderVariance{
		Code:       d.Code,
		Label:      d.Label,
		Threshold:  d.Threshold,
		ExpiresAt:  d.ExpiresAt,
		MarginRate: d.MarginRate,
		Amount:     d.Amount,
		PackSize:   d.PackSize,
		ListPrice:  d.ListPrice,
		Attempts:   d.Attempts,
		Unit:       d.Unit,
		Status:     d.Status,
	}
}

func (d *DefaultPriceLadderVariance) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultPriceLadderVariance starts a default price ladder variance in status draft.
func NewDefaultPriceLadderVariance(code string, label string) *DefaultPriceLadderVariance {
	return &DefaultPriceLadderVariance{
		Code:       code,
		Label:      label,
		Threshold:  0.0,
		ExpiresAt:  0,
		MarginRate: 0.0,
		Amount:     0.0,
		PackSize:   0,
		ListPrice:  0.0,
		Attempts:   0,
		Unit:       "",
		Status:     DefaultPriceLadderVarianceStatusDraft,
	}
}

// DefaultPriceLadderVarianceRule is a rule a default price ladder variance must pass. Check returns its
// problems, or none.
type DefaultPriceLadderVarianceRule interface {
	Check(item *DefaultPriceLadderVariance) []string
}

type DefaultPriceLadderVarianceAllowedLabelRule struct {
	Allowed []string
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceAllowedLabelRule)(nil)

func (d *DefaultPriceLadderVarianceAllowedLabelRule) Check(item *DefaultPriceLadderVariance) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type DefaultPriceLadderVarianceAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceAmountRangeRule)(nil)

func (d *DefaultPriceLadderVarianceAmountRangeRule) Check(item *DefaultPriceLadderVariance) []string {
	value := item.Amount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultPriceLadderVarianceCodePrefixRule struct {
	Prefix string
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceCodePrefixRule)(nil)

func (d *DefaultPriceLadderVarianceCodePrefixRule) Check(item *DefaultPriceLadderVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultPriceLadderVarianceExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceExpiresAtRangeRule)(nil)

func (d *DefaultPriceLadderVarianceExpiresAtRangeRule) Check(item *DefaultPriceLadderVariance) []string {
	value := item.ExpiresAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultPriceLadderVarianceCodeLengthRule struct {
	MaxLength int
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceCodeLengthRule)(nil)

func (d *DefaultPriceLadderVarianceCodeLengthRule) Check(item *DefaultPriceLadderVariance) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPriceLadderVarianceMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultPriceLadderVarianceRule = (*DefaultPriceLadderVarianceMarginRateRangeRule)(nil)

func (d *DefaultPriceLadderVarianceMarginRateRangeRule) Check(item *DefaultPriceLadderVariance) []string {
	value := item.MarginRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultPriceLadderVarianceValidator runs every rule of a default price ladder variance.
type DefaultPriceLadderVarianceValidator struct {
	Rules []DefaultPriceLadderVarianceRule
}

func (d *DefaultPriceLadderVarianceValidator) Validate(item *DefaultPriceLadderVariance) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultPriceLadderVarianceValidator) RequireValid(item *DefaultPriceLadderVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPriceLadderVarianceValidator) ValidateAll(items []*DefaultPriceLadderVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPriceLadderVarianceValidator() *DefaultPriceLadderVarianceValidator {
	return &DefaultPriceLadderVarianceValidator{
		Rules: []DefaultPriceLadderVarianceRule{
			&DefaultPriceLadderVarianceAllowedLabelRule{Allowed: []string{"scheduled", "weighted", "legacy"}},
			&DefaultPriceLadderVarianceAmountRangeRule{Min: 2.7, Max: 3406.6},
			&DefaultPriceLadderVarianceCodePrefixRule{Prefix: "ACM"},
			&DefaultPriceLadderVarianceExpiresAtRangeRule{Min: 32, Max: 120},
			&DefaultPriceLadderVarianceCodeLengthRule{MaxLength: 64},
			&DefaultPriceLadderVarianceMarginRateRangeRule{Min: 5.0, Max: 3076.4},
		},
	}
}

// DefaultPriceLadderVarianceStore keeps default price ladder variances by code.
type DefaultPriceLadderVarianceStore interface {
	Find(code string) (*DefaultPriceLadderVariance, bool)
	Save(item *DefaultPriceLadderVariance)
	Remove(code string) bool
	List() []*DefaultPriceLadderVariance
}

// MemoryDefaultPriceLadderVarianceStore keeps records in memory, in the order they were first saved.
type MemoryDefaultPriceLadderVarianceStore struct {
	Items map[string]*DefaultPriceLadderVariance
	Order []string
}

var _ DefaultPriceLadderVarianceStore = (*MemoryDefaultPriceLadderVarianceStore)(nil)

func (m *MemoryDefaultPriceLadderVarianceStore) Find(code string) (*DefaultPriceLadderVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultPriceLadderVarianceStore) Save(item *DefaultPriceLadderVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultPriceLadderVarianceStore) Remove(code string) bool {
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

func (m *MemoryDefaultPriceLadderVarianceStore) List() []*DefaultPriceLadderVariance {
	out := []*DefaultPriceLadderVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultPriceLadderVarianceStore() DefaultPriceLadderVarianceStore {
	return &MemoryDefaultPriceLadderVarianceStore{
		Items: map[string]*DefaultPriceLadderVariance{},
		Order: []string{},
	}
}

// CachedDefaultPriceLadderVarianceStore serves reads from a short-lived cache in front of another store.
type CachedDefaultPriceLadderVarianceStore struct {
	Inner  DefaultPriceLadderVarianceStore
	Cache  *cache.TTLCache[*DefaultPriceLadderVariance]
	Hits   int
	Misses int
}

var _ DefaultPriceLadderVarianceStore = (*CachedDefaultPriceLadderVarianceStore)(nil)

func (c *CachedDefaultPriceLadderVarianceStore) Find(code string) (*DefaultPriceLadderVariance, bool) {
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

func (c *CachedDefaultPriceLadderVarianceStore) Save(item *DefaultPriceLadderVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultPriceLadderVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultPriceLadderVarianceStore) List() []*DefaultPriceLadderVariance {
	return c.Inner.List()
}

func NewCachedDefaultPriceLadderVarianceStore(inner DefaultPriceLadderVarianceStore, ttl int, clockValue clock.Clock) DefaultPriceLadderVarianceStore {
	return &CachedDefaultPriceLadderVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultPriceLadderVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultPriceLadderVarianceQuery selects default price ladder variances. Empty fields match all.
type DefaultPriceLadderVarianceQuery struct {
	Unit        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (d *DefaultPriceLadderVarianceQuery) Matches(item *DefaultPriceLadderVariance) bool {
	if d.Unit != "" && text.Normalize(item.Unit) != text.Normalize(d.Unit) {
		return false
	}
	if item.PackSize < d.MinPackSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultPriceLadderVarianceQuery) Apply(items []*DefaultPriceLadderVariance) []*DefaultPriceLadderVariance {
	matched := collections.Filter(items, func(candidate *DefaultPriceLadderVariance) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultPriceLadderVariances(store DefaultPriceLadderVarianceStore, query *DefaultPriceLadderVarianceQuery) []*DefaultPriceLadderVariance {
	return query.Apply(store.List())
}

// DefaultPriceLadderVarianceReport totals of default price ladder variances by unit.
type DefaultPriceLadderVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultPriceLadderVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultPriceLadderVarianceReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"unit", "count", "total", "share"})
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

func BuildDefaultPriceLadderVarianceReport(title string, items []*DefaultPriceLadderVariance, clockValue clock.Clock) *DefaultPriceLadderVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &DefaultPriceLadderVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultPriceLadderVarianceManager moves default price ladder variances through their life cycle and keeps a
// journal of what it did.
type DefaultPriceLadderVarianceManager struct {
	Store     DefaultPriceLadderVarianceStore
	Validator *DefaultPriceLadderVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultPriceLadderVarianceManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultPriceLadderVarianceManager) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default price ladder variance %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultPriceLadderVarianceStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultPriceLadderVarianceManager) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default price ladder variance %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultPriceLadderVarianceStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultPriceLadderVarianceManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewDefaultPriceLadderVarianceManager(store DefaultPriceLadderVarianceStore, clockValue clock.Clock) *DefaultPriceLadderVarianceManager {
	return &DefaultPriceLadderVarianceManager{
		Store:     store,
		Validator: DefaultDefaultPriceLadderVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDefaultPriceLadderVariance names the band a default price ladder variance score falls in.
func ClassifyDefaultPriceLadderVariance(score float64) string {
	if score < 3.0 {
		return "critical"
	}
	if score < 81.7 {
		return "elevated"
	}
	return "watch"
}

func DefaultPriceLadderVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeDefaultPriceLadderVariance runs the default retry policy against a probe that succeeds late.
func ProbeDefaultPriceLadderVariance() int {
	policy := retry.DefaultPolicy("default-price-ladder-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
