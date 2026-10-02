package audit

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

// FeeNoticeStatus where a fee notice is in its life cycle.
type FeeNoticeStatus string

const (
	FeeNoticeStatusCreated   FeeNoticeStatus = "created"
	FeeNoticeStatusValidated FeeNoticeStatus = "validated"
	FeeNoticeStatusPublished FeeNoticeStatus = "published"
	FeeNoticeStatusRetired   FeeNoticeStatus = "retired"
)

// FeeNotice is a fee notice as the fee team keeps it.
type FeeNotice struct {
	Code        string
	Title       string
	Label       string
	Attributes  map[string]string
	Summary     string
	Description string
	Active      bool
	BasketSize  int
	Name        string
	CreatedAt   int
	Status      FeeNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeNotice) IsTerminal() bool {
	switch f.Status {
	case FeeNoticeStatusRetired:
		return true
	}
	return false
}

func (f *FeeNotice) CanMoveTo(next FeeNoticeStatus) bool {
	switch f.Status {
	case FeeNoticeStatusCreated:
		switch next {
		case FeeNoticeStatusValidated, FeeNoticeStatusRetired:
			return true
		}
		return false
	case FeeNoticeStatusValidated:
		switch next {
		case FeeNoticeStatusPublished:
			return true
		}
		return false
	case FeeNoticeStatusPublished:
		return next == FeeNoticeStatusRetired
	}
	return false
}

func (f *FeeNotice) MoveTo(next FeeNoticeStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee notice %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FeeNotice) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FeeNotice) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FeeNotice) EffectiveValue() float64 {
	return math.Round((float64(f.BasketSize)-float64(f.CreatedAt))*100) / 100
}

func (f *FeeNotice) Copy() *FeeNotice {
	return &FeeNotice{
		Code:        f.Code,
		Title:       f.Title,
		Label:       f.Label,
		Attributes:  f.Attributes,
		Summary:     f.Summary,
		Description: f.Description,
		Active:      f.Active,
		BasketSize:  f.BasketSize,
		Name:        f.Name,
		CreatedAt:   f.CreatedAt,
		Status:      f.Status,
	}
}

func (f *FeeNotice) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFeeNotice starts a fee notice in status created.
func NewFeeNotice(code string, title string) *FeeNotice {
	return &FeeNotice{
		Code:        code,
		Title:       title,
		Label:       "",
		Attributes:  map[string]string{},
		Summary:     "",
		Description: "",
		Active:      false,
		BasketSize:  0,
		Name:        "",
		CreatedAt:   0,
		Status:      FeeNoticeStatusCreated,
	}
}

// FeeNoticeRule is a rule a fee notice must pass. Check returns its problems, or none.
type FeeNoticeRule interface {
	Check(item *FeeNotice) []string
}

type FeeNoticeRequiredSummaryRule struct {
	Message string
}

var _ FeeNoticeRule = (*FeeNoticeRequiredSummaryRule)(nil)

func (f *FeeNoticeRequiredSummaryRule) Check(item *FeeNotice) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeNoticeCodePrefixRule struct {
	Prefix string
}

var _ FeeNoticeRule = (*FeeNoticeCodePrefixRule)(nil)

func (f *FeeNoticeCodePrefixRule) Check(item *FeeNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeNoticeRequiredLabelRule struct {
	Message string
}

var _ FeeNoticeRule = (*FeeNoticeRequiredLabelRule)(nil)

func (f *FeeNoticeRequiredLabelRule) Check(item *FeeNotice) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ FeeNoticeRule = (*FeeNoticeAllowedCodeRule)(nil)

func (f *FeeNoticeAllowedCodeRule) Check(item *FeeNotice) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// FeeNoticeValidator runs every rule of a fee notice.
type FeeNoticeValidator struct {
	Rules []FeeNoticeRule
}

func (f *FeeNoticeValidator) Validate(item *FeeNotice) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeNoticeValidator) RequireValid(item *FeeNotice) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeNoticeValidator) ValidateAll(items []*FeeNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeNoticeValidator() *FeeNoticeValidator {
	return &FeeNoticeValidator{
		Rules: []FeeNoticeRule{
			&FeeNoticeRequiredSummaryRule{Message: "fee notice needs a value"},
			&FeeNoticeCodePrefixRule{Prefix: "OPS"},
			&FeeNoticeRequiredLabelRule{Message: "fee notice needs this field"},
			&FeeNoticeAllowedCodeRule{Allowed: []string{"tiered"}},
		},
	}
}

// FeeNoticeStore keeps fee notices by code.
type FeeNoticeStore interface {
	Find(code string) (*FeeNotice, bool)
	Save(item *FeeNotice)
	Remove(code string) bool
	List() []*FeeNotice
}

// MemoryFeeNoticeStore keeps records in memory, in the order they were first saved.
type MemoryFeeNoticeStore struct {
	Items map[string]*FeeNotice
	Order []string
}

var _ FeeNoticeStore = (*MemoryFeeNoticeStore)(nil)

func (m *MemoryFeeNoticeStore) Find(code string) (*FeeNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeNoticeStore) Save(item *FeeNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeNoticeStore) Remove(code string) bool {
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

func (m *MemoryFeeNoticeStore) List() []*FeeNotice {
	out := []*FeeNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeNoticeStore() FeeNoticeStore {
	return &MemoryFeeNoticeStore{Items: map[string]*FeeNotice{}, Order: []string{}}
}

// CachedFeeNoticeStore serves reads from a short-lived cache in front of another store.
type CachedFeeNoticeStore struct {
	Inner  FeeNoticeStore
	Cache  *cache.TTLCache[*FeeNotice]
	Hits   int
	Misses int
}

var _ FeeNoticeStore = (*CachedFeeNoticeStore)(nil)

func (c *CachedFeeNoticeStore) Find(code string) (*FeeNotice, bool) {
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

func (c *CachedFeeNoticeStore) Save(item *FeeNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeNoticeStore) List() []*FeeNotice {
	return c.Inner.List()
}

func NewCachedFeeNoticeStore(inner FeeNoticeStore, ttl int, clockValue clock.Clock) FeeNoticeStore {
	return &CachedFeeNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeNoticeQuery selects fee notices. Empty fields match all.
type FeeNoticeQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (f *FeeNoticeQuery) Matches(item *FeeNotice) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.BasketSize < f.MinBasketSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeNoticeQuery) Apply(items []*FeeNotice) []*FeeNotice {
	matched := collections.Filter(items, func(candidate *FeeNotice) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeNotices(store FeeNoticeStore, query *FeeNoticeQuery) []*FeeNotice {
	return query.Apply(store.List())
}

// FeeNoticeModifier is one step of the fee notice calculation.
type FeeNoticeModifier interface {
	Describe() string
	Adjust(item *FeeNotice, value float64) float64
}

type RoundingFeeNoticeAdjuster struct {
	Step float64
}

var _ FeeNoticeModifier = (*RoundingFeeNoticeAdjuster)(nil)

func (r *RoundingFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeNoticeAdjuster) Adjust(item *FeeNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFeeNoticeAdjuster struct {
	Cap float64
}

var _ FeeNoticeModifier = (*CapFeeNoticeAdjuster)(nil)

func (c *CapFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeNoticeAdjuster) Adjust(item *FeeNotice, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFeeNoticeAdjuster struct {
	Percent float64
}

var _ FeeNoticeModifier = (*PercentFeeNoticeAdjuster)(nil)

func (p *PercentFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeNoticeAdjuster) Adjust(item *FeeNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFeeNoticeAdjuster struct {
	Minimum float64
}

var _ FeeNoticeModifier = (*MinimumFeeNoticeAdjuster)(nil)

func (m *MinimumFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeNoticeAdjuster) Adjust(item *FeeNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleFeeNoticeAdjuster struct {
	Factors map[string]float64
}

var _ FeeNoticeModifier = (*TitleFeeNoticeAdjuster)(nil)

func (tfna *TitleFeeNoticeAdjuster) Describe() string {
	return "by title"
}

func (tfna *TitleFeeNoticeAdjuster) Adjust(item *FeeNotice, value float64) float64 {
	factor, ok := tfna.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FeeNoticeEngine runs the fee notice steps in order and keeps a trace of each.
type FeeNoticeEngine struct {
	Steps   []FeeNoticeModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeNoticeEngine) Evaluate(item *FeeNotice) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeNoticeEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeNoticeEngine) EvaluateAll(items []*FeeNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeNoticeEngine() *FeeNoticeEngine {
	return &FeeNoticeEngine{
		Steps: []FeeNoticeModifier{
			&RoundingFeeNoticeAdjuster{Step: 5.0},
			&CapFeeNoticeAdjuster{Cap: 26700.0},
			&PercentFeeNoticeAdjuster{Percent: -1.6},
			&MinimumFeeNoticeAdjuster{Minimum: 45.5},
			&TitleFeeNoticeAdjuster{Factors: map[string]float64{"north": 1.05}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 11120.8,
	}
}

// FeeNoticeReport totals of fee notices by title.
type FeeNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeNoticeReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeNoticeReport(title string, items []*FeeNotice, clockValue clock.Clock) *FeeNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &FeeNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyFeeNotice names the band a fee notice score falls in.
func ClassifyFeeNotice(score float64) string {
	if score < 16.3 {
		return "watch"
	}
	if score < 51.7 {
		return "high"
	}
	if score < 70.4 {
		return "medium"
	}
	return "minimal"
}

// ProbeFeeNotice runs the default retry policy against a probe that succeeds late.
func ProbeFeeNotice() int {
	policy := retry.DefaultPolicy("fee-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
