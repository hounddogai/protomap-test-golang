package template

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

// LenientCatalogFeedManifestStatus where a lenient catalog feed manifest is in its life cycle.
type LenientCatalogFeedManifestStatus string

const (
	LenientCatalogFeedManifestStatusNew     LenientCatalogFeedManifestStatus = "new"
	LenientCatalogFeedManifestStatusQueued  LenientCatalogFeedManifestStatus = "queued"
	LenientCatalogFeedManifestStatusRunning LenientCatalogFeedManifestStatus = "running"
	LenientCatalogFeedManifestStatusDone    LenientCatalogFeedManifestStatus = "done"
	LenientCatalogFeedManifestStatusFailed  LenientCatalogFeedManifestStatus = "failed"
)

// LenientCatalogFeedManifest is the record of a lenient catalog feed manifest and its current status.
type LenientCatalogFeedManifest struct {
	Code         string
	Label        string
	Attempts     int
	LeadTimeDays int
	Description  string
	EndsAt       int
	Weight       float64
	Source       string
	Checksum     string
	Pinned       bool
	Category     string
	Status       LenientCatalogFeedManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientCatalogFeedManifest) IsTerminal() bool {
	switch l.Status {
	case LenientCatalogFeedManifestStatusFailed:
		return true
	}
	return false
}

func (l *LenientCatalogFeedManifest) CanMoveTo(next LenientCatalogFeedManifestStatus) bool {
	switch l.Status {
	case LenientCatalogFeedManifestStatusNew:
		switch next {
		case LenientCatalogFeedManifestStatusRunning, LenientCatalogFeedManifestStatusFailed:
			return true
		}
		return false
	case LenientCatalogFeedManifestStatusQueued:
		switch next {
		case LenientCatalogFeedManifestStatusFailed:
			return true
		}
		return false
	case LenientCatalogFeedManifestStatusRunning:
		return next == LenientCatalogFeedManifestStatusDone
	case LenientCatalogFeedManifestStatusDone:
		switch next {
		case LenientCatalogFeedManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientCatalogFeedManifest) MoveTo(next LenientCatalogFeedManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient catalog feed manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientCatalogFeedManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient catalog feed manifest", l.Code)
}

func (l *LenientCatalogFeedManifest) ProjectedValue() float64 {
	return math.Round((float64(l.EndsAt)-float64(l.Attempts))*100) / 100
}

func (l *LenientCatalogFeedManifest) Copy() *LenientCatalogFeedManifest {
	return &LenientCatalogFeedManifest{
		Code:         l.Code,
		Label:        l.Label,
		Attempts:     l.Attempts,
		LeadTimeDays: l.LeadTimeDays,
		Description:  l.Description,
		EndsAt:       l.EndsAt,
		Weight:       l.Weight,
		Source:       l.Source,
		Checksum:     l.Checksum,
		Pinned:       l.Pinned,
		Category:     l.Category,
		Status:       l.Status,
	}
}

func (l *LenientCatalogFeedManifest) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientCatalogFeedManifest starts a lenient catalog feed manifest in status new.
func NewLenientCatalogFeedManifest(code string, label string) *LenientCatalogFeedManifest {
	return &LenientCatalogFeedManifest{
		Code:         code,
		Label:        label,
		Attempts:     0,
		LeadTimeDays: 0,
		Description:  "",
		EndsAt:       0,
		Weight:       0.0,
		Source:       "",
		Checksum:     "",
		Pinned:       false,
		Category:     "",
		Status:       LenientCatalogFeedManifestStatusNew,
	}
}

// LenientCatalogFeedManifestRule is a rule a lenient catalog feed manifest must pass. Check returns its
// problems, or none.
type LenientCatalogFeedManifestRule interface {
	Check(item *LenientCatalogFeedManifest) []string
}

type LenientCatalogFeedManifestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestLeadTimeDaysRangeRule)(nil)

func (l *LenientCatalogFeedManifestLeadTimeDaysRangeRule) Check(item *LenientCatalogFeedManifest) []string {
	value := item.LeadTimeDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientCatalogFeedManifestCodeLengthRule struct {
	MaxLength int
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestCodeLengthRule)(nil)

func (l *LenientCatalogFeedManifestCodeLengthRule) Check(item *LenientCatalogFeedManifest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientCatalogFeedManifestRequiredSourceRule struct {
	Message string
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestRequiredSourceRule)(nil)

func (l *LenientCatalogFeedManifestRequiredSourceRule) Check(item *LenientCatalogFeedManifest) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedManifestRequiredDescriptionRule struct {
	Message string
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestRequiredDescriptionRule)(nil)

func (l *LenientCatalogFeedManifestRequiredDescriptionRule) Check(item *LenientCatalogFeedManifest) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedManifestCodePrefixRule struct {
	Prefix string
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestCodePrefixRule)(nil)

func (l *LenientCatalogFeedManifestCodePrefixRule) Check(item *LenientCatalogFeedManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientCatalogFeedManifestRequiredCodeRule struct {
	Message string
}

var _ LenientCatalogFeedManifestRule = (*LenientCatalogFeedManifestRequiredCodeRule)(nil)

func (l *LenientCatalogFeedManifestRequiredCodeRule) Check(item *LenientCatalogFeedManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientCatalogFeedManifestValidator runs every rule of a lenient catalog feed manifest.
type LenientCatalogFeedManifestValidator struct {
	Rules []LenientCatalogFeedManifestRule
}

func (l *LenientCatalogFeedManifestValidator) Validate(item *LenientCatalogFeedManifest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientCatalogFeedManifestValidator) RequireValid(item *LenientCatalogFeedManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientCatalogFeedManifestValidator) ValidateAll(items []*LenientCatalogFeedManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientCatalogFeedManifestValidator() *LenientCatalogFeedManifestValidator {
	return &LenientCatalogFeedManifestValidator{
		Rules: []LenientCatalogFeedManifestRule{
			&LenientCatalogFeedManifestLeadTimeDaysRangeRule{Min: 64, Max: 80},
			&LenientCatalogFeedManifestCodeLengthRule{MaxLength: 86400},
			&LenientCatalogFeedManifestRequiredSourceRule{
				Message: "lenient catalog feed manifest needs a value",
			},
			&LenientCatalogFeedManifestRequiredDescriptionRule{
				Message: "lenient catalog feed manifest needs this field",
			},
			&LenientCatalogFeedManifestCodePrefixRule{Prefix: "Q"},
			&LenientCatalogFeedManifestRequiredCodeRule{Message: "lenient catalog feed manifest needs an entry"},
		},
	}
}

// LenientCatalogFeedManifestStore keeps lenient catalog feed manifests by code.
type LenientCatalogFeedManifestStore interface {
	Find(code string) (*LenientCatalogFeedManifest, bool)
	Save(item *LenientCatalogFeedManifest)
	Remove(code string) bool
	List() []*LenientCatalogFeedManifest
}

// MemoryLenientCatalogFeedManifestStore keeps records in memory, in the order they were first saved.
type MemoryLenientCatalogFeedManifestStore struct {
	Items map[string]*LenientCatalogFeedManifest
	Order []string
}

var _ LenientCatalogFeedManifestStore = (*MemoryLenientCatalogFeedManifestStore)(nil)

func (m *MemoryLenientCatalogFeedManifestStore) Find(code string) (*LenientCatalogFeedManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientCatalogFeedManifestStore) Save(item *LenientCatalogFeedManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientCatalogFeedManifestStore) Remove(code string) bool {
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

func (m *MemoryLenientCatalogFeedManifestStore) List() []*LenientCatalogFeedManifest {
	out := []*LenientCatalogFeedManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientCatalogFeedManifestStore() LenientCatalogFeedManifestStore {
	return &MemoryLenientCatalogFeedManifestStore{
		Items: map[string]*LenientCatalogFeedManifest{},
		Order: []string{},
	}
}

// CachedLenientCatalogFeedManifestStore serves reads from a short-lived cache in front of another store.
type CachedLenientCatalogFeedManifestStore struct {
	Inner  LenientCatalogFeedManifestStore
	Cache  *cache.TTLCache[*LenientCatalogFeedManifest]
	Hits   int
	Misses int
}

var _ LenientCatalogFeedManifestStore = (*CachedLenientCatalogFeedManifestStore)(nil)

func (c *CachedLenientCatalogFeedManifestStore) Find(code string) (*LenientCatalogFeedManifest, bool) {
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

func (c *CachedLenientCatalogFeedManifestStore) Save(item *LenientCatalogFeedManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientCatalogFeedManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientCatalogFeedManifestStore) List() []*LenientCatalogFeedManifest {
	return c.Inner.List()
}

func NewCachedLenientCatalogFeedManifestStore(inner LenientCatalogFeedManifestStore, ttl int, clockValue clock.Clock) LenientCatalogFeedManifestStore {
	return &CachedLenientCatalogFeedManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientCatalogFeedManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientCatalogFeedManifestQuery selects lenient catalog feed manifests. Empty fields match all.
type LenientCatalogFeedManifestQuery struct {
	Source          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (l *LenientCatalogFeedManifestQuery) Matches(item *LenientCatalogFeedManifest) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.LeadTimeDays < l.MinLeadTimeDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientCatalogFeedManifestQuery) Apply(items []*LenientCatalogFeedManifest) []*LenientCatalogFeedManifest {
	matched := collections.Filter(items, func(candidate *LenientCatalogFeedManifest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientCatalogFeedManifests(store LenientCatalogFeedManifestStore, query *LenientCatalogFeedManifestQuery) []*LenientCatalogFeedManifest {
	return query.Apply(store.List())
}

// LenientCatalogFeedManifestView how screens and exports show a lenient catalog feed manifest.
type LenientCatalogFeedManifestView struct {
	Code             string
	Label            string
	Attempts         string
	LeadTimeDaysText string
	DescriptionText  string
	EndsAt           string
	Weight           string
	SourceText       string
	ChecksumText     string
	Pinned           string
	Category         string
	StatusLabel      string
}

func ToLenientCatalogFeedManifestView(item *LenientCatalogFeedManifest) *LenientCatalogFeedManifestView {
	return &LenientCatalogFeedManifestView{
		Code:             text.Truncate(item.Code, 80),
		Label:            item.Label,
		Attempts:         strconv.Itoa(item.Attempts),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		DescriptionText:  item.Description,
		EndsAt:           strconv.Itoa(item.EndsAt),
		Weight:           strconv.FormatFloat(item.Weight, 'f', 2, 64),
		SourceText:       item.Source,
		ChecksumText:     text.Truncate(item.Checksum, 80),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		Category:         item.Category,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLenientCatalogFeedManifestViews(items []*LenientCatalogFeedManifest) []*LenientCatalogFeedManifestView {
	views := []*LenientCatalogFeedManifestView{}
	for _, item := range items {
		views = append(views, ToLenientCatalogFeedManifestView(item))
	}
	return views
}

func SumLenientCatalogFeedManifestView(view *LenientCatalogFeedManifestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedLeadTimeDays) + float64(parsedEndsAt), nil
}

// LenientCatalogFeedManifestReport totals of lenient catalog feed manifests by source.
type LenientCatalogFeedManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientCatalogFeedManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientCatalogFeedManifestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLenientCatalogFeedManifestReport(title string, items []*LenientCatalogFeedManifest, clockValue clock.Clock) *LenientCatalogFeedManifestReport {
	groups := collections.GroupBy(items, func(entry *LenientCatalogFeedManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientCatalogFeedManifest) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientCatalogFeedManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientCatalogFeedManifestCoordinator moves lenient catalog feed manifests through their life cycle and
// keeps a journal of what it did.
type LenientCatalogFeedManifestCoordinator struct {
	Store     LenientCatalogFeedManifestStore
	Validator *LenientCatalogFeedManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientCatalogFeedManifestCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientCatalogFeedManifestCoordinator) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient catalog feed manifest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientCatalogFeedManifestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LenientCatalogFeedManifestCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient catalog feed manifest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientCatalogFeedManifestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LenientCatalogFeedManifestCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewLenientCatalogFeedManifestCoordinator(store LenientCatalogFeedManifestStore, clockValue clock.Clock) *LenientCatalogFeedManifestCoordinator {
	return &LenientCatalogFeedManifestCoordinator{
		Store:     store,
		Validator: DefaultLenientCatalogFeedManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLenientCatalogFeedManifest names the band a lenient catalog feed manifest score falls in.
func ClassifyLenientCatalogFeedManifest(score float64) string {
	if score < 55.8 {
		return "critical"
	}
	if score < 60.6 {
		return "low"
	}
	return "elevated"
}

func LenientCatalogFeedManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func LenientCatalogFeedManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
