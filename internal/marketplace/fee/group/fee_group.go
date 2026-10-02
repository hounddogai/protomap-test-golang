// Package group holds the fee group records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeGroupStatus where a fee group is in its life cycle.
type FeeGroupStatus string

const (
	FeeGroupStatusProposed  FeeGroupStatus = "proposed"
	FeeGroupStatusApproved  FeeGroupStatus = "approved"
	FeeGroupStatusRejected  FeeGroupStatus = "rejected"
	FeeGroupStatusWithdrawn FeeGroupStatus = "withdrawn"
)

// FeeGroup is a fee group as the fee team keeps it.
type FeeGroup struct {
	Code         string
	Label        string
	WindowDays   int
	Cost         float64
	ReorderPoint int
	ShelfCode    string
	Locale       string
	Sequence     int
	Maximum      float64
	Status       FeeGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeGroup) IsTerminal() bool {
	switch f.Status {
	case FeeGroupStatusWithdrawn:
		return true
	}
	return false
}

func (f *FeeGroup) CanMoveTo(next FeeGroupStatus) bool {
	switch f.Status {
	case FeeGroupStatusProposed:
		return next == FeeGroupStatusApproved || next == FeeGroupStatusWithdrawn
	case FeeGroupStatusApproved:
		switch next {
		case FeeGroupStatusRejected, FeeGroupStatusWithdrawn:
			return true
		}
		return false
	case FeeGroupStatusRejected:
		switch next {
		case FeeGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FeeGroup) MoveTo(next FeeGroupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee group %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fee group", f.Code)
}

func (f *FeeGroup) WeightedExposure() float64 {
	return math.Round((float64(f.WindowDays)-f.Maximum)*100) / 100
}

func (f *FeeGroup) Copy() *FeeGroup {
	return &FeeGroup{
		Code:         f.Code,
		Label:        f.Label,
		WindowDays:   f.WindowDays,
		Cost:         f.Cost,
		ReorderPoint: f.ReorderPoint,
		ShelfCode:    f.ShelfCode,
		Locale:       f.Locale,
		Sequence:     f.Sequence,
		Maximum:      f.Maximum,
		Status:       f.Status,
	}
}

func (f *FeeGroup) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFeeGroup starts a fee group in status proposed.
func NewFeeGroup(code string, label string) *FeeGroup {
	return &FeeGroup{
		Code:         code,
		Label:        label,
		WindowDays:   0,
		Cost:         0.0,
		ReorderPoint: 0,
		ShelfCode:    "",
		Locale:       "",
		Sequence:     0,
		Maximum:      0.0,
		Status:       FeeGroupStatusProposed,
	}
}

// FeeGroupRule is a rule a fee group must pass. Check returns its problems, or none.
type FeeGroupRule interface {
	Check(item *FeeGroup) []string
}

type FeeGroupLocaleLengthRule struct {
	MaxLength int
}

var _ FeeGroupRule = (*FeeGroupLocaleLengthRule)(nil)

func (f *FeeGroupLocaleLengthRule) Check(item *FeeGroup) []string {
	size := len(item.Locale)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeGroupWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ FeeGroupRule = (*FeeGroupWindowDaysRangeRule)(nil)

func (f *FeeGroupWindowDaysRangeRule) Check(item *FeeGroup) []string {
	value := item.WindowDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeGroupCostRangeRule struct {
	Min float64
	Max float64
}

var _ FeeGroupRule = (*FeeGroupCostRangeRule)(nil)

func (f *FeeGroupCostRangeRule) Check(item *FeeGroup) []string {
	value := item.Cost
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeGroupRequiredLocaleRule struct {
	Message string
}

var _ FeeGroupRule = (*FeeGroupRequiredLocaleRule)(nil)

func (f *FeeGroupRequiredLocaleRule) Check(item *FeeGroup) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeGroupRequiredShelfCodeRule struct {
	Message string
}

var _ FeeGroupRule = (*FeeGroupRequiredShelfCodeRule)(nil)

func (f *FeeGroupRequiredShelfCodeRule) Check(item *FeeGroup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeGroupValidator runs every rule of a fee group.
type FeeGroupValidator struct {
	Rules []FeeGroupRule
}

func (f *FeeGroupValidator) Validate(item *FeeGroup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeGroupValidator) RequireValid(item *FeeGroup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeGroupValidator) ValidateAll(items []*FeeGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeGroupValidator() *FeeGroupValidator {
	return &FeeGroupValidator{
		Rules: []FeeGroupRule{
			&FeeGroupLocaleLengthRule{MaxLength: 120},
			&FeeGroupWindowDaysRangeRule{Min: 64, Max: 3600},
			&FeeGroupCostRangeRule{Min: 6.8, Max: 2940.1},
			&FeeGroupRequiredLocaleRule{Message: "fee group needs an entry"},
			&FeeGroupRequiredShelfCodeRule{Message: "fee group needs an entry"},
		},
	}
}

// FeeGroupStore keeps fee groups by code.
type FeeGroupStore interface {
	Find(code string) (*FeeGroup, bool)
	Save(item *FeeGroup)
	Remove(code string) bool
	List() []*FeeGroup
}

// MemoryFeeGroupStore keeps records in memory, in the order they were first saved.
type MemoryFeeGroupStore struct {
	Items map[string]*FeeGroup
	Order []string
}

var _ FeeGroupStore = (*MemoryFeeGroupStore)(nil)

func (m *MemoryFeeGroupStore) Find(code string) (*FeeGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeGroupStore) Save(item *FeeGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeGroupStore) Remove(code string) bool {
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

func (m *MemoryFeeGroupStore) List() []*FeeGroup {
	out := []*FeeGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeGroupStore() FeeGroupStore {
	return &MemoryFeeGroupStore{Items: map[string]*FeeGroup{}, Order: []string{}}
}

// CachedFeeGroupStore serves reads from a short-lived cache in front of another store.
type CachedFeeGroupStore struct {
	Inner  FeeGroupStore
	Cache  *cache.TTLCache[*FeeGroup]
	Hits   int
	Misses int
}

var _ FeeGroupStore = (*CachedFeeGroupStore)(nil)

func (c *CachedFeeGroupStore) Find(code string) (*FeeGroup, bool) {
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

func (c *CachedFeeGroupStore) Save(item *FeeGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeGroupStore) List() []*FeeGroup {
	return c.Inner.List()
}

func NewCachedFeeGroupStore(inner FeeGroupStore, ttl int, clockValue clock.Clock) FeeGroupStore {
	return &CachedFeeGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeGroupQuery selects fee groups. Empty fields match all.
type FeeGroupQuery struct {
	Locale      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (f *FeeGroupQuery) Matches(item *FeeGroup) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Sequence < f.MinSequence {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeGroupQuery) Apply(items []*FeeGroup) []*FeeGroup {
	matched := collections.Filter(items, func(candidate *FeeGroup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeGroups(store FeeGroupStore, query *FeeGroupQuery) []*FeeGroup {
	return query.Apply(store.List())
}

// FeeGroupView how screens and exports show a fee group.
type FeeGroupView struct {
	CodeText     string
	LabelText    string
	WindowDays   string
	CostText     string
	ReorderPoint string
	ShelfCode    string
	LocaleText   string
	Sequence     string
	Maximum      string
	StatusLabel  string
}

func ToFeeGroupView(item *FeeGroup) *FeeGroupView {
	return &FeeGroupView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		WindowDays:   strconv.Itoa(item.WindowDays),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		ShelfCode:    item.ShelfCode,
		LocaleText:   item.Locale,
		Sequence:     strconv.Itoa(item.Sequence),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeGroupViews(items []*FeeGroup) []*FeeGroupView {
	views := []*FeeGroupView{}
	for _, item := range items {
		views = append(views, ToFeeGroupView(item))
	}
	return views
}

func SumFeeGroupView(view *FeeGroupView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedWindowDays) + parsedCost + float64(parsedReorderPoint), nil
}

// FeeGroupDesk moves fee groups through their life cycle and keeps a journal of what it did.
type FeeGroupDesk struct {
	Store     FeeGroupStore
	Validator *FeeGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FeeGroupDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeGroupDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee group %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeGroupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FeeGroupDesk) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee group %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeGroupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FeeGroupDesk) Sweep(cutoff int) int {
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

func NewFeeGroupDesk(store FeeGroupStore, clockValue clock.Clock) *FeeGroupDesk {
	return &FeeGroupDesk{
		Store:     store,
		Validator: DefaultFeeGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeFeeGroupCode puts a fee group code in its canonical FG- form.
func NormalizeFeeGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FG-") {
		return clean
	}
	return fmt.Sprintf("FG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FeeGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeFeeGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeeGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
