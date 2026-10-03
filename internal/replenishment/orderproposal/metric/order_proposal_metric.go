// Package metric holds the order proposal metric records of replenishment's order proposal work, and the
// rules, stores, and calculations around them.
package metric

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

// OrderProposalMetricStatus where a order proposal metric is in its life cycle.
type OrderProposalMetricStatus string

const (
	OrderProposalMetricStatusCreated   OrderProposalMetricStatus = "created"
	OrderProposalMetricStatusValidated OrderProposalMetricStatus = "validated"
	OrderProposalMetricStatusPublished OrderProposalMetricStatus = "published"
	OrderProposalMetricStatusRetired   OrderProposalMetricStatus = "retired"
)

// OrderProposalMetric is the record of a order proposal metric and its current status.
type OrderProposalMetric struct {
	Code         string
	Label        string
	TaxCode      string
	Channel      string
	Ceiling      float64
	ListPrice    float64
	Brand        string
	ReorderPoint int
	Retries      int
	Phone        string
	Status       OrderProposalMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalMetric) IsTerminal() bool {
	switch o.Status {
	case OrderProposalMetricStatusRetired:
		return true
	}
	return false
}

func (o *OrderProposalMetric) CanMoveTo(next OrderProposalMetricStatus) bool {
	switch o.Status {
	case OrderProposalMetricStatusCreated:
		return next == OrderProposalMetricStatusValidated || next == OrderProposalMetricStatusRetired
	case OrderProposalMetricStatusValidated:
		switch next {
		case OrderProposalMetricStatusRetired:
			return true
		}
		return false
	case OrderProposalMetricStatusPublished:
		return next == OrderProposalMetricStatusRetired
	}
	return false
}

func (o *OrderProposalMetric) MoveTo(next OrderProposalMetricStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal metric %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalMetric) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Label)
}

func (o *OrderProposalMetric) NetExposure() float64 {
	return math.Round(float64(o.ReorderPoint)*o.ListPrice*100) / 100
}

func (o *OrderProposalMetric) Copy() *OrderProposalMetric {
	return &OrderProposalMetric{
		Code:         o.Code,
		Label:        o.Label,
		TaxCode:      o.TaxCode,
		Channel:      o.Channel,
		Ceiling:      o.Ceiling,
		ListPrice:    o.ListPrice,
		Brand:        o.Brand,
		ReorderPoint: o.ReorderPoint,
		Retries:      o.Retries,
		Phone:        o.Phone,
		Status:       o.Status,
	}
}

func (o *OrderProposalMetric) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOrderProposalMetric starts a order proposal metric in status created.
func NewOrderProposalMetric(code string, label string) *OrderProposalMetric {
	return &OrderProposalMetric{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		Channel:      "",
		Ceiling:      0.0,
		ListPrice:    0.0,
		Brand:        "",
		ReorderPoint: 0,
		Retries:      0,
		Phone:        "",
		Status:       OrderProposalMetricStatusCreated,
	}
}

// OrderProposalMetricRule is a rule a order proposal metric must pass. Check returns its problems, or none.
type OrderProposalMetricRule interface {
	Check(item *OrderProposalMetric) []string
}

type OrderProposalMetricRequiredLabelRule struct {
	Message string
}

var _ OrderProposalMetricRule = (*OrderProposalMetricRequiredLabelRule)(nil)

func (o *OrderProposalMetricRequiredLabelRule) Check(item *OrderProposalMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalMetricChannelLengthRule struct {
	MaxLength int
}

var _ OrderProposalMetricRule = (*OrderProposalMetricChannelLengthRule)(nil)

func (o *OrderProposalMetricChannelLengthRule) Check(item *OrderProposalMetric) []string {
	size := len(item.Channel)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalMetricRequiredChannelRule struct {
	Message string
}

var _ OrderProposalMetricRule = (*OrderProposalMetricRequiredChannelRule)(nil)

func (o *OrderProposalMetricRequiredChannelRule) Check(item *OrderProposalMetric) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalMetricCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalMetricRule = (*OrderProposalMetricCodeLengthRule)(nil)

func (o *OrderProposalMetricCodeLengthRule) Check(item *OrderProposalMetric) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalMetricCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalMetricRule = (*OrderProposalMetricCeilingRangeRule)(nil)

func (o *OrderProposalMetricCeilingRangeRule) Check(item *OrderProposalMetric) []string {
	value := item.Ceiling
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalMetricTaxCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalMetricRule = (*OrderProposalMetricTaxCodeLengthRule)(nil)

func (o *OrderProposalMetricTaxCodeLengthRule) Check(item *OrderProposalMetric) []string {
	size := len(item.TaxCode)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OrderProposalMetricValidator runs every rule of a order proposal metric.
type OrderProposalMetricValidator struct {
	Rules []OrderProposalMetricRule
}

func (o *OrderProposalMetricValidator) Validate(item *OrderProposalMetric) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OrderProposalMetricValidator) RequireValid(item *OrderProposalMetric) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalMetricValidator) ValidateAll(items []*OrderProposalMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalMetricValidator() *OrderProposalMetricValidator {
	return &OrderProposalMetricValidator{
		Rules: []OrderProposalMetricRule{
			&OrderProposalMetricRequiredLabelRule{Message: "order proposal metric needs this field"},
			&OrderProposalMetricChannelLengthRule{MaxLength: 120},
			&OrderProposalMetricRequiredChannelRule{Message: "order proposal metric needs this field"},
			&OrderProposalMetricCodeLengthRule{MaxLength: 64},
			&OrderProposalMetricCeilingRangeRule{Min: 4.9, Max: 3712.1},
			&OrderProposalMetricTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// OrderProposalMetricStore keeps order proposal metrics by code.
type OrderProposalMetricStore interface {
	Find(code string) (*OrderProposalMetric, bool)
	Save(item *OrderProposalMetric)
	Remove(code string) bool
	List() []*OrderProposalMetric
}

// MemoryOrderProposalMetricStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalMetricStore struct {
	Items map[string]*OrderProposalMetric
	Order []string
}

var _ OrderProposalMetricStore = (*MemoryOrderProposalMetricStore)(nil)

func (m *MemoryOrderProposalMetricStore) Find(code string) (*OrderProposalMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalMetricStore) Save(item *OrderProposalMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalMetricStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalMetricStore) List() []*OrderProposalMetric {
	out := []*OrderProposalMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalMetricStore() OrderProposalMetricStore {
	return &MemoryOrderProposalMetricStore{Items: map[string]*OrderProposalMetric{}, Order: []string{}}
}

// CachedOrderProposalMetricStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalMetricStore struct {
	Inner  OrderProposalMetricStore
	Cache  *cache.TTLCache[*OrderProposalMetric]
	Hits   int
	Misses int
}

var _ OrderProposalMetricStore = (*CachedOrderProposalMetricStore)(nil)

func (c *CachedOrderProposalMetricStore) Find(code string) (*OrderProposalMetric, bool) {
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

func (c *CachedOrderProposalMetricStore) Save(item *OrderProposalMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalMetricStore) List() []*OrderProposalMetric {
	return c.Inner.List()
}

func NewCachedOrderProposalMetricStore(inner OrderProposalMetricStore, ttl int, clockValue clock.Clock) OrderProposalMetricStore {
	return &CachedOrderProposalMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalMetricQuery selects order proposal metrics. Empty fields match all.
type OrderProposalMetricQuery struct {
	Channel    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (o *OrderProposalMetricQuery) Matches(item *OrderProposalMetric) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.Retries < o.MinRetries {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalMetricQuery) Apply(items []*OrderProposalMetric) []*OrderProposalMetric {
	matched := collections.Filter(items, func(candidate *OrderProposalMetric) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalMetrics(store OrderProposalMetricStore, query *OrderProposalMetricQuery) []*OrderProposalMetric {
	return query.Apply(store.List())
}

// NormalizeOrderProposalMetricCode puts a order proposal metric code in its canonical OPM- form.
func NormalizeOrderProposalMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPM-") {
		return clean
	}
	return fmt.Sprintf("OPM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OrderProposalMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OrderProposalMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeOrderProposalMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
