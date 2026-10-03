package request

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

// HandoffVarianceStatus where a handoff variance is in its life cycle.
type HandoffVarianceStatus string

const (
	HandoffVarianceStatusPlanned    HandoffVarianceStatus = "planned"
	HandoffVarianceStatusScheduled  HandoffVarianceStatus = "scheduled"
	HandoffVarianceStatusInProgress HandoffVarianceStatus = "in_progress"
	HandoffVarianceStatusCompleted  HandoffVarianceStatus = "completed"
	HandoffVarianceStatusCancelled  HandoffVarianceStatus = "cancelled"
)

// HandoffVariance is one handoff variance, with what the planners need to act on it.
type HandoffVariance struct {
	Code       string
	Title      string
	Visible    bool
	VendorID   string
	Limit      int
	Margin     float64
	Locale     string
	Weight     float64
	Threshold  float64
	Priority   int
	BasketSize int
	Status     HandoffVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffVariance) IsTerminal() bool {
	switch h.Status {
	case HandoffVarianceStatusCancelled:
		return true
	}
	return false
}

func (h *HandoffVariance) CanMoveTo(next HandoffVarianceStatus) bool {
	switch h.Status {
	case HandoffVarianceStatusPlanned:
		switch next {
		case HandoffVarianceStatusScheduled, HandoffVarianceStatusCompleted:
			return true
		}
		return false
	case HandoffVarianceStatusScheduled:
		return next == HandoffVarianceStatusCompleted || next == HandoffVarianceStatusCancelled
	case HandoffVarianceStatusInProgress:
		switch next {
		case HandoffVarianceStatusCompleted, HandoffVarianceStatusCancelled:
			return true
		}
		return false
	case HandoffVarianceStatusCompleted:
		switch next {
		case HandoffVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffVariance) MoveTo(next HandoffVarianceStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff variance %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffVariance) Label() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Title)
}

func (h *HandoffVariance) EffectiveTotal() float64 {
	return math.Round((float64(h.BasketSize)+float64(h.Priority))*100) / 100
}

func (h *HandoffVariance) Copy() *HandoffVariance {
	return &HandoffVariance{
		Code:       h.Code,
		Title:      h.Title,
		Visible:    h.Visible,
		VendorID:   h.VendorID,
		Limit:      h.Limit,
		Margin:     h.Margin,
		Locale:     h.Locale,
		Weight:     h.Weight,
		Threshold:  h.Threshold,
		Priority:   h.Priority,
		BasketSize: h.BasketSize,
		Status:     h.Status,
	}
}

func (h *HandoffVariance) GroupKey() string {
	return text.Normalize(h.Locale)
}

// NewHandoffVariance starts a handoff variance in status planned.
func NewHandoffVariance(code string, title string) *HandoffVariance {
	return &HandoffVariance{
		Code:       code,
		Title:      title,
		Visible:    false,
		VendorID:   "",
		Limit:      0,
		Margin:     0.0,
		Locale:     "",
		Weight:     0.0,
		Threshold:  0.0,
		Priority:   0,
		BasketSize: 0,
		Status:     HandoffVarianceStatusPlanned,
	}
}

// HandoffVarianceRule is a rule a handoff variance must pass. Check returns its problems, or none.
type HandoffVarianceRule interface {
	Check(item *HandoffVariance) []string
}

type HandoffVarianceRequiredCodeRule struct {
	Message string
}

var _ HandoffVarianceRule = (*HandoffVarianceRequiredCodeRule)(nil)

func (h *HandoffVarianceRequiredCodeRule) Check(item *HandoffVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffVarianceTitleLengthRule struct {
	MaxLength int
}

var _ HandoffVarianceRule = (*HandoffVarianceTitleLengthRule)(nil)

func (h *HandoffVarianceTitleLengthRule) Check(item *HandoffVariance) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffVarianceRequiredTitleRule struct {
	Message string
}

var _ HandoffVarianceRule = (*HandoffVarianceRequiredTitleRule)(nil)

func (h *HandoffVarianceRequiredTitleRule) Check(item *HandoffVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffVarianceLocaleLengthRule struct {
	MaxLength int
}

var _ HandoffVarianceRule = (*HandoffVarianceLocaleLengthRule)(nil)

func (h *HandoffVarianceLocaleLengthRule) Check(item *HandoffVariance) []string {
	size := len(item.Locale)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffVarianceCodePrefixRule struct {
	Prefix string
}

var _ HandoffVarianceRule = (*HandoffVarianceCodePrefixRule)(nil)

func (h *HandoffVarianceCodePrefixRule) Check(item *HandoffVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

// HandoffVarianceValidator runs every rule of a handoff variance.
type HandoffVarianceValidator struct {
	Rules []HandoffVarianceRule
}

func (h *HandoffVarianceValidator) Validate(item *HandoffVariance) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffVarianceValidator) RequireValid(item *HandoffVariance) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffVarianceValidator) ValidateAll(items []*HandoffVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffVarianceValidator() *HandoffVarianceValidator {
	return &HandoffVarianceValidator{
		Rules: []HandoffVarianceRule{
			&HandoffVarianceRequiredCodeRule{Message: "handoff variance needs this field"},
			&HandoffVarianceTitleLengthRule{MaxLength: 3600},
			&HandoffVarianceRequiredTitleRule{Message: "handoff variance needs a value"},
			&HandoffVarianceLocaleLengthRule{MaxLength: 32},
			&HandoffVarianceCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// HandoffVarianceStore keeps handoff variances by code.
type HandoffVarianceStore interface {
	Find(code string) (*HandoffVariance, bool)
	Save(item *HandoffVariance)
	Remove(code string) bool
	List() []*HandoffVariance
}

// MemoryHandoffVarianceStore keeps records in memory, in the order they were first saved.
type MemoryHandoffVarianceStore struct {
	Items map[string]*HandoffVariance
	Order []string
}

var _ HandoffVarianceStore = (*MemoryHandoffVarianceStore)(nil)

func (m *MemoryHandoffVarianceStore) Find(code string) (*HandoffVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffVarianceStore) Save(item *HandoffVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffVarianceStore) Remove(code string) bool {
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

func (m *MemoryHandoffVarianceStore) List() []*HandoffVariance {
	out := []*HandoffVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffVarianceStore() HandoffVarianceStore {
	return &MemoryHandoffVarianceStore{Items: map[string]*HandoffVariance{}, Order: []string{}}
}

// CachedHandoffVarianceStore serves reads from a short-lived cache in front of another store.
type CachedHandoffVarianceStore struct {
	Inner  HandoffVarianceStore
	Cache  *cache.TTLCache[*HandoffVariance]
	Hits   int
	Misses int
}

var _ HandoffVarianceStore = (*CachedHandoffVarianceStore)(nil)

func (c *CachedHandoffVarianceStore) Find(code string) (*HandoffVariance, bool) {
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

func (c *CachedHandoffVarianceStore) Save(item *HandoffVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffVarianceStore) List() []*HandoffVariance {
	return c.Inner.List()
}

func NewCachedHandoffVarianceStore(inner HandoffVarianceStore, ttl int, clockValue clock.Clock) HandoffVarianceStore {
	return &CachedHandoffVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffVarianceQuery selects handoff variances. Empty fields match all.
type HandoffVarianceQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (h *HandoffVarianceQuery) Matches(item *HandoffVariance) bool {
	if h.Locale != "" && text.Normalize(item.Locale) != text.Normalize(h.Locale) {
		return false
	}
	if item.Margin < h.MinMargin {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffVarianceQuery) Apply(items []*HandoffVariance) []*HandoffVariance {
	matched := collections.Filter(items, func(candidate *HandoffVariance) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffVariances(store HandoffVarianceStore, query *HandoffVarianceQuery) []*HandoffVariance {
	return query.Apply(store.List())
}

// HandoffVarianceFactor is one step of the handoff variance calculation.
type HandoffVarianceFactor interface {
	Describe() string
	Adjust(item *HandoffVariance, value float64) float64
}

type PercentHandoffVarianceAdjuster struct {
	Percent float64
}

var _ HandoffVarianceFactor = (*PercentHandoffVarianceAdjuster)(nil)

func (p *PercentHandoffVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffVarianceAdjuster) Adjust(item *HandoffVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type HandoffVarianceLimitOffsetAdjuster struct {
	Weight float64
}

var _ HandoffVarianceFactor = (*HandoffVarianceLimitOffsetAdjuster)(nil)

func (h *HandoffVarianceLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", h.Weight)
}

func (h *HandoffVarianceLimitOffsetAdjuster) Adjust(item *HandoffVariance, value float64) float64 {
	return value + float64(item.Limit)*h.Weight
}

type TieredHandoffVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffVarianceFactor = (*TieredHandoffVarianceAdjuster)(nil)

func (thva *TieredHandoffVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thva.Bounds))
}

func (thva *TieredHandoffVarianceAdjuster) Adjust(item *HandoffVariance, value float64) float64 {
	for index := range len(thva.Bounds) {
		if value <= thva.Bounds[index] && index < len(thva.Rates) {
			return value * thva.Rates[index]
		}
	}
	return value
}

type RoundingHandoffVarianceAdjuster struct {
	Step float64
}

var _ HandoffVarianceFactor = (*RoundingHandoffVarianceAdjuster)(nil)

func (r *RoundingHandoffVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffVarianceAdjuster) Adjust(item *HandoffVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumHandoffVarianceAdjuster struct {
	Minimum float64
}

var _ HandoffVarianceFactor = (*MinimumHandoffVarianceAdjuster)(nil)

func (m *MinimumHandoffVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffVarianceAdjuster) Adjust(item *HandoffVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoffVarianceEngine runs the handoff variance steps in order and keeps a trace of each.
type HandoffVarianceEngine struct {
	Steps   []HandoffVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffVarianceEngine) Compute(item *HandoffVariance) float64 {
	current := item.EffectiveTotal()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffVarianceEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffVarianceEngine) EvaluateAll(items []*HandoffVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffVarianceEngine() *HandoffVarianceEngine {
	return &HandoffVarianceEngine{
		Steps: []HandoffVarianceFactor{
			&PercentHandoffVarianceAdjuster{Percent: 24.4},
			&HandoffVarianceLimitOffsetAdjuster{Weight: 0.61},
			&TieredHandoffVarianceAdjuster{
				Bounds: []float64{765.0, 3387.0, 7142.0, 8105.0},
				Rates:  []float64{0.91, 1.14, 0.99, 1.11},
			},
			&RoundingHandoffVarianceAdjuster{Step: 0.5},
			&MinimumHandoffVarianceAdjuster{Minimum: 6.9},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 9520.9,
	}
}

// HandoffVarianceReport totals of handoff variances by locale.
type HandoffVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffVarianceReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoffVarianceReport(title string, items []*HandoffVariance, clockValue clock.Clock) *HandoffVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &HandoffVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func HandoffVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyHandoffVariance names the band a handoff variance score falls in.
func ClassifyHandoffVariance(score float64) string {
	if score < 58.0 {
		return "medium"
	}
	if score < 87.3 {
		return "low"
	}
	if score < 95.6 {
		return "high"
	}
	if score < 96.0 {
		return "ok"
	}
	return "elevated"
}
