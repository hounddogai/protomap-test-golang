package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeProfileStatus where a dispute profile is in its life cycle.
type DisputeProfileStatus string

const (
	DisputeProfileStatusIdle     DisputeProfileStatus = "idle"
	DisputeProfileStatusWarming  DisputeProfileStatus = "warming"
	DisputeProfileStatusReady    DisputeProfileStatus = "ready"
	DisputeProfileStatusDraining DisputeProfileStatus = "draining"
	DisputeProfileStatusStopped  DisputeProfileStatus = "stopped"
)

// DisputeProfile is a dispute profile as the dispute team keeps it.
type DisputeProfile struct {
	Code       string
	Title      string
	Source     string
	WindowDays int
	OwnerID    string
	Summary    string
	Country    string
	Status     DisputeProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeProfile) IsTerminal() bool {
	switch d.Status {
	case DisputeProfileStatusStopped:
		return true
	}
	return false
}

func (d *DisputeProfile) CanMoveTo(next DisputeProfileStatus) bool {
	switch d.Status {
	case DisputeProfileStatusIdle:
		switch next {
		case DisputeProfileStatusWarming, DisputeProfileStatusStopped:
			return true
		}
		return false
	case DisputeProfileStatusWarming:
		switch next {
		case DisputeProfileStatusReady, DisputeProfileStatusStopped:
			return true
		}
		return false
	case DisputeProfileStatusReady:
		switch next {
		case DisputeProfileStatusDraining, DisputeProfileStatusStopped:
			return true
		}
		return false
	case DisputeProfileStatusDraining:
		return next == DisputeProfileStatusStopped
	}
	return false
}

func (d *DisputeProfile) MoveTo(next DisputeProfileStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute profile %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeProfile) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DisputeProfile) MeasuredValue() float64 {
	return float64(d.WindowDays)
}

func (d *DisputeProfile) Copy() *DisputeProfile {
	return &DisputeProfile{
		Code:       d.Code,
		Title:      d.Title,
		Source:     d.Source,
		WindowDays: d.WindowDays,
		OwnerID:    d.OwnerID,
		Summary:    d.Summary,
		Country:    d.Country,
		Status:     d.Status,
	}
}

func (d *DisputeProfile) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDisputeProfile starts a dispute profile in status idle.
func NewDisputeProfile(code string, title string) *DisputeProfile {
	return &DisputeProfile{
		Code:       code,
		Title:      title,
		Source:     "",
		WindowDays: 0,
		OwnerID:    "",
		Summary:    "",
		Country:    "",
		Status:     DisputeProfileStatusIdle,
	}
}

// DisputeProfileRule is a rule a dispute profile must pass. Check returns its problems, or none.
type DisputeProfileRule interface {
	Check(item *DisputeProfile) []string
}

type DisputeProfileRequiredOwnerIDRule struct {
	Message string
}

var _ DisputeProfileRule = (*DisputeProfileRequiredOwnerIDRule)(nil)

func (d *DisputeProfileRequiredOwnerIDRule) Check(item *DisputeProfile) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeProfileRequiredTitleRule struct {
	Message string
}

var _ DisputeProfileRule = (*DisputeProfileRequiredTitleRule)(nil)

func (d *DisputeProfileRequiredTitleRule) Check(item *DisputeProfile) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeProfileRequiredSourceRule struct {
	Message string
}

var _ DisputeProfileRule = (*DisputeProfileRequiredSourceRule)(nil)

func (d *DisputeProfileRequiredSourceRule) Check(item *DisputeProfile) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeProfileAllowedSourceRule struct {
	Allowed []string
}

var _ DisputeProfileRule = (*DisputeProfileAllowedSourceRule)(nil)

func (d *DisputeProfileAllowedSourceRule) Check(item *DisputeProfile) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is duplicated", item.Source)}
	}
	return []string{}
}

// DisputeProfileValidator runs every rule of a dispute profile.
type DisputeProfileValidator struct {
	Rules []DisputeProfileRule
}

func (d *DisputeProfileValidator) Validate(item *DisputeProfile) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeProfileValidator) RequireValid(item *DisputeProfile) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeProfileValidator) ValidateAll(items []*DisputeProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeProfileValidator() *DisputeProfileValidator {
	return &DisputeProfileValidator{
		Rules: []DisputeProfileRule{
			&DisputeProfileRequiredOwnerIDRule{Message: "dispute profile needs an entry"},
			&DisputeProfileRequiredTitleRule{Message: "dispute profile needs a value"},
			&DisputeProfileRequiredSourceRule{Message: "dispute profile needs an entry"},
			&DisputeProfileAllowedSourceRule{Allowed: []string{"seasonal", "tiered", "strict"}},
		},
	}
}

// DisputeProfileStore keeps dispute profiles by code.
type DisputeProfileStore interface {
	Find(code string) (*DisputeProfile, bool)
	Save(item *DisputeProfile)
	Remove(code string) bool
	List() []*DisputeProfile
}

// MemoryDisputeProfileStore keeps records in memory, in the order they were first saved.
type MemoryDisputeProfileStore struct {
	Items map[string]*DisputeProfile
	Order []string
}

var _ DisputeProfileStore = (*MemoryDisputeProfileStore)(nil)

func (m *MemoryDisputeProfileStore) Find(code string) (*DisputeProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeProfileStore) Save(item *DisputeProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeProfileStore) Remove(code string) bool {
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

func (m *MemoryDisputeProfileStore) List() []*DisputeProfile {
	out := []*DisputeProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeProfileStore() DisputeProfileStore {
	return &MemoryDisputeProfileStore{Items: map[string]*DisputeProfile{}, Order: []string{}}
}

// CachedDisputeProfileStore serves reads from a short-lived cache in front of another store.
type CachedDisputeProfileStore struct {
	Inner  DisputeProfileStore
	Cache  *cache.TTLCache[*DisputeProfile]
	Hits   int
	Misses int
}

var _ DisputeProfileStore = (*CachedDisputeProfileStore)(nil)

func (c *CachedDisputeProfileStore) Find(code string) (*DisputeProfile, bool) {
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

func (c *CachedDisputeProfileStore) Save(item *DisputeProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeProfileStore) List() []*DisputeProfile {
	return c.Inner.List()
}

func NewCachedDisputeProfileStore(inner DisputeProfileStore, ttl int, clockValue clock.Clock) DisputeProfileStore {
	return &CachedDisputeProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeProfileQuery selects dispute profiles. Empty fields match all.
type DisputeProfileQuery struct {
	Source        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DisputeProfileQuery) Matches(item *DisputeProfile) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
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

func (d *DisputeProfileQuery) Apply(items []*DisputeProfile) []*DisputeProfile {
	matched := collections.Filter(items, func(candidate *DisputeProfile) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeProfiles(store DisputeProfileStore, query *DisputeProfileQuery) []*DisputeProfile {
	return query.Apply(store.List())
}

// DisputeProfileAdjuster is one step of the dispute profile calculation.
type DisputeProfileAdjuster interface {
	Describe() string
	Adjust(item *DisputeProfile, value float64) float64
}

type RoundingDisputeProfileAdjuster struct {
	Step float64
}

var _ DisputeProfileAdjuster = (*RoundingDisputeProfileAdjuster)(nil)

func (r *RoundingDisputeProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeProfileAdjuster) Adjust(item *DisputeProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDisputeProfileAdjuster struct {
	Cap float64
}

var _ DisputeProfileAdjuster = (*CapDisputeProfileAdjuster)(nil)

func (c *CapDisputeProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeProfileAdjuster) Adjust(item *DisputeProfile, value float64) float64 {
	return min(value, c.Cap)
}

type SourceDisputeProfileAdjuster struct {
	Factors map[string]float64
}

var _ DisputeProfileAdjuster = (*SourceDisputeProfileAdjuster)(nil)

func (s *SourceDisputeProfileAdjuster) Describe() string {
	return "by source"
}

func (s *SourceDisputeProfileAdjuster) Adjust(item *DisputeProfile, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDisputeProfileAdjuster struct {
	Percent float64
}

var _ DisputeProfileAdjuster = (*PercentDisputeProfileAdjuster)(nil)

func (p *PercentDisputeProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeProfileAdjuster) Adjust(item *DisputeProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DisputeProfileWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ DisputeProfileAdjuster = (*DisputeProfileWindowDaysOffsetAdjuster)(nil)

func (d *DisputeProfileWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", d.Weight)
}

func (d *DisputeProfileWindowDaysOffsetAdjuster) Adjust(item *DisputeProfile, value float64) float64 {
	return value + float64(item.WindowDays)*d.Weight
}

// DisputeProfileEngine runs the dispute profile steps in order and keeps a trace of each.
type DisputeProfileEngine struct {
	Steps   []DisputeProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeProfileEngine) Run(item *DisputeProfile) float64 {
	current := item.MeasuredValue()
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

func (d *DisputeProfileEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeProfileEngine) EvaluateAll(items []*DisputeProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDisputeProfileEngine() *DisputeProfileEngine {
	return &DisputeProfileEngine{
		Steps: []DisputeProfileAdjuster{
			&RoundingDisputeProfileAdjuster{Step: 0.25},
			&CapDisputeProfileAdjuster{Cap: 33985.0},
			&SourceDisputeProfileAdjuster{Factors: map[string]float64{"west": 0.76, "retail": 1.06}},
			&PercentDisputeProfileAdjuster{Percent: -2.0},
			&DisputeProfileWindowDaysOffsetAdjuster{Weight: 0.73},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 91258.1,
	}
}

// DisputeProfileView how screens and exports show a dispute profile.
type DisputeProfileView struct {
	Code        string
	TitleText   string
	SourceText  string
	WindowDays  string
	OwnerID     string
	SummaryText string
	Country     string
	StatusLabel string
}

func ToDisputeProfileView(item *DisputeProfile) *DisputeProfileView {
	return &DisputeProfileView{
		Code:        item.Code,
		TitleText:   item.Title,
		SourceText:  item.Source,
		WindowDays:  strconv.Itoa(item.WindowDays),
		OwnerID:     item.OwnerID,
		SummaryText: text.Truncate(item.Summary, 64),
		Country:     text.Truncate(item.Country, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeProfileViews(items []*DisputeProfile) []*DisputeProfileView {
	views := []*DisputeProfileView{}
	for _, item := range items {
		views = append(views, ToDisputeProfileView(item))
	}
	return views
}

func SumDisputeProfileView(view *DisputeProfileView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// DisputeProfileReport totals of dispute profiles by source.
type DisputeProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeProfileReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"source", "count", "total", "share"})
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

func BuildDisputeProfileReport(title string, items []*DisputeProfile, clockValue clock.Clock) *DisputeProfileReport {
	groups := collections.GroupBy(items, func(entry *DisputeProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeProfile) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeDisputeProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDisputeProfile names the band a dispute profile score falls in.
func ClassifyDisputeProfile(score float64) string {
	if score < 16.1 {
		return "high"
	}
	if score < 56.6 {
		return "elevated"
	}
	if score < 74.3 {
		return "watch"
	}
	return "critical"
}
