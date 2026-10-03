package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceRuleStatus where a clearance rule is in its life cycle.
type ClearanceRuleStatus string

const (
	ClearanceRuleStatusDraft     ClearanceRuleStatus = "draft"
	ClearanceRuleStatusPending   ClearanceRuleStatus = "pending"
	ClearanceRuleStatusActive    ClearanceRuleStatus = "active"
	ClearanceRuleStatusSuspended ClearanceRuleStatus = "suspended"
	ClearanceRuleStatusClosed    ClearanceRuleStatus = "closed"
)

// ClearanceRule is one clearance rule, with what the planners need to act on it.
type ClearanceRule struct {
	Code         string
	Label        string
	TaxCode      string
	LeadTimeDays int
	PromoCode    string
	ExternalRef  string
	WindowDays   int
	Timezone     string
	Status       ClearanceRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceRule) IsTerminal() bool {
	switch c.Status {
	case ClearanceRuleStatusClosed:
		return true
	}
	return false
}

func (c *ClearanceRule) CanMoveTo(next ClearanceRuleStatus) bool {
	switch c.Status {
	case ClearanceRuleStatusDraft:
		switch next {
		case ClearanceRuleStatusPending, ClearanceRuleStatusClosed:
			return true
		}
		return false
	case ClearanceRuleStatusPending:
		return next == ClearanceRuleStatusSuspended
	case ClearanceRuleStatusActive:
		return next == ClearanceRuleStatusSuspended || next == ClearanceRuleStatusClosed
	case ClearanceRuleStatusSuspended:
		return next == ClearanceRuleStatusClosed
	}
	return false
}

func (c *ClearanceRule) MoveTo(next ClearanceRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceRule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "clearance rule", c.Code)
}

func (c *ClearanceRule) WeightedExposure() float64 {
	return math.Round((float64(c.WindowDays)+float64(c.LeadTimeDays))*100) / 100
}

func (c *ClearanceRule) Copy() *ClearanceRule {
	return &ClearanceRule{
		Code:         c.Code,
		Label:        c.Label,
		TaxCode:      c.TaxCode,
		LeadTimeDays: c.LeadTimeDays,
		PromoCode:    c.PromoCode,
		ExternalRef:  c.ExternalRef,
		WindowDays:   c.WindowDays,
		Timezone:     c.Timezone,
		Status:       c.Status,
	}
}

func (c *ClearanceRule) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClearanceRule starts a clearance rule in status draft.
func NewClearanceRule(code string, label string) *ClearanceRule {
	return &ClearanceRule{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		LeadTimeDays: 0,
		PromoCode:    "",
		ExternalRef:  "",
		WindowDays:   0,
		Timezone:     "",
		Status:       ClearanceRuleStatusDraft,
	}
}

// ClearanceRuleRule is a rule a clearance rule must pass. Check returns its problems, or none.
type ClearanceRuleRule interface {
	Check(item *ClearanceRule) []string
}

type ClearanceRulePromoCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceRuleRule = (*ClearanceRulePromoCodeLengthRule)(nil)

func (c *ClearanceRulePromoCodeLengthRule) Check(item *ClearanceRule) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRuleTaxCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceRuleRule = (*ClearanceRuleTaxCodeLengthRule)(nil)

func (c *ClearanceRuleTaxCodeLengthRule) Check(item *ClearanceRule) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRuleLabelLengthRule struct {
	MaxLength int
}

var _ ClearanceRuleRule = (*ClearanceRuleLabelLengthRule)(nil)

func (c *ClearanceRuleLabelLengthRule) Check(item *ClearanceRule) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceRuleValidator runs every rule of a clearance rule.
type ClearanceRuleValidator struct {
	Rules []ClearanceRuleRule
}

func (c *ClearanceRuleValidator) Validate(item *ClearanceRule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceRuleValidator) RequireValid(item *ClearanceRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceRuleValidator) ValidateAll(items []*ClearanceRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceRuleValidator() *ClearanceRuleValidator {
	return &ClearanceRuleValidator{
		Rules: []ClearanceRuleRule{
			&ClearanceRulePromoCodeLengthRule{MaxLength: 80},
			&ClearanceRuleTaxCodeLengthRule{MaxLength: 64},
			&ClearanceRuleLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ClearanceRuleStore keeps clearance rules by code.
type ClearanceRuleStore interface {
	Find(code string) (*ClearanceRule, bool)
	Save(item *ClearanceRule)
	Remove(code string) bool
	List() []*ClearanceRule
}

// MemoryClearanceRuleStore keeps records in memory, in the order they were first saved.
type MemoryClearanceRuleStore struct {
	Items map[string]*ClearanceRule
	Order []string
}

var _ ClearanceRuleStore = (*MemoryClearanceRuleStore)(nil)

func (m *MemoryClearanceRuleStore) Find(code string) (*ClearanceRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceRuleStore) Save(item *ClearanceRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceRuleStore) Remove(code string) bool {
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

func (m *MemoryClearanceRuleStore) List() []*ClearanceRule {
	out := []*ClearanceRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceRuleStore() ClearanceRuleStore {
	return &MemoryClearanceRuleStore{Items: map[string]*ClearanceRule{}, Order: []string{}}
}

// CachedClearanceRuleStore serves reads from a short-lived cache in front of another store.
type CachedClearanceRuleStore struct {
	Inner  ClearanceRuleStore
	Cache  *cache.TTLCache[*ClearanceRule]
	Hits   int
	Misses int
}

var _ ClearanceRuleStore = (*CachedClearanceRuleStore)(nil)

func (c *CachedClearanceRuleStore) Find(code string) (*ClearanceRule, bool) {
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

func (c *CachedClearanceRuleStore) Save(item *ClearanceRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceRuleStore) List() []*ClearanceRule {
	return c.Inner.List()
}

func NewCachedClearanceRuleStore(inner ClearanceRuleStore, ttl int, clockValue clock.Clock) ClearanceRuleStore {
	return &CachedClearanceRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceRuleQuery selects clearance rules. Empty fields match all.
type ClearanceRuleQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *ClearanceRuleQuery) Matches(item *ClearanceRule) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceRuleQuery) Apply(items []*ClearanceRule) []*ClearanceRule {
	matched := collections.Filter(items, func(candidate *ClearanceRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceRules(store ClearanceRuleStore, query *ClearanceRuleQuery) []*ClearanceRule {
	return query.Apply(store.List())
}

// ClearanceRuleView how screens and exports show a clearance rule.
type ClearanceRuleView struct {
	CodeText      string
	LabelText     string
	TaxCodeText   string
	LeadTimeDays  string
	PromoCodeText string
	ExternalRef   string
	WindowDays    string
	Timezone      string
	StatusLabel   string
}

func ToClearanceRuleView(item *ClearanceRule) *ClearanceRuleView {
	return &ClearanceRuleView{
		CodeText:      text.Truncate(item.Code, 40),
		LabelText:     text.Truncate(item.Label, 120),
		TaxCodeText:   text.Truncate(item.TaxCode, 40),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		PromoCodeText: text.Truncate(item.PromoCode, 40),
		ExternalRef:   item.ExternalRef,
		WindowDays:    strconv.Itoa(item.WindowDays),
		Timezone:      item.Timezone,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceRuleViews(items []*ClearanceRule) []*ClearanceRuleView {
	views := []*ClearanceRuleView{}
	for _, item := range items {
		views = append(views, ToClearanceRuleView(item))
	}
	return views
}

func SumClearanceRuleView(view *ClearanceRuleView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedWindowDays), nil
}

// ClearanceRuleWorkflow moves clearance rules through their life cycle and keeps a journal of what it did.
type ClearanceRuleWorkflow struct {
	Store     ClearanceRuleStore
	Validator *ClearanceRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClearanceRuleWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceRuleWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance rule %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *ClearanceRuleWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance rule %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *ClearanceRuleWorkflow) Scan(cutoff int) int {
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

func NewClearanceRuleWorkflow(store ClearanceRuleStore, clockValue clock.Clock) *ClearanceRuleWorkflow {
	return &ClearanceRuleWorkflow{
		Store:     store,
		Validator: DefaultClearanceRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyClearanceRule names the band a clearance rule score falls in.
func ClassifyClearanceRule(score float64) string {
	if score < 78.9 {
		return "elevated"
	}
	if score < 83.6 {
		return "watch"
	}
	if score < 86.8 {
		return "low"
	}
	if score < 92.7 {
		return "critical"
	}
	return "ok"
}

func ClearanceRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeClearanceRuleCode puts a clearance rule code in its canonical CR- form.
func NormalizeClearanceRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClearanceRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
