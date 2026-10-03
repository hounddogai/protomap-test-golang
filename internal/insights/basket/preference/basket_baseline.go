package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketBaselineStatus where a basket baseline is in its life cycle.
type BasketBaselineStatus string

const (
	BasketBaselineStatusCreated   BasketBaselineStatus = "created"
	BasketBaselineStatusValidated BasketBaselineStatus = "validated"
	BasketBaselineStatusPublished BasketBaselineStatus = "published"
	BasketBaselineStatusRetired   BasketBaselineStatus = "retired"
)

// BasketBaseline is a basket baseline. Its code is unique within a tenant.
type BasketBaseline struct {
	Code     string
	Title    string
	Channel  string
	Margin   float64
	Rate     float64
	Country  string
	StartsAt int
	VendorID string
	Locale   string
	Archived bool
	Status   BasketBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketBaseline) IsTerminal() bool {
	switch b.Status {
	case BasketBaselineStatusRetired:
		return true
	}
	return false
}

func (b *BasketBaseline) CanMoveTo(next BasketBaselineStatus) bool {
	switch b.Status {
	case BasketBaselineStatusCreated:
		switch next {
		case BasketBaselineStatusValidated, BasketBaselineStatusRetired:
			return true
		}
		return false
	case BasketBaselineStatusValidated:
		return next == BasketBaselineStatusPublished || next == BasketBaselineStatusRetired
	case BasketBaselineStatusPublished:
		switch next {
		case BasketBaselineStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketBaseline) MoveTo(next BasketBaselineStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket baseline %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BasketBaseline) Label() string {
	return fmt.Sprintf("%v %v", "basket baseline", b.Code)
}

func (b *BasketBaseline) EffectiveLoad() float64 {
	return math.Round(b.Rate*float64(b.StartsAt)*100) / 100
}

func (b *BasketBaseline) Copy() *BasketBaseline {
	return &BasketBaseline{
		Code:     b.Code,
		Title:    b.Title,
		Channel:  b.Channel,
		Margin:   b.Margin,
		Rate:     b.Rate,
		Country:  b.Country,
		StartsAt: b.StartsAt,
		VendorID: b.VendorID,
		Locale:   b.Locale,
		Archived: b.Archived,
		Status:   b.Status,
	}
}

func (b *BasketBaseline) GroupKey() string {
	return text.Normalize(b.Channel)
}

// NewBasketBaseline starts a basket baseline in status created.
func NewBasketBaseline(code string, title string) *BasketBaseline {
	return &BasketBaseline{
		Code:     code,
		Title:    title,
		Channel:  "",
		Margin:   0.0,
		Rate:     0.0,
		Country:  "",
		StartsAt: 0,
		VendorID: "",
		Locale:   "",
		Archived: false,
		Status:   BasketBaselineStatusCreated,
	}
}

// BasketBaselineRule is a rule a basket baseline must pass. Check returns its problems, or none.
type BasketBaselineRule interface {
	Check(item *BasketBaseline) []string
}

type BasketBaselineRateRangeRule struct {
	Min float64
	Max float64
}

var _ BasketBaselineRule = (*BasketBaselineRateRangeRule)(nil)

func (b *BasketBaselineRateRangeRule) Check(item *BasketBaseline) []string {
	value := item.Rate
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, b.Max))
	}
	return problems
}

type BasketBaselineRequiredTitleRule struct {
	Message string
}

var _ BasketBaselineRule = (*BasketBaselineRequiredTitleRule)(nil)

func (b *BasketBaselineRequiredTitleRule) Check(item *BasketBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketBaselineRequiredChannelRule struct {
	Message string
}

var _ BasketBaselineRule = (*BasketBaselineRequiredChannelRule)(nil)

func (b *BasketBaselineRequiredChannelRule) Check(item *BasketBaseline) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketBaselineRequiredCountryRule struct {
	Message string
}

var _ BasketBaselineRule = (*BasketBaselineRequiredCountryRule)(nil)

func (b *BasketBaselineRequiredCountryRule) Check(item *BasketBaseline) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketBaselineMarginRangeRule struct {
	Min float64
	Max float64
}

var _ BasketBaselineRule = (*BasketBaselineMarginRangeRule)(nil)

func (b *BasketBaselineMarginRangeRule) Check(item *BasketBaseline) []string {
	value := item.Margin
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, b.Max))
	}
	return problems
}

type BasketBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ BasketBaselineRule = (*BasketBaselineAllowedCodeRule)(nil)

func (b *BasketBaselineAllowedCodeRule) Check(item *BasketBaseline) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// BasketBaselineValidator runs every rule of a basket baseline.
type BasketBaselineValidator struct {
	Rules []BasketBaselineRule
}

func (b *BasketBaselineValidator) Validate(item *BasketBaseline) []string {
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

func (b *BasketBaselineValidator) RequireValid(item *BasketBaseline) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketBaselineValidator) ValidateAll(items []*BasketBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketBaselineValidator() *BasketBaselineValidator {
	return &BasketBaselineValidator{
		Rules: []BasketBaselineRule{
			&BasketBaselineRateRangeRule{Min: 7.4, Max: 678.2},
			&BasketBaselineRequiredTitleRule{Message: "basket baseline needs a value"},
			&BasketBaselineRequiredChannelRule{Message: "basket baseline needs a value"},
			&BasketBaselineRequiredCountryRule{Message: "basket baseline needs a value"},
			&BasketBaselineMarginRangeRule{Min: 0.6, Max: 4743.6},
			&BasketBaselineAllowedCodeRule{Allowed: []string{"fallback"}},
		},
	}
}

// BasketBaselineStore keeps basket baselines by code.
type BasketBaselineStore interface {
	Find(code string) (*BasketBaseline, bool)
	Save(item *BasketBaseline)
	Remove(code string) bool
	List() []*BasketBaseline
}

// MemoryBasketBaselineStore keeps records in memory, in the order they were first saved.
type MemoryBasketBaselineStore struct {
	Items map[string]*BasketBaseline
	Order []string
}

var _ BasketBaselineStore = (*MemoryBasketBaselineStore)(nil)

func (m *MemoryBasketBaselineStore) Find(code string) (*BasketBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketBaselineStore) Save(item *BasketBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketBaselineStore) Remove(code string) bool {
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

func (m *MemoryBasketBaselineStore) List() []*BasketBaseline {
	out := []*BasketBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketBaselineStore() BasketBaselineStore {
	return &MemoryBasketBaselineStore{Items: map[string]*BasketBaseline{}, Order: []string{}}
}

// CachedBasketBaselineStore serves reads from a short-lived cache in front of another store.
type CachedBasketBaselineStore struct {
	Inner  BasketBaselineStore
	Cache  *cache.TTLCache[*BasketBaseline]
	Hits   int
	Misses int
}

var _ BasketBaselineStore = (*CachedBasketBaselineStore)(nil)

func (c *CachedBasketBaselineStore) Find(code string) (*BasketBaseline, bool) {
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

func (c *CachedBasketBaselineStore) Save(item *BasketBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketBaselineStore) List() []*BasketBaseline {
	return c.Inner.List()
}

func NewCachedBasketBaselineStore(inner BasketBaselineStore, ttl int, clockValue clock.Clock) BasketBaselineStore {
	return &CachedBasketBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketBaselineQuery selects basket baselines. Empty fields match all.
type BasketBaselineQuery struct {
	Channel  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (b *BasketBaselineQuery) Matches(item *BasketBaseline) bool {
	if b.Channel != "" && text.Normalize(item.Channel) != text.Normalize(b.Channel) {
		return false
	}
	if item.Rate < b.MinRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketBaselineQuery) Apply(items []*BasketBaseline) []*BasketBaseline {
	matched := collections.Filter(items, func(candidate *BasketBaseline) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketBaselines(store BasketBaselineStore, query *BasketBaselineQuery) []*BasketBaseline {
	return query.Apply(store.List())
}

// BasketBaselineModifier is one step of the basket baseline calculation.
type BasketBaselineModifier interface {
	Describe() string
	Adjust(item *BasketBaseline, value float64) float64
}

type ChannelBasketBaselineAdjuster struct {
	Factors map[string]float64
}

var _ BasketBaselineModifier = (*ChannelBasketBaselineAdjuster)(nil)

func (c *ChannelBasketBaselineAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelBasketBaselineAdjuster) Adjust(item *BasketBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredBasketBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketBaselineModifier = (*TieredBasketBaselineAdjuster)(nil)

func (tbba *TieredBasketBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbba.Bounds))
}

func (tbba *TieredBasketBaselineAdjuster) Adjust(item *BasketBaseline, value float64) float64 {
	for index := range len(tbba.Bounds) {
		if value <= tbba.Bounds[index] && index < len(tbba.Rates) {
			return value * tbba.Rates[index]
		}
	}
	return value
}

type RoundingBasketBaselineAdjuster struct {
	Step float64
}

var _ BasketBaselineModifier = (*RoundingBasketBaselineAdjuster)(nil)

func (r *RoundingBasketBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketBaselineAdjuster) Adjust(item *BasketBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type BasketBaselineStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ BasketBaselineModifier = (*BasketBaselineStartsAtOffsetAdjuster)(nil)

func (b *BasketBaselineStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", b.Weight)
}

func (b *BasketBaselineStartsAtOffsetAdjuster) Adjust(item *BasketBaseline, value float64) float64 {
	return value + float64(item.StartsAt)*b.Weight
}

// BasketBaselineEngine runs the basket baseline steps in order and keeps a trace of each.
type BasketBaselineEngine struct {
	Steps   []BasketBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketBaselineEngine) Evaluate(item *BasketBaseline) float64 {
	current := item.EffectiveLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketBaselineEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketBaselineEngine) EvaluateAll(items []*BasketBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketBaselineEngine() *BasketBaselineEngine {
	return &BasketBaselineEngine{
		Steps: []BasketBaselineModifier{
			&ChannelBasketBaselineAdjuster{
				Factors: map[string]float64{"south": 1.39, "east": 1.37, "central": 0.96},
			},
			&TieredBasketBaselineAdjuster{Bounds: []float64{8265.0, 9576.0}, Rates: []float64{0.98, 0.88}},
			&RoundingBasketBaselineAdjuster{Step: 0.1},
			&BasketBaselineStartsAtOffsetAdjuster{Weight: 0.23},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 58433.7,
	}
}

// BasketBaselineView how screens and exports show a basket baseline.
type BasketBaselineView struct {
	Code         string
	Title        string
	Channel      string
	Margin       string
	Rate         string
	CountryText  string
	StartsAtText string
	VendorIDText string
	Locale       string
	Archived     string
	StatusLabel  string
}

func ToBasketBaselineView(item *BasketBaseline) *BasketBaselineView {
	return &BasketBaselineView{
		Code:         item.Code,
		Title:        item.Title,
		Channel:      item.Channel,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CountryText:  item.Country,
		StartsAtText: strconv.Itoa(item.StartsAt),
		VendorIDText: item.VendorID,
		Locale:       item.Locale,
		Archived:     fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBasketBaselineViews(items []*BasketBaseline) []*BasketBaselineView {
	views := []*BasketBaselineView{}
	for _, item := range items {
		views = append(views, ToBasketBaselineView(item))
	}
	return views
}

func SumBasketBaselineView(view *BasketBaselineView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMargin + parsedRate + float64(parsedStartsAt), nil
}

// BasketBaselineReport totals of basket baselines by channel.
type BasketBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketBaselineReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"channel", "count", "total", "share"})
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

func BuildBasketBaselineReport(title string, items []*BasketBaseline, clockValue clock.Clock) *BasketBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &BasketBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketBaselineManager moves basket baselines through their life cycle and keeps a journal of what it did.
type BasketBaselineManager struct {
	Store     BasketBaselineStore
	Validator *BasketBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketBaselineEngine
}

func (b *BasketBaselineManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketBaselineManager) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket baseline %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketBaselineStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BasketBaselineManager) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket baseline %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketBaselineStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BasketBaselineManager) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket baseline %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketBaselineManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketBaselineManager(store BasketBaselineStore, clockValue clock.Clock) *BasketBaselineManager {
	return &BasketBaselineManager{
		Store:     store,
		Validator: DefaultBasketBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketBaselineEngine(),
	}
}

func BasketBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeBasketBaselineCode puts a basket baseline code in its canonical BB- form.
func NormalizeBasketBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BB-") {
		return clean
	}
	return fmt.Sprintf("BB-%v", strings.ReplaceAll(clean, " ", "-"))
}
