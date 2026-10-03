// Package review holds the rolling localization review records of assortment's localization work, and the
// rules, stores, and calculations around them.
package review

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

// RollingLocalizationReviewStatus where a rolling localization review is in its life cycle.
type RollingLocalizationReviewStatus string

const (
	RollingLocalizationReviewStatusProposed  RollingLocalizationReviewStatus = "proposed"
	RollingLocalizationReviewStatusApproved  RollingLocalizationReviewStatus = "approved"
	RollingLocalizationReviewStatusRejected  RollingLocalizationReviewStatus = "rejected"
	RollingLocalizationReviewStatusWithdrawn RollingLocalizationReviewStatus = "withdrawn"
)

// RollingLocalizationReview is one rolling localization review, with what the planners need to act on it.
type RollingLocalizationReview struct {
	Code      string
	Title     string
	EndsAt    int
	Pinned    bool
	GraceDays int
	Segment   string
	Reviewer  string
	UpdatedAt int
	Timezone  string
	VendorID  string
	Country   string
	Status    RollingLocalizationReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingLocalizationReview) IsTerminal() bool {
	switch r.Status {
	case RollingLocalizationReviewStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingLocalizationReview) CanMoveTo(next RollingLocalizationReviewStatus) bool {
	switch r.Status {
	case RollingLocalizationReviewStatusProposed:
		switch next {
		case RollingLocalizationReviewStatusRejected:
			return true
		}
		return false
	case RollingLocalizationReviewStatusApproved:
		return next == RollingLocalizationReviewStatusWithdrawn
	case RollingLocalizationReviewStatusRejected:
		return next == RollingLocalizationReviewStatusWithdrawn
	}
	return false
}

func (r *RollingLocalizationReview) MoveTo(next RollingLocalizationReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling localization review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RollingLocalizationReview) Label() string {
	return fmt.Sprintf("%v %v", "rolling localization review", r.Code)
}

func (r *RollingLocalizationReview) NetExposure() float64 {
	return math.Round(float64(r.UpdatedAt)*float64(r.GraceDays)*100) / 100
}

func (r *RollingLocalizationReview) Copy() *RollingLocalizationReview {
	return &RollingLocalizationReview{
		Code:      r.Code,
		Title:     r.Title,
		EndsAt:    r.EndsAt,
		Pinned:    r.Pinned,
		GraceDays: r.GraceDays,
		Segment:   r.Segment,
		Reviewer:  r.Reviewer,
		UpdatedAt: r.UpdatedAt,
		Timezone:  r.Timezone,
		VendorID:  r.VendorID,
		Country:   r.Country,
		Status:    r.Status,
	}
}

func (r *RollingLocalizationReview) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRollingLocalizationReview starts a rolling localization review in status proposed.
func NewRollingLocalizationReview(code string, title string) *RollingLocalizationReview {
	return &RollingLocalizationReview{
		Code:      code,
		Title:     title,
		EndsAt:    0,
		Pinned:    false,
		GraceDays: 0,
		Segment:   "",
		Reviewer:  "",
		UpdatedAt: 0,
		Timezone:  "",
		VendorID:  "",
		Country:   "",
		Status:    RollingLocalizationReviewStatusProposed,
	}
}

// RollingLocalizationReviewRule is a rule a rolling localization review must pass. Check returns its
// problems, or none.
type RollingLocalizationReviewRule interface {
	Check(item *RollingLocalizationReview) []string
}

type RollingLocalizationReviewCodePrefixRule struct {
	Prefix string
}

var _ RollingLocalizationReviewRule = (*RollingLocalizationReviewCodePrefixRule)(nil)

func (r *RollingLocalizationReviewCodePrefixRule) Check(item *RollingLocalizationReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingLocalizationReviewRequiredCodeRule struct {
	Message string
}

var _ RollingLocalizationReviewRule = (*RollingLocalizationReviewRequiredCodeRule)(nil)

func (r *RollingLocalizationReviewRequiredCodeRule) Check(item *RollingLocalizationReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingLocalizationReviewRequiredTitleRule struct {
	Message string
}

var _ RollingLocalizationReviewRule = (*RollingLocalizationReviewRequiredTitleRule)(nil)

func (r *RollingLocalizationReviewRequiredTitleRule) Check(item *RollingLocalizationReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingLocalizationReviewCodeLengthRule struct {
	MaxLength int
}

var _ RollingLocalizationReviewRule = (*RollingLocalizationReviewCodeLengthRule)(nil)

func (r *RollingLocalizationReviewCodeLengthRule) Check(item *RollingLocalizationReview) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingLocalizationReviewValidator runs every rule of a rolling localization review.
type RollingLocalizationReviewValidator struct {
	Rules []RollingLocalizationReviewRule
}

func (r *RollingLocalizationReviewValidator) Validate(item *RollingLocalizationReview) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingLocalizationReviewValidator) RequireValid(item *RollingLocalizationReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingLocalizationReviewValidator) ValidateAll(items []*RollingLocalizationReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingLocalizationReviewValidator() *RollingLocalizationReviewValidator {
	return &RollingLocalizationReviewValidator{
		Rules: []RollingLocalizationReviewRule{
			&RollingLocalizationReviewCodePrefixRule{Prefix: "OPS"},
			&RollingLocalizationReviewRequiredCodeRule{Message: "rolling localization review needs a value"},
			&RollingLocalizationReviewRequiredTitleRule{Message: "rolling localization review needs a value"},
			&RollingLocalizationReviewCodeLengthRule{MaxLength: 86400},
		},
	}
}

// RollingLocalizationReviewStore keeps rolling localization reviews by code.
type RollingLocalizationReviewStore interface {
	Find(code string) (*RollingLocalizationReview, bool)
	Save(item *RollingLocalizationReview)
	Remove(code string) bool
	List() []*RollingLocalizationReview
}

// MemoryRollingLocalizationReviewStore keeps records in memory, in the order they were first saved.
type MemoryRollingLocalizationReviewStore struct {
	Items map[string]*RollingLocalizationReview
	Order []string
}

var _ RollingLocalizationReviewStore = (*MemoryRollingLocalizationReviewStore)(nil)

func (m *MemoryRollingLocalizationReviewStore) Find(code string) (*RollingLocalizationReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingLocalizationReviewStore) Save(item *RollingLocalizationReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingLocalizationReviewStore) Remove(code string) bool {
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

func (m *MemoryRollingLocalizationReviewStore) List() []*RollingLocalizationReview {
	out := []*RollingLocalizationReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingLocalizationReviewStore() RollingLocalizationReviewStore {
	return &MemoryRollingLocalizationReviewStore{
		Items: map[string]*RollingLocalizationReview{},
		Order: []string{},
	}
}

// CachedRollingLocalizationReviewStore serves reads from a short-lived cache in front of another store.
type CachedRollingLocalizationReviewStore struct {
	Inner  RollingLocalizationReviewStore
	Cache  *cache.TTLCache[*RollingLocalizationReview]
	Hits   int
	Misses int
}

var _ RollingLocalizationReviewStore = (*CachedRollingLocalizationReviewStore)(nil)

func (c *CachedRollingLocalizationReviewStore) Find(code string) (*RollingLocalizationReview, bool) {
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

func (c *CachedRollingLocalizationReviewStore) Save(item *RollingLocalizationReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingLocalizationReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingLocalizationReviewStore) List() []*RollingLocalizationReview {
	return c.Inner.List()
}

func NewCachedRollingLocalizationReviewStore(inner RollingLocalizationReviewStore, ttl int, clockValue clock.Clock) RollingLocalizationReviewStore {
	return &CachedRollingLocalizationReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingLocalizationReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingLocalizationReviewQuery selects rolling localization reviews. Empty fields match all.
type RollingLocalizationReviewQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (r *RollingLocalizationReviewQuery) Matches(item *RollingLocalizationReview) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.GraceDays < r.MinGraceDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingLocalizationReviewQuery) Apply(items []*RollingLocalizationReview) []*RollingLocalizationReview {
	matched := collections.Filter(items, func(candidate *RollingLocalizationReview) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingLocalizationReviews(store RollingLocalizationReviewStore, query *RollingLocalizationReviewQuery) []*RollingLocalizationReview {
	return query.Apply(store.List())
}

// RollingLocalizationReviewView how screens and exports show a rolling localization review.
type RollingLocalizationReviewView struct {
	Code        string
	Title       string
	EndsAtText  string
	Pinned      string
	GraceDays   string
	Segment     string
	Reviewer    string
	UpdatedAt   string
	Timezone    string
	VendorID    string
	Country     string
	StatusLabel string
}

func ToRollingLocalizationReviewView(item *RollingLocalizationReview) *RollingLocalizationReviewView {
	return &RollingLocalizationReviewView{
		Code:        item.Code,
		Title:       item.Title,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Segment:     item.Segment,
		Reviewer:    item.Reviewer,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Timezone:    item.Timezone,
		VendorID:    item.VendorID,
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingLocalizationReviewViews(items []*RollingLocalizationReview) []*RollingLocalizationReviewView {
	views := []*RollingLocalizationReviewView{}
	for _, item := range items {
		views = append(views, ToRollingLocalizationReviewView(item))
	}
	return views
}

func SumRollingLocalizationReviewView(view *RollingLocalizationReviewView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedGraceDays) + float64(parsedUpdatedAt), nil
}

// RollingLocalizationReviewReport totals of rolling localization reviews by segment.
type RollingLocalizationReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingLocalizationReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingLocalizationReviewReport) Render() string {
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

func BuildRollingLocalizationReviewReport(title string, items []*RollingLocalizationReview, clockValue clock.Clock) *RollingLocalizationReviewReport {
	groups := collections.GroupBy(items, func(entry *RollingLocalizationReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingLocalizationReview) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingLocalizationReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyRollingLocalizationReview names the band a rolling localization review score falls in.
func ClassifyRollingLocalizationReview(score float64) string {
	if score < 19.6 {
		return "critical"
	}
	if score < 19.9 {
		return "elevated"
	}
	if score < 30.9 {
		return "high"
	}
	if score < 54.7 {
		return "minimal"
	}
	return "ok"
}

func RollingLocalizationReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RollingLocalizationReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRollingLocalizationReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
