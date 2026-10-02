package variance

import (
	"fmt"
	"maps"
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

// FacingGroupStatus where a facing group is in its life cycle.
type FacingGroupStatus string

const (
	FacingGroupStatusIdle     FacingGroupStatus = "idle"
	FacingGroupStatusWarming  FacingGroupStatus = "warming"
	FacingGroupStatusReady    FacingGroupStatus = "ready"
	FacingGroupStatusDraining FacingGroupStatus = "draining"
	FacingGroupStatusStopped  FacingGroupStatus = "stopped"
)

// FacingGroup is the record of a facing group and its current status.
type FacingGroup struct {
	Code       string
	Label      string
	WindowDays int
	SKU        string
	Reviewer   string
	Archived   bool
	Status     FacingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingGroup) IsTerminal() bool {
	switch f.Status {
	case FacingGroupStatusStopped:
		return true
	}
	return false
}

func (f *FacingGroup) CanMoveTo(next FacingGroupStatus) bool {
	switch f.Status {
	case FacingGroupStatusIdle:
		switch next {
		case FacingGroupStatusStopped:
			return true
		}
		return false
	case FacingGroupStatusWarming:
		switch next {
		case FacingGroupStatusStopped:
			return true
		}
		return false
	case FacingGroupStatusReady:
		return next == FacingGroupStatusStopped
	case FacingGroupStatusDraining:
		switch next {
		case FacingGroupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FacingGroup) MoveTo(next FacingGroupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing group %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "facing group", f.Code)
}

func (f *FacingGroup) MeasuredValue() float64 {
	return float64(f.WindowDays)
}

func (f *FacingGroup) Copy() *FacingGroup {
	return &FacingGroup{
		Code:       f.Code,
		Label:      f.Label,
		WindowDays: f.WindowDays,
		SKU:        f.SKU,
		Reviewer:   f.Reviewer,
		Archived:   f.Archived,
		Status:     f.Status,
	}
}

func (f *FacingGroup) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingGroup starts a facing group in status idle.
func NewFacingGroup(code string, label string) *FacingGroup {
	return &FacingGroup{
		Code:       code,
		Label:      label,
		WindowDays: 0,
		SKU:        "",
		Reviewer:   "",
		Archived:   false,
		Status:     FacingGroupStatusIdle,
	}
}

// FacingGroupRule is a rule a facing group must pass. Check returns its problems, or none.
type FacingGroupRule interface {
	Check(item *FacingGroup) []string
}

type FacingGroupSKULengthRule struct {
	MaxLength int
}

var _ FacingGroupRule = (*FacingGroupSKULengthRule)(nil)

func (f *FacingGroupSKULengthRule) Check(item *FacingGroup) []string {
	size := len(item.SKU)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingGroupWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ FacingGroupRule = (*FacingGroupWindowDaysRangeRule)(nil)

func (f *FacingGroupWindowDaysRangeRule) Check(item *FacingGroup) []string {
	value := item.WindowDays
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, f.Max))
	}
	return problems
}

type FacingGroupRequiredReviewerRule struct {
	Message string
}

var _ FacingGroupRule = (*FacingGroupRequiredReviewerRule)(nil)

func (f *FacingGroupRequiredReviewerRule) Check(item *FacingGroup) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingGroupCodePrefixRule struct {
	Prefix string
}

var _ FacingGroupRule = (*FacingGroupCodePrefixRule)(nil)

func (f *FacingGroupCodePrefixRule) Check(item *FacingGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingGroupCodeLengthRule struct {
	MaxLength int
}

var _ FacingGroupRule = (*FacingGroupCodeLengthRule)(nil)

func (f *FacingGroupCodeLengthRule) Check(item *FacingGroup) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingGroupRequiredSKURule struct {
	Message string
}

var _ FacingGroupRule = (*FacingGroupRequiredSKURule)(nil)

func (f *FacingGroupRequiredSKURule) Check(item *FacingGroup) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingGroupValidator runs every rule of a facing group.
type FacingGroupValidator struct {
	Rules []FacingGroupRule
}

func (f *FacingGroupValidator) Validate(item *FacingGroup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingGroupValidator) RequireValid(item *FacingGroup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingGroupValidator) ValidateAll(items []*FacingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingGroupValidator() *FacingGroupValidator {
	return &FacingGroupValidator{
		Rules: []FacingGroupRule{
			&FacingGroupSKULengthRule{MaxLength: 255},
			&FacingGroupWindowDaysRangeRule{Min: 16, Max: 1000},
			&FacingGroupRequiredReviewerRule{Message: "facing group needs a value"},
			&FacingGroupCodePrefixRule{Prefix: "Q"},
			&FacingGroupCodeLengthRule{MaxLength: 120},
			&FacingGroupRequiredSKURule{Message: "facing group needs an entry"},
		},
	}
}

// FacingGroupStore keeps facing groups by code.
type FacingGroupStore interface {
	Find(code string) (*FacingGroup, bool)
	Save(item *FacingGroup)
	Remove(code string) bool
	List() []*FacingGroup
}

// MemoryFacingGroupStore keeps records in memory, in the order they were first saved.
type MemoryFacingGroupStore struct {
	Items map[string]*FacingGroup
	Order []string
}

var _ FacingGroupStore = (*MemoryFacingGroupStore)(nil)

func (m *MemoryFacingGroupStore) Find(code string) (*FacingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingGroupStore) Save(item *FacingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingGroupStore) Remove(code string) bool {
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

func (m *MemoryFacingGroupStore) List() []*FacingGroup {
	out := []*FacingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingGroupStore() FacingGroupStore {
	return &MemoryFacingGroupStore{Items: map[string]*FacingGroup{}, Order: []string{}}
}

// CachedFacingGroupStore serves reads from a short-lived cache in front of another store.
type CachedFacingGroupStore struct {
	Inner  FacingGroupStore
	Cache  *cache.TTLCache[*FacingGroup]
	Hits   int
	Misses int
}

var _ FacingGroupStore = (*CachedFacingGroupStore)(nil)

func (c *CachedFacingGroupStore) Find(code string) (*FacingGroup, bool) {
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

func (c *CachedFacingGroupStore) Save(item *FacingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingGroupStore) List() []*FacingGroup {
	return c.Inner.List()
}

func NewCachedFacingGroupStore(inner FacingGroupStore, ttl int, clockValue clock.Clock) FacingGroupStore {
	return &CachedFacingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingGroupQuery selects facing groups. Empty fields match all.
type FacingGroupQuery struct {
	Label         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (f *FacingGroupQuery) Matches(item *FacingGroup) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.WindowDays < f.MinWindowDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingGroupQuery) Apply(items []*FacingGroup) []*FacingGroup {
	matched := collections.Filter(items, func(candidate *FacingGroup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingGroups(store FacingGroupStore, query *FacingGroupQuery) []*FacingGroup {
	return query.Apply(store.List())
}

// FacingGroupView how screens and exports show a facing group.
type FacingGroupView struct {
	Code        string
	Label       string
	WindowDays  string
	SKU         string
	Reviewer    string
	Archived    string
	StatusLabel string
}

func ToFacingGroupView(item *FacingGroup) *FacingGroupView {
	return &FacingGroupView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 80),
		WindowDays:  strconv.Itoa(item.WindowDays),
		SKU:         text.Truncate(item.SKU, 64),
		Reviewer:    item.Reviewer,
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFacingGroupViews(items []*FacingGroup) []*FacingGroupView {
	views := []*FacingGroupView{}
	for _, item := range items {
		views = append(views, ToFacingGroupView(item))
	}
	return views
}

func SumFacingGroupView(view *FacingGroupView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// FacingGroupReport totals of facing groups by label.
type FacingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingGroupReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingGroupReport(title string, items []*FacingGroup, clockValue clock.Clock) *FacingGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &FacingGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingGroupService moves facing groups through their life cycle and keeps a journal of what it did.
type FacingGroupService struct {
	Store     FacingGroupStore
	Validator *FacingGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FacingGroupService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingGroupService) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing group %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingGroupStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FacingGroupService) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing group %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingGroupStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FacingGroupService) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingGroupService(store FacingGroupStore, clockValue clock.Clock) *FacingGroupService {
	return &FacingGroupService{
		Store:     store,
		Validator: DefaultFacingGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// FacingGroupBudgetFit counts how many amounts fit in a budget of 49058.0, in order.
func FacingGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49058.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFacingGroupCode puts a facing group code in its canonical FG- form.
func NormalizeFacingGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FG-") {
		return clean
	}
	return fmt.Sprintf("FG-%v", strings.ReplaceAll(clean, " ", "-"))
}
