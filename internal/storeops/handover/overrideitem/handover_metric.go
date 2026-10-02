package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverMetricStatus where a handover metric is in its life cycle.
type HandoverMetricStatus string

const (
	HandoverMetricStatusCreated   HandoverMetricStatus = "created"
	HandoverMetricStatusValidated HandoverMetricStatus = "validated"
	HandoverMetricStatusPublished HandoverMetricStatus = "published"
	HandoverMetricStatusRetired   HandoverMetricStatus = "retired"
)

// HandoverMetric is a handover metric as the handover team keeps it.
type HandoverMetric struct {
	Code            string
	Label           string
	Pinned          bool
	Notes           string
	DurationMinutes int
	Locale          string
	DiscountRate    float64
	Status          HandoverMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverMetric) IsTerminal() bool {
	switch h.Status {
	case HandoverMetricStatusRetired:
		return true
	}
	return false
}

func (h *HandoverMetric) CanMoveTo(next HandoverMetricStatus) bool {
	switch h.Status {
	case HandoverMetricStatusCreated:
		switch next {
		case HandoverMetricStatusPublished, HandoverMetricStatusRetired:
			return true
		}
		return false
	case HandoverMetricStatusValidated:
		return next == HandoverMetricStatusPublished || next == HandoverMetricStatusRetired
	case HandoverMetricStatusPublished:
		return next == HandoverMetricStatusRetired
	}
	return false
}

func (h *HandoverMetric) MoveTo(next HandoverMetricStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover metric %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverMetric) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handover metric", h.Code)
}

func (h *HandoverMetric) WeightedLoad() float64 {
	return math.Round(h.DiscountRate*float64(h.DurationMinutes)*100) / 100
}

func (h *HandoverMetric) Copy() *HandoverMetric {
	return &HandoverMetric{
		Code:            h.Code,
		Label:           h.Label,
		Pinned:          h.Pinned,
		Notes:           h.Notes,
		DurationMinutes: h.DurationMinutes,
		Locale:          h.Locale,
		DiscountRate:    h.DiscountRate,
		Status:          h.Status,
	}
}

func (h *HandoverMetric) GroupKey() string {
	return text.Normalize(h.Locale)
}

// NewHandoverMetric starts a handover metric in status created.
func NewHandoverMetric(code string, label string) *HandoverMetric {
	return &HandoverMetric{
		Code:            code,
		Label:           label,
		Pinned:          false,
		Notes:           "",
		DurationMinutes: 0,
		Locale:          "",
		DiscountRate:    0.0,
		Status:          HandoverMetricStatusCreated,
	}
}

// HandoverMetricRule is a rule a handover metric must pass. Check returns its problems, or none.
type HandoverMetricRule interface {
	Check(item *HandoverMetric) []string
}

type HandoverMetricCodeLengthRule struct {
	MaxLength int
}

var _ HandoverMetricRule = (*HandoverMetricCodeLengthRule)(nil)

func (h *HandoverMetricCodeLengthRule) Check(item *HandoverMetric) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverMetricRequiredLabelRule struct {
	Message string
}

var _ HandoverMetricRule = (*HandoverMetricRequiredLabelRule)(nil)

func (h *HandoverMetricRequiredLabelRule) Check(item *HandoverMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverMetricLabelLengthRule struct {
	MaxLength int
}

var _ HandoverMetricRule = (*HandoverMetricLabelLengthRule)(nil)

func (h *HandoverMetricLabelLengthRule) Check(item *HandoverMetric) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverMetricCodePrefixRule struct {
	Prefix string
}

var _ HandoverMetricRule = (*HandoverMetricCodePrefixRule)(nil)

func (h *HandoverMetricCodePrefixRule) Check(item *HandoverMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

// HandoverMetricValidator runs every rule of a handover metric.
type HandoverMetricValidator struct {
	Rules []HandoverMetricRule
}

func (h *HandoverMetricValidator) Validate(item *HandoverMetric) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverMetricValidator) RequireValid(item *HandoverMetric) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverMetricValidator) ValidateAll(items []*HandoverMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverMetricValidator() *HandoverMetricValidator {
	return &HandoverMetricValidator{
		Rules: []HandoverMetricRule{
			&HandoverMetricCodeLengthRule{MaxLength: 64},
			&HandoverMetricRequiredLabelRule{Message: "handover metric needs a value"},
			&HandoverMetricLabelLengthRule{MaxLength: 32},
			&HandoverMetricCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// HandoverMetricStore keeps handover metrics by code.
type HandoverMetricStore interface {
	Find(code string) (*HandoverMetric, bool)
	Save(item *HandoverMetric)
	Remove(code string) bool
	List() []*HandoverMetric
}

// MemoryHandoverMetricStore keeps records in memory, in the order they were first saved.
type MemoryHandoverMetricStore struct {
	Items map[string]*HandoverMetric
	Order []string
}

var _ HandoverMetricStore = (*MemoryHandoverMetricStore)(nil)

func (m *MemoryHandoverMetricStore) Find(code string) (*HandoverMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverMetricStore) Save(item *HandoverMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverMetricStore) Remove(code string) bool {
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

func (m *MemoryHandoverMetricStore) List() []*HandoverMetric {
	out := []*HandoverMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverMetricStore() HandoverMetricStore {
	return &MemoryHandoverMetricStore{Items: map[string]*HandoverMetric{}, Order: []string{}}
}

// CachedHandoverMetricStore serves reads from a short-lived cache in front of another store.
type CachedHandoverMetricStore struct {
	Inner  HandoverMetricStore
	Cache  *cache.TTLCache[*HandoverMetric]
	Hits   int
	Misses int
}

var _ HandoverMetricStore = (*CachedHandoverMetricStore)(nil)

func (c *CachedHandoverMetricStore) Find(code string) (*HandoverMetric, bool) {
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

func (c *CachedHandoverMetricStore) Save(item *HandoverMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverMetricStore) List() []*HandoverMetric {
	return c.Inner.List()
}

func NewCachedHandoverMetricStore(inner HandoverMetricStore, ttl int, clockValue clock.Clock) HandoverMetricStore {
	return &CachedHandoverMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverMetric](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverMetricQuery selects handover metrics. Empty fields match all.
type HandoverMetricQuery struct {
	Locale             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (h *HandoverMetricQuery) Matches(item *HandoverMetric) bool {
	if h.Locale != "" && text.Normalize(item.Locale) != text.Normalize(h.Locale) {
		return false
	}
	if item.DurationMinutes < h.MinDurationMinutes {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverMetricQuery) Apply(items []*HandoverMetric) []*HandoverMetric {
	matched := collections.Filter(items, func(candidate *HandoverMetric) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverMetrics(store HandoverMetricStore, query *HandoverMetricQuery) []*HandoverMetric {
	return query.Apply(store.List())
}

// HandoverMetricFactor is one step of the handover metric calculation.
type HandoverMetricFactor interface {
	Describe() string
	Adjust(item *HandoverMetric, value float64) float64
}

type RoundingHandoverMetricAdjuster struct {
	Step float64
}

var _ HandoverMetricFactor = (*RoundingHandoverMetricAdjuster)(nil)

func (r *RoundingHandoverMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverMetricAdjuster) Adjust(item *HandoverMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapHandoverMetricAdjuster struct {
	Cap float64
}

var _ HandoverMetricFactor = (*CapHandoverMetricAdjuster)(nil)

func (c *CapHandoverMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverMetricAdjuster) Adjust(item *HandoverMetric, value float64) float64 {
	return min(value, c.Cap)
}

type PercentHandoverMetricAdjuster struct {
	Percent float64
}

var _ HandoverMetricFactor = (*PercentHandoverMetricAdjuster)(nil)

func (p *PercentHandoverMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverMetricAdjuster) Adjust(item *HandoverMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type HandoverMetricDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ HandoverMetricFactor = (*HandoverMetricDiscountRateOffsetAdjuster)(nil)

func (h *HandoverMetricDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", h.Weight)
}

func (h *HandoverMetricDiscountRateOffsetAdjuster) Adjust(item *HandoverMetric, value float64) float64 {
	return value + item.DiscountRate*h.Weight
}

type TieredHandoverMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverMetricFactor = (*TieredHandoverMetricAdjuster)(nil)

func (thma *TieredHandoverMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thma.Bounds))
}

func (thma *TieredHandoverMetricAdjuster) Adjust(item *HandoverMetric, value float64) float64 {
	for index := range len(thma.Bounds) {
		if value <= thma.Bounds[index] && index < len(thma.Rates) {
			return value * thma.Rates[index]
		}
	}
	return value
}

// HandoverMetricEngine runs the handover metric steps in order and keeps a trace of each.
type HandoverMetricEngine struct {
	Steps   []HandoverMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverMetricEngine) Evaluate(item *HandoverMetric) float64 {
	current := item.WeightedLoad()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverMetricEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverMetricEngine) EvaluateAll(items []*HandoverMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverMetricEngine() *HandoverMetricEngine {
	return &HandoverMetricEngine{
		Steps: []HandoverMetricFactor{
			&RoundingHandoverMetricAdjuster{Step: 0.05},
			&CapHandoverMetricAdjuster{Cap: 47636.0},
			&PercentHandoverMetricAdjuster{Percent: 8.6},
			&HandoverMetricDiscountRateOffsetAdjuster{Weight: 0.8},
			&TieredHandoverMetricAdjuster{Bounds: []float64{5851.0, 8586.0}, Rates: []float64{1.19, 0.82}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 69517.8,
	}
}

func HandoverMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeHandoverMetricCode puts a handover metric code in its canonical HM- form.
func NormalizeHandoverMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HM-") {
		return clean
	}
	return fmt.Sprintf("HM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoverMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyHandoverMetric names the band a handover metric score falls in.
func ClassifyHandoverMetric(score float64) string {
	if score < 8.8 {
		return "watch"
	}
	if score < 25.4 {
		return "high"
	}
	if score < 44.9 {
		return "elevated"
	}
	return "ok"
}
