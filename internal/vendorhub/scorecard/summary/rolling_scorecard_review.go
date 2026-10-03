package summary

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingScorecardReviewStatus where a rolling scorecard review is in its life cycle.
type RollingScorecardReviewStatus string

const (
	RollingScorecardReviewStatusDraft     RollingScorecardReviewStatus = "draft"
	RollingScorecardReviewStatusPending   RollingScorecardReviewStatus = "pending"
	RollingScorecardReviewStatusActive    RollingScorecardReviewStatus = "active"
	RollingScorecardReviewStatusSuspended RollingScorecardReviewStatus = "suspended"
	RollingScorecardReviewStatusClosed    RollingScorecardReviewStatus = "closed"
)

// RollingScorecardReview is one rolling scorecard review, with what the planners need to act on it.
type RollingScorecardReview struct {
	Code            string
	Title           string
	Budget          float64
	ContactEmail    string
	Limit           int
	Ratio           float64
	Aisle           string
	DurationMinutes int
	Pinned          bool
	VendorID        string
	Status          RollingScorecardReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingScorecardReview) IsTerminal() bool {
	switch r.Status {
	case RollingScorecardReviewStatusClosed:
		return true
	}
	return false
}

func (r *RollingScorecardReview) CanMoveTo(next RollingScorecardReviewStatus) bool {
	switch r.Status {
	case RollingScorecardReviewStatusDraft:
		return next == RollingScorecardReviewStatusClosed
	case RollingScorecardReviewStatusPending:
		switch next {
		case RollingScorecardReviewStatusActive:
			return true
		}
		return false
	case RollingScorecardReviewStatusActive:
		return next == RollingScorecardReviewStatusSuspended
	case RollingScorecardReviewStatusSuspended:
		return next == RollingScorecardReviewStatusClosed
	}
	return false
}

func (r *RollingScorecardReview) MoveTo(next RollingScorecardReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling scorecard review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingScorecardReview) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RollingScorecardReview) WeightedTotal() float64 {
	return math.Round(r.Budget*r.Ratio*100) / 100
}

func (r *RollingScorecardReview) Copy() *RollingScorecardReview {
	return &RollingScorecardReview{
		Code:            r.Code,
		Title:           r.Title,
		Budget:          r.Budget,
		ContactEmail:    r.ContactEmail,
		Limit:           r.Limit,
		Ratio:           r.Ratio,
		Aisle:           r.Aisle,
		DurationMinutes: r.DurationMinutes,
		Pinned:          r.Pinned,
		VendorID:        r.VendorID,
		Status:          r.Status,
	}
}

func (r *RollingScorecardReview) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingScorecardReview starts a rolling scorecard review in status draft.
func NewRollingScorecardReview(code string, title string) *RollingScorecardReview {
	return &RollingScorecardReview{
		Code:            code,
		Title:           title,
		Budget:          0.0,
		ContactEmail:    "",
		Limit:           0,
		Ratio:           0.0,
		Aisle:           "",
		DurationMinutes: 0,
		Pinned:          false,
		VendorID:        "",
		Status:          RollingScorecardReviewStatusDraft,
	}
}

// RollingScorecardReviewRule is a rule a rolling scorecard review must pass. Check returns its problems, or
// none.
type RollingScorecardReviewRule interface {
	Check(item *RollingScorecardReview) []string
}

type RollingScorecardReviewRequiredAisleRule struct {
	Message string
}

var _ RollingScorecardReviewRule = (*RollingScorecardReviewRequiredAisleRule)(nil)

func (r *RollingScorecardReviewRequiredAisleRule) Check(item *RollingScorecardReview) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingScorecardReviewLimitRangeRule struct {
	Min int
	Max int
}

var _ RollingScorecardReviewRule = (*RollingScorecardReviewLimitRangeRule)(nil)

func (r *RollingScorecardReviewLimitRangeRule) Check(item *RollingScorecardReview) []string {
	value := item.Limit
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingScorecardReviewTitleLengthRule struct {
	MaxLength int
}

var _ RollingScorecardReviewRule = (*RollingScorecardReviewTitleLengthRule)(nil)

func (r *RollingScorecardReviewTitleLengthRule) Check(item *RollingScorecardReview) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingScorecardReviewRequiredCodeRule struct {
	Message string
}

var _ RollingScorecardReviewRule = (*RollingScorecardReviewRequiredCodeRule)(nil)

func (r *RollingScorecardReviewRequiredCodeRule) Check(item *RollingScorecardReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingScorecardReviewValidator runs every rule of a rolling scorecard review.
type RollingScorecardReviewValidator struct {
	Rules []RollingScorecardReviewRule
}

func (r *RollingScorecardReviewValidator) Validate(item *RollingScorecardReview) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingScorecardReviewValidator) RequireValid(item *RollingScorecardReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingScorecardReviewValidator) ValidateAll(items []*RollingScorecardReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingScorecardReviewValidator() *RollingScorecardReviewValidator {
	return &RollingScorecardReviewValidator{
		Rules: []RollingScorecardReviewRule{
			&RollingScorecardReviewRequiredAisleRule{Message: "rolling scorecard review needs this field"},
			&RollingScorecardReviewLimitRangeRule{Min: 80, Max: 3600},
			&RollingScorecardReviewTitleLengthRule{MaxLength: 120},
			&RollingScorecardReviewRequiredCodeRule{Message: "rolling scorecard review needs a value"},
		},
	}
}

// RollingScorecardReviewStore keeps rolling scorecard reviews by code.
type RollingScorecardReviewStore interface {
	Find(code string) (*RollingScorecardReview, bool)
	Save(item *RollingScorecardReview)
	Remove(code string) bool
	List() []*RollingScorecardReview
}

// MemoryRollingScorecardReviewStore keeps records in memory, in the order they were first saved.
type MemoryRollingScorecardReviewStore struct {
	Items map[string]*RollingScorecardReview
	Order []string
}

var _ RollingScorecardReviewStore = (*MemoryRollingScorecardReviewStore)(nil)

func (m *MemoryRollingScorecardReviewStore) Find(code string) (*RollingScorecardReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingScorecardReviewStore) Save(item *RollingScorecardReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingScorecardReviewStore) Remove(code string) bool {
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

func (m *MemoryRollingScorecardReviewStore) List() []*RollingScorecardReview {
	out := []*RollingScorecardReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingScorecardReviewStore() RollingScorecardReviewStore {
	return &MemoryRollingScorecardReviewStore{Items: map[string]*RollingScorecardReview{}, Order: []string{}}
}

// CachedRollingScorecardReviewStore serves reads from a short-lived cache in front of another store.
type CachedRollingScorecardReviewStore struct {
	Inner  RollingScorecardReviewStore
	Cache  *cache.TTLCache[*RollingScorecardReview]
	Hits   int
	Misses int
}

var _ RollingScorecardReviewStore = (*CachedRollingScorecardReviewStore)(nil)

func (c *CachedRollingScorecardReviewStore) Find(code string) (*RollingScorecardReview, bool) {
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

func (c *CachedRollingScorecardReviewStore) Save(item *RollingScorecardReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingScorecardReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingScorecardReviewStore) List() []*RollingScorecardReview {
	return c.Inner.List()
}

func NewCachedRollingScorecardReviewStore(inner RollingScorecardReviewStore, ttl int, clockValue clock.Clock) RollingScorecardReviewStore {
	return &CachedRollingScorecardReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingScorecardReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingScorecardReviewQuery selects rolling scorecard reviews. Empty fields match all.
type RollingScorecardReviewQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RollingScorecardReviewQuery) Matches(item *RollingScorecardReview) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingScorecardReviewQuery) Apply(items []*RollingScorecardReview) []*RollingScorecardReview {
	matched := collections.Filter(items, func(candidate *RollingScorecardReview) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingScorecardReviews(store RollingScorecardReviewStore, query *RollingScorecardReviewQuery) []*RollingScorecardReview {
	return query.Apply(store.List())
}

// RollingScorecardReviewWorkflow moves rolling scorecard reviews through their life cycle and keeps a journal
// of what it did.
type RollingScorecardReviewWorkflow struct {
	Store     RollingScorecardReviewStore
	Validator *RollingScorecardReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingScorecardReviewWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingScorecardReviewWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling scorecard review %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingScorecardReviewStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingScorecardReviewWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling scorecard review %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingScorecardReviewStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingScorecardReviewWorkflow) Sweep(cutoff int) int {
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

func NewRollingScorecardReviewWorkflow(store RollingScorecardReviewStore, clockValue clock.Clock) *RollingScorecardReviewWorkflow {
	return &RollingScorecardReviewWorkflow{
		Store:     store,
		Validator: DefaultRollingScorecardReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRollingScorecardReview names the band a rolling scorecard review score falls in.
func ClassifyRollingScorecardReview(score float64) string {
	if score < 3.2 {
		return "elevated"
	}
	if score < 37.8 {
		return "critical"
	}
	return "low"
}

// NormalizeRollingScorecardReviewCode puts a rolling scorecard review code in its canonical RSR- form.
func NormalizeRollingScorecardReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RSR-") {
		return clean
	}
	return fmt.Sprintf("RSR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRollingScorecardReview runs the default retry policy against a probe that succeeds late.
func ProbeRollingScorecardReview() int {
	policy := retry.DefaultPolicy("rolling-scorecard-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
