package rule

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

// ScheduledFacingAuditStatus where a scheduled facing audit is in its life cycle.
type ScheduledFacingAuditStatus string

const (
	ScheduledFacingAuditStatusOpen     ScheduledFacingAuditStatus = "open"
	ScheduledFacingAuditStatusInReview ScheduledFacingAuditStatus = "in_review"
	ScheduledFacingAuditStatusResolved ScheduledFacingAuditStatus = "resolved"
	ScheduledFacingAuditStatusReopened ScheduledFacingAuditStatus = "reopened"
	ScheduledFacingAuditStatusArchived ScheduledFacingAuditStatus = "archived"
)

// ScheduledFacingAudit is a scheduled facing audit as the facing team keeps it.
type ScheduledFacingAudit struct {
	Code         string
	Name         string
	VendorID     string
	WindowDays   int
	FloorValue   float64
	ContactEmail string
	Status       ScheduledFacingAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledFacingAudit) IsTerminal() bool {
	switch s.Status {
	case ScheduledFacingAuditStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledFacingAudit) CanMoveTo(next ScheduledFacingAuditStatus) bool {
	switch s.Status {
	case ScheduledFacingAuditStatusOpen:
		return next == ScheduledFacingAuditStatusInReview || next == ScheduledFacingAuditStatusReopened
	case ScheduledFacingAuditStatusInReview:
		switch next {
		case ScheduledFacingAuditStatusArchived:
			return true
		}
		return false
	case ScheduledFacingAuditStatusResolved:
		return next == ScheduledFacingAuditStatusReopened || next == ScheduledFacingAuditStatusArchived
	case ScheduledFacingAuditStatusReopened:
		return next == ScheduledFacingAuditStatusArchived
	}
	return false
}

func (s *ScheduledFacingAudit) MoveTo(next ScheduledFacingAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled facing audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledFacingAudit) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledFacingAudit) AdjustedVolume() float64 {
	return math.Round((s.FloorValue-float64(s.WindowDays))*100) / 100
}

func (s *ScheduledFacingAudit) Copy() *ScheduledFacingAudit {
	return &ScheduledFacingAudit{
		Code:         s.Code,
		Name:         s.Name,
		VendorID:     s.VendorID,
		WindowDays:   s.WindowDays,
		FloorValue:   s.FloorValue,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *ScheduledFacingAudit) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledFacingAudit starts a scheduled facing audit in status open.
func NewScheduledFacingAudit(code string, name string) *ScheduledFacingAudit {
	return &ScheduledFacingAudit{
		Code:         code,
		Name:         name,
		VendorID:     "",
		WindowDays:   0,
		FloorValue:   0.0,
		ContactEmail: "",
		Status:       ScheduledFacingAuditStatusOpen,
	}
}

// ScheduledFacingAuditRule is a rule a scheduled facing audit must pass. Check returns its problems, or none.
type ScheduledFacingAuditRule interface {
	Check(item *ScheduledFacingAudit) []string
}

type ScheduledFacingAuditRequiredContactEmailRule struct {
	Message string
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditRequiredContactEmailRule)(nil)

func (s *ScheduledFacingAuditRequiredContactEmailRule) Check(item *ScheduledFacingAudit) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledFacingAuditAllowedVendorIDRule struct {
	Allowed []string
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditAllowedVendorIDRule)(nil)

func (s *ScheduledFacingAuditAllowedVendorIDRule) Check(item *ScheduledFacingAudit) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is expired", item.VendorID)}
	}
	return []string{}
}

type ScheduledFacingAuditWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditWindowDaysRangeRule)(nil)

func (s *ScheduledFacingAuditWindowDaysRangeRule) Check(item *ScheduledFacingAudit) []string {
	value := item.WindowDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledFacingAuditRequiredCodeRule struct {
	Message string
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditRequiredCodeRule)(nil)

func (s *ScheduledFacingAuditRequiredCodeRule) Check(item *ScheduledFacingAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledFacingAuditVendorIDLengthRule struct {
	MaxLength int
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditVendorIDLengthRule)(nil)

func (s *ScheduledFacingAuditVendorIDLengthRule) Check(item *ScheduledFacingAudit) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledFacingAuditRequiredVendorIDRule struct {
	Message string
}

var _ ScheduledFacingAuditRule = (*ScheduledFacingAuditRequiredVendorIDRule)(nil)

func (s *ScheduledFacingAuditRequiredVendorIDRule) Check(item *ScheduledFacingAudit) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledFacingAuditValidator runs every rule of a scheduled facing audit.
type ScheduledFacingAuditValidator struct {
	Rules []ScheduledFacingAuditRule
}

func (s *ScheduledFacingAuditValidator) Validate(item *ScheduledFacingAudit) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (s *ScheduledFacingAuditValidator) RequireValid(item *ScheduledFacingAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledFacingAuditValidator) ValidateAll(items []*ScheduledFacingAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledFacingAuditValidator() *ScheduledFacingAuditValidator {
	return &ScheduledFacingAuditValidator{
		Rules: []ScheduledFacingAuditRule{
			&ScheduledFacingAuditRequiredContactEmailRule{Message: "scheduled facing audit needs an entry"},
			&ScheduledFacingAuditAllowedVendorIDRule{Allowed: []string{"strict"}},
			&ScheduledFacingAuditWindowDaysRangeRule{Min: 120, Max: 3600},
			&ScheduledFacingAuditRequiredCodeRule{Message: "scheduled facing audit needs an entry"},
			&ScheduledFacingAuditVendorIDLengthRule{MaxLength: 80},
			&ScheduledFacingAuditRequiredVendorIDRule{Message: "scheduled facing audit needs an entry"},
		},
	}
}

// ScheduledFacingAuditStore keeps scheduled facing audits by code.
type ScheduledFacingAuditStore interface {
	Find(code string) (*ScheduledFacingAudit, bool)
	Save(item *ScheduledFacingAudit)
	Remove(code string) bool
	List() []*ScheduledFacingAudit
}

// MemoryScheduledFacingAuditStore keeps records in memory, in the order they were first saved.
type MemoryScheduledFacingAuditStore struct {
	Items map[string]*ScheduledFacingAudit
	Order []string
}

var _ ScheduledFacingAuditStore = (*MemoryScheduledFacingAuditStore)(nil)

func (m *MemoryScheduledFacingAuditStore) Find(code string) (*ScheduledFacingAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledFacingAuditStore) Save(item *ScheduledFacingAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledFacingAuditStore) Remove(code string) bool {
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

func (m *MemoryScheduledFacingAuditStore) List() []*ScheduledFacingAudit {
	out := []*ScheduledFacingAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledFacingAuditStore() ScheduledFacingAuditStore {
	return &MemoryScheduledFacingAuditStore{Items: map[string]*ScheduledFacingAudit{}, Order: []string{}}
}

// CachedScheduledFacingAuditStore serves reads from a short-lived cache in front of another store.
type CachedScheduledFacingAuditStore struct {
	Inner  ScheduledFacingAuditStore
	Cache  *cache.TTLCache[*ScheduledFacingAudit]
	Hits   int
	Misses int
}

var _ ScheduledFacingAuditStore = (*CachedScheduledFacingAuditStore)(nil)

func (c *CachedScheduledFacingAuditStore) Find(code string) (*ScheduledFacingAudit, bool) {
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

func (c *CachedScheduledFacingAuditStore) Save(item *ScheduledFacingAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledFacingAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledFacingAuditStore) List() []*ScheduledFacingAudit {
	return c.Inner.List()
}

func NewCachedScheduledFacingAuditStore(inner ScheduledFacingAuditStore, ttl int, clockValue clock.Clock) ScheduledFacingAuditStore {
	return &CachedScheduledFacingAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledFacingAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledFacingAuditQuery selects scheduled facing audits. Empty fields match all.
type ScheduledFacingAuditQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *ScheduledFacingAuditQuery) Matches(item *ScheduledFacingAudit) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.WindowDays < s.MinWindowDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledFacingAuditQuery) Apply(items []*ScheduledFacingAudit) []*ScheduledFacingAudit {
	matched := collections.Filter(items, func(candidate *ScheduledFacingAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledFacingAudits(store ScheduledFacingAuditStore, query *ScheduledFacingAuditQuery) []*ScheduledFacingAudit {
	return query.Apply(store.List())
}

// ScheduledFacingAuditView how screens and exports show a scheduled facing audit.
type ScheduledFacingAuditView struct {
	Code             string
	Name             string
	VendorID         string
	WindowDays       string
	FloorValueText   string
	ContactEmailText string
	StatusLabel      string
}

func ToScheduledFacingAuditView(item *ScheduledFacingAudit) *ScheduledFacingAuditView {
	return &ScheduledFacingAuditView{
		Code:             item.Code,
		Name:             item.Name,
		VendorID:         item.VendorID,
		WindowDays:       strconv.Itoa(item.WindowDays),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledFacingAuditViews(items []*ScheduledFacingAudit) []*ScheduledFacingAuditView {
	views := []*ScheduledFacingAuditView{}
	for _, item := range items {
		views = append(views, ToScheduledFacingAuditView(item))
	}
	return views
}

func SumScheduledFacingAuditView(view *ScheduledFacingAuditView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedWindowDays) + parsedFloorValue, nil
}

// ScheduledFacingAuditReport totals of scheduled facing audits by name.
type ScheduledFacingAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledFacingAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledFacingAuditReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledFacingAuditReport(title string, items []*ScheduledFacingAudit, clockValue clock.Clock) *ScheduledFacingAuditReport {
	groups := collections.GroupBy(items, func(entry *ScheduledFacingAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledFacingAudit) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledFacingAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledFacingAuditDesk moves scheduled facing audits through their life cycle and keeps a journal of what
// it did.
type ScheduledFacingAuditDesk struct {
	Store     ScheduledFacingAuditStore
	Validator *ScheduledFacingAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledFacingAuditDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledFacingAuditDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled facing audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledFacingAuditStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ScheduledFacingAuditDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled facing audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledFacingAuditStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ScheduledFacingAuditDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledFacingAuditDesk(store ScheduledFacingAuditStore, clockValue clock.Clock) *ScheduledFacingAuditDesk {
	return &ScheduledFacingAuditDesk{
		Store:     store,
		Validator: DefaultScheduledFacingAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ScheduledFacingAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeScheduledFacingAudit runs the default retry policy against a probe that succeeds late.
func ProbeScheduledFacingAudit() int {
	policy := retry.DefaultPolicy("scheduled-facing-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
