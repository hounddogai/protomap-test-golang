// Package draft holds the churn draft records of insights's churn work, and the rules, stores, and
// calculations around them.
package draft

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

// ChurnDraftStatus where a churn draft is in its life cycle.
type ChurnDraftStatus string

const (
	ChurnDraftStatusCreated   ChurnDraftStatus = "created"
	ChurnDraftStatusValidated ChurnDraftStatus = "validated"
	ChurnDraftStatusPublished ChurnDraftStatus = "published"
	ChurnDraftStatusRetired   ChurnDraftStatus = "retired"
)

// ChurnDraft is the record of a churn draft and its current status.
type ChurnDraft struct {
	Code      string
	Title     string
	Minimum   float64
	CreatedAt int
	Timezone  string
	Revision  int
	Phone     string
	Status    ChurnDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnDraft) IsTerminal() bool {
	switch c.Status {
	case ChurnDraftStatusRetired:
		return true
	}
	return false
}

func (c *ChurnDraft) CanMoveTo(next ChurnDraftStatus) bool {
	switch c.Status {
	case ChurnDraftStatusCreated:
		return next == ChurnDraftStatusPublished
	case ChurnDraftStatusValidated:
		switch next {
		case ChurnDraftStatusPublished, ChurnDraftStatusRetired:
			return true
		}
		return false
	case ChurnDraftStatusPublished:
		switch next {
		case ChurnDraftStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnDraft) MoveTo(next ChurnDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *ChurnDraft) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ChurnDraft) ProjectedLoad() float64 {
	return math.Round((float64(c.Revision)-c.Minimum)*100) / 100
}

func (c *ChurnDraft) Copy() *ChurnDraft {
	return &ChurnDraft{
		Code:      c.Code,
		Title:     c.Title,
		Minimum:   c.Minimum,
		CreatedAt: c.CreatedAt,
		Timezone:  c.Timezone,
		Revision:  c.Revision,
		Phone:     c.Phone,
		Status:    c.Status,
	}
}

func (c *ChurnDraft) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnDraft starts a churn draft in status created.
func NewChurnDraft(code string, title string) *ChurnDraft {
	return &ChurnDraft{
		Code:      code,
		Title:     title,
		Minimum:   0.0,
		CreatedAt: 0,
		Timezone:  "",
		Revision:  0,
		Phone:     "",
		Status:    ChurnDraftStatusCreated,
	}
}

// ChurnDraftRule is a rule a churn draft must pass. Check returns its problems, or none.
type ChurnDraftRule interface {
	Check(item *ChurnDraft) []string
}

type ChurnDraftRequiredTimezoneRule struct {
	Message string
}

var _ ChurnDraftRule = (*ChurnDraftRequiredTimezoneRule)(nil)

func (c *ChurnDraftRequiredTimezoneRule) Check(item *ChurnDraft) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnDraftAllowedTimezoneRule struct {
	Allowed []string
}

var _ ChurnDraftRule = (*ChurnDraftAllowedTimezoneRule)(nil)

func (c *ChurnDraftAllowedTimezoneRule) Check(item *ChurnDraft) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is unknown", item.Timezone)}
	}
	return []string{}
}

type ChurnDraftTimezoneLengthRule struct {
	MaxLength int
}

var _ ChurnDraftRule = (*ChurnDraftTimezoneLengthRule)(nil)

func (c *ChurnDraftTimezoneLengthRule) Check(item *ChurnDraft) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnDraftValidator runs every rule of a churn draft.
type ChurnDraftValidator struct {
	Rules []ChurnDraftRule
}

func (c *ChurnDraftValidator) Validate(item *ChurnDraft) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnDraftValidator) RequireValid(item *ChurnDraft) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnDraftValidator) ValidateAll(items []*ChurnDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnDraftValidator() *ChurnDraftValidator {
	return &ChurnDraftValidator{
		Rules: []ChurnDraftRule{
			&ChurnDraftRequiredTimezoneRule{Message: "churn draft needs a value"},
			&ChurnDraftAllowedTimezoneRule{Allowed: []string{"global", "capped"}},
			&ChurnDraftTimezoneLengthRule{MaxLength: 32},
		},
	}
}

// ChurnDraftStore keeps churn drafts by code.
type ChurnDraftStore interface {
	Find(code string) (*ChurnDraft, bool)
	Save(item *ChurnDraft)
	Remove(code string) bool
	List() []*ChurnDraft
}

// MemoryChurnDraftStore keeps records in memory, in the order they were first saved.
type MemoryChurnDraftStore struct {
	Items map[string]*ChurnDraft
	Order []string
}

var _ ChurnDraftStore = (*MemoryChurnDraftStore)(nil)

func (m *MemoryChurnDraftStore) Find(code string) (*ChurnDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnDraftStore) Save(item *ChurnDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnDraftStore) Remove(code string) bool {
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

func (m *MemoryChurnDraftStore) List() []*ChurnDraft {
	out := []*ChurnDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnDraftStore() ChurnDraftStore {
	return &MemoryChurnDraftStore{Items: map[string]*ChurnDraft{}, Order: []string{}}
}

// CachedChurnDraftStore serves reads from a short-lived cache in front of another store.
type CachedChurnDraftStore struct {
	Inner  ChurnDraftStore
	Cache  *cache.TTLCache[*ChurnDraft]
	Hits   int
	Misses int
}

var _ ChurnDraftStore = (*CachedChurnDraftStore)(nil)

func (c *CachedChurnDraftStore) Find(code string) (*ChurnDraft, bool) {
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

func (c *CachedChurnDraftStore) Save(item *ChurnDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnDraftStore) List() []*ChurnDraft {
	return c.Inner.List()
}

func NewCachedChurnDraftStore(inner ChurnDraftStore, ttl int, clockValue clock.Clock) ChurnDraftStore {
	return &CachedChurnDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnDraftQuery selects churn drafts. Empty fields match all.
type ChurnDraftQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *ChurnDraftQuery) Matches(item *ChurnDraft) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnDraftQuery) Apply(items []*ChurnDraft) []*ChurnDraft {
	matched := collections.Filter(items, func(candidate *ChurnDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnDrafts(store ChurnDraftStore, query *ChurnDraftQuery) []*ChurnDraft {
	return query.Apply(store.List())
}

// ChurnDraftModifier is one step of the churn draft calculation.
type ChurnDraftModifier interface {
	Describe() string
	Adjust(item *ChurnDraft, value float64) float64
}

type PercentChurnDraftAdjuster struct {
	Percent float64
}

var _ ChurnDraftModifier = (*PercentChurnDraftAdjuster)(nil)

func (p *PercentChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingChurnDraftAdjuster struct {
	Step float64
}

var _ ChurnDraftModifier = (*RoundingChurnDraftAdjuster)(nil)

func (r *RoundingChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChurnDraftAdjuster struct {
	Minimum float64
}

var _ ChurnDraftModifier = (*MinimumChurnDraftAdjuster)(nil)

func (m *MinimumChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChurnDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnDraftModifier = (*FlaggedChurnDraftAdjuster)(nil)

func (f *FlaggedChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleChurnDraftAdjuster struct {
	Factors map[string]float64
}

var _ ChurnDraftModifier = (*TitleChurnDraftAdjuster)(nil)

func (tcda *TitleChurnDraftAdjuster) Describe() string {
	return "by title"
}

func (tcda *TitleChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	factor, ok := tcda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapChurnDraftAdjuster struct {
	Cap float64
}

var _ ChurnDraftModifier = (*CapChurnDraftAdjuster)(nil)

func (c *CapChurnDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnDraftAdjuster) Adjust(item *ChurnDraft, value float64) float64 {
	return min(value, c.Cap)
}

// ChurnDraftEngine runs the churn draft steps in order and keeps a trace of each.
type ChurnDraftEngine struct {
	Steps   []ChurnDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnDraftEngine) Run(item *ChurnDraft) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnDraftEngine) EvaluateAll(items []*ChurnDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnDraftEngine(flagsValue *flags.Registry) *ChurnDraftEngine {
	return &ChurnDraftEngine{
		Steps: []ChurnDraftModifier{
			&PercentChurnDraftAdjuster{Percent: 9.9},
			&RoundingChurnDraftAdjuster{Step: 0.5},
			&MinimumChurnDraftAdjuster{Minimum: 17.1},
			&FlaggedChurnDraftAdjuster{Flags: flagsValue, Flag: "churn-draft-legacy", Percent: -6.1},
			&TitleChurnDraftAdjuster{Factors: map[string]float64{"south": 1.04, "north": 0.97, "online": 0.8}},
			&CapChurnDraftAdjuster{Cap: 46869.0},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 69220.3,
	}
}

// ChurnDraftView how screens and exports show a churn draft.
type ChurnDraftView struct {
	CodeText    string
	Title       string
	Minimum     string
	CreatedAt   string
	Timezone    string
	Revision    string
	PhoneText   string
	StatusLabel string
}

func ToChurnDraftView(item *ChurnDraft) *ChurnDraftView {
	return &ChurnDraftView{
		CodeText:    item.Code,
		Title:       item.Title,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Timezone:    item.Timezone,
		Revision:    strconv.Itoa(item.Revision),
		PhoneText:   item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChurnDraftViews(items []*ChurnDraft) []*ChurnDraftView {
	views := []*ChurnDraftView{}
	for _, item := range items {
		views = append(views, ToChurnDraftView(item))
	}
	return views
}

func SumChurnDraftView(view *ChurnDraftView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedMinimum + float64(parsedCreatedAt) + float64(parsedRevision), nil
}

// ChurnDraftReport totals of churn drafts by title.
type ChurnDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnDraftReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildChurnDraftReport(title string, items []*ChurnDraft, clockValue clock.Clock) *ChurnDraftReport {
	groups := collections.GroupBy(items, func(entry *ChurnDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnDraft) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnDraftBudgetFit counts how many amounts fit in a budget of 81280.0, in order.
func ChurnDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81280.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyChurnDraft names the band a churn draft score falls in.
func ClassifyChurnDraft(score float64) string {
	if score < 16.0 {
		return "critical"
	}
	if score < 45.0 {
		return "medium"
	}
	if score < 62.1 {
		return "ok"
	}
	if score < 74.3 {
		return "minimal"
	}
	return "low"
}
