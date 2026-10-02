package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedCohortGroupStatus where a capped cohort group is in its life cycle.
type CappedCohortGroupStatus string

const (
	CappedCohortGroupStatusDraft     CappedCohortGroupStatus = "draft"
	CappedCohortGroupStatusPending   CappedCohortGroupStatus = "pending"
	CappedCohortGroupStatusActive    CappedCohortGroupStatus = "active"
	CappedCohortGroupStatusSuspended CappedCohortGroupStatus = "suspended"
	CappedCohortGroupStatusClosed    CappedCohortGroupStatus = "closed"
)

// CappedCohortGroup is one capped cohort group, with what the planners need to act on it.
type CappedCohortGroup struct {
	Code       string
	Title      string
	Ratio      float64
	BatchSize  int
	FloorValue float64
	Discount   float64
	Threshold  float64
	SKU        string
	Phone      string
	Status     CappedCohortGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCohortGroup) IsTerminal() bool {
	switch c.Status {
	case CappedCohortGroupStatusClosed:
		return true
	}
	return false
}

func (c *CappedCohortGroup) CanMoveTo(next CappedCohortGroupStatus) bool {
	switch c.Status {
	case CappedCohortGroupStatusDraft:
		return next == CappedCohortGroupStatusPending
	case CappedCohortGroupStatusPending:
		switch next {
		case CappedCohortGroupStatusActive, CappedCohortGroupStatusClosed:
			return true
		}
		return false
	case CappedCohortGroupStatusActive:
		return next == CappedCohortGroupStatusSuspended || next == CappedCohortGroupStatusClosed
	case CappedCohortGroupStatusSuspended:
		return next == CappedCohortGroupStatusClosed
	}
	return false
}

func (c *CappedCohortGroup) MoveTo(next CappedCohortGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped cohort group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedCohortGroup) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CappedCohortGroup) WeightedExposure() float64 {
	return math.Round(c.FloorValue*float64(c.BatchSize)*100) / 100
}

func (c *CappedCohortGroup) Copy() *CappedCohortGroup {
	return &CappedCohortGroup{
		Code:       c.Code,
		Title:      c.Title,
		Ratio:      c.Ratio,
		BatchSize:  c.BatchSize,
		FloorValue: c.FloorValue,
		Discount:   c.Discount,
		Threshold:  c.Threshold,
		SKU:        c.SKU,
		Phone:      c.Phone,
		Status:     c.Status,
	}
}

func (c *CappedCohortGroup) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedCohortGroup starts a capped cohort group in status draft.
func NewCappedCohortGroup(code string, title string) *CappedCohortGroup {
	return &CappedCohortGroup{
		Code:       code,
		Title:      title,
		Ratio:      0.0,
		BatchSize:  0,
		FloorValue: 0.0,
		Discount:   0.0,
		Threshold:  0.0,
		SKU:        "",
		Phone:      "",
		Status:     CappedCohortGroupStatusDraft,
	}
}

// CappedCohortGroupRule is a rule a capped cohort group must pass. Check returns its problems, or none.
type CappedCohortGroupRule interface {
	Check(item *CappedCohortGroup) []string
}

type CappedCohortGroupCodePrefixRule struct {
	Prefix string
}

var _ CappedCohortGroupRule = (*CappedCohortGroupCodePrefixRule)(nil)

func (c *CappedCohortGroupCodePrefixRule) Check(item *CappedCohortGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedCohortGroupRatioRangeRule struct {
	Min float64
	Max float64
}

var _ CappedCohortGroupRule = (*CappedCohortGroupRatioRangeRule)(nil)

func (c *CappedCohortGroupRatioRangeRule) Check(item *CappedCohortGroup) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedCohortGroupBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CappedCohortGroupRule = (*CappedCohortGroupBatchSizeRangeRule)(nil)

func (c *CappedCohortGroupBatchSizeRangeRule) Check(item *CappedCohortGroup) []string {
	value := item.BatchSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedCohortGroupCodeLengthRule struct {
	MaxLength int
}

var _ CappedCohortGroupRule = (*CappedCohortGroupCodeLengthRule)(nil)

func (c *CappedCohortGroupCodeLengthRule) Check(item *CappedCohortGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCohortGroupRequiredSKURule struct {
	Message string
}

var _ CappedCohortGroupRule = (*CappedCohortGroupRequiredSKURule)(nil)

func (c *CappedCohortGroupRequiredSKURule) Check(item *CappedCohortGroup) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCohortGroupRequiredPhoneRule struct {
	Message string
}

var _ CappedCohortGroupRule = (*CappedCohortGroupRequiredPhoneRule)(nil)

func (c *CappedCohortGroupRequiredPhoneRule) Check(item *CappedCohortGroup) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedCohortGroupValidator runs every rule of a capped cohort group.
type CappedCohortGroupValidator struct {
	Rules []CappedCohortGroupRule
}

func (c *CappedCohortGroupValidator) Validate(item *CappedCohortGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedCohortGroupValidator) RequireValid(item *CappedCohortGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCohortGroupValidator) ValidateAll(items []*CappedCohortGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCohortGroupValidator() *CappedCohortGroupValidator {
	return &CappedCohortGroupValidator{
		Rules: []CappedCohortGroupRule{
			&CappedCohortGroupCodePrefixRule{Prefix: "ACM"},
			&CappedCohortGroupRatioRangeRule{Min: 7.8, Max: 2651.6},
			&CappedCohortGroupBatchSizeRangeRule{Min: 64, Max: 120},
			&CappedCohortGroupCodeLengthRule{MaxLength: 86400},
			&CappedCohortGroupRequiredSKURule{Message: "capped cohort group needs an entry"},
			&CappedCohortGroupRequiredPhoneRule{Message: "capped cohort group needs a value"},
		},
	}
}

// CappedCohortGroupStore keeps capped cohort groups by code.
type CappedCohortGroupStore interface {
	Find(code string) (*CappedCohortGroup, bool)
	Save(item *CappedCohortGroup)
	Remove(code string) bool
	List() []*CappedCohortGroup
}

// MemoryCappedCohortGroupStore keeps records in memory, in the order they were first saved.
type MemoryCappedCohortGroupStore struct {
	Items map[string]*CappedCohortGroup
	Order []string
}

var _ CappedCohortGroupStore = (*MemoryCappedCohortGroupStore)(nil)

func (m *MemoryCappedCohortGroupStore) Find(code string) (*CappedCohortGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedCohortGroupStore) Save(item *CappedCohortGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedCohortGroupStore) Remove(code string) bool {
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

func (m *MemoryCappedCohortGroupStore) List() []*CappedCohortGroup {
	out := []*CappedCohortGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedCohortGroupStore() CappedCohortGroupStore {
	return &MemoryCappedCohortGroupStore{Items: map[string]*CappedCohortGroup{}, Order: []string{}}
}

// CachedCappedCohortGroupStore serves reads from a short-lived cache in front of another store.
type CachedCappedCohortGroupStore struct {
	Inner  CappedCohortGroupStore
	Cache  *cache.TTLCache[*CappedCohortGroup]
	Hits   int
	Misses int
}

var _ CappedCohortGroupStore = (*CachedCappedCohortGroupStore)(nil)

func (c *CachedCappedCohortGroupStore) Find(code string) (*CappedCohortGroup, bool) {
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

func (c *CachedCappedCohortGroupStore) Save(item *CappedCohortGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedCohortGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedCohortGroupStore) List() []*CappedCohortGroup {
	return c.Inner.List()
}

func NewCachedCappedCohortGroupStore(inner CappedCohortGroupStore, ttl int, clockValue clock.Clock) CappedCohortGroupStore {
	return &CachedCappedCohortGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedCohortGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedCohortGroupQuery selects capped cohort groups. Empty fields match all.
type CappedCohortGroupQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CappedCohortGroupQuery) Matches(item *CappedCohortGroup) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedCohortGroupQuery) Apply(items []*CappedCohortGroup) []*CappedCohortGroup {
	matched := collections.Filter(items, func(candidate *CappedCohortGroup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedCohortGroups(store CappedCohortGroupStore, query *CappedCohortGroupQuery) []*CappedCohortGroup {
	return query.Apply(store.List())
}

// CappedCohortGroupView how screens and exports show a capped cohort group.
type CappedCohortGroupView struct {
	CodeText       string
	TitleText      string
	Ratio          string
	BatchSizeText  string
	FloorValueText string
	Discount       string
	Threshold      string
	SKUText        string
	Phone          string
	StatusLabel    string
}

func ToCappedCohortGroupView(item *CappedCohortGroup) *CappedCohortGroupView {
	return &CappedCohortGroupView{
		CodeText:       item.Code,
		TitleText:      item.Title,
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		BatchSizeText:  strconv.Itoa(item.BatchSize),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Threshold:      strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		SKUText:        item.SKU,
		Phone:          text.Truncate(item.Phone, 120),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCappedCohortGroupViews(items []*CappedCohortGroup) []*CappedCohortGroupView {
	views := []*CappedCohortGroupView{}
	for _, item := range items {
		views = append(views, ToCappedCohortGroupView(item))
	}
	return views
}

func SumCappedCohortGroupView(view *CappedCohortGroupView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedRatio + float64(parsedBatchSize) + parsedFloorValue, nil
}

// CappedCohortGroupReport totals of capped cohort groups by title.
type CappedCohortGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedCohortGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedCohortGroupReport) Render() string {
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

func BuildCappedCohortGroupReport(title string, items []*CappedCohortGroup, clockValue clock.Clock) *CappedCohortGroupReport {
	groups := collections.GroupBy(items, func(entry *CappedCohortGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedCohortGroup) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedCohortGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedCohortGroupWorkflow moves capped cohort groups through their life cycle and keeps a journal of what
// it did.
type CappedCohortGroupWorkflow struct {
	Store     CappedCohortGroupStore
	Validator *CappedCohortGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedCohortGroupWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedCohortGroupWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped cohort group %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedCohortGroupStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CappedCohortGroupWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped cohort group %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedCohortGroupStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CappedCohortGroupWorkflow) Sweep(cutoff int) int {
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

func NewCappedCohortGroupWorkflow(store CappedCohortGroupStore, clockValue clock.Clock) *CappedCohortGroupWorkflow {
	return &CappedCohortGroupWorkflow{
		Store:     store,
		Validator: DefaultCappedCohortGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeCappedCohortGroup runs the default retry policy against a probe that succeeds late.
func ProbeCappedCohortGroup() int {
	policy := retry.DefaultPolicy("capped-cohort-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyCappedCohortGroup names the band a capped cohort group score falls in.
func ClassifyCappedCohortGroup(score float64) string {
	if score < 20.5 {
		return "medium"
	}
	if score < 42.1 {
		return "ok"
	}
	if score < 43.8 {
		return "minimal"
	}
	return "watch"
}

func CappedCohortGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func MergeCappedCohortGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
