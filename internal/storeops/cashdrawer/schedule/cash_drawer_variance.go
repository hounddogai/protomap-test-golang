package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerVarianceStatus where a cash drawer variance is in its life cycle.
type CashDrawerVarianceStatus string

const (
	CashDrawerVarianceStatusRequested CashDrawerVarianceStatus = "requested"
	CashDrawerVarianceStatusGranted   CashDrawerVarianceStatus = "granted"
	CashDrawerVarianceStatusRevoked   CashDrawerVarianceStatus = "revoked"
	CashDrawerVarianceStatusExpired   CashDrawerVarianceStatus = "expired"
)

// CashDrawerVariance is the record of a cash drawer variance and its current status.
type CashDrawerVariance struct {
	Code       string
	Label      string
	Attributes map[string]string
	Notes      string
	UnitPrice  float64
	SKU        string
	FloorValue float64
	Currency   string
	Name       string
	Tags       []string
	Status     CashDrawerVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerVariance) IsTerminal() bool {
	switch c.Status {
	case CashDrawerVarianceStatusExpired:
		return true
	}
	return false
}

func (c *CashDrawerVariance) CanMoveTo(next CashDrawerVarianceStatus) bool {
	switch c.Status {
	case CashDrawerVarianceStatusRequested:
		switch next {
		case CashDrawerVarianceStatusGranted, CashDrawerVarianceStatusExpired:
			return true
		}
		return false
	case CashDrawerVarianceStatusGranted:
		return next == CashDrawerVarianceStatusExpired
	case CashDrawerVarianceStatusRevoked:
		switch next {
		case CashDrawerVarianceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerVariance) MoveTo(next CashDrawerVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerVariance) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CashDrawerVariance) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CashDrawerVariance) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CashDrawerVariance) ProjectedVolume() float64 {
	return math.Round((c.FloorValue-c.UnitPrice)*100) / 100
}

func (c *CashDrawerVariance) Copy() *CashDrawerVariance {
	return &CashDrawerVariance{
		Code:       c.Code,
		Label:      c.Label,
		Attributes: c.Attributes,
		Notes:      c.Notes,
		UnitPrice:  c.UnitPrice,
		SKU:        c.SKU,
		FloorValue: c.FloorValue,
		Currency:   c.Currency,
		Name:       c.Name,
		Tags:       c.Tags,
		Status:     c.Status,
	}
}

func (c *CashDrawerVariance) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerVariance starts a cash drawer variance in status requested.
func NewCashDrawerVariance(code string, label string) *CashDrawerVariance {
	return &CashDrawerVariance{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Notes:      "",
		UnitPrice:  0.0,
		SKU:        "",
		FloorValue: 0.0,
		Currency:   "",
		Name:       "",
		Tags:       []string{},
		Status:     CashDrawerVarianceStatusRequested,
	}
}

// CashDrawerVarianceRule is a rule a cash drawer variance must pass. Check returns its problems, or none.
type CashDrawerVarianceRule interface {
	Check(item *CashDrawerVariance) []string
}

type CashDrawerVarianceCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerVarianceRule = (*CashDrawerVarianceCodeLengthRule)(nil)

func (c *CashDrawerVarianceCodeLengthRule) Check(item *CashDrawerVariance) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerVarianceFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerVarianceRule = (*CashDrawerVarianceFloorValueRangeRule)(nil)

func (c *CashDrawerVarianceFloorValueRangeRule) Check(item *CashDrawerVariance) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerVarianceTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ CashDrawerVarianceRule = (*CashDrawerVarianceTagsLimitRule)(nil)

func (c *CashDrawerVarianceTagsLimitRule) Check(item *CashDrawerVariance) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type CashDrawerVarianceRequiredSKURule struct {
	Message string
}

var _ CashDrawerVarianceRule = (*CashDrawerVarianceRequiredSKURule)(nil)

func (c *CashDrawerVarianceRequiredSKURule) Check(item *CashDrawerVariance) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerVarianceNotesLengthRule struct {
	MaxLength int
}

var _ CashDrawerVarianceRule = (*CashDrawerVarianceNotesLengthRule)(nil)

func (c *CashDrawerVarianceNotesLengthRule) Check(item *CashDrawerVariance) []string {
	size := len(item.Notes)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerVarianceValidator runs every rule of a cash drawer variance.
type CashDrawerVarianceValidator struct {
	Rules []CashDrawerVarianceRule
}

func (c *CashDrawerVarianceValidator) Validate(item *CashDrawerVariance) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerVarianceValidator) RequireValid(item *CashDrawerVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerVarianceValidator) ValidateAll(items []*CashDrawerVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerVarianceValidator() *CashDrawerVarianceValidator {
	return &CashDrawerVarianceValidator{
		Rules: []CashDrawerVarianceRule{
			&CashDrawerVarianceCodeLengthRule{MaxLength: 64},
			&CashDrawerVarianceFloorValueRangeRule{Min: 2.5, Max: 2131.3},
			&CashDrawerVarianceTagsLimitRule{MaxCount: 16, Banned: []string{"strict"}},
			&CashDrawerVarianceRequiredSKURule{Message: "cash drawer variance needs a value"},
			&CashDrawerVarianceNotesLengthRule{MaxLength: 80},
		},
	}
}

// CashDrawerVarianceStore keeps cash drawer variances by code.
type CashDrawerVarianceStore interface {
	Find(code string) (*CashDrawerVariance, bool)
	Save(item *CashDrawerVariance)
	Remove(code string) bool
	List() []*CashDrawerVariance
}

// MemoryCashDrawerVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerVarianceStore struct {
	Items map[string]*CashDrawerVariance
	Order []string
}

var _ CashDrawerVarianceStore = (*MemoryCashDrawerVarianceStore)(nil)

func (m *MemoryCashDrawerVarianceStore) Find(code string) (*CashDrawerVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerVarianceStore) Save(item *CashDrawerVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerVarianceStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerVarianceStore) List() []*CashDrawerVariance {
	out := []*CashDrawerVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerVarianceStore() CashDrawerVarianceStore {
	return &MemoryCashDrawerVarianceStore{Items: map[string]*CashDrawerVariance{}, Order: []string{}}
}

// CachedCashDrawerVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerVarianceStore struct {
	Inner  CashDrawerVarianceStore
	Cache  *cache.TTLCache[*CashDrawerVariance]
	Hits   int
	Misses int
}

var _ CashDrawerVarianceStore = (*CachedCashDrawerVarianceStore)(nil)

func (c *CachedCashDrawerVarianceStore) Find(code string) (*CashDrawerVariance, bool) {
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

func (c *CachedCashDrawerVarianceStore) Save(item *CashDrawerVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerVarianceStore) List() []*CashDrawerVariance {
	return c.Inner.List()
}

func NewCachedCashDrawerVarianceStore(inner CashDrawerVarianceStore, ttl int, clockValue clock.Clock) CashDrawerVarianceStore {
	return &CachedCashDrawerVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerVarianceQuery selects cash drawer variances. Empty fields match all.
type CashDrawerVarianceQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CashDrawerVarianceQuery) Matches(item *CashDrawerVariance) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerVarianceQuery) Apply(items []*CashDrawerVariance) []*CashDrawerVariance {
	matched := collections.Filter(items, func(candidate *CashDrawerVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerVariances(store CashDrawerVarianceStore, query *CashDrawerVarianceQuery) []*CashDrawerVariance {
	return query.Apply(store.List())
}

// CashDrawerVarianceAdjuster is one step of the cash drawer variance calculation.
type CashDrawerVarianceAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerVariance, value float64) float64
}

type TieredCashDrawerVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerVarianceAdjuster = (*TieredCashDrawerVarianceAdjuster)(nil)

func (tcdva *TieredCashDrawerVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdva.Bounds))
}

func (tcdva *TieredCashDrawerVarianceAdjuster) Adjust(item *CashDrawerVariance, value float64) float64 {
	for index := range len(tcdva.Bounds) {
		if value <= tcdva.Bounds[index] && index < len(tcdva.Rates) {
			return value * tcdva.Rates[index]
		}
	}
	return value
}

type FlaggedCashDrawerVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerVarianceAdjuster = (*FlaggedCashDrawerVarianceAdjuster)(nil)

func (f *FlaggedCashDrawerVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerVarianceAdjuster) Adjust(item *CashDrawerVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCashDrawerVarianceAdjuster struct {
	Cap float64
}

var _ CashDrawerVarianceAdjuster = (*CapCashDrawerVarianceAdjuster)(nil)

func (c *CapCashDrawerVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerVarianceAdjuster) Adjust(item *CashDrawerVariance, value float64) float64 {
	return min(value, c.Cap)
}

type CashDrawerVarianceFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerVarianceAdjuster = (*CashDrawerVarianceFloorValueOffsetAdjuster)(nil)

func (c *CashDrawerVarianceFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *CashDrawerVarianceFloorValueOffsetAdjuster) Adjust(item *CashDrawerVariance, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

// CashDrawerVarianceEngine runs the cash drawer variance steps in order and keeps a trace of each.
type CashDrawerVarianceEngine struct {
	Steps   []CashDrawerVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerVarianceEngine) Evaluate(item *CashDrawerVariance) float64 {
	current := item.ProjectedVolume()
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

func (c *CashDrawerVarianceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerVarianceEngine) EvaluateAll(items []*CashDrawerVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerVarianceEngine(flagsValue *flags.Registry) *CashDrawerVarianceEngine {
	return &CashDrawerVarianceEngine{
		Steps: []CashDrawerVarianceAdjuster{
			&TieredCashDrawerVarianceAdjuster{
				Bounds: []float64{3655.0, 5592.0, 6821.0, 7245.0},
				Rates:  []float64{1.13, 0.83, 1.0, 1.11},
			},
			&FlaggedCashDrawerVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-variance-seasonal",
				Percent: -1.8,
			},
			&CapCashDrawerVarianceAdjuster{Cap: 40678.0},
			&CashDrawerVarianceFloorValueOffsetAdjuster{Weight: 1.7},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 39554.7,
	}
}

// CashDrawerVarianceView how screens and exports show a cash drawer variance.
type CashDrawerVarianceView struct {
	CodeText      string
	Label         string
	NotesText     string
	UnitPriceText string
	SKUText       string
	FloorValue    string
	CurrencyText  string
	Name          string
	StatusLabel   string
}

func ToCashDrawerVarianceView(item *CashDrawerVariance) *CashDrawerVarianceView {
	return &CashDrawerVarianceView{
		CodeText:      text.Truncate(item.Code, 64),
		Label:         text.Truncate(item.Label, 80),
		NotesText:     item.Notes,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SKUText:       text.Truncate(item.SKU, 120),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		CurrencyText:  item.Currency,
		Name:          item.Name,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerVarianceViews(items []*CashDrawerVariance) []*CashDrawerVarianceView {
	views := []*CashDrawerVarianceView{}
	for _, item := range items {
		views = append(views, ToCashDrawerVarianceView(item))
	}
	return views
}

func SumCashDrawerVarianceView(view *CashDrawerVarianceView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedUnitPrice + parsedFloorValue, nil
}

func CashDrawerVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeCashDrawerVariance runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerVariance() int {
	policy := retry.DefaultPolicy("cash-drawer-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
