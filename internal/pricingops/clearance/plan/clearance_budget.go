package plan

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceBudgetStatus where a clearance budget is in its life cycle.
type ClearanceBudgetStatus string

const (
	ClearanceBudgetStatusCreated   ClearanceBudgetStatus = "created"
	ClearanceBudgetStatusValidated ClearanceBudgetStatus = "validated"
	ClearanceBudgetStatusPublished ClearanceBudgetStatus = "published"
	ClearanceBudgetStatusRetired   ClearanceBudgetStatus = "retired"
)

// ClearanceBudget is a clearance budget as the clearance team keeps it.
type ClearanceBudget struct {
	Code      string
	Label     string
	Visible   bool
	ShelfCode string
	Phone     string
	Timezone  string
	Country   string
	Notes     string
	Channel   string
	Discount  float64
	Status    ClearanceBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceBudget) IsTerminal() bool {
	switch c.Status {
	case ClearanceBudgetStatusRetired:
		return true
	}
	return false
}

func (c *ClearanceBudget) CanMoveTo(next ClearanceBudgetStatus) bool {
	switch c.Status {
	case ClearanceBudgetStatusCreated:
		return next == ClearanceBudgetStatusValidated
	case ClearanceBudgetStatusValidated:
		switch next {
		case ClearanceBudgetStatusPublished, ClearanceBudgetStatusRetired:
			return true
		}
		return false
	case ClearanceBudgetStatusPublished:
		switch next {
		case ClearanceBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceBudget) MoveTo(next ClearanceBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceBudget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ClearanceBudget) MeasuredValue() float64 {
	return c.Discount
}

func (c *ClearanceBudget) Copy() *ClearanceBudget {
	return &ClearanceBudget{
		Code:      c.Code,
		Label:     c.Label,
		Visible:   c.Visible,
		ShelfCode: c.ShelfCode,
		Phone:     c.Phone,
		Timezone:  c.Timezone,
		Country:   c.Country,
		Notes:     c.Notes,
		Channel:   c.Channel,
		Discount:  c.Discount,
		Status:    c.Status,
	}
}

func (c *ClearanceBudget) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClearanceBudget starts a clearance budget in status created.
func NewClearanceBudget(code string, label string) *ClearanceBudget {
	return &ClearanceBudget{
		Code:      code,
		Label:     label,
		Visible:   false,
		ShelfCode: "",
		Phone:     "",
		Timezone:  "",
		Country:   "",
		Notes:     "",
		Channel:   "",
		Discount:  0.0,
		Status:    ClearanceBudgetStatusCreated,
	}
}

// ClearanceBudgetRule is a rule a clearance budget must pass. Check returns its problems, or none.
type ClearanceBudgetRule interface {
	Check(item *ClearanceBudget) []string
}

type ClearanceBudgetAllowedTimezoneRule struct {
	Allowed []string
}

var _ ClearanceBudgetRule = (*ClearanceBudgetAllowedTimezoneRule)(nil)

func (c *ClearanceBudgetAllowedTimezoneRule) Check(item *ClearanceBudget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is stale", item.Timezone)}
	}
	return []string{}
}

type ClearanceBudgetRequiredPhoneRule struct {
	Message string
}

var _ ClearanceBudgetRule = (*ClearanceBudgetRequiredPhoneRule)(nil)

func (c *ClearanceBudgetRequiredPhoneRule) Check(item *ClearanceBudget) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceBudgetRequiredShelfCodeRule struct {
	Message string
}

var _ ClearanceBudgetRule = (*ClearanceBudgetRequiredShelfCodeRule)(nil)

func (c *ClearanceBudgetRequiredShelfCodeRule) Check(item *ClearanceBudget) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceBudgetLabelLengthRule struct {
	MaxLength int
}

var _ ClearanceBudgetRule = (*ClearanceBudgetLabelLengthRule)(nil)

func (c *ClearanceBudgetLabelLengthRule) Check(item *ClearanceBudget) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceBudgetRequiredCodeRule struct {
	Message string
}

var _ ClearanceBudgetRule = (*ClearanceBudgetRequiredCodeRule)(nil)

func (c *ClearanceBudgetRequiredCodeRule) Check(item *ClearanceBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceBudgetRequiredLabelRule struct {
	Message string
}

var _ ClearanceBudgetRule = (*ClearanceBudgetRequiredLabelRule)(nil)

func (c *ClearanceBudgetRequiredLabelRule) Check(item *ClearanceBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceBudgetValidator runs every rule of a clearance budget.
type ClearanceBudgetValidator struct {
	Rules []ClearanceBudgetRule
}

func (c *ClearanceBudgetValidator) Validate(item *ClearanceBudget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceBudgetValidator) RequireValid(item *ClearanceBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceBudgetValidator) ValidateAll(items []*ClearanceBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceBudgetValidator() *ClearanceBudgetValidator {
	return &ClearanceBudgetValidator{
		Rules: []ClearanceBudgetRule{
			&ClearanceBudgetAllowedTimezoneRule{Allowed: []string{}},
			&ClearanceBudgetRequiredPhoneRule{Message: "clearance budget needs this field"},
			&ClearanceBudgetRequiredShelfCodeRule{Message: "clearance budget needs a value"},
			&ClearanceBudgetLabelLengthRule{MaxLength: 120},
			&ClearanceBudgetRequiredCodeRule{Message: "clearance budget needs this field"},
			&ClearanceBudgetRequiredLabelRule{Message: "clearance budget needs this field"},
		},
	}
}

// ClearanceBudgetStore keeps clearance budgets by code.
type ClearanceBudgetStore interface {
	Find(code string) (*ClearanceBudget, bool)
	Save(item *ClearanceBudget)
	Remove(code string) bool
	List() []*ClearanceBudget
}

// MemoryClearanceBudgetStore keeps records in memory, in the order they were first saved.
type MemoryClearanceBudgetStore struct {
	Items map[string]*ClearanceBudget
	Order []string
}

var _ ClearanceBudgetStore = (*MemoryClearanceBudgetStore)(nil)

func (m *MemoryClearanceBudgetStore) Find(code string) (*ClearanceBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceBudgetStore) Save(item *ClearanceBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceBudgetStore) Remove(code string) bool {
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

func (m *MemoryClearanceBudgetStore) List() []*ClearanceBudget {
	out := []*ClearanceBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceBudgetStore() ClearanceBudgetStore {
	return &MemoryClearanceBudgetStore{Items: map[string]*ClearanceBudget{}, Order: []string{}}
}

// CachedClearanceBudgetStore serves reads from a short-lived cache in front of another store.
type CachedClearanceBudgetStore struct {
	Inner  ClearanceBudgetStore
	Cache  *cache.TTLCache[*ClearanceBudget]
	Hits   int
	Misses int
}

var _ ClearanceBudgetStore = (*CachedClearanceBudgetStore)(nil)

func (c *CachedClearanceBudgetStore) Find(code string) (*ClearanceBudget, bool) {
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

func (c *CachedClearanceBudgetStore) Save(item *ClearanceBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceBudgetStore) List() []*ClearanceBudget {
	return c.Inner.List()
}

func NewCachedClearanceBudgetStore(inner ClearanceBudgetStore, ttl int, clockValue clock.Clock) ClearanceBudgetStore {
	return &CachedClearanceBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceBudgetQuery selects clearance budgets. Empty fields match all.
type ClearanceBudgetQuery struct {
	Country     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *ClearanceBudgetQuery) Matches(item *ClearanceBudget) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceBudgetQuery) Apply(items []*ClearanceBudget) []*ClearanceBudget {
	matched := collections.Filter(items, func(candidate *ClearanceBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceBudgets(store ClearanceBudgetStore, query *ClearanceBudgetQuery) []*ClearanceBudget {
	return query.Apply(store.List())
}

// ClearanceBudgetModifier is one step of the clearance budget calculation.
type ClearanceBudgetModifier interface {
	Describe() string
	Adjust(item *ClearanceBudget, value float64) float64
}

type RoundingClearanceBudgetAdjuster struct {
	Step float64
}

var _ ClearanceBudgetModifier = (*RoundingClearanceBudgetAdjuster)(nil)

func (r *RoundingClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceBudgetAdjuster) Adjust(item *ClearanceBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClearanceBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceBudgetModifier = (*FlaggedClearanceBudgetAdjuster)(nil)

func (f *FlaggedClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceBudgetAdjuster) Adjust(item *ClearanceBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ClearanceBudgetDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceBudgetModifier = (*ClearanceBudgetDiscountOffsetAdjuster)(nil)

func (c *ClearanceBudgetDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ClearanceBudgetDiscountOffsetAdjuster) Adjust(item *ClearanceBudget, value float64) float64 {
	return value + item.Discount*c.Weight
}

type CountryClearanceBudgetAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceBudgetModifier = (*CountryClearanceBudgetAdjuster)(nil)

func (c *CountryClearanceBudgetAdjuster) Describe() string {
	return "by country"
}

func (c *CountryClearanceBudgetAdjuster) Adjust(item *ClearanceBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClearanceBudgetAdjuster struct {
	Cap float64
}

var _ ClearanceBudgetModifier = (*CapClearanceBudgetAdjuster)(nil)

func (c *CapClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceBudgetAdjuster) Adjust(item *ClearanceBudget, value float64) float64 {
	return min(value, c.Cap)
}

// ClearanceBudgetEngine runs the clearance budget steps in order and keeps a trace of each.
type ClearanceBudgetEngine struct {
	Steps   []ClearanceBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceBudgetEngine) Run(item *ClearanceBudget) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearanceBudgetEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceBudgetEngine) EvaluateAll(items []*ClearanceBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceBudgetEngine(flagsValue *flags.Registry) *ClearanceBudgetEngine {
	return &ClearanceBudgetEngine{
		Steps: []ClearanceBudgetModifier{
			&RoundingClearanceBudgetAdjuster{Step: 0.05},
			&FlaggedClearanceBudgetAdjuster{Flags: flagsValue, Flag: "clearance-budget-weighted", Percent: 7.9},
			&ClearanceBudgetDiscountOffsetAdjuster{Weight: 1.34},
			&CountryClearanceBudgetAdjuster{Factors: map[string]float64{"retail": 1.32, "central": 0.8}},
			&CapClearanceBudgetAdjuster{Cap: 42183.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 24017.1,
	}
}

// ClearanceBudgetView how screens and exports show a clearance budget.
type ClearanceBudgetView struct {
	CodeText     string
	LabelText    string
	VisibleText  string
	ShelfCode    string
	Phone        string
	Timezone     string
	CountryText  string
	Notes        string
	Channel      string
	DiscountText string
	StatusLabel  string
}

func ToClearanceBudgetView(item *ClearanceBudget) *ClearanceBudgetView {
	return &ClearanceBudgetView{
		CodeText:     item.Code,
		LabelText:    text.Truncate(item.Label, 40),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		ShelfCode:    item.ShelfCode,
		Phone:        text.Truncate(item.Phone, 40),
		Timezone:     item.Timezone,
		CountryText:  item.Country,
		Notes:        text.Truncate(item.Notes, 40),
		Channel:      item.Channel,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceBudgetViews(items []*ClearanceBudget) []*ClearanceBudgetView {
	views := []*ClearanceBudgetView{}
	for _, item := range items {
		views = append(views, ToClearanceBudgetView(item))
	}
	return views
}

func SumClearanceBudgetView(view *ClearanceBudgetView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

func ClearanceBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyClearanceBudget names the band a clearance budget score falls in.
func ClassifyClearanceBudget(score float64) string {
	if score < 47.1 {
		return "watch"
	}
	if score < 61.4 {
		return "high"
	}
	if score < 83.7 {
		return "low"
	}
	return "critical"
}

// NormalizeClearanceBudgetCode puts a clearance budget code in its canonical CB- form.
func NormalizeClearanceBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CB-") {
		return clean
	}
	return fmt.Sprintf("CB-%v", strings.ReplaceAll(clean, " ", "-"))
}
