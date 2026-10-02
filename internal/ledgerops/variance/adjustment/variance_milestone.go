package adjustment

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

// VarianceMilestoneStatus where a variance milestone is in its life cycle.
type VarianceMilestoneStatus string

const (
	VarianceMilestoneStatusIdle     VarianceMilestoneStatus = "idle"
	VarianceMilestoneStatusWarming  VarianceMilestoneStatus = "warming"
	VarianceMilestoneStatusReady    VarianceMilestoneStatus = "ready"
	VarianceMilestoneStatusDraining VarianceMilestoneStatus = "draining"
	VarianceMilestoneStatusStopped  VarianceMilestoneStatus = "stopped"
)

// VarianceMilestone is a variance milestone as the variance team keeps it.
type VarianceMilestone struct {
	Code            string
	Name            string
	Label           string
	Active          bool
	Currency        string
	Budget          float64
	DurationMinutes int
	Quantity        int
	Status          VarianceMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceMilestone) IsTerminal() bool {
	switch v.Status {
	case VarianceMilestoneStatusStopped:
		return true
	}
	return false
}

func (v *VarianceMilestone) CanMoveTo(next VarianceMilestoneStatus) bool {
	switch v.Status {
	case VarianceMilestoneStatusIdle:
		switch next {
		case VarianceMilestoneStatusWarming, VarianceMilestoneStatusDraining:
			return true
		}
		return false
	case VarianceMilestoneStatusWarming:
		switch next {
		case VarianceMilestoneStatusDraining:
			return true
		}
		return false
	case VarianceMilestoneStatusReady:
		return next == VarianceMilestoneStatusStopped
	case VarianceMilestoneStatusDraining:
		switch next {
		case VarianceMilestoneStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceMilestone) MoveTo(next VarianceMilestoneStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance milestone %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", v.Code, v.Name)
}

func (v *VarianceMilestone) ProjectedValue() float64 {
	return math.Round((float64(v.Quantity)-v.Budget)*100) / 100
}

func (v *VarianceMilestone) Copy() *VarianceMilestone {
	return &VarianceMilestone{
		Code:            v.Code,
		Name:            v.Name,
		Label:           v.Label,
		Active:          v.Active,
		Currency:        v.Currency,
		Budget:          v.Budget,
		DurationMinutes: v.DurationMinutes,
		Quantity:        v.Quantity,
		Status:          v.Status,
	}
}

func (v *VarianceMilestone) GroupKey() string {
	return text.Normalize(v.Name)
}

// NewVarianceMilestone starts a variance milestone in status idle.
func NewVarianceMilestone(code string, name string) *VarianceMilestone {
	return &VarianceMilestone{
		Code:            code,
		Name:            name,
		Label:           "",
		Active:          false,
		Currency:        "",
		Budget:          0.0,
		DurationMinutes: 0,
		Quantity:        0,
		Status:          VarianceMilestoneStatusIdle,
	}
}

// VarianceMilestoneRule is a rule a variance milestone must pass. Check returns its problems, or none.
type VarianceMilestoneRule interface {
	Check(item *VarianceMilestone) []string
}

type VarianceMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ VarianceMilestoneRule = (*VarianceMilestoneCodeLengthRule)(nil)

func (v *VarianceMilestoneCodeLengthRule) Check(item *VarianceMilestone) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceMilestoneCodePrefixRule struct {
	Prefix string
}

var _ VarianceMilestoneRule = (*VarianceMilestoneCodePrefixRule)(nil)

func (v *VarianceMilestoneCodePrefixRule) Check(item *VarianceMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ VarianceMilestoneRule = (*VarianceMilestoneLabelLengthRule)(nil)

func (v *VarianceMilestoneLabelLengthRule) Check(item *VarianceMilestone) []string {
	size := len(item.Label)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceMilestoneBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceMilestoneRule = (*VarianceMilestoneBudgetRangeRule)(nil)

func (v *VarianceMilestoneBudgetRangeRule) Check(item *VarianceMilestone) []string {
	value := item.Budget
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceMilestoneActiveGuardRule struct {
	Limit float64
}

var _ VarianceMilestoneRule = (*VarianceMilestoneActiveGuardRule)(nil)

func (v *VarianceMilestoneActiveGuardRule) Check(item *VarianceMilestone) []string {
	if item.Active && item.Budget > v.Limit {
		return []string{fmt.Sprintf("budget %v exceeds %v while active", item.Budget, v.Limit)}
	}
	return []string{}
}

// VarianceMilestoneValidator runs every rule of a variance milestone.
type VarianceMilestoneValidator struct {
	Rules []VarianceMilestoneRule
}

func (v *VarianceMilestoneValidator) Validate(item *VarianceMilestone) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceMilestoneValidator) RequireValid(item *VarianceMilestone) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceMilestoneValidator) ValidateAll(items []*VarianceMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceMilestoneValidator() *VarianceMilestoneValidator {
	return &VarianceMilestoneValidator{
		Rules: []VarianceMilestoneRule{
			&VarianceMilestoneCodeLengthRule{MaxLength: 32},
			&VarianceMilestoneCodePrefixRule{Prefix: "ACM"},
			&VarianceMilestoneLabelLengthRule{MaxLength: 32},
			&VarianceMilestoneBudgetRangeRule{Min: 9.2, Max: 3803.0},
			&VarianceMilestoneActiveGuardRule{Limit: 1.3},
		},
	}
}

// VarianceMilestoneStore keeps variance milestones by code.
type VarianceMilestoneStore interface {
	Find(code string) (*VarianceMilestone, bool)
	Save(item *VarianceMilestone)
	Remove(code string) bool
	List() []*VarianceMilestone
}

// MemoryVarianceMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryVarianceMilestoneStore struct {
	Items map[string]*VarianceMilestone
	Order []string
}

var _ VarianceMilestoneStore = (*MemoryVarianceMilestoneStore)(nil)

func (m *MemoryVarianceMilestoneStore) Find(code string) (*VarianceMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceMilestoneStore) Save(item *VarianceMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceMilestoneStore) Remove(code string) bool {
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

func (m *MemoryVarianceMilestoneStore) List() []*VarianceMilestone {
	out := []*VarianceMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceMilestoneStore() VarianceMilestoneStore {
	return &MemoryVarianceMilestoneStore{Items: map[string]*VarianceMilestone{}, Order: []string{}}
}

// CachedVarianceMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedVarianceMilestoneStore struct {
	Inner  VarianceMilestoneStore
	Cache  *cache.TTLCache[*VarianceMilestone]
	Hits   int
	Misses int
}

var _ VarianceMilestoneStore = (*CachedVarianceMilestoneStore)(nil)

func (c *CachedVarianceMilestoneStore) Find(code string) (*VarianceMilestone, bool) {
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

func (c *CachedVarianceMilestoneStore) Save(item *VarianceMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceMilestoneStore) List() []*VarianceMilestone {
	return c.Inner.List()
}

func NewCachedVarianceMilestoneStore(inner VarianceMilestoneStore, ttl int, clockValue clock.Clock) VarianceMilestoneStore {
	return &CachedVarianceMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceMilestoneQuery selects variance milestones. Empty fields match all.
type VarianceMilestoneQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (v *VarianceMilestoneQuery) Matches(item *VarianceMilestone) bool {
	if v.Name != "" && text.Normalize(item.Name) != text.Normalize(v.Name) {
		return false
	}
	if item.Quantity < v.MinQuantity {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceMilestoneQuery) Apply(items []*VarianceMilestone) []*VarianceMilestone {
	matched := collections.Filter(items, func(candidate *VarianceMilestone) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceMilestones(store VarianceMilestoneStore, query *VarianceMilestoneQuery) []*VarianceMilestone {
	return query.Apply(store.List())
}

// VarianceMilestoneView how screens and exports show a variance milestone.
type VarianceMilestoneView struct {
	Code            string
	NameText        string
	Label           string
	Active          string
	Currency        string
	Budget          string
	DurationMinutes string
	Quantity        string
	StatusLabel     string
}

func ToVarianceMilestoneView(item *VarianceMilestone) *VarianceMilestoneView {
	return &VarianceMilestoneView{
		Code:            item.Code,
		NameText:        item.Name,
		Label:           item.Label,
		Active:          fmt.Sprintf("%v", item.Active),
		Currency:        text.Truncate(item.Currency, 64),
		Budget:          strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Quantity:        strconv.Itoa(item.Quantity),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceMilestoneViews(items []*VarianceMilestone) []*VarianceMilestoneView {
	views := []*VarianceMilestoneView{}
	for _, item := range items {
		views = append(views, ToVarianceMilestoneView(item))
	}
	return views
}

func SumVarianceMilestoneView(view *VarianceMilestoneView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedBudget + float64(parsedDurationMinutes) + float64(parsedQuantity), nil
}

// VarianceMilestoneReport totals of variance milestones by name.
type VarianceMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceMilestoneReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceMilestoneReport(title string, items []*VarianceMilestone, clockValue clock.Clock) *VarianceMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &VarianceMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// VarianceMilestoneDesk moves variance milestones through their life cycle and keeps a journal of what it
// did.
type VarianceMilestoneDesk struct {
	Store     VarianceMilestoneStore
	Validator *VarianceMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceMilestoneDesk) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceMilestoneDesk) Submit(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance milestone %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (v *VarianceMilestoneDesk) Complete(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance milestone %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (v *VarianceMilestoneDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceMilestoneDesk(store VarianceMilestoneStore, clockValue clock.Clock) *VarianceMilestoneDesk {
	return &VarianceMilestoneDesk{
		Store:     store,
		Validator: DefaultVarianceMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func VarianceMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergeVarianceMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeVarianceMilestoneCode puts a variance milestone code in its canonical VM- form.
func NormalizeVarianceMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VM-") {
		return clean
	}
	return fmt.Sprintf("VM-%v", strings.ReplaceAll(clean, " ", "-"))
}
