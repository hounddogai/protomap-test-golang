// Package segment holds the churn segment records of insights's churn work, and the rules, stores, and
// calculations around them.
package segment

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

// ChurnSegmentStatus where a churn segment is in its life cycle.
type ChurnSegmentStatus string

const (
	ChurnSegmentStatusRequested ChurnSegmentStatus = "requested"
	ChurnSegmentStatusGranted   ChurnSegmentStatus = "granted"
	ChurnSegmentStatusRevoked   ChurnSegmentStatus = "revoked"
	ChurnSegmentStatusExpired   ChurnSegmentStatus = "expired"
)

// ChurnSegment is the record of a churn segment and its current status.
type ChurnSegment struct {
	Code       string
	Label      string
	Timezone   string
	UpdatedAt  int
	WindowDays int
	Version    int
	Status     ChurnSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnSegment) IsTerminal() bool {
	switch c.Status {
	case ChurnSegmentStatusExpired:
		return true
	}
	return false
}

func (c *ChurnSegment) CanMoveTo(next ChurnSegmentStatus) bool {
	switch c.Status {
	case ChurnSegmentStatusRequested:
		return next == ChurnSegmentStatusGranted || next == ChurnSegmentStatusRevoked
	case ChurnSegmentStatusGranted:
		switch next {
		case ChurnSegmentStatusRevoked:
			return true
		}
		return false
	case ChurnSegmentStatusRevoked:
		return next == ChurnSegmentStatusExpired
	}
	return false
}

func (c *ChurnSegment) MoveTo(next ChurnSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *ChurnSegment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChurnSegment) ProjectedExposure() float64 {
	return math.Round((float64(c.WindowDays)-float64(c.Version))*100) / 100
}

func (c *ChurnSegment) Copy() *ChurnSegment {
	return &ChurnSegment{
		Code:       c.Code,
		Label:      c.Label,
		Timezone:   c.Timezone,
		UpdatedAt:  c.UpdatedAt,
		WindowDays: c.WindowDays,
		Version:    c.Version,
		Status:     c.Status,
	}
}

func (c *ChurnSegment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChurnSegment starts a churn segment in status requested.
func NewChurnSegment(code string, label string) *ChurnSegment {
	return &ChurnSegment{
		Code:       code,
		Label:      label,
		Timezone:   "",
		UpdatedAt:  0,
		WindowDays: 0,
		Version:    0,
		Status:     ChurnSegmentStatusRequested,
	}
}

// ChurnSegmentRule is a rule a churn segment must pass. Check returns its problems, or none.
type ChurnSegmentRule interface {
	Check(item *ChurnSegment) []string
}

type ChurnSegmentAllowedLabelRule struct {
	Allowed []string
}

var _ ChurnSegmentRule = (*ChurnSegmentAllowedLabelRule)(nil)

func (c *ChurnSegmentAllowedLabelRule) Check(item *ChurnSegment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type ChurnSegmentTimezoneLengthRule struct {
	MaxLength int
}

var _ ChurnSegmentRule = (*ChurnSegmentTimezoneLengthRule)(nil)

func (c *ChurnSegmentTimezoneLengthRule) Check(item *ChurnSegment) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnSegmentWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ChurnSegmentRule = (*ChurnSegmentWindowDaysRangeRule)(nil)

func (c *ChurnSegmentWindowDaysRangeRule) Check(item *ChurnSegment) []string {
	value := item.WindowDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnSegmentRequiredLabelRule struct {
	Message string
}

var _ ChurnSegmentRule = (*ChurnSegmentRequiredLabelRule)(nil)

func (c *ChurnSegmentRequiredLabelRule) Check(item *ChurnSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnSegmentRequiredCodeRule struct {
	Message string
}

var _ ChurnSegmentRule = (*ChurnSegmentRequiredCodeRule)(nil)

func (c *ChurnSegmentRequiredCodeRule) Check(item *ChurnSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnSegmentCodePrefixRule struct {
	Prefix string
}

var _ ChurnSegmentRule = (*ChurnSegmentCodePrefixRule)(nil)

func (c *ChurnSegmentCodePrefixRule) Check(item *ChurnSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChurnSegmentValidator runs every rule of a churn segment.
type ChurnSegmentValidator struct {
	Rules []ChurnSegmentRule
}

func (c *ChurnSegmentValidator) Validate(item *ChurnSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnSegmentValidator) RequireValid(item *ChurnSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnSegmentValidator) ValidateAll(items []*ChurnSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnSegmentValidator() *ChurnSegmentValidator {
	return &ChurnSegmentValidator{
		Rules: []ChurnSegmentRule{
			&ChurnSegmentAllowedLabelRule{Allowed: []string{"batched", "regional", "fallback"}},
			&ChurnSegmentTimezoneLengthRule{MaxLength: 1000},
			&ChurnSegmentWindowDaysRangeRule{Min: 32, Max: 3600},
			&ChurnSegmentRequiredLabelRule{Message: "churn segment needs this field"},
			&ChurnSegmentRequiredCodeRule{Message: "churn segment needs a value"},
			&ChurnSegmentCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ChurnSegmentStore keeps churn segments by code.
type ChurnSegmentStore interface {
	Find(code string) (*ChurnSegment, bool)
	Save(item *ChurnSegment)
	Remove(code string) bool
	List() []*ChurnSegment
}

// MemoryChurnSegmentStore keeps records in memory, in the order they were first saved.
type MemoryChurnSegmentStore struct {
	Items map[string]*ChurnSegment
	Order []string
}

var _ ChurnSegmentStore = (*MemoryChurnSegmentStore)(nil)

func (m *MemoryChurnSegmentStore) Find(code string) (*ChurnSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnSegmentStore) Save(item *ChurnSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnSegmentStore) Remove(code string) bool {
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

func (m *MemoryChurnSegmentStore) List() []*ChurnSegment {
	out := []*ChurnSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnSegmentStore() ChurnSegmentStore {
	return &MemoryChurnSegmentStore{Items: map[string]*ChurnSegment{}, Order: []string{}}
}

// CachedChurnSegmentStore serves reads from a short-lived cache in front of another store.
type CachedChurnSegmentStore struct {
	Inner  ChurnSegmentStore
	Cache  *cache.TTLCache[*ChurnSegment]
	Hits   int
	Misses int
}

var _ ChurnSegmentStore = (*CachedChurnSegmentStore)(nil)

func (c *CachedChurnSegmentStore) Find(code string) (*ChurnSegment, bool) {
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

func (c *CachedChurnSegmentStore) Save(item *ChurnSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnSegmentStore) List() []*ChurnSegment {
	return c.Inner.List()
}

func NewCachedChurnSegmentStore(inner ChurnSegmentStore, ttl int, clockValue clock.Clock) ChurnSegmentStore {
	return &CachedChurnSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnSegmentQuery selects churn segments. Empty fields match all.
type ChurnSegmentQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnSegmentQuery) Matches(item *ChurnSegment) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnSegmentQuery) Apply(items []*ChurnSegment) []*ChurnSegment {
	matched := collections.Filter(items, func(candidate *ChurnSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnSegments(store ChurnSegmentStore, query *ChurnSegmentQuery) []*ChurnSegment {
	return query.Apply(store.List())
}

// ChurnSegmentModifier is one step of the churn segment calculation.
type ChurnSegmentModifier interface {
	Describe() string
	Adjust(item *ChurnSegment, value float64) float64
}

type FlaggedChurnSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnSegmentModifier = (*FlaggedChurnSegmentAdjuster)(nil)

func (f *FlaggedChurnSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnSegmentAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChurnSegmentAdjuster struct {
	Step float64
}

var _ ChurnSegmentModifier = (*RoundingChurnSegmentAdjuster)(nil)

func (r *RoundingChurnSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnSegmentAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentChurnSegmentAdjuster struct {
	Percent float64
}

var _ ChurnSegmentModifier = (*PercentChurnSegmentAdjuster)(nil)

func (p *PercentChurnSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnSegmentAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChurnSegmentUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ChurnSegmentModifier = (*ChurnSegmentUpdatedAtOffsetAdjuster)(nil)

func (c *ChurnSegmentUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", c.Weight)
}

func (c *ChurnSegmentUpdatedAtOffsetAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	return value + float64(item.UpdatedAt)*c.Weight
}

type CapChurnSegmentAdjuster struct {
	Cap float64
}

var _ ChurnSegmentModifier = (*CapChurnSegmentAdjuster)(nil)

func (c *CapChurnSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnSegmentAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChurnSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnSegmentModifier = (*TieredChurnSegmentAdjuster)(nil)

func (tcsa *TieredChurnSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredChurnSegmentAdjuster) Adjust(item *ChurnSegment, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

// ChurnSegmentEngine runs the churn segment steps in order and keeps a trace of each.
type ChurnSegmentEngine struct {
	Steps   []ChurnSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnSegmentEngine) Run(item *ChurnSegment) float64 {
	current := item.ProjectedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnSegmentEngine) EvaluateAll(items []*ChurnSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnSegmentEngine(flagsValue *flags.Registry) *ChurnSegmentEngine {
	return &ChurnSegmentEngine{
		Steps: []ChurnSegmentModifier{
			&FlaggedChurnSegmentAdjuster{Flags: flagsValue, Flag: "churn-segment-lenient", Percent: -8.9},
			&RoundingChurnSegmentAdjuster{Step: 0.5},
			&PercentChurnSegmentAdjuster{Percent: -10.3},
			&ChurnSegmentUpdatedAtOffsetAdjuster{Weight: 1.42},
			&CapChurnSegmentAdjuster{Cap: 33962.0},
			&TieredChurnSegmentAdjuster{
				Bounds: []float64{2547.0, 3226.0, 7365.0, 7642.0},
				Rates:  []float64{1.04, 1.09, 1.01, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 59305.5,
	}
}

// ChurnSegmentView how screens and exports show a churn segment.
type ChurnSegmentView struct {
	Code          string
	Label         string
	TimezoneText  string
	UpdatedAtText string
	WindowDays    string
	Version       string
	StatusLabel   string
}

func ToChurnSegmentView(item *ChurnSegment) *ChurnSegmentView {
	return &ChurnSegmentView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		TimezoneText:  text.Truncate(item.Timezone, 80),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Version:       strconv.Itoa(item.Version),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChurnSegmentViews(items []*ChurnSegment) []*ChurnSegmentView {
	views := []*ChurnSegmentView{}
	for _, item := range items {
		views = append(views, ToChurnSegmentView(item))
	}
	return views
}

func SumChurnSegmentView(view *ChurnSegmentView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedWindowDays) + float64(parsedVersion), nil
}

// ChurnSegmentReport totals of churn segments by label.
type ChurnSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnSegmentReport(title string, items []*ChurnSegment, clockValue clock.Clock) *ChurnSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &ChurnSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChurnSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChurnSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyChurnSegment names the band a churn segment score falls in.
func ClassifyChurnSegment(score float64) string {
	if score < 1.6 {
		return "critical"
	}
	if score < 46.3 {
		return "watch"
	}
	if score < 57.1 {
		return "high"
	}
	if score < 91.9 {
		return "ok"
	}
	return "low"
}

// NormalizeChurnSegmentCode puts a churn segment code in its canonical CS- form.
func NormalizeChurnSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}
