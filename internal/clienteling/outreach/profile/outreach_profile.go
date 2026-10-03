// Package profile holds the outreach profile records of clienteling's outreach work, and the rules, stores,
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachProfileStatus where a outreach profile is in its life cycle.
type OutreachProfileStatus string

const (
	OutreachProfileStatusDraft     OutreachProfileStatus = "draft"
	OutreachProfileStatusPending   OutreachProfileStatus = "pending"
	OutreachProfileStatusActive    OutreachProfileStatus = "active"
	OutreachProfileStatusSuspended OutreachProfileStatus = "suspended"
	OutreachProfileStatusClosed    OutreachProfileStatus = "closed"
)

// OutreachProfile is a outreach profile. Its code is unique within a tenant.
type OutreachProfile struct {
	Code       string
	Title      string
	Unit       string
	Label      string
	Ceiling    float64
	WindowDays int
	Archived   bool
	Sequence   int
	Status     OutreachProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachProfile) IsTerminal() bool {
	switch o.Status {
	case OutreachProfileStatusClosed:
		return true
	}
	return false
}

func (o *OutreachProfile) CanMoveTo(next OutreachProfileStatus) bool {
	switch o.Status {
	case OutreachProfileStatusDraft:
		switch next {
		case OutreachProfileStatusPending, OutreachProfileStatusSuspended:
			return true
		}
		return false
	case OutreachProfileStatusPending:
		switch next {
		case OutreachProfileStatusActive:
			return true
		}
		return false
	case OutreachProfileStatusActive:
		switch next {
		case OutreachProfileStatusSuspended, OutreachProfileStatusClosed:
			return true
		}
		return false
	case OutreachProfileStatusSuspended:
		switch next {
		case OutreachProfileStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachProfile) MoveTo(next OutreachProfileStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach profile %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach profile", o.Code)
}

func (o *OutreachProfile) EffectiveLoad() float64 {
	return math.Round((o.Ceiling+float64(o.Sequence))*100) / 100
}

func (o *OutreachProfile) Copy() *OutreachProfile {
	return &OutreachProfile{
		Code:       o.Code,
		Title:      o.Title,
		Unit:       o.Unit,
		Label:      o.Label,
		Ceiling:    o.Ceiling,
		WindowDays: o.WindowDays,
		Archived:   o.Archived,
		Sequence:   o.Sequence,
		Status:     o.Status,
	}
}

func (o *OutreachProfile) GroupKey() string {
	return text.Normalize(o.Unit)
}

// NewOutreachProfile starts a outreach profile in status draft.
func NewOutreachProfile(code string, title string) *OutreachProfile {
	return &OutreachProfile{
		Code:       code,
		Title:      title,
		Unit:       "",
		Label:      "",
		Ceiling:    0.0,
		WindowDays: 0,
		Archived:   false,
		Sequence:   0,
		Status:     OutreachProfileStatusDraft,
	}
}

// OutreachProfileRule is a rule a outreach profile must pass. Check returns its problems, or none.
type OutreachProfileRule interface {
	Check(item *OutreachProfile) []string
}

type OutreachProfileUnitLengthRule struct {
	MaxLength int
}

var _ OutreachProfileRule = (*OutreachProfileUnitLengthRule)(nil)

func (o *OutreachProfileUnitLengthRule) Check(item *OutreachProfile) []string {
	size := len(item.Unit)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachProfileCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachProfileRule = (*OutreachProfileCeilingRangeRule)(nil)

func (o *OutreachProfileCeilingRangeRule) Check(item *OutreachProfile) []string {
	value := item.Ceiling
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachProfileLabelLengthRule struct {
	MaxLength int
}

var _ OutreachProfileRule = (*OutreachProfileLabelLengthRule)(nil)

func (o *OutreachProfileLabelLengthRule) Check(item *OutreachProfile) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachProfileAllowedCodeRule struct {
	Allowed []string
}

var _ OutreachProfileRule = (*OutreachProfileAllowedCodeRule)(nil)

func (o *OutreachProfileAllowedCodeRule) Check(item *OutreachProfile) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

// OutreachProfileValidator runs every rule of a outreach profile.
type OutreachProfileValidator struct {
	Rules []OutreachProfileRule
}

func (o *OutreachProfileValidator) Validate(item *OutreachProfile) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachProfileValidator) RequireValid(item *OutreachProfile) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachProfileValidator) ValidateAll(items []*OutreachProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachProfileValidator() *OutreachProfileValidator {
	return &OutreachProfileValidator{
		Rules: []OutreachProfileRule{
			&OutreachProfileUnitLengthRule{MaxLength: 255},
			&OutreachProfileCeilingRangeRule{Min: 8.7, Max: 4748.9},
			&OutreachProfileLabelLengthRule{MaxLength: 3600},
			&OutreachProfileAllowedCodeRule{Allowed: []string{"strict", "pending", "manual"}},
		},
	}
}

// OutreachProfileStore keeps outreach profiles by code.
type OutreachProfileStore interface {
	Find(code string) (*OutreachProfile, bool)
	Save(item *OutreachProfile)
	Remove(code string) bool
	List() []*OutreachProfile
}

// MemoryOutreachProfileStore keeps records in memory, in the order they were first saved.
type MemoryOutreachProfileStore struct {
	Items map[string]*OutreachProfile
	Order []string
}

var _ OutreachProfileStore = (*MemoryOutreachProfileStore)(nil)

func (m *MemoryOutreachProfileStore) Find(code string) (*OutreachProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachProfileStore) Save(item *OutreachProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachProfileStore) Remove(code string) bool {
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

func (m *MemoryOutreachProfileStore) List() []*OutreachProfile {
	out := []*OutreachProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachProfileStore() OutreachProfileStore {
	return &MemoryOutreachProfileStore{Items: map[string]*OutreachProfile{}, Order: []string{}}
}

// CachedOutreachProfileStore serves reads from a short-lived cache in front of another store.
type CachedOutreachProfileStore struct {
	Inner  OutreachProfileStore
	Cache  *cache.TTLCache[*OutreachProfile]
	Hits   int
	Misses int
}

var _ OutreachProfileStore = (*CachedOutreachProfileStore)(nil)

func (c *CachedOutreachProfileStore) Find(code string) (*OutreachProfile, bool) {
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

func (c *CachedOutreachProfileStore) Save(item *OutreachProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachProfileStore) List() []*OutreachProfile {
	return c.Inner.List()
}

func NewCachedOutreachProfileStore(inner OutreachProfileStore, ttl int, clockValue clock.Clock) OutreachProfileStore {
	return &CachedOutreachProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachProfileQuery selects outreach profiles. Empty fields match all.
type OutreachProfileQuery struct {
	Unit        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (o *OutreachProfileQuery) Matches(item *OutreachProfile) bool {
	if o.Unit != "" && text.Normalize(item.Unit) != text.Normalize(o.Unit) {
		return false
	}
	if item.Sequence < o.MinSequence {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachProfileQuery) Apply(items []*OutreachProfile) []*OutreachProfile {
	matched := collections.Filter(items, func(candidate *OutreachProfile) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachProfiles(store OutreachProfileStore, query *OutreachProfileQuery) []*OutreachProfile {
	return query.Apply(store.List())
}

// OutreachProfileAdjuster is one step of the outreach profile calculation.
type OutreachProfileAdjuster interface {
	Describe() string
	Adjust(item *OutreachProfile, value float64) float64
}

type MinimumOutreachProfileAdjuster struct {
	Minimum float64
}

var _ OutreachProfileAdjuster = (*MinimumOutreachProfileAdjuster)(nil)

func (m *MinimumOutreachProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachProfileAdjuster) Adjust(item *OutreachProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOutreachProfileAdjuster struct {
	Step float64
}

var _ OutreachProfileAdjuster = (*RoundingOutreachProfileAdjuster)(nil)

func (r *RoundingOutreachProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachProfileAdjuster) Adjust(item *OutreachProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitOutreachProfileAdjuster struct {
	Factors map[string]float64
}

var _ OutreachProfileAdjuster = (*UnitOutreachProfileAdjuster)(nil)

func (u *UnitOutreachProfileAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitOutreachProfileAdjuster) Adjust(item *OutreachProfile, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OutreachProfileEngine runs the outreach profile steps in order and keeps a trace of each.
type OutreachProfileEngine struct {
	Steps   []OutreachProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachProfileEngine) Price(item *OutreachProfile) float64 {
	current := item.EffectiveLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachProfileEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachProfileEngine) EvaluateAll(items []*OutreachProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachProfileEngine() *OutreachProfileEngine {
	return &OutreachProfileEngine{
		Steps: []OutreachProfileAdjuster{
			&MinimumOutreachProfileAdjuster{Minimum: 13.2},
			&RoundingOutreachProfileAdjuster{Step: 0.1},
			&UnitOutreachProfileAdjuster{
				Factors: map[string]float64{"central": 0.73, "retail": 1.11, "north": 1.33},
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 58953.5,
	}
}

// OutreachProfileView how screens and exports show a outreach profile.
type OutreachProfileView struct {
	Code           string
	TitleText      string
	Unit           string
	LabelText      string
	Ceiling        string
	WindowDaysText string
	Archived       string
	SequenceText   string
	StatusLabel    string
}

func ToOutreachProfileView(item *OutreachProfile) *OutreachProfileView {
	return &OutreachProfileView{
		Code:           item.Code,
		TitleText:      item.Title,
		Unit:           text.Truncate(item.Unit, 40),
		LabelText:      item.Label,
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Archived:       fmt.Sprintf("%v", item.Archived),
		SequenceText:   strconv.Itoa(item.Sequence),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachProfileViews(items []*OutreachProfile) []*OutreachProfileView {
	views := []*OutreachProfileView{}
	for _, item := range items {
		views = append(views, ToOutreachProfileView(item))
	}
	return views
}

func SumOutreachProfileView(view *OutreachProfileView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedCeiling + float64(parsedWindowDays) + float64(parsedSequence), nil
}

// OutreachProfileReport totals of outreach profiles by unit.
type OutreachProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachProfileReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachProfileReport(title string, items []*OutreachProfile, clockValue clock.Clock) *OutreachProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &OutreachProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeOutreachProfile runs the default retry policy against a probe that succeeds late.
func ProbeOutreachProfile() int {
	policy := retry.DefaultPolicy("outreach-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OutreachProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
