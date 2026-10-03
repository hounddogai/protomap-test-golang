package clearancesummary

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

// ClearanceRollupStatus where a clearance rollup is in its life cycle.
type ClearanceRollupStatus string

const (
	ClearanceRollupStatusIdle     ClearanceRollupStatus = "idle"
	ClearanceRollupStatusWarming  ClearanceRollupStatus = "warming"
	ClearanceRollupStatusReady    ClearanceRollupStatus = "ready"
	ClearanceRollupStatusDraining ClearanceRollupStatus = "draining"
	ClearanceRollupStatusStopped  ClearanceRollupStatus = "stopped"
)

// ClearanceRollup is one clearance rollup, with what the planners need to act on it.
type ClearanceRollup struct {
	Code     string
	Name     string
	Active   bool
	Tags     []string
	Label    string
	Unit     string
	Revision int
	Status   ClearanceRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceRollup) IsTerminal() bool {
	switch c.Status {
	case ClearanceRollupStatusStopped:
		return true
	}
	return false
}

func (c *ClearanceRollup) CanMoveTo(next ClearanceRollupStatus) bool {
	switch c.Status {
	case ClearanceRollupStatusIdle:
		switch next {
		case ClearanceRollupStatusWarming, ClearanceRollupStatusReady:
			return true
		}
		return false
	case ClearanceRollupStatusWarming:
		switch next {
		case ClearanceRollupStatusStopped:
			return true
		}
		return false
	case ClearanceRollupStatusReady:
		return next == ClearanceRollupStatusDraining
	case ClearanceRollupStatusDraining:
		switch next {
		case ClearanceRollupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceRollup) MoveTo(next ClearanceRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ClearanceRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "clearance rollup", c.Code)
}

func (c *ClearanceRollup) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ClearanceRollup) MeasuredValue() float64 {
	return float64(c.Revision)
}

func (c *ClearanceRollup) Copy() *ClearanceRollup {
	return &ClearanceRollup{
		Code:     c.Code,
		Name:     c.Name,
		Active:   c.Active,
		Tags:     c.Tags,
		Label:    c.Label,
		Unit:     c.Unit,
		Revision: c.Revision,
		Status:   c.Status,
	}
}

func (c *ClearanceRollup) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewClearanceRollup starts a clearance rollup in status idle.
func NewClearanceRollup(code string, name string) *ClearanceRollup {
	return &ClearanceRollup{
		Code:     code,
		Name:     name,
		Active:   false,
		Tags:     []string{},
		Label:    "",
		Unit:     "",
		Revision: 0,
		Status:   ClearanceRollupStatusIdle,
	}
}

// ClearanceRollupRule is a rule a clearance rollup must pass. Check returns its problems, or none.
type ClearanceRollupRule interface {
	Check(item *ClearanceRollup) []string
}

type ClearanceRollupTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ClearanceRollupRule = (*ClearanceRollupTagsLimitRule)(nil)

func (c *ClearanceRollupTagsLimitRule) Check(item *ClearanceRollup) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ClearanceRollupNameLengthRule struct {
	MaxLength int
}

var _ ClearanceRollupRule = (*ClearanceRollupNameLengthRule)(nil)

func (c *ClearanceRollupNameLengthRule) Check(item *ClearanceRollup) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRollupRequiredLabelRule struct {
	Message string
}

var _ ClearanceRollupRule = (*ClearanceRollupRequiredLabelRule)(nil)

func (c *ClearanceRollupRequiredLabelRule) Check(item *ClearanceRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceRollupRevisionRangeRule struct {
	Min int
	Max int
}

var _ ClearanceRollupRule = (*ClearanceRollupRevisionRangeRule)(nil)

func (c *ClearanceRollupRevisionRangeRule) Check(item *ClearanceRollup) []string {
	value := item.Revision
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceRollupCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceRollupRule = (*ClearanceRollupCodeLengthRule)(nil)

func (c *ClearanceRollupCodeLengthRule) Check(item *ClearanceRollup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceRollupValidator runs every rule of a clearance rollup.
type ClearanceRollupValidator struct {
	Rules []ClearanceRollupRule
}

func (c *ClearanceRollupValidator) Validate(item *ClearanceRollup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceRollupValidator) RequireValid(item *ClearanceRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceRollupValidator) ValidateAll(items []*ClearanceRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceRollupValidator() *ClearanceRollupValidator {
	return &ClearanceRollupValidator{
		Rules: []ClearanceRollupRule{
			&ClearanceRollupTagsLimitRule{MaxCount: 1000, Banned: []string{"regional"}},
			&ClearanceRollupNameLengthRule{MaxLength: 64},
			&ClearanceRollupRequiredLabelRule{Message: "clearance rollup needs an entry"},
			&ClearanceRollupRevisionRangeRule{Min: 255, Max: 3600},
			&ClearanceRollupCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ClearanceRollupStore keeps clearance rollups by code.
type ClearanceRollupStore interface {
	Find(code string) (*ClearanceRollup, bool)
	Save(item *ClearanceRollup)
	Remove(code string) bool
	List() []*ClearanceRollup
}

// MemoryClearanceRollupStore keeps records in memory, in the order they were first saved.
type MemoryClearanceRollupStore struct {
	Items map[string]*ClearanceRollup
	Order []string
}

var _ ClearanceRollupStore = (*MemoryClearanceRollupStore)(nil)

func (m *MemoryClearanceRollupStore) Find(code string) (*ClearanceRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceRollupStore) Save(item *ClearanceRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceRollupStore) Remove(code string) bool {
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

func (m *MemoryClearanceRollupStore) List() []*ClearanceRollup {
	out := []*ClearanceRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceRollupStore() ClearanceRollupStore {
	return &MemoryClearanceRollupStore{Items: map[string]*ClearanceRollup{}, Order: []string{}}
}

// CachedClearanceRollupStore serves reads from a short-lived cache in front of another store.
type CachedClearanceRollupStore struct {
	Inner  ClearanceRollupStore
	Cache  *cache.TTLCache[*ClearanceRollup]
	Hits   int
	Misses int
}

var _ ClearanceRollupStore = (*CachedClearanceRollupStore)(nil)

func (c *CachedClearanceRollupStore) Find(code string) (*ClearanceRollup, bool) {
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

func (c *CachedClearanceRollupStore) Save(item *ClearanceRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceRollupStore) List() []*ClearanceRollup {
	return c.Inner.List()
}

func NewCachedClearanceRollupStore(inner ClearanceRollupStore, ttl int, clockValue clock.Clock) ClearanceRollupStore {
	return &CachedClearanceRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceRollupQuery selects clearance rollups. Empty fields match all.
type ClearanceRollupQuery struct {
	Unit        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *ClearanceRollupQuery) Matches(item *ClearanceRollup) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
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

func (c *ClearanceRollupQuery) Apply(items []*ClearanceRollup) []*ClearanceRollup {
	matched := collections.Filter(items, func(candidate *ClearanceRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceRollups(store ClearanceRollupStore, query *ClearanceRollupQuery) []*ClearanceRollup {
	return query.Apply(store.List())
}

// ClearanceRollupView how screens and exports show a clearance rollup.
type ClearanceRollupView struct {
	Code        string
	Name        string
	Active      string
	LabelText   string
	Unit        string
	Revision    string
	StatusLabel string
}

func ToClearanceRollupView(item *ClearanceRollup) *ClearanceRollupView {
	return &ClearanceRollupView{
		Code:        text.Truncate(item.Code, 64),
		Name:        item.Name,
		Active:      fmt.Sprintf("%v", item.Active),
		LabelText:   item.Label,
		Unit:        item.Unit,
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceRollupViews(items []*ClearanceRollup) []*ClearanceRollupView {
	views := []*ClearanceRollupView{}
	for _, item := range items {
		views = append(views, ToClearanceRollupView(item))
	}
	return views
}

func SumClearanceRollupView(view *ClearanceRollupView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedRevision), nil
}

// ClearanceRollupReport totals of clearance rollups by unit.
type ClearanceRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceRollupReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildClearanceRollupReport(title string, items []*ClearanceRollup, clockValue clock.Clock) *ClearanceRollupReport {
	groups := collections.GroupBy(items, func(entry *ClearanceRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceRollup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearanceRollupDesk moves clearance rollups through their life cycle and keeps a journal of what it did.
type ClearanceRollupDesk struct {
	Store     ClearanceRollupStore
	Validator *ClearanceRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClearanceRollupDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceRollupDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance rollup %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceRollupStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *ClearanceRollupDesk) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance rollup %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceRollupStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *ClearanceRollupDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewClearanceRollupDesk(store ClearanceRollupStore, clockValue clock.Clock) *ClearanceRollupDesk {
	return &ClearanceRollupDesk{
		Store:     store,
		Validator: DefaultClearanceRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ClearanceRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyClearanceRollup names the band a clearance rollup score falls in.
func ClassifyClearanceRollup(score float64) string {
	if score < 19.5 {
		return "high"
	}
	if score < 34.4 {
		return "minimal"
	}
	if score < 76.9 {
		return "watch"
	}
	return "medium"
}

func MergeClearanceRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
