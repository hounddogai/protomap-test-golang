package checkpoint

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

// HandoffThresholdStatus where a handoff threshold is in its life cycle.
type HandoffThresholdStatus string

const (
	HandoffThresholdStatusDraft     HandoffThresholdStatus = "draft"
	HandoffThresholdStatusPending   HandoffThresholdStatus = "pending"
	HandoffThresholdStatusActive    HandoffThresholdStatus = "active"
	HandoffThresholdStatusSuspended HandoffThresholdStatus = "suspended"
	HandoffThresholdStatusClosed    HandoffThresholdStatus = "closed"
)

// HandoffThreshold is a handoff threshold. Its code is unique within a tenant.
type HandoffThreshold struct {
	Code      string
	Name      string
	Visible   bool
	Tags      []string
	Margin    float64
	Segment   string
	VendorID  string
	UnitPrice float64
	Source    string
	Status    HandoffThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffThreshold) IsTerminal() bool {
	switch h.Status {
	case HandoffThresholdStatusClosed:
		return true
	}
	return false
}

func (h *HandoffThreshold) CanMoveTo(next HandoffThresholdStatus) bool {
	switch h.Status {
	case HandoffThresholdStatusDraft:
		switch next {
		case HandoffThresholdStatusActive, HandoffThresholdStatusClosed:
			return true
		}
		return false
	case HandoffThresholdStatusPending:
		return next == HandoffThresholdStatusSuspended
	case HandoffThresholdStatusActive:
		switch next {
		case HandoffThresholdStatusSuspended, HandoffThresholdStatusClosed:
			return true
		}
		return false
	case HandoffThresholdStatusSuspended:
		switch next {
		case HandoffThresholdStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffThreshold) MoveTo(next HandoffThresholdStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff threshold %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffThreshold) Label() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoffThreshold) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoffThreshold) ProjectedVolume() float64 {
	return math.Round(h.UnitPrice*h.Margin*100) / 100
}

func (h *HandoffThreshold) Copy() *HandoffThreshold {
	return &HandoffThreshold{
		Code:      h.Code,
		Name:      h.Name,
		Visible:   h.Visible,
		Tags:      h.Tags,
		Margin:    h.Margin,
		Segment:   h.Segment,
		VendorID:  h.VendorID,
		UnitPrice: h.UnitPrice,
		Source:    h.Source,
		Status:    h.Status,
	}
}

func (h *HandoffThreshold) GroupKey() string {
	return text.Normalize(h.Segment)
}

// NewHandoffThreshold starts a handoff threshold in status draft.
func NewHandoffThreshold(code string, name string) *HandoffThreshold {
	return &HandoffThreshold{
		Code:      code,
		Name:      name,
		Visible:   false,
		Tags:      []string{},
		Margin:    0.0,
		Segment:   "",
		VendorID:  "",
		UnitPrice: 0.0,
		Source:    "",
		Status:    HandoffThresholdStatusDraft,
	}
}

// HandoffThresholdRule is a rule a handoff threshold must pass. Check returns its problems, or none.
type HandoffThresholdRule interface {
	Check(item *HandoffThreshold) []string
}

type HandoffThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ HandoffThresholdRule = (*HandoffThresholdAllowedCodeRule)(nil)

func (h *HandoffThresholdAllowedCodeRule) Check(item *HandoffThreshold) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type HandoffThresholdCodePrefixRule struct {
	Prefix string
}

var _ HandoffThresholdRule = (*HandoffThresholdCodePrefixRule)(nil)

func (h *HandoffThresholdCodePrefixRule) Check(item *HandoffThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffThresholdRequiredSegmentRule struct {
	Message string
}

var _ HandoffThresholdRule = (*HandoffThresholdRequiredSegmentRule)(nil)

func (h *HandoffThresholdRequiredSegmentRule) Check(item *HandoffThreshold) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffThresholdCodeLengthRule struct {
	MaxLength int
}

var _ HandoffThresholdRule = (*HandoffThresholdCodeLengthRule)(nil)

func (h *HandoffThresholdCodeLengthRule) Check(item *HandoffThreshold) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffThresholdValidator runs every rule of a handoff threshold.
type HandoffThresholdValidator struct {
	Rules []HandoffThresholdRule
}

func (h *HandoffThresholdValidator) Validate(item *HandoffThreshold) []string {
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

func (h *HandoffThresholdValidator) RequireValid(item *HandoffThreshold) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffThresholdValidator) ValidateAll(items []*HandoffThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffThresholdValidator() *HandoffThresholdValidator {
	return &HandoffThresholdValidator{
		Rules: []HandoffThresholdRule{
			&HandoffThresholdAllowedCodeRule{Allowed: []string{"batched", "default", "legacy"}},
			&HandoffThresholdCodePrefixRule{Prefix: "OPS"},
			&HandoffThresholdRequiredSegmentRule{Message: "handoff threshold needs an entry"},
			&HandoffThresholdCodeLengthRule{MaxLength: 80},
		},
	}
}

// HandoffThresholdStore keeps handoff thresholds by code.
type HandoffThresholdStore interface {
	Find(code string) (*HandoffThreshold, bool)
	Save(item *HandoffThreshold)
	Remove(code string) bool
	List() []*HandoffThreshold
}

// MemoryHandoffThresholdStore keeps records in memory, in the order they were first saved.
type MemoryHandoffThresholdStore struct {
	Items map[string]*HandoffThreshold
	Order []string
}

var _ HandoffThresholdStore = (*MemoryHandoffThresholdStore)(nil)

func (m *MemoryHandoffThresholdStore) Find(code string) (*HandoffThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffThresholdStore) Save(item *HandoffThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffThresholdStore) Remove(code string) bool {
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

func (m *MemoryHandoffThresholdStore) List() []*HandoffThreshold {
	out := []*HandoffThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffThresholdStore() HandoffThresholdStore {
	return &MemoryHandoffThresholdStore{Items: map[string]*HandoffThreshold{}, Order: []string{}}
}

// CachedHandoffThresholdStore serves reads from a short-lived cache in front of another store.
type CachedHandoffThresholdStore struct {
	Inner  HandoffThresholdStore
	Cache  *cache.TTLCache[*HandoffThreshold]
	Hits   int
	Misses int
}

var _ HandoffThresholdStore = (*CachedHandoffThresholdStore)(nil)

func (c *CachedHandoffThresholdStore) Find(code string) (*HandoffThreshold, bool) {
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

func (c *CachedHandoffThresholdStore) Save(item *HandoffThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffThresholdStore) List() []*HandoffThreshold {
	return c.Inner.List()
}

func NewCachedHandoffThresholdStore(inner HandoffThresholdStore, ttl int, clockValue clock.Clock) HandoffThresholdStore {
	return &CachedHandoffThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffThresholdQuery selects handoff thresholds. Empty fields match all.
type HandoffThresholdQuery struct {
	Segment   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (h *HandoffThresholdQuery) Matches(item *HandoffThreshold) bool {
	if h.Segment != "" && text.Normalize(item.Segment) != text.Normalize(h.Segment) {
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

func (h *HandoffThresholdQuery) Apply(items []*HandoffThreshold) []*HandoffThreshold {
	matched := collections.Filter(items, func(candidate *HandoffThreshold) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffThresholds(store HandoffThresholdStore, query *HandoffThresholdQuery) []*HandoffThreshold {
	return query.Apply(store.List())
}

// HandoffThresholdModifier is one step of the handoff threshold calculation.
type HandoffThresholdModifier interface {
	Describe() string
	Adjust(item *HandoffThreshold, value float64) float64
}

type PercentHandoffThresholdAdjuster struct {
	Percent float64
}

var _ HandoffThresholdModifier = (*PercentHandoffThresholdAdjuster)(nil)

func (p *PercentHandoffThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffThresholdAdjuster) Adjust(item *HandoffThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentHandoffThresholdAdjuster struct {
	Factors map[string]float64
}

var _ HandoffThresholdModifier = (*SegmentHandoffThresholdAdjuster)(nil)

func (s *SegmentHandoffThresholdAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentHandoffThresholdAdjuster) Adjust(item *HandoffThreshold, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredHandoffThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffThresholdModifier = (*TieredHandoffThresholdAdjuster)(nil)

func (thta *TieredHandoffThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thta.Bounds))
}

func (thta *TieredHandoffThresholdAdjuster) Adjust(item *HandoffThreshold, value float64) float64 {
	for index := range len(thta.Bounds) {
		if value <= thta.Bounds[index] && index < len(thta.Rates) {
			return value * thta.Rates[index]
		}
	}
	return value
}

// HandoffThresholdEngine runs the handoff threshold steps in order and keeps a trace of each.
type HandoffThresholdEngine struct {
	Steps   []HandoffThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffThresholdEngine) Price(item *HandoffThreshold) float64 {
	current := item.ProjectedVolume()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffThresholdEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffThresholdEngine) EvaluateAll(items []*HandoffThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffThresholdEngine() *HandoffThresholdEngine {
	return &HandoffThresholdEngine{
		Steps: []HandoffThresholdModifier{
			&PercentHandoffThresholdAdjuster{Percent: 22.4},
			&SegmentHandoffThresholdAdjuster{Factors: map[string]float64{"south": 0.79}},
			&TieredHandoffThresholdAdjuster{
				Bounds: []float64{957.0, 2905.0, 8256.0},
				Rates:  []float64{0.98, 0.81, 0.84},
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 39257.1,
	}
}

// HandoffThresholdView how screens and exports show a handoff threshold.
type HandoffThresholdView struct {
	Code         string
	Name         string
	VisibleText  string
	Margin       string
	Segment      string
	VendorIDText string
	UnitPrice    string
	Source       string
	StatusLabel  string
}

func ToHandoffThresholdView(item *HandoffThreshold) *HandoffThresholdView {
	return &HandoffThresholdView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Segment:      item.Segment,
		VendorIDText: item.VendorID,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Source:       text.Truncate(item.Source, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffThresholdViews(items []*HandoffThreshold) []*HandoffThresholdView {
	views := []*HandoffThresholdView{}
	for _, item := range items {
		views = append(views, ToHandoffThresholdView(item))
	}
	return views
}

func SumHandoffThresholdView(view *HandoffThresholdView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMargin + parsedUnitPrice, nil
}

// HandoffThresholdReport totals of handoff thresholds by segment.
type HandoffThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffThresholdReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"segment", "count", "total", "share"})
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

func BuildHandoffThresholdReport(title string, items []*HandoffThreshold, clockValue clock.Clock) *HandoffThresholdReport {
	groups := collections.GroupBy(items, func(entry *HandoffThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffThreshold) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffThresholdReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffThresholdBudgetFit counts how many amounts fit in a budget of 49635.0, in order.
func HandoffThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49635.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyHandoffThreshold names the band a handoff threshold score falls in.
func ClassifyHandoffThreshold(score float64) string {
	if score < 1.0 {
		return "elevated"
	}
	if score < 89.2 {
		return "high"
	}
	return "critical"
}
