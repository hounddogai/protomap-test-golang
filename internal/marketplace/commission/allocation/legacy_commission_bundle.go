package allocation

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

// LegacyCommissionBundleStatus where a legacy commission bundle is in its life cycle.
type LegacyCommissionBundleStatus string

const (
	LegacyCommissionBundleStatusPlanned    LegacyCommissionBundleStatus = "planned"
	LegacyCommissionBundleStatusScheduled  LegacyCommissionBundleStatus = "scheduled"
	LegacyCommissionBundleStatusInProgress LegacyCommissionBundleStatus = "in_progress"
	LegacyCommissionBundleStatusCompleted  LegacyCommissionBundleStatus = "completed"
	LegacyCommissionBundleStatusCancelled  LegacyCommissionBundleStatus = "cancelled"
)

// LegacyCommissionBundle is one legacy commission bundle, with what the planners need to act on it.
type LegacyCommissionBundle struct {
	Code       string
	Title      string
	Channel    string
	WindowDays int
	Rate       float64
	Region     string
	Checksum   string
	Timezone   string
	Label      string
	OwnerID    string
	Category   string
	Status     LegacyCommissionBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCommissionBundle) IsTerminal() bool {
	switch l.Status {
	case LegacyCommissionBundleStatusCancelled:
		return true
	}
	return false
}

func (l *LegacyCommissionBundle) CanMoveTo(next LegacyCommissionBundleStatus) bool {
	switch l.Status {
	case LegacyCommissionBundleStatusPlanned:
		return next == LegacyCommissionBundleStatusScheduled
	case LegacyCommissionBundleStatusScheduled:
		return next == LegacyCommissionBundleStatusCancelled
	case LegacyCommissionBundleStatusInProgress:
		switch next {
		case LegacyCommissionBundleStatusCompleted, LegacyCommissionBundleStatusCancelled:
			return true
		}
		return false
	case LegacyCommissionBundleStatusCompleted:
		switch next {
		case LegacyCommissionBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCommissionBundle) MoveTo(next LegacyCommissionBundleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy commission bundle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyCommissionBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LegacyCommissionBundle) EffectiveTotal() float64 {
	return math.Round((float64(l.WindowDays)-l.Rate)*100) / 100
}

func (l *LegacyCommissionBundle) Copy() *LegacyCommissionBundle {
	return &LegacyCommissionBundle{
		Code:       l.Code,
		Title:      l.Title,
		Channel:    l.Channel,
		WindowDays: l.WindowDays,
		Rate:       l.Rate,
		Region:     l.Region,
		Checksum:   l.Checksum,
		Timezone:   l.Timezone,
		Label:      l.Label,
		OwnerID:    l.OwnerID,
		Category:   l.Category,
		Status:     l.Status,
	}
}

func (l *LegacyCommissionBundle) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyCommissionBundle starts a legacy commission bundle in status planned.
func NewLegacyCommissionBundle(code string, title string) *LegacyCommissionBundle {
	return &LegacyCommissionBundle{
		Code:       code,
		Title:      title,
		Channel:    "",
		WindowDays: 0,
		Rate:       0.0,
		Region:     "",
		Checksum:   "",
		Timezone:   "",
		Label:      "",
		OwnerID:    "",
		Category:   "",
		Status:     LegacyCommissionBundleStatusPlanned,
	}
}

// LegacyCommissionBundleRule is a rule a legacy commission bundle must pass. Check returns its problems, or
// none.
type LegacyCommissionBundleRule interface {
	Check(item *LegacyCommissionBundle) []string
}

type LegacyCommissionBundleAllowedTitleRule struct {
	Allowed []string
}

var _ LegacyCommissionBundleRule = (*LegacyCommissionBundleAllowedTitleRule)(nil)

func (l *LegacyCommissionBundleAllowedTitleRule) Check(item *LegacyCommissionBundle) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type LegacyCommissionBundleRequiredTitleRule struct {
	Message string
}

var _ LegacyCommissionBundleRule = (*LegacyCommissionBundleRequiredTitleRule)(nil)

func (l *LegacyCommissionBundleRequiredTitleRule) Check(item *LegacyCommissionBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCommissionBundleTitleLengthRule struct {
	MaxLength int
}

var _ LegacyCommissionBundleRule = (*LegacyCommissionBundleTitleLengthRule)(nil)

func (l *LegacyCommissionBundleTitleLengthRule) Check(item *LegacyCommissionBundle) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyCommissionBundleValidator runs every rule of a legacy commission bundle.
type LegacyCommissionBundleValidator struct {
	Rules []LegacyCommissionBundleRule
}

func (l *LegacyCommissionBundleValidator) Validate(item *LegacyCommissionBundle) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyCommissionBundleValidator) RequireValid(item *LegacyCommissionBundle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCommissionBundleValidator) ValidateAll(items []*LegacyCommissionBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCommissionBundleValidator() *LegacyCommissionBundleValidator {
	return &LegacyCommissionBundleValidator{
		Rules: []LegacyCommissionBundleRule{
			&LegacyCommissionBundleAllowedTitleRule{Allowed: []string{"regional"}},
			&LegacyCommissionBundleRequiredTitleRule{Message: "legacy commission bundle needs an entry"},
			&LegacyCommissionBundleTitleLengthRule{MaxLength: 16},
		},
	}
}

// LegacyCommissionBundleStore keeps legacy commission bundles by code.
type LegacyCommissionBundleStore interface {
	Find(code string) (*LegacyCommissionBundle, bool)
	Save(item *LegacyCommissionBundle)
	Remove(code string) bool
	List() []*LegacyCommissionBundle
}

// MemoryLegacyCommissionBundleStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCommissionBundleStore struct {
	Items map[string]*LegacyCommissionBundle
	Order []string
}

var _ LegacyCommissionBundleStore = (*MemoryLegacyCommissionBundleStore)(nil)

func (m *MemoryLegacyCommissionBundleStore) Find(code string) (*LegacyCommissionBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCommissionBundleStore) Save(item *LegacyCommissionBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCommissionBundleStore) Remove(code string) bool {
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

func (m *MemoryLegacyCommissionBundleStore) List() []*LegacyCommissionBundle {
	out := []*LegacyCommissionBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCommissionBundleStore() LegacyCommissionBundleStore {
	return &MemoryLegacyCommissionBundleStore{Items: map[string]*LegacyCommissionBundle{}, Order: []string{}}
}

// CachedLegacyCommissionBundleStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCommissionBundleStore struct {
	Inner  LegacyCommissionBundleStore
	Cache  *cache.TTLCache[*LegacyCommissionBundle]
	Hits   int
	Misses int
}

var _ LegacyCommissionBundleStore = (*CachedLegacyCommissionBundleStore)(nil)

func (c *CachedLegacyCommissionBundleStore) Find(code string) (*LegacyCommissionBundle, bool) {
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

func (c *CachedLegacyCommissionBundleStore) Save(item *LegacyCommissionBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCommissionBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCommissionBundleStore) List() []*LegacyCommissionBundle {
	return c.Inner.List()
}

func NewCachedLegacyCommissionBundleStore(inner LegacyCommissionBundleStore, ttl int, clockValue clock.Clock) LegacyCommissionBundleStore {
	return &CachedLegacyCommissionBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCommissionBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCommissionBundleQuery selects legacy commission bundles. Empty fields match all.
type LegacyCommissionBundleQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (l *LegacyCommissionBundleQuery) Matches(item *LegacyCommissionBundle) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.WindowDays < l.MinWindowDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCommissionBundleQuery) Apply(items []*LegacyCommissionBundle) []*LegacyCommissionBundle {
	matched := collections.Filter(items, func(candidate *LegacyCommissionBundle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCommissionBundles(store LegacyCommissionBundleStore, query *LegacyCommissionBundleQuery) []*LegacyCommissionBundle {
	return query.Apply(store.List())
}

// LegacyCommissionBundleFactor is one step of the legacy commission bundle calculation.
type LegacyCommissionBundleFactor interface {
	Describe() string
	Adjust(item *LegacyCommissionBundle, value float64) float64
}

type MinimumLegacyCommissionBundleAdjuster struct {
	Minimum float64
}

var _ LegacyCommissionBundleFactor = (*MinimumLegacyCommissionBundleAdjuster)(nil)

func (m *MinimumLegacyCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyCommissionBundleAdjuster) Adjust(item *LegacyCommissionBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLegacyCommissionBundleAdjuster struct {
	Percent float64
}

var _ LegacyCommissionBundleFactor = (*PercentLegacyCommissionBundleAdjuster)(nil)

func (p *PercentLegacyCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyCommissionBundleAdjuster) Adjust(item *LegacyCommissionBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLegacyCommissionBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyCommissionBundleFactor = (*TieredLegacyCommissionBundleAdjuster)(nil)

func (tlcba *TieredLegacyCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcba.Bounds))
}

func (tlcba *TieredLegacyCommissionBundleAdjuster) Adjust(item *LegacyCommissionBundle, value float64) float64 {
	for index := range len(tlcba.Bounds) {
		if value <= tlcba.Bounds[index] && index < len(tlcba.Rates) {
			return value * tlcba.Rates[index]
		}
	}
	return value
}

// LegacyCommissionBundleEngine runs the legacy commission bundle steps in order and keeps a trace of each.
type LegacyCommissionBundleEngine struct {
	Steps   []LegacyCommissionBundleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyCommissionBundleEngine) Price(item *LegacyCommissionBundle) float64 {
	current := item.EffectiveTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyCommissionBundleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyCommissionBundleEngine) EvaluateAll(items []*LegacyCommissionBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyCommissionBundleEngine() *LegacyCommissionBundleEngine {
	return &LegacyCommissionBundleEngine{
		Steps: []LegacyCommissionBundleFactor{
			&MinimumLegacyCommissionBundleAdjuster{Minimum: 22.9},
			&PercentLegacyCommissionBundleAdjuster{Percent: -16.9},
			&TieredLegacyCommissionBundleAdjuster{
				Bounds: []float64{166.0, 3396.0, 4155.0},
				Rates:  []float64{1.1, 1.11, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 51757.5,
	}
}

// LegacyCommissionBundleView how screens and exports show a legacy commission bundle.
type LegacyCommissionBundleView struct {
	Code           string
	Title          string
	ChannelText    string
	WindowDaysText string
	Rate           string
	Region         string
	Checksum       string
	Timezone       string
	Label          string
	OwnerID        string
	Category       string
	StatusLabel    string
}

func ToLegacyCommissionBundleView(item *LegacyCommissionBundle) *LegacyCommissionBundleView {
	return &LegacyCommissionBundleView{
		Code:           item.Code,
		Title:          text.Truncate(item.Title, 120),
		ChannelText:    text.Truncate(item.Channel, 120),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Rate:           strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Region:         item.Region,
		Checksum:       item.Checksum,
		Timezone:       item.Timezone,
		Label:          item.Label,
		OwnerID:        text.Truncate(item.OwnerID, 40),
		Category:       item.Category,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyCommissionBundleViews(items []*LegacyCommissionBundle) []*LegacyCommissionBundleView {
	views := []*LegacyCommissionBundleView{}
	for _, item := range items {
		views = append(views, ToLegacyCommissionBundleView(item))
	}
	return views
}

func SumLegacyCommissionBundleView(view *LegacyCommissionBundleView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedWindowDays) + parsedRate, nil
}

// LegacyCommissionBundleReport totals of legacy commission bundles by channel.
type LegacyCommissionBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyCommissionBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyCommissionBundleReport) Render() string {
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

func BuildLegacyCommissionBundleReport(title string, items []*LegacyCommissionBundle, clockValue clock.Clock) *LegacyCommissionBundleReport {
	groups := collections.GroupBy(items, func(entry *LegacyCommissionBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyCommissionBundle) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyCommissionBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyCommissionBundleManager moves legacy commission bundles through their life cycle and keeps a journal
// of what it did.
type LegacyCommissionBundleManager struct {
	Store     LegacyCommissionBundleStore
	Validator *LegacyCommissionBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyCommissionBundleEngine
}

func (l *LegacyCommissionBundleManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyCommissionBundleManager) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy commission bundle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyCommissionBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LegacyCommissionBundleManager) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy commission bundle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyCommissionBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LegacyCommissionBundleManager) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy commission bundle %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyCommissionBundleManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLegacyCommissionBundleManager(store LegacyCommissionBundleStore, clockValue clock.Clock) *LegacyCommissionBundleManager {
	return &LegacyCommissionBundleManager{
		Store:     store,
		Validator: DefaultLegacyCommissionBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyCommissionBundleEngine(),
	}
}

func LegacyCommissionBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeLegacyCommissionBundleCode puts a legacy commission bundle code in its canonical LCB- form.
func NormalizeLegacyCommissionBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCB-") {
		return clean
	}
	return fmt.Sprintf("LCB-%v", strings.ReplaceAll(clean, " ", "-"))
}
