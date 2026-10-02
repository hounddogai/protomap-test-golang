package manifest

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

// CatalogFeedSegmentStatus where a catalog feed segment is in its life cycle.
type CatalogFeedSegmentStatus string

const (
	CatalogFeedSegmentStatusIdle     CatalogFeedSegmentStatus = "idle"
	CatalogFeedSegmentStatusWarming  CatalogFeedSegmentStatus = "warming"
	CatalogFeedSegmentStatusReady    CatalogFeedSegmentStatus = "ready"
	CatalogFeedSegmentStatusDraining CatalogFeedSegmentStatus = "draining"
	CatalogFeedSegmentStatusStopped  CatalogFeedSegmentStatus = "stopped"
)

// CatalogFeedSegment is a catalog feed segment as the catalog feed team keeps it.
type CatalogFeedSegment struct {
	Code       string
	Label      string
	Channel    string
	Priority   int
	CreatedAt  int
	FloorValue float64
	Region     string
	Status     CatalogFeedSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedSegment) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedSegmentStatusStopped:
		return true
	}
	return false
}

func (c *CatalogFeedSegment) CanMoveTo(next CatalogFeedSegmentStatus) bool {
	switch c.Status {
	case CatalogFeedSegmentStatusIdle:
		switch next {
		case CatalogFeedSegmentStatusWarming, CatalogFeedSegmentStatusStopped:
			return true
		}
		return false
	case CatalogFeedSegmentStatusWarming:
		return next == CatalogFeedSegmentStatusDraining || next == CatalogFeedSegmentStatusStopped
	case CatalogFeedSegmentStatusReady:
		switch next {
		case CatalogFeedSegmentStatusDraining, CatalogFeedSegmentStatusStopped:
			return true
		}
		return false
	case CatalogFeedSegmentStatusDraining:
		return next == CatalogFeedSegmentStatusStopped
	}
	return false
}

func (c *CatalogFeedSegment) MoveTo(next CatalogFeedSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedSegment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CatalogFeedSegment) EffectiveExposure() float64 {
	return math.Round(c.FloorValue*float64(c.CreatedAt)*100) / 100
}

func (c *CatalogFeedSegment) Copy() *CatalogFeedSegment {
	return &CatalogFeedSegment{
		Code:       c.Code,
		Label:      c.Label,
		Channel:    c.Channel,
		Priority:   c.Priority,
		CreatedAt:  c.CreatedAt,
		FloorValue: c.FloorValue,
		Region:     c.Region,
		Status:     c.Status,
	}
}

func (c *CatalogFeedSegment) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCatalogFeedSegment starts a catalog feed segment in status idle.
func NewCatalogFeedSegment(code string, label string) *CatalogFeedSegment {
	return &CatalogFeedSegment{
		Code:       code,
		Label:      label,
		Channel:    "",
		Priority:   0,
		CreatedAt:  0,
		FloorValue: 0.0,
		Region:     "",
		Status:     CatalogFeedSegmentStatusIdle,
	}
}

// CatalogFeedSegmentRule is a rule a catalog feed segment must pass. Check returns its problems, or none.
type CatalogFeedSegmentRule interface {
	Check(item *CatalogFeedSegment) []string
}

type CatalogFeedSegmentAllowedRegionRule struct {
	Allowed []string
}

var _ CatalogFeedSegmentRule = (*CatalogFeedSegmentAllowedRegionRule)(nil)

func (c *CatalogFeedSegmentAllowedRegionRule) Check(item *CatalogFeedSegment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is stale", item.Region)}
	}
	return []string{}
}

type CatalogFeedSegmentFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedSegmentRule = (*CatalogFeedSegmentFloorValueRangeRule)(nil)

func (c *CatalogFeedSegmentFloorValueRangeRule) Check(item *CatalogFeedSegment) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedSegmentCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedSegmentRule = (*CatalogFeedSegmentCodePrefixRule)(nil)

func (c *CatalogFeedSegmentCodePrefixRule) Check(item *CatalogFeedSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedSegmentRequiredLabelRule struct {
	Message string
}

var _ CatalogFeedSegmentRule = (*CatalogFeedSegmentRequiredLabelRule)(nil)

func (c *CatalogFeedSegmentRequiredLabelRule) Check(item *CatalogFeedSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedSegmentPriorityRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedSegmentRule = (*CatalogFeedSegmentPriorityRangeRule)(nil)

func (c *CatalogFeedSegmentPriorityRangeRule) Check(item *CatalogFeedSegment) []string {
	value := item.Priority
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CatalogFeedSegmentValidator runs every rule of a catalog feed segment.
type CatalogFeedSegmentValidator struct {
	Rules []CatalogFeedSegmentRule
}

func (c *CatalogFeedSegmentValidator) Validate(item *CatalogFeedSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedSegmentValidator) RequireValid(item *CatalogFeedSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedSegmentValidator) ValidateAll(items []*CatalogFeedSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedSegmentValidator() *CatalogFeedSegmentValidator {
	return &CatalogFeedSegmentValidator{
		Rules: []CatalogFeedSegmentRule{
			&CatalogFeedSegmentAllowedRegionRule{Allowed: []string{"adaptive", "strict"}},
			&CatalogFeedSegmentFloorValueRangeRule{Min: 3.0, Max: 3175.2},
			&CatalogFeedSegmentCodePrefixRule{Prefix: "Q"},
			&CatalogFeedSegmentRequiredLabelRule{Message: "catalog feed segment needs a value"},
			&CatalogFeedSegmentPriorityRangeRule{Min: 32, Max: 80},
		},
	}
}

// CatalogFeedSegmentStore keeps catalog feed segments by code.
type CatalogFeedSegmentStore interface {
	Find(code string) (*CatalogFeedSegment, bool)
	Save(item *CatalogFeedSegment)
	Remove(code string) bool
	List() []*CatalogFeedSegment
}

// MemoryCatalogFeedSegmentStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedSegmentStore struct {
	Items map[string]*CatalogFeedSegment
	Order []string
}

var _ CatalogFeedSegmentStore = (*MemoryCatalogFeedSegmentStore)(nil)

func (m *MemoryCatalogFeedSegmentStore) Find(code string) (*CatalogFeedSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedSegmentStore) Save(item *CatalogFeedSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedSegmentStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedSegmentStore) List() []*CatalogFeedSegment {
	out := []*CatalogFeedSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedSegmentStore() CatalogFeedSegmentStore {
	return &MemoryCatalogFeedSegmentStore{Items: map[string]*CatalogFeedSegment{}, Order: []string{}}
}

// CachedCatalogFeedSegmentStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedSegmentStore struct {
	Inner  CatalogFeedSegmentStore
	Cache  *cache.TTLCache[*CatalogFeedSegment]
	Hits   int
	Misses int
}

var _ CatalogFeedSegmentStore = (*CachedCatalogFeedSegmentStore)(nil)

func (c *CachedCatalogFeedSegmentStore) Find(code string) (*CatalogFeedSegment, bool) {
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

func (c *CachedCatalogFeedSegmentStore) Save(item *CatalogFeedSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedSegmentStore) List() []*CatalogFeedSegment {
	return c.Inner.List()
}

func NewCachedCatalogFeedSegmentStore(inner CatalogFeedSegmentStore, ttl int, clockValue clock.Clock) CatalogFeedSegmentStore {
	return &CachedCatalogFeedSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedSegmentQuery selects catalog feed segments. Empty fields match all.
type CatalogFeedSegmentQuery struct {
	Channel       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CatalogFeedSegmentQuery) Matches(item *CatalogFeedSegment) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedSegmentQuery) Apply(items []*CatalogFeedSegment) []*CatalogFeedSegment {
	matched := collections.Filter(items, func(candidate *CatalogFeedSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedSegments(store CatalogFeedSegmentStore, query *CatalogFeedSegmentQuery) []*CatalogFeedSegment {
	return query.Apply(store.List())
}

// CatalogFeedSegmentFactor is one step of the catalog feed segment calculation.
type CatalogFeedSegmentFactor interface {
	Describe() string
	Adjust(item *CatalogFeedSegment, value float64) float64
}

type RoundingCatalogFeedSegmentAdjuster struct {
	Step float64
}

var _ CatalogFeedSegmentFactor = (*RoundingCatalogFeedSegmentAdjuster)(nil)

func (r *RoundingCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedSegmentAdjuster) Adjust(item *CatalogFeedSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ChannelCatalogFeedSegmentAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedSegmentFactor = (*ChannelCatalogFeedSegmentAdjuster)(nil)

func (c *ChannelCatalogFeedSegmentAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCatalogFeedSegmentAdjuster) Adjust(item *CatalogFeedSegment, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCatalogFeedSegmentAdjuster struct {
	Cap float64
}

var _ CatalogFeedSegmentFactor = (*CapCatalogFeedSegmentAdjuster)(nil)

func (c *CapCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedSegmentAdjuster) Adjust(item *CatalogFeedSegment, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCatalogFeedSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedSegmentFactor = (*FlaggedCatalogFeedSegmentAdjuster)(nil)

func (f *FlaggedCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedSegmentAdjuster) Adjust(item *CatalogFeedSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CatalogFeedSegmentEngine runs the catalog feed segment steps in order and keeps a trace of each.
type CatalogFeedSegmentEngine struct {
	Steps   []CatalogFeedSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedSegmentEngine) Evaluate(item *CatalogFeedSegment) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedSegmentEngine) EvaluateAll(items []*CatalogFeedSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedSegmentEngine(flagsValue *flags.Registry) *CatalogFeedSegmentEngine {
	return &CatalogFeedSegmentEngine{
		Steps: []CatalogFeedSegmentFactor{
			&RoundingCatalogFeedSegmentAdjuster{Step: 0.05},
			&ChannelCatalogFeedSegmentAdjuster{Factors: map[string]float64{"south": 0.96}},
			&CapCatalogFeedSegmentAdjuster{Cap: 49579.0},
			&FlaggedCatalogFeedSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-segment-default",
				Percent: 5.6,
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 68366.5,
	}
}

// CatalogFeedSegmentView how screens and exports show a catalog feed segment.
type CatalogFeedSegmentView struct {
	Code           string
	Label          string
	Channel        string
	Priority       string
	CreatedAtText  string
	FloorValueText string
	Region         string
	StatusLabel    string
}

func ToCatalogFeedSegmentView(item *CatalogFeedSegment) *CatalogFeedSegmentView {
	return &CatalogFeedSegmentView{
		Code:           text.Truncate(item.Code, 64),
		Label:          item.Label,
		Channel:        text.Truncate(item.Channel, 120),
		Priority:       strconv.Itoa(item.Priority),
		CreatedAtText:  strconv.Itoa(item.CreatedAt),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Region:         item.Region,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedSegmentViews(items []*CatalogFeedSegment) []*CatalogFeedSegmentView {
	views := []*CatalogFeedSegmentView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedSegmentView(item))
	}
	return views
}

func SumCatalogFeedSegmentView(view *CatalogFeedSegmentView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedPriority) + float64(parsedCreatedAt) + parsedFloorValue, nil
}

// CatalogFeedSegmentReport totals of catalog feed segments by channel.
type CatalogFeedSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildCatalogFeedSegmentReport(title string, items []*CatalogFeedSegment, clockValue clock.Clock) *CatalogFeedSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &CatalogFeedSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedSegmentDesk moves catalog feed segments through their life cycle and keeps a journal of what it
// did.
type CatalogFeedSegmentDesk struct {
	Store     CatalogFeedSegmentStore
	Validator *CatalogFeedSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedSegmentEngine
}

func (c *CatalogFeedSegmentDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedSegmentDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed segment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedSegmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CatalogFeedSegmentDesk) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed segment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedSegmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CatalogFeedSegmentDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed segment %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedSegmentDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedSegmentDesk(store CatalogFeedSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *CatalogFeedSegmentDesk {
	return &CatalogFeedSegmentDesk{
		Store:     store,
		Validator: DefaultCatalogFeedSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedSegmentEngine(flagsValue),
	}
}

func CatalogFeedSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func CatalogFeedSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCatalogFeedSegment runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedSegment() int {
	policy := retry.DefaultPolicy("catalog-feed-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
