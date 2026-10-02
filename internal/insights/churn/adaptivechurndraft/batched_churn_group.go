package adaptivechurndraft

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

// BatchedChurnGroupStatus where a batched churn group is in its life cycle.
type BatchedChurnGroupStatus string

const (
	BatchedChurnGroupStatusCreated   BatchedChurnGroupStatus = "created"
	BatchedChurnGroupStatusValidated BatchedChurnGroupStatus = "validated"
	BatchedChurnGroupStatusPublished BatchedChurnGroupStatus = "published"
	BatchedChurnGroupStatusRetired   BatchedChurnGroupStatus = "retired"
)

// BatchedChurnGroup is one batched churn group, with what the planners need to act on it.
type BatchedChurnGroup struct {
	Code        string
	Label       string
	WindowDays  int
	Tags        []string
	ExternalRef string
	Pinned      bool
	Priority    int
	ListPrice   float64
	Ratio       float64
	PackSize    int
	Cost        float64
	Status      BatchedChurnGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedChurnGroup) IsTerminal() bool {
	switch b.Status {
	case BatchedChurnGroupStatusRetired:
		return true
	}
	return false
}

func (b *BatchedChurnGroup) CanMoveTo(next BatchedChurnGroupStatus) bool {
	switch b.Status {
	case BatchedChurnGroupStatusCreated:
		return next == BatchedChurnGroupStatusPublished || next == BatchedChurnGroupStatusRetired
	case BatchedChurnGroupStatusValidated:
		return next == BatchedChurnGroupStatusRetired
	case BatchedChurnGroupStatusPublished:
		switch next {
		case BatchedChurnGroupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedChurnGroup) MoveTo(next BatchedChurnGroupStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched churn group %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedChurnGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched churn group", b.Code)
}

func (b *BatchedChurnGroup) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedChurnGroup) NetExposure() float64 {
	return math.Round((float64(b.Priority)+float64(b.WindowDays))*100) / 100
}

func (b *BatchedChurnGroup) Copy() *BatchedChurnGroup {
	return &BatchedChurnGroup{
		Code:        b.Code,
		Label:       b.Label,
		WindowDays:  b.WindowDays,
		Tags:        b.Tags,
		ExternalRef: b.ExternalRef,
		Pinned:      b.Pinned,
		Priority:    b.Priority,
		ListPrice:   b.ListPrice,
		Ratio:       b.Ratio,
		PackSize:    b.PackSize,
		Cost:        b.Cost,
		Status:      b.Status,
	}
}

func (b *BatchedChurnGroup) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedChurnGroup starts a batched churn group in status created.
func NewBatchedChurnGroup(code string, label string) *BatchedChurnGroup {
	return &BatchedChurnGroup{
		Code:        code,
		Label:       label,
		WindowDays:  0,
		Tags:        []string{},
		ExternalRef: "",
		Pinned:      false,
		Priority:    0,
		ListPrice:   0.0,
		Ratio:       0.0,
		PackSize:    0,
		Cost:        0.0,
		Status:      BatchedChurnGroupStatusCreated,
	}
}

// BatchedChurnGroupRule is a rule a batched churn group must pass. Check returns its problems, or none.
type BatchedChurnGroupRule interface {
	Check(item *BatchedChurnGroup) []string
}

type BatchedChurnGroupLabelLengthRule struct {
	MaxLength int
}

var _ BatchedChurnGroupRule = (*BatchedChurnGroupLabelLengthRule)(nil)

func (b *BatchedChurnGroupLabelLengthRule) Check(item *BatchedChurnGroup) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedChurnGroupCodeLengthRule struct {
	MaxLength int
}

var _ BatchedChurnGroupRule = (*BatchedChurnGroupCodeLengthRule)(nil)

func (b *BatchedChurnGroupCodeLengthRule) Check(item *BatchedChurnGroup) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedChurnGroupRequiredLabelRule struct {
	Message string
}

var _ BatchedChurnGroupRule = (*BatchedChurnGroupRequiredLabelRule)(nil)

func (b *BatchedChurnGroupRequiredLabelRule) Check(item *BatchedChurnGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedChurnGroupCodePrefixRule struct {
	Prefix string
}

var _ BatchedChurnGroupRule = (*BatchedChurnGroupCodePrefixRule)(nil)

func (b *BatchedChurnGroupCodePrefixRule) Check(item *BatchedChurnGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedChurnGroupValidator runs every rule of a batched churn group.
type BatchedChurnGroupValidator struct {
	Rules []BatchedChurnGroupRule
}

func (b *BatchedChurnGroupValidator) Validate(item *BatchedChurnGroup) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedChurnGroupValidator) RequireValid(item *BatchedChurnGroup) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedChurnGroupValidator) ValidateAll(items []*BatchedChurnGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedChurnGroupValidator() *BatchedChurnGroupValidator {
	return &BatchedChurnGroupValidator{
		Rules: []BatchedChurnGroupRule{
			&BatchedChurnGroupLabelLengthRule{MaxLength: 64},
			&BatchedChurnGroupCodeLengthRule{MaxLength: 120},
			&BatchedChurnGroupRequiredLabelRule{Message: "batched churn group needs a value"},
			&BatchedChurnGroupCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// BatchedChurnGroupStore keeps batched churn groups by code.
type BatchedChurnGroupStore interface {
	Find(code string) (*BatchedChurnGroup, bool)
	Save(item *BatchedChurnGroup)
	Remove(code string) bool
	List() []*BatchedChurnGroup
}

// MemoryBatchedChurnGroupStore keeps records in memory, in the order they were first saved.
type MemoryBatchedChurnGroupStore struct {
	Items map[string]*BatchedChurnGroup
	Order []string
}

var _ BatchedChurnGroupStore = (*MemoryBatchedChurnGroupStore)(nil)

func (m *MemoryBatchedChurnGroupStore) Find(code string) (*BatchedChurnGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedChurnGroupStore) Save(item *BatchedChurnGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedChurnGroupStore) Remove(code string) bool {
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

func (m *MemoryBatchedChurnGroupStore) List() []*BatchedChurnGroup {
	out := []*BatchedChurnGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedChurnGroupStore() BatchedChurnGroupStore {
	return &MemoryBatchedChurnGroupStore{Items: map[string]*BatchedChurnGroup{}, Order: []string{}}
}

// CachedBatchedChurnGroupStore serves reads from a short-lived cache in front of another store.
type CachedBatchedChurnGroupStore struct {
	Inner  BatchedChurnGroupStore
	Cache  *cache.TTLCache[*BatchedChurnGroup]
	Hits   int
	Misses int
}

var _ BatchedChurnGroupStore = (*CachedBatchedChurnGroupStore)(nil)

func (c *CachedBatchedChurnGroupStore) Find(code string) (*BatchedChurnGroup, bool) {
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

func (c *CachedBatchedChurnGroupStore) Save(item *BatchedChurnGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedChurnGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedChurnGroupStore) List() []*BatchedChurnGroup {
	return c.Inner.List()
}

func NewCachedBatchedChurnGroupStore(inner BatchedChurnGroupStore, ttl int, clockValue clock.Clock) BatchedChurnGroupStore {
	return &CachedBatchedChurnGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedChurnGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedChurnGroupQuery selects batched churn groups. Empty fields match all.
type BatchedChurnGroupQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (b *BatchedChurnGroupQuery) Matches(item *BatchedChurnGroup) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.PackSize < b.MinPackSize {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedChurnGroupQuery) Apply(items []*BatchedChurnGroup) []*BatchedChurnGroup {
	matched := collections.Filter(items, func(candidate *BatchedChurnGroup) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedChurnGroups(store BatchedChurnGroupStore, query *BatchedChurnGroupQuery) []*BatchedChurnGroup {
	return query.Apply(store.List())
}

// BatchedChurnGroupStep is one step of the batched churn group calculation.
type BatchedChurnGroupStep interface {
	Describe() string
	Adjust(item *BatchedChurnGroup, value float64) float64
}

type BatchedChurnGroupCostOffsetAdjuster struct {
	Weight float64
}

var _ BatchedChurnGroupStep = (*BatchedChurnGroupCostOffsetAdjuster)(nil)

func (b *BatchedChurnGroupCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", b.Weight)
}

func (b *BatchedChurnGroupCostOffsetAdjuster) Adjust(item *BatchedChurnGroup, value float64) float64 {
	return value + item.Cost*b.Weight
}

type RoundingBatchedChurnGroupAdjuster struct {
	Step float64
}

var _ BatchedChurnGroupStep = (*RoundingBatchedChurnGroupAdjuster)(nil)

func (r *RoundingBatchedChurnGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedChurnGroupAdjuster) Adjust(item *BatchedChurnGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelBatchedChurnGroupAdjuster struct {
	Factors map[string]float64
}

var _ BatchedChurnGroupStep = (*LabelBatchedChurnGroupAdjuster)(nil)

func (l *LabelBatchedChurnGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBatchedChurnGroupAdjuster) Adjust(item *BatchedChurnGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BatchedChurnGroupEngine runs the batched churn group steps in order and keeps a trace of each.
type BatchedChurnGroupEngine struct {
	Steps   []BatchedChurnGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedChurnGroupEngine) Evaluate(item *BatchedChurnGroup) float64 {
	current := item.NetExposure()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedChurnGroupEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedChurnGroupEngine) EvaluateAll(items []*BatchedChurnGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedChurnGroupEngine() *BatchedChurnGroupEngine {
	return &BatchedChurnGroupEngine{
		Steps: []BatchedChurnGroupStep{
			&BatchedChurnGroupCostOffsetAdjuster{Weight: 1.75},
			&RoundingBatchedChurnGroupAdjuster{Step: 0.5},
			&LabelBatchedChurnGroupAdjuster{Factors: map[string]float64{"north": 0.78}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 15427.1,
	}
}

// BatchedChurnGroupView how screens and exports show a batched churn group.
type BatchedChurnGroupView struct {
	CodeText      string
	Label         string
	WindowDays    string
	ExternalRef   string
	Pinned        string
	PriorityText  string
	ListPriceText string
	Ratio         string
	PackSize      string
	CostText      string
	StatusLabel   string
}

func ToBatchedChurnGroupView(item *BatchedChurnGroup) *BatchedChurnGroupView {
	return &BatchedChurnGroupView{
		CodeText:      text.Truncate(item.Code, 64),
		Label:         item.Label,
		WindowDays:    strconv.Itoa(item.WindowDays),
		ExternalRef:   item.ExternalRef,
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		PriorityText:  strconv.Itoa(item.Priority),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PackSize:      strconv.Itoa(item.PackSize),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedChurnGroupViews(items []*BatchedChurnGroup) []*BatchedChurnGroupView {
	views := []*BatchedChurnGroupView{}
	for _, item := range items {
		views = append(views, ToBatchedChurnGroupView(item))
	}
	return views
}

func SumBatchedChurnGroupView(view *BatchedChurnGroupView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedPriority) + parsedListPrice, nil
}

// BatchedChurnGroupReport totals of batched churn groups by label.
type BatchedChurnGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedChurnGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedChurnGroupReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedChurnGroupReport(title string, items []*BatchedChurnGroup, clockValue clock.Clock) *BatchedChurnGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &BatchedChurnGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedChurnGroupCoordinator moves batched churn groups through their life cycle and keeps a journal of
// what it did.
type BatchedChurnGroupCoordinator struct {
	Store     BatchedChurnGroupStore
	Validator *BatchedChurnGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedChurnGroupEngine
}

func (b *BatchedChurnGroupCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedChurnGroupCoordinator) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched churn group %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedChurnGroupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BatchedChurnGroupCoordinator) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched churn group %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedChurnGroupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BatchedChurnGroupCoordinator) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched churn group %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedChurnGroupCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedChurnGroupCoordinator(store BatchedChurnGroupStore, clockValue clock.Clock) *BatchedChurnGroupCoordinator {
	return &BatchedChurnGroupCoordinator{
		Store:     store,
		Validator: DefaultBatchedChurnGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedChurnGroupEngine(),
	}
}

// NormalizeBatchedChurnGroupCode puts a batched churn group code in its canonical BCG- form.
func NormalizeBatchedChurnGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BCG-") {
		return clean
	}
	return fmt.Sprintf("BCG-%v", strings.ReplaceAll(clean, " ", "-"))
}

// BatchedChurnGroupBudgetFit counts how many amounts fit in a budget of 94812.0, in order.
func BatchedChurnGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94812.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedChurnGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func BatchedChurnGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
