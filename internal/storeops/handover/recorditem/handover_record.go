// Package recorditem holds the handover record records of storeops's handover work, and the rules, stores,
// and calculations around them.
package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverRecordStatus where a handover record is in its life cycle.
type HandoverRecordStatus string

const (
	HandoverRecordStatusIdle     HandoverRecordStatus = "idle"
	HandoverRecordStatusWarming  HandoverRecordStatus = "warming"
	HandoverRecordStatusReady    HandoverRecordStatus = "ready"
	HandoverRecordStatusDraining HandoverRecordStatus = "draining"
	HandoverRecordStatusStopped  HandoverRecordStatus = "stopped"
)

// HandoverRecord is the record of a handover record and its current status.
type HandoverRecord struct {
	Code         string
	Label        string
	Description  string
	Attempts     int
	Retries      int
	DiscountRate float64
	Archived     bool
	Currency     string
	Status       HandoverRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverRecord) IsTerminal() bool {
	switch h.Status {
	case HandoverRecordStatusStopped:
		return true
	}
	return false
}

func (h *HandoverRecord) CanMoveTo(next HandoverRecordStatus) bool {
	switch h.Status {
	case HandoverRecordStatusIdle:
		return next == HandoverRecordStatusWarming || next == HandoverRecordStatusStopped
	case HandoverRecordStatusWarming:
		return next == HandoverRecordStatusReady || next == HandoverRecordStatusStopped
	case HandoverRecordStatusReady:
		switch next {
		case HandoverRecordStatusDraining, HandoverRecordStatusStopped:
			return true
		}
		return false
	case HandoverRecordStatusDraining:
		switch next {
		case HandoverRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverRecord) MoveTo(next HandoverRecordStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover record %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverRecord) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Label)
}

func (h *HandoverRecord) EffectiveExposure() float64 {
	return math.Round(float64(h.Attempts)*h.DiscountRate*100) / 100
}

func (h *HandoverRecord) Copy() *HandoverRecord {
	return &HandoverRecord{
		Code:         h.Code,
		Label:        h.Label,
		Description:  h.Description,
		Attempts:     h.Attempts,
		Retries:      h.Retries,
		DiscountRate: h.DiscountRate,
		Archived:     h.Archived,
		Currency:     h.Currency,
		Status:       h.Status,
	}
}

func (h *HandoverRecord) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoverRecord starts a handover record in status idle.
func NewHandoverRecord(code string, label string) *HandoverRecord {
	return &HandoverRecord{
		Code:         code,
		Label:        label,
		Description:  "",
		Attempts:     0,
		Retries:      0,
		DiscountRate: 0.0,
		Archived:     false,
		Currency:     "",
		Status:       HandoverRecordStatusIdle,
	}
}

// HandoverRecordRule is a rule a handover record must pass. Check returns its problems, or none.
type HandoverRecordRule interface {
	Check(item *HandoverRecord) []string
}

type HandoverRecordCurrencyLengthRule struct {
	MaxLength int
}

var _ HandoverRecordRule = (*HandoverRecordCurrencyLengthRule)(nil)

func (h *HandoverRecordCurrencyLengthRule) Check(item *HandoverRecord) []string {
	size := len(item.Currency)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverRecordDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverRecordRule = (*HandoverRecordDiscountRateRangeRule)(nil)

func (h *HandoverRecordDiscountRateRangeRule) Check(item *HandoverRecord) []string {
	value := item.DiscountRate
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverRecordRequiredDescriptionRule struct {
	Message string
}

var _ HandoverRecordRule = (*HandoverRecordRequiredDescriptionRule)(nil)

func (h *HandoverRecordRequiredDescriptionRule) Check(item *HandoverRecord) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverRecordValidator runs every rule of a handover record.
type HandoverRecordValidator struct {
	Rules []HandoverRecordRule
}

func (h *HandoverRecordValidator) Validate(item *HandoverRecord) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverRecordValidator) RequireValid(item *HandoverRecord) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverRecordValidator) ValidateAll(items []*HandoverRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverRecordValidator() *HandoverRecordValidator {
	return &HandoverRecordValidator{
		Rules: []HandoverRecordRule{
			&HandoverRecordCurrencyLengthRule{MaxLength: 255},
			&HandoverRecordDiscountRateRangeRule{Min: 7.8, Max: 4743.8},
			&HandoverRecordRequiredDescriptionRule{Message: "handover record needs this field"},
		},
	}
}

// HandoverRecordStore keeps handover records by code.
type HandoverRecordStore interface {
	Find(code string) (*HandoverRecord, bool)
	Save(item *HandoverRecord)
	Remove(code string) bool
	List() []*HandoverRecord
}

// MemoryHandoverRecordStore keeps records in memory, in the order they were first saved.
type MemoryHandoverRecordStore struct {
	Items map[string]*HandoverRecord
	Order []string
}

var _ HandoverRecordStore = (*MemoryHandoverRecordStore)(nil)

func (m *MemoryHandoverRecordStore) Find(code string) (*HandoverRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverRecordStore) Save(item *HandoverRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverRecordStore) Remove(code string) bool {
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

func (m *MemoryHandoverRecordStore) List() []*HandoverRecord {
	out := []*HandoverRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverRecordStore() HandoverRecordStore {
	return &MemoryHandoverRecordStore{Items: map[string]*HandoverRecord{}, Order: []string{}}
}

// CachedHandoverRecordStore serves reads from a short-lived cache in front of another store.
type CachedHandoverRecordStore struct {
	Inner  HandoverRecordStore
	Cache  *cache.TTLCache[*HandoverRecord]
	Hits   int
	Misses int
}

var _ HandoverRecordStore = (*CachedHandoverRecordStore)(nil)

func (c *CachedHandoverRecordStore) Find(code string) (*HandoverRecord, bool) {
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

func (c *CachedHandoverRecordStore) Save(item *HandoverRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverRecordStore) List() []*HandoverRecord {
	return c.Inner.List()
}

func NewCachedHandoverRecordStore(inner HandoverRecordStore, ttl int, clockValue clock.Clock) HandoverRecordStore {
	return &CachedHandoverRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverRecord](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverRecordQuery selects handover records. Empty fields match all.
type HandoverRecordQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (h *HandoverRecordQuery) Matches(item *HandoverRecord) bool {
	if h.Label != "" && text.Normalize(item.Label) != text.Normalize(h.Label) {
		return false
	}
	if item.Retries < h.MinRetries {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverRecordQuery) Apply(items []*HandoverRecord) []*HandoverRecord {
	matched := collections.Filter(items, func(candidate *HandoverRecord) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverRecords(store HandoverRecordStore, query *HandoverRecordQuery) []*HandoverRecord {
	return query.Apply(store.List())
}

// HandoverRecordAdjuster is one step of the handover record calculation.
type HandoverRecordAdjuster interface {
	Describe() string
	Adjust(item *HandoverRecord, value float64) float64
}

type FlaggedHandoverRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverRecordAdjuster = (*FlaggedHandoverRecordAdjuster)(nil)

func (f *FlaggedHandoverRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverRecordAdjuster) Adjust(item *HandoverRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelHandoverRecordAdjuster struct {
	Factors map[string]float64
}

var _ HandoverRecordAdjuster = (*LabelHandoverRecordAdjuster)(nil)

func (l *LabelHandoverRecordAdjuster) Describe() string {
	return "by label"
}

func (l *LabelHandoverRecordAdjuster) Adjust(item *HandoverRecord, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumHandoverRecordAdjuster struct {
	Minimum float64
}

var _ HandoverRecordAdjuster = (*MinimumHandoverRecordAdjuster)(nil)

func (m *MinimumHandoverRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverRecordAdjuster) Adjust(item *HandoverRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoverRecordEngine runs the handover record steps in order and keeps a trace of each.
type HandoverRecordEngine struct {
	Steps   []HandoverRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverRecordEngine) Run(item *HandoverRecord) float64 {
	current := item.EffectiveExposure()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoverRecordEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverRecordEngine) EvaluateAll(items []*HandoverRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoverRecordEngine(flagsValue *flags.Registry) *HandoverRecordEngine {
	return &HandoverRecordEngine{
		Steps: []HandoverRecordAdjuster{
			&FlaggedHandoverRecordAdjuster{Flags: flagsValue, Flag: "handover-record-primary", Percent: 7.0},
			&LabelHandoverRecordAdjuster{Factors: map[string]float64{"east": 0.92, "central": 1.17}},
			&MinimumHandoverRecordAdjuster{Minimum: 35.2},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 94744.3,
	}
}

// HandoverRecordView how screens and exports show a handover record.
type HandoverRecordView struct {
	Code         string
	LabelText    string
	Description  string
	AttemptsText string
	Retries      string
	DiscountRate string
	Archived     string
	CurrencyText string
	StatusLabel  string
}

func ToHandoverRecordView(item *HandoverRecord) *HandoverRecordView {
	return &HandoverRecordView{
		Code:         item.Code,
		LabelText:    item.Label,
		Description:  text.Truncate(item.Description, 120),
		AttemptsText: strconv.Itoa(item.Attempts),
		Retries:      strconv.Itoa(item.Retries),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		CurrencyText: item.Currency,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverRecordViews(items []*HandoverRecord) []*HandoverRecordView {
	views := []*HandoverRecordView{}
	for _, item := range items {
		views = append(views, ToHandoverRecordView(item))
	}
	return views
}

func SumHandoverRecordView(view *HandoverRecordView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedRetries) + parsedDiscountRate, nil
}

// HandoverRecordReport totals of handover records by label.
type HandoverRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverRecordReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"label", "count", "total", "share"})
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

func BuildHandoverRecordReport(title string, items []*HandoverRecord, clockValue clock.Clock) *HandoverRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &HandoverRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverRecordManager moves handover records through their life cycle and keeps a journal of what it did.
type HandoverRecordManager struct {
	Store     HandoverRecordStore
	Validator *HandoverRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverRecordEngine
}

func (h *HandoverRecordManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverRecordManager) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover record %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverRecordStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (h *HandoverRecordManager) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover record %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverRecordStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (h *HandoverRecordManager) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover record %v not found", code)
	}
	result := h.Engine.Run(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverRecordManager) Sweep(cutoff int) int {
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

func NewHandoverRecordManager(store HandoverRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoverRecordManager {
	return &HandoverRecordManager{
		Store:     store,
		Validator: DefaultHandoverRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverRecordEngine(flagsValue),
	}
}

// ProbeHandoverRecord runs the default retry policy against a probe that succeeds late.
func ProbeHandoverRecord() int {
	policy := retry.DefaultPolicy("handover-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func HandoverRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func HandoverRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
