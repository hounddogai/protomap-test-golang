// Package preference holds the global attribution preference records of insights's attribution work, and the
// rules, stores, and calculations around them.
package preference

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

// GlobalAttributionPreferenceStatus where a global attribution preference is in its life cycle.
type GlobalAttributionPreferenceStatus string

const (
	GlobalAttributionPreferenceStatusPlanned    GlobalAttributionPreferenceStatus = "planned"
	GlobalAttributionPreferenceStatusScheduled  GlobalAttributionPreferenceStatus = "scheduled"
	GlobalAttributionPreferenceStatusInProgress GlobalAttributionPreferenceStatus = "in_progress"
	GlobalAttributionPreferenceStatusCompleted  GlobalAttributionPreferenceStatus = "completed"
	GlobalAttributionPreferenceStatusCancelled  GlobalAttributionPreferenceStatus = "cancelled"
)

// GlobalAttributionPreference is the record of a global attribution preference and its current status.
type GlobalAttributionPreference struct {
	Code         string
	Title        string
	PackSize     int
	Active       bool
	EndsAt       int
	Currency     string
	ContactEmail string
	Status       GlobalAttributionPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAttributionPreference) IsTerminal() bool {
	switch g.Status {
	case GlobalAttributionPreferenceStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalAttributionPreference) CanMoveTo(next GlobalAttributionPreferenceStatus) bool {
	switch g.Status {
	case GlobalAttributionPreferenceStatusPlanned:
		return next == GlobalAttributionPreferenceStatusScheduled
	case GlobalAttributionPreferenceStatusScheduled:
		switch next {
		case GlobalAttributionPreferenceStatusInProgress:
			return true
		}
		return false
	case GlobalAttributionPreferenceStatusInProgress:
		switch next {
		case GlobalAttributionPreferenceStatusCancelled:
			return true
		}
		return false
	case GlobalAttributionPreferenceStatusCompleted:
		switch next {
		case GlobalAttributionPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalAttributionPreference) MoveTo(next GlobalAttributionPreferenceStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global attribution preference %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.EndsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalAttributionPreference) Label() string {
	return fmt.Sprintf("%v %v", "global attribution preference", g.Code)
}

func (g *GlobalAttributionPreference) WeightedLoad() float64 {
	return math.Round(float64(g.PackSize)*float64(g.EndsAt)*100) / 100
}

func (g *GlobalAttributionPreference) Copy() *GlobalAttributionPreference {
	return &GlobalAttributionPreference{
		Code:         g.Code,
		Title:        g.Title,
		PackSize:     g.PackSize,
		Active:       g.Active,
		EndsAt:       g.EndsAt,
		Currency:     g.Currency,
		ContactEmail: g.ContactEmail,
		Status:       g.Status,
	}
}

func (g *GlobalAttributionPreference) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalAttributionPreference starts a global attribution preference in status planned.
func NewGlobalAttributionPreference(code string, title string) *GlobalAttributionPreference {
	return &GlobalAttributionPreference{
		Code:         code,
		Title:        title,
		PackSize:     0,
		Active:       false,
		EndsAt:       0,
		Currency:     "",
		ContactEmail: "",
		Status:       GlobalAttributionPreferenceStatusPlanned,
	}
}

// GlobalAttributionPreferenceRule is a rule a global attribution preference must pass. Check returns its
// problems, or none.
type GlobalAttributionPreferenceRule interface {
	Check(item *GlobalAttributionPreference) []string
}

type GlobalAttributionPreferenceRequiredCodeRule struct {
	Message string
}

var _ GlobalAttributionPreferenceRule = (*GlobalAttributionPreferenceRequiredCodeRule)(nil)

func (g *GlobalAttributionPreferenceRequiredCodeRule) Check(item *GlobalAttributionPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAttributionPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ GlobalAttributionPreferenceRule = (*GlobalAttributionPreferenceTitleLengthRule)(nil)

func (g *GlobalAttributionPreferenceTitleLengthRule) Check(item *GlobalAttributionPreference) []string {
	size := len(item.Title)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalAttributionPreferenceRequiredTitleRule struct {
	Message string
}

var _ GlobalAttributionPreferenceRule = (*GlobalAttributionPreferenceRequiredTitleRule)(nil)

func (g *GlobalAttributionPreferenceRequiredTitleRule) Check(item *GlobalAttributionPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAttributionPreferenceRequiredCurrencyRule struct {
	Message string
}

var _ GlobalAttributionPreferenceRule = (*GlobalAttributionPreferenceRequiredCurrencyRule)(nil)

func (g *GlobalAttributionPreferenceRequiredCurrencyRule) Check(item *GlobalAttributionPreference) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAttributionPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ GlobalAttributionPreferenceRule = (*GlobalAttributionPreferenceCodeLengthRule)(nil)

func (g *GlobalAttributionPreferenceCodeLengthRule) Check(item *GlobalAttributionPreference) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalAttributionPreferenceValidator runs every rule of a global attribution preference.
type GlobalAttributionPreferenceValidator struct {
	Rules []GlobalAttributionPreferenceRule
}

func (g *GlobalAttributionPreferenceValidator) Validate(item *GlobalAttributionPreference) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalAttributionPreferenceValidator) RequireValid(item *GlobalAttributionPreference) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAttributionPreferenceValidator) ValidateAll(items []*GlobalAttributionPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAttributionPreferenceValidator() *GlobalAttributionPreferenceValidator {
	return &GlobalAttributionPreferenceValidator{
		Rules: []GlobalAttributionPreferenceRule{
			&GlobalAttributionPreferenceRequiredCodeRule{
				Message: "global attribution preference needs an entry",
			},
			&GlobalAttributionPreferenceTitleLengthRule{MaxLength: 120},
			&GlobalAttributionPreferenceRequiredTitleRule{
				Message: "global attribution preference needs an entry",
			},
			&GlobalAttributionPreferenceRequiredCurrencyRule{
				Message: "global attribution preference needs a value",
			},
			&GlobalAttributionPreferenceCodeLengthRule{MaxLength: 16},
		},
	}
}

// GlobalAttributionPreferenceStore keeps global attribution preferences by code.
type GlobalAttributionPreferenceStore interface {
	Find(code string) (*GlobalAttributionPreference, bool)
	Save(item *GlobalAttributionPreference)
	Remove(code string) bool
	List() []*GlobalAttributionPreference
}

// MemoryGlobalAttributionPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryGlobalAttributionPreferenceStore struct {
	Items map[string]*GlobalAttributionPreference
	Order []string
}

var _ GlobalAttributionPreferenceStore = (*MemoryGlobalAttributionPreferenceStore)(nil)

func (m *MemoryGlobalAttributionPreferenceStore) Find(code string) (*GlobalAttributionPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalAttributionPreferenceStore) Save(item *GlobalAttributionPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalAttributionPreferenceStore) Remove(code string) bool {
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

func (m *MemoryGlobalAttributionPreferenceStore) List() []*GlobalAttributionPreference {
	out := []*GlobalAttributionPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalAttributionPreferenceStore() GlobalAttributionPreferenceStore {
	return &MemoryGlobalAttributionPreferenceStore{
		Items: map[string]*GlobalAttributionPreference{},
		Order: []string{},
	}
}

// CachedGlobalAttributionPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedGlobalAttributionPreferenceStore struct {
	Inner  GlobalAttributionPreferenceStore
	Cache  *cache.TTLCache[*GlobalAttributionPreference]
	Hits   int
	Misses int
}

var _ GlobalAttributionPreferenceStore = (*CachedGlobalAttributionPreferenceStore)(nil)

func (c *CachedGlobalAttributionPreferenceStore) Find(code string) (*GlobalAttributionPreference, bool) {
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

func (c *CachedGlobalAttributionPreferenceStore) Save(item *GlobalAttributionPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalAttributionPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalAttributionPreferenceStore) List() []*GlobalAttributionPreference {
	return c.Inner.List()
}

func NewCachedGlobalAttributionPreferenceStore(inner GlobalAttributionPreferenceStore, ttl int, clockValue clock.Clock) GlobalAttributionPreferenceStore {
	return &CachedGlobalAttributionPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalAttributionPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalAttributionPreferenceQuery selects global attribution preferences. Empty fields match all.
type GlobalAttributionPreferenceQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (g *GlobalAttributionPreferenceQuery) Matches(item *GlobalAttributionPreference) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.EndsAt < g.MinEndsAt {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalAttributionPreferenceQuery) Apply(items []*GlobalAttributionPreference) []*GlobalAttributionPreference {
	matched := collections.Filter(items, func(candidate *GlobalAttributionPreference) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalAttributionPreferences(store GlobalAttributionPreferenceStore, query *GlobalAttributionPreferenceQuery) []*GlobalAttributionPreference {
	return query.Apply(store.List())
}

// GlobalAttributionPreferenceAdjuster is one step of the global attribution preference calculation.
type GlobalAttributionPreferenceAdjuster interface {
	Describe() string
	Adjust(item *GlobalAttributionPreference, value float64) float64
}

type MinimumGlobalAttributionPreferenceAdjuster struct {
	Minimum float64
}

var _ GlobalAttributionPreferenceAdjuster = (*MinimumGlobalAttributionPreferenceAdjuster)(nil)

func (m *MinimumGlobalAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalAttributionPreferenceAdjuster) Adjust(item *GlobalAttributionPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleGlobalAttributionPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ GlobalAttributionPreferenceAdjuster = (*TitleGlobalAttributionPreferenceAdjuster)(nil)

func (tgapa *TitleGlobalAttributionPreferenceAdjuster) Describe() string {
	return "by title"
}

func (tgapa *TitleGlobalAttributionPreferenceAdjuster) Adjust(item *GlobalAttributionPreference, value float64) float64 {
	factor, ok := tgapa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapGlobalAttributionPreferenceAdjuster struct {
	Cap float64
}

var _ GlobalAttributionPreferenceAdjuster = (*CapGlobalAttributionPreferenceAdjuster)(nil)

func (c *CapGlobalAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalAttributionPreferenceAdjuster) Adjust(item *GlobalAttributionPreference, value float64) float64 {
	return min(value, c.Cap)
}

type PercentGlobalAttributionPreferenceAdjuster struct {
	Percent float64
}

var _ GlobalAttributionPreferenceAdjuster = (*PercentGlobalAttributionPreferenceAdjuster)(nil)

func (p *PercentGlobalAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalAttributionPreferenceAdjuster) Adjust(item *GlobalAttributionPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalAttributionPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalAttributionPreferenceAdjuster = (*FlaggedGlobalAttributionPreferenceAdjuster)(nil)

func (f *FlaggedGlobalAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalAttributionPreferenceAdjuster) Adjust(item *GlobalAttributionPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalAttributionPreferenceEngine runs the global attribution preference steps in order and keeps a trace
// of each.
type GlobalAttributionPreferenceEngine struct {
	Steps   []GlobalAttributionPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAttributionPreferenceEngine) Run(item *GlobalAttributionPreference) float64 {
	current := item.WeightedLoad()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalAttributionPreferenceEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAttributionPreferenceEngine) EvaluateAll(items []*GlobalAttributionPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Run(item)
	}
	return results
}

func DefaultGlobalAttributionPreferenceEngine(flagsValue *flags.Registry) *GlobalAttributionPreferenceEngine {
	return &GlobalAttributionPreferenceEngine{
		Steps: []GlobalAttributionPreferenceAdjuster{
			&MinimumGlobalAttributionPreferenceAdjuster{Minimum: 19.8},
			&TitleGlobalAttributionPreferenceAdjuster{
				Factors: map[string]float64{"east": 1.13, "west": 1.39, "online": 1.06},
			},
			&CapGlobalAttributionPreferenceAdjuster{Cap: 29539.0},
			&PercentGlobalAttributionPreferenceAdjuster{Percent: -1.4},
			&FlaggedGlobalAttributionPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "global-attribution-preference-regional",
				Percent: 3.1,
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 20578.3,
	}
}

// GlobalAttributionPreferenceView how screens and exports show a global attribution preference.
type GlobalAttributionPreferenceView struct {
	CodeText     string
	TitleText    string
	PackSize     string
	ActiveText   string
	EndsAt       string
	CurrencyText string
	ContactEmail string
	StatusLabel  string
}

func ToGlobalAttributionPreferenceView(item *GlobalAttributionPreference) *GlobalAttributionPreferenceView {
	return &GlobalAttributionPreferenceView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		PackSize:     strconv.Itoa(item.PackSize),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		EndsAt:       strconv.Itoa(item.EndsAt),
		CurrencyText: item.Currency,
		ContactEmail: item.ContactEmail,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalAttributionPreferenceViews(items []*GlobalAttributionPreference) []*GlobalAttributionPreferenceView {
	views := []*GlobalAttributionPreferenceView{}
	for _, item := range items {
		views = append(views, ToGlobalAttributionPreferenceView(item))
	}
	return views
}

func SumGlobalAttributionPreferenceView(view *GlobalAttributionPreferenceView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedEndsAt), nil
}

// GlobalAttributionPreferenceReport totals of global attribution preferences by title.
type GlobalAttributionPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalAttributionPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalAttributionPreferenceReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalAttributionPreferenceReport(title string, items []*GlobalAttributionPreference, clockValue clock.Clock) *GlobalAttributionPreferenceReport {
	groups := collections.GroupBy(items, func(entry *GlobalAttributionPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalAttributionPreference) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalAttributionPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalAttributionPreferenceDesk moves global attribution preferences through their life cycle and keeps a
// journal of what it did.
type GlobalAttributionPreferenceDesk struct {
	Store     GlobalAttributionPreferenceStore
	Validator *GlobalAttributionPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalAttributionPreferenceEngine
}

func (g *GlobalAttributionPreferenceDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalAttributionPreferenceDesk) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global attribution preference %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalAttributionPreferenceStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (g *GlobalAttributionPreferenceDesk) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global attribution preference %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalAttributionPreferenceStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (g *GlobalAttributionPreferenceDesk) Evaluate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global attribution preference %v not found", code)
	}
	result := g.Engine.Run(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalAttributionPreferenceDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalAttributionPreferenceDesk(store GlobalAttributionPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalAttributionPreferenceDesk {
	return &GlobalAttributionPreferenceDesk{
		Store:     store,
		Validator: DefaultGlobalAttributionPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalAttributionPreferenceEngine(flagsValue),
	}
}

// NormalizeGlobalAttributionPreferenceCode puts a global attribution preference code in its canonical GAP-
// form.
func NormalizeGlobalAttributionPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GAP-") {
		return clean
	}
	return fmt.Sprintf("GAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeGlobalAttributionPreference runs the default retry policy against a probe that succeeds late.
func ProbeGlobalAttributionPreference() int {
	policy := retry.DefaultPolicy("global-attribution-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalAttributionPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalAttributionPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
