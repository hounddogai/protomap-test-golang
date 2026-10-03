package milestone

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

// CashDrawerTargetStatus where a cash drawer target is in its life cycle.
type CashDrawerTargetStatus string

const (
	CashDrawerTargetStatusDraft     CashDrawerTargetStatus = "draft"
	CashDrawerTargetStatusPending   CashDrawerTargetStatus = "pending"
	CashDrawerTargetStatusActive    CashDrawerTargetStatus = "active"
	CashDrawerTargetStatusSuspended CashDrawerTargetStatus = "suspended"
	CashDrawerTargetStatusClosed    CashDrawerTargetStatus = "closed"
)

// CashDrawerTarget is one cash drawer target, with what the planners need to act on it.
type CashDrawerTarget struct {
	Code       string
	Label      string
	Discount   float64
	Ratio      float64
	Sequence   int
	Source     string
	Active     bool
	MarginRate float64
	Attempts   int
	Status     CashDrawerTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerTarget) IsTerminal() bool {
	switch c.Status {
	case CashDrawerTargetStatusClosed:
		return true
	}
	return false
}

func (c *CashDrawerTarget) CanMoveTo(next CashDrawerTargetStatus) bool {
	switch c.Status {
	case CashDrawerTargetStatusDraft:
		return next == CashDrawerTargetStatusSuspended || next == CashDrawerTargetStatusClosed
	case CashDrawerTargetStatusPending:
		switch next {
		case CashDrawerTargetStatusClosed:
			return true
		}
		return false
	case CashDrawerTargetStatusActive:
		switch next {
		case CashDrawerTargetStatusSuspended:
			return true
		}
		return false
	case CashDrawerTargetStatusSuspended:
		return next == CashDrawerTargetStatusClosed
	}
	return false
}

func (c *CashDrawerTarget) MoveTo(next CashDrawerTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerTarget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CashDrawerTarget) ProjectedValue() float64 {
	return math.Round(c.Ratio*c.Discount*100) / 100
}

func (c *CashDrawerTarget) Copy() *CashDrawerTarget {
	return &CashDrawerTarget{
		Code:       c.Code,
		Label:      c.Label,
		Discount:   c.Discount,
		Ratio:      c.Ratio,
		Sequence:   c.Sequence,
		Source:     c.Source,
		Active:     c.Active,
		MarginRate: c.MarginRate,
		Attempts:   c.Attempts,
		Status:     c.Status,
	}
}

func (c *CashDrawerTarget) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCashDrawerTarget starts a cash drawer target in status draft.
func NewCashDrawerTarget(code string, label string) *CashDrawerTarget {
	return &CashDrawerTarget{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		Ratio:      0.0,
		Sequence:   0,
		Source:     "",
		Active:     false,
		MarginRate: 0.0,
		Attempts:   0,
		Status:     CashDrawerTargetStatusDraft,
	}
}

// CashDrawerTargetRule is a rule a cash drawer target must pass. Check returns its problems, or none.
type CashDrawerTargetRule interface {
	Check(item *CashDrawerTarget) []string
}

type CashDrawerTargetActiveGuardRule struct {
	Limit float64
}

var _ CashDrawerTargetRule = (*CashDrawerTargetActiveGuardRule)(nil)

func (c *CashDrawerTargetActiveGuardRule) Check(item *CashDrawerTarget) []string {
	if item.Active && item.Discount > c.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while active", item.Discount, c.Limit)}
	}
	return []string{}
}

type CashDrawerTargetDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerTargetRule = (*CashDrawerTargetDiscountRangeRule)(nil)

func (c *CashDrawerTargetDiscountRangeRule) Check(item *CashDrawerTarget) []string {
	value := item.Discount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerTargetCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerTargetRule = (*CashDrawerTargetCodePrefixRule)(nil)

func (c *CashDrawerTargetCodePrefixRule) Check(item *CashDrawerTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerTargetMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerTargetRule = (*CashDrawerTargetMarginRateRangeRule)(nil)

func (c *CashDrawerTargetMarginRateRangeRule) Check(item *CashDrawerTarget) []string {
	value := item.MarginRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerTargetAllowedCodeRule struct {
	Allowed []string
}

var _ CashDrawerTargetRule = (*CashDrawerTargetAllowedCodeRule)(nil)

func (c *CashDrawerTargetAllowedCodeRule) Check(item *CashDrawerTarget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

// CashDrawerTargetValidator runs every rule of a cash drawer target.
type CashDrawerTargetValidator struct {
	Rules []CashDrawerTargetRule
}

func (c *CashDrawerTargetValidator) Validate(item *CashDrawerTarget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerTargetValidator) RequireValid(item *CashDrawerTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerTargetValidator) ValidateAll(items []*CashDrawerTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerTargetValidator() *CashDrawerTargetValidator {
	return &CashDrawerTargetValidator{
		Rules: []CashDrawerTargetRule{
			&CashDrawerTargetActiveGuardRule{Limit: 9.7},
			&CashDrawerTargetDiscountRangeRule{Min: 0.2, Max: 1064.8},
			&CashDrawerTargetCodePrefixRule{Prefix: "Q"},
			&CashDrawerTargetMarginRateRangeRule{Min: 1.7, Max: 3262.6},
			&CashDrawerTargetAllowedCodeRule{Allowed: []string{"global"}},
		},
	}
}

// CashDrawerTargetStore keeps cash drawer targets by code.
type CashDrawerTargetStore interface {
	Find(code string) (*CashDrawerTarget, bool)
	Save(item *CashDrawerTarget)
	Remove(code string) bool
	List() []*CashDrawerTarget
}

// MemoryCashDrawerTargetStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerTargetStore struct {
	Items map[string]*CashDrawerTarget
	Order []string
}

var _ CashDrawerTargetStore = (*MemoryCashDrawerTargetStore)(nil)

func (m *MemoryCashDrawerTargetStore) Find(code string) (*CashDrawerTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerTargetStore) Save(item *CashDrawerTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerTargetStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerTargetStore) List() []*CashDrawerTarget {
	out := []*CashDrawerTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerTargetStore() CashDrawerTargetStore {
	return &MemoryCashDrawerTargetStore{Items: map[string]*CashDrawerTarget{}, Order: []string{}}
}

// CachedCashDrawerTargetStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerTargetStore struct {
	Inner  CashDrawerTargetStore
	Cache  *cache.TTLCache[*CashDrawerTarget]
	Hits   int
	Misses int
}

var _ CashDrawerTargetStore = (*CachedCashDrawerTargetStore)(nil)

func (c *CachedCashDrawerTargetStore) Find(code string) (*CashDrawerTarget, bool) {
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

func (c *CachedCashDrawerTargetStore) Save(item *CashDrawerTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerTargetStore) List() []*CashDrawerTarget {
	return c.Inner.List()
}

func NewCachedCashDrawerTargetStore(inner CashDrawerTargetStore, ttl int, clockValue clock.Clock) CashDrawerTargetStore {
	return &CachedCashDrawerTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerTargetQuery selects cash drawer targets. Empty fields match all.
type CashDrawerTargetQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *CashDrawerTargetQuery) Matches(item *CashDrawerTarget) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerTargetQuery) Apply(items []*CashDrawerTarget) []*CashDrawerTarget {
	matched := collections.Filter(items, func(candidate *CashDrawerTarget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerTargets(store CashDrawerTargetStore, query *CashDrawerTargetQuery) []*CashDrawerTarget {
	return query.Apply(store.List())
}

// CashDrawerTargetView how screens and exports show a cash drawer target.
type CashDrawerTargetView struct {
	Code           string
	LabelText      string
	DiscountText   string
	Ratio          string
	Sequence       string
	SourceText     string
	Active         string
	MarginRateText string
	Attempts       string
	StatusLabel    string
}

func ToCashDrawerTargetView(item *CashDrawerTarget) *CashDrawerTargetView {
	return &CashDrawerTargetView{
		Code:           item.Code,
		LabelText:      text.Truncate(item.Label, 64),
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Sequence:       strconv.Itoa(item.Sequence),
		SourceText:     item.Source,
		Active:         fmt.Sprintf("%v", item.Active),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Attempts:       strconv.Itoa(item.Attempts),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerTargetViews(items []*CashDrawerTarget) []*CashDrawerTargetView {
	views := []*CashDrawerTargetView{}
	for _, item := range items {
		views = append(views, ToCashDrawerTargetView(item))
	}
	return views
}

func SumCashDrawerTargetView(view *CashDrawerTargetView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedDiscount + parsedRatio + float64(parsedSequence), nil
}

// CashDrawerTargetDesk moves cash drawer targets through their life cycle and keeps a journal of what it did.
type CashDrawerTargetDesk struct {
	Store     CashDrawerTargetStore
	Validator *CashDrawerTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CashDrawerTargetDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerTargetDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer target %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerTargetStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CashDrawerTargetDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer target %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerTargetStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CashDrawerTargetDesk) ReviewStale(cutoff int) int {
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

func NewCashDrawerTargetDesk(store CashDrawerTargetStore, clockValue clock.Clock) *CashDrawerTargetDesk {
	return &CashDrawerTargetDesk{
		Store:     store,
		Validator: DefaultCashDrawerTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCashDrawerTargetCode puts a cash drawer target code in its canonical CDT- form.
func NormalizeCashDrawerTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDT-") {
		return clean
	}
	return fmt.Sprintf("CDT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CashDrawerTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// CashDrawerTargetBudgetFit counts how many amounts fit in a budget of 44366.0, in order.
func CashDrawerTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44366.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
