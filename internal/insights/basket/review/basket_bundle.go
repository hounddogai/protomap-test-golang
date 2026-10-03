package review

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketBundleStatus where a basket bundle is in its life cycle.
type BasketBundleStatus string

const (
	BasketBundleStatusRequested BasketBundleStatus = "requested"
	BasketBundleStatusGranted   BasketBundleStatus = "granted"
	BasketBundleStatusRevoked   BasketBundleStatus = "revoked"
	BasketBundleStatusExpired   BasketBundleStatus = "expired"
)

// BasketBundle is the record of a basket bundle and its current status.
type BasketBundle struct {
	Code    string
	Label   string
	Country string
	Pinned  bool
	Limit   int
	Status  BasketBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketBundle) IsTerminal() bool {
	switch b.Status {
	case BasketBundleStatusExpired:
		return true
	}
	return false
}

func (b *BasketBundle) CanMoveTo(next BasketBundleStatus) bool {
	switch b.Status {
	case BasketBundleStatusRequested:
		switch next {
		case BasketBundleStatusGranted, BasketBundleStatusExpired:
			return true
		}
		return false
	case BasketBundleStatusGranted:
		return next == BasketBundleStatusRevoked || next == BasketBundleStatusExpired
	case BasketBundleStatusRevoked:
		return next == BasketBundleStatusExpired
	}
	return false
}

func (b *BasketBundle) MoveTo(next BasketBundleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket bundle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BasketBundle) MeasuredValue() float64 {
	return float64(b.Limit)
}

func (b *BasketBundle) Copy() *BasketBundle {
	return &BasketBundle{
		Code:    b.Code,
		Label:   b.Label,
		Country: b.Country,
		Pinned:  b.Pinned,
		Limit:   b.Limit,
		Status:  b.Status,
	}
}

func (b *BasketBundle) GroupKey() string {
	return text.Normalize(b.Country)
}

// NewBasketBundle starts a basket bundle in status requested.
func NewBasketBundle(code string, label string) *BasketBundle {
	return &BasketBundle{
		Code:    code,
		Label:   label,
		Country: "",
		Pinned:  false,
		Limit:   0,
		Status:  BasketBundleStatusRequested,
	}
}

// BasketBundleRule is a rule a basket bundle must pass. Check returns its problems, or none.
type BasketBundleRule interface {
	Check(item *BasketBundle) []string
}

type BasketBundleRequiredCountryRule struct {
	Message string
}

var _ BasketBundleRule = (*BasketBundleRequiredCountryRule)(nil)

func (b *BasketBundleRequiredCountryRule) Check(item *BasketBundle) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketBundleCodePrefixRule struct {
	Prefix string
}

var _ BasketBundleRule = (*BasketBundleCodePrefixRule)(nil)

func (b *BasketBundleCodePrefixRule) Check(item *BasketBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketBundleAllowedCodeRule struct {
	Allowed []string
}

var _ BasketBundleRule = (*BasketBundleAllowedCodeRule)(nil)

func (b *BasketBundleAllowedCodeRule) Check(item *BasketBundle) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type BasketBundleLimitRangeRule struct {
	Min int
	Max int
}

var _ BasketBundleRule = (*BasketBundleLimitRangeRule)(nil)

func (b *BasketBundleLimitRangeRule) Check(item *BasketBundle) []string {
	value := item.Limit
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BasketBundleValidator runs every rule of a basket bundle.
type BasketBundleValidator struct {
	Rules []BasketBundleRule
}

func (b *BasketBundleValidator) Validate(item *BasketBundle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketBundleValidator) RequireValid(item *BasketBundle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketBundleValidator) ValidateAll(items []*BasketBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketBundleValidator() *BasketBundleValidator {
	return &BasketBundleValidator{
		Rules: []BasketBundleRule{
			&BasketBundleRequiredCountryRule{Message: "basket bundle needs a value"},
			&BasketBundleCodePrefixRule{Prefix: "ACM"},
			&BasketBundleAllowedCodeRule{Allowed: []string{"regional", "scheduled", "primary"}},
			&BasketBundleLimitRangeRule{Min: 16, Max: 86400},
		},
	}
}

// BasketBundleStore keeps basket bundles by code.
type BasketBundleStore interface {
	Find(code string) (*BasketBundle, bool)
	Save(item *BasketBundle)
	Remove(code string) bool
	List() []*BasketBundle
}

// MemoryBasketBundleStore keeps records in memory, in the order they were first saved.
type MemoryBasketBundleStore struct {
	Items map[string]*BasketBundle
	Order []string
}

var _ BasketBundleStore = (*MemoryBasketBundleStore)(nil)

func (m *MemoryBasketBundleStore) Find(code string) (*BasketBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketBundleStore) Save(item *BasketBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketBundleStore) Remove(code string) bool {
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

func (m *MemoryBasketBundleStore) List() []*BasketBundle {
	out := []*BasketBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketBundleStore() BasketBundleStore {
	return &MemoryBasketBundleStore{Items: map[string]*BasketBundle{}, Order: []string{}}
}

// CachedBasketBundleStore serves reads from a short-lived cache in front of another store.
type CachedBasketBundleStore struct {
	Inner  BasketBundleStore
	Cache  *cache.TTLCache[*BasketBundle]
	Hits   int
	Misses int
}

var _ BasketBundleStore = (*CachedBasketBundleStore)(nil)

func (c *CachedBasketBundleStore) Find(code string) (*BasketBundle, bool) {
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

func (c *CachedBasketBundleStore) Save(item *BasketBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketBundleStore) List() []*BasketBundle {
	return c.Inner.List()
}

func NewCachedBasketBundleStore(inner BasketBundleStore, ttl int, clockValue clock.Clock) BasketBundleStore {
	return &CachedBasketBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketBundleQuery selects basket bundles. Empty fields match all.
type BasketBundleQuery struct {
	Country  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (b *BasketBundleQuery) Matches(item *BasketBundle) bool {
	if b.Country != "" && text.Normalize(item.Country) != text.Normalize(b.Country) {
		return false
	}
	if item.Limit < b.MinLimit {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketBundleQuery) Apply(items []*BasketBundle) []*BasketBundle {
	matched := collections.Filter(items, func(candidate *BasketBundle) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketBundles(store BasketBundleStore, query *BasketBundleQuery) []*BasketBundle {
	return query.Apply(store.List())
}

// BasketBundleModifier is one step of the basket bundle calculation.
type BasketBundleModifier interface {
	Describe() string
	Adjust(item *BasketBundle, value float64) float64
}

type FlaggedBasketBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketBundleModifier = (*FlaggedBasketBundleAdjuster)(nil)

func (f *FlaggedBasketBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketBundleAdjuster) Adjust(item *BasketBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type BasketBundleLimitOffsetAdjuster struct {
	Weight float64
}

var _ BasketBundleModifier = (*BasketBundleLimitOffsetAdjuster)(nil)

func (b *BasketBundleLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", b.Weight)
}

func (b *BasketBundleLimitOffsetAdjuster) Adjust(item *BasketBundle, value float64) float64 {
	return value + float64(item.Limit)*b.Weight
}

type PercentBasketBundleAdjuster struct {
	Percent float64
}

var _ BasketBundleModifier = (*PercentBasketBundleAdjuster)(nil)

func (p *PercentBasketBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketBundleAdjuster) Adjust(item *BasketBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBasketBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketBundleModifier = (*TieredBasketBundleAdjuster)(nil)

func (tbba *TieredBasketBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbba.Bounds))
}

func (tbba *TieredBasketBundleAdjuster) Adjust(item *BasketBundle, value float64) float64 {
	for index := range len(tbba.Bounds) {
		if value <= tbba.Bounds[index] && index < len(tbba.Rates) {
			return value * tbba.Rates[index]
		}
	}
	return value
}

// BasketBundleEngine runs the basket bundle steps in order and keeps a trace of each.
type BasketBundleEngine struct {
	Steps   []BasketBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketBundleEngine) Evaluate(item *BasketBundle) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketBundleEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketBundleEngine) EvaluateAll(items []*BasketBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketBundleEngine(flagsValue *flags.Registry) *BasketBundleEngine {
	return &BasketBundleEngine{
		Steps: []BasketBundleModifier{
			&FlaggedBasketBundleAdjuster{Flags: flagsValue, Flag: "basket-bundle-lenient", Percent: -3.4},
			&BasketBundleLimitOffsetAdjuster{Weight: 1.02},
			&PercentBasketBundleAdjuster{Percent: -7.6},
			&TieredBasketBundleAdjuster{Bounds: []float64{1972.0, 5402.0}, Rates: []float64{1.18, 1.09}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 86777.2,
	}
}

// BasketBundleView how screens and exports show a basket bundle.
type BasketBundleView struct {
	Code        string
	LabelText   string
	Country     string
	Pinned      string
	Limit       string
	StatusLabel string
}

func ToBasketBundleView(item *BasketBundle) *BasketBundleView {
	return &BasketBundleView{
		Code:        item.Code,
		LabelText:   item.Label,
		Country:     text.Truncate(item.Country, 120),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Limit:       strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBasketBundleViews(items []*BasketBundle) []*BasketBundleView {
	views := []*BasketBundleView{}
	for _, item := range items {
		views = append(views, ToBasketBundleView(item))
	}
	return views
}

func SumBasketBundleView(view *BasketBundleView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLimit), nil
}

// BasketBundleReport totals of basket bundles by country.
type BasketBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketBundleReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketBundleReport(title string, items []*BasketBundle, clockValue clock.Clock) *BasketBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &BasketBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeBasketBundleCode puts a basket bundle code in its canonical BB- form.
func NormalizeBasketBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BB-") {
		return clean
	}
	return fmt.Sprintf("BB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyBasketBundle names the band a basket bundle score falls in.
func ClassifyBasketBundle(score float64) string {
	if score < 15.3 {
		return "low"
	}
	if score < 16.8 {
		return "critical"
	}
	if score < 99.1 {
		return "medium"
	}
	if score < 99.2 {
		return "ok"
	}
	return "elevated"
}
