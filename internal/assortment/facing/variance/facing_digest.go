package variance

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

// FacingDigestStatus where a facing digest is in its life cycle.
type FacingDigestStatus string

const (
	FacingDigestStatusDraft     FacingDigestStatus = "draft"
	FacingDigestStatusPending   FacingDigestStatus = "pending"
	FacingDigestStatusActive    FacingDigestStatus = "active"
	FacingDigestStatusSuspended FacingDigestStatus = "suspended"
	FacingDigestStatusClosed    FacingDigestStatus = "closed"
)

// FacingDigest is a facing digest as the facing team keeps it.
type FacingDigest struct {
	Code       string
	Label      string
	Summary    string
	Approved   bool
	Region     string
	Version    int
	StartsAt   int
	WindowDays int
	EndsAt     int
	Aisle      string
	Status     FacingDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingDigest) IsTerminal() bool {
	switch f.Status {
	case FacingDigestStatusClosed:
		return true
	}
	return false
}

func (f *FacingDigest) CanMoveTo(next FacingDigestStatus) bool {
	switch f.Status {
	case FacingDigestStatusDraft:
		return next == FacingDigestStatusClosed
	case FacingDigestStatusPending:
		return next == FacingDigestStatusActive || next == FacingDigestStatusSuspended
	case FacingDigestStatusActive:
		switch next {
		case FacingDigestStatusSuspended, FacingDigestStatusClosed:
			return true
		}
		return false
	case FacingDigestStatusSuspended:
		switch next {
		case FacingDigestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FacingDigest) MoveTo(next FacingDigestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing digest %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	f.Version += 1
	return nil
}

func (f *FacingDigest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FacingDigest) AdjustedExposure() float64 {
	return math.Round((float64(f.EndsAt)+float64(f.WindowDays))*100) / 100
}

func (f *FacingDigest) Copy() *FacingDigest {
	return &FacingDigest{
		Code:       f.Code,
		Label:      f.Label,
		Summary:    f.Summary,
		Approved:   f.Approved,
		Region:     f.Region,
		Version:    f.Version,
		StartsAt:   f.StartsAt,
		WindowDays: f.WindowDays,
		EndsAt:     f.EndsAt,
		Aisle:      f.Aisle,
		Status:     f.Status,
	}
}

func (f *FacingDigest) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFacingDigest starts a facing digest in status draft.
func NewFacingDigest(code string, label string) *FacingDigest {
	return &FacingDigest{
		Code:       code,
		Label:      label,
		Summary:    "",
		Approved:   false,
		Region:     "",
		Version:    0,
		StartsAt:   0,
		WindowDays: 0,
		EndsAt:     0,
		Aisle:      "",
		Status:     FacingDigestStatusDraft,
	}
}

// FacingDigestRule is a rule a facing digest must pass. Check returns its problems, or none.
type FacingDigestRule interface {
	Check(item *FacingDigest) []string
}

type FacingDigestWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ FacingDigestRule = (*FacingDigestWindowDaysRangeRule)(nil)

func (f *FacingDigestWindowDaysRangeRule) Check(item *FacingDigest) []string {
	value := item.WindowDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingDigestStartsAtRangeRule struct {
	Min int
	Max int
}

var _ FacingDigestRule = (*FacingDigestStartsAtRangeRule)(nil)

func (f *FacingDigestStartsAtRangeRule) Check(item *FacingDigest) []string {
	value := item.StartsAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingDigestRequiredSummaryRule struct {
	Message string
}

var _ FacingDigestRule = (*FacingDigestRequiredSummaryRule)(nil)

func (f *FacingDigestRequiredSummaryRule) Check(item *FacingDigest) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingDigestAllowedCodeRule struct {
	Allowed []string
}

var _ FacingDigestRule = (*FacingDigestAllowedCodeRule)(nil)

func (f *FacingDigestAllowedCodeRule) Check(item *FacingDigest) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// FacingDigestValidator runs every rule of a facing digest.
type FacingDigestValidator struct {
	Rules []FacingDigestRule
}

func (f *FacingDigestValidator) Validate(item *FacingDigest) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingDigestValidator) RequireValid(item *FacingDigest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingDigestValidator) ValidateAll(items []*FacingDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingDigestValidator() *FacingDigestValidator {
	return &FacingDigestValidator{
		Rules: []FacingDigestRule{
			&FacingDigestWindowDaysRangeRule{Min: 64, Max: 255},
			&FacingDigestStartsAtRangeRule{Min: 16, Max: 64},
			&FacingDigestRequiredSummaryRule{Message: "facing digest needs this field"},
			&FacingDigestAllowedCodeRule{Allowed: []string{"default"}},
		},
	}
}

// FacingDigestStore keeps facing digests by code.
type FacingDigestStore interface {
	Find(code string) (*FacingDigest, bool)
	Save(item *FacingDigest)
	Remove(code string) bool
	List() []*FacingDigest
}

// MemoryFacingDigestStore keeps records in memory, in the order they were first saved.
type MemoryFacingDigestStore struct {
	Items map[string]*FacingDigest
	Order []string
}

var _ FacingDigestStore = (*MemoryFacingDigestStore)(nil)

func (m *MemoryFacingDigestStore) Find(code string) (*FacingDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingDigestStore) Save(item *FacingDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingDigestStore) Remove(code string) bool {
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

func (m *MemoryFacingDigestStore) List() []*FacingDigest {
	out := []*FacingDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingDigestStore() FacingDigestStore {
	return &MemoryFacingDigestStore{Items: map[string]*FacingDigest{}, Order: []string{}}
}

// CachedFacingDigestStore serves reads from a short-lived cache in front of another store.
type CachedFacingDigestStore struct {
	Inner  FacingDigestStore
	Cache  *cache.TTLCache[*FacingDigest]
	Hits   int
	Misses int
}

var _ FacingDigestStore = (*CachedFacingDigestStore)(nil)

func (c *CachedFacingDigestStore) Find(code string) (*FacingDigest, bool) {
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

func (c *CachedFacingDigestStore) Save(item *FacingDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingDigestStore) List() []*FacingDigest {
	return c.Inner.List()
}

func NewCachedFacingDigestStore(inner FacingDigestStore, ttl int, clockValue clock.Clock) FacingDigestStore {
	return &CachedFacingDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingDigestQuery selects facing digests. Empty fields match all.
type FacingDigestQuery struct {
	Region    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (f *FacingDigestQuery) Matches(item *FacingDigest) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.EndsAt < f.MinEndsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingDigestQuery) Apply(items []*FacingDigest) []*FacingDigest {
	matched := collections.Filter(items, func(candidate *FacingDigest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingDigests(store FacingDigestStore, query *FacingDigestQuery) []*FacingDigest {
	return query.Apply(store.List())
}

// FacingDigestAdjuster is one step of the facing digest calculation.
type FacingDigestAdjuster interface {
	Describe() string
	Adjust(item *FacingDigest, value float64) float64
}

type RoundingFacingDigestAdjuster struct {
	Step float64
}

var _ FacingDigestAdjuster = (*RoundingFacingDigestAdjuster)(nil)

func (r *RoundingFacingDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingDigestAdjuster) Adjust(item *FacingDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFacingDigestAdjuster struct {
	Minimum float64
}

var _ FacingDigestAdjuster = (*MinimumFacingDigestAdjuster)(nil)

func (m *MinimumFacingDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingDigestAdjuster) Adjust(item *FacingDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFacingDigestAdjuster struct {
	Cap float64
}

var _ FacingDigestAdjuster = (*CapFacingDigestAdjuster)(nil)

func (c *CapFacingDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingDigestAdjuster) Adjust(item *FacingDigest, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFacingDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingDigestAdjuster = (*FlaggedFacingDigestAdjuster)(nil)

func (f *FlaggedFacingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingDigestAdjuster) Adjust(item *FacingDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FacingDigestEngine runs the facing digest steps in order and keeps a trace of each.
type FacingDigestEngine struct {
	Steps   []FacingDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingDigestEngine) Evaluate(item *FacingDigest) float64 {
	current := item.AdjustedExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingDigestEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingDigestEngine) EvaluateAll(items []*FacingDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFacingDigestEngine(flagsValue *flags.Registry) *FacingDigestEngine {
	return &FacingDigestEngine{
		Steps: []FacingDigestAdjuster{
			&RoundingFacingDigestAdjuster{Step: 0.1},
			&MinimumFacingDigestAdjuster{Minimum: 1.2},
			&CapFacingDigestAdjuster{Cap: 19246.0},
			&FlaggedFacingDigestAdjuster{Flags: flagsValue, Flag: "facing-digest-lenient", Percent: 0.7},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 78324.4,
	}
}

// FacingDigestView how screens and exports show a facing digest.
type FacingDigestView struct {
	Code         string
	LabelText    string
	Summary      string
	ApprovedText string
	Region       string
	VersionText  string
	StartsAt     string
	WindowDays   string
	EndsAt       string
	Aisle        string
	StatusLabel  string
}

func ToFacingDigestView(item *FacingDigest) *FacingDigestView {
	return &FacingDigestView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 80),
		Summary:      item.Summary,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Region:       item.Region,
		VersionText:  strconv.Itoa(item.Version),
		StartsAt:     strconv.Itoa(item.StartsAt),
		WindowDays:   strconv.Itoa(item.WindowDays),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Aisle:        text.Truncate(item.Aisle, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingDigestViews(items []*FacingDigest) []*FacingDigestView {
	views := []*FacingDigestView{}
	for _, item := range items {
		views = append(views, ToFacingDigestView(item))
	}
	return views
}

func SumFacingDigestView(view *FacingDigestView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedStartsAt) + float64(parsedWindowDays), nil
}

// FacingDigestReport totals of facing digests by region.
type FacingDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingDigestReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingDigestReport(title string, items []*FacingDigest, clockValue clock.Clock) *FacingDigestReport {
	groups := collections.GroupBy(items, func(entry *FacingDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingDigest) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingDigestWorkflow moves facing digests through their life cycle and keeps a journal of what it did.
type FacingDigestWorkflow struct {
	Store     FacingDigestStore
	Validator *FacingDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingDigestEngine
}

func (f *FacingDigestWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingDigestWorkflow) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing digest %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingDigestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *FacingDigestWorkflow) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing digest %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingDigestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *FacingDigestWorkflow) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing digest %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingDigestWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingDigestWorkflow(store FacingDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingDigestWorkflow {
	return &FacingDigestWorkflow{
		Store:     store,
		Validator: DefaultFacingDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingDigestEngine(flagsValue),
	}
}

// NormalizeFacingDigestCode puts a facing digest code in its canonical FD- form.
func NormalizeFacingDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FD-") {
		return clean
	}
	return fmt.Sprintf("FD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFacingDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
