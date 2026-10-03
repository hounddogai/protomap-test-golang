package policy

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

// RegionalClearanceEstimateStatus where a regional clearance estimate is in its life cycle.
type RegionalClearanceEstimateStatus string

const (
	RegionalClearanceEstimateStatusPlanned    RegionalClearanceEstimateStatus = "planned"
	RegionalClearanceEstimateStatusScheduled  RegionalClearanceEstimateStatus = "scheduled"
	RegionalClearanceEstimateStatusInProgress RegionalClearanceEstimateStatus = "in_progress"
	RegionalClearanceEstimateStatusCompleted  RegionalClearanceEstimateStatus = "completed"
	RegionalClearanceEstimateStatusCancelled  RegionalClearanceEstimateStatus = "cancelled"
)

// RegionalClearanceEstimate is the record of a regional clearance estimate and its current status.
type RegionalClearanceEstimate struct {
	Code         string
	Name         string
	Segment      string
	Visible      bool
	Attempts     int
	ReorderPoint int
	Source       string
	Label        string
	Score        float64
	Minimum      float64
	Status       RegionalClearanceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalClearanceEstimate) IsTerminal() bool {
	switch r.Status {
	case RegionalClearanceEstimateStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalClearanceEstimate) CanMoveTo(next RegionalClearanceEstimateStatus) bool {
	switch r.Status {
	case RegionalClearanceEstimateStatusPlanned:
		switch next {
		case RegionalClearanceEstimateStatusScheduled, RegionalClearanceEstimateStatusInProgress:
			return true
		}
		return false
	case RegionalClearanceEstimateStatusScheduled:
		return next == RegionalClearanceEstimateStatusCancelled
	case RegionalClearanceEstimateStatusInProgress:
		switch next {
		case RegionalClearanceEstimateStatusCompleted, RegionalClearanceEstimateStatusCancelled:
			return true
		}
		return false
	case RegionalClearanceEstimateStatusCompleted:
		return next == RegionalClearanceEstimateStatusCancelled
	}
	return false
}

func (r *RegionalClearanceEstimate) MoveTo(next RegionalClearanceEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional clearance estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalClearanceEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RegionalClearanceEstimate) ProjectedTotal() float64 {
	return math.Round((float64(r.ReorderPoint)+float64(r.Attempts))*100) / 100
}

func (r *RegionalClearanceEstimate) Copy() *RegionalClearanceEstimate {
	return &RegionalClearanceEstimate{
		Code:         r.Code,
		Name:         r.Name,
		Segment:      r.Segment,
		Visible:      r.Visible,
		Attempts:     r.Attempts,
		ReorderPoint: r.ReorderPoint,
		Source:       r.Source,
		Label:        r.Label,
		Score:        r.Score,
		Minimum:      r.Minimum,
		Status:       r.Status,
	}
}

func (r *RegionalClearanceEstimate) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRegionalClearanceEstimate starts a regional clearance estimate in status planned.
func NewRegionalClearanceEstimate(code string, name string) *RegionalClearanceEstimate {
	return &RegionalClearanceEstimate{
		Code:         code,
		Name:         name,
		Segment:      "",
		Visible:      false,
		Attempts:     0,
		ReorderPoint: 0,
		Source:       "",
		Label:        "",
		Score:        0.0,
		Minimum:      0.0,
		Status:       RegionalClearanceEstimateStatusPlanned,
	}
}

// RegionalClearanceEstimateRule is a rule a regional clearance estimate must pass. Check returns its
// problems, or none.
type RegionalClearanceEstimateRule interface {
	Check(item *RegionalClearanceEstimate) []string
}

type RegionalClearanceEstimateCodeLengthRule struct {
	MaxLength int
}

var _ RegionalClearanceEstimateRule = (*RegionalClearanceEstimateCodeLengthRule)(nil)

func (r *RegionalClearanceEstimateCodeLengthRule) Check(item *RegionalClearanceEstimate) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalClearanceEstimateSegmentLengthRule struct {
	MaxLength int
}

var _ RegionalClearanceEstimateRule = (*RegionalClearanceEstimateSegmentLengthRule)(nil)

func (r *RegionalClearanceEstimateSegmentLengthRule) Check(item *RegionalClearanceEstimate) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalClearanceEstimateRequiredNameRule struct {
	Message string
}

var _ RegionalClearanceEstimateRule = (*RegionalClearanceEstimateRequiredNameRule)(nil)

func (r *RegionalClearanceEstimateRequiredNameRule) Check(item *RegionalClearanceEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalClearanceEstimateAllowedSegmentRule struct {
	Allowed []string
}

var _ RegionalClearanceEstimateRule = (*RegionalClearanceEstimateAllowedSegmentRule)(nil)

func (r *RegionalClearanceEstimateAllowedSegmentRule) Check(item *RegionalClearanceEstimate) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is inconsistent", item.Segment)}
	}
	return []string{}
}

// RegionalClearanceEstimateValidator runs every rule of a regional clearance estimate.
type RegionalClearanceEstimateValidator struct {
	Rules []RegionalClearanceEstimateRule
}

func (r *RegionalClearanceEstimateValidator) Validate(item *RegionalClearanceEstimate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalClearanceEstimateValidator) RequireValid(item *RegionalClearanceEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalClearanceEstimateValidator) ValidateAll(items []*RegionalClearanceEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalClearanceEstimateValidator() *RegionalClearanceEstimateValidator {
	return &RegionalClearanceEstimateValidator{
		Rules: []RegionalClearanceEstimateRule{
			&RegionalClearanceEstimateCodeLengthRule{MaxLength: 1000},
			&RegionalClearanceEstimateSegmentLengthRule{MaxLength: 16},
			&RegionalClearanceEstimateRequiredNameRule{Message: "regional clearance estimate needs this field"},
			&RegionalClearanceEstimateAllowedSegmentRule{Allowed: []string{"weighted"}},
		},
	}
}

// RegionalClearanceEstimateStore keeps regional clearance estimates by code.
type RegionalClearanceEstimateStore interface {
	Find(code string) (*RegionalClearanceEstimate, bool)
	Save(item *RegionalClearanceEstimate)
	Remove(code string) bool
	List() []*RegionalClearanceEstimate
}

// MemoryRegionalClearanceEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRegionalClearanceEstimateStore struct {
	Items map[string]*RegionalClearanceEstimate
	Order []string
}

var _ RegionalClearanceEstimateStore = (*MemoryRegionalClearanceEstimateStore)(nil)

func (m *MemoryRegionalClearanceEstimateStore) Find(code string) (*RegionalClearanceEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalClearanceEstimateStore) Save(item *RegionalClearanceEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalClearanceEstimateStore) Remove(code string) bool {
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

func (m *MemoryRegionalClearanceEstimateStore) List() []*RegionalClearanceEstimate {
	out := []*RegionalClearanceEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalClearanceEstimateStore() RegionalClearanceEstimateStore {
	return &MemoryRegionalClearanceEstimateStore{
		Items: map[string]*RegionalClearanceEstimate{},
		Order: []string{},
	}
}

// CachedRegionalClearanceEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRegionalClearanceEstimateStore struct {
	Inner  RegionalClearanceEstimateStore
	Cache  *cache.TTLCache[*RegionalClearanceEstimate]
	Hits   int
	Misses int
}

var _ RegionalClearanceEstimateStore = (*CachedRegionalClearanceEstimateStore)(nil)

func (c *CachedRegionalClearanceEstimateStore) Find(code string) (*RegionalClearanceEstimate, bool) {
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

func (c *CachedRegionalClearanceEstimateStore) Save(item *RegionalClearanceEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalClearanceEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalClearanceEstimateStore) List() []*RegionalClearanceEstimate {
	return c.Inner.List()
}

func NewCachedRegionalClearanceEstimateStore(inner RegionalClearanceEstimateStore, ttl int, clockValue clock.Clock) RegionalClearanceEstimateStore {
	return &CachedRegionalClearanceEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalClearanceEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalClearanceEstimateQuery selects regional clearance estimates. Empty fields match all.
type RegionalClearanceEstimateQuery struct {
	Segment     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (r *RegionalClearanceEstimateQuery) Matches(item *RegionalClearanceEstimate) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.Attempts < r.MinAttempts {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalClearanceEstimateQuery) Apply(items []*RegionalClearanceEstimate) []*RegionalClearanceEstimate {
	matched := collections.Filter(items, func(candidate *RegionalClearanceEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalClearanceEstimates(store RegionalClearanceEstimateStore, query *RegionalClearanceEstimateQuery) []*RegionalClearanceEstimate {
	return query.Apply(store.List())
}

// RegionalClearanceEstimateView how screens and exports show a regional clearance estimate.
type RegionalClearanceEstimateView struct {
	CodeText         string
	NameText         string
	Segment          string
	Visible          string
	Attempts         string
	ReorderPointText string
	Source           string
	Label            string
	Score            string
	MinimumText      string
	StatusLabel      string
}

func ToRegionalClearanceEstimateView(item *RegionalClearanceEstimate) *RegionalClearanceEstimateView {
	return &RegionalClearanceEstimateView{
		CodeText:         item.Code,
		NameText:         text.Truncate(item.Name, 64),
		Segment:          item.Segment,
		Visible:          fmt.Sprintf("%v", item.Visible),
		Attempts:         strconv.Itoa(item.Attempts),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Source:           item.Source,
		Label:            item.Label,
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		MinimumText:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalClearanceEstimateViews(items []*RegionalClearanceEstimate) []*RegionalClearanceEstimateView {
	views := []*RegionalClearanceEstimateView{}
	for _, item := range items {
		views = append(views, ToRegionalClearanceEstimateView(item))
	}
	return views
}

func SumRegionalClearanceEstimateView(view *RegionalClearanceEstimateView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedReorderPoint) + parsedScore, nil
}

// RegionalClearanceEstimateReport totals of regional clearance estimates by segment.
type RegionalClearanceEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalClearanceEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalClearanceEstimateReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalClearanceEstimateReport(title string, items []*RegionalClearanceEstimate, clockValue clock.Clock) *RegionalClearanceEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &RegionalClearanceEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalClearanceEstimateManager moves regional clearance estimates through their life cycle and keeps a
// journal of what it did.
type RegionalClearanceEstimateManager struct {
	Store     RegionalClearanceEstimateStore
	Validator *RegionalClearanceEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalClearanceEstimateManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalClearanceEstimateManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional clearance estimate %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalClearanceEstimateStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RegionalClearanceEstimateManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional clearance estimate %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalClearanceEstimateStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RegionalClearanceEstimateManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalClearanceEstimateManager(store RegionalClearanceEstimateStore, clockValue clock.Clock) *RegionalClearanceEstimateManager {
	return &RegionalClearanceEstimateManager{
		Store:     store,
		Validator: DefaultRegionalClearanceEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RegionalClearanceEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.46
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRegionalClearanceEstimate names the band a regional clearance estimate score falls in.
func ClassifyRegionalClearanceEstimate(score float64) string {
	if score < 13.9 {
		return "ok"
	}
	if score < 58.6 {
		return "minimal"
	}
	if score < 73.6 {
		return "watch"
	}
	if score < 76.6 {
		return "low"
	}
	return "medium"
}
