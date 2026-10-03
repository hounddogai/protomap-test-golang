// Package ledger holds the handover ledger records of storeops's handover work, and the rules, stores, and
// calculations around them.
package ledger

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

// HandoverLedgerStatus where a handover ledger is in its life cycle.
type HandoverLedgerStatus string

const (
	HandoverLedgerStatusDraft     HandoverLedgerStatus = "draft"
	HandoverLedgerStatusPending   HandoverLedgerStatus = "pending"
	HandoverLedgerStatusActive    HandoverLedgerStatus = "active"
	HandoverLedgerStatusSuspended HandoverLedgerStatus = "suspended"
	HandoverLedgerStatusClosed    HandoverLedgerStatus = "closed"
)

// HandoverLedger is one handover ledger, with what the planners need to act on it.
type HandoverLedger struct {
	Code         string
	Name         string
	Threshold    float64
	ReorderPoint int
	CreatedAt    int
	Rate         float64
	Weight       float64
	Country      string
	Locale       string
	Title        string
	Status       HandoverLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverLedger) IsTerminal() bool {
	switch h.Status {
	case HandoverLedgerStatusClosed:
		return true
	}
	return false
}

func (h *HandoverLedger) CanMoveTo(next HandoverLedgerStatus) bool {
	switch h.Status {
	case HandoverLedgerStatusDraft:
		switch next {
		case HandoverLedgerStatusActive:
			return true
		}
		return false
	case HandoverLedgerStatusPending:
		return next == HandoverLedgerStatusSuspended || next == HandoverLedgerStatusClosed
	case HandoverLedgerStatusActive:
		switch next {
		case HandoverLedgerStatusSuspended:
			return true
		}
		return false
	case HandoverLedgerStatusSuspended:
		switch next {
		case HandoverLedgerStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverLedger) MoveTo(next HandoverLedgerStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover ledger %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.CreatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverLedger) Label() string {
	return fmt.Sprintf("%v %v", "handover ledger", h.Code)
}

func (h *HandoverLedger) AdjustedVolume() float64 {
	return math.Round((float64(h.ReorderPoint)+h.Threshold)*100) / 100
}

func (h *HandoverLedger) Copy() *HandoverLedger {
	return &HandoverLedger{
		Code:         h.Code,
		Name:         h.Name,
		Threshold:    h.Threshold,
		ReorderPoint: h.ReorderPoint,
		CreatedAt:    h.CreatedAt,
		Rate:         h.Rate,
		Weight:       h.Weight,
		Country:      h.Country,
		Locale:       h.Locale,
		Title:        h.Title,
		Status:       h.Status,
	}
}

func (h *HandoverLedger) GroupKey() string {
	return text.Normalize(h.Country)
}

// NewHandoverLedger starts a handover ledger in status draft.
func NewHandoverLedger(code string, name string) *HandoverLedger {
	return &HandoverLedger{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		ReorderPoint: 0,
		CreatedAt:    0,
		Rate:         0.0,
		Weight:       0.0,
		Country:      "",
		Locale:       "",
		Title:        "",
		Status:       HandoverLedgerStatusDraft,
	}
}

// HandoverLedgerRule is a rule a handover ledger must pass. Check returns its problems, or none.
type HandoverLedgerRule interface {
	Check(item *HandoverLedger) []string
}

type HandoverLedgerCodePrefixRule struct {
	Prefix string
}

var _ HandoverLedgerRule = (*HandoverLedgerCodePrefixRule)(nil)

func (h *HandoverLedgerCodePrefixRule) Check(item *HandoverLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverLedgerAllowedCodeRule struct {
	Allowed []string
}

var _ HandoverLedgerRule = (*HandoverLedgerAllowedCodeRule)(nil)

func (h *HandoverLedgerAllowedCodeRule) Check(item *HandoverLedger) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type HandoverLedgerRequiredNameRule struct {
	Message string
}

var _ HandoverLedgerRule = (*HandoverLedgerRequiredNameRule)(nil)

func (h *HandoverLedgerRequiredNameRule) Check(item *HandoverLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverLedgerRequiredCountryRule struct {
	Message string
}

var _ HandoverLedgerRule = (*HandoverLedgerRequiredCountryRule)(nil)

func (h *HandoverLedgerRequiredCountryRule) Check(item *HandoverLedger) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverLedgerReorderPointRangeRule struct {
	Min int
	Max int
}

var _ HandoverLedgerRule = (*HandoverLedgerReorderPointRangeRule)(nil)

func (h *HandoverLedgerReorderPointRangeRule) Check(item *HandoverLedger) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, h.Max))
	}
	return problems
}

// HandoverLedgerValidator runs every rule of a handover ledger.
type HandoverLedgerValidator struct {
	Rules []HandoverLedgerRule
}

func (h *HandoverLedgerValidator) Validate(item *HandoverLedger) []string {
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

func (h *HandoverLedgerValidator) RequireValid(item *HandoverLedger) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverLedgerValidator) ValidateAll(items []*HandoverLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverLedgerValidator() *HandoverLedgerValidator {
	return &HandoverLedgerValidator{
		Rules: []HandoverLedgerRule{
			&HandoverLedgerCodePrefixRule{Prefix: "Q"},
			&HandoverLedgerAllowedCodeRule{Allowed: []string{"lenient"}},
			&HandoverLedgerRequiredNameRule{Message: "handover ledger needs this field"},
			&HandoverLedgerRequiredCountryRule{Message: "handover ledger needs an entry"},
			&HandoverLedgerReorderPointRangeRule{Min: 64, Max: 80},
		},
	}
}

// HandoverLedgerStore keeps handover ledgers by code.
type HandoverLedgerStore interface {
	Find(code string) (*HandoverLedger, bool)
	Save(item *HandoverLedger)
	Remove(code string) bool
	List() []*HandoverLedger
}

// MemoryHandoverLedgerStore keeps records in memory, in the order they were first saved.
type MemoryHandoverLedgerStore struct {
	Items map[string]*HandoverLedger
	Order []string
}

var _ HandoverLedgerStore = (*MemoryHandoverLedgerStore)(nil)

func (m *MemoryHandoverLedgerStore) Find(code string) (*HandoverLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverLedgerStore) Save(item *HandoverLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverLedgerStore) Remove(code string) bool {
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

func (m *MemoryHandoverLedgerStore) List() []*HandoverLedger {
	out := []*HandoverLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverLedgerStore() HandoverLedgerStore {
	return &MemoryHandoverLedgerStore{Items: map[string]*HandoverLedger{}, Order: []string{}}
}

// CachedHandoverLedgerStore serves reads from a short-lived cache in front of another store.
type CachedHandoverLedgerStore struct {
	Inner  HandoverLedgerStore
	Cache  *cache.TTLCache[*HandoverLedger]
	Hits   int
	Misses int
}

var _ HandoverLedgerStore = (*CachedHandoverLedgerStore)(nil)

func (c *CachedHandoverLedgerStore) Find(code string) (*HandoverLedger, bool) {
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

func (c *CachedHandoverLedgerStore) Save(item *HandoverLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverLedgerStore) List() []*HandoverLedger {
	return c.Inner.List()
}

func NewCachedHandoverLedgerStore(inner HandoverLedgerStore, ttl int, clockValue clock.Clock) HandoverLedgerStore {
	return &CachedHandoverLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverLedgerQuery selects handover ledgers. Empty fields match all.
type HandoverLedgerQuery struct {
	Country   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (h *HandoverLedgerQuery) Matches(item *HandoverLedger) bool {
	if h.Country != "" && text.Normalize(item.Country) != text.Normalize(h.Country) {
		return false
	}
	if item.Weight < h.MinWeight {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverLedgerQuery) Apply(items []*HandoverLedger) []*HandoverLedger {
	matched := collections.Filter(items, func(candidate *HandoverLedger) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverLedgers(store HandoverLedgerStore, query *HandoverLedgerQuery) []*HandoverLedger {
	return query.Apply(store.List())
}

// HandoverLedgerStep is one step of the handover ledger calculation.
type HandoverLedgerStep interface {
	Describe() string
	Adjust(item *HandoverLedger, value float64) float64
}

type PercentHandoverLedgerAdjuster struct {
	Percent float64
}

var _ HandoverLedgerStep = (*PercentHandoverLedgerAdjuster)(nil)

func (p *PercentHandoverLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverLedgerAdjuster) Adjust(item *HandoverLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryHandoverLedgerAdjuster struct {
	Factors map[string]float64
}

var _ HandoverLedgerStep = (*CountryHandoverLedgerAdjuster)(nil)

func (c *CountryHandoverLedgerAdjuster) Describe() string {
	return "by country"
}

func (c *CountryHandoverLedgerAdjuster) Adjust(item *HandoverLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoverLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverLedgerStep = (*FlaggedHandoverLedgerAdjuster)(nil)

func (f *FlaggedHandoverLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverLedgerAdjuster) Adjust(item *HandoverLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumHandoverLedgerAdjuster struct {
	Minimum float64
}

var _ HandoverLedgerStep = (*MinimumHandoverLedgerAdjuster)(nil)

func (m *MinimumHandoverLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverLedgerAdjuster) Adjust(item *HandoverLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoverLedgerEngine runs the handover ledger steps in order and keeps a trace of each.
type HandoverLedgerEngine struct {
	Steps   []HandoverLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverLedgerEngine) Evaluate(item *HandoverLedger) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoverLedgerEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverLedgerEngine) EvaluateAll(items []*HandoverLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverLedgerEngine(flagsValue *flags.Registry) *HandoverLedgerEngine {
	return &HandoverLedgerEngine{
		Steps: []HandoverLedgerStep{
			&PercentHandoverLedgerAdjuster{Percent: -6.2},
			&CountryHandoverLedgerAdjuster{
				Factors: map[string]float64{"north": 1.03, "west": 1.18, "east": 0.83},
			},
			&FlaggedHandoverLedgerAdjuster{Flags: flagsValue, Flag: "handover-ledger-seasonal", Percent: -1.6},
			&MinimumHandoverLedgerAdjuster{Minimum: 0.7},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 30226.9,
	}
}

// HandoverLedgerView how screens and exports show a handover ledger.
type HandoverLedgerView struct {
	CodeText      string
	Name          string
	ThresholdText string
	ReorderPoint  string
	CreatedAt     string
	Rate          string
	WeightText    string
	Country       string
	Locale        string
	Title         string
	StatusLabel   string
}

func ToHandoverLedgerView(item *HandoverLedger) *HandoverLedgerView {
	return &HandoverLedgerView{
		CodeText:      text.Truncate(item.Code, 64),
		Name:          item.Name,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Country:       item.Country,
		Locale:        item.Locale,
		Title:         text.Truncate(item.Title, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverLedgerViews(items []*HandoverLedger) []*HandoverLedgerView {
	views := []*HandoverLedgerView{}
	for _, item := range items {
		views = append(views, ToHandoverLedgerView(item))
	}
	return views
}

func SumHandoverLedgerView(view *HandoverLedgerView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedThreshold + float64(parsedReorderPoint) + float64(parsedCreatedAt), nil
}

// HandoverLedgerReport totals of handover ledgers by country.
type HandoverLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverLedgerReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"country", "count", "total", "share"})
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

func BuildHandoverLedgerReport(title string, items []*HandoverLedger, clockValue clock.Clock) *HandoverLedgerReport {
	groups := collections.GroupBy(items, func(entry *HandoverLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoverLedger) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoverLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverLedgerDesk moves handover ledgers through their life cycle and keeps a journal of what it did.
type HandoverLedgerDesk struct {
	Store     HandoverLedgerStore
	Validator *HandoverLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverLedgerEngine
}

func (h *HandoverLedgerDesk) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverLedgerDesk) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover ledger %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverLedgerStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoverLedgerDesk) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover ledger %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverLedgerStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoverLedgerDesk) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover ledger %v not found", code)
	}
	result := h.Engine.Evaluate(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverLedgerDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewHandoverLedgerDesk(store HandoverLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoverLedgerDesk {
	return &HandoverLedgerDesk{
		Store:     store,
		Validator: DefaultHandoverLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverLedgerEngine(flagsValue),
	}
}

// HandoverLedgerBudgetFit counts how many amounts fit in a budget of 1461.0, in order.
func HandoverLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1461.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyHandoverLedger names the band a handover ledger score falls in.
func ClassifyHandoverLedger(score float64) string {
	if score < 61.6 {
		return "medium"
	}
	if score < 65.8 {
		return "critical"
	}
	return "watch"
}

// ProbeHandoverLedger runs the default retry policy against a probe that succeeds late.
func ProbeHandoverLedger() int {
	policy := retry.DefaultPolicy("handover-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
