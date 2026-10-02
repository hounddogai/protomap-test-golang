package reviewmanifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewThresholdStatus where a range review threshold is in its life cycle.
type RangeReviewThresholdStatus string

const (
	RangeReviewThresholdStatusProposed  RangeReviewThresholdStatus = "proposed"
	RangeReviewThresholdStatusApproved  RangeReviewThresholdStatus = "approved"
	RangeReviewThresholdStatusRejected  RangeReviewThresholdStatus = "rejected"
	RangeReviewThresholdStatusWithdrawn RangeReviewThresholdStatus = "withdrawn"
)

// RangeReviewThreshold is one range review threshold, with what the planners need to act on it.
type RangeReviewThreshold struct {
	Code       string
	Title      string
	PromoCode  string
	UpdatedAt  int
	MarginRate float64
	Status     RangeReviewThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewThreshold) IsTerminal() bool {
	switch r.Status {
	case RangeReviewThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewThreshold) CanMoveTo(next RangeReviewThresholdStatus) bool {
	switch r.Status {
	case RangeReviewThresholdStatusProposed:
		return next == RangeReviewThresholdStatusRejected
	case RangeReviewThresholdStatusApproved:
		switch next {
		case RangeReviewThresholdStatusRejected, RangeReviewThresholdStatusWithdrawn:
			return true
		}
		return false
	case RangeReviewThresholdStatusRejected:
		return next == RangeReviewThresholdStatusWithdrawn
	}
	return false
}

func (r *RangeReviewThreshold) MoveTo(next RangeReviewThresholdStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review threshold %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewThreshold) Label() string {
	return fmt.Sprintf("%v %v", "range review threshold", r.Code)
}

func (r *RangeReviewThreshold) EffectiveVolume() float64 {
	return math.Round((r.MarginRate-float64(r.UpdatedAt))*100) / 100
}

func (r *RangeReviewThreshold) Copy() *RangeReviewThreshold {
	return &RangeReviewThreshold{
		Code:       r.Code,
		Title:      r.Title,
		PromoCode:  r.PromoCode,
		UpdatedAt:  r.UpdatedAt,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RangeReviewThreshold) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewThreshold starts a range review threshold in status proposed.
func NewRangeReviewThreshold(code string, title string) *RangeReviewThreshold {
	return &RangeReviewThreshold{
		Code:       code,
		Title:      title,
		PromoCode:  "",
		UpdatedAt:  0,
		MarginRate: 0.0,
		Status:     RangeReviewThresholdStatusProposed,
	}
}

// RangeReviewThresholdRule is a rule a range review threshold must pass. Check returns its problems, or none.
type RangeReviewThresholdRule interface {
	Check(item *RangeReviewThreshold) []string
}

type RangeReviewThresholdPromoCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdPromoCodeLengthRule)(nil)

func (r *RangeReviewThresholdPromoCodeLengthRule) Check(item *RangeReviewThreshold) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewThresholdTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdTitleLengthRule)(nil)

func (r *RangeReviewThresholdTitleLengthRule) Check(item *RangeReviewThreshold) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewThresholdUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdUpdatedAtRangeRule)(nil)

func (r *RangeReviewThresholdUpdatedAtRangeRule) Check(item *RangeReviewThreshold) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewThresholdRequiredPromoCodeRule struct {
	Message string
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdRequiredPromoCodeRule)(nil)

func (r *RangeReviewThresholdRequiredPromoCodeRule) Check(item *RangeReviewThreshold) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewThresholdRequiredTitleRule struct {
	Message string
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdRequiredTitleRule)(nil)

func (r *RangeReviewThresholdRequiredTitleRule) Check(item *RangeReviewThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewThresholdRequiredCodeRule struct {
	Message string
}

var _ RangeReviewThresholdRule = (*RangeReviewThresholdRequiredCodeRule)(nil)

func (r *RangeReviewThresholdRequiredCodeRule) Check(item *RangeReviewThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewThresholdValidator runs every rule of a range review threshold.
type RangeReviewThresholdValidator struct {
	Rules []RangeReviewThresholdRule
}

func (r *RangeReviewThresholdValidator) Validate(item *RangeReviewThreshold) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewThresholdValidator) RequireValid(item *RangeReviewThreshold) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewThresholdValidator) ValidateAll(items []*RangeReviewThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewThresholdValidator() *RangeReviewThresholdValidator {
	return &RangeReviewThresholdValidator{
		Rules: []RangeReviewThresholdRule{
			&RangeReviewThresholdPromoCodeLengthRule{MaxLength: 80},
			&RangeReviewThresholdTitleLengthRule{MaxLength: 255},
			&RangeReviewThresholdUpdatedAtRangeRule{Min: 80, Max: 86400},
			&RangeReviewThresholdRequiredPromoCodeRule{Message: "range review threshold needs this field"},
			&RangeReviewThresholdRequiredTitleRule{Message: "range review threshold needs an entry"},
			&RangeReviewThresholdRequiredCodeRule{Message: "range review threshold needs an entry"},
		},
	}
}

// RangeReviewThresholdStore keeps range review thresholds by code.
type RangeReviewThresholdStore interface {
	Find(code string) (*RangeReviewThreshold, bool)
	Save(item *RangeReviewThreshold)
	Remove(code string) bool
	List() []*RangeReviewThreshold
}

// MemoryRangeReviewThresholdStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewThresholdStore struct {
	Items map[string]*RangeReviewThreshold
	Order []string
}

var _ RangeReviewThresholdStore = (*MemoryRangeReviewThresholdStore)(nil)

func (m *MemoryRangeReviewThresholdStore) Find(code string) (*RangeReviewThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewThresholdStore) Save(item *RangeReviewThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewThresholdStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewThresholdStore) List() []*RangeReviewThreshold {
	out := []*RangeReviewThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewThresholdStore() RangeReviewThresholdStore {
	return &MemoryRangeReviewThresholdStore{Items: map[string]*RangeReviewThreshold{}, Order: []string{}}
}

// CachedRangeReviewThresholdStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewThresholdStore struct {
	Inner  RangeReviewThresholdStore
	Cache  *cache.TTLCache[*RangeReviewThreshold]
	Hits   int
	Misses int
}

var _ RangeReviewThresholdStore = (*CachedRangeReviewThresholdStore)(nil)

func (c *CachedRangeReviewThresholdStore) Find(code string) (*RangeReviewThreshold, bool) {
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

func (c *CachedRangeReviewThresholdStore) Save(item *RangeReviewThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewThresholdStore) List() []*RangeReviewThreshold {
	return c.Inner.List()
}

func NewCachedRangeReviewThresholdStore(inner RangeReviewThresholdStore, ttl int, clockValue clock.Clock) RangeReviewThresholdStore {
	return &CachedRangeReviewThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewThresholdQuery selects range review thresholds. Empty fields match all.
type RangeReviewThresholdQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (r *RangeReviewThresholdQuery) Matches(item *RangeReviewThreshold) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.UpdatedAt < r.MinUpdatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewThresholdQuery) Apply(items []*RangeReviewThreshold) []*RangeReviewThreshold {
	matched := collections.Filter(items, func(candidate *RangeReviewThreshold) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewThresholds(store RangeReviewThresholdStore, query *RangeReviewThresholdQuery) []*RangeReviewThreshold {
	return query.Apply(store.List())
}

// RangeReviewThresholdFactor is one step of the range review threshold calculation.
type RangeReviewThresholdFactor interface {
	Describe() string
	Adjust(item *RangeReviewThreshold, value float64) float64
}

type FlaggedRangeReviewThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewThresholdFactor = (*FlaggedRangeReviewThresholdAdjuster)(nil)

func (f *FlaggedRangeReviewThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewThresholdAdjuster) Adjust(item *RangeReviewThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRangeReviewThresholdAdjuster struct {
	Cap float64
}

var _ RangeReviewThresholdFactor = (*CapRangeReviewThresholdAdjuster)(nil)

func (c *CapRangeReviewThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewThresholdAdjuster) Adjust(item *RangeReviewThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRangeReviewThresholdAdjuster struct {
	Step float64
}

var _ RangeReviewThresholdFactor = (*RoundingRangeReviewThresholdAdjuster)(nil)

func (r *RoundingRangeReviewThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewThresholdAdjuster) Adjust(item *RangeReviewThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RangeReviewThresholdEngine runs the range review threshold steps in order and keeps a trace of each.
type RangeReviewThresholdEngine struct {
	Steps   []RangeReviewThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewThresholdEngine) Run(item *RangeReviewThreshold) float64 {
	current := item.EffectiveVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewThresholdEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewThresholdEngine) EvaluateAll(items []*RangeReviewThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRangeReviewThresholdEngine(flagsValue *flags.Registry) *RangeReviewThresholdEngine {
	return &RangeReviewThresholdEngine{
		Steps: []RangeReviewThresholdFactor{
			&FlaggedRangeReviewThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-threshold-regional",
				Percent: 6.6,
			},
			&CapRangeReviewThresholdAdjuster{Cap: 13272.0},
			&RoundingRangeReviewThresholdAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 61710.0,
	}
}

// RangeReviewThresholdView how screens and exports show a range review threshold.
type RangeReviewThresholdView struct {
	Code           string
	TitleText      string
	PromoCodeText  string
	UpdatedAt      string
	MarginRateText string
	StatusLabel    string
}

func ToRangeReviewThresholdView(item *RangeReviewThreshold) *RangeReviewThresholdView {
	return &RangeReviewThresholdView{
		Code:           item.Code,
		TitleText:      item.Title,
		PromoCodeText:  item.PromoCode,
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewThresholdViews(items []*RangeReviewThreshold) []*RangeReviewThresholdView {
	views := []*RangeReviewThresholdView{}
	for _, item := range items {
		views = append(views, ToRangeReviewThresholdView(item))
	}
	return views
}

func SumRangeReviewThresholdView(view *RangeReviewThresholdView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMarginRate, nil
}

// RangeReviewThresholdReport totals of range review thresholds by title.
type RangeReviewThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewThresholdReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewThresholdReport(title string, items []*RangeReviewThreshold, clockValue clock.Clock) *RangeReviewThresholdReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewThreshold) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyRangeReviewThreshold names the band a range review threshold score falls in.
func ClassifyRangeReviewThreshold(score float64) string {
	if score < 10.4 {
		return "watch"
	}
	if score < 46.8 {
		return "minimal"
	}
	if score < 81.0 {
		return "high"
	}
	return "critical"
}

func RangeReviewThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// RangeReviewThresholdBudgetFit counts how many amounts fit in a budget of 33648.0, in order.
func RangeReviewThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33648.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRangeReviewThreshold runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewThreshold() int {
	policy := retry.DefaultPolicy("range-review-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
