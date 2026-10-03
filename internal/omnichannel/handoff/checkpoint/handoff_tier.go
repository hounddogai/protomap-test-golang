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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffTierStatus where a handoff tier is in its life cycle.
type HandoffTierStatus string

const (
	HandoffTierStatusDraft     HandoffTierStatus = "draft"
	HandoffTierStatusPending   HandoffTierStatus = "pending"
	HandoffTierStatusActive    HandoffTierStatus = "active"
	HandoffTierStatusSuspended HandoffTierStatus = "suspended"
	HandoffTierStatusClosed    HandoffTierStatus = "closed"
)

// HandoffTier is the record of a handoff tier and its current status.
type HandoffTier struct {
	Code         string
	Title        string
	ContactEmail string
	FloorValue   float64
	Version      int
	Status       HandoffTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffTier) IsTerminal() bool {
	switch h.Status {
	case HandoffTierStatusClosed:
		return true
	}
	return false
}

func (h *HandoffTier) CanMoveTo(next HandoffTierStatus) bool {
	switch h.Status {
	case HandoffTierStatusDraft:
		switch next {
		case HandoffTierStatusPending:
			return true
		}
		return false
	case HandoffTierStatusPending:
		switch next {
		case HandoffTierStatusActive, HandoffTierStatusSuspended:
			return true
		}
		return false
	case HandoffTierStatusActive:
		switch next {
		case HandoffTierStatusSuspended, HandoffTierStatusClosed:
			return true
		}
		return false
	case HandoffTierStatusSuspended:
		switch next {
		case HandoffTierStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffTier) MoveTo(next HandoffTierStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff tier %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Version += 1
	return nil
}

func (h *HandoffTier) Label() string {
	return fmt.Sprintf("%v %v", "handoff tier", h.Code)
}

func (h *HandoffTier) AdjustedTotal() float64 {
	return math.Round((h.FloorValue+float64(h.Version))*100) / 100
}

func (h *HandoffTier) Copy() *HandoffTier {
	return &HandoffTier{
		Code:         h.Code,
		Title:        h.Title,
		ContactEmail: h.ContactEmail,
		FloorValue:   h.FloorValue,
		Version:      h.Version,
		Status:       h.Status,
	}
}

func (h *HandoffTier) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffTier starts a handoff tier in status draft.
func NewHandoffTier(code string, title string) *HandoffTier {
	return &HandoffTier{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		FloorValue:   0.0,
		Version:      0,
		Status:       HandoffTierStatusDraft,
	}
}

// HandoffTierRule is a rule a handoff tier must pass. Check returns its problems, or none.
type HandoffTierRule interface {
	Check(item *HandoffTier) []string
}

type HandoffTierFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffTierRule = (*HandoffTierFloorValueRangeRule)(nil)

func (h *HandoffTierFloorValueRangeRule) Check(item *HandoffTier) []string {
	value := item.FloorValue
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffTierVersionRangeRule struct {
	Min int
	Max int
}

var _ HandoffTierRule = (*HandoffTierVersionRangeRule)(nil)

func (h *HandoffTierVersionRangeRule) Check(item *HandoffTier) []string {
	value := item.Version
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffTierTitleLengthRule struct {
	MaxLength int
}

var _ HandoffTierRule = (*HandoffTierTitleLengthRule)(nil)

func (h *HandoffTierTitleLengthRule) Check(item *HandoffTier) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffTierAllowedCodeRule struct {
	Allowed []string
}

var _ HandoffTierRule = (*HandoffTierAllowedCodeRule)(nil)

func (h *HandoffTierAllowedCodeRule) Check(item *HandoffTier) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type HandoffTierCodeLengthRule struct {
	MaxLength int
}

var _ HandoffTierRule = (*HandoffTierCodeLengthRule)(nil)

func (h *HandoffTierCodeLengthRule) Check(item *HandoffTier) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffTierValidator runs every rule of a handoff tier.
type HandoffTierValidator struct {
	Rules []HandoffTierRule
}

func (h *HandoffTierValidator) Validate(item *HandoffTier) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffTierValidator) RequireValid(item *HandoffTier) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffTierValidator) ValidateAll(items []*HandoffTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffTierValidator() *HandoffTierValidator {
	return &HandoffTierValidator{
		Rules: []HandoffTierRule{
			&HandoffTierFloorValueRangeRule{Min: 0.4, Max: 1023.0},
			&HandoffTierVersionRangeRule{Min: 80, Max: 3600},
			&HandoffTierTitleLengthRule{MaxLength: 64},
			&HandoffTierAllowedCodeRule{Allowed: []string{"lenient", "legacy", "legacy"}},
			&HandoffTierCodeLengthRule{MaxLength: 3600},
		},
	}
}

// HandoffTierStore keeps handoff tiers by code.
type HandoffTierStore interface {
	Find(code string) (*HandoffTier, bool)
	Save(item *HandoffTier)
	Remove(code string) bool
	List() []*HandoffTier
}

// MemoryHandoffTierStore keeps records in memory, in the order they were first saved.
type MemoryHandoffTierStore struct {
	Items map[string]*HandoffTier
	Order []string
}

var _ HandoffTierStore = (*MemoryHandoffTierStore)(nil)

func (m *MemoryHandoffTierStore) Find(code string) (*HandoffTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffTierStore) Save(item *HandoffTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffTierStore) Remove(code string) bool {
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

func (m *MemoryHandoffTierStore) List() []*HandoffTier {
	out := []*HandoffTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffTierStore() HandoffTierStore {
	return &MemoryHandoffTierStore{Items: map[string]*HandoffTier{}, Order: []string{}}
}

// CachedHandoffTierStore serves reads from a short-lived cache in front of another store.
type CachedHandoffTierStore struct {
	Inner  HandoffTierStore
	Cache  *cache.TTLCache[*HandoffTier]
	Hits   int
	Misses int
}

var _ HandoffTierStore = (*CachedHandoffTierStore)(nil)

func (c *CachedHandoffTierStore) Find(code string) (*HandoffTier, bool) {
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

func (c *CachedHandoffTierStore) Save(item *HandoffTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffTierStore) List() []*HandoffTier {
	return c.Inner.List()
}

func NewCachedHandoffTierStore(inner HandoffTierStore, ttl int, clockValue clock.Clock) HandoffTierStore {
	return &CachedHandoffTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffTierQuery selects handoff tiers. Empty fields match all.
type HandoffTierQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (h *HandoffTierQuery) Matches(item *HandoffTier) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.FloorValue < h.MinFloorValue {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffTierQuery) Apply(items []*HandoffTier) []*HandoffTier {
	matched := collections.Filter(items, func(candidate *HandoffTier) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffTiers(store HandoffTierStore, query *HandoffTierQuery) []*HandoffTier {
	return query.Apply(store.List())
}

// HandoffTierStep is one step of the handoff tier calculation.
type HandoffTierStep interface {
	Describe() string
	Adjust(item *HandoffTier, value float64) float64
}

type CapHandoffTierAdjuster struct {
	Cap float64
}

var _ HandoffTierStep = (*CapHandoffTierAdjuster)(nil)

func (c *CapHandoffTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffTierAdjuster) Adjust(item *HandoffTier, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedHandoffTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffTierStep = (*FlaggedHandoffTierAdjuster)(nil)

func (f *FlaggedHandoffTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffTierAdjuster) Adjust(item *HandoffTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredHandoffTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffTierStep = (*TieredHandoffTierAdjuster)(nil)

func (thta *TieredHandoffTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thta.Bounds))
}

func (thta *TieredHandoffTierAdjuster) Adjust(item *HandoffTier, value float64) float64 {
	for index := range len(thta.Bounds) {
		if value <= thta.Bounds[index] && index < len(thta.Rates) {
			return value * thta.Rates[index]
		}
	}
	return value
}

type RoundingHandoffTierAdjuster struct {
	Step float64
}

var _ HandoffTierStep = (*RoundingHandoffTierAdjuster)(nil)

func (r *RoundingHandoffTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffTierAdjuster) Adjust(item *HandoffTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type HandoffTierVersionOffsetAdjuster struct {
	Weight float64
}

var _ HandoffTierStep = (*HandoffTierVersionOffsetAdjuster)(nil)

func (h *HandoffTierVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", h.Weight)
}

func (h *HandoffTierVersionOffsetAdjuster) Adjust(item *HandoffTier, value float64) float64 {
	return value + float64(item.Version)*h.Weight
}

// HandoffTierEngine runs the handoff tier steps in order and keeps a trace of each.
type HandoffTierEngine struct {
	Steps   []HandoffTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffTierEngine) Compute(item *HandoffTier) float64 {
	current := item.AdjustedTotal()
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

func (h *HandoffTierEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffTierEngine) EvaluateAll(items []*HandoffTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffTierEngine(flagsValue *flags.Registry) *HandoffTierEngine {
	return &HandoffTierEngine{
		Steps: []HandoffTierStep{
			&CapHandoffTierAdjuster{Cap: 21862.0},
			&FlaggedHandoffTierAdjuster{Flags: flagsValue, Flag: "handoff-tier-capped", Percent: -3.4},
			&TieredHandoffTierAdjuster{
				Bounds: []float64{2582.0, 4689.0, 5290.0, 6263.0},
				Rates:  []float64{1.13, 0.84, 1.01, 0.9},
			},
			&RoundingHandoffTierAdjuster{Step: 0.25},
			&HandoffTierVersionOffsetAdjuster{Weight: 0.8},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 85495.9,
	}
}

// HandoffTierView how screens and exports show a handoff tier.
type HandoffTierView struct {
	Code           string
	Title          string
	ContactEmail   string
	FloorValueText string
	Version        string
	StatusLabel    string
}

func ToHandoffTierView(item *HandoffTier) *HandoffTierView {
	return &HandoffTierView{
		Code:           item.Code,
		Title:          item.Title,
		ContactEmail:   text.Truncate(item.ContactEmail, 120),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Version:        strconv.Itoa(item.Version),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffTierViews(items []*HandoffTier) []*HandoffTierView {
	views := []*HandoffTierView{}
	for _, item := range items {
		views = append(views, ToHandoffTierView(item))
	}
	return views
}

func SumHandoffTierView(view *HandoffTierView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedFloorValue + float64(parsedVersion), nil
}

// HandoffTierReport totals of handoff tiers by title.
type HandoffTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffTierReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"title", "count", "total", "share"})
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

func BuildHandoffTierReport(title string, items []*HandoffTier, clockValue clock.Clock) *HandoffTierReport {
	groups := collections.GroupBy(items, func(entry *HandoffTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffTier) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffTierManager moves handoff tiers through their life cycle and keeps a journal of what it did.
type HandoffTierManager struct {
	Store     HandoffTierStore
	Validator *HandoffTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffTierEngine
}

func (h *HandoffTierManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffTierManager) Submit(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff tier %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffTierStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoffTierManager) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff tier %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffTierStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoffTierManager) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff tier %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffTierManager) Audit(cutoff int) int {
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

func NewHandoffTierManager(store HandoffTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoffTierManager {
	return &HandoffTierManager{
		Store:     store,
		Validator: DefaultHandoffTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffTierEngine(flagsValue),
	}
}

func HandoffTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// HandoffTierBudgetFit counts how many amounts fit in a budget of 55468.0, in order.
func HandoffTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55468.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyHandoffTier names the band a handoff tier score falls in.
func ClassifyHandoffTier(score float64) string {
	if score < 53.5 {
		return "critical"
	}
	if score < 71.9 {
		return "high"
	}
	if score < 92.5 {
		return "medium"
	}
	return "low"
}

// ProbeHandoffTier runs the default retry policy against a probe that succeeds late.
func ProbeHandoffTier() int {
	policy := retry.DefaultPolicy("handoff-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
