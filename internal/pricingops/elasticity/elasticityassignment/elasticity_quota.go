package elasticityassignment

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

// ElasticityQuotaStatus where a elasticity quota is in its life cycle.
type ElasticityQuotaStatus string

const (
	ElasticityQuotaStatusCreated   ElasticityQuotaStatus = "created"
	ElasticityQuotaStatusValidated ElasticityQuotaStatus = "validated"
	ElasticityQuotaStatusPublished ElasticityQuotaStatus = "published"
	ElasticityQuotaStatusRetired   ElasticityQuotaStatus = "retired"
)

// ElasticityQuota is the record of a elasticity quota and its current status.
type ElasticityQuota struct {
	Code     string
	Title    string
	Pinned   bool
	Category string
	Channel  string
	Score    float64
	Status   ElasticityQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityQuota) IsTerminal() bool {
	switch e.Status {
	case ElasticityQuotaStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityQuota) CanMoveTo(next ElasticityQuotaStatus) bool {
	switch e.Status {
	case ElasticityQuotaStatusCreated:
		switch next {
		case ElasticityQuotaStatusValidated, ElasticityQuotaStatusRetired:
			return true
		}
		return false
	case ElasticityQuotaStatusValidated:
		return next == ElasticityQuotaStatusPublished
	case ElasticityQuotaStatusPublished:
		return next == ElasticityQuotaStatusRetired
	}
	return false
}

func (e *ElasticityQuota) MoveTo(next ElasticityQuotaStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity quota %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityQuota) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Title)
}

func (e *ElasticityQuota) MeasuredValue() float64 {
	return e.Score
}

func (e *ElasticityQuota) Copy() *ElasticityQuota {
	return &ElasticityQuota{
		Code:     e.Code,
		Title:    e.Title,
		Pinned:   e.Pinned,
		Category: e.Category,
		Channel:  e.Channel,
		Score:    e.Score,
		Status:   e.Status,
	}
}

func (e *ElasticityQuota) GroupKey() string {
	return text.Normalize(e.Category)
}

// NewElasticityQuota starts a elasticity quota in status created.
func NewElasticityQuota(code string, title string) *ElasticityQuota {
	return &ElasticityQuota{
		Code:     code,
		Title:    title,
		Pinned:   false,
		Category: "",
		Channel:  "",
		Score:    0.0,
		Status:   ElasticityQuotaStatusCreated,
	}
}

// ElasticityQuotaRule is a rule a elasticity quota must pass. Check returns its problems, or none.
type ElasticityQuotaRule interface {
	Check(item *ElasticityQuota) []string
}

type ElasticityQuotaCodePrefixRule struct {
	Prefix string
}

var _ ElasticityQuotaRule = (*ElasticityQuotaCodePrefixRule)(nil)

func (e *ElasticityQuotaCodePrefixRule) Check(item *ElasticityQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type ElasticityQuotaTitleLengthRule struct {
	MaxLength int
}

var _ ElasticityQuotaRule = (*ElasticityQuotaTitleLengthRule)(nil)

func (e *ElasticityQuotaTitleLengthRule) Check(item *ElasticityQuota) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityQuotaAllowedCategoryRule struct {
	Allowed []string
}

var _ ElasticityQuotaRule = (*ElasticityQuotaAllowedCategoryRule)(nil)

func (e *ElasticityQuotaAllowedCategoryRule) Check(item *ElasticityQuota) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is too long", item.Category)}
	}
	return []string{}
}

// ElasticityQuotaValidator runs every rule of a elasticity quota.
type ElasticityQuotaValidator struct {
	Rules []ElasticityQuotaRule
}

func (e *ElasticityQuotaValidator) Validate(item *ElasticityQuota) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityQuotaValidator) RequireValid(item *ElasticityQuota) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityQuotaValidator) ValidateAll(items []*ElasticityQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityQuotaValidator() *ElasticityQuotaValidator {
	return &ElasticityQuotaValidator{
		Rules: []ElasticityQuotaRule{
			&ElasticityQuotaCodePrefixRule{Prefix: "REF"},
			&ElasticityQuotaTitleLengthRule{MaxLength: 32},
			&ElasticityQuotaAllowedCategoryRule{Allowed: []string{"pending"}},
		},
	}
}

// ElasticityQuotaStore keeps elasticity quotas by code.
type ElasticityQuotaStore interface {
	Find(code string) (*ElasticityQuota, bool)
	Save(item *ElasticityQuota)
	Remove(code string) bool
	List() []*ElasticityQuota
}

// MemoryElasticityQuotaStore keeps records in memory, in the order they were first saved.
type MemoryElasticityQuotaStore struct {
	Items map[string]*ElasticityQuota
	Order []string
}

var _ ElasticityQuotaStore = (*MemoryElasticityQuotaStore)(nil)

func (m *MemoryElasticityQuotaStore) Find(code string) (*ElasticityQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityQuotaStore) Save(item *ElasticityQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityQuotaStore) Remove(code string) bool {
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

func (m *MemoryElasticityQuotaStore) List() []*ElasticityQuota {
	out := []*ElasticityQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityQuotaStore() ElasticityQuotaStore {
	return &MemoryElasticityQuotaStore{Items: map[string]*ElasticityQuota{}, Order: []string{}}
}

// CachedElasticityQuotaStore serves reads from a short-lived cache in front of another store.
type CachedElasticityQuotaStore struct {
	Inner  ElasticityQuotaStore
	Cache  *cache.TTLCache[*ElasticityQuota]
	Hits   int
	Misses int
}

var _ ElasticityQuotaStore = (*CachedElasticityQuotaStore)(nil)

func (c *CachedElasticityQuotaStore) Find(code string) (*ElasticityQuota, bool) {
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

func (c *CachedElasticityQuotaStore) Save(item *ElasticityQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityQuotaStore) List() []*ElasticityQuota {
	return c.Inner.List()
}

func NewCachedElasticityQuotaStore(inner ElasticityQuotaStore, ttl int, clockValue clock.Clock) ElasticityQuotaStore {
	return &CachedElasticityQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityQuotaQuery selects elasticity quotas. Empty fields match all.
type ElasticityQuotaQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (e *ElasticityQuotaQuery) Matches(item *ElasticityQuota) bool {
	if e.Category != "" && text.Normalize(item.Category) != text.Normalize(e.Category) {
		return false
	}
	if item.Score < e.MinScore {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityQuotaQuery) Apply(items []*ElasticityQuota) []*ElasticityQuota {
	matched := collections.Filter(items, func(candidate *ElasticityQuota) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityQuotas(store ElasticityQuotaStore, query *ElasticityQuotaQuery) []*ElasticityQuota {
	return query.Apply(store.List())
}

// ElasticityQuotaStep is one step of the elasticity quota calculation.
type ElasticityQuotaStep interface {
	Describe() string
	Adjust(item *ElasticityQuota, value float64) float64
}

type PercentElasticityQuotaAdjuster struct {
	Percent float64
}

var _ ElasticityQuotaStep = (*PercentElasticityQuotaAdjuster)(nil)

func (p *PercentElasticityQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityQuotaAdjuster) Adjust(item *ElasticityQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedElasticityQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityQuotaStep = (*FlaggedElasticityQuotaAdjuster)(nil)

func (f *FlaggedElasticityQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityQuotaAdjuster) Adjust(item *ElasticityQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumElasticityQuotaAdjuster struct {
	Minimum float64
}

var _ ElasticityQuotaStep = (*MinimumElasticityQuotaAdjuster)(nil)

func (m *MinimumElasticityQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityQuotaAdjuster) Adjust(item *ElasticityQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ElasticityQuotaScoreOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityQuotaStep = (*ElasticityQuotaScoreOffsetAdjuster)(nil)

func (e *ElasticityQuotaScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", e.Weight)
}

func (e *ElasticityQuotaScoreOffsetAdjuster) Adjust(item *ElasticityQuota, value float64) float64 {
	return value + item.Score*e.Weight
}

// ElasticityQuotaEngine runs the elasticity quota steps in order and keeps a trace of each.
type ElasticityQuotaEngine struct {
	Steps   []ElasticityQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityQuotaEngine) Price(item *ElasticityQuota) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityQuotaEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityQuotaEngine) EvaluateAll(items []*ElasticityQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityQuotaEngine(flagsValue *flags.Registry) *ElasticityQuotaEngine {
	return &ElasticityQuotaEngine{
		Steps: []ElasticityQuotaStep{
			&PercentElasticityQuotaAdjuster{Percent: 20.1},
			&FlaggedElasticityQuotaAdjuster{Flags: flagsValue, Flag: "elasticity-quota-manual", Percent: -3.5},
			&MinimumElasticityQuotaAdjuster{Minimum: 35.4},
			&ElasticityQuotaScoreOffsetAdjuster{Weight: 0.48},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 61608.6,
	}
}

// ElasticityQuotaView how screens and exports show a elasticity quota.
type ElasticityQuotaView struct {
	Code        string
	TitleText   string
	Pinned      string
	Category    string
	Channel     string
	Score       string
	StatusLabel string
}

func ToElasticityQuotaView(item *ElasticityQuota) *ElasticityQuotaView {
	return &ElasticityQuotaView{
		Code:        item.Code,
		TitleText:   item.Title,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Category:    text.Truncate(item.Category, 64),
		Channel:     item.Channel,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityQuotaViews(items []*ElasticityQuota) []*ElasticityQuotaView {
	views := []*ElasticityQuotaView{}
	for _, item := range items {
		views = append(views, ToElasticityQuotaView(item))
	}
	return views
}

func SumElasticityQuotaView(view *ElasticityQuotaView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// ElasticityQuotaReport totals of elasticity quotas by category.
type ElasticityQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityQuotaReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityQuotaReport(title string, items []*ElasticityQuota, clockValue clock.Clock) *ElasticityQuotaReport {
	groups := collections.GroupBy(items, func(entry *ElasticityQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityQuota) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ElasticityQuotaDesk moves elasticity quotas through their life cycle and keeps a journal of what it did.
type ElasticityQuotaDesk struct {
	Store     ElasticityQuotaStore
	Validator *ElasticityQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ElasticityQuotaEngine
}

func (e *ElasticityQuotaDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityQuotaDesk) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity quota %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityQuotaStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *ElasticityQuotaDesk) Complete(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity quota %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityQuotaStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *ElasticityQuotaDesk) Quote(code string) (float64, error) {
	item, ok := e.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("elasticity quota %v not found", code)
	}
	result := e.Engine.Price(item)
	e.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (e *ElasticityQuotaDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticityQuotaDesk(store ElasticityQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *ElasticityQuotaDesk {
	return &ElasticityQuotaDesk{
		Store:     store,
		Validator: DefaultElasticityQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultElasticityQuotaEngine(flagsValue),
	}
}

// ElasticityQuotaBudgetFit counts how many amounts fit in a budget of 68889.0, in order.
func ElasticityQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68889.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeElasticityQuotaCode puts a elasticity quota code in its canonical EQ- form.
func NormalizeElasticityQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EQ-") {
		return clean
	}
	return fmt.Sprintf("EQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyElasticityQuota names the band a elasticity quota score falls in.
func ClassifyElasticityQuota(score float64) string {
	if score < 5.6 {
		return "medium"
	}
	if score < 93.6 {
		return "elevated"
	}
	return "ok"
}
