package allocation

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyCashDrawerScheduleStatus where a legacy cash drawer schedule is in its life cycle.
type LegacyCashDrawerScheduleStatus string

const (
	LegacyCashDrawerScheduleStatusCreated   LegacyCashDrawerScheduleStatus = "created"
	LegacyCashDrawerScheduleStatusValidated LegacyCashDrawerScheduleStatus = "validated"
	LegacyCashDrawerScheduleStatusPublished LegacyCashDrawerScheduleStatus = "published"
	LegacyCashDrawerScheduleStatusRetired   LegacyCashDrawerScheduleStatus = "retired"
)

// LegacyCashDrawerSchedule is the record of a legacy cash drawer schedule and its current status.
type LegacyCashDrawerSchedule struct {
	Code     string
	Name     string
	Discount float64
	VendorID string
	Region   string
	Status   LegacyCashDrawerScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCashDrawerSchedule) IsTerminal() bool {
	switch l.Status {
	case LegacyCashDrawerScheduleStatusRetired:
		return true
	}
	return false
}

func (l *LegacyCashDrawerSchedule) CanMoveTo(next LegacyCashDrawerScheduleStatus) bool {
	switch l.Status {
	case LegacyCashDrawerScheduleStatusCreated:
		switch next {
		case LegacyCashDrawerScheduleStatusRetired:
			return true
		}
		return false
	case LegacyCashDrawerScheduleStatusValidated:
		switch next {
		case LegacyCashDrawerScheduleStatusRetired:
			return true
		}
		return false
	case LegacyCashDrawerScheduleStatusPublished:
		switch next {
		case LegacyCashDrawerScheduleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCashDrawerSchedule) MoveTo(next LegacyCashDrawerScheduleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy cash drawer schedule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyCashDrawerSchedule) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyCashDrawerSchedule) MeasuredValue() float64 {
	return l.Discount
}

func (l *LegacyCashDrawerSchedule) Copy() *LegacyCashDrawerSchedule {
	return &LegacyCashDrawerSchedule{
		Code:     l.Code,
		Name:     l.Name,
		Discount: l.Discount,
		VendorID: l.VendorID,
		Region:   l.Region,
		Status:   l.Status,
	}
}

func (l *LegacyCashDrawerSchedule) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLegacyCashDrawerSchedule starts a legacy cash drawer schedule in status created.
func NewLegacyCashDrawerSchedule(code string, name string) *LegacyCashDrawerSchedule {
	return &LegacyCashDrawerSchedule{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		VendorID: "",
		Region:   "",
		Status:   LegacyCashDrawerScheduleStatusCreated,
	}
}

// LegacyCashDrawerScheduleRule is a rule a legacy cash drawer schedule must pass. Check returns its problems,
// or none.
type LegacyCashDrawerScheduleRule interface {
	Check(item *LegacyCashDrawerSchedule) []string
}

type LegacyCashDrawerScheduleRequiredNameRule struct {
	Message string
}

var _ LegacyCashDrawerScheduleRule = (*LegacyCashDrawerScheduleRequiredNameRule)(nil)

func (l *LegacyCashDrawerScheduleRequiredNameRule) Check(item *LegacyCashDrawerSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCashDrawerScheduleNameLengthRule struct {
	MaxLength int
}

var _ LegacyCashDrawerScheduleRule = (*LegacyCashDrawerScheduleNameLengthRule)(nil)

func (l *LegacyCashDrawerScheduleNameLengthRule) Check(item *LegacyCashDrawerSchedule) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyCashDrawerScheduleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyCashDrawerScheduleRule = (*LegacyCashDrawerScheduleDiscountRangeRule)(nil)

func (l *LegacyCashDrawerScheduleDiscountRangeRule) Check(item *LegacyCashDrawerSchedule) []string {
	value := item.Discount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyCashDrawerScheduleRegionLengthRule struct {
	MaxLength int
}

var _ LegacyCashDrawerScheduleRule = (*LegacyCashDrawerScheduleRegionLengthRule)(nil)

func (l *LegacyCashDrawerScheduleRegionLengthRule) Check(item *LegacyCashDrawerSchedule) []string {
	size := len(item.Region)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyCashDrawerScheduleValidator runs every rule of a legacy cash drawer schedule.
type LegacyCashDrawerScheduleValidator struct {
	Rules []LegacyCashDrawerScheduleRule
}

func (l *LegacyCashDrawerScheduleValidator) Validate(item *LegacyCashDrawerSchedule) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyCashDrawerScheduleValidator) RequireValid(item *LegacyCashDrawerSchedule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCashDrawerScheduleValidator) ValidateAll(items []*LegacyCashDrawerSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCashDrawerScheduleValidator() *LegacyCashDrawerScheduleValidator {
	return &LegacyCashDrawerScheduleValidator{
		Rules: []LegacyCashDrawerScheduleRule{
			&LegacyCashDrawerScheduleRequiredNameRule{Message: "legacy cash drawer schedule needs this field"},
			&LegacyCashDrawerScheduleNameLengthRule{MaxLength: 32},
			&LegacyCashDrawerScheduleDiscountRangeRule{Min: 7.9, Max: 2807.6},
			&LegacyCashDrawerScheduleRegionLengthRule{MaxLength: 120},
		},
	}
}

// LegacyCashDrawerScheduleStore keeps legacy cash drawer schedules by code.
type LegacyCashDrawerScheduleStore interface {
	Find(code string) (*LegacyCashDrawerSchedule, bool)
	Save(item *LegacyCashDrawerSchedule)
	Remove(code string) bool
	List() []*LegacyCashDrawerSchedule
}

// MemoryLegacyCashDrawerScheduleStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCashDrawerScheduleStore struct {
	Items map[string]*LegacyCashDrawerSchedule
	Order []string
}

var _ LegacyCashDrawerScheduleStore = (*MemoryLegacyCashDrawerScheduleStore)(nil)

func (m *MemoryLegacyCashDrawerScheduleStore) Find(code string) (*LegacyCashDrawerSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCashDrawerScheduleStore) Save(item *LegacyCashDrawerSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCashDrawerScheduleStore) Remove(code string) bool {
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

func (m *MemoryLegacyCashDrawerScheduleStore) List() []*LegacyCashDrawerSchedule {
	out := []*LegacyCashDrawerSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCashDrawerScheduleStore() LegacyCashDrawerScheduleStore {
	return &MemoryLegacyCashDrawerScheduleStore{
		Items: map[string]*LegacyCashDrawerSchedule{},
		Order: []string{},
	}
}

// CachedLegacyCashDrawerScheduleStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCashDrawerScheduleStore struct {
	Inner  LegacyCashDrawerScheduleStore
	Cache  *cache.TTLCache[*LegacyCashDrawerSchedule]
	Hits   int
	Misses int
}

var _ LegacyCashDrawerScheduleStore = (*CachedLegacyCashDrawerScheduleStore)(nil)

func (c *CachedLegacyCashDrawerScheduleStore) Find(code string) (*LegacyCashDrawerSchedule, bool) {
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

func (c *CachedLegacyCashDrawerScheduleStore) Save(item *LegacyCashDrawerSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCashDrawerScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCashDrawerScheduleStore) List() []*LegacyCashDrawerSchedule {
	return c.Inner.List()
}

func NewCachedLegacyCashDrawerScheduleStore(inner LegacyCashDrawerScheduleStore, ttl int, clockValue clock.Clock) LegacyCashDrawerScheduleStore {
	return &CachedLegacyCashDrawerScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCashDrawerSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCashDrawerScheduleQuery selects legacy cash drawer schedules. Empty fields match all.
type LegacyCashDrawerScheduleQuery struct {
	Region      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (l *LegacyCashDrawerScheduleQuery) Matches(item *LegacyCashDrawerSchedule) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Discount < l.MinDiscount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCashDrawerScheduleQuery) Apply(items []*LegacyCashDrawerSchedule) []*LegacyCashDrawerSchedule {
	matched := collections.Filter(items, func(candidate *LegacyCashDrawerSchedule) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCashDrawerSchedules(store LegacyCashDrawerScheduleStore, query *LegacyCashDrawerScheduleQuery) []*LegacyCashDrawerSchedule {
	return query.Apply(store.List())
}

// LegacyCashDrawerScheduleView how screens and exports show a legacy cash drawer schedule.
type LegacyCashDrawerScheduleView struct {
	CodeText    string
	Name        string
	Discount    string
	VendorID    string
	Region      string
	StatusLabel string
}

func ToLegacyCashDrawerScheduleView(item *LegacyCashDrawerSchedule) *LegacyCashDrawerScheduleView {
	return &LegacyCashDrawerScheduleView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 40),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		VendorID:    item.VendorID,
		Region:      text.Truncate(item.Region, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyCashDrawerScheduleViews(items []*LegacyCashDrawerSchedule) []*LegacyCashDrawerScheduleView {
	views := []*LegacyCashDrawerScheduleView{}
	for _, item := range items {
		views = append(views, ToLegacyCashDrawerScheduleView(item))
	}
	return views
}

func SumLegacyCashDrawerScheduleView(view *LegacyCashDrawerScheduleView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// LegacyCashDrawerScheduleWorkflow moves legacy cash drawer schedules through their life cycle and keeps a
// journal of what it did.
type LegacyCashDrawerScheduleWorkflow struct {
	Store     LegacyCashDrawerScheduleStore
	Validator *LegacyCashDrawerScheduleValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyCashDrawerScheduleWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyCashDrawerScheduleWorkflow) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy cash drawer schedule %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyCashDrawerScheduleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LegacyCashDrawerScheduleWorkflow) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy cash drawer schedule %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyCashDrawerScheduleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LegacyCashDrawerScheduleWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyCashDrawerScheduleWorkflow(store LegacyCashDrawerScheduleStore, clockValue clock.Clock) *LegacyCashDrawerScheduleWorkflow {
	return &LegacyCashDrawerScheduleWorkflow{
		Store:     store,
		Validator: DefaultLegacyCashDrawerScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LegacyCashDrawerScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func MergeLegacyCashDrawerScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLegacyCashDrawerScheduleCode puts a legacy cash drawer schedule code in its canonical LCDS- form.
func NormalizeLegacyCashDrawerScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCDS-") {
		return clean
	}
	return fmt.Sprintf("LCDS-%v", strings.ReplaceAll(clean, " ", "-"))
}
