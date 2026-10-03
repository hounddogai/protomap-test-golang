package draft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackScoreStatus where a chargeback score is in its life cycle.
type ChargebackScoreStatus string

const (
	ChargebackScoreStatusPlanned    ChargebackScoreStatus = "planned"
	ChargebackScoreStatusScheduled  ChargebackScoreStatus = "scheduled"
	ChargebackScoreStatusInProgress ChargebackScoreStatus = "in_progress"
	ChargebackScoreStatusCompleted  ChargebackScoreStatus = "completed"
	ChargebackScoreStatusCancelled  ChargebackScoreStatus = "cancelled"
)

// ChargebackScore is a chargeback score as the chargeback team keeps it.
type ChargebackScore struct {
	Code      string
	Label     string
	Amount    float64
	PromoCode string
	UnitPrice float64
	Discount  float64
	Phone     string
	TaxCode   string
	Status    ChargebackScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackScore) IsTerminal() bool {
	switch c.Status {
	case ChargebackScoreStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackScore) CanMoveTo(next ChargebackScoreStatus) bool {
	switch c.Status {
	case ChargebackScoreStatusPlanned:
		return next == ChargebackScoreStatusCancelled
	case ChargebackScoreStatusScheduled:
		return next == ChargebackScoreStatusInProgress || next == ChargebackScoreStatusCancelled
	case ChargebackScoreStatusInProgress:
		switch next {
		case ChargebackScoreStatusCompleted, ChargebackScoreStatusCancelled:
			return true
		}
		return false
	case ChargebackScoreStatusCompleted:
		return next == ChargebackScoreStatusCancelled
	}
	return false
}

func (c *ChargebackScore) MoveTo(next ChargebackScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback score", c.Code)
}

func (c *ChargebackScore) NetTotal() float64 {
	return math.Round(c.UnitPrice*c.Discount*100) / 100
}

func (c *ChargebackScore) Copy() *ChargebackScore {
	return &ChargebackScore{
		Code:      c.Code,
		Label:     c.Label,
		Amount:    c.Amount,
		PromoCode: c.PromoCode,
		UnitPrice: c.UnitPrice,
		Discount:  c.Discount,
		Phone:     c.Phone,
		TaxCode:   c.TaxCode,
		Status:    c.Status,
	}
}

func (c *ChargebackScore) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackScore starts a chargeback score in status planned.
func NewChargebackScore(code string, label string) *ChargebackScore {
	return &ChargebackScore{
		Code:      code,
		Label:     label,
		Amount:    0.0,
		PromoCode: "",
		UnitPrice: 0.0,
		Discount:  0.0,
		Phone:     "",
		TaxCode:   "",
		Status:    ChargebackScoreStatusPlanned,
	}
}

// ChargebackScoreRule is a rule a chargeback score must pass. Check returns its problems, or none.
type ChargebackScoreRule interface {
	Check(item *ChargebackScore) []string
}

type ChargebackScoreRequiredCodeRule struct {
	Message string
}

var _ ChargebackScoreRule = (*ChargebackScoreRequiredCodeRule)(nil)

func (c *ChargebackScoreRequiredCodeRule) Check(item *ChargebackScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackScoreAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackScoreRule = (*ChargebackScoreAmountRangeRule)(nil)

func (c *ChargebackScoreAmountRangeRule) Check(item *ChargebackScore) []string {
	value := item.Amount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackScoreDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackScoreRule = (*ChargebackScoreDiscountRangeRule)(nil)

func (c *ChargebackScoreDiscountRangeRule) Check(item *ChargebackScore) []string {
	value := item.Discount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackScoreRequiredPhoneRule struct {
	Message string
}

var _ ChargebackScoreRule = (*ChargebackScoreRequiredPhoneRule)(nil)

func (c *ChargebackScoreRequiredPhoneRule) Check(item *ChargebackScore) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackScoreRequiredPromoCodeRule struct {
	Message string
}

var _ ChargebackScoreRule = (*ChargebackScoreRequiredPromoCodeRule)(nil)

func (c *ChargebackScoreRequiredPromoCodeRule) Check(item *ChargebackScore) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackScoreValidator runs every rule of a chargeback score.
type ChargebackScoreValidator struct {
	Rules []ChargebackScoreRule
}

func (c *ChargebackScoreValidator) Validate(item *ChargebackScore) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChargebackScoreValidator) RequireValid(item *ChargebackScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackScoreValidator) ValidateAll(items []*ChargebackScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackScoreValidator() *ChargebackScoreValidator {
	return &ChargebackScoreValidator{
		Rules: []ChargebackScoreRule{
			&ChargebackScoreRequiredCodeRule{Message: "chargeback score needs an entry"},
			&ChargebackScoreAmountRangeRule{Min: 9.0, Max: 1621.6},
			&ChargebackScoreDiscountRangeRule{Min: 3.2, Max: 1183.1},
			&ChargebackScoreRequiredPhoneRule{Message: "chargeback score needs this field"},
			&ChargebackScoreRequiredPromoCodeRule{Message: "chargeback score needs this field"},
		},
	}
}

// ChargebackScoreStore keeps chargeback scores by code.
type ChargebackScoreStore interface {
	Find(code string) (*ChargebackScore, bool)
	Save(item *ChargebackScore)
	Remove(code string) bool
	List() []*ChargebackScore
}

// MemoryChargebackScoreStore keeps records in memory, in the order they were first saved.
type MemoryChargebackScoreStore struct {
	Items map[string]*ChargebackScore
	Order []string
}

var _ ChargebackScoreStore = (*MemoryChargebackScoreStore)(nil)

func (m *MemoryChargebackScoreStore) Find(code string) (*ChargebackScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackScoreStore) Save(item *ChargebackScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackScoreStore) Remove(code string) bool {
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

func (m *MemoryChargebackScoreStore) List() []*ChargebackScore {
	out := []*ChargebackScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackScoreStore() ChargebackScoreStore {
	return &MemoryChargebackScoreStore{Items: map[string]*ChargebackScore{}, Order: []string{}}
}

// CachedChargebackScoreStore serves reads from a short-lived cache in front of another store.
type CachedChargebackScoreStore struct {
	Inner  ChargebackScoreStore
	Cache  *cache.TTLCache[*ChargebackScore]
	Hits   int
	Misses int
}

var _ ChargebackScoreStore = (*CachedChargebackScoreStore)(nil)

func (c *CachedChargebackScoreStore) Find(code string) (*ChargebackScore, bool) {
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

func (c *CachedChargebackScoreStore) Save(item *ChargebackScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackScoreStore) List() []*ChargebackScore {
	return c.Inner.List()
}

func NewCachedChargebackScoreStore(inner ChargebackScoreStore, ttl int, clockValue clock.Clock) ChargebackScoreStore {
	return &CachedChargebackScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackScoreQuery selects chargeback scores. Empty fields match all.
type ChargebackScoreQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *ChargebackScoreQuery) Matches(item *ChargebackScore) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackScoreQuery) Apply(items []*ChargebackScore) []*ChargebackScore {
	matched := collections.Filter(items, func(candidate *ChargebackScore) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackScores(store ChargebackScoreStore, query *ChargebackScoreQuery) []*ChargebackScore {
	return query.Apply(store.List())
}

// ChargebackScoreAdjuster is one step of the chargeback score calculation.
type ChargebackScoreAdjuster interface {
	Describe() string
	Adjust(item *ChargebackScore, value float64) float64
}

type RoundingChargebackScoreAdjuster struct {
	Step float64
}

var _ ChargebackScoreAdjuster = (*RoundingChargebackScoreAdjuster)(nil)

func (r *RoundingChargebackScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackScoreAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelChargebackScoreAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackScoreAdjuster = (*LabelChargebackScoreAdjuster)(nil)

func (l *LabelChargebackScoreAdjuster) Describe() string {
	return "by label"
}

func (l *LabelChargebackScoreAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapChargebackScoreAdjuster struct {
	Cap float64
}

var _ ChargebackScoreAdjuster = (*CapChargebackScoreAdjuster)(nil)

func (c *CapChargebackScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackScoreAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	return min(value, c.Cap)
}

type PercentChargebackScoreAdjuster struct {
	Percent float64
}

var _ ChargebackScoreAdjuster = (*PercentChargebackScoreAdjuster)(nil)

func (p *PercentChargebackScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackScoreAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredChargebackScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackScoreAdjuster = (*TieredChargebackScoreAdjuster)(nil)

func (tcsa *TieredChargebackScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredChargebackScoreAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type ChargebackScoreDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackScoreAdjuster = (*ChargebackScoreDiscountOffsetAdjuster)(nil)

func (c *ChargebackScoreDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ChargebackScoreDiscountOffsetAdjuster) Adjust(item *ChargebackScore, value float64) float64 {
	return value + item.Discount*c.Weight
}

// ChargebackScoreEngine runs the chargeback score steps in order and keeps a trace of each.
type ChargebackScoreEngine struct {
	Steps   []ChargebackScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackScoreEngine) Run(item *ChargebackScore) float64 {
	current := item.NetTotal()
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

func (c *ChargebackScoreEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackScoreEngine) EvaluateAll(items []*ChargebackScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackScoreEngine() *ChargebackScoreEngine {
	return &ChargebackScoreEngine{
		Steps: []ChargebackScoreAdjuster{
			&RoundingChargebackScoreAdjuster{Step: 0.05},
			&LabelChargebackScoreAdjuster{Factors: map[string]float64{"retail": 0.76, "north": 0.93}},
			&CapChargebackScoreAdjuster{Cap: 47851.0},
			&PercentChargebackScoreAdjuster{Percent: -6.3},
			&TieredChargebackScoreAdjuster{
				Bounds: []float64{2189.0, 7381.0, 8793.0},
				Rates:  []float64{1.09, 0.87, 1.0},
			},
			&ChargebackScoreDiscountOffsetAdjuster{Weight: 1.09},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 40208.3,
	}
}

// ChargebackScoreView how screens and exports show a chargeback score.
type ChargebackScoreView struct {
	Code        string
	Label       string
	Amount      string
	PromoCode   string
	UnitPrice   string
	Discount    string
	PhoneText   string
	TaxCode     string
	StatusLabel string
}

func ToChargebackScoreView(item *ChargebackScore) *ChargebackScoreView {
	return &ChargebackScoreView{
		Code:        item.Code,
		Label:       item.Label,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		PromoCode:   text.Truncate(item.PromoCode, 40),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PhoneText:   item.Phone,
		TaxCode:     item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackScoreViews(items []*ChargebackScore) []*ChargebackScoreView {
	views := []*ChargebackScoreView{}
	for _, item := range items {
		views = append(views, ToChargebackScoreView(item))
	}
	return views
}

func SumChargebackScoreView(view *ChargebackScoreView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedAmount + parsedUnitPrice + parsedDiscount, nil
}

// ChargebackScoreReport totals of chargeback scores by label.
type ChargebackScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackScoreReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackScoreReport(title string, items []*ChargebackScore, clockValue clock.Clock) *ChargebackScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ChargebackScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChargebackScoreDesk moves chargeback scores through their life cycle and keeps a journal of what it did.
type ChargebackScoreDesk struct {
	Store     ChargebackScoreStore
	Validator *ChargebackScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackScoreEngine
}

func (c *ChargebackScoreDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackScoreDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback score %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackScoreStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ChargebackScoreDesk) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback score %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackScoreStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ChargebackScoreDesk) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback score %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackScoreDesk) Audit(cutoff int) int {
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

func NewChargebackScoreDesk(store ChargebackScoreStore, clockValue clock.Clock) *ChargebackScoreDesk {
	return &ChargebackScoreDesk{
		Store:     store,
		Validator: DefaultChargebackScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackScoreEngine(),
	}
}

// ClassifyChargebackScore names the band a chargeback score score falls in.
func ClassifyChargebackScore(score float64) string {
	if score < 46.5 {
		return "medium"
	}
	if score < 56.1 {
		return "elevated"
	}
	if score < 70.9 {
		return "critical"
	}
	return "low"
}

func ChargebackScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
