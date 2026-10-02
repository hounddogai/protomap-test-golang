// Package profile holds the delisting profile records of assortment's delisting work, and the rules, stores,
// and calculations around them.
package profile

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

// DelistingProfileStatus where a delisting profile is in its life cycle.
type DelistingProfileStatus string

const (
	DelistingProfileStatusDraft     DelistingProfileStatus = "draft"
	DelistingProfileStatusPending   DelistingProfileStatus = "pending"
	DelistingProfileStatusActive    DelistingProfileStatus = "active"
	DelistingProfileStatusSuspended DelistingProfileStatus = "suspended"
	DelistingProfileStatusClosed    DelistingProfileStatus = "closed"
)

// DelistingProfile is a delisting profile. Its code is unique within a tenant.
type DelistingProfile struct {
	Code            string
	Label           string
	MarginRate      float64
	Quantity        int
	DurationMinutes int
	Reviewer        string
	ExternalRef     string
	Segment         string
	Active          bool
	Country         string
	Status          DelistingProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingProfile) IsTerminal() bool {
	switch d.Status {
	case DelistingProfileStatusClosed:
		return true
	}
	return false
}

func (d *DelistingProfile) CanMoveTo(next DelistingProfileStatus) bool {
	switch d.Status {
	case DelistingProfileStatusDraft:
		switch next {
		case DelistingProfileStatusPending, DelistingProfileStatusActive:
			return true
		}
		return false
	case DelistingProfileStatusPending:
		return next == DelistingProfileStatusSuspended
	case DelistingProfileStatusActive:
		switch next {
		case DelistingProfileStatusSuspended:
			return true
		}
		return false
	case DelistingProfileStatusSuspended:
		return next == DelistingProfileStatusClosed
	}
	return false
}

func (d *DelistingProfile) MoveTo(next DelistingProfileStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting profile %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingProfile) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DelistingProfile) WeightedExposure() float64 {
	return math.Round((float64(d.DurationMinutes)+d.MarginRate)*100) / 100
}

func (d *DelistingProfile) Copy() *DelistingProfile {
	return &DelistingProfile{
		Code:            d.Code,
		Label:           d.Label,
		MarginRate:      d.MarginRate,
		Quantity:        d.Quantity,
		DurationMinutes: d.DurationMinutes,
		Reviewer:        d.Reviewer,
		ExternalRef:     d.ExternalRef,
		Segment:         d.Segment,
		Active:          d.Active,
		Country:         d.Country,
		Status:          d.Status,
	}
}

func (d *DelistingProfile) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDelistingProfile starts a delisting profile in status draft.
func NewDelistingProfile(code string, label string) *DelistingProfile {
	return &DelistingProfile{
		Code:            code,
		Label:           label,
		MarginRate:      0.0,
		Quantity:        0,
		DurationMinutes: 0,
		Reviewer:        "",
		ExternalRef:     "",
		Segment:         "",
		Active:          false,
		Country:         "",
		Status:          DelistingProfileStatusDraft,
	}
}

// DelistingProfileRule is a rule a delisting profile must pass. Check returns its problems, or none.
type DelistingProfileRule interface {
	Check(item *DelistingProfile) []string
}

type DelistingProfileMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingProfileRule = (*DelistingProfileMarginRateRangeRule)(nil)

func (d *DelistingProfileMarginRateRangeRule) Check(item *DelistingProfile) []string {
	value := item.MarginRate
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingProfileLabelLengthRule struct {
	MaxLength int
}

var _ DelistingProfileRule = (*DelistingProfileLabelLengthRule)(nil)

func (d *DelistingProfileLabelLengthRule) Check(item *DelistingProfile) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingProfileRequiredExternalRefRule struct {
	Message string
}

var _ DelistingProfileRule = (*DelistingProfileRequiredExternalRefRule)(nil)

func (d *DelistingProfileRequiredExternalRefRule) Check(item *DelistingProfile) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingProfileValidator runs every rule of a delisting profile.
type DelistingProfileValidator struct {
	Rules []DelistingProfileRule
}

func (d *DelistingProfileValidator) Validate(item *DelistingProfile) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingProfileValidator) RequireValid(item *DelistingProfile) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingProfileValidator) ValidateAll(items []*DelistingProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingProfileValidator() *DelistingProfileValidator {
	return &DelistingProfileValidator{
		Rules: []DelistingProfileRule{
			&DelistingProfileMarginRateRangeRule{Min: 5.4, Max: 3942.1},
			&DelistingProfileLabelLengthRule{MaxLength: 80},
			&DelistingProfileRequiredExternalRefRule{Message: "delisting profile needs this field"},
		},
	}
}

// DelistingProfileStore keeps delisting profiles by code.
type DelistingProfileStore interface {
	Find(code string) (*DelistingProfile, bool)
	Save(item *DelistingProfile)
	Remove(code string) bool
	List() []*DelistingProfile
}

// MemoryDelistingProfileStore keeps records in memory, in the order they were first saved.
type MemoryDelistingProfileStore struct {
	Items map[string]*DelistingProfile
	Order []string
}

var _ DelistingProfileStore = (*MemoryDelistingProfileStore)(nil)

func (m *MemoryDelistingProfileStore) Find(code string) (*DelistingProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingProfileStore) Save(item *DelistingProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingProfileStore) Remove(code string) bool {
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

func (m *MemoryDelistingProfileStore) List() []*DelistingProfile {
	out := []*DelistingProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingProfileStore() DelistingProfileStore {
	return &MemoryDelistingProfileStore{Items: map[string]*DelistingProfile{}, Order: []string{}}
}

// CachedDelistingProfileStore serves reads from a short-lived cache in front of another store.
type CachedDelistingProfileStore struct {
	Inner  DelistingProfileStore
	Cache  *cache.TTLCache[*DelistingProfile]
	Hits   int
	Misses int
}

var _ DelistingProfileStore = (*CachedDelistingProfileStore)(nil)

func (c *CachedDelistingProfileStore) Find(code string) (*DelistingProfile, bool) {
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

func (c *CachedDelistingProfileStore) Save(item *DelistingProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingProfileStore) List() []*DelistingProfile {
	return c.Inner.List()
}

func NewCachedDelistingProfileStore(inner DelistingProfileStore, ttl int, clockValue clock.Clock) DelistingProfileStore {
	return &CachedDelistingProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingProfileQuery selects delisting profiles. Empty fields match all.
type DelistingProfileQuery struct {
	Segment     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (d *DelistingProfileQuery) Matches(item *DelistingProfile) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Quantity < d.MinQuantity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingProfileQuery) Apply(items []*DelistingProfile) []*DelistingProfile {
	matched := collections.Filter(items, func(candidate *DelistingProfile) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingProfiles(store DelistingProfileStore, query *DelistingProfileQuery) []*DelistingProfile {
	return query.Apply(store.List())
}

// DelistingProfileAdjuster is one step of the delisting profile calculation.
type DelistingProfileAdjuster interface {
	Describe() string
	Adjust(item *DelistingProfile, value float64) float64
}

type RoundingDelistingProfileAdjuster struct {
	Step float64
}

var _ DelistingProfileAdjuster = (*RoundingDelistingProfileAdjuster)(nil)

func (r *RoundingDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingProfileAdjuster) Adjust(item *DelistingProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDelistingProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingProfileAdjuster = (*FlaggedDelistingProfileAdjuster)(nil)

func (f *FlaggedDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingProfileAdjuster) Adjust(item *DelistingProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredDelistingProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingProfileAdjuster = (*TieredDelistingProfileAdjuster)(nil)

func (tdpa *TieredDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdpa.Bounds))
}

func (tdpa *TieredDelistingProfileAdjuster) Adjust(item *DelistingProfile, value float64) float64 {
	for index := range len(tdpa.Bounds) {
		if value <= tdpa.Bounds[index] && index < len(tdpa.Rates) {
			return value * tdpa.Rates[index]
		}
	}
	return value
}

// DelistingProfileEngine runs the delisting profile steps in order and keeps a trace of each.
type DelistingProfileEngine struct {
	Steps   []DelistingProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingProfileEngine) Evaluate(item *DelistingProfile) float64 {
	current := item.WeightedExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingProfileEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingProfileEngine) EvaluateAll(items []*DelistingProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingProfileEngine(flagsValue *flags.Registry) *DelistingProfileEngine {
	return &DelistingProfileEngine{
		Steps: []DelistingProfileAdjuster{
			&RoundingDelistingProfileAdjuster{Step: 0.25},
			&FlaggedDelistingProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-profile-seasonal",
				Percent: 9.9,
			},
			&TieredDelistingProfileAdjuster{Bounds: []float64{4827.0, 5413.0}, Rates: []float64{1.02, 1.09}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 41953.0,
	}
}

// DelistingProfileReport totals of delisting profiles by segment.
type DelistingProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingProfileReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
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

func BuildDelistingProfileReport(title string, items []*DelistingProfile, clockValue clock.Clock) *DelistingProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &DelistingProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingProfileService moves delisting profiles through their life cycle and keeps a journal of what it
// did.
type DelistingProfileService struct {
	Store     DelistingProfileStore
	Validator *DelistingProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingProfileEngine
}

func (d *DelistingProfileService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingProfileService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting profile %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingProfileStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DelistingProfileService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting profile %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingProfileStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DelistingProfileService) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting profile %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingProfileService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDelistingProfileService(store DelistingProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingProfileService {
	return &DelistingProfileService{
		Store:     store,
		Validator: DefaultDelistingProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingProfileEngine(flagsValue),
	}
}

// NormalizeDelistingProfileCode puts a delisting profile code in its canonical DP- form.
func NormalizeDelistingProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DP-") {
		return clean
	}
	return fmt.Sprintf("DP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// DelistingProfileBudgetFit counts how many amounts fit in a budget of 39291.0, in order.
func DelistingProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39291.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
