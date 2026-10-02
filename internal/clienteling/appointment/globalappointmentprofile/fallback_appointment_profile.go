// Package globalappointmentprofile holds the fallback appointment profile records of clienteling's
// appointment work, and the rules, stores, and calculations around them.
package globalappointmentprofile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackAppointmentProfileStatus where a fallback appointment profile is in its life cycle.
type FallbackAppointmentProfileStatus string

const (
	FallbackAppointmentProfileStatusProposed  FallbackAppointmentProfileStatus = "proposed"
	FallbackAppointmentProfileStatusApproved  FallbackAppointmentProfileStatus = "approved"
	FallbackAppointmentProfileStatusRejected  FallbackAppointmentProfileStatus = "rejected"
	FallbackAppointmentProfileStatusWithdrawn FallbackAppointmentProfileStatus = "withdrawn"
)

// FallbackAppointmentProfile is the record of a fallback appointment profile and its current status.
type FallbackAppointmentProfile struct {
	Code       string
	Name       string
	Summary    string
	StoreID    string
	BatchSize  int
	FloorValue float64
	Locale     string
	Status     FallbackAppointmentProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackAppointmentProfile) IsTerminal() bool {
	switch f.Status {
	case FallbackAppointmentProfileStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackAppointmentProfile) CanMoveTo(next FallbackAppointmentProfileStatus) bool {
	switch f.Status {
	case FallbackAppointmentProfileStatusProposed:
		switch next {
		case FallbackAppointmentProfileStatusRejected, FallbackAppointmentProfileStatusWithdrawn:
			return true
		}
		return false
	case FallbackAppointmentProfileStatusApproved:
		return next == FallbackAppointmentProfileStatusRejected || next == FallbackAppointmentProfileStatusWithdrawn
	case FallbackAppointmentProfileStatusRejected:
		return next == FallbackAppointmentProfileStatusWithdrawn
	}
	return false
}

func (f *FallbackAppointmentProfile) MoveTo(next FallbackAppointmentProfileStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback appointment profile %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackAppointmentProfile) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *FallbackAppointmentProfile) AdjustedLoad() float64 {
	return math.Round(f.FloorValue*float64(f.BatchSize)*100) / 100
}

func (f *FallbackAppointmentProfile) Copy() *FallbackAppointmentProfile {
	return &FallbackAppointmentProfile{
		Code:       f.Code,
		Name:       f.Name,
		Summary:    f.Summary,
		StoreID:    f.StoreID,
		BatchSize:  f.BatchSize,
		FloorValue: f.FloorValue,
		Locale:     f.Locale,
		Status:     f.Status,
	}
}

func (f *FallbackAppointmentProfile) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFallbackAppointmentProfile starts a fallback appointment profile in status proposed.
func NewFallbackAppointmentProfile(code string, name string) *FallbackAppointmentProfile {
	return &FallbackAppointmentProfile{
		Code:       code,
		Name:       name,
		Summary:    "",
		StoreID:    "",
		BatchSize:  0,
		FloorValue: 0.0,
		Locale:     "",
		Status:     FallbackAppointmentProfileStatusProposed,
	}
}

// FallbackAppointmentProfileRule is a rule a fallback appointment profile must pass. Check returns its
// problems, or none.
type FallbackAppointmentProfileRule interface {
	Check(item *FallbackAppointmentProfile) []string
}

type FallbackAppointmentProfileSummaryLengthRule struct {
	MaxLength int
}

var _ FallbackAppointmentProfileRule = (*FallbackAppointmentProfileSummaryLengthRule)(nil)

func (f *FallbackAppointmentProfileSummaryLengthRule) Check(item *FallbackAppointmentProfile) []string {
	size := len(item.Summary)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackAppointmentProfileCodePrefixRule struct {
	Prefix string
}

var _ FallbackAppointmentProfileRule = (*FallbackAppointmentProfileCodePrefixRule)(nil)

func (f *FallbackAppointmentProfileCodePrefixRule) Check(item *FallbackAppointmentProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackAppointmentProfileBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ FallbackAppointmentProfileRule = (*FallbackAppointmentProfileBatchSizeRangeRule)(nil)

func (f *FallbackAppointmentProfileBatchSizeRangeRule) Check(item *FallbackAppointmentProfile) []string {
	value := item.BatchSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackAppointmentProfileNameLengthRule struct {
	MaxLength int
}

var _ FallbackAppointmentProfileRule = (*FallbackAppointmentProfileNameLengthRule)(nil)

func (f *FallbackAppointmentProfileNameLengthRule) Check(item *FallbackAppointmentProfile) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackAppointmentProfileValidator runs every rule of a fallback appointment profile.
type FallbackAppointmentProfileValidator struct {
	Rules []FallbackAppointmentProfileRule
}

func (f *FallbackAppointmentProfileValidator) Validate(item *FallbackAppointmentProfile) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackAppointmentProfileValidator) RequireValid(item *FallbackAppointmentProfile) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackAppointmentProfileValidator) ValidateAll(items []*FallbackAppointmentProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackAppointmentProfileValidator() *FallbackAppointmentProfileValidator {
	return &FallbackAppointmentProfileValidator{
		Rules: []FallbackAppointmentProfileRule{
			&FallbackAppointmentProfileSummaryLengthRule{MaxLength: 80},
			&FallbackAppointmentProfileCodePrefixRule{Prefix: "OPS"},
			&FallbackAppointmentProfileBatchSizeRangeRule{Min: 120, Max: 120},
			&FallbackAppointmentProfileNameLengthRule{MaxLength: 255},
		},
	}
}

// FallbackAppointmentProfileStore keeps fallback appointment profiles by code.
type FallbackAppointmentProfileStore interface {
	Find(code string) (*FallbackAppointmentProfile, bool)
	Save(item *FallbackAppointmentProfile)
	Remove(code string) bool
	List() []*FallbackAppointmentProfile
}

// MemoryFallbackAppointmentProfileStore keeps records in memory, in the order they were first saved.
type MemoryFallbackAppointmentProfileStore struct {
	Items map[string]*FallbackAppointmentProfile
	Order []string
}

var _ FallbackAppointmentProfileStore = (*MemoryFallbackAppointmentProfileStore)(nil)

func (m *MemoryFallbackAppointmentProfileStore) Find(code string) (*FallbackAppointmentProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackAppointmentProfileStore) Save(item *FallbackAppointmentProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackAppointmentProfileStore) Remove(code string) bool {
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

func (m *MemoryFallbackAppointmentProfileStore) List() []*FallbackAppointmentProfile {
	out := []*FallbackAppointmentProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackAppointmentProfileStore() FallbackAppointmentProfileStore {
	return &MemoryFallbackAppointmentProfileStore{
		Items: map[string]*FallbackAppointmentProfile{},
		Order: []string{},
	}
}

// CachedFallbackAppointmentProfileStore serves reads from a short-lived cache in front of another store.
type CachedFallbackAppointmentProfileStore struct {
	Inner  FallbackAppointmentProfileStore
	Cache  *cache.TTLCache[*FallbackAppointmentProfile]
	Hits   int
	Misses int
}

var _ FallbackAppointmentProfileStore = (*CachedFallbackAppointmentProfileStore)(nil)

func (c *CachedFallbackAppointmentProfileStore) Find(code string) (*FallbackAppointmentProfile, bool) {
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

func (c *CachedFallbackAppointmentProfileStore) Save(item *FallbackAppointmentProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackAppointmentProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackAppointmentProfileStore) List() []*FallbackAppointmentProfile {
	return c.Inner.List()
}

func NewCachedFallbackAppointmentProfileStore(inner FallbackAppointmentProfileStore, ttl int, clockValue clock.Clock) FallbackAppointmentProfileStore {
	return &CachedFallbackAppointmentProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackAppointmentProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackAppointmentProfileQuery selects fallback appointment profiles. Empty fields match all.
type FallbackAppointmentProfileQuery struct {
	Locale        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (f *FallbackAppointmentProfileQuery) Matches(item *FallbackAppointmentProfile) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.FloorValue < f.MinFloorValue {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackAppointmentProfileQuery) Apply(items []*FallbackAppointmentProfile) []*FallbackAppointmentProfile {
	matched := collections.Filter(items, func(candidate *FallbackAppointmentProfile) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackAppointmentProfiles(store FallbackAppointmentProfileStore, query *FallbackAppointmentProfileQuery) []*FallbackAppointmentProfile {
	return query.Apply(store.List())
}

// FallbackAppointmentProfileModifier is one step of the fallback appointment profile calculation.
type FallbackAppointmentProfileModifier interface {
	Describe() string
	Adjust(item *FallbackAppointmentProfile, value float64) float64
}

type PercentFallbackAppointmentProfileAdjuster struct {
	Percent float64
}

var _ FallbackAppointmentProfileModifier = (*PercentFallbackAppointmentProfileAdjuster)(nil)

func (p *PercentFallbackAppointmentProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackAppointmentProfileAdjuster) Adjust(item *FallbackAppointmentProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFallbackAppointmentProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackAppointmentProfileModifier = (*FlaggedFallbackAppointmentProfileAdjuster)(nil)

func (f *FlaggedFallbackAppointmentProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackAppointmentProfileAdjuster) Adjust(item *FallbackAppointmentProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFallbackAppointmentProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackAppointmentProfileModifier = (*TieredFallbackAppointmentProfileAdjuster)(nil)

func (tfapa *TieredFallbackAppointmentProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfapa.Bounds))
}

func (tfapa *TieredFallbackAppointmentProfileAdjuster) Adjust(item *FallbackAppointmentProfile, value float64) float64 {
	for index := range len(tfapa.Bounds) {
		if value <= tfapa.Bounds[index] && index < len(tfapa.Rates) {
			return value * tfapa.Rates[index]
		}
	}
	return value
}

// FallbackAppointmentProfileEngine runs the fallback appointment profile steps in order and keeps a trace of
// each.
type FallbackAppointmentProfileEngine struct {
	Steps   []FallbackAppointmentProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackAppointmentProfileEngine) Run(item *FallbackAppointmentProfile) float64 {
	current := item.AdjustedLoad()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackAppointmentProfileEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackAppointmentProfileEngine) EvaluateAll(items []*FallbackAppointmentProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackAppointmentProfileEngine(flagsValue *flags.Registry) *FallbackAppointmentProfileEngine {
	return &FallbackAppointmentProfileEngine{
		Steps: []FallbackAppointmentProfileModifier{
			&PercentFallbackAppointmentProfileAdjuster{Percent: 19.9},
			&FlaggedFallbackAppointmentProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-appointment-profile-legacy",
				Percent: -9.3,
			},
			&TieredFallbackAppointmentProfileAdjuster{
				Bounds: []float64{2976.0, 3809.0, 5913.0},
				Rates:  []float64{1.18, 0.96, 1.07},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 12521.7,
	}
}

// FallbackAppointmentProfileView how screens and exports show a fallback appointment profile.
type FallbackAppointmentProfileView struct {
	Code          string
	NameText      string
	Summary       string
	StoreID       string
	BatchSizeText string
	FloorValue    string
	Locale        string
	StatusLabel   string
}

func ToFallbackAppointmentProfileView(item *FallbackAppointmentProfile) *FallbackAppointmentProfileView {
	return &FallbackAppointmentProfileView{
		Code:          item.Code,
		NameText:      item.Name,
		Summary:       item.Summary,
		StoreID:       item.StoreID,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Locale:        item.Locale,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackAppointmentProfileViews(items []*FallbackAppointmentProfile) []*FallbackAppointmentProfileView {
	views := []*FallbackAppointmentProfileView{}
	for _, item := range items {
		views = append(views, ToFallbackAppointmentProfileView(item))
	}
	return views
}

func SumFallbackAppointmentProfileView(view *FallbackAppointmentProfileView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedBatchSize) + parsedFloorValue, nil
}

// FallbackAppointmentProfileReport totals of fallback appointment profiles by locale.
type FallbackAppointmentProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackAppointmentProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackAppointmentProfileReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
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

func BuildFallbackAppointmentProfileReport(title string, items []*FallbackAppointmentProfile, clockValue clock.Clock) *FallbackAppointmentProfileReport {
	groups := collections.GroupBy(items, func(entry *FallbackAppointmentProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackAppointmentProfile) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackAppointmentProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackAppointmentProfileManager moves fallback appointment profiles through their life cycle and keeps a
// journal of what it did.
type FallbackAppointmentProfileManager struct {
	Store     FallbackAppointmentProfileStore
	Validator *FallbackAppointmentProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackAppointmentProfileEngine
}

func (f *FallbackAppointmentProfileManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackAppointmentProfileManager) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback appointment profile %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackAppointmentProfileStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FallbackAppointmentProfileManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback appointment profile %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackAppointmentProfileStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FallbackAppointmentProfileManager) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback appointment profile %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackAppointmentProfileManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFallbackAppointmentProfileManager(store FallbackAppointmentProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackAppointmentProfileManager {
	return &FallbackAppointmentProfileManager{
		Store:     store,
		Validator: DefaultFallbackAppointmentProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackAppointmentProfileEngine(flagsValue),
	}
}

func MergeFallbackAppointmentProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FallbackAppointmentProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeFallbackAppointmentProfileCode puts a fallback appointment profile code in its canonical FAP-
// form.
func NormalizeFallbackAppointmentProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FAP-") {
		return clean
	}
	return fmt.Sprintf("FAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyFallbackAppointmentProfile names the band a fallback appointment profile score falls in.
func ClassifyFallbackAppointmentProfile(score float64) string {
	if score < 35.0 {
		return "minimal"
	}
	if score < 52.7 {
		return "low"
	}
	if score < 82.9 {
		return "ok"
	}
	return "elevated"
}
