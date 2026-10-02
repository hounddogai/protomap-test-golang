package budget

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

// ReconciliationDraftStatus where a reconciliation draft is in its life cycle.
type ReconciliationDraftStatus string

const (
	ReconciliationDraftStatusDraft     ReconciliationDraftStatus = "draft"
	ReconciliationDraftStatusPending   ReconciliationDraftStatus = "pending"
	ReconciliationDraftStatusActive    ReconciliationDraftStatus = "active"
	ReconciliationDraftStatusSuspended ReconciliationDraftStatus = "suspended"
	ReconciliationDraftStatusClosed    ReconciliationDraftStatus = "closed"
)

// ReconciliationDraft is one reconciliation draft, with what the planners need to act on it.
type ReconciliationDraft struct {
	Code       string
	Label      string
	Aisle      string
	Attributes map[string]string
	UpdatedAt  int
	Name       string
	Threshold  float64
	Tags       []string
	CreatedAt  int
	EndsAt     int
	Brand      string
	Status     ReconciliationDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationDraft) IsTerminal() bool {
	switch r.Status {
	case ReconciliationDraftStatusClosed:
		return true
	}
	return false
}

func (r *ReconciliationDraft) CanMoveTo(next ReconciliationDraftStatus) bool {
	switch r.Status {
	case ReconciliationDraftStatusDraft:
		switch next {
		case ReconciliationDraftStatusSuspended, ReconciliationDraftStatusClosed:
			return true
		}
		return false
	case ReconciliationDraftStatusPending:
		switch next {
		case ReconciliationDraftStatusClosed:
			return true
		}
		return false
	case ReconciliationDraftStatusActive:
		return next == ReconciliationDraftStatusSuspended || next == ReconciliationDraftStatusClosed
	case ReconciliationDraftStatusSuspended:
		switch next {
		case ReconciliationDraftStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationDraft) MoveTo(next ReconciliationDraftStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation draft %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *ReconciliationDraft) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *ReconciliationDraft) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationDraft) EffectiveExposure() float64 {
	return math.Round(float64(r.EndsAt)*float64(r.CreatedAt)*100) / 100
}

func (r *ReconciliationDraft) Copy() *ReconciliationDraft {
	return &ReconciliationDraft{
		Code:       r.Code,
		Label:      r.Label,
		Aisle:      r.Aisle,
		Attributes: r.Attributes,
		UpdatedAt:  r.UpdatedAt,
		Name:       r.Name,
		Threshold:  r.Threshold,
		Tags:       r.Tags,
		CreatedAt:  r.CreatedAt,
		EndsAt:     r.EndsAt,
		Brand:      r.Brand,
		Status:     r.Status,
	}
}

func (r *ReconciliationDraft) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewReconciliationDraft starts a reconciliation draft in status draft.
func NewReconciliationDraft(code string, label string) *ReconciliationDraft {
	return &ReconciliationDraft{
		Code:       code,
		Label:      label,
		Aisle:      "",
		Attributes: map[string]string{},
		UpdatedAt:  0,
		Name:       "",
		Threshold:  0.0,
		Tags:       []string{},
		CreatedAt:  0,
		EndsAt:     0,
		Brand:      "",
		Status:     ReconciliationDraftStatusDraft,
	}
}

// ReconciliationDraftRule is a rule a reconciliation draft must pass. Check returns its problems, or none.
type ReconciliationDraftRule interface {
	Check(item *ReconciliationDraft) []string
}

type ReconciliationDraftTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ReconciliationDraftRule = (*ReconciliationDraftTagsLimitRule)(nil)

func (r *ReconciliationDraftTagsLimitRule) Check(item *ReconciliationDraft) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ReconciliationDraftRequiredLabelRule struct {
	Message string
}

var _ ReconciliationDraftRule = (*ReconciliationDraftRequiredLabelRule)(nil)

func (r *ReconciliationDraftRequiredLabelRule) Check(item *ReconciliationDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationDraftEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationDraftRule = (*ReconciliationDraftEndsAtRangeRule)(nil)

func (r *ReconciliationDraftEndsAtRangeRule) Check(item *ReconciliationDraft) []string {
	value := item.EndsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// ReconciliationDraftValidator runs every rule of a reconciliation draft.
type ReconciliationDraftValidator struct {
	Rules []ReconciliationDraftRule
}

func (r *ReconciliationDraftValidator) Validate(item *ReconciliationDraft) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationDraftValidator) RequireValid(item *ReconciliationDraft) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationDraftValidator) ValidateAll(items []*ReconciliationDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationDraftValidator() *ReconciliationDraftValidator {
	return &ReconciliationDraftValidator{
		Rules: []ReconciliationDraftRule{
			&ReconciliationDraftTagsLimitRule{MaxCount: 255, Banned: []string{"pending"}},
			&ReconciliationDraftRequiredLabelRule{Message: "reconciliation draft needs this field"},
			&ReconciliationDraftEndsAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// ReconciliationDraftStore keeps reconciliation drafts by code.
type ReconciliationDraftStore interface {
	Find(code string) (*ReconciliationDraft, bool)
	Save(item *ReconciliationDraft)
	Remove(code string) bool
	List() []*ReconciliationDraft
}

// MemoryReconciliationDraftStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationDraftStore struct {
	Items map[string]*ReconciliationDraft
	Order []string
}

var _ ReconciliationDraftStore = (*MemoryReconciliationDraftStore)(nil)

func (m *MemoryReconciliationDraftStore) Find(code string) (*ReconciliationDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationDraftStore) Save(item *ReconciliationDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationDraftStore) Remove(code string) bool {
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

func (m *MemoryReconciliationDraftStore) List() []*ReconciliationDraft {
	out := []*ReconciliationDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationDraftStore() ReconciliationDraftStore {
	return &MemoryReconciliationDraftStore{Items: map[string]*ReconciliationDraft{}, Order: []string{}}
}

// CachedReconciliationDraftStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationDraftStore struct {
	Inner  ReconciliationDraftStore
	Cache  *cache.TTLCache[*ReconciliationDraft]
	Hits   int
	Misses int
}

var _ ReconciliationDraftStore = (*CachedReconciliationDraftStore)(nil)

func (c *CachedReconciliationDraftStore) Find(code string) (*ReconciliationDraft, bool) {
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

func (c *CachedReconciliationDraftStore) Save(item *ReconciliationDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationDraftStore) List() []*ReconciliationDraft {
	return c.Inner.List()
}

func NewCachedReconciliationDraftStore(inner ReconciliationDraftStore, ttl int, clockValue clock.Clock) ReconciliationDraftStore {
	return &CachedReconciliationDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationDraftQuery selects reconciliation drafts. Empty fields match all.
type ReconciliationDraftQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (r *ReconciliationDraftQuery) Matches(item *ReconciliationDraft) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.EndsAt < r.MinEndsAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationDraftQuery) Apply(items []*ReconciliationDraft) []*ReconciliationDraft {
	matched := collections.Filter(items, func(candidate *ReconciliationDraft) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationDrafts(store ReconciliationDraftStore, query *ReconciliationDraftQuery) []*ReconciliationDraft {
	return query.Apply(store.List())
}

// ReconciliationDraftAdjuster is one step of the reconciliation draft calculation.
type ReconciliationDraftAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationDraft, value float64) float64
}

type PercentReconciliationDraftAdjuster struct {
	Percent float64
}

var _ ReconciliationDraftAdjuster = (*PercentReconciliationDraftAdjuster)(nil)

func (p *PercentReconciliationDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationDraftAdjuster) Adjust(item *ReconciliationDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumReconciliationDraftAdjuster struct {
	Minimum float64
}

var _ ReconciliationDraftAdjuster = (*MinimumReconciliationDraftAdjuster)(nil)

func (m *MinimumReconciliationDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationDraftAdjuster) Adjust(item *ReconciliationDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedReconciliationDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationDraftAdjuster = (*FlaggedReconciliationDraftAdjuster)(nil)

func (f *FlaggedReconciliationDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationDraftAdjuster) Adjust(item *ReconciliationDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ReconciliationDraftEngine runs the reconciliation draft steps in order and keeps a trace of each.
type ReconciliationDraftEngine struct {
	Steps   []ReconciliationDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationDraftEngine) Compute(item *ReconciliationDraft) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationDraftEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationDraftEngine) EvaluateAll(items []*ReconciliationDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultReconciliationDraftEngine(flagsValue *flags.Registry) *ReconciliationDraftEngine {
	return &ReconciliationDraftEngine{
		Steps: []ReconciliationDraftAdjuster{
			&PercentReconciliationDraftAdjuster{Percent: -15.4},
			&MinimumReconciliationDraftAdjuster{Minimum: 34.4},
			&FlaggedReconciliationDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-draft-primary",
				Percent: -10.0,
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 98093.2,
	}
}

// ReconciliationDraftView how screens and exports show a reconciliation draft.
type ReconciliationDraftView struct {
	Code          string
	Label         string
	Aisle         string
	UpdatedAt     string
	Name          string
	ThresholdText string
	CreatedAtText string
	EndsAt        string
	Brand         string
	StatusLabel   string
}

func ToReconciliationDraftView(item *ReconciliationDraft) *ReconciliationDraftView {
	return &ReconciliationDraftView{
		Code:          item.Code,
		Label:         item.Label,
		Aisle:         text.Truncate(item.Aisle, 40),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		Name:          item.Name,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		EndsAt:        strconv.Itoa(item.EndsAt),
		Brand:         item.Brand,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationDraftViews(items []*ReconciliationDraft) []*ReconciliationDraftView {
	views := []*ReconciliationDraftView{}
	for _, item := range items {
		views = append(views, ToReconciliationDraftView(item))
	}
	return views
}

func SumReconciliationDraftView(view *ReconciliationDraftView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedThreshold + float64(parsedCreatedAt), nil
}

// ReconciliationDraftReport totals of reconciliation drafts by label.
type ReconciliationDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationDraftReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationDraftReport(title string, items []*ReconciliationDraft, clockValue clock.Clock) *ReconciliationDraftReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationDraft) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeReconciliationDraftCode puts a reconciliation draft code in its canonical RD- form.
func NormalizeReconciliationDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RD-") {
		return clean
	}
	return fmt.Sprintf("RD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeReconciliationDraft runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationDraft() int {
	policy := retry.DefaultPolicy("reconciliation-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeReconciliationDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
