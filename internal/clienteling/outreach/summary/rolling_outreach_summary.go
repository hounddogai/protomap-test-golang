// Package summary holds the rolling outreach summary records of clienteling's outreach work, and the rules,
// stores, and calculations around them.
package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingOutreachSummaryStatus where a rolling outreach summary is in its life cycle.
type RollingOutreachSummaryStatus string

const (
	RollingOutreachSummaryStatusNew     RollingOutreachSummaryStatus = "new"
	RollingOutreachSummaryStatusQueued  RollingOutreachSummaryStatus = "queued"
	RollingOutreachSummaryStatusRunning RollingOutreachSummaryStatus = "running"
	RollingOutreachSummaryStatusDone    RollingOutreachSummaryStatus = "done"
	RollingOutreachSummaryStatusFailed  RollingOutreachSummaryStatus = "failed"
)

// RollingOutreachSummary is a rolling outreach summary. Its code is unique within a tenant.
type RollingOutreachSummary struct {
	Code       string
	Label      string
	ExpiresAt  int
	Attributes map[string]string
	Maximum    float64
	Ratio      float64
	Channel    string
	WindowDays int
	Segment    string
	Locale     string
	PromoCode  string
	Status     RollingOutreachSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingOutreachSummary) IsTerminal() bool {
	switch r.Status {
	case RollingOutreachSummaryStatusFailed:
		return true
	}
	return false
}

func (r *RollingOutreachSummary) CanMoveTo(next RollingOutreachSummaryStatus) bool {
	switch r.Status {
	case RollingOutreachSummaryStatusNew:
		switch next {
		case RollingOutreachSummaryStatusDone:
			return true
		}
		return false
	case RollingOutreachSummaryStatusQueued:
		switch next {
		case RollingOutreachSummaryStatusRunning, RollingOutreachSummaryStatusFailed:
			return true
		}
		return false
	case RollingOutreachSummaryStatusRunning:
		switch next {
		case RollingOutreachSummaryStatusDone, RollingOutreachSummaryStatusFailed:
			return true
		}
		return false
	case RollingOutreachSummaryStatusDone:
		switch next {
		case RollingOutreachSummaryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingOutreachSummary) MoveTo(next RollingOutreachSummaryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling outreach summary %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingOutreachSummary) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RollingOutreachSummary) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingOutreachSummary) ProjectedExposure() float64 {
	return math.Round((float64(r.ExpiresAt)+float64(r.WindowDays))*100) / 100
}

func (r *RollingOutreachSummary) Copy() *RollingOutreachSummary {
	return &RollingOutreachSummary{
		Code:       r.Code,
		Label:      r.Label,
		ExpiresAt:  r.ExpiresAt,
		Attributes: r.Attributes,
		Maximum:    r.Maximum,
		Ratio:      r.Ratio,
		Channel:    r.Channel,
		WindowDays: r.WindowDays,
		Segment:    r.Segment,
		Locale:     r.Locale,
		PromoCode:  r.PromoCode,
		Status:     r.Status,
	}
}

func (r *RollingOutreachSummary) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingOutreachSummary starts a rolling outreach summary in status new.
func NewRollingOutreachSummary(code string, label string) *RollingOutreachSummary {
	return &RollingOutreachSummary{
		Code:       code,
		Label:      label,
		ExpiresAt:  0,
		Attributes: map[string]string{},
		Maximum:    0.0,
		Ratio:      0.0,
		Channel:    "",
		WindowDays: 0,
		Segment:    "",
		Locale:     "",
		PromoCode:  "",
		Status:     RollingOutreachSummaryStatusNew,
	}
}

// RollingOutreachSummaryRule is a rule a rolling outreach summary must pass. Check returns its problems, or
// none.
type RollingOutreachSummaryRule interface {
	Check(item *RollingOutreachSummary) []string
}

type RollingOutreachSummaryRatioRangeRule struct {
	Min float64
	Max float64
}

var _ RollingOutreachSummaryRule = (*RollingOutreachSummaryRatioRangeRule)(nil)

func (r *RollingOutreachSummaryRatioRangeRule) Check(item *RollingOutreachSummary) []string {
	value := item.Ratio
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingOutreachSummaryRequiredLabelRule struct {
	Message string
}

var _ RollingOutreachSummaryRule = (*RollingOutreachSummaryRequiredLabelRule)(nil)

func (r *RollingOutreachSummaryRequiredLabelRule) Check(item *RollingOutreachSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingOutreachSummaryMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RollingOutreachSummaryRule = (*RollingOutreachSummaryMaximumRangeRule)(nil)

func (r *RollingOutreachSummaryMaximumRangeRule) Check(item *RollingOutreachSummary) []string {
	value := item.Maximum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, r.Max))
	}
	return problems
}

type RollingOutreachSummaryRequiredChannelRule struct {
	Message string
}

var _ RollingOutreachSummaryRule = (*RollingOutreachSummaryRequiredChannelRule)(nil)

func (r *RollingOutreachSummaryRequiredChannelRule) Check(item *RollingOutreachSummary) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingOutreachSummaryCodePrefixRule struct {
	Prefix string
}

var _ RollingOutreachSummaryRule = (*RollingOutreachSummaryCodePrefixRule)(nil)

func (r *RollingOutreachSummaryCodePrefixRule) Check(item *RollingOutreachSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingOutreachSummaryValidator runs every rule of a rolling outreach summary.
type RollingOutreachSummaryValidator struct {
	Rules []RollingOutreachSummaryRule
}

func (r *RollingOutreachSummaryValidator) Validate(item *RollingOutreachSummary) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingOutreachSummaryValidator) RequireValid(item *RollingOutreachSummary) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingOutreachSummaryValidator) ValidateAll(items []*RollingOutreachSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingOutreachSummaryValidator() *RollingOutreachSummaryValidator {
	return &RollingOutreachSummaryValidator{
		Rules: []RollingOutreachSummaryRule{
			&RollingOutreachSummaryRatioRangeRule{Min: 1.5, Max: 3507.9},
			&RollingOutreachSummaryRequiredLabelRule{Message: "rolling outreach summary needs a value"},
			&RollingOutreachSummaryMaximumRangeRule{Min: 0.4, Max: 1414.0},
			&RollingOutreachSummaryRequiredChannelRule{Message: "rolling outreach summary needs a value"},
			&RollingOutreachSummaryCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RollingOutreachSummaryStore keeps rolling outreach summaries by code.
type RollingOutreachSummaryStore interface {
	Find(code string) (*RollingOutreachSummary, bool)
	Save(item *RollingOutreachSummary)
	Remove(code string) bool
	List() []*RollingOutreachSummary
}

// MemoryRollingOutreachSummaryStore keeps records in memory, in the order they were first saved.
type MemoryRollingOutreachSummaryStore struct {
	Items map[string]*RollingOutreachSummary
	Order []string
}

var _ RollingOutreachSummaryStore = (*MemoryRollingOutreachSummaryStore)(nil)

func (m *MemoryRollingOutreachSummaryStore) Find(code string) (*RollingOutreachSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingOutreachSummaryStore) Save(item *RollingOutreachSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingOutreachSummaryStore) Remove(code string) bool {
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

func (m *MemoryRollingOutreachSummaryStore) List() []*RollingOutreachSummary {
	out := []*RollingOutreachSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingOutreachSummaryStore() RollingOutreachSummaryStore {
	return &MemoryRollingOutreachSummaryStore{Items: map[string]*RollingOutreachSummary{}, Order: []string{}}
}

// CachedRollingOutreachSummaryStore serves reads from a short-lived cache in front of another store.
type CachedRollingOutreachSummaryStore struct {
	Inner  RollingOutreachSummaryStore
	Cache  *cache.TTLCache[*RollingOutreachSummary]
	Hits   int
	Misses int
}

var _ RollingOutreachSummaryStore = (*CachedRollingOutreachSummaryStore)(nil)

func (c *CachedRollingOutreachSummaryStore) Find(code string) (*RollingOutreachSummary, bool) {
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

func (c *CachedRollingOutreachSummaryStore) Save(item *RollingOutreachSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingOutreachSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingOutreachSummaryStore) List() []*RollingOutreachSummary {
	return c.Inner.List()
}

func NewCachedRollingOutreachSummaryStore(inner RollingOutreachSummaryStore, ttl int, clockValue clock.Clock) RollingOutreachSummaryStore {
	return &CachedRollingOutreachSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingOutreachSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingOutreachSummaryQuery selects rolling outreach summaries. Empty fields match all.
type RollingOutreachSummaryQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *RollingOutreachSummaryQuery) Matches(item *RollingOutreachSummary) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingOutreachSummaryQuery) Apply(items []*RollingOutreachSummary) []*RollingOutreachSummary {
	matched := collections.Filter(items, func(candidate *RollingOutreachSummary) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingOutreachSummaries(store RollingOutreachSummaryStore, query *RollingOutreachSummaryQuery) []*RollingOutreachSummary {
	return query.Apply(store.List())
}

// RollingOutreachSummaryModifier is one step of the rolling outreach summary calculation.
type RollingOutreachSummaryModifier interface {
	Describe() string
	Adjust(item *RollingOutreachSummary, value float64) float64
}

type RollingOutreachSummaryMaximumOffsetAdjuster struct {
	Weight float64
}

var _ RollingOutreachSummaryModifier = (*RollingOutreachSummaryMaximumOffsetAdjuster)(nil)

func (r *RollingOutreachSummaryMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", r.Weight)
}

func (r *RollingOutreachSummaryMaximumOffsetAdjuster) Adjust(item *RollingOutreachSummary, value float64) float64 {
	return value + item.Maximum*r.Weight
}

type MinimumRollingOutreachSummaryAdjuster struct {
	Minimum float64
}

var _ RollingOutreachSummaryModifier = (*MinimumRollingOutreachSummaryAdjuster)(nil)

func (m *MinimumRollingOutreachSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingOutreachSummaryAdjuster) Adjust(item *RollingOutreachSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelRollingOutreachSummaryAdjuster struct {
	Factors map[string]float64
}

var _ RollingOutreachSummaryModifier = (*ChannelRollingOutreachSummaryAdjuster)(nil)

func (c *ChannelRollingOutreachSummaryAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelRollingOutreachSummaryAdjuster) Adjust(item *RollingOutreachSummary, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRollingOutreachSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingOutreachSummaryModifier = (*TieredRollingOutreachSummaryAdjuster)(nil)

func (trosa *TieredRollingOutreachSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trosa.Bounds))
}

func (trosa *TieredRollingOutreachSummaryAdjuster) Adjust(item *RollingOutreachSummary, value float64) float64 {
	for index := range len(trosa.Bounds) {
		if value <= trosa.Bounds[index] && index < len(trosa.Rates) {
			return value * trosa.Rates[index]
		}
	}
	return value
}

// RollingOutreachSummaryEngine runs the rolling outreach summary steps in order and keeps a trace of each.
type RollingOutreachSummaryEngine struct {
	Steps   []RollingOutreachSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingOutreachSummaryEngine) Price(item *RollingOutreachSummary) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingOutreachSummaryEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingOutreachSummaryEngine) EvaluateAll(items []*RollingOutreachSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingOutreachSummaryEngine() *RollingOutreachSummaryEngine {
	return &RollingOutreachSummaryEngine{
		Steps: []RollingOutreachSummaryModifier{
			&RollingOutreachSummaryMaximumOffsetAdjuster{Weight: 0.19},
			&MinimumRollingOutreachSummaryAdjuster{Minimum: 10.0},
			&ChannelRollingOutreachSummaryAdjuster{Factors: map[string]float64{"central": 1.35}},
			&TieredRollingOutreachSummaryAdjuster{
				Bounds: []float64{1541.0, 4215.0, 5690.0, 8603.0},
				Rates:  []float64{1.16, 0.85, 1.08, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 78207.7,
	}
}

// RollingOutreachSummaryView how screens and exports show a rolling outreach summary.
type RollingOutreachSummaryView struct {
	Code           string
	Label          string
	ExpiresAt      string
	Maximum        string
	Ratio          string
	Channel        string
	WindowDaysText string
	Segment        string
	LocaleText     string
	PromoCodeText  string
	StatusLabel    string
}

func ToRollingOutreachSummaryView(item *RollingOutreachSummary) *RollingOutreachSummaryView {
	return &RollingOutreachSummaryView{
		Code:           item.Code,
		Label:          item.Label,
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		Maximum:        strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Channel:        item.Channel,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Segment:        item.Segment,
		LocaleText:     item.Locale,
		PromoCodeText:  item.PromoCode,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRollingOutreachSummaryViews(items []*RollingOutreachSummary) []*RollingOutreachSummaryView {
	views := []*RollingOutreachSummaryView{}
	for _, item := range items {
		views = append(views, ToRollingOutreachSummaryView(item))
	}
	return views
}

func SumRollingOutreachSummaryView(view *RollingOutreachSummaryView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedExpiresAt) + parsedMaximum + parsedRatio, nil
}

// RollingOutreachSummaryReport totals of rolling outreach summaries by channel.
type RollingOutreachSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingOutreachSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingOutreachSummaryReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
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

func BuildRollingOutreachSummaryReport(title string, items []*RollingOutreachSummary, clockValue clock.Clock) *RollingOutreachSummaryReport {
	groups := collections.GroupBy(items, func(entry *RollingOutreachSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingOutreachSummary) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingOutreachSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RollingOutreachSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func RollingOutreachSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
