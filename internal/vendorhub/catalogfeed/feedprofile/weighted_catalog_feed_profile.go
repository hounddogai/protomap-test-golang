// Package feedprofile holds the weighted catalog feed profile records of vendorhub's catalog feed work, and
// the rules, stores, and calculations around them.
package feedprofile

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedCatalogFeedProfileStatus where a weighted catalog feed profile is in its life cycle.
type WeightedCatalogFeedProfileStatus string

const (
	WeightedCatalogFeedProfileStatusCreated   WeightedCatalogFeedProfileStatus = "created"
	WeightedCatalogFeedProfileStatusValidated WeightedCatalogFeedProfileStatus = "validated"
	WeightedCatalogFeedProfileStatusPublished WeightedCatalogFeedProfileStatus = "published"
	WeightedCatalogFeedProfileStatusRetired   WeightedCatalogFeedProfileStatus = "retired"
)

// WeightedCatalogFeedProfile is a weighted catalog feed profile. Its code is unique within a tenant.
type WeightedCatalogFeedProfile struct {
	Code   string
	Name   string
	Notes  string
	Unit   string
	Limit  int
	Status WeightedCatalogFeedProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCatalogFeedProfile) IsTerminal() bool {
	switch w.Status {
	case WeightedCatalogFeedProfileStatusRetired:
		return true
	}
	return false
}

func (w *WeightedCatalogFeedProfile) CanMoveTo(next WeightedCatalogFeedProfileStatus) bool {
	switch w.Status {
	case WeightedCatalogFeedProfileStatusCreated:
		return next == WeightedCatalogFeedProfileStatusValidated
	case WeightedCatalogFeedProfileStatusValidated:
		switch next {
		case WeightedCatalogFeedProfileStatusPublished, WeightedCatalogFeedProfileStatusRetired:
			return true
		}
		return false
	case WeightedCatalogFeedProfileStatusPublished:
		switch next {
		case WeightedCatalogFeedProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCatalogFeedProfile) MoveTo(next WeightedCatalogFeedProfileStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted catalog feed profile %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedCatalogFeedProfile) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WeightedCatalogFeedProfile) MeasuredValue() float64 {
	return float64(w.Limit)
}

func (w *WeightedCatalogFeedProfile) Copy() *WeightedCatalogFeedProfile {
	return &WeightedCatalogFeedProfile{
		Code:   w.Code,
		Name:   w.Name,
		Notes:  w.Notes,
		Unit:   w.Unit,
		Limit:  w.Limit,
		Status: w.Status,
	}
}

func (w *WeightedCatalogFeedProfile) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWeightedCatalogFeedProfile starts a weighted catalog feed profile in status created.
func NewWeightedCatalogFeedProfile(code string, name string) *WeightedCatalogFeedProfile {
	return &WeightedCatalogFeedProfile{
		Code:   code,
		Name:   name,
		Notes:  "",
		Unit:   "",
		Limit:  0,
		Status: WeightedCatalogFeedProfileStatusCreated,
	}
}

// WeightedCatalogFeedProfileRule is a rule a weighted catalog feed profile must pass. Check returns its
// problems, or none.
type WeightedCatalogFeedProfileRule interface {
	Check(item *WeightedCatalogFeedProfile) []string
}

type WeightedCatalogFeedProfileLimitRangeRule struct {
	Min int
	Max int
}

var _ WeightedCatalogFeedProfileRule = (*WeightedCatalogFeedProfileLimitRangeRule)(nil)

func (w *WeightedCatalogFeedProfileLimitRangeRule) Check(item *WeightedCatalogFeedProfile) []string {
	value := item.Limit
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedCatalogFeedProfileRequiredNotesRule struct {
	Message string
}

var _ WeightedCatalogFeedProfileRule = (*WeightedCatalogFeedProfileRequiredNotesRule)(nil)

func (w *WeightedCatalogFeedProfileRequiredNotesRule) Check(item *WeightedCatalogFeedProfile) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCatalogFeedProfileNameLengthRule struct {
	MaxLength int
}

var _ WeightedCatalogFeedProfileRule = (*WeightedCatalogFeedProfileNameLengthRule)(nil)

func (w *WeightedCatalogFeedProfileNameLengthRule) Check(item *WeightedCatalogFeedProfile) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedCatalogFeedProfileAllowedUnitRule struct {
	Allowed []string
}

var _ WeightedCatalogFeedProfileRule = (*WeightedCatalogFeedProfileAllowedUnitRule)(nil)

func (w *WeightedCatalogFeedProfileAllowedUnitRule) Check(item *WeightedCatalogFeedProfile) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is unknown", item.Unit)}
	}
	return []string{}
}

// WeightedCatalogFeedProfileValidator runs every rule of a weighted catalog feed profile.
type WeightedCatalogFeedProfileValidator struct {
	Rules []WeightedCatalogFeedProfileRule
}

func (w *WeightedCatalogFeedProfileValidator) Validate(item *WeightedCatalogFeedProfile) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedCatalogFeedProfileValidator) RequireValid(item *WeightedCatalogFeedProfile) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedCatalogFeedProfileValidator) ValidateAll(items []*WeightedCatalogFeedProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedCatalogFeedProfileValidator() *WeightedCatalogFeedProfileValidator {
	return &WeightedCatalogFeedProfileValidator{
		Rules: []WeightedCatalogFeedProfileRule{
			&WeightedCatalogFeedProfileLimitRangeRule{Min: 32, Max: 3600},
			&WeightedCatalogFeedProfileRequiredNotesRule{
				Message: "weighted catalog feed profile needs this field",
			},
			&WeightedCatalogFeedProfileNameLengthRule{MaxLength: 3600},
			&WeightedCatalogFeedProfileAllowedUnitRule{Allowed: []string{"global"}},
		},
	}
}

// WeightedCatalogFeedProfileStore keeps weighted catalog feed profiles by code.
type WeightedCatalogFeedProfileStore interface {
	Find(code string) (*WeightedCatalogFeedProfile, bool)
	Save(item *WeightedCatalogFeedProfile)
	Remove(code string) bool
	List() []*WeightedCatalogFeedProfile
}

// MemoryWeightedCatalogFeedProfileStore keeps records in memory, in the order they were first saved.
type MemoryWeightedCatalogFeedProfileStore struct {
	Items map[string]*WeightedCatalogFeedProfile
	Order []string
}

var _ WeightedCatalogFeedProfileStore = (*MemoryWeightedCatalogFeedProfileStore)(nil)

func (m *MemoryWeightedCatalogFeedProfileStore) Find(code string) (*WeightedCatalogFeedProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedCatalogFeedProfileStore) Save(item *WeightedCatalogFeedProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedCatalogFeedProfileStore) Remove(code string) bool {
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

func (m *MemoryWeightedCatalogFeedProfileStore) List() []*WeightedCatalogFeedProfile {
	out := []*WeightedCatalogFeedProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedCatalogFeedProfileStore() WeightedCatalogFeedProfileStore {
	return &MemoryWeightedCatalogFeedProfileStore{
		Items: map[string]*WeightedCatalogFeedProfile{},
		Order: []string{},
	}
}

// CachedWeightedCatalogFeedProfileStore serves reads from a short-lived cache in front of another store.
type CachedWeightedCatalogFeedProfileStore struct {
	Inner  WeightedCatalogFeedProfileStore
	Cache  *cache.TTLCache[*WeightedCatalogFeedProfile]
	Hits   int
	Misses int
}

var _ WeightedCatalogFeedProfileStore = (*CachedWeightedCatalogFeedProfileStore)(nil)

func (c *CachedWeightedCatalogFeedProfileStore) Find(code string) (*WeightedCatalogFeedProfile, bool) {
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

func (c *CachedWeightedCatalogFeedProfileStore) Save(item *WeightedCatalogFeedProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedCatalogFeedProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedCatalogFeedProfileStore) List() []*WeightedCatalogFeedProfile {
	return c.Inner.List()
}

func NewCachedWeightedCatalogFeedProfileStore(inner WeightedCatalogFeedProfileStore, ttl int, clockValue clock.Clock) WeightedCatalogFeedProfileStore {
	return &CachedWeightedCatalogFeedProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedCatalogFeedProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedCatalogFeedProfileQuery selects weighted catalog feed profiles. Empty fields match all.
type WeightedCatalogFeedProfileQuery struct {
	Unit     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (w *WeightedCatalogFeedProfileQuery) Matches(item *WeightedCatalogFeedProfile) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.Limit < w.MinLimit {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedCatalogFeedProfileQuery) Apply(items []*WeightedCatalogFeedProfile) []*WeightedCatalogFeedProfile {
	matched := collections.Filter(items, func(candidate *WeightedCatalogFeedProfile) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedCatalogFeedProfiles(store WeightedCatalogFeedProfileStore, query *WeightedCatalogFeedProfileQuery) []*WeightedCatalogFeedProfile {
	return query.Apply(store.List())
}

// WeightedCatalogFeedProfileStep is one step of the weighted catalog feed profile calculation.
type WeightedCatalogFeedProfileStep interface {
	Describe() string
	Adjust(item *WeightedCatalogFeedProfile, value float64) float64
}

type WeightedCatalogFeedProfileLimitOffsetAdjuster struct {
	Weight float64
}

var _ WeightedCatalogFeedProfileStep = (*WeightedCatalogFeedProfileLimitOffsetAdjuster)(nil)

func (w *WeightedCatalogFeedProfileLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", w.Weight)
}

func (w *WeightedCatalogFeedProfileLimitOffsetAdjuster) Adjust(item *WeightedCatalogFeedProfile, value float64) float64 {
	return value + float64(item.Limit)*w.Weight
}

type UnitWeightedCatalogFeedProfileAdjuster struct {
	Factors map[string]float64
}

var _ WeightedCatalogFeedProfileStep = (*UnitWeightedCatalogFeedProfileAdjuster)(nil)

func (u *UnitWeightedCatalogFeedProfileAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitWeightedCatalogFeedProfileAdjuster) Adjust(item *WeightedCatalogFeedProfile, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingWeightedCatalogFeedProfileAdjuster struct {
	Step float64
}

var _ WeightedCatalogFeedProfileStep = (*RoundingWeightedCatalogFeedProfileAdjuster)(nil)

func (r *RoundingWeightedCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedCatalogFeedProfileAdjuster) Adjust(item *WeightedCatalogFeedProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedCatalogFeedProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedCatalogFeedProfileStep = (*FlaggedWeightedCatalogFeedProfileAdjuster)(nil)

func (f *FlaggedWeightedCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedCatalogFeedProfileAdjuster) Adjust(item *WeightedCatalogFeedProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WeightedCatalogFeedProfileEngine runs the weighted catalog feed profile steps in order and keeps a trace of
// each.
type WeightedCatalogFeedProfileEngine struct {
	Steps   []WeightedCatalogFeedProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedCatalogFeedProfileEngine) Evaluate(item *WeightedCatalogFeedProfile) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedCatalogFeedProfileEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedCatalogFeedProfileEngine) EvaluateAll(items []*WeightedCatalogFeedProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedCatalogFeedProfileEngine(flagsValue *flags.Registry) *WeightedCatalogFeedProfileEngine {
	return &WeightedCatalogFeedProfileEngine{
		Steps: []WeightedCatalogFeedProfileStep{
			&WeightedCatalogFeedProfileLimitOffsetAdjuster{Weight: 0.99},
			&UnitWeightedCatalogFeedProfileAdjuster{
				Factors: map[string]float64{"east": 0.83, "online": 0.84, "south": 1.05},
			},
			&RoundingWeightedCatalogFeedProfileAdjuster{Step: 0.05},
			&FlaggedWeightedCatalogFeedProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-catalog-feed-profile-fallback",
				Percent: -6.1,
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 84810.5,
	}
}

// WeightedCatalogFeedProfileView how screens and exports show a weighted catalog feed profile.
type WeightedCatalogFeedProfileView struct {
	CodeText    string
	Name        string
	Notes       string
	UnitText    string
	LimitText   string
	StatusLabel string
}

func ToWeightedCatalogFeedProfileView(item *WeightedCatalogFeedProfile) *WeightedCatalogFeedProfileView {
	return &WeightedCatalogFeedProfileView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		Notes:       text.Truncate(item.Notes, 80),
		UnitText:    item.Unit,
		LimitText:   strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedCatalogFeedProfileViews(items []*WeightedCatalogFeedProfile) []*WeightedCatalogFeedProfileView {
	views := []*WeightedCatalogFeedProfileView{}
	for _, item := range items {
		views = append(views, ToWeightedCatalogFeedProfileView(item))
	}
	return views
}

func SumWeightedCatalogFeedProfileView(view *WeightedCatalogFeedProfileView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLimit), nil
}

// WeightedCatalogFeedProfileReport totals of weighted catalog feed profiles by unit.
type WeightedCatalogFeedProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedCatalogFeedProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedCatalogFeedProfileReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedCatalogFeedProfileReport(title string, items []*WeightedCatalogFeedProfile, clockValue clock.Clock) *WeightedCatalogFeedProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &WeightedCatalogFeedProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedCatalogFeedProfileWorkflow moves weighted catalog feed profiles through their life cycle and keeps
// a journal of what it did.
type WeightedCatalogFeedProfileWorkflow struct {
	Store     WeightedCatalogFeedProfileStore
	Validator *WeightedCatalogFeedProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedCatalogFeedProfileEngine
}

func (w *WeightedCatalogFeedProfileWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedCatalogFeedProfileWorkflow) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted catalog feed profile %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedCatalogFeedProfileStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (w *WeightedCatalogFeedProfileWorkflow) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted catalog feed profile %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedCatalogFeedProfileStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (w *WeightedCatalogFeedProfileWorkflow) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted catalog feed profile %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedCatalogFeedProfileWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedCatalogFeedProfileWorkflow(store WeightedCatalogFeedProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedCatalogFeedProfileWorkflow {
	return &WeightedCatalogFeedProfileWorkflow{
		Store:     store,
		Validator: DefaultWeightedCatalogFeedProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedCatalogFeedProfileEngine(flagsValue),
	}
}

func MergeWeightedCatalogFeedProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WeightedCatalogFeedProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ClassifyWeightedCatalogFeedProfile names the band a weighted catalog feed profile score falls in.
func ClassifyWeightedCatalogFeedProfile(score float64) string {
	if score < 9.4 {
		return "elevated"
	}
	if score < 21.5 {
		return "minimal"
	}
	if score < 47.1 {
		return "critical"
	}
	return "high"
}
