package cohortwindow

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

// ScheduledCohortAdjustmentStatus where a scheduled cohort adjustment is in its life cycle.
type ScheduledCohortAdjustmentStatus string

const (
	ScheduledCohortAdjustmentStatusIdle     ScheduledCohortAdjustmentStatus = "idle"
	ScheduledCohortAdjustmentStatusWarming  ScheduledCohortAdjustmentStatus = "warming"
	ScheduledCohortAdjustmentStatusReady    ScheduledCohortAdjustmentStatus = "ready"
	ScheduledCohortAdjustmentStatusDraining ScheduledCohortAdjustmentStatus = "draining"
	ScheduledCohortAdjustmentStatusStopped  ScheduledCohortAdjustmentStatus = "stopped"
)

// ScheduledCohortAdjustment is a scheduled cohort adjustment as the cohort team keeps it.
type ScheduledCohortAdjustment struct {
	Code            string
	Title           string
	Threshold       float64
	Tags            []string
	ListPrice       float64
	ShelfCode       string
	WindowDays      int
	VendorID        string
	Country         string
	DurationMinutes int
	Status          ScheduledCohortAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCohortAdjustment) IsTerminal() bool {
	switch s.Status {
	case ScheduledCohortAdjustmentStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledCohortAdjustment) CanMoveTo(next ScheduledCohortAdjustmentStatus) bool {
	switch s.Status {
	case ScheduledCohortAdjustmentStatusIdle:
		return next == ScheduledCohortAdjustmentStatusStopped
	case ScheduledCohortAdjustmentStatusWarming:
		return next == ScheduledCohortAdjustmentStatusReady
	case ScheduledCohortAdjustmentStatusReady:
		return next == ScheduledCohortAdjustmentStatusStopped
	case ScheduledCohortAdjustmentStatusDraining:
		return next == ScheduledCohortAdjustmentStatusStopped
	}
	return false
}

func (s *ScheduledCohortAdjustment) MoveTo(next ScheduledCohortAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled cohort adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCohortAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScheduledCohortAdjustment) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledCohortAdjustment) NetLoad() float64 {
	return math.Round((s.Threshold-float64(s.DurationMinutes))*100) / 100
}

func (s *ScheduledCohortAdjustment) Copy() *ScheduledCohortAdjustment {
	return &ScheduledCohortAdjustment{
		Code:            s.Code,
		Title:           s.Title,
		Threshold:       s.Threshold,
		Tags:            s.Tags,
		ListPrice:       s.ListPrice,
		ShelfCode:       s.ShelfCode,
		WindowDays:      s.WindowDays,
		VendorID:        s.VendorID,
		Country:         s.Country,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *ScheduledCohortAdjustment) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewScheduledCohortAdjustment starts a scheduled cohort adjustment in status idle.
func NewScheduledCohortAdjustment(code string, title string) *ScheduledCohortAdjustment {
	return &ScheduledCohortAdjustment{
		Code:            code,
		Title:           title,
		Threshold:       0.0,
		Tags:            []string{},
		ListPrice:       0.0,
		ShelfCode:       "",
		WindowDays:      0,
		VendorID:        "",
		Country:         "",
		DurationMinutes: 0,
		Status:          ScheduledCohortAdjustmentStatusIdle,
	}
}

// ScheduledCohortAdjustmentRule is a rule a scheduled cohort adjustment must pass. Check returns its
// problems, or none.
type ScheduledCohortAdjustmentRule interface {
	Check(item *ScheduledCohortAdjustment) []string
}

type ScheduledCohortAdjustmentThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledCohortAdjustmentRule = (*ScheduledCohortAdjustmentThresholdRangeRule)(nil)

func (s *ScheduledCohortAdjustmentThresholdRangeRule) Check(item *ScheduledCohortAdjustment) []string {
	value := item.Threshold
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledCohortAdjustmentVendorIDLengthRule struct {
	MaxLength int
}

var _ ScheduledCohortAdjustmentRule = (*ScheduledCohortAdjustmentVendorIDLengthRule)(nil)

func (s *ScheduledCohortAdjustmentVendorIDLengthRule) Check(item *ScheduledCohortAdjustment) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCohortAdjustmentRequiredCodeRule struct {
	Message string
}

var _ ScheduledCohortAdjustmentRule = (*ScheduledCohortAdjustmentRequiredCodeRule)(nil)

func (s *ScheduledCohortAdjustmentRequiredCodeRule) Check(item *ScheduledCohortAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCohortAdjustmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ScheduledCohortAdjustmentRule = (*ScheduledCohortAdjustmentTagsLimitRule)(nil)

func (s *ScheduledCohortAdjustmentTagsLimitRule) Check(item *ScheduledCohortAdjustment) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ScheduledCohortAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ ScheduledCohortAdjustmentRule = (*ScheduledCohortAdjustmentCodePrefixRule)(nil)

func (s *ScheduledCohortAdjustmentCodePrefixRule) Check(item *ScheduledCohortAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ScheduledCohortAdjustmentValidator runs every rule of a scheduled cohort adjustment.
type ScheduledCohortAdjustmentValidator struct {
	Rules []ScheduledCohortAdjustmentRule
}

func (s *ScheduledCohortAdjustmentValidator) Validate(item *ScheduledCohortAdjustment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledCohortAdjustmentValidator) RequireValid(item *ScheduledCohortAdjustment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCohortAdjustmentValidator) ValidateAll(items []*ScheduledCohortAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCohortAdjustmentValidator() *ScheduledCohortAdjustmentValidator {
	return &ScheduledCohortAdjustmentValidator{
		Rules: []ScheduledCohortAdjustmentRule{
			&ScheduledCohortAdjustmentThresholdRangeRule{Min: 9.5, Max: 229.1},
			&ScheduledCohortAdjustmentVendorIDLengthRule{MaxLength: 32},
			&ScheduledCohortAdjustmentRequiredCodeRule{Message: "scheduled cohort adjustment needs an entry"},
			&ScheduledCohortAdjustmentTagsLimitRule{
				MaxCount: 3600,
				Banned:   []string{"weighted", "primary", "tiered"},
			},
			&ScheduledCohortAdjustmentCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ScheduledCohortAdjustmentStore keeps scheduled cohort adjustments by code.
type ScheduledCohortAdjustmentStore interface {
	Find(code string) (*ScheduledCohortAdjustment, bool)
	Save(item *ScheduledCohortAdjustment)
	Remove(code string) bool
	List() []*ScheduledCohortAdjustment
}

// MemoryScheduledCohortAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCohortAdjustmentStore struct {
	Items map[string]*ScheduledCohortAdjustment
	Order []string
}

var _ ScheduledCohortAdjustmentStore = (*MemoryScheduledCohortAdjustmentStore)(nil)

func (m *MemoryScheduledCohortAdjustmentStore) Find(code string) (*ScheduledCohortAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCohortAdjustmentStore) Save(item *ScheduledCohortAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCohortAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryScheduledCohortAdjustmentStore) List() []*ScheduledCohortAdjustment {
	out := []*ScheduledCohortAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCohortAdjustmentStore() ScheduledCohortAdjustmentStore {
	return &MemoryScheduledCohortAdjustmentStore{
		Items: map[string]*ScheduledCohortAdjustment{},
		Order: []string{},
	}
}

// CachedScheduledCohortAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCohortAdjustmentStore struct {
	Inner  ScheduledCohortAdjustmentStore
	Cache  *cache.TTLCache[*ScheduledCohortAdjustment]
	Hits   int
	Misses int
}

var _ ScheduledCohortAdjustmentStore = (*CachedScheduledCohortAdjustmentStore)(nil)

func (c *CachedScheduledCohortAdjustmentStore) Find(code string) (*ScheduledCohortAdjustment, bool) {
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

func (c *CachedScheduledCohortAdjustmentStore) Save(item *ScheduledCohortAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCohortAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCohortAdjustmentStore) List() []*ScheduledCohortAdjustment {
	return c.Inner.List()
}

func NewCachedScheduledCohortAdjustmentStore(inner ScheduledCohortAdjustmentStore, ttl int, clockValue clock.Clock) ScheduledCohortAdjustmentStore {
	return &CachedScheduledCohortAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCohortAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCohortAdjustmentQuery selects scheduled cohort adjustments. Empty fields match all.
type ScheduledCohortAdjustmentQuery struct {
	Country      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *ScheduledCohortAdjustmentQuery) Matches(item *ScheduledCohortAdjustment) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCohortAdjustmentQuery) Apply(items []*ScheduledCohortAdjustment) []*ScheduledCohortAdjustment {
	matched := collections.Filter(items, func(candidate *ScheduledCohortAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCohortAdjustments(store ScheduledCohortAdjustmentStore, query *ScheduledCohortAdjustmentQuery) []*ScheduledCohortAdjustment {
	return query.Apply(store.List())
}

// ScheduledCohortAdjustmentView how screens and exports show a scheduled cohort adjustment.
type ScheduledCohortAdjustmentView struct {
	Code                string
	Title               string
	ThresholdText       string
	ListPrice           string
	ShelfCode           string
	WindowDays          string
	VendorID            string
	Country             string
	DurationMinutesText string
	StatusLabel         string
}

func ToScheduledCohortAdjustmentView(item *ScheduledCohortAdjustment) *ScheduledCohortAdjustmentView {
	return &ScheduledCohortAdjustmentView{
		Code:                item.Code,
		Title:               item.Title,
		ThresholdText:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ListPrice:           strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ShelfCode:           item.ShelfCode,
		WindowDays:          strconv.Itoa(item.WindowDays),
		VendorID:            item.VendorID,
		Country:             item.Country,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledCohortAdjustmentViews(items []*ScheduledCohortAdjustment) []*ScheduledCohortAdjustmentView {
	views := []*ScheduledCohortAdjustmentView{}
	for _, item := range items {
		views = append(views, ToScheduledCohortAdjustmentView(item))
	}
	return views
}

func SumScheduledCohortAdjustmentView(view *ScheduledCohortAdjustmentView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedThreshold + parsedListPrice + float64(parsedWindowDays), nil
}

// ScheduledCohortAdjustmentReport totals of scheduled cohort adjustments by country.
type ScheduledCohortAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledCohortAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledCohortAdjustmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildScheduledCohortAdjustmentReport(title string, items []*ScheduledCohortAdjustment, clockValue clock.Clock) *ScheduledCohortAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *ScheduledCohortAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledCohortAdjustment) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledCohortAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledCohortAdjustmentWorkflow moves scheduled cohort adjustments through their life cycle and keeps a
// journal of what it did.
type ScheduledCohortAdjustmentWorkflow struct {
	Store     ScheduledCohortAdjustmentStore
	Validator *ScheduledCohortAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledCohortAdjustmentWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledCohortAdjustmentWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled cohort adjustment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledCohortAdjustmentStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScheduledCohortAdjustmentWorkflow) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled cohort adjustment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledCohortAdjustmentStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScheduledCohortAdjustmentWorkflow) Audit(cutoff int) int {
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

func NewScheduledCohortAdjustmentWorkflow(store ScheduledCohortAdjustmentStore, clockValue clock.Clock) *ScheduledCohortAdjustmentWorkflow {
	return &ScheduledCohortAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultScheduledCohortAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeScheduledCohortAdjustmentCode puts a scheduled cohort adjustment code in its canonical SCA- form.
func NormalizeScheduledCohortAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCA-") {
		return clean
	}
	return fmt.Sprintf("SCA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeScheduledCohortAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeScheduledCohortAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeScheduledCohortAdjustment() int {
	policy := retry.DefaultPolicy("scheduled-cohort-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyScheduledCohortAdjustment names the band a scheduled cohort adjustment score falls in.
func ClassifyScheduledCohortAdjustment(score float64) string {
	if score < 15.6 {
		return "watch"
	}
	if score < 59.3 {
		return "critical"
	}
	if score < 64.7 {
		return "high"
	}
	return "low"
}
