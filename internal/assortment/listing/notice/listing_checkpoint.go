package notice

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingCheckpointStatus where a listing checkpoint is in its life cycle.
type ListingCheckpointStatus string

const (
	ListingCheckpointStatusOpen     ListingCheckpointStatus = "open"
	ListingCheckpointStatusInReview ListingCheckpointStatus = "in_review"
	ListingCheckpointStatusResolved ListingCheckpointStatus = "resolved"
	ListingCheckpointStatusReopened ListingCheckpointStatus = "reopened"
	ListingCheckpointStatusArchived ListingCheckpointStatus = "archived"
)

// ListingCheckpoint is the record of a listing checkpoint and its current status.
type ListingCheckpoint struct {
	Code       string
	Name       string
	ExpiresAt  int
	EndsAt     int
	Sequence   int
	Weight     float64
	FloorValue float64
	Reviewer   string
	Status     ListingCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingCheckpoint) IsTerminal() bool {
	switch l.Status {
	case ListingCheckpointStatusArchived:
		return true
	}
	return false
}

func (l *ListingCheckpoint) CanMoveTo(next ListingCheckpointStatus) bool {
	switch l.Status {
	case ListingCheckpointStatusOpen:
		switch next {
		case ListingCheckpointStatusResolved:
			return true
		}
		return false
	case ListingCheckpointStatusInReview:
		switch next {
		case ListingCheckpointStatusArchived:
			return true
		}
		return false
	case ListingCheckpointStatusResolved:
		return next == ListingCheckpointStatusReopened || next == ListingCheckpointStatusArchived
	case ListingCheckpointStatusReopened:
		return next == ListingCheckpointStatusArchived
	}
	return false
}

func (l *ListingCheckpoint) MoveTo(next ListingCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *ListingCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *ListingCheckpoint) ProjectedExposure() float64 {
	return math.Round((float64(l.Sequence)-l.Weight)*100) / 100
}

func (l *ListingCheckpoint) Copy() *ListingCheckpoint {
	return &ListingCheckpoint{
		Code:       l.Code,
		Name:       l.Name,
		ExpiresAt:  l.ExpiresAt,
		EndsAt:     l.EndsAt,
		Sequence:   l.Sequence,
		Weight:     l.Weight,
		FloorValue: l.FloorValue,
		Reviewer:   l.Reviewer,
		Status:     l.Status,
	}
}

func (l *ListingCheckpoint) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingCheckpoint starts a listing checkpoint in status open.
func NewListingCheckpoint(code string, name string) *ListingCheckpoint {
	return &ListingCheckpoint{
		Code:       code,
		Name:       name,
		ExpiresAt:  0,
		EndsAt:     0,
		Sequence:   0,
		Weight:     0.0,
		FloorValue: 0.0,
		Reviewer:   "",
		Status:     ListingCheckpointStatusOpen,
	}
}

// ListingCheckpointRule is a rule a listing checkpoint must pass. Check returns its problems, or none.
type ListingCheckpointRule interface {
	Check(item *ListingCheckpoint) []string
}

type ListingCheckpointRequiredCodeRule struct {
	Message string
}

var _ ListingCheckpointRule = (*ListingCheckpointRequiredCodeRule)(nil)

func (l *ListingCheckpointRequiredCodeRule) Check(item *ListingCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingCheckpointCodePrefixRule struct {
	Prefix string
}

var _ ListingCheckpointRule = (*ListingCheckpointCodePrefixRule)(nil)

func (l *ListingCheckpointCodePrefixRule) Check(item *ListingCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingCheckpointReviewerLengthRule struct {
	MaxLength int
}

var _ ListingCheckpointRule = (*ListingCheckpointReviewerLengthRule)(nil)

func (l *ListingCheckpointReviewerLengthRule) Check(item *ListingCheckpoint) []string {
	size := len(item.Reviewer)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingCheckpointNameLengthRule struct {
	MaxLength int
}

var _ ListingCheckpointRule = (*ListingCheckpointNameLengthRule)(nil)

func (l *ListingCheckpointNameLengthRule) Check(item *ListingCheckpoint) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingCheckpointSequenceRangeRule struct {
	Min int
	Max int
}

var _ ListingCheckpointRule = (*ListingCheckpointSequenceRangeRule)(nil)

func (l *ListingCheckpointSequenceRangeRule) Check(item *ListingCheckpoint) []string {
	value := item.Sequence
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingCheckpointRequiredNameRule struct {
	Message string
}

var _ ListingCheckpointRule = (*ListingCheckpointRequiredNameRule)(nil)

func (l *ListingCheckpointRequiredNameRule) Check(item *ListingCheckpoint) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingCheckpointValidator runs every rule of a listing checkpoint.
type ListingCheckpointValidator struct {
	Rules []ListingCheckpointRule
}

func (l *ListingCheckpointValidator) Validate(item *ListingCheckpoint) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingCheckpointValidator) RequireValid(item *ListingCheckpoint) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingCheckpointValidator) ValidateAll(items []*ListingCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingCheckpointValidator() *ListingCheckpointValidator {
	return &ListingCheckpointValidator{
		Rules: []ListingCheckpointRule{
			&ListingCheckpointRequiredCodeRule{Message: "listing checkpoint needs an entry"},
			&ListingCheckpointCodePrefixRule{Prefix: "ACM"},
			&ListingCheckpointReviewerLengthRule{MaxLength: 3600},
			&ListingCheckpointNameLengthRule{MaxLength: 120},
			&ListingCheckpointSequenceRangeRule{Min: 32, Max: 64},
			&ListingCheckpointRequiredNameRule{Message: "listing checkpoint needs a value"},
		},
	}
}

// ListingCheckpointStore keeps listing checkpoints by code.
type ListingCheckpointStore interface {
	Find(code string) (*ListingCheckpoint, bool)
	Save(item *ListingCheckpoint)
	Remove(code string) bool
	List() []*ListingCheckpoint
}

// MemoryListingCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryListingCheckpointStore struct {
	Items map[string]*ListingCheckpoint
	Order []string
}

var _ ListingCheckpointStore = (*MemoryListingCheckpointStore)(nil)

func (m *MemoryListingCheckpointStore) Find(code string) (*ListingCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingCheckpointStore) Save(item *ListingCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingCheckpointStore) Remove(code string) bool {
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

func (m *MemoryListingCheckpointStore) List() []*ListingCheckpoint {
	out := []*ListingCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingCheckpointStore() ListingCheckpointStore {
	return &MemoryListingCheckpointStore{Items: map[string]*ListingCheckpoint{}, Order: []string{}}
}

// CachedListingCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedListingCheckpointStore struct {
	Inner  ListingCheckpointStore
	Cache  *cache.TTLCache[*ListingCheckpoint]
	Hits   int
	Misses int
}

var _ ListingCheckpointStore = (*CachedListingCheckpointStore)(nil)

func (c *CachedListingCheckpointStore) Find(code string) (*ListingCheckpoint, bool) {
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

func (c *CachedListingCheckpointStore) Save(item *ListingCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingCheckpointStore) List() []*ListingCheckpoint {
	return c.Inner.List()
}

func NewCachedListingCheckpointStore(inner ListingCheckpointStore, ttl int, clockValue clock.Clock) ListingCheckpointStore {
	return &CachedListingCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingCheckpointQuery selects listing checkpoints. Empty fields match all.
type ListingCheckpointQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (l *ListingCheckpointQuery) Matches(item *ListingCheckpoint) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.EndsAt < l.MinEndsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingCheckpointQuery) Apply(items []*ListingCheckpoint) []*ListingCheckpoint {
	matched := collections.Filter(items, func(candidate *ListingCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingCheckpoints(store ListingCheckpointStore, query *ListingCheckpointQuery) []*ListingCheckpoint {
	return query.Apply(store.List())
}

// ListingCheckpointView how screens and exports show a listing checkpoint.
type ListingCheckpointView struct {
	Code          string
	Name          string
	ExpiresAtText string
	EndsAtText    string
	Sequence      string
	WeightText    string
	FloorValue    string
	Reviewer      string
	StatusLabel   string
}

func ToListingCheckpointView(item *ListingCheckpoint) *ListingCheckpointView {
	return &ListingCheckpointView{
		Code:          item.Code,
		Name:          item.Name,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		EndsAtText:    strconv.Itoa(item.EndsAt),
		Sequence:      strconv.Itoa(item.Sequence),
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Reviewer:      item.Reviewer,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToListingCheckpointViews(items []*ListingCheckpoint) []*ListingCheckpointView {
	views := []*ListingCheckpointView{}
	for _, item := range items {
		views = append(views, ToListingCheckpointView(item))
	}
	return views
}

func SumListingCheckpointView(view *ListingCheckpointView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedEndsAt) + float64(parsedSequence), nil
}

// ListingCheckpointReport totals of listing checkpoints by name.
type ListingCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingCheckpointReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingCheckpointReport(title string, items []*ListingCheckpoint, clockValue clock.Clock) *ListingCheckpointReport {
	groups := collections.GroupBy(items, func(entry *ListingCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingCheckpoint) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingCheckpointDesk moves listing checkpoints through their life cycle and keeps a journal of what it
// did.
type ListingCheckpointDesk struct {
	Store     ListingCheckpointStore
	Validator *ListingCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingCheckpointDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingCheckpointDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing checkpoint %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingCheckpointStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingCheckpointDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingCheckpointStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingCheckpointDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewListingCheckpointDesk(store ListingCheckpointStore, clockValue clock.Clock) *ListingCheckpointDesk {
	return &ListingCheckpointDesk{
		Store:     store,
		Validator: DefaultListingCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ListingCheckpointBudgetFit counts how many amounts fit in a budget of 43285.0, in order.
func ListingCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43285.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyListingCheckpoint names the band a listing checkpoint score falls in.
func ClassifyListingCheckpoint(score float64) string {
	if score < 20.0 {
		return "elevated"
	}
	if score < 99.0 {
		return "critical"
	}
	if score < 99.5 {
		return "watch"
	}
	return "high"
}

// NormalizeListingCheckpointCode puts a listing checkpoint code in its canonical LC- form.
func NormalizeListingCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LC-") {
		return clean
	}
	return fmt.Sprintf("LC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
