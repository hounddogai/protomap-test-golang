package claim

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveSnapshotStatus where a click reserve snapshot is in its life cycle.
type ClickReserveSnapshotStatus string

const (
	ClickReserveSnapshotStatusPlanned    ClickReserveSnapshotStatus = "planned"
	ClickReserveSnapshotStatusScheduled  ClickReserveSnapshotStatus = "scheduled"
	ClickReserveSnapshotStatusInProgress ClickReserveSnapshotStatus = "in_progress"
	ClickReserveSnapshotStatusCompleted  ClickReserveSnapshotStatus = "completed"
	ClickReserveSnapshotStatusCancelled  ClickReserveSnapshotStatus = "cancelled"
)

// ClickReserveSnapshot is a click reserve snapshot as the click reserve team keeps it.
type ClickReserveSnapshot struct {
	Code         string
	Label        string
	Ratio        float64
	LeadTimeDays int
	CreatedAt    int
	FloorValue   float64
	ExpiresAt    int
	PackSize     int
	Notes        string
	Status       ClickReserveSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveSnapshot) IsTerminal() bool {
	switch c.Status {
	case ClickReserveSnapshotStatusCancelled:
		return true
	}
	return false
}

func (c *ClickReserveSnapshot) CanMoveTo(next ClickReserveSnapshotStatus) bool {
	switch c.Status {
	case ClickReserveSnapshotStatusPlanned:
		switch next {
		case ClickReserveSnapshotStatusScheduled, ClickReserveSnapshotStatusCompleted:
			return true
		}
		return false
	case ClickReserveSnapshotStatusScheduled:
		return next == ClickReserveSnapshotStatusInProgress || next == ClickReserveSnapshotStatusCancelled
	case ClickReserveSnapshotStatusInProgress:
		switch next {
		case ClickReserveSnapshotStatusCompleted:
			return true
		}
		return false
	case ClickReserveSnapshotStatusCompleted:
		switch next {
		case ClickReserveSnapshotStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveSnapshot) MoveTo(next ClickReserveSnapshotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve snapshot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "click reserve snapshot", c.Code)
}

func (c *ClickReserveSnapshot) NetExposure() float64 {
	return math.Round((float64(c.CreatedAt)+float64(c.ExpiresAt))*100) / 100
}

func (c *ClickReserveSnapshot) Copy() *ClickReserveSnapshot {
	return &ClickReserveSnapshot{
		Code:         c.Code,
		Label:        c.Label,
		Ratio:        c.Ratio,
		LeadTimeDays: c.LeadTimeDays,
		CreatedAt:    c.CreatedAt,
		FloorValue:   c.FloorValue,
		ExpiresAt:    c.ExpiresAt,
		PackSize:     c.PackSize,
		Notes:        c.Notes,
		Status:       c.Status,
	}
}

func (c *ClickReserveSnapshot) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveSnapshot starts a click reserve snapshot in status planned.
func NewClickReserveSnapshot(code string, label string) *ClickReserveSnapshot {
	return &ClickReserveSnapshot{
		Code:         code,
		Label:        label,
		Ratio:        0.0,
		LeadTimeDays: 0,
		CreatedAt:    0,
		FloorValue:   0.0,
		ExpiresAt:    0,
		PackSize:     0,
		Notes:        "",
		Status:       ClickReserveSnapshotStatusPlanned,
	}
}

// ClickReserveSnapshotRule is a rule a click reserve snapshot must pass. Check returns its problems, or none.
type ClickReserveSnapshotRule interface {
	Check(item *ClickReserveSnapshot) []string
}

type ClickReserveSnapshotLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveSnapshotRule = (*ClickReserveSnapshotLeadTimeDaysRangeRule)(nil)

func (c *ClickReserveSnapshotLeadTimeDaysRangeRule) Check(item *ClickReserveSnapshot) []string {
	value := item.LeadTimeDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ ClickReserveSnapshotRule = (*ClickReserveSnapshotLabelLengthRule)(nil)

func (c *ClickReserveSnapshotLabelLengthRule) Check(item *ClickReserveSnapshot) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveSnapshotRule = (*ClickReserveSnapshotCodeLengthRule)(nil)

func (c *ClickReserveSnapshotCodeLengthRule) Check(item *ClickReserveSnapshot) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveSnapshotValidator runs every rule of a click reserve snapshot.
type ClickReserveSnapshotValidator struct {
	Rules []ClickReserveSnapshotRule
}

func (c *ClickReserveSnapshotValidator) Validate(item *ClickReserveSnapshot) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClickReserveSnapshotValidator) RequireValid(item *ClickReserveSnapshot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveSnapshotValidator) ValidateAll(items []*ClickReserveSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveSnapshotValidator() *ClickReserveSnapshotValidator {
	return &ClickReserveSnapshotValidator{
		Rules: []ClickReserveSnapshotRule{
			&ClickReserveSnapshotLeadTimeDaysRangeRule{Min: 64, Max: 86400},
			&ClickReserveSnapshotLabelLengthRule{MaxLength: 80},
			&ClickReserveSnapshotCodeLengthRule{MaxLength: 255},
		},
	}
}

// ClickReserveSnapshotStore keeps click reserve snapshots by code.
type ClickReserveSnapshotStore interface {
	Find(code string) (*ClickReserveSnapshot, bool)
	Save(item *ClickReserveSnapshot)
	Remove(code string) bool
	List() []*ClickReserveSnapshot
}

// MemoryClickReserveSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveSnapshotStore struct {
	Items map[string]*ClickReserveSnapshot
	Order []string
}

var _ ClickReserveSnapshotStore = (*MemoryClickReserveSnapshotStore)(nil)

func (m *MemoryClickReserveSnapshotStore) Find(code string) (*ClickReserveSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveSnapshotStore) Save(item *ClickReserveSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveSnapshotStore) Remove(code string) bool {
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

func (m *MemoryClickReserveSnapshotStore) List() []*ClickReserveSnapshot {
	out := []*ClickReserveSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveSnapshotStore() ClickReserveSnapshotStore {
	return &MemoryClickReserveSnapshotStore{Items: map[string]*ClickReserveSnapshot{}, Order: []string{}}
}

// CachedClickReserveSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveSnapshotStore struct {
	Inner  ClickReserveSnapshotStore
	Cache  *cache.TTLCache[*ClickReserveSnapshot]
	Hits   int
	Misses int
}

var _ ClickReserveSnapshotStore = (*CachedClickReserveSnapshotStore)(nil)

func (c *CachedClickReserveSnapshotStore) Find(code string) (*ClickReserveSnapshot, bool) {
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

func (c *CachedClickReserveSnapshotStore) Save(item *ClickReserveSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveSnapshotStore) List() []*ClickReserveSnapshot {
	return c.Inner.List()
}

func NewCachedClickReserveSnapshotStore(inner ClickReserveSnapshotStore, ttl int, clockValue clock.Clock) ClickReserveSnapshotStore {
	return &CachedClickReserveSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveSnapshotQuery selects click reserve snapshots. Empty fields match all.
type ClickReserveSnapshotQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveSnapshotQuery) Matches(item *ClickReserveSnapshot) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveSnapshotQuery) Apply(items []*ClickReserveSnapshot) []*ClickReserveSnapshot {
	matched := collections.Filter(items, func(candidate *ClickReserveSnapshot) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveSnapshots(store ClickReserveSnapshotStore, query *ClickReserveSnapshotQuery) []*ClickReserveSnapshot {
	return query.Apply(store.List())
}

// ClickReserveSnapshotModifier is one step of the click reserve snapshot calculation.
type ClickReserveSnapshotModifier interface {
	Describe() string
	Adjust(item *ClickReserveSnapshot, value float64) float64
}

type FlaggedClickReserveSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveSnapshotModifier = (*FlaggedClickReserveSnapshotAdjuster)(nil)

func (f *FlaggedClickReserveSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveSnapshotAdjuster) Adjust(item *ClickReserveSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentClickReserveSnapshotAdjuster struct {
	Percent float64
}

var _ ClickReserveSnapshotModifier = (*PercentClickReserveSnapshotAdjuster)(nil)

func (p *PercentClickReserveSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveSnapshotAdjuster) Adjust(item *ClickReserveSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelClickReserveSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveSnapshotModifier = (*LabelClickReserveSnapshotAdjuster)(nil)

func (l *LabelClickReserveSnapshotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelClickReserveSnapshotAdjuster) Adjust(item *ClickReserveSnapshot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ClickReserveSnapshotEngine runs the click reserve snapshot steps in order and keeps a trace of each.
type ClickReserveSnapshotEngine struct {
	Steps   []ClickReserveSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveSnapshotEngine) Price(item *ClickReserveSnapshot) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveSnapshotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveSnapshotEngine) EvaluateAll(items []*ClickReserveSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveSnapshotEngine(flagsValue *flags.Registry) *ClickReserveSnapshotEngine {
	return &ClickReserveSnapshotEngine{
		Steps: []ClickReserveSnapshotModifier{
			&FlaggedClickReserveSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-snapshot-rolling",
				Percent: 2.9,
			},
			&PercentClickReserveSnapshotAdjuster{Percent: 17.1},
			&LabelClickReserveSnapshotAdjuster{Factors: map[string]float64{"south": 0.78}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 88573.4,
	}
}

// ClickReserveSnapshotView how screens and exports show a click reserve snapshot.
type ClickReserveSnapshotView struct {
	Code           string
	Label          string
	RatioText      string
	LeadTimeDays   string
	CreatedAt      string
	FloorValueText string
	ExpiresAtText  string
	PackSize       string
	Notes          string
	StatusLabel    string
}

func ToClickReserveSnapshotView(item *ClickReserveSnapshot) *ClickReserveSnapshotView {
	return &ClickReserveSnapshotView{
		Code:           text.Truncate(item.Code, 80),
		Label:          text.Truncate(item.Label, 40),
		RatioText:      strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ExpiresAtText:  strconv.Itoa(item.ExpiresAt),
		PackSize:       strconv.Itoa(item.PackSize),
		Notes:          text.Truncate(item.Notes, 80),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveSnapshotViews(items []*ClickReserveSnapshot) []*ClickReserveSnapshotView {
	views := []*ClickReserveSnapshotView{}
	for _, item := range items {
		views = append(views, ToClickReserveSnapshotView(item))
	}
	return views
}

func SumClickReserveSnapshotView(view *ClickReserveSnapshotView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedRatio + float64(parsedLeadTimeDays) + float64(parsedCreatedAt), nil
}

// ClickReserveSnapshotWorkflow moves click reserve snapshots through their life cycle and keeps a journal of
// what it did.
type ClickReserveSnapshotWorkflow struct {
	Store     ClickReserveSnapshotStore
	Validator *ClickReserveSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveSnapshotEngine
}

func (c *ClickReserveSnapshotWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveSnapshotWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve snapshot %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveSnapshotStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ClickReserveSnapshotWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve snapshot %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveSnapshotStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ClickReserveSnapshotWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve snapshot %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveSnapshotWorkflow) ReviewStale(cutoff int) int {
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

func NewClickReserveSnapshotWorkflow(store ClickReserveSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClickReserveSnapshotWorkflow {
	return &ClickReserveSnapshotWorkflow{
		Store:     store,
		Validator: DefaultClickReserveSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveSnapshotEngine(flagsValue),
	}
}

func ClickReserveSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeClickReserveSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClickReserveSnapshot names the band a click reserve snapshot score falls in.
func ClassifyClickReserveSnapshot(score float64) string {
	if score < 42.0 {
		return "minimal"
	}
	if score < 57.9 {
		return "medium"
	}
	if score < 72.1 {
		return "critical"
	}
	if score < 87.3 {
		return "watch"
	}
	return "ok"
}
