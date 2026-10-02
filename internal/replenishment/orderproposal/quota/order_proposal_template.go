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

// OrderProposalTemplateStatus where a order proposal template is in its life cycle.
type OrderProposalTemplateStatus string

const (
	OrderProposalTemplateStatusIdle     OrderProposalTemplateStatus = "idle"
	OrderProposalTemplateStatusWarming  OrderProposalTemplateStatus = "warming"
	OrderProposalTemplateStatusReady    OrderProposalTemplateStatus = "ready"
	OrderProposalTemplateStatusDraining OrderProposalTemplateStatus = "draining"
	OrderProposalTemplateStatusStopped  OrderProposalTemplateStatus = "stopped"
)

// OrderProposalTemplate is the record of a order proposal template and its current status.
type OrderProposalTemplate struct {
	Code         string
	Title        string
	LeadTimeDays int
	ExpiresAt    int
	CreatedAt    int
	EndsAt       int
	DiscountRate float64
	Locale       string
	Status       OrderProposalTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalTemplate) IsTerminal() bool {
	switch o.Status {
	case OrderProposalTemplateStatusStopped:
		return true
	}
	return false
}

func (o *OrderProposalTemplate) CanMoveTo(next OrderProposalTemplateStatus) bool {
	switch o.Status {
	case OrderProposalTemplateStatusIdle:
		return next == OrderProposalTemplateStatusStopped
	case OrderProposalTemplateStatusWarming:
		switch next {
		case OrderProposalTemplateStatusReady:
			return true
		}
		return false
	case OrderProposalTemplateStatusReady:
		return next == OrderProposalTemplateStatusStopped
	case OrderProposalTemplateStatusDraining:
		switch next {
		case OrderProposalTemplateStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalTemplate) MoveTo(next OrderProposalTemplateStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal template %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (o *OrderProposalTemplate) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OrderProposalTemplate) NetTotal() float64 {
	return math.Round((o.DiscountRate-float64(o.EndsAt))*100) / 100
}

func (o *OrderProposalTemplate) Copy() *OrderProposalTemplate {
	return &OrderProposalTemplate{
		Code:         o.Code,
		Title:        o.Title,
		LeadTimeDays: o.LeadTimeDays,
		ExpiresAt:    o.ExpiresAt,
		CreatedAt:    o.CreatedAt,
		EndsAt:       o.EndsAt,
		DiscountRate: o.DiscountRate,
		Locale:       o.Locale,
		Status:       o.Status,
	}
}

func (o *OrderProposalTemplate) GroupKey() string {
	return text.Normalize(o.Locale)
}

// NewOrderProposalTemplate starts a order proposal template in status idle.
func NewOrderProposalTemplate(code string, title string) *OrderProposalTemplate {
	return &OrderProposalTemplate{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		ExpiresAt:    0,
		CreatedAt:    0,
		EndsAt:       0,
		DiscountRate: 0.0,
		Locale:       "",
		Status:       OrderProposalTemplateStatusIdle,
	}
}

// OrderProposalTemplateRule is a rule a order proposal template must pass. Check returns its problems, or
// none.
type OrderProposalTemplateRule interface {
	Check(item *OrderProposalTemplate) []string
}

type OrderProposalTemplateCodeLengthRule struct {
	MaxLength int
}

var _ OrderProposalTemplateRule = (*OrderProposalTemplateCodeLengthRule)(nil)

func (o *OrderProposalTemplateCodeLengthRule) Check(item *OrderProposalTemplate) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalTemplateLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalTemplateRule = (*OrderProposalTemplateLeadTimeDaysRangeRule)(nil)

func (o *OrderProposalTemplateLeadTimeDaysRangeRule) Check(item *OrderProposalTemplate) []string {
	value := item.LeadTimeDays
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OrderProposalTemplateRequiredCodeRule struct {
	Message string
}

var _ OrderProposalTemplateRule = (*OrderProposalTemplateRequiredCodeRule)(nil)

func (o *OrderProposalTemplateRequiredCodeRule) Check(item *OrderProposalTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalTemplateExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalTemplateRule = (*OrderProposalTemplateExpiresAtRangeRule)(nil)

func (o *OrderProposalTemplateExpiresAtRangeRule) Check(item *OrderProposalTemplate) []string {
	value := item.ExpiresAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OrderProposalTemplateValidator runs every rule of a order proposal template.
type OrderProposalTemplateValidator struct {
	Rules []OrderProposalTemplateRule
}

func (o *OrderProposalTemplateValidator) Validate(item *OrderProposalTemplate) []string {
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

func (o *OrderProposalTemplateValidator) RequireValid(item *OrderProposalTemplate) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalTemplateValidator) ValidateAll(items []*OrderProposalTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalTemplateValidator() *OrderProposalTemplateValidator {
	return &OrderProposalTemplateValidator{
		Rules: []OrderProposalTemplateRule{
			&OrderProposalTemplateCodeLengthRule{MaxLength: 64},
			&OrderProposalTemplateLeadTimeDaysRangeRule{Min: 64, Max: 3600},
			&OrderProposalTemplateRequiredCodeRule{Message: "order proposal template needs this field"},
			&OrderProposalTemplateExpiresAtRangeRule{Min: 16, Max: 255},
		},
	}
}

// OrderProposalTemplateStore keeps order proposal templates by code.
type OrderProposalTemplateStore interface {
	Find(code string) (*OrderProposalTemplate, bool)
	Save(item *OrderProposalTemplate)
	Remove(code string) bool
	List() []*OrderProposalTemplate
}

// MemoryOrderProposalTemplateStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalTemplateStore struct {
	Items map[string]*OrderProposalTemplate
	Order []string
}

var _ OrderProposalTemplateStore = (*MemoryOrderProposalTemplateStore)(nil)

func (m *MemoryOrderProposalTemplateStore) Find(code string) (*OrderProposalTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalTemplateStore) Save(item *OrderProposalTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalTemplateStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalTemplateStore) List() []*OrderProposalTemplate {
	out := []*OrderProposalTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalTemplateStore() OrderProposalTemplateStore {
	return &MemoryOrderProposalTemplateStore{Items: map[string]*OrderProposalTemplate{}, Order: []string{}}
}

// CachedOrderProposalTemplateStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalTemplateStore struct {
	Inner  OrderProposalTemplateStore
	Cache  *cache.TTLCache[*OrderProposalTemplate]
	Hits   int
	Misses int
}

var _ OrderProposalTemplateStore = (*CachedOrderProposalTemplateStore)(nil)

func (c *CachedOrderProposalTemplateStore) Find(code string) (*OrderProposalTemplate, bool) {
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

func (c *CachedOrderProposalTemplateStore) Save(item *OrderProposalTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalTemplateStore) List() []*OrderProposalTemplate {
	return c.Inner.List()
}

func NewCachedOrderProposalTemplateStore(inner OrderProposalTemplateStore, ttl int, clockValue clock.Clock) OrderProposalTemplateStore {
	return &CachedOrderProposalTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalTemplateQuery selects order proposal templates. Empty fields match all.
type OrderProposalTemplateQuery struct {
	Locale          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (o *OrderProposalTemplateQuery) Matches(item *OrderProposalTemplate) bool {
	if o.Locale != "" && text.Normalize(item.Locale) != text.Normalize(o.Locale) {
		return false
	}
	if item.LeadTimeDays < o.MinLeadTimeDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalTemplateQuery) Apply(items []*OrderProposalTemplate) []*OrderProposalTemplate {
	matched := collections.Filter(items, func(candidate *OrderProposalTemplate) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalTemplates(store OrderProposalTemplateStore, query *OrderProposalTemplateQuery) []*OrderProposalTemplate {
	return query.Apply(store.List())
}

// OrderProposalTemplateModifier is one step of the order proposal template calculation.
type OrderProposalTemplateModifier interface {
	Describe() string
	Adjust(item *OrderProposalTemplate, value float64) float64
}

type PercentOrderProposalTemplateAdjuster struct {
	Percent float64
}

var _ OrderProposalTemplateModifier = (*PercentOrderProposalTemplateAdjuster)(nil)

func (p *PercentOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalTemplateAdjuster) Adjust(item *OrderProposalTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OrderProposalTemplateExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ OrderProposalTemplateModifier = (*OrderProposalTemplateExpiresAtOffsetAdjuster)(nil)

func (o *OrderProposalTemplateExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", o.Weight)
}

func (o *OrderProposalTemplateExpiresAtOffsetAdjuster) Adjust(item *OrderProposalTemplate, value float64) float64 {
	return value + float64(item.ExpiresAt)*o.Weight
}

type MinimumOrderProposalTemplateAdjuster struct {
	Minimum float64
}

var _ OrderProposalTemplateModifier = (*MinimumOrderProposalTemplateAdjuster)(nil)

func (m *MinimumOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOrderProposalTemplateAdjuster) Adjust(item *OrderProposalTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OrderProposalTemplateEngine runs the order proposal template steps in order and keeps a trace of each.
type OrderProposalTemplateEngine struct {
	Steps   []OrderProposalTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalTemplateEngine) Price(item *OrderProposalTemplate) float64 {
	current := item.NetTotal()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalTemplateEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalTemplateEngine) EvaluateAll(items []*OrderProposalTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOrderProposalTemplateEngine() *OrderProposalTemplateEngine {
	return &OrderProposalTemplateEngine{
		Steps: []OrderProposalTemplateModifier{
			&PercentOrderProposalTemplateAdjuster{Percent: 20.3},
			&OrderProposalTemplateExpiresAtOffsetAdjuster{Weight: 1.78},
			&MinimumOrderProposalTemplateAdjuster{Minimum: 28.9},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 33520.3,
	}
}

// OrderProposalTemplateView how screens and exports show a order proposal template.
type OrderProposalTemplateView struct {
	Code          string
	Title         string
	LeadTimeDays  string
	ExpiresAt     string
	CreatedAtText string
	EndsAt        string
	DiscountRate  string
	Locale        string
	StatusLabel   string
}

func ToOrderProposalTemplateView(item *OrderProposalTemplate) *OrderProposalTemplateView {
	return &OrderProposalTemplateView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 64),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		EndsAt:        strconv.Itoa(item.EndsAt),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Locale:        item.Locale,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalTemplateViews(items []*OrderProposalTemplate) []*OrderProposalTemplateView {
	views := []*OrderProposalTemplateView{}
	for _, item := range items {
		views = append(views, ToOrderProposalTemplateView(item))
	}
	return views
}

func SumOrderProposalTemplateView(view *OrderProposalTemplateView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedExpiresAt) + float64(parsedCreatedAt), nil
}

func OrderProposalTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeOrderProposalTemplate runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalTemplate() int {
	policy := retry.DefaultPolicy("order-proposal-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OrderProposalTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
