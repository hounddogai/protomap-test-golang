package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffDraftStatus where a handoff draft is in its life cycle.
type HandoffDraftStatus string

const (
	HandoffDraftStatusRequested HandoffDraftStatus = "requested"
	HandoffDraftStatusGranted   HandoffDraftStatus = "granted"
	HandoffDraftStatusRevoked   HandoffDraftStatus = "revoked"
	HandoffDraftStatusExpired   HandoffDraftStatus = "expired"
)

// HandoffDraft is a handoff draft. Its code is unique within a tenant.
type HandoffDraft struct {
	Code            string
	Title           string
	DurationMinutes int
	OwnerID         string
	Quantity        int
	FloorValue      float64
	StartsAt        int
	Ceiling         float64
	ContactEmail    string
	Approved        bool
	LeadTimeDays    int
	Status          HandoffDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffDraft) IsTerminal() bool {
	switch h.Status {
	case HandoffDraftStatusExpired:
		return true
	}
	return false
}

func (h *HandoffDraft) CanMoveTo(next HandoffDraftStatus) bool {
	switch h.Status {
	case HandoffDraftStatusRequested:
		switch next {
		case HandoffDraftStatusExpired:
			return true
		}
		return false
	case HandoffDraftStatusGranted:
		return next == HandoffDraftStatusRevoked || next == HandoffDraftStatusExpired
	case HandoffDraftStatusRevoked:
		return next == HandoffDraftStatusExpired
	}
	return false
}

func (h *HandoffDraft) MoveTo(next HandoffDraftStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff draft %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffDraft) Label() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Title)
}

func (h *HandoffDraft) AdjustedLoad() float64 {
	return math.Round(h.FloorValue*float64(h.LeadTimeDays)*100) / 100
}

func (h *HandoffDraft) Copy() *HandoffDraft {
	return &HandoffDraft{
		Code:            h.Code,
		Title:           h.Title,
		DurationMinutes: h.DurationMinutes,
		OwnerID:         h.OwnerID,
		Quantity:        h.Quantity,
		FloorValue:      h.FloorValue,
		StartsAt:        h.StartsAt,
		Ceiling:         h.Ceiling,
		ContactEmail:    h.ContactEmail,
		Approved:        h.Approved,
		LeadTimeDays:    h.LeadTimeDays,
		Status:          h.Status,
	}
}

func (h *HandoffDraft) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffDraft starts a handoff draft in status requested.
func NewHandoffDraft(code string, title string) *HandoffDraft {
	return &HandoffDraft{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		OwnerID:         "",
		Quantity:        0,
		FloorValue:      0.0,
		StartsAt:        0,
		Ceiling:         0.0,
		ContactEmail:    "",
		Approved:        false,
		LeadTimeDays:    0,
		Status:          HandoffDraftStatusRequested,
	}
}

// HandoffDraftRule is a rule a handoff draft must pass. Check returns its problems, or none.
type HandoffDraftRule interface {
	Check(item *HandoffDraft) []string
}

type HandoffDraftContactEmailLengthRule struct {
	MaxLength int
}

var _ HandoffDraftRule = (*HandoffDraftContactEmailLengthRule)(nil)

func (h *HandoffDraftContactEmailLengthRule) Check(item *HandoffDraft) []string {
	size := len(item.ContactEmail)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffDraftCodeLengthRule struct {
	MaxLength int
}

var _ HandoffDraftRule = (*HandoffDraftCodeLengthRule)(nil)

func (h *HandoffDraftCodeLengthRule) Check(item *HandoffDraft) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffDraftAllowedOwnerIDRule struct {
	Allowed []string
}

var _ HandoffDraftRule = (*HandoffDraftAllowedOwnerIDRule)(nil)

func (h *HandoffDraftAllowedOwnerIDRule) Check(item *HandoffDraft) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is stale", item.OwnerID)}
	}
	return []string{}
}

type HandoffDraftStartsAtRangeRule struct {
	Min int
	Max int
}

var _ HandoffDraftRule = (*HandoffDraftStartsAtRangeRule)(nil)

func (h *HandoffDraftStartsAtRangeRule) Check(item *HandoffDraft) []string {
	value := item.StartsAt
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffDraftRequiredTitleRule struct {
	Message string
}

var _ HandoffDraftRule = (*HandoffDraftRequiredTitleRule)(nil)

func (h *HandoffDraftRequiredTitleRule) Check(item *HandoffDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffDraftValidator runs every rule of a handoff draft.
type HandoffDraftValidator struct {
	Rules []HandoffDraftRule
}

func (h *HandoffDraftValidator) Validate(item *HandoffDraft) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffDraftValidator) RequireValid(item *HandoffDraft) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffDraftValidator) ValidateAll(items []*HandoffDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffDraftValidator() *HandoffDraftValidator {
	return &HandoffDraftValidator{
		Rules: []HandoffDraftRule{
			&HandoffDraftContactEmailLengthRule{MaxLength: 32},
			&HandoffDraftCodeLengthRule{MaxLength: 80},
			&HandoffDraftAllowedOwnerIDRule{Allowed: []string{"lenient"}},
			&HandoffDraftStartsAtRangeRule{Min: 80, Max: 255},
			&HandoffDraftRequiredTitleRule{Message: "handoff draft needs an entry"},
		},
	}
}

// HandoffDraftStore keeps handoff drafts by code.
type HandoffDraftStore interface {
	Find(code string) (*HandoffDraft, bool)
	Save(item *HandoffDraft)
	Remove(code string) bool
	List() []*HandoffDraft
}

// MemoryHandoffDraftStore keeps records in memory, in the order they were first saved.
type MemoryHandoffDraftStore struct {
	Items map[string]*HandoffDraft
	Order []string
}

var _ HandoffDraftStore = (*MemoryHandoffDraftStore)(nil)

func (m *MemoryHandoffDraftStore) Find(code string) (*HandoffDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffDraftStore) Save(item *HandoffDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffDraftStore) Remove(code string) bool {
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

func (m *MemoryHandoffDraftStore) List() []*HandoffDraft {
	out := []*HandoffDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffDraftStore() HandoffDraftStore {
	return &MemoryHandoffDraftStore{Items: map[string]*HandoffDraft{}, Order: []string{}}
}

// CachedHandoffDraftStore serves reads from a short-lived cache in front of another store.
type CachedHandoffDraftStore struct {
	Inner  HandoffDraftStore
	Cache  *cache.TTLCache[*HandoffDraft]
	Hits   int
	Misses int
}

var _ HandoffDraftStore = (*CachedHandoffDraftStore)(nil)

func (c *CachedHandoffDraftStore) Find(code string) (*HandoffDraft, bool) {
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

func (c *CachedHandoffDraftStore) Save(item *HandoffDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffDraftStore) List() []*HandoffDraft {
	return c.Inner.List()
}

func NewCachedHandoffDraftStore(inner HandoffDraftStore, ttl int, clockValue clock.Clock) HandoffDraftStore {
	return &CachedHandoffDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffDraftQuery selects handoff drafts. Empty fields match all.
type HandoffDraftQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (h *HandoffDraftQuery) Matches(item *HandoffDraft) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.LeadTimeDays < h.MinLeadTimeDays {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffDraftQuery) Apply(items []*HandoffDraft) []*HandoffDraft {
	matched := collections.Filter(items, func(candidate *HandoffDraft) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffDrafts(store HandoffDraftStore, query *HandoffDraftQuery) []*HandoffDraft {
	return query.Apply(store.List())
}

// HandoffDraftStep is one step of the handoff draft calculation.
type HandoffDraftStep interface {
	Describe() string
	Adjust(item *HandoffDraft, value float64) float64
}

type CapHandoffDraftAdjuster struct {
	Cap float64
}

var _ HandoffDraftStep = (*CapHandoffDraftAdjuster)(nil)

func (c *CapHandoffDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffDraftAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	return min(value, c.Cap)
}

type HandoffDraftFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ HandoffDraftStep = (*HandoffDraftFloorValueOffsetAdjuster)(nil)

func (h *HandoffDraftFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", h.Weight)
}

func (h *HandoffDraftFloorValueOffsetAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	return value + item.FloorValue*h.Weight
}

type TitleHandoffDraftAdjuster struct {
	Factors map[string]float64
}

var _ HandoffDraftStep = (*TitleHandoffDraftAdjuster)(nil)

func (thda *TitleHandoffDraftAdjuster) Describe() string {
	return "by title"
}

func (thda *TitleHandoffDraftAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	factor, ok := thda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoffDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffDraftStep = (*FlaggedHandoffDraftAdjuster)(nil)

func (f *FlaggedHandoffDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffDraftAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentHandoffDraftAdjuster struct {
	Percent float64
}

var _ HandoffDraftStep = (*PercentHandoffDraftAdjuster)(nil)

func (p *PercentHandoffDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffDraftAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoffDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffDraftStep = (*TieredHandoffDraftAdjuster)(nil)

func (thda *TieredHandoffDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thda.Bounds))
}

func (thda *TieredHandoffDraftAdjuster) Adjust(item *HandoffDraft, value float64) float64 {
	for index := range len(thda.Bounds) {
		if value <= thda.Bounds[index] && index < len(thda.Rates) {
			return value * thda.Rates[index]
		}
	}
	return value
}

// HandoffDraftEngine runs the handoff draft steps in order and keeps a trace of each.
type HandoffDraftEngine struct {
	Steps   []HandoffDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffDraftEngine) Run(item *HandoffDraft) float64 {
	current := item.AdjustedLoad()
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

func (h *HandoffDraftEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffDraftEngine) EvaluateAll(items []*HandoffDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffDraftEngine(flagsValue *flags.Registry) *HandoffDraftEngine {
	return &HandoffDraftEngine{
		Steps: []HandoffDraftStep{
			&CapHandoffDraftAdjuster{Cap: 46159.0},
			&HandoffDraftFloorValueOffsetAdjuster{Weight: 0.99},
			&TitleHandoffDraftAdjuster{Factors: map[string]float64{"north": 1.25, "central": 1.04}},
			&FlaggedHandoffDraftAdjuster{Flags: flagsValue, Flag: "handoff-draft-rolling", Percent: -4.0},
			&PercentHandoffDraftAdjuster{Percent: 11.9},
			&TieredHandoffDraftAdjuster{Bounds: []float64{4945.0, 7126.0}, Rates: []float64{0.85, 0.89}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 84761.1,
	}
}

// HandoffDraftView how screens and exports show a handoff draft.
type HandoffDraftView struct {
	CodeText         string
	Title            string
	DurationMinutes  string
	OwnerID          string
	QuantityText     string
	FloorValueText   string
	StartsAt         string
	Ceiling          string
	ContactEmailText string
	ApprovedText     string
	LeadTimeDays     string
	StatusLabel      string
}

func ToHandoffDraftView(item *HandoffDraft) *HandoffDraftView {
	return &HandoffDraftView{
		CodeText:         item.Code,
		Title:            item.Title,
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		OwnerID:          item.OwnerID,
		QuantityText:     strconv.Itoa(item.Quantity),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StartsAt:         strconv.Itoa(item.StartsAt),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		ApprovedText:     fmt.Sprintf("%v", item.Approved),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffDraftViews(items []*HandoffDraft) []*HandoffDraftView {
	views := []*HandoffDraftView{}
	for _, item := range items {
		views = append(views, ToHandoffDraftView(item))
	}
	return views
}

func SumHandoffDraftView(view *HandoffDraftView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedQuantity) + parsedFloorValue, nil
}

// HandoffDraftReport totals of handoff drafts by title.
type HandoffDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffDraftReport) Render() string {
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

func BuildHandoffDraftReport(title string, items []*HandoffDraft, clockValue clock.Clock) *HandoffDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &HandoffDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffDraftManager moves handoff drafts through their life cycle and keeps a journal of what it did.
type HandoffDraftManager struct {
	Store     HandoffDraftStore
	Validator *HandoffDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffDraftEngine
}

func (h *HandoffDraftManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffDraftManager) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff draft %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (h *HandoffDraftManager) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff draft %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (h *HandoffDraftManager) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff draft %v not found", code)
	}
	result := h.Engine.Run(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffDraftManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewHandoffDraftManager(store HandoffDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoffDraftManager {
	return &HandoffDraftManager{
		Store:     store,
		Validator: DefaultHandoffDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffDraftEngine(flagsValue),
	}
}

// NormalizeHandoffDraftCode puts a handoff draft code in its canonical HD- form.
func NormalizeHandoffDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HD-") {
		return clean
	}
	return fmt.Sprintf("HD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeHandoffDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
