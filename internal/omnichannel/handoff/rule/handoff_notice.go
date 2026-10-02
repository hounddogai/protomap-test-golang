package rule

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

// HandoffNoticeStatus where a handoff notice is in its life cycle.
type HandoffNoticeStatus string

const (
	HandoffNoticeStatusIdle     HandoffNoticeStatus = "idle"
	HandoffNoticeStatusWarming  HandoffNoticeStatus = "warming"
	HandoffNoticeStatusReady    HandoffNoticeStatus = "ready"
	HandoffNoticeStatusDraining HandoffNoticeStatus = "draining"
	HandoffNoticeStatusStopped  HandoffNoticeStatus = "stopped"
)

// HandoffNotice is a handoff notice. Its code is unique within a tenant.
type HandoffNotice struct {
	Code      string
	Title     string
	Revision  int
	PromoCode string
	Summary   string
	Unit      string
	PackSize  int
	Limit     int
	Status    HandoffNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffNotice) IsTerminal() bool {
	switch h.Status {
	case HandoffNoticeStatusStopped:
		return true
	}
	return false
}

func (h *HandoffNotice) CanMoveTo(next HandoffNoticeStatus) bool {
	switch h.Status {
	case HandoffNoticeStatusIdle:
		switch next {
		case HandoffNoticeStatusWarming:
			return true
		}
		return false
	case HandoffNoticeStatusWarming:
		return next == HandoffNoticeStatusDraining || next == HandoffNoticeStatusStopped
	case HandoffNoticeStatusReady:
		return next == HandoffNoticeStatusDraining || next == HandoffNoticeStatusStopped
	case HandoffNoticeStatusDraining:
		switch next {
		case HandoffNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffNotice) MoveTo(next HandoffNoticeStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff notice %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Revision += 1
	return nil
}

func (h *HandoffNotice) Label() string {
	return fmt.Sprintf("%v %v", "handoff notice", h.Code)
}

func (h *HandoffNotice) ProjectedExposure() float64 {
	return math.Round((float64(h.Limit)+float64(h.Revision))*100) / 100
}

func (h *HandoffNotice) Copy() *HandoffNotice {
	return &HandoffNotice{
		Code:      h.Code,
		Title:     h.Title,
		Revision:  h.Revision,
		PromoCode: h.PromoCode,
		Summary:   h.Summary,
		Unit:      h.Unit,
		PackSize:  h.PackSize,
		Limit:     h.Limit,
		Status:    h.Status,
	}
}

func (h *HandoffNotice) GroupKey() string {
	return text.Normalize(h.Unit)
}

// NewHandoffNotice starts a handoff notice in status idle.
func NewHandoffNotice(code string, title string) *HandoffNotice {
	return &HandoffNotice{
		Code:      code,
		Title:     title,
		Revision:  0,
		PromoCode: "",
		Summary:   "",
		Unit:      "",
		PackSize:  0,
		Limit:     0,
		Status:    HandoffNoticeStatusIdle,
	}
}

// HandoffNoticeRule is a rule a handoff notice must pass. Check returns its problems, or none.
type HandoffNoticeRule interface {
	Check(item *HandoffNotice) []string
}

type HandoffNoticeLimitRangeRule struct {
	Min int
	Max int
}

var _ HandoffNoticeRule = (*HandoffNoticeLimitRangeRule)(nil)

func (h *HandoffNoticeLimitRangeRule) Check(item *HandoffNotice) []string {
	value := item.Limit
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffNoticeCodePrefixRule struct {
	Prefix string
}

var _ HandoffNoticeRule = (*HandoffNoticeCodePrefixRule)(nil)

func (h *HandoffNoticeCodePrefixRule) Check(item *HandoffNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffNoticeRequiredPromoCodeRule struct {
	Message string
}

var _ HandoffNoticeRule = (*HandoffNoticeRequiredPromoCodeRule)(nil)

func (h *HandoffNoticeRequiredPromoCodeRule) Check(item *HandoffNotice) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffNoticePackSizeRangeRule struct {
	Min int
	Max int
}

var _ HandoffNoticeRule = (*HandoffNoticePackSizeRangeRule)(nil)

func (h *HandoffNoticePackSizeRangeRule) Check(item *HandoffNotice) []string {
	value := item.PackSize
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffNoticeTitleLengthRule struct {
	MaxLength int
}

var _ HandoffNoticeRule = (*HandoffNoticeTitleLengthRule)(nil)

func (h *HandoffNoticeTitleLengthRule) Check(item *HandoffNotice) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffNoticeValidator runs every rule of a handoff notice.
type HandoffNoticeValidator struct {
	Rules []HandoffNoticeRule
}

func (h *HandoffNoticeValidator) Validate(item *HandoffNotice) []string {
	problems := []string{}
	for _, ruleValue := range h.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffNoticeValidator) RequireValid(item *HandoffNotice) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffNoticeValidator) ValidateAll(items []*HandoffNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffNoticeValidator() *HandoffNoticeValidator {
	return &HandoffNoticeValidator{
		Rules: []HandoffNoticeRule{
			&HandoffNoticeLimitRangeRule{Min: 64, Max: 255},
			&HandoffNoticeCodePrefixRule{Prefix: "OPS"},
			&HandoffNoticeRequiredPromoCodeRule{Message: "handoff notice needs an entry"},
			&HandoffNoticePackSizeRangeRule{Min: 32, Max: 255},
			&HandoffNoticeTitleLengthRule{MaxLength: 80},
		},
	}
}

// HandoffNoticeStore keeps handoff notices by code.
type HandoffNoticeStore interface {
	Find(code string) (*HandoffNotice, bool)
	Save(item *HandoffNotice)
	Remove(code string) bool
	List() []*HandoffNotice
}

// MemoryHandoffNoticeStore keeps records in memory, in the order they were first saved.
type MemoryHandoffNoticeStore struct {
	Items map[string]*HandoffNotice
	Order []string
}

var _ HandoffNoticeStore = (*MemoryHandoffNoticeStore)(nil)

func (m *MemoryHandoffNoticeStore) Find(code string) (*HandoffNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffNoticeStore) Save(item *HandoffNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffNoticeStore) Remove(code string) bool {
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

func (m *MemoryHandoffNoticeStore) List() []*HandoffNotice {
	out := []*HandoffNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffNoticeStore() HandoffNoticeStore {
	return &MemoryHandoffNoticeStore{Items: map[string]*HandoffNotice{}, Order: []string{}}
}

// CachedHandoffNoticeStore serves reads from a short-lived cache in front of another store.
type CachedHandoffNoticeStore struct {
	Inner  HandoffNoticeStore
	Cache  *cache.TTLCache[*HandoffNotice]
	Hits   int
	Misses int
}

var _ HandoffNoticeStore = (*CachedHandoffNoticeStore)(nil)

func (c *CachedHandoffNoticeStore) Find(code string) (*HandoffNotice, bool) {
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

func (c *CachedHandoffNoticeStore) Save(item *HandoffNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffNoticeStore) List() []*HandoffNotice {
	return c.Inner.List()
}

func NewCachedHandoffNoticeStore(inner HandoffNoticeStore, ttl int, clockValue clock.Clock) HandoffNoticeStore {
	return &CachedHandoffNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffNoticeQuery selects handoff notices. Empty fields match all.
type HandoffNoticeQuery struct {
	Unit        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (h *HandoffNoticeQuery) Matches(item *HandoffNotice) bool {
	if h.Unit != "" && text.Normalize(item.Unit) != text.Normalize(h.Unit) {
		return false
	}
	if item.Revision < h.MinRevision {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffNoticeQuery) Apply(items []*HandoffNotice) []*HandoffNotice {
	matched := collections.Filter(items, func(candidate *HandoffNotice) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffNotices(store HandoffNoticeStore, query *HandoffNoticeQuery) []*HandoffNotice {
	return query.Apply(store.List())
}

// HandoffNoticeAdjuster is one step of the handoff notice calculation.
type HandoffNoticeAdjuster interface {
	Describe() string
	Adjust(item *HandoffNotice, value float64) float64
}

type HandoffNoticePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ HandoffNoticeAdjuster = (*HandoffNoticePackSizeOffsetAdjuster)(nil)

func (h *HandoffNoticePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", h.Weight)
}

func (h *HandoffNoticePackSizeOffsetAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	return value + float64(item.PackSize)*h.Weight
}

type TieredHandoffNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffNoticeAdjuster = (*TieredHandoffNoticeAdjuster)(nil)

func (thna *TieredHandoffNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thna.Bounds))
}

func (thna *TieredHandoffNoticeAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	for index := range len(thna.Bounds) {
		if value <= thna.Bounds[index] && index < len(thna.Rates) {
			return value * thna.Rates[index]
		}
	}
	return value
}

type PercentHandoffNoticeAdjuster struct {
	Percent float64
}

var _ HandoffNoticeAdjuster = (*PercentHandoffNoticeAdjuster)(nil)

func (p *PercentHandoffNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffNoticeAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UnitHandoffNoticeAdjuster struct {
	Factors map[string]float64
}

var _ HandoffNoticeAdjuster = (*UnitHandoffNoticeAdjuster)(nil)

func (u *UnitHandoffNoticeAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitHandoffNoticeAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapHandoffNoticeAdjuster struct {
	Cap float64
}

var _ HandoffNoticeAdjuster = (*CapHandoffNoticeAdjuster)(nil)

func (c *CapHandoffNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffNoticeAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingHandoffNoticeAdjuster struct {
	Step float64
}

var _ HandoffNoticeAdjuster = (*RoundingHandoffNoticeAdjuster)(nil)

func (r *RoundingHandoffNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffNoticeAdjuster) Adjust(item *HandoffNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoffNoticeEngine runs the handoff notice steps in order and keeps a trace of each.
type HandoffNoticeEngine struct {
	Steps   []HandoffNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffNoticeEngine) Run(item *HandoffNotice) float64 {
	current := item.ProjectedExposure()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffNoticeEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffNoticeEngine) EvaluateAll(items []*HandoffNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffNoticeEngine() *HandoffNoticeEngine {
	return &HandoffNoticeEngine{
		Steps: []HandoffNoticeAdjuster{
			&HandoffNoticePackSizeOffsetAdjuster{Weight: 1.28},
			&TieredHandoffNoticeAdjuster{
				Bounds: []float64{2071.0, 6817.0, 9217.0},
				Rates:  []float64{1.2, 1.01, 1.03},
			},
			&PercentHandoffNoticeAdjuster{Percent: -17.9},
			&UnitHandoffNoticeAdjuster{Factors: map[string]float64{"north": 0.87, "online": 1.03}},
			&CapHandoffNoticeAdjuster{Cap: 13035.0},
			&RoundingHandoffNoticeAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 32531.0,
	}
}

// HandoffNoticeReport totals of handoff notices by unit.
type HandoffNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffNoticeReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"unit", "count", "total", "share"})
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

func BuildHandoffNoticeReport(title string, items []*HandoffNotice, clockValue clock.Clock) *HandoffNoticeReport {
	groups := collections.GroupBy(items, func(entry *HandoffNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffNotice) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffNoticeCoordinator moves handoff notices through their life cycle and keeps a journal of what it did.
type HandoffNoticeCoordinator struct {
	Store     HandoffNoticeStore
	Validator *HandoffNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffNoticeEngine
}

func (h *HandoffNoticeCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffNoticeCoordinator) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff notice %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffNoticeStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (h *HandoffNoticeCoordinator) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff notice %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffNoticeStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (h *HandoffNoticeCoordinator) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff notice %v not found", code)
	}
	result := h.Engine.Run(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffNoticeCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffNoticeCoordinator(store HandoffNoticeStore, clockValue clock.Clock) *HandoffNoticeCoordinator {
	return &HandoffNoticeCoordinator{
		Store:     store,
		Validator: DefaultHandoffNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffNoticeEngine(),
	}
}

// ClassifyHandoffNotice names the band a handoff notice score falls in.
func ClassifyHandoffNotice(score float64) string {
	if score < 73.8 {
		return "medium"
	}
	if score < 75.6 {
		return "critical"
	}
	return "high"
}

// HandoffNoticeBudgetFit counts how many amounts fit in a budget of 12870.0, in order.
func HandoffNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12870.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
