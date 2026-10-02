package holdsummary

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

// PayoutHoldEntryStatus where a payout hold entry is in its life cycle.
type PayoutHoldEntryStatus string

const (
	PayoutHoldEntryStatusCreated   PayoutHoldEntryStatus = "created"
	PayoutHoldEntryStatusValidated PayoutHoldEntryStatus = "validated"
	PayoutHoldEntryStatusPublished PayoutHoldEntryStatus = "published"
	PayoutHoldEntryStatusRetired   PayoutHoldEntryStatus = "retired"
)

// PayoutHoldEntry is a payout hold entry. Its code is unique within a tenant.
type PayoutHoldEntry struct {
	Code      string
	Name      string
	SKU       string
	Margin    float64
	Ceiling   float64
	Tags      []string
	PromoCode string
	Ratio     float64
	Revision  int
	Status    PayoutHoldEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldEntry) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldEntryStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldEntry) CanMoveTo(next PayoutHoldEntryStatus) bool {
	switch p.Status {
	case PayoutHoldEntryStatusCreated:
		return next == PayoutHoldEntryStatusValidated
	case PayoutHoldEntryStatusValidated:
		switch next {
		case PayoutHoldEntryStatusRetired:
			return true
		}
		return false
	case PayoutHoldEntryStatusPublished:
		switch next {
		case PayoutHoldEntryStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldEntry) MoveTo(next PayoutHoldEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PayoutHoldEntry) Label() string {
	return fmt.Sprintf("%v %v", "payout hold entry", p.Code)
}

func (p *PayoutHoldEntry) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldEntry) EffectiveVolume() float64 {
	return math.Round(float64(p.Revision)*p.Margin*100) / 100
}

func (p *PayoutHoldEntry) Copy() *PayoutHoldEntry {
	return &PayoutHoldEntry{
		Code:      p.Code,
		Name:      p.Name,
		SKU:       p.SKU,
		Margin:    p.Margin,
		Ceiling:   p.Ceiling,
		Tags:      p.Tags,
		PromoCode: p.PromoCode,
		Ratio:     p.Ratio,
		Revision:  p.Revision,
		Status:    p.Status,
	}
}

func (p *PayoutHoldEntry) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPayoutHoldEntry starts a payout hold entry in status created.
func NewPayoutHoldEntry(code string, name string) *PayoutHoldEntry {
	return &PayoutHoldEntry{
		Code:      code,
		Name:      name,
		SKU:       "",
		Margin:    0.0,
		Ceiling:   0.0,
		Tags:      []string{},
		PromoCode: "",
		Ratio:     0.0,
		Revision:  0,
		Status:    PayoutHoldEntryStatusCreated,
	}
}

// PayoutHoldEntryRule is a rule a payout hold entry must pass. Check returns its problems, or none.
type PayoutHoldEntryRule interface {
	Check(item *PayoutHoldEntry) []string
}

type PayoutHoldEntryRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldEntryRule = (*PayoutHoldEntryRatioRangeRule)(nil)

func (p *PayoutHoldEntryRatioRangeRule) Check(item *PayoutHoldEntry) []string {
	value := item.Ratio
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldEntryCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldEntryRule = (*PayoutHoldEntryCodePrefixRule)(nil)

func (p *PayoutHoldEntryCodePrefixRule) Check(item *PayoutHoldEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PayoutHoldEntryRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldEntryRule = (*PayoutHoldEntryRequiredCodeRule)(nil)

func (p *PayoutHoldEntryRequiredCodeRule) Check(item *PayoutHoldEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldEntryRequiredPromoCodeRule struct {
	Message string
}

var _ PayoutHoldEntryRule = (*PayoutHoldEntryRequiredPromoCodeRule)(nil)

func (p *PayoutHoldEntryRequiredPromoCodeRule) Check(item *PayoutHoldEntry) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldEntryValidator runs every rule of a payout hold entry.
type PayoutHoldEntryValidator struct {
	Rules []PayoutHoldEntryRule
}

func (p *PayoutHoldEntryValidator) Validate(item *PayoutHoldEntry) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldEntryValidator) RequireValid(item *PayoutHoldEntry) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldEntryValidator) ValidateAll(items []*PayoutHoldEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldEntryValidator() *PayoutHoldEntryValidator {
	return &PayoutHoldEntryValidator{
		Rules: []PayoutHoldEntryRule{
			&PayoutHoldEntryRatioRangeRule{Min: 6.3, Max: 3693.5},
			&PayoutHoldEntryCodePrefixRule{Prefix: "OPS"},
			&PayoutHoldEntryRequiredCodeRule{Message: "payout hold entry needs this field"},
			&PayoutHoldEntryRequiredPromoCodeRule{Message: "payout hold entry needs a value"},
		},
	}
}

// PayoutHoldEntryStore keeps payout hold entries by code.
type PayoutHoldEntryStore interface {
	Find(code string) (*PayoutHoldEntry, bool)
	Save(item *PayoutHoldEntry)
	Remove(code string) bool
	List() []*PayoutHoldEntry
}

// MemoryPayoutHoldEntryStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldEntryStore struct {
	Items map[string]*PayoutHoldEntry
	Order []string
}

var _ PayoutHoldEntryStore = (*MemoryPayoutHoldEntryStore)(nil)

func (m *MemoryPayoutHoldEntryStore) Find(code string) (*PayoutHoldEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldEntryStore) Save(item *PayoutHoldEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldEntryStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldEntryStore) List() []*PayoutHoldEntry {
	out := []*PayoutHoldEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldEntryStore() PayoutHoldEntryStore {
	return &MemoryPayoutHoldEntryStore{Items: map[string]*PayoutHoldEntry{}, Order: []string{}}
}

// CachedPayoutHoldEntryStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldEntryStore struct {
	Inner  PayoutHoldEntryStore
	Cache  *cache.TTLCache[*PayoutHoldEntry]
	Hits   int
	Misses int
}

var _ PayoutHoldEntryStore = (*CachedPayoutHoldEntryStore)(nil)

func (c *CachedPayoutHoldEntryStore) Find(code string) (*PayoutHoldEntry, bool) {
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

func (c *CachedPayoutHoldEntryStore) Save(item *PayoutHoldEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldEntryStore) List() []*PayoutHoldEntry {
	return c.Inner.List()
}

func NewCachedPayoutHoldEntryStore(inner PayoutHoldEntryStore, ttl int, clockValue clock.Clock) PayoutHoldEntryStore {
	return &CachedPayoutHoldEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldEntryQuery selects payout hold entries. Empty fields match all.
type PayoutHoldEntryQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldEntryQuery) Matches(item *PayoutHoldEntry) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldEntryQuery) Apply(items []*PayoutHoldEntry) []*PayoutHoldEntry {
	matched := collections.Filter(items, func(candidate *PayoutHoldEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldEntries(store PayoutHoldEntryStore, query *PayoutHoldEntryQuery) []*PayoutHoldEntry {
	return query.Apply(store.List())
}

// PayoutHoldEntryAdjuster is one step of the payout hold entry calculation.
type PayoutHoldEntryAdjuster interface {
	Describe() string
	Adjust(item *PayoutHoldEntry, value float64) float64
}

type PayoutHoldEntryRevisionOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldEntryAdjuster = (*PayoutHoldEntryRevisionOffsetAdjuster)(nil)

func (p *PayoutHoldEntryRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", p.Weight)
}

func (p *PayoutHoldEntryRevisionOffsetAdjuster) Adjust(item *PayoutHoldEntry, value float64) float64 {
	return value + float64(item.Revision)*p.Weight
}

type FlaggedPayoutHoldEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldEntryAdjuster = (*FlaggedPayoutHoldEntryAdjuster)(nil)

func (f *FlaggedPayoutHoldEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldEntryAdjuster) Adjust(item *PayoutHoldEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPayoutHoldEntryAdjuster struct {
	Minimum float64
}

var _ PayoutHoldEntryAdjuster = (*MinimumPayoutHoldEntryAdjuster)(nil)

func (m *MinimumPayoutHoldEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldEntryAdjuster) Adjust(item *PayoutHoldEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPayoutHoldEntryAdjuster struct {
	Step float64
}

var _ PayoutHoldEntryAdjuster = (*RoundingPayoutHoldEntryAdjuster)(nil)

func (r *RoundingPayoutHoldEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldEntryAdjuster) Adjust(item *PayoutHoldEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PayoutHoldEntryEngine runs the payout hold entry steps in order and keeps a trace of each.
type PayoutHoldEntryEngine struct {
	Steps   []PayoutHoldEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldEntryEngine) Compute(item *PayoutHoldEntry) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldEntryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldEntryEngine) EvaluateAll(items []*PayoutHoldEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPayoutHoldEntryEngine(flagsValue *flags.Registry) *PayoutHoldEntryEngine {
	return &PayoutHoldEntryEngine{
		Steps: []PayoutHoldEntryAdjuster{
			&PayoutHoldEntryRevisionOffsetAdjuster{Weight: 0.51},
			&FlaggedPayoutHoldEntryAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-entry-scheduled",
				Percent: -7.1,
			},
			&MinimumPayoutHoldEntryAdjuster{Minimum: 33.7},
			&RoundingPayoutHoldEntryAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 98459.2,
	}
}

// PayoutHoldEntryView how screens and exports show a payout hold entry.
type PayoutHoldEntryView struct {
	Code        string
	Name        string
	SKU         string
	Margin      string
	Ceiling     string
	PromoCode   string
	RatioText   string
	Revision    string
	StatusLabel string
}

func ToPayoutHoldEntryView(item *PayoutHoldEntry) *PayoutHoldEntryView {
	return &PayoutHoldEntryView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		SKU:         text.Truncate(item.SKU, 40),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldEntryViews(items []*PayoutHoldEntry) []*PayoutHoldEntryView {
	views := []*PayoutHoldEntryView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldEntryView(item))
	}
	return views
}

func SumPayoutHoldEntryView(view *PayoutHoldEntryView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMargin + parsedCeiling + parsedRatio, nil
}

// NormalizePayoutHoldEntryCode puts a payout hold entry code in its canonical PHE- form.
func NormalizePayoutHoldEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHE-") {
		return clean
	}
	return fmt.Sprintf("PHE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PayoutHoldEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func PayoutHoldEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PayoutHoldEntryBudgetFit counts how many amounts fit in a budget of 79998.0, in order.
func PayoutHoldEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 79998.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
