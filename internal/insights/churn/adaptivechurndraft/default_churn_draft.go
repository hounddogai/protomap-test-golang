// Package adaptivechurndraft holds the default churn draft records of insights's churn work, and the rules,
// stores, and calculations around them.
package adaptivechurndraft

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

// DefaultChurnDraftStatus where a default churn draft is in its life cycle.
type DefaultChurnDraftStatus string

const (
	DefaultChurnDraftStatusIdle     DefaultChurnDraftStatus = "idle"
	DefaultChurnDraftStatusWarming  DefaultChurnDraftStatus = "warming"
	DefaultChurnDraftStatusReady    DefaultChurnDraftStatus = "ready"
	DefaultChurnDraftStatusDraining DefaultChurnDraftStatus = "draining"
	DefaultChurnDraftStatusStopped  DefaultChurnDraftStatus = "stopped"
)

// DefaultChurnDraft is one default churn draft, with what the planners need to act on it.
type DefaultChurnDraft struct {
	Code       string
	Title      string
	Label      string
	EndsAt     int
	Weight     float64
	WindowDays int
	Status     DefaultChurnDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultChurnDraft) IsTerminal() bool {
	switch d.Status {
	case DefaultChurnDraftStatusStopped:
		return true
	}
	return false
}

func (d *DefaultChurnDraft) CanMoveTo(next DefaultChurnDraftStatus) bool {
	switch d.Status {
	case DefaultChurnDraftStatusIdle:
		return next == DefaultChurnDraftStatusWarming || next == DefaultChurnDraftStatusStopped
	case DefaultChurnDraftStatusWarming:
		switch next {
		case DefaultChurnDraftStatusReady, DefaultChurnDraftStatusStopped:
			return true
		}
		return false
	case DefaultChurnDraftStatusReady:
		return next == DefaultChurnDraftStatusDraining
	case DefaultChurnDraftStatusDraining:
		switch next {
		case DefaultChurnDraftStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultChurnDraft) MoveTo(next DefaultChurnDraftStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default churn draft %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultChurnDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default churn draft", d.Code)
}

func (d *DefaultChurnDraft) WeightedLoad() float64 {
	return math.Round((float64(d.EndsAt)-float64(d.WindowDays))*100) / 100
}

func (d *DefaultChurnDraft) Copy() *DefaultChurnDraft {
	return &DefaultChurnDraft{
		Code:       d.Code,
		Title:      d.Title,
		Label:      d.Label,
		EndsAt:     d.EndsAt,
		Weight:     d.Weight,
		WindowDays: d.WindowDays,
		Status:     d.Status,
	}
}

func (d *DefaultChurnDraft) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultChurnDraft starts a default churn draft in status idle.
func NewDefaultChurnDraft(code string, title string) *DefaultChurnDraft {
	return &DefaultChurnDraft{
		Code:       code,
		Title:      title,
		Label:      "",
		EndsAt:     0,
		Weight:     0.0,
		WindowDays: 0,
		Status:     DefaultChurnDraftStatusIdle,
	}
}

// DefaultChurnDraftRule is a rule a default churn draft must pass. Check returns its problems, or none.
type DefaultChurnDraftRule interface {
	Check(item *DefaultChurnDraft) []string
}

type DefaultChurnDraftWeightRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftWeightRangeRule)(nil)

func (d *DefaultChurnDraftWeightRangeRule) Check(item *DefaultChurnDraft) []string {
	value := item.Weight
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultChurnDraftCodeLengthRule struct {
	MaxLength int
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftCodeLengthRule)(nil)

func (d *DefaultChurnDraftCodeLengthRule) Check(item *DefaultChurnDraft) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultChurnDraftLabelLengthRule struct {
	MaxLength int
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftLabelLengthRule)(nil)

func (d *DefaultChurnDraftLabelLengthRule) Check(item *DefaultChurnDraft) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultChurnDraftAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftAllowedCodeRule)(nil)

func (d *DefaultChurnDraftAllowedCodeRule) Check(item *DefaultChurnDraft) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type DefaultChurnDraftRequiredLabelRule struct {
	Message string
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftRequiredLabelRule)(nil)

func (d *DefaultChurnDraftRequiredLabelRule) Check(item *DefaultChurnDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultChurnDraftCodePrefixRule struct {
	Prefix string
}

var _ DefaultChurnDraftRule = (*DefaultChurnDraftCodePrefixRule)(nil)

func (d *DefaultChurnDraftCodePrefixRule) Check(item *DefaultChurnDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultChurnDraftValidator runs every rule of a default churn draft.
type DefaultChurnDraftValidator struct {
	Rules []DefaultChurnDraftRule
}

func (d *DefaultChurnDraftValidator) Validate(item *DefaultChurnDraft) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultChurnDraftValidator) RequireValid(item *DefaultChurnDraft) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultChurnDraftValidator) ValidateAll(items []*DefaultChurnDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultChurnDraftValidator() *DefaultChurnDraftValidator {
	return &DefaultChurnDraftValidator{
		Rules: []DefaultChurnDraftRule{
			&DefaultChurnDraftWeightRangeRule{Min: 6.3, Max: 1528.1},
			&DefaultChurnDraftCodeLengthRule{MaxLength: 16},
			&DefaultChurnDraftLabelLengthRule{MaxLength: 120},
			&DefaultChurnDraftAllowedCodeRule{Allowed: []string{"seasonal"}},
			&DefaultChurnDraftRequiredLabelRule{Message: "default churn draft needs a value"},
			&DefaultChurnDraftCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DefaultChurnDraftStore keeps default churn drafts by code.
type DefaultChurnDraftStore interface {
	Find(code string) (*DefaultChurnDraft, bool)
	Save(item *DefaultChurnDraft)
	Remove(code string) bool
	List() []*DefaultChurnDraft
}

// MemoryDefaultChurnDraftStore keeps records in memory, in the order they were first saved.
type MemoryDefaultChurnDraftStore struct {
	Items map[string]*DefaultChurnDraft
	Order []string
}

var _ DefaultChurnDraftStore = (*MemoryDefaultChurnDraftStore)(nil)

func (m *MemoryDefaultChurnDraftStore) Find(code string) (*DefaultChurnDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultChurnDraftStore) Save(item *DefaultChurnDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultChurnDraftStore) Remove(code string) bool {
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

func (m *MemoryDefaultChurnDraftStore) List() []*DefaultChurnDraft {
	out := []*DefaultChurnDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultChurnDraftStore() DefaultChurnDraftStore {
	return &MemoryDefaultChurnDraftStore{Items: map[string]*DefaultChurnDraft{}, Order: []string{}}
}

// CachedDefaultChurnDraftStore serves reads from a short-lived cache in front of another store.
type CachedDefaultChurnDraftStore struct {
	Inner  DefaultChurnDraftStore
	Cache  *cache.TTLCache[*DefaultChurnDraft]
	Hits   int
	Misses int
}

var _ DefaultChurnDraftStore = (*CachedDefaultChurnDraftStore)(nil)

func (c *CachedDefaultChurnDraftStore) Find(code string) (*DefaultChurnDraft, bool) {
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

func (c *CachedDefaultChurnDraftStore) Save(item *DefaultChurnDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultChurnDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultChurnDraftStore) List() []*DefaultChurnDraft {
	return c.Inner.List()
}

func NewCachedDefaultChurnDraftStore(inner DefaultChurnDraftStore, ttl int, clockValue clock.Clock) DefaultChurnDraftStore {
	return &CachedDefaultChurnDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultChurnDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultChurnDraftQuery selects default churn drafts. Empty fields match all.
type DefaultChurnDraftQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DefaultChurnDraftQuery) Matches(item *DefaultChurnDraft) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultChurnDraftQuery) Apply(items []*DefaultChurnDraft) []*DefaultChurnDraft {
	matched := collections.Filter(items, func(candidate *DefaultChurnDraft) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultChurnDrafts(store DefaultChurnDraftStore, query *DefaultChurnDraftQuery) []*DefaultChurnDraft {
	return query.Apply(store.List())
}

// DefaultChurnDraftFactor is one step of the default churn draft calculation.
type DefaultChurnDraftFactor interface {
	Describe() string
	Adjust(item *DefaultChurnDraft, value float64) float64
}

type FlaggedDefaultChurnDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultChurnDraftFactor = (*FlaggedDefaultChurnDraftAdjuster)(nil)

func (f *FlaggedDefaultChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultChurnDraftAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDefaultChurnDraftAdjuster struct {
	Percent float64
}

var _ DefaultChurnDraftFactor = (*PercentDefaultChurnDraftAdjuster)(nil)

func (p *PercentDefaultChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultChurnDraftAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleDefaultChurnDraftAdjuster struct {
	Factors map[string]float64
}

var _ DefaultChurnDraftFactor = (*TitleDefaultChurnDraftAdjuster)(nil)

func (tdcda *TitleDefaultChurnDraftAdjuster) Describe() string {
	return "by title"
}

func (tdcda *TitleDefaultChurnDraftAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	factor, ok := tdcda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DefaultChurnDraftWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ DefaultChurnDraftFactor = (*DefaultChurnDraftWindowDaysOffsetAdjuster)(nil)

func (d *DefaultChurnDraftWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", d.Weight)
}

func (d *DefaultChurnDraftWindowDaysOffsetAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	return value + float64(item.WindowDays)*d.Weight
}

type CapDefaultChurnDraftAdjuster struct {
	Cap float64
}

var _ DefaultChurnDraftFactor = (*CapDefaultChurnDraftAdjuster)(nil)

func (c *CapDefaultChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultChurnDraftAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultChurnDraftAdjuster struct {
	Step float64
}

var _ DefaultChurnDraftFactor = (*RoundingDefaultChurnDraftAdjuster)(nil)

func (r *RoundingDefaultChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultChurnDraftAdjuster) Adjust(item *DefaultChurnDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultChurnDraftEngine runs the default churn draft steps in order and keeps a trace of each.
type DefaultChurnDraftEngine struct {
	Steps   []DefaultChurnDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultChurnDraftEngine) Price(item *DefaultChurnDraft) float64 {
	current := item.WeightedLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultChurnDraftEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultChurnDraftEngine) EvaluateAll(items []*DefaultChurnDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultChurnDraftEngine(flagsValue *flags.Registry) *DefaultChurnDraftEngine {
	return &DefaultChurnDraftEngine{
		Steps: []DefaultChurnDraftFactor{
			&FlaggedDefaultChurnDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "default-churn-draft-weighted",
				Percent: 3.5,
			},
			&PercentDefaultChurnDraftAdjuster{Percent: -5.7},
			&TitleDefaultChurnDraftAdjuster{Factors: map[string]float64{"central": 1.34}},
			&DefaultChurnDraftWindowDaysOffsetAdjuster{Weight: 1.68},
			&CapDefaultChurnDraftAdjuster{Cap: 6674.0},
			&RoundingDefaultChurnDraftAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 33509.2,
	}
}

// DefaultChurnDraftReport totals of default churn drafts by title.
type DefaultChurnDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultChurnDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultChurnDraftReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultChurnDraftReport(title string, items []*DefaultChurnDraft, clockValue clock.Clock) *DefaultChurnDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &DefaultChurnDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultChurnDraftCoordinator moves default churn drafts through their life cycle and keeps a journal of
// what it did.
type DefaultChurnDraftCoordinator struct {
	Store     DefaultChurnDraftStore
	Validator *DefaultChurnDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultChurnDraftEngine
}

func (d *DefaultChurnDraftCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultChurnDraftCoordinator) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default churn draft %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultChurnDraftStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DefaultChurnDraftCoordinator) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default churn draft %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultChurnDraftStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DefaultChurnDraftCoordinator) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default churn draft %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultChurnDraftCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultChurnDraftCoordinator(store DefaultChurnDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultChurnDraftCoordinator {
	return &DefaultChurnDraftCoordinator{
		Store:     store,
		Validator: DefaultDefaultChurnDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultChurnDraftEngine(flagsValue),
	}
}

// NormalizeDefaultChurnDraftCode puts a default churn draft code in its canonical DCD- form.
func NormalizeDefaultChurnDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCD-") {
		return clean
	}
	return fmt.Sprintf("DCD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// DefaultChurnDraftBudgetFit counts how many amounts fit in a budget of 1678.0, in order.
func DefaultChurnDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1678.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
