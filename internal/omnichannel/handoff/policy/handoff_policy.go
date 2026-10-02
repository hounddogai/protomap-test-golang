package policy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffPolicyRule is a rule a handoff policy must pass. Check returns its problems, or none.
type HandoffPolicyRule interface {
	Check(item *HandoffPolicy) []string
}

type HandoffPolicyRequiredCodeRule struct {
	Message string
}

var _ HandoffPolicyRule = (*HandoffPolicyRequiredCodeRule)(nil)

func (h *HandoffPolicyRequiredCodeRule) Check(item *HandoffPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffPolicyRequiredSummaryRule struct {
	Message string
}

var _ HandoffPolicyRule = (*HandoffPolicyRequiredSummaryRule)(nil)

func (h *HandoffPolicyRequiredSummaryRule) Check(item *HandoffPolicy) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffPolicySegmentLengthRule struct {
	MaxLength int
}

var _ HandoffPolicyRule = (*HandoffPolicySegmentLengthRule)(nil)

func (h *HandoffPolicySegmentLengthRule) Check(item *HandoffPolicy) []string {
	size := len(item.Segment)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffPolicyCodePrefixRule struct {
	Prefix string
}

var _ HandoffPolicyRule = (*HandoffPolicyCodePrefixRule)(nil)

func (h *HandoffPolicyCodePrefixRule) Check(item *HandoffPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffPolicyLabelLengthRule struct {
	MaxLength int
}

var _ HandoffPolicyRule = (*HandoffPolicyLabelLengthRule)(nil)

func (h *HandoffPolicyLabelLengthRule) Check(item *HandoffPolicy) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffPolicyRequiredLabelRule struct {
	Message string
}

var _ HandoffPolicyRule = (*HandoffPolicyRequiredLabelRule)(nil)

func (h *HandoffPolicyRequiredLabelRule) Check(item *HandoffPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffPolicyValidator runs every rule of a handoff policy.
type HandoffPolicyValidator struct {
	Rules []HandoffPolicyRule
}

func (h *HandoffPolicyValidator) Validate(item *HandoffPolicy) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffPolicyValidator) RequireValid(item *HandoffPolicy) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffPolicyValidator) ValidateAll(items []*HandoffPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffPolicyValidator() *HandoffPolicyValidator {
	return &HandoffPolicyValidator{
		Rules: []HandoffPolicyRule{
			&HandoffPolicyRequiredCodeRule{Message: "handoff policy needs a value"},
			&HandoffPolicyRequiredSummaryRule{Message: "handoff policy needs a value"},
			&HandoffPolicySegmentLengthRule{MaxLength: 64},
			&HandoffPolicyCodePrefixRule{Prefix: "Q"},
			&HandoffPolicyLabelLengthRule{MaxLength: 64},
			&HandoffPolicyRequiredLabelRule{Message: "handoff policy needs this field"},
		},
	}
}

// HandoffPolicyStore keeps handoff policies by code.
type HandoffPolicyStore interface {
	Find(code string) (*HandoffPolicy, bool)
	Save(item *HandoffPolicy)
	Remove(code string) bool
	List() []*HandoffPolicy
}

// MemoryHandoffPolicyStore keeps records in memory, in the order they were first saved.
type MemoryHandoffPolicyStore struct {
	Items map[string]*HandoffPolicy
	Order []string
}

var _ HandoffPolicyStore = (*MemoryHandoffPolicyStore)(nil)

func (m *MemoryHandoffPolicyStore) Find(code string) (*HandoffPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffPolicyStore) Save(item *HandoffPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffPolicyStore) Remove(code string) bool {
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

func (m *MemoryHandoffPolicyStore) List() []*HandoffPolicy {
	out := []*HandoffPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffPolicyStore() HandoffPolicyStore {
	return &MemoryHandoffPolicyStore{Items: map[string]*HandoffPolicy{}, Order: []string{}}
}

// CachedHandoffPolicyStore serves reads from a short-lived cache in front of another store.
type CachedHandoffPolicyStore struct {
	Inner  HandoffPolicyStore
	Cache  *cache.TTLCache[*HandoffPolicy]
	Hits   int
	Misses int
}

var _ HandoffPolicyStore = (*CachedHandoffPolicyStore)(nil)

func (c *CachedHandoffPolicyStore) Find(code string) (*HandoffPolicy, bool) {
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

func (c *CachedHandoffPolicyStore) Save(item *HandoffPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffPolicyStore) List() []*HandoffPolicy {
	return c.Inner.List()
}

func NewCachedHandoffPolicyStore(inner HandoffPolicyStore, ttl int, clockValue clock.Clock) HandoffPolicyStore {
	return &CachedHandoffPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffPolicyQuery selects handoff policies. Empty fields match all.
type HandoffPolicyQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (h *HandoffPolicyQuery) Matches(item *HandoffPolicy) bool {
	if h.Segment != "" && text.Normalize(item.Segment) != text.Normalize(h.Segment) {
		return false
	}
	if item.Quantity < h.MinQuantity {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffPolicyQuery) Apply(items []*HandoffPolicy) []*HandoffPolicy {
	matched := collections.Filter(items, func(candidate *HandoffPolicy) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffPolicies(store HandoffPolicyStore, query *HandoffPolicyQuery) []*HandoffPolicy {
	return query.Apply(store.List())
}

// HandoffPolicyAdjuster is one step of the handoff policy calculation.
type HandoffPolicyAdjuster interface {
	Describe() string
	Adjust(item *HandoffPolicy, value float64) float64
}

type FlaggedHandoffPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffPolicyAdjuster = (*FlaggedHandoffPolicyAdjuster)(nil)

func (f *FlaggedHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffPolicyAdjuster) Adjust(item *HandoffPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentHandoffPolicyAdjuster struct {
	Percent float64
}

var _ HandoffPolicyAdjuster = (*PercentHandoffPolicyAdjuster)(nil)

func (p *PercentHandoffPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffPolicyAdjuster) Adjust(item *HandoffPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type HandoffPolicyThresholdOffsetAdjuster struct {
	Weight float64
}

var _ HandoffPolicyAdjuster = (*HandoffPolicyThresholdOffsetAdjuster)(nil)

func (h *HandoffPolicyThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", h.Weight)
}

func (h *HandoffPolicyThresholdOffsetAdjuster) Adjust(item *HandoffPolicy, value float64) float64 {
	return value + item.Threshold*h.Weight
}

// HandoffPolicyEngine runs the handoff policy steps in order and keeps a trace of each.
type HandoffPolicyEngine struct {
	Steps   []HandoffPolicyAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffPolicyEngine) Compute(item *HandoffPolicy) float64 {
	current := item.ProjectedVolume()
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

func (h *HandoffPolicyEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffPolicyEngine) EvaluateAll(items []*HandoffPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffPolicyEngine(flagsValue *flags.Registry) *HandoffPolicyEngine {
	return &HandoffPolicyEngine{
		Steps: []HandoffPolicyAdjuster{
			&FlaggedHandoffPolicyAdjuster{Flags: flagsValue, Flag: "handoff-policy-tiered", Percent: -3.1},
			&PercentHandoffPolicyAdjuster{Percent: -8.6},
			&HandoffPolicyThresholdOffsetAdjuster{Weight: 0.99},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 78595.1,
	}
}

// HandoffPolicyView how screens and exports show a handoff policy.
type HandoffPolicyView struct {
	Code        string
	Label       string
	Quantity    string
	Summary     string
	Segment     string
	VendorID    string
	Threshold   string
	WindowDays  string
	Budget      string
	Reviewer    string
	TaxCode     string
	StatusLabel string
}

func ToHandoffPolicyView(item *HandoffPolicy) *HandoffPolicyView {
	return &HandoffPolicyView{
		Code:        item.Code,
		Label:       item.Label,
		Quantity:    strconv.Itoa(item.Quantity),
		Summary:     item.Summary,
		Segment:     text.Truncate(item.Segment, 40),
		VendorID:    item.VendorID,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Reviewer:    item.Reviewer,
		TaxCode:     text.Truncate(item.TaxCode, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffPolicyViews(items []*HandoffPolicy) []*HandoffPolicyView {
	views := []*HandoffPolicyView{}
	for _, item := range items {
		views = append(views, ToHandoffPolicyView(item))
	}
	return views
}

func SumHandoffPolicyView(view *HandoffPolicyView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedQuantity) + parsedThreshold + float64(parsedWindowDays), nil
}

// HandoffPolicyBudgetFit counts how many amounts fit in a budget of 99520.0, in order.
func HandoffPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99520.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func HandoffPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeHandoffPolicyCode puts a handoff policy code in its canonical HP- form.
func NormalizeHandoffPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HP-") {
		return clean
	}
	return fmt.Sprintf("HP-%v", strings.ReplaceAll(clean, " ", "-"))
}
