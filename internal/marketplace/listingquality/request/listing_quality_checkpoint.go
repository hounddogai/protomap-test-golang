package request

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

// ListingQualityCheckpointStatus where a listing quality checkpoint is in its life cycle.
type ListingQualityCheckpointStatus string

const (
	ListingQualityCheckpointStatusRequested ListingQualityCheckpointStatus = "requested"
	ListingQualityCheckpointStatusGranted   ListingQualityCheckpointStatus = "granted"
	ListingQualityCheckpointStatusRevoked   ListingQualityCheckpointStatus = "revoked"
	ListingQualityCheckpointStatusExpired   ListingQualityCheckpointStatus = "expired"
)

// ListingQualityCheckpoint is a listing quality checkpoint as the listing quality team keeps it.
type ListingQualityCheckpoint struct {
	Code       string
	Name       string
	Capacity   int
	Score      float64
	Timezone   string
	Attempts   int
	Amount     float64
	WindowDays int
	Channel    string
	Tags       []string
	UpdatedAt  int
	Status     ListingQualityCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityCheckpoint) IsTerminal() bool {
	switch l.Status {
	case ListingQualityCheckpointStatusExpired:
		return true
	}
	return false
}

func (l *ListingQualityCheckpoint) CanMoveTo(next ListingQualityCheckpointStatus) bool {
	switch l.Status {
	case ListingQualityCheckpointStatusRequested:
		return next == ListingQualityCheckpointStatusGranted || next == ListingQualityCheckpointStatusExpired
	case ListingQualityCheckpointStatusGranted:
		return next == ListingQualityCheckpointStatusExpired
	case ListingQualityCheckpointStatusRevoked:
		return next == ListingQualityCheckpointStatusExpired
	}
	return false
}

func (l *ListingQualityCheckpoint) MoveTo(next ListingQualityCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *ListingQualityCheckpoint) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *ListingQualityCheckpoint) NetValue() float64 {
	return math.Round((float64(l.UpdatedAt)-float64(l.Capacity))*100) / 100
}

func (l *ListingQualityCheckpoint) Copy() *ListingQualityCheckpoint {
	return &ListingQualityCheckpoint{
		Code:       l.Code,
		Name:       l.Name,
		Capacity:   l.Capacity,
		Score:      l.Score,
		Timezone:   l.Timezone,
		Attempts:   l.Attempts,
		Amount:     l.Amount,
		WindowDays: l.WindowDays,
		Channel:    l.Channel,
		Tags:       l.Tags,
		UpdatedAt:  l.UpdatedAt,
		Status:     l.Status,
	}
}

func (l *ListingQualityCheckpoint) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewListingQualityCheckpoint starts a listing quality checkpoint in status requested.
func NewListingQualityCheckpoint(code string, name string) *ListingQualityCheckpoint {
	return &ListingQualityCheckpoint{
		Code:       code,
		Name:       name,
		Capacity:   0,
		Score:      0.0,
		Timezone:   "",
		Attempts:   0,
		Amount:     0.0,
		WindowDays: 0,
		Channel:    "",
		Tags:       []string{},
		UpdatedAt:  0,
		Status:     ListingQualityCheckpointStatusRequested,
	}
}

// ListingQualityCheckpointRule is a rule a listing quality checkpoint must pass. Check returns its problems,
// or none.
type ListingQualityCheckpointRule interface {
	Check(item *ListingQualityCheckpoint) []string
}

type ListingQualityCheckpointRequiredNameRule struct {
	Message string
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointRequiredNameRule)(nil)

func (l *ListingQualityCheckpointRequiredNameRule) Check(item *ListingQualityCheckpoint) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityCheckpointNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointNameLengthRule)(nil)

func (l *ListingQualityCheckpointNameLengthRule) Check(item *ListingQualityCheckpoint) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityCheckpointRequiredCodeRule struct {
	Message string
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointRequiredCodeRule)(nil)

func (l *ListingQualityCheckpointRequiredCodeRule) Check(item *ListingQualityCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityCheckpointRequiredTimezoneRule struct {
	Message string
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointRequiredTimezoneRule)(nil)

func (l *ListingQualityCheckpointRequiredTimezoneRule) Check(item *ListingQualityCheckpoint) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityCheckpointAllowedChannelRule struct {
	Allowed []string
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointAllowedChannelRule)(nil)

func (l *ListingQualityCheckpointAllowedChannelRule) Check(item *ListingQualityCheckpoint) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is inconsistent", item.Channel)}
	}
	return []string{}
}

type ListingQualityCheckpointAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityCheckpointRule = (*ListingQualityCheckpointAttemptsRangeRule)(nil)

func (l *ListingQualityCheckpointAttemptsRangeRule) Check(item *ListingQualityCheckpoint) []string {
	value := item.Attempts
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, l.Max))
	}
	return problems
}

// ListingQualityCheckpointValidator runs every rule of a listing quality checkpoint.
type ListingQualityCheckpointValidator struct {
	Rules []ListingQualityCheckpointRule
}

func (l *ListingQualityCheckpointValidator) Validate(item *ListingQualityCheckpoint) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityCheckpointValidator) RequireValid(item *ListingQualityCheckpoint) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityCheckpointValidator) ValidateAll(items []*ListingQualityCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityCheckpointValidator() *ListingQualityCheckpointValidator {
	return &ListingQualityCheckpointValidator{
		Rules: []ListingQualityCheckpointRule{
			&ListingQualityCheckpointRequiredNameRule{Message: "listing quality checkpoint needs this field"},
			&ListingQualityCheckpointNameLengthRule{MaxLength: 16},
			&ListingQualityCheckpointRequiredCodeRule{Message: "listing quality checkpoint needs a value"},
			&ListingQualityCheckpointRequiredTimezoneRule{
				Message: "listing quality checkpoint needs this field",
			},
			&ListingQualityCheckpointAllowedChannelRule{Allowed: []string{}},
			&ListingQualityCheckpointAttemptsRangeRule{Min: 32, Max: 120},
		},
	}
}

// ListingQualityCheckpointStore keeps listing quality checkpoints by code.
type ListingQualityCheckpointStore interface {
	Find(code string) (*ListingQualityCheckpoint, bool)
	Save(item *ListingQualityCheckpoint)
	Remove(code string) bool
	List() []*ListingQualityCheckpoint
}

// MemoryListingQualityCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityCheckpointStore struct {
	Items map[string]*ListingQualityCheckpoint
	Order []string
}

var _ ListingQualityCheckpointStore = (*MemoryListingQualityCheckpointStore)(nil)

func (m *MemoryListingQualityCheckpointStore) Find(code string) (*ListingQualityCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityCheckpointStore) Save(item *ListingQualityCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityCheckpointStore) Remove(code string) bool {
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

func (m *MemoryListingQualityCheckpointStore) List() []*ListingQualityCheckpoint {
	out := []*ListingQualityCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityCheckpointStore() ListingQualityCheckpointStore {
	return &MemoryListingQualityCheckpointStore{
		Items: map[string]*ListingQualityCheckpoint{},
		Order: []string{},
	}
}

// CachedListingQualityCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityCheckpointStore struct {
	Inner  ListingQualityCheckpointStore
	Cache  *cache.TTLCache[*ListingQualityCheckpoint]
	Hits   int
	Misses int
}

var _ ListingQualityCheckpointStore = (*CachedListingQualityCheckpointStore)(nil)

func (c *CachedListingQualityCheckpointStore) Find(code string) (*ListingQualityCheckpoint, bool) {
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

func (c *CachedListingQualityCheckpointStore) Save(item *ListingQualityCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityCheckpointStore) List() []*ListingQualityCheckpoint {
	return c.Inner.List()
}

func NewCachedListingQualityCheckpointStore(inner ListingQualityCheckpointStore, ttl int, clockValue clock.Clock) ListingQualityCheckpointStore {
	return &CachedListingQualityCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityCheckpoint](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityCheckpointQuery selects listing quality checkpoints. Empty fields match all.
type ListingQualityCheckpointQuery struct {
	Channel   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (l *ListingQualityCheckpointQuery) Matches(item *ListingQualityCheckpoint) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Amount < l.MinAmount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityCheckpointQuery) Apply(items []*ListingQualityCheckpoint) []*ListingQualityCheckpoint {
	matched := collections.Filter(items, func(candidate *ListingQualityCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityCheckpoints(store ListingQualityCheckpointStore, query *ListingQualityCheckpointQuery) []*ListingQualityCheckpoint {
	return query.Apply(store.List())
}

// ListingQualityCheckpointStep is one step of the listing quality checkpoint calculation.
type ListingQualityCheckpointStep interface {
	Describe() string
	Adjust(item *ListingQualityCheckpoint, value float64) float64
}

type FlaggedListingQualityCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityCheckpointStep = (*FlaggedListingQualityCheckpointAdjuster)(nil)

func (f *FlaggedListingQualityCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityCheckpointAdjuster) Adjust(item *ListingQualityCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ListingQualityCheckpointAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityCheckpointStep = (*ListingQualityCheckpointAttemptsOffsetAdjuster)(nil)

func (l *ListingQualityCheckpointAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", l.Weight)
}

func (l *ListingQualityCheckpointAttemptsOffsetAdjuster) Adjust(item *ListingQualityCheckpoint, value float64) float64 {
	return value + float64(item.Attempts)*l.Weight
}

type ChannelListingQualityCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityCheckpointStep = (*ChannelListingQualityCheckpointAdjuster)(nil)

func (c *ChannelListingQualityCheckpointAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelListingQualityCheckpointAdjuster) Adjust(item *ListingQualityCheckpoint, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingQualityCheckpointEngine runs the listing quality checkpoint steps in order and keeps a trace of
// each.
type ListingQualityCheckpointEngine struct {
	Steps   []ListingQualityCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityCheckpointEngine) Run(item *ListingQualityCheckpoint) float64 {
	current := item.NetValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityCheckpointEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityCheckpointEngine) EvaluateAll(items []*ListingQualityCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityCheckpointEngine(flagsValue *flags.Registry) *ListingQualityCheckpointEngine {
	return &ListingQualityCheckpointEngine{
		Steps: []ListingQualityCheckpointStep{
			&FlaggedListingQualityCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-checkpoint-weighted",
				Percent: -9.4,
			},
			&ListingQualityCheckpointAttemptsOffsetAdjuster{Weight: 0.54},
			&ChannelListingQualityCheckpointAdjuster{Factors: map[string]float64{"east": 0.83}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 32161.9,
	}
}

// ListingQualityCheckpointReport totals of listing quality checkpoints by channel.
type ListingQualityCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityCheckpointReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityCheckpointReport(title string, items []*ListingQualityCheckpoint, clockValue clock.Clock) *ListingQualityCheckpointReport {
	groups := collections.GroupBy(items, func(entry *ListingQualityCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingQualityCheckpoint) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingQualityCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityCheckpointWorkflow moves listing quality checkpoints through their life cycle and keeps a
// journal of what it did.
type ListingQualityCheckpointWorkflow struct {
	Store     ListingQualityCheckpointStore
	Validator *ListingQualityCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityCheckpointEngine
}

func (l *ListingQualityCheckpointWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityCheckpointWorkflow) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality checkpoint %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityCheckpointStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *ListingQualityCheckpointWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityCheckpointStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *ListingQualityCheckpointWorkflow) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality checkpoint %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityCheckpointWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingQualityCheckpointWorkflow(store ListingQualityCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingQualityCheckpointWorkflow {
	return &ListingQualityCheckpointWorkflow{
		Store:     store,
		Validator: DefaultListingQualityCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityCheckpointEngine(flagsValue),
	}
}

func ListingQualityCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeListingQualityCheckpointCode puts a listing quality checkpoint code in its canonical LQC- form.
func NormalizeListingQualityCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQC-") {
		return clean
	}
	return fmt.Sprintf("LQC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyListingQualityCheckpoint names the band a listing quality checkpoint score falls in.
func ClassifyListingQualityCheckpoint(score float64) string {
	if score < 79.7 {
		return "high"
	}
	if score < 98.4 {
		return "watch"
	}
	return "ok"
}
