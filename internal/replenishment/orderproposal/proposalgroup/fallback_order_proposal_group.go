// Package proposalgroup holds the fallback order proposal group records of replenishment's order proposal
// work, and the rules, stores, and calculations around them.
package proposalgroup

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

// FallbackOrderProposalGroupStatus where a fallback order proposal group is in its life cycle.
type FallbackOrderProposalGroupStatus string

const (
	FallbackOrderProposalGroupStatusPlanned    FallbackOrderProposalGroupStatus = "planned"
	FallbackOrderProposalGroupStatusScheduled  FallbackOrderProposalGroupStatus = "scheduled"
	FallbackOrderProposalGroupStatusInProgress FallbackOrderProposalGroupStatus = "in_progress"
	FallbackOrderProposalGroupStatusCompleted  FallbackOrderProposalGroupStatus = "completed"
	FallbackOrderProposalGroupStatusCancelled  FallbackOrderProposalGroupStatus = "cancelled"
)

// FallbackOrderProposalGroup is the record of a fallback order proposal group and its current status.
type FallbackOrderProposalGroup struct {
	Code         string
	Name         string
	Aisle        string
	Checksum     string
	Locale       string
	BatchSize    int
	GraceDays    int
	ReorderPoint int
	DiscountRate float64
	LeadTimeDays int
	Status       FallbackOrderProposalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackOrderProposalGroup) IsTerminal() bool {
	switch f.Status {
	case FallbackOrderProposalGroupStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackOrderProposalGroup) CanMoveTo(next FallbackOrderProposalGroupStatus) bool {
	switch f.Status {
	case FallbackOrderProposalGroupStatusPlanned:
		switch next {
		case FallbackOrderProposalGroupStatusCompleted, FallbackOrderProposalGroupStatusCancelled:
			return true
		}
		return false
	case FallbackOrderProposalGroupStatusScheduled:
		return next == FallbackOrderProposalGroupStatusInProgress || next == FallbackOrderProposalGroupStatusCompleted
	case FallbackOrderProposalGroupStatusInProgress:
		return next == FallbackOrderProposalGroupStatusCancelled
	case FallbackOrderProposalGroupStatusCompleted:
		return next == FallbackOrderProposalGroupStatusCancelled
	}
	return false
}

func (f *FallbackOrderProposalGroup) MoveTo(next FallbackOrderProposalGroupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback order proposal group %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackOrderProposalGroup) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FallbackOrderProposalGroup) NetExposure() float64 {
	return math.Round(float64(f.BatchSize)*float64(f.ReorderPoint)*100) / 100
}

func (f *FallbackOrderProposalGroup) Copy() *FallbackOrderProposalGroup {
	return &FallbackOrderProposalGroup{
		Code:         f.Code,
		Name:         f.Name,
		Aisle:        f.Aisle,
		Checksum:     f.Checksum,
		Locale:       f.Locale,
		BatchSize:    f.BatchSize,
		GraceDays:    f.GraceDays,
		ReorderPoint: f.ReorderPoint,
		DiscountRate: f.DiscountRate,
		LeadTimeDays: f.LeadTimeDays,
		Status:       f.Status,
	}
}

func (f *FallbackOrderProposalGroup) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFallbackOrderProposalGroup starts a fallback order proposal group in status planned.
func NewFallbackOrderProposalGroup(code string, name string) *FallbackOrderProposalGroup {
	return &FallbackOrderProposalGroup{
		Code:         code,
		Name:         name,
		Aisle:        "",
		Checksum:     "",
		Locale:       "",
		BatchSize:    0,
		GraceDays:    0,
		ReorderPoint: 0,
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Status:       FallbackOrderProposalGroupStatusPlanned,
	}
}

// FallbackOrderProposalGroupRule is a rule a fallback order proposal group must pass. Check returns its
// problems, or none.
type FallbackOrderProposalGroupRule interface {
	Check(item *FallbackOrderProposalGroup) []string
}

type FallbackOrderProposalGroupNameLengthRule struct {
	MaxLength int
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupNameLengthRule)(nil)

func (f *FallbackOrderProposalGroupNameLengthRule) Check(item *FallbackOrderProposalGroup) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackOrderProposalGroupBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupBatchSizeRangeRule)(nil)

func (f *FallbackOrderProposalGroupBatchSizeRangeRule) Check(item *FallbackOrderProposalGroup) []string {
	value := item.BatchSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackOrderProposalGroupAisleLengthRule struct {
	MaxLength int
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupAisleLengthRule)(nil)

func (f *FallbackOrderProposalGroupAisleLengthRule) Check(item *FallbackOrderProposalGroup) []string {
	size := len(item.Aisle)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackOrderProposalGroupDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupDiscountRateRangeRule)(nil)

func (f *FallbackOrderProposalGroupDiscountRateRangeRule) Check(item *FallbackOrderProposalGroup) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackOrderProposalGroupCodeLengthRule struct {
	MaxLength int
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupCodeLengthRule)(nil)

func (f *FallbackOrderProposalGroupCodeLengthRule) Check(item *FallbackOrderProposalGroup) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackOrderProposalGroupGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ FallbackOrderProposalGroupRule = (*FallbackOrderProposalGroupGraceDaysRangeRule)(nil)

func (f *FallbackOrderProposalGroupGraceDaysRangeRule) Check(item *FallbackOrderProposalGroup) []string {
	value := item.GraceDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FallbackOrderProposalGroupValidator runs every rule of a fallback order proposal group.
type FallbackOrderProposalGroupValidator struct {
	Rules []FallbackOrderProposalGroupRule
}

func (f *FallbackOrderProposalGroupValidator) Validate(item *FallbackOrderProposalGroup) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackOrderProposalGroupValidator) RequireValid(item *FallbackOrderProposalGroup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackOrderProposalGroupValidator) ValidateAll(items []*FallbackOrderProposalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackOrderProposalGroupValidator() *FallbackOrderProposalGroupValidator {
	return &FallbackOrderProposalGroupValidator{
		Rules: []FallbackOrderProposalGroupRule{
			&FallbackOrderProposalGroupNameLengthRule{MaxLength: 64},
			&FallbackOrderProposalGroupBatchSizeRangeRule{Min: 16, Max: 32},
			&FallbackOrderProposalGroupAisleLengthRule{MaxLength: 120},
			&FallbackOrderProposalGroupDiscountRateRangeRule{Min: 0.8, Max: 4324.7},
			&FallbackOrderProposalGroupCodeLengthRule{MaxLength: 1000},
			&FallbackOrderProposalGroupGraceDaysRangeRule{Min: 32, Max: 86400},
		},
	}
}

// FallbackOrderProposalGroupStore keeps fallback order proposal groups by code.
type FallbackOrderProposalGroupStore interface {
	Find(code string) (*FallbackOrderProposalGroup, bool)
	Save(item *FallbackOrderProposalGroup)
	Remove(code string) bool
	List() []*FallbackOrderProposalGroup
}

// MemoryFallbackOrderProposalGroupStore keeps records in memory, in the order they were first saved.
type MemoryFallbackOrderProposalGroupStore struct {
	Items map[string]*FallbackOrderProposalGroup
	Order []string
}

var _ FallbackOrderProposalGroupStore = (*MemoryFallbackOrderProposalGroupStore)(nil)

func (m *MemoryFallbackOrderProposalGroupStore) Find(code string) (*FallbackOrderProposalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackOrderProposalGroupStore) Save(item *FallbackOrderProposalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackOrderProposalGroupStore) Remove(code string) bool {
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

func (m *MemoryFallbackOrderProposalGroupStore) List() []*FallbackOrderProposalGroup {
	out := []*FallbackOrderProposalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackOrderProposalGroupStore() FallbackOrderProposalGroupStore {
	return &MemoryFallbackOrderProposalGroupStore{
		Items: map[string]*FallbackOrderProposalGroup{},
		Order: []string{},
	}
}

// CachedFallbackOrderProposalGroupStore serves reads from a short-lived cache in front of another store.
type CachedFallbackOrderProposalGroupStore struct {
	Inner  FallbackOrderProposalGroupStore
	Cache  *cache.TTLCache[*FallbackOrderProposalGroup]
	Hits   int
	Misses int
}

var _ FallbackOrderProposalGroupStore = (*CachedFallbackOrderProposalGroupStore)(nil)

func (c *CachedFallbackOrderProposalGroupStore) Find(code string) (*FallbackOrderProposalGroup, bool) {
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

func (c *CachedFallbackOrderProposalGroupStore) Save(item *FallbackOrderProposalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackOrderProposalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackOrderProposalGroupStore) List() []*FallbackOrderProposalGroup {
	return c.Inner.List()
}

func NewCachedFallbackOrderProposalGroupStore(inner FallbackOrderProposalGroupStore, ttl int, clockValue clock.Clock) FallbackOrderProposalGroupStore {
	return &CachedFallbackOrderProposalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackOrderProposalGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackOrderProposalGroupQuery selects fallback order proposal groups. Empty fields match all.
type FallbackOrderProposalGroupQuery struct {
	Locale       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (f *FallbackOrderProposalGroupQuery) Matches(item *FallbackOrderProposalGroup) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.BatchSize < f.MinBatchSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackOrderProposalGroupQuery) Apply(items []*FallbackOrderProposalGroup) []*FallbackOrderProposalGroup {
	matched := collections.Filter(items, func(candidate *FallbackOrderProposalGroup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackOrderProposalGroups(store FallbackOrderProposalGroupStore, query *FallbackOrderProposalGroupQuery) []*FallbackOrderProposalGroup {
	return query.Apply(store.List())
}

// FallbackOrderProposalGroupView how screens and exports show a fallback order proposal group.
type FallbackOrderProposalGroupView struct {
	CodeText     string
	Name         string
	Aisle        string
	Checksum     string
	LocaleText   string
	BatchSize    string
	GraceDays    string
	ReorderPoint string
	DiscountRate string
	LeadTimeDays string
	StatusLabel  string
}

func ToFallbackOrderProposalGroupView(item *FallbackOrderProposalGroup) *FallbackOrderProposalGroupView {
	return &FallbackOrderProposalGroupView{
		CodeText:     text.Truncate(item.Code, 120),
		Name:         item.Name,
		Aisle:        item.Aisle,
		Checksum:     item.Checksum,
		LocaleText:   item.Locale,
		BatchSize:    strconv.Itoa(item.BatchSize),
		GraceDays:    strconv.Itoa(item.GraceDays),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackOrderProposalGroupViews(items []*FallbackOrderProposalGroup) []*FallbackOrderProposalGroupView {
	views := []*FallbackOrderProposalGroupView{}
	for _, item := range items {
		views = append(views, ToFallbackOrderProposalGroupView(item))
	}
	return views
}

func SumFallbackOrderProposalGroupView(view *FallbackOrderProposalGroupView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedGraceDays) + float64(parsedReorderPoint), nil
}

// FallbackOrderProposalGroupDesk moves fallback order proposal groups through their life cycle and keeps a
// journal of what it did.
type FallbackOrderProposalGroupDesk struct {
	Store     FallbackOrderProposalGroupStore
	Validator *FallbackOrderProposalGroupValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FallbackOrderProposalGroupDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackOrderProposalGroupDesk) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback order proposal group %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackOrderProposalGroupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FallbackOrderProposalGroupDesk) Complete(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback order proposal group %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackOrderProposalGroupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FallbackOrderProposalGroupDesk) ReviewStale(cutoff int) int {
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

func NewFallbackOrderProposalGroupDesk(store FallbackOrderProposalGroupStore, clockValue clock.Clock) *FallbackOrderProposalGroupDesk {
	return &FallbackOrderProposalGroupDesk{
		Store:     store,
		Validator: DefaultFallbackOrderProposalGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func FallbackOrderProposalGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeFallbackOrderProposalGroupCode puts a fallback order proposal group code in its canonical FOPG-
// form.
func NormalizeFallbackOrderProposalGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FOPG-") {
		return clean
	}
	return fmt.Sprintf("FOPG-%v", strings.ReplaceAll(clean, " ", "-"))
}
