// Package adjustment holds the buy box adjustment records of marketplace's buy box work, and the rules,
// stores, and calculations around them.
package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxAdjustmentStatus where a buy box adjustment is in its life cycle.
type BuyBoxAdjustmentStatus string

const (
	BuyBoxAdjustmentStatusRequested BuyBoxAdjustmentStatus = "requested"
	BuyBoxAdjustmentStatusGranted   BuyBoxAdjustmentStatus = "granted"
	BuyBoxAdjustmentStatusRevoked   BuyBoxAdjustmentStatus = "revoked"
	BuyBoxAdjustmentStatusExpired   BuyBoxAdjustmentStatus = "expired"
)

// BuyBoxAdjustment is the record of a buy box adjustment and its current status.
type BuyBoxAdjustment struct {
	Code       string
	Name       string
	WindowDays int
	TaxCode    string
	Discount   float64
	Attempts   int
	Status     BuyBoxAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxAdjustment) IsTerminal() bool {
	switch b.Status {
	case BuyBoxAdjustmentStatusExpired:
		return true
	}
	return false
}

func (b *BuyBoxAdjustment) CanMoveTo(next BuyBoxAdjustmentStatus) bool {
	switch b.Status {
	case BuyBoxAdjustmentStatusRequested:
		switch next {
		case BuyBoxAdjustmentStatusRevoked:
			return true
		}
		return false
	case BuyBoxAdjustmentStatusGranted:
		switch next {
		case BuyBoxAdjustmentStatusExpired:
			return true
		}
		return false
	case BuyBoxAdjustmentStatusRevoked:
		switch next {
		case BuyBoxAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxAdjustment) MoveTo(next BuyBoxAdjustmentStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box adjustment %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Name)
}

func (b *BuyBoxAdjustment) AdjustedValue() float64 {
	return math.Round((b.Discount+float64(b.WindowDays))*100) / 100
}

func (b *BuyBoxAdjustment) Copy() *BuyBoxAdjustment {
	return &BuyBoxAdjustment{
		Code:       b.Code,
		Name:       b.Name,
		WindowDays: b.WindowDays,
		TaxCode:    b.TaxCode,
		Discount:   b.Discount,
		Attempts:   b.Attempts,
		Status:     b.Status,
	}
}

func (b *BuyBoxAdjustment) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBuyBoxAdjustment starts a buy box adjustment in status requested.
func NewBuyBoxAdjustment(code string, name string) *BuyBoxAdjustment {
	return &BuyBoxAdjustment{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		TaxCode:    "",
		Discount:   0.0,
		Attempts:   0,
		Status:     BuyBoxAdjustmentStatusRequested,
	}
}

// BuyBoxAdjustmentRule is a rule a buy box adjustment must pass. Check returns its problems, or none.
type BuyBoxAdjustmentRule interface {
	Check(item *BuyBoxAdjustment) []string
}

type BuyBoxAdjustmentRequiredNameRule struct {
	Message string
}

var _ BuyBoxAdjustmentRule = (*BuyBoxAdjustmentRequiredNameRule)(nil)

func (b *BuyBoxAdjustmentRequiredNameRule) Check(item *BuyBoxAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxAdjustmentRequiredTaxCodeRule struct {
	Message string
}

var _ BuyBoxAdjustmentRule = (*BuyBoxAdjustmentRequiredTaxCodeRule)(nil)

func (b *BuyBoxAdjustmentRequiredTaxCodeRule) Check(item *BuyBoxAdjustment) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxAdjustmentWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxAdjustmentRule = (*BuyBoxAdjustmentWindowDaysRangeRule)(nil)

func (b *BuyBoxAdjustmentWindowDaysRangeRule) Check(item *BuyBoxAdjustment) []string {
	value := item.WindowDays
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, b.Max))
	}
	return problems
}

// BuyBoxAdjustmentValidator runs every rule of a buy box adjustment.
type BuyBoxAdjustmentValidator struct {
	Rules []BuyBoxAdjustmentRule
}

func (b *BuyBoxAdjustmentValidator) Validate(item *BuyBoxAdjustment) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxAdjustmentValidator) RequireValid(item *BuyBoxAdjustment) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxAdjustmentValidator) ValidateAll(items []*BuyBoxAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxAdjustmentValidator() *BuyBoxAdjustmentValidator {
	return &BuyBoxAdjustmentValidator{
		Rules: []BuyBoxAdjustmentRule{
			&BuyBoxAdjustmentRequiredNameRule{Message: "buy box adjustment needs an entry"},
			&BuyBoxAdjustmentRequiredTaxCodeRule{Message: "buy box adjustment needs an entry"},
			&BuyBoxAdjustmentWindowDaysRangeRule{Min: 32, Max: 86400},
		},
	}
}

// BuyBoxAdjustmentStore keeps buy box adjustments by code.
type BuyBoxAdjustmentStore interface {
	Find(code string) (*BuyBoxAdjustment, bool)
	Save(item *BuyBoxAdjustment)
	Remove(code string) bool
	List() []*BuyBoxAdjustment
}

// MemoryBuyBoxAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxAdjustmentStore struct {
	Items map[string]*BuyBoxAdjustment
	Order []string
}

var _ BuyBoxAdjustmentStore = (*MemoryBuyBoxAdjustmentStore)(nil)

func (m *MemoryBuyBoxAdjustmentStore) Find(code string) (*BuyBoxAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxAdjustmentStore) Save(item *BuyBoxAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxAdjustmentStore) List() []*BuyBoxAdjustment {
	out := []*BuyBoxAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxAdjustmentStore() BuyBoxAdjustmentStore {
	return &MemoryBuyBoxAdjustmentStore{Items: map[string]*BuyBoxAdjustment{}, Order: []string{}}
}

// CachedBuyBoxAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxAdjustmentStore struct {
	Inner  BuyBoxAdjustmentStore
	Cache  *cache.TTLCache[*BuyBoxAdjustment]
	Hits   int
	Misses int
}

var _ BuyBoxAdjustmentStore = (*CachedBuyBoxAdjustmentStore)(nil)

func (c *CachedBuyBoxAdjustmentStore) Find(code string) (*BuyBoxAdjustment, bool) {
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

func (c *CachedBuyBoxAdjustmentStore) Save(item *BuyBoxAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxAdjustmentStore) List() []*BuyBoxAdjustment {
	return c.Inner.List()
}

func NewCachedBuyBoxAdjustmentStore(inner BuyBoxAdjustmentStore, ttl int, clockValue clock.Clock) BuyBoxAdjustmentStore {
	return &CachedBuyBoxAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxAdjustmentQuery selects buy box adjustments. Empty fields match all.
type BuyBoxAdjustmentQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (b *BuyBoxAdjustmentQuery) Matches(item *BuyBoxAdjustment) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.WindowDays < b.MinWindowDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxAdjustmentQuery) Apply(items []*BuyBoxAdjustment) []*BuyBoxAdjustment {
	matched := collections.Filter(items, func(candidate *BuyBoxAdjustment) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxAdjustments(store BuyBoxAdjustmentStore, query *BuyBoxAdjustmentQuery) []*BuyBoxAdjustment {
	return query.Apply(store.List())
}

// BuyBoxAdjustmentAdjuster is one step of the buy box adjustment calculation.
type BuyBoxAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *BuyBoxAdjustment, value float64) float64
}

type MinimumBuyBoxAdjustmentAdjuster struct {
	Minimum float64
}

var _ BuyBoxAdjustmentAdjuster = (*MinimumBuyBoxAdjustmentAdjuster)(nil)

func (m *MinimumBuyBoxAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxAdjustmentAdjuster) Adjust(item *BuyBoxAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredBuyBoxAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxAdjustmentAdjuster = (*TieredBuyBoxAdjustmentAdjuster)(nil)

func (tbbaa *TieredBuyBoxAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbaa.Bounds))
}

func (tbbaa *TieredBuyBoxAdjustmentAdjuster) Adjust(item *BuyBoxAdjustment, value float64) float64 {
	for index := range len(tbbaa.Bounds) {
		if value <= tbbaa.Bounds[index] && index < len(tbbaa.Rates) {
			return value * tbbaa.Rates[index]
		}
	}
	return value
}

type NameBuyBoxAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ BuyBoxAdjustmentAdjuster = (*NameBuyBoxAdjustmentAdjuster)(nil)

func (n *NameBuyBoxAdjustmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameBuyBoxAdjustmentAdjuster) Adjust(item *BuyBoxAdjustment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedBuyBoxAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxAdjustmentAdjuster = (*FlaggedBuyBoxAdjustmentAdjuster)(nil)

func (f *FlaggedBuyBoxAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxAdjustmentAdjuster) Adjust(item *BuyBoxAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingBuyBoxAdjustmentAdjuster struct {
	Step float64
}

var _ BuyBoxAdjustmentAdjuster = (*RoundingBuyBoxAdjustmentAdjuster)(nil)

func (r *RoundingBuyBoxAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxAdjustmentAdjuster) Adjust(item *BuyBoxAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BuyBoxAdjustmentEngine runs the buy box adjustment steps in order and keeps a trace of each.
type BuyBoxAdjustmentEngine struct {
	Steps   []BuyBoxAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxAdjustmentEngine) Run(item *BuyBoxAdjustment) float64 {
	current := item.AdjustedValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxAdjustmentEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxAdjustmentEngine) EvaluateAll(items []*BuyBoxAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBuyBoxAdjustmentEngine(flagsValue *flags.Registry) *BuyBoxAdjustmentEngine {
	return &BuyBoxAdjustmentEngine{
		Steps: []BuyBoxAdjustmentAdjuster{
			&MinimumBuyBoxAdjustmentAdjuster{Minimum: 9.5},
			&TieredBuyBoxAdjustmentAdjuster{
				Bounds: []float64{3348.0, 5423.0, 6980.0},
				Rates:  []float64{0.85, 1.15, 1.15},
			},
			&NameBuyBoxAdjustmentAdjuster{Factors: map[string]float64{"south": 0.73}},
			&FlaggedBuyBoxAdjustmentAdjuster{Flags: flagsValue, Flag: "buy-box-adjustment-global", Percent: 7.7},
			&RoundingBuyBoxAdjustmentAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 84267.0,
	}
}

// BuyBoxAdjustmentView how screens and exports show a buy box adjustment.
type BuyBoxAdjustmentView struct {
	Code           string
	Name           string
	WindowDaysText string
	TaxCode        string
	Discount       string
	Attempts       string
	StatusLabel    string
}

func ToBuyBoxAdjustmentView(item *BuyBoxAdjustment) *BuyBoxAdjustmentView {
	return &BuyBoxAdjustmentView{
		Code:           item.Code,
		Name:           item.Name,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		TaxCode:        text.Truncate(item.TaxCode, 120),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Attempts:       strconv.Itoa(item.Attempts),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxAdjustmentViews(items []*BuyBoxAdjustment) []*BuyBoxAdjustmentView {
	views := []*BuyBoxAdjustmentView{}
	for _, item := range items {
		views = append(views, ToBuyBoxAdjustmentView(item))
	}
	return views
}

func SumBuyBoxAdjustmentView(view *BuyBoxAdjustmentView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedWindowDays) + parsedDiscount + float64(parsedAttempts), nil
}

func BuyBoxAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ClassifyBuyBoxAdjustment names the band a buy box adjustment score falls in.
func ClassifyBuyBoxAdjustment(score float64) string {
	if score < 42.0 {
		return "medium"
	}
	if score < 66.6 {
		return "low"
	}
	if score < 93.2 {
		return "elevated"
	}
	if score < 100.0 {
		return "critical"
	}
	return "minimal"
}

// NormalizeBuyBoxAdjustmentCode puts a buy box adjustment code in its canonical BBA- form.
func NormalizeBuyBoxAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBA-") {
		return clean
	}
	return fmt.Sprintf("BBA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeBuyBoxAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
