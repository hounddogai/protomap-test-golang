// Package digest holds the range review digest records of assortment's range review work, and the rules,
// stores, and calculations around them.
package digest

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

// RangeReviewDigestStatus where a range review digest is in its life cycle.
type RangeReviewDigestStatus string

const (
	RangeReviewDigestStatusRequested RangeReviewDigestStatus = "requested"
	RangeReviewDigestStatusGranted   RangeReviewDigestStatus = "granted"
	RangeReviewDigestStatusRevoked   RangeReviewDigestStatus = "revoked"
	RangeReviewDigestStatusExpired   RangeReviewDigestStatus = "expired"
)

// RangeReviewDigest is one range review digest, with what the planners need to act on it.
type RangeReviewDigest struct {
	Code         string
	Title        string
	ReorderPoint int
	Tags         []string
	DiscountRate float64
	Status       RangeReviewDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewDigest) IsTerminal() bool {
	switch r.Status {
	case RangeReviewDigestStatusExpired:
		return true
	}
	return false
}

func (r *RangeReviewDigest) CanMoveTo(next RangeReviewDigestStatus) bool {
	switch r.Status {
	case RangeReviewDigestStatusRequested:
		switch next {
		case RangeReviewDigestStatusRevoked, RangeReviewDigestStatusExpired:
			return true
		}
		return false
	case RangeReviewDigestStatusGranted:
		return next == RangeReviewDigestStatusExpired
	case RangeReviewDigestStatusRevoked:
		switch next {
		case RangeReviewDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewDigest) MoveTo(next RangeReviewDigestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review digest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewDigest) Label() string {
	return fmt.Sprintf("%v %v", "range review digest", r.Code)
}

func (r *RangeReviewDigest) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RangeReviewDigest) ProjectedLoad() float64 {
	return math.Round(float64(r.ReorderPoint)*r.DiscountRate*100) / 100
}

func (r *RangeReviewDigest) Copy() *RangeReviewDigest {
	return &RangeReviewDigest{
		Code:         r.Code,
		Title:        r.Title,
		ReorderPoint: r.ReorderPoint,
		Tags:         r.Tags,
		DiscountRate: r.DiscountRate,
		Status:       r.Status,
	}
}

func (r *RangeReviewDigest) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewDigest starts a range review digest in status requested.
func NewRangeReviewDigest(code string, title string) *RangeReviewDigest {
	return &RangeReviewDigest{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Tags:         []string{},
		DiscountRate: 0.0,
		Status:       RangeReviewDigestStatusRequested,
	}
}

// RangeReviewDigestRule is a rule a range review digest must pass. Check returns its problems, or none.
type RangeReviewDigestRule interface {
	Check(item *RangeReviewDigest) []string
}

type RangeReviewDigestReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewDigestRule = (*RangeReviewDigestReorderPointRangeRule)(nil)

func (r *RangeReviewDigestReorderPointRangeRule) Check(item *RangeReviewDigest) []string {
	value := item.ReorderPoint
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewDigestTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RangeReviewDigestRule = (*RangeReviewDigestTagsLimitRule)(nil)

func (r *RangeReviewDigestTagsLimitRule) Check(item *RangeReviewDigest) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type RangeReviewDigestRequiredCodeRule struct {
	Message string
}

var _ RangeReviewDigestRule = (*RangeReviewDigestRequiredCodeRule)(nil)

func (r *RangeReviewDigestRequiredCodeRule) Check(item *RangeReviewDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewDigestAllowedCodeRule struct {
	Allowed []string
}

var _ RangeReviewDigestRule = (*RangeReviewDigestAllowedCodeRule)(nil)

func (r *RangeReviewDigestAllowedCodeRule) Check(item *RangeReviewDigest) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type RangeReviewDigestRequiredTitleRule struct {
	Message string
}

var _ RangeReviewDigestRule = (*RangeReviewDigestRequiredTitleRule)(nil)

func (r *RangeReviewDigestRequiredTitleRule) Check(item *RangeReviewDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewDigestValidator runs every rule of a range review digest.
type RangeReviewDigestValidator struct {
	Rules []RangeReviewDigestRule
}

func (r *RangeReviewDigestValidator) Validate(item *RangeReviewDigest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewDigestValidator) RequireValid(item *RangeReviewDigest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewDigestValidator) ValidateAll(items []*RangeReviewDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewDigestValidator() *RangeReviewDigestValidator {
	return &RangeReviewDigestValidator{
		Rules: []RangeReviewDigestRule{
			&RangeReviewDigestReorderPointRangeRule{Min: 120, Max: 255},
			&RangeReviewDigestTagsLimitRule{MaxCount: 86400, Banned: []string{"fallback", "global"}},
			&RangeReviewDigestRequiredCodeRule{Message: "range review digest needs a value"},
			&RangeReviewDigestAllowedCodeRule{Allowed: []string{"scheduled", "seasonal", "scheduled"}},
			&RangeReviewDigestRequiredTitleRule{Message: "range review digest needs a value"},
		},
	}
}

// RangeReviewDigestStore keeps range review digests by code.
type RangeReviewDigestStore interface {
	Find(code string) (*RangeReviewDigest, bool)
	Save(item *RangeReviewDigest)
	Remove(code string) bool
	List() []*RangeReviewDigest
}

// MemoryRangeReviewDigestStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewDigestStore struct {
	Items map[string]*RangeReviewDigest
	Order []string
}

var _ RangeReviewDigestStore = (*MemoryRangeReviewDigestStore)(nil)

func (m *MemoryRangeReviewDigestStore) Find(code string) (*RangeReviewDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewDigestStore) Save(item *RangeReviewDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewDigestStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewDigestStore) List() []*RangeReviewDigest {
	out := []*RangeReviewDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewDigestStore() RangeReviewDigestStore {
	return &MemoryRangeReviewDigestStore{Items: map[string]*RangeReviewDigest{}, Order: []string{}}
}

// CachedRangeReviewDigestStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewDigestStore struct {
	Inner  RangeReviewDigestStore
	Cache  *cache.TTLCache[*RangeReviewDigest]
	Hits   int
	Misses int
}

var _ RangeReviewDigestStore = (*CachedRangeReviewDigestStore)(nil)

func (c *CachedRangeReviewDigestStore) Find(code string) (*RangeReviewDigest, bool) {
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

func (c *CachedRangeReviewDigestStore) Save(item *RangeReviewDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewDigestStore) List() []*RangeReviewDigest {
	return c.Inner.List()
}

func NewCachedRangeReviewDigestStore(inner RangeReviewDigestStore, ttl int, clockValue clock.Clock) RangeReviewDigestStore {
	return &CachedRangeReviewDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewDigestQuery selects range review digests. Empty fields match all.
type RangeReviewDigestQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *RangeReviewDigestQuery) Matches(item *RangeReviewDigest) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewDigestQuery) Apply(items []*RangeReviewDigest) []*RangeReviewDigest {
	matched := collections.Filter(items, func(candidate *RangeReviewDigest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewDigests(store RangeReviewDigestStore, query *RangeReviewDigestQuery) []*RangeReviewDigest {
	return query.Apply(store.List())
}

// RangeReviewDigestView how screens and exports show a range review digest.
type RangeReviewDigestView struct {
	Code         string
	TitleText    string
	ReorderPoint string
	DiscountRate string
	StatusLabel  string
}

func ToRangeReviewDigestView(item *RangeReviewDigest) *RangeReviewDigestView {
	return &RangeReviewDigestView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 80),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewDigestViews(items []*RangeReviewDigest) []*RangeReviewDigestView {
	views := []*RangeReviewDigestView{}
	for _, item := range items {
		views = append(views, ToRangeReviewDigestView(item))
	}
	return views
}

func SumRangeReviewDigestView(view *RangeReviewDigestView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedReorderPoint) + parsedDiscountRate, nil
}

// RangeReviewDigestReport totals of range review digests by title.
type RangeReviewDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewDigestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRangeReviewDigestReport(title string, items []*RangeReviewDigest, clockValue clock.Clock) *RangeReviewDigestReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewDigest) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewDigestWorkflow moves range review digests through their life cycle and keeps a journal of what
// it did.
type RangeReviewDigestWorkflow struct {
	Store     RangeReviewDigestStore
	Validator *RangeReviewDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewDigestWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewDigestWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review digest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *RangeReviewDigestWorkflow) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review digest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *RangeReviewDigestWorkflow) Sweep(cutoff int) int {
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

func NewRangeReviewDigestWorkflow(store RangeReviewDigestStore, clockValue clock.Clock) *RangeReviewDigestWorkflow {
	return &RangeReviewDigestWorkflow{
		Store:     store,
		Validator: DefaultRangeReviewDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RangeReviewDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeRangeReviewDigest runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewDigest() int {
	policy := retry.DefaultPolicy("range-review-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
