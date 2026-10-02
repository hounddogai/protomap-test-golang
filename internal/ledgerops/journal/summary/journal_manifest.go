package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalManifestStatus where a journal manifest is in its life cycle.
type JournalManifestStatus string

const (
	JournalManifestStatusNew     JournalManifestStatus = "new"
	JournalManifestStatusQueued  JournalManifestStatus = "queued"
	JournalManifestStatusRunning JournalManifestStatus = "running"
	JournalManifestStatusDone    JournalManifestStatus = "done"
	JournalManifestStatusFailed  JournalManifestStatus = "failed"
)

// JournalManifest is the record of a journal manifest and its current status.
type JournalManifest struct {
	Code      string
	Title     string
	Cost      float64
	CreatedAt int
	Locale    string
	Status    JournalManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalManifest) IsTerminal() bool {
	switch j.Status {
	case JournalManifestStatusFailed:
		return true
	}
	return false
}

func (j *JournalManifest) CanMoveTo(next JournalManifestStatus) bool {
	switch j.Status {
	case JournalManifestStatusNew:
		return next == JournalManifestStatusFailed
	case JournalManifestStatusQueued:
		return next == JournalManifestStatusFailed
	case JournalManifestStatusRunning:
		return next == JournalManifestStatusDone || next == JournalManifestStatusFailed
	case JournalManifestStatusDone:
		switch next {
		case JournalManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (j *JournalManifest) MoveTo(next JournalManifestStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal manifest %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.CreatedAt = int(time.Now().Unix())
	return nil
}

func (j *JournalManifest) Label() string {
	return fmt.Sprintf("%v (%v)", j.Code, j.Title)
}

func (j *JournalManifest) EffectiveVolume() float64 {
	return math.Round((j.Cost+float64(j.CreatedAt))*100) / 100
}

func (j *JournalManifest) Copy() *JournalManifest {
	return &JournalManifest{
		Code:      j.Code,
		Title:     j.Title,
		Cost:      j.Cost,
		CreatedAt: j.CreatedAt,
		Locale:    j.Locale,
		Status:    j.Status,
	}
}

func (j *JournalManifest) GroupKey() string {
	return text.Normalize(j.Locale)
}

// NewJournalManifest starts a journal manifest in status new.
func NewJournalManifest(code string, title string) *JournalManifest {
	return &JournalManifest{
		Code:      code,
		Title:     title,
		Cost:      0.0,
		CreatedAt: 0,
		Locale:    "",
		Status:    JournalManifestStatusNew,
	}
}

// JournalManifestRule is a rule a journal manifest must pass. Check returns its problems, or none.
type JournalManifestRule interface {
	Check(item *JournalManifest) []string
}

type JournalManifestAllowedTitleRule struct {
	Allowed []string
}

var _ JournalManifestRule = (*JournalManifestAllowedTitleRule)(nil)

func (j *JournalManifestAllowedTitleRule) Check(item *JournalManifest) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is duplicated", item.Title)}
	}
	return []string{}
}

type JournalManifestCodePrefixRule struct {
	Prefix string
}

var _ JournalManifestRule = (*JournalManifestCodePrefixRule)(nil)

func (j *JournalManifestCodePrefixRule) Check(item *JournalManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalManifestTitleLengthRule struct {
	MaxLength int
}

var _ JournalManifestRule = (*JournalManifestTitleLengthRule)(nil)

func (j *JournalManifestTitleLengthRule) Check(item *JournalManifest) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalManifestRequiredTitleRule struct {
	Message string
}

var _ JournalManifestRule = (*JournalManifestRequiredTitleRule)(nil)

func (j *JournalManifestRequiredTitleRule) Check(item *JournalManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalManifestValidator runs every rule of a journal manifest.
type JournalManifestValidator struct {
	Rules []JournalManifestRule
}

func (j *JournalManifestValidator) Validate(item *JournalManifest) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalManifestValidator) RequireValid(item *JournalManifest) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalManifestValidator) ValidateAll(items []*JournalManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalManifestValidator() *JournalManifestValidator {
	return &JournalManifestValidator{
		Rules: []JournalManifestRule{
			&JournalManifestAllowedTitleRule{Allowed: []string{"batched", "lenient", "fallback"}},
			&JournalManifestCodePrefixRule{Prefix: "OPS"},
			&JournalManifestTitleLengthRule{MaxLength: 86400},
			&JournalManifestRequiredTitleRule{Message: "journal manifest needs an entry"},
		},
	}
}

// JournalManifestStore keeps journal manifests by code.
type JournalManifestStore interface {
	Find(code string) (*JournalManifest, bool)
	Save(item *JournalManifest)
	Remove(code string) bool
	List() []*JournalManifest
}

// MemoryJournalManifestStore keeps records in memory, in the order they were first saved.
type MemoryJournalManifestStore struct {
	Items map[string]*JournalManifest
	Order []string
}

var _ JournalManifestStore = (*MemoryJournalManifestStore)(nil)

func (m *MemoryJournalManifestStore) Find(code string) (*JournalManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalManifestStore) Save(item *JournalManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalManifestStore) Remove(code string) bool {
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

func (m *MemoryJournalManifestStore) List() []*JournalManifest {
	out := []*JournalManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalManifestStore() JournalManifestStore {
	return &MemoryJournalManifestStore{Items: map[string]*JournalManifest{}, Order: []string{}}
}

// CachedJournalManifestStore serves reads from a short-lived cache in front of another store.
type CachedJournalManifestStore struct {
	Inner  JournalManifestStore
	Cache  *cache.TTLCache[*JournalManifest]
	Hits   int
	Misses int
}

var _ JournalManifestStore = (*CachedJournalManifestStore)(nil)

func (c *CachedJournalManifestStore) Find(code string) (*JournalManifest, bool) {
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

func (c *CachedJournalManifestStore) Save(item *JournalManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalManifestStore) List() []*JournalManifest {
	return c.Inner.List()
}

func NewCachedJournalManifestStore(inner JournalManifestStore, ttl int, clockValue clock.Clock) JournalManifestStore {
	return &CachedJournalManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalManifestQuery selects journal manifests. Empty fields match all.
type JournalManifestQuery struct {
	Locale       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (j *JournalManifestQuery) Matches(item *JournalManifest) bool {
	if j.Locale != "" && text.Normalize(item.Locale) != text.Normalize(j.Locale) {
		return false
	}
	if item.CreatedAt < j.MinCreatedAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalManifestQuery) Apply(items []*JournalManifest) []*JournalManifest {
	matched := collections.Filter(items, func(candidate *JournalManifest) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalManifests(store JournalManifestStore, query *JournalManifestQuery) []*JournalManifest {
	return query.Apply(store.List())
}

// JournalManifestView how screens and exports show a journal manifest.
type JournalManifestView struct {
	CodeText    string
	Title       string
	CostText    string
	CreatedAt   string
	Locale      string
	StatusLabel string
}

func ToJournalManifestView(item *JournalManifest) *JournalManifestView {
	return &JournalManifestView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       item.Title,
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Locale:      item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalManifestViews(items []*JournalManifest) []*JournalManifestView {
	views := []*JournalManifestView{}
	for _, item := range items {
		views = append(views, ToJournalManifestView(item))
	}
	return views
}

func SumJournalManifestView(view *JournalManifestView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedCost + float64(parsedCreatedAt), nil
}

// JournalManifestReport totals of journal manifests by locale.
type JournalManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalManifestReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalManifestReport(title string, items []*JournalManifest, clockValue clock.Clock) *JournalManifestReport {
	groups := collections.GroupBy(items, func(entry *JournalManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalManifest) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// JournalManifestDesk moves journal manifests through their life cycle and keeps a journal of what it did.
type JournalManifestDesk struct {
	Store     JournalManifestStore
	Validator *JournalManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (j *JournalManifestDesk) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalManifestDesk) Submit(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal manifest %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalManifestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (j *JournalManifestDesk) Settle(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal manifest %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalManifestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (j *JournalManifestDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalManifestDesk(store JournalManifestStore, clockValue clock.Clock) *JournalManifestDesk {
	return &JournalManifestDesk{
		Store:     store,
		Validator: DefaultJournalManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// JournalManifestBudgetFit counts how many amounts fit in a budget of 84020.0, in order.
func JournalManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84020.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func JournalManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeJournalManifest runs the default retry policy against a probe that succeeds late.
func ProbeJournalManifest() int {
	policy := retry.DefaultPolicy("journal-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
