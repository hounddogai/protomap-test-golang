// Package checkpoint holds the appointment checkpoint records of clienteling's appointment work, and the
// rules, stores, and calculations around them.
package checkpoint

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

// AppointmentCheckpointStatus where a appointment checkpoint is in its life cycle.
type AppointmentCheckpointStatus string

const (
	AppointmentCheckpointStatusRequested AppointmentCheckpointStatus = "requested"
	AppointmentCheckpointStatusGranted   AppointmentCheckpointStatus = "granted"
	AppointmentCheckpointStatusRevoked   AppointmentCheckpointStatus = "revoked"
	AppointmentCheckpointStatusExpired   AppointmentCheckpointStatus = "expired"
)

// AppointmentCheckpoint is the record of a appointment checkpoint and its current status.
type AppointmentCheckpoint struct {
	Code       string
	Label      string
	Ratio      float64
	Phone      string
	Notes      string
	MarginRate float64
	Status     AppointmentCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentCheckpoint) IsTerminal() bool {
	switch a.Status {
	case AppointmentCheckpointStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentCheckpoint) CanMoveTo(next AppointmentCheckpointStatus) bool {
	switch a.Status {
	case AppointmentCheckpointStatusRequested:
		switch next {
		case AppointmentCheckpointStatusGranted:
			return true
		}
		return false
	case AppointmentCheckpointStatusGranted:
		switch next {
		case AppointmentCheckpointStatusRevoked, AppointmentCheckpointStatusExpired:
			return true
		}
		return false
	case AppointmentCheckpointStatusRevoked:
		return next == AppointmentCheckpointStatusExpired
	}
	return false
}

func (a *AppointmentCheckpoint) MoveTo(next AppointmentCheckpointStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment checkpoint %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AppointmentCheckpoint) NetVolume() float64 {
	return math.Round(a.MarginRate*a.Ratio*100) / 100
}

func (a *AppointmentCheckpoint) Copy() *AppointmentCheckpoint {
	return &AppointmentCheckpoint{
		Code:       a.Code,
		Label:      a.Label,
		Ratio:      a.Ratio,
		Phone:      a.Phone,
		Notes:      a.Notes,
		MarginRate: a.MarginRate,
		Status:     a.Status,
	}
}

func (a *AppointmentCheckpoint) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentCheckpoint starts a appointment checkpoint in status requested.
func NewAppointmentCheckpoint(code string, label string) *AppointmentCheckpoint {
	return &AppointmentCheckpoint{
		Code:       code,
		Label:      label,
		Ratio:      0.0,
		Phone:      "",
		Notes:      "",
		MarginRate: 0.0,
		Status:     AppointmentCheckpointStatusRequested,
	}
}

// AppointmentCheckpointRule is a rule a appointment checkpoint must pass. Check returns its problems, or
// none.
type AppointmentCheckpointRule interface {
	Check(item *AppointmentCheckpoint) []string
}

type AppointmentCheckpointMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentCheckpointRule = (*AppointmentCheckpointMarginRateRangeRule)(nil)

func (a *AppointmentCheckpointMarginRateRangeRule) Check(item *AppointmentCheckpoint) []string {
	value := item.MarginRate
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentCheckpointRatioRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentCheckpointRule = (*AppointmentCheckpointRatioRangeRule)(nil)

func (a *AppointmentCheckpointRatioRangeRule) Check(item *AppointmentCheckpoint) []string {
	value := item.Ratio
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentCheckpointCodePrefixRule struct {
	Prefix string
}

var _ AppointmentCheckpointRule = (*AppointmentCheckpointCodePrefixRule)(nil)

func (a *AppointmentCheckpointCodePrefixRule) Check(item *AppointmentCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AppointmentCheckpointValidator runs every rule of a appointment checkpoint.
type AppointmentCheckpointValidator struct {
	Rules []AppointmentCheckpointRule
}

func (a *AppointmentCheckpointValidator) Validate(item *AppointmentCheckpoint) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentCheckpointValidator) RequireValid(item *AppointmentCheckpoint) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentCheckpointValidator) ValidateAll(items []*AppointmentCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentCheckpointValidator() *AppointmentCheckpointValidator {
	return &AppointmentCheckpointValidator{
		Rules: []AppointmentCheckpointRule{
			&AppointmentCheckpointMarginRateRangeRule{Min: 0.9, Max: 4054.6},
			&AppointmentCheckpointRatioRangeRule{Min: 1.1, Max: 3470.4},
			&AppointmentCheckpointCodePrefixRule{Prefix: "REF"},
		},
	}
}

// AppointmentCheckpointStore keeps appointment checkpoints by code.
type AppointmentCheckpointStore interface {
	Find(code string) (*AppointmentCheckpoint, bool)
	Save(item *AppointmentCheckpoint)
	Remove(code string) bool
	List() []*AppointmentCheckpoint
}

// MemoryAppointmentCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentCheckpointStore struct {
	Items map[string]*AppointmentCheckpoint
	Order []string
}

var _ AppointmentCheckpointStore = (*MemoryAppointmentCheckpointStore)(nil)

func (m *MemoryAppointmentCheckpointStore) Find(code string) (*AppointmentCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentCheckpointStore) Save(item *AppointmentCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentCheckpointStore) Remove(code string) bool {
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

func (m *MemoryAppointmentCheckpointStore) List() []*AppointmentCheckpoint {
	out := []*AppointmentCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentCheckpointStore() AppointmentCheckpointStore {
	return &MemoryAppointmentCheckpointStore{Items: map[string]*AppointmentCheckpoint{}, Order: []string{}}
}

// CachedAppointmentCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentCheckpointStore struct {
	Inner  AppointmentCheckpointStore
	Cache  *cache.TTLCache[*AppointmentCheckpoint]
	Hits   int
	Misses int
}

var _ AppointmentCheckpointStore = (*CachedAppointmentCheckpointStore)(nil)

func (c *CachedAppointmentCheckpointStore) Find(code string) (*AppointmentCheckpoint, bool) {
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

func (c *CachedAppointmentCheckpointStore) Save(item *AppointmentCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentCheckpointStore) List() []*AppointmentCheckpoint {
	return c.Inner.List()
}

func NewCachedAppointmentCheckpointStore(inner AppointmentCheckpointStore, ttl int, clockValue clock.Clock) AppointmentCheckpointStore {
	return &CachedAppointmentCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentCheckpointQuery selects appointment checkpoints. Empty fields match all.
type AppointmentCheckpointQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (a *AppointmentCheckpointQuery) Matches(item *AppointmentCheckpoint) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.MarginRate < a.MinMarginRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentCheckpointQuery) Apply(items []*AppointmentCheckpoint) []*AppointmentCheckpoint {
	matched := collections.Filter(items, func(candidate *AppointmentCheckpoint) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentCheckpoints(store AppointmentCheckpointStore, query *AppointmentCheckpointQuery) []*AppointmentCheckpoint {
	return query.Apply(store.List())
}

// AppointmentCheckpointAdjuster is one step of the appointment checkpoint calculation.
type AppointmentCheckpointAdjuster interface {
	Describe() string
	Adjust(item *AppointmentCheckpoint, value float64) float64
}

type FlaggedAppointmentCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentCheckpointAdjuster = (*FlaggedAppointmentCheckpointAdjuster)(nil)

func (f *FlaggedAppointmentCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentCheckpointAdjuster) Adjust(item *AppointmentCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentAppointmentCheckpointAdjuster struct {
	Percent float64
}

var _ AppointmentCheckpointAdjuster = (*PercentAppointmentCheckpointAdjuster)(nil)

func (p *PercentAppointmentCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentCheckpointAdjuster) Adjust(item *AppointmentCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelAppointmentCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentCheckpointAdjuster = (*LabelAppointmentCheckpointAdjuster)(nil)

func (l *LabelAppointmentCheckpointAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAppointmentCheckpointAdjuster) Adjust(item *AppointmentCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AppointmentCheckpointEngine runs the appointment checkpoint steps in order and keeps a trace of each.
type AppointmentCheckpointEngine struct {
	Steps   []AppointmentCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentCheckpointEngine) Price(item *AppointmentCheckpoint) float64 {
	current := item.NetVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentCheckpointEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentCheckpointEngine) EvaluateAll(items []*AppointmentCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentCheckpointEngine(flagsValue *flags.Registry) *AppointmentCheckpointEngine {
	return &AppointmentCheckpointEngine{
		Steps: []AppointmentCheckpointAdjuster{
			&FlaggedAppointmentCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-checkpoint-primary",
				Percent: 2.7,
			},
			&PercentAppointmentCheckpointAdjuster{Percent: -15.1},
			&LabelAppointmentCheckpointAdjuster{Factors: map[string]float64{"central": 0.85, "west": 0.74}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 77187.9,
	}
}

// AppointmentCheckpointView how screens and exports show a appointment checkpoint.
type AppointmentCheckpointView struct {
	Code        string
	LabelText   string
	Ratio       string
	Phone       string
	Notes       string
	MarginRate  string
	StatusLabel string
}

func ToAppointmentCheckpointView(item *AppointmentCheckpoint) *AppointmentCheckpointView {
	return &AppointmentCheckpointView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 120),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Phone:       item.Phone,
		Notes:       text.Truncate(item.Notes, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentCheckpointViews(items []*AppointmentCheckpoint) []*AppointmentCheckpointView {
	views := []*AppointmentCheckpointView{}
	for _, item := range items {
		views = append(views, ToAppointmentCheckpointView(item))
	}
	return views
}

func SumAppointmentCheckpointView(view *AppointmentCheckpointView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedRatio + parsedMarginRate, nil
}

// AppointmentCheckpointReport totals of appointment checkpoints by label.
type AppointmentCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentCheckpointReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentCheckpointReport(title string, items []*AppointmentCheckpoint, clockValue clock.Clock) *AppointmentCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &AppointmentCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeAppointmentCheckpointCode puts a appointment checkpoint code in its canonical AC- form.
func NormalizeAppointmentCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AC-") {
		return clean
	}
	return fmt.Sprintf("AC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAppointmentCheckpoint names the band a appointment checkpoint score falls in.
func ClassifyAppointmentCheckpoint(score float64) string {
	if score < 57.8 {
		return "medium"
	}
	if score < 62.9 {
		return "high"
	}
	if score < 75.9 {
		return "elevated"
	}
	return "low"
}

func AppointmentCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
