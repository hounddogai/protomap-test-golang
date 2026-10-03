package adaptivechurndraft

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

// ChurnReviewStatus where a churn review is in its life cycle.
type ChurnReviewStatus string

const (
	ChurnReviewStatusRequested ChurnReviewStatus = "requested"
	ChurnReviewStatusGranted   ChurnReviewStatus = "granted"
	ChurnReviewStatusRevoked   ChurnReviewStatus = "revoked"
	ChurnReviewStatusExpired   ChurnReviewStatus = "expired"
)

// ChurnReview is one churn review, with what the planners need to act on it.
type ChurnReview struct {
	Code       string
	Title      string
	BasketSize int
	Ratio      float64
	Priority   int
	PackSize   int
	TaxCode    string
	Status     ChurnReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnReview) IsTerminal() bool {
	switch c.Status {
	case ChurnReviewStatusExpired:
		return true
	}
	return false
}

func (c *ChurnReview) CanMoveTo(next ChurnReviewStatus) bool {
	switch c.Status {
	case ChurnReviewStatusRequested:
		return next == ChurnReviewStatusGranted
	case ChurnReviewStatusGranted:
		switch next {
		case ChurnReviewStatusRevoked, ChurnReviewStatusExpired:
			return true
		}
		return false
	case ChurnReviewStatusRevoked:
		switch next {
		case ChurnReviewStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnReview) MoveTo(next ChurnReviewStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn review %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnReview) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ChurnReview) NetExposure() float64 {
	return math.Round((float64(c.BasketSize)+float64(c.PackSize))*100) / 100
}

func (c *ChurnReview) Copy() *ChurnReview {
	return &ChurnReview{
		Code:       c.Code,
		Title:      c.Title,
		BasketSize: c.BasketSize,
		Ratio:      c.Ratio,
		Priority:   c.Priority,
		PackSize:   c.PackSize,
		TaxCode:    c.TaxCode,
		Status:     c.Status,
	}
}

func (c *ChurnReview) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnReview starts a churn review in status requested.
func NewChurnReview(code string, title string) *ChurnReview {
	return &ChurnReview{
		Code:       code,
		Title:      title,
		BasketSize: 0,
		Ratio:      0.0,
		Priority:   0,
		PackSize:   0,
		TaxCode:    "",
		Status:     ChurnReviewStatusRequested,
	}
}

// ChurnReviewRule is a rule a churn review must pass. Check returns its problems, or none.
type ChurnReviewRule interface {
	Check(item *ChurnReview) []string
}

type ChurnReviewTitleLengthRule struct {
	MaxLength int
}

var _ ChurnReviewRule = (*ChurnReviewTitleLengthRule)(nil)

func (c *ChurnReviewTitleLengthRule) Check(item *ChurnReview) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnReviewAllowedTaxCodeRule struct {
	Allowed []string
}

var _ ChurnReviewRule = (*ChurnReviewAllowedTaxCodeRule)(nil)

func (c *ChurnReviewAllowedTaxCodeRule) Check(item *ChurnReview) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is above maximum", item.TaxCode)}
	}
	return []string{}
}

type ChurnReviewRequiredCodeRule struct {
	Message string
}

var _ ChurnReviewRule = (*ChurnReviewRequiredCodeRule)(nil)

func (c *ChurnReviewRequiredCodeRule) Check(item *ChurnReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnReviewTaxCodeLengthRule struct {
	MaxLength int
}

var _ ChurnReviewRule = (*ChurnReviewTaxCodeLengthRule)(nil)

func (c *ChurnReviewTaxCodeLengthRule) Check(item *ChurnReview) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnReviewRequiredTitleRule struct {
	Message string
}

var _ ChurnReviewRule = (*ChurnReviewRequiredTitleRule)(nil)

func (c *ChurnReviewRequiredTitleRule) Check(item *ChurnReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnReviewValidator runs every rule of a churn review.
type ChurnReviewValidator struct {
	Rules []ChurnReviewRule
}

func (c *ChurnReviewValidator) Validate(item *ChurnReview) []string {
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

func (c *ChurnReviewValidator) RequireValid(item *ChurnReview) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnReviewValidator) ValidateAll(items []*ChurnReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnReviewValidator() *ChurnReviewValidator {
	return &ChurnReviewValidator{
		Rules: []ChurnReviewRule{
			&ChurnReviewTitleLengthRule{MaxLength: 64},
			&ChurnReviewAllowedTaxCodeRule{Allowed: []string{"global"}},
			&ChurnReviewRequiredCodeRule{Message: "churn review needs a value"},
			&ChurnReviewTaxCodeLengthRule{MaxLength: 16},
			&ChurnReviewRequiredTitleRule{Message: "churn review needs a value"},
		},
	}
}

// ChurnReviewStore keeps churn reviews by code.
type ChurnReviewStore interface {
	Find(code string) (*ChurnReview, bool)
	Save(item *ChurnReview)
	Remove(code string) bool
	List() []*ChurnReview
}

// MemoryChurnReviewStore keeps records in memory, in the order they were first saved.
type MemoryChurnReviewStore struct {
	Items map[string]*ChurnReview
	Order []string
}

var _ ChurnReviewStore = (*MemoryChurnReviewStore)(nil)

func (m *MemoryChurnReviewStore) Find(code string) (*ChurnReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnReviewStore) Save(item *ChurnReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnReviewStore) Remove(code string) bool {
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

func (m *MemoryChurnReviewStore) List() []*ChurnReview {
	out := []*ChurnReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnReviewStore() ChurnReviewStore {
	return &MemoryChurnReviewStore{Items: map[string]*ChurnReview{}, Order: []string{}}
}

// CachedChurnReviewStore serves reads from a short-lived cache in front of another store.
type CachedChurnReviewStore struct {
	Inner  ChurnReviewStore
	Cache  *cache.TTLCache[*ChurnReview]
	Hits   int
	Misses int
}

var _ ChurnReviewStore = (*CachedChurnReviewStore)(nil)

func (c *CachedChurnReviewStore) Find(code string) (*ChurnReview, bool) {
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

func (c *CachedChurnReviewStore) Save(item *ChurnReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnReviewStore) List() []*ChurnReview {
	return c.Inner.List()
}

func NewCachedChurnReviewStore(inner ChurnReviewStore, ttl int, clockValue clock.Clock) ChurnReviewStore {
	return &CachedChurnReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnReviewQuery selects churn reviews. Empty fields match all.
type ChurnReviewQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *ChurnReviewQuery) Matches(item *ChurnReview) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnReviewQuery) Apply(items []*ChurnReview) []*ChurnReview {
	matched := collections.Filter(items, func(candidate *ChurnReview) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnReviews(store ChurnReviewStore, query *ChurnReviewQuery) []*ChurnReview {
	return query.Apply(store.List())
}

// ChurnReviewModifier is one step of the churn review calculation.
type ChurnReviewModifier interface {
	Describe() string
	Adjust(item *ChurnReview, value float64) float64
}

type RoundingChurnReviewAdjuster struct {
	Step float64
}

var _ ChurnReviewModifier = (*RoundingChurnReviewAdjuster)(nil)

func (r *RoundingChurnReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChurnReviewAdjuster struct {
	Minimum float64
}

var _ ChurnReviewModifier = (*MinimumChurnReviewAdjuster)(nil)

func (m *MinimumChurnReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredChurnReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnReviewModifier = (*TieredChurnReviewAdjuster)(nil)

func (tcra *TieredChurnReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcra.Bounds))
}

func (tcra *TieredChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	for index := range len(tcra.Bounds) {
		if value <= tcra.Bounds[index] && index < len(tcra.Rates) {
			return value * tcra.Rates[index]
		}
	}
	return value
}

type PercentChurnReviewAdjuster struct {
	Percent float64
}

var _ ChurnReviewModifier = (*PercentChurnReviewAdjuster)(nil)

func (p *PercentChurnReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleChurnReviewAdjuster struct {
	Factors map[string]float64
}

var _ ChurnReviewModifier = (*TitleChurnReviewAdjuster)(nil)

func (tcra *TitleChurnReviewAdjuster) Describe() string {
	return "by title"
}

func (tcra *TitleChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	factor, ok := tcra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedChurnReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnReviewModifier = (*FlaggedChurnReviewAdjuster)(nil)

func (f *FlaggedChurnReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnReviewAdjuster) Adjust(item *ChurnReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChurnReviewEngine runs the churn review steps in order and keeps a trace of each.
type ChurnReviewEngine struct {
	Steps   []ChurnReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnReviewEngine) Compute(item *ChurnReview) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnReviewEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnReviewEngine) EvaluateAll(items []*ChurnReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChurnReviewEngine(flagsValue *flags.Registry) *ChurnReviewEngine {
	return &ChurnReviewEngine{
		Steps: []ChurnReviewModifier{
			&RoundingChurnReviewAdjuster{Step: 0.25},
			&MinimumChurnReviewAdjuster{Minimum: 27.7},
			&TieredChurnReviewAdjuster{Bounds: []float64{1460.0, 6874.0}, Rates: []float64{0.92, 1.14}},
			&PercentChurnReviewAdjuster{Percent: -3.1},
			&TitleChurnReviewAdjuster{Factors: map[string]float64{"retail": 1.35}},
			&FlaggedChurnReviewAdjuster{Flags: flagsValue, Flag: "churn-review-lenient", Percent: -9.7},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 92678.6,
	}
}

// ChurnReviewReport totals of churn reviews by title.
type ChurnReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnReviewReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildChurnReviewReport(title string, items []*ChurnReview, clockValue clock.Clock) *ChurnReviewReport {
	groups := collections.GroupBy(items, func(entry *ChurnReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnReview) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnReviewService moves churn reviews through their life cycle and keeps a journal of what it did.
type ChurnReviewService struct {
	Store     ChurnReviewStore
	Validator *ChurnReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnReviewEngine
}

func (c *ChurnReviewService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnReviewService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn review %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnReviewStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChurnReviewService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn review %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnReviewStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChurnReviewService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn review %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnReviewService) Audit(cutoff int) int {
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

func NewChurnReviewService(store ChurnReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnReviewService {
	return &ChurnReviewService{
		Store:     store,
		Validator: DefaultChurnReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnReviewEngine(flagsValue),
	}
}

func ChurnReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeChurnReviewCode puts a churn review code in its canonical CR- form.
func NormalizeChurnReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyChurnReview names the band a churn review score falls in.
func ClassifyChurnReview(score float64) string {
	if score < 15.7 {
		return "low"
	}
	if score < 94.3 {
		return "high"
	}
	return "ok"
}

func ChurnReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
