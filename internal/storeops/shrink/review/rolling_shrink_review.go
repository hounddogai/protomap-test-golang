// Package review holds the rolling shrink review records of storeops's shrink work, and the rules, stores,
// and calculations around them.
package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingShrinkReviewStatus where a rolling shrink review is in its life cycle.
type RollingShrinkReviewStatus string

const (
	RollingShrinkReviewStatusNew     RollingShrinkReviewStatus = "new"
	RollingShrinkReviewStatusQueued  RollingShrinkReviewStatus = "queued"
	RollingShrinkReviewStatusRunning RollingShrinkReviewStatus = "running"
	RollingShrinkReviewStatusDone    RollingShrinkReviewStatus = "done"
	RollingShrinkReviewStatusFailed  RollingShrinkReviewStatus = "failed"
)

// RollingShrinkReview is one rolling shrink review, with what the planners need to act on it.
type RollingShrinkReview struct {
	Code         string
	Label        string
	Limit        int
	OwnerID      string
	DiscountRate float64
	Aisle        string
	Title        string
	Segment      string
	Pinned       bool
	Status       RollingShrinkReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingShrinkReview) IsTerminal() bool {
	switch r.Status {
	case RollingShrinkReviewStatusFailed:
		return true
	}
	return false
}

func (r *RollingShrinkReview) CanMoveTo(next RollingShrinkReviewStatus) bool {
	switch r.Status {
	case RollingShrinkReviewStatusNew:
		switch next {
		case RollingShrinkReviewStatusRunning:
			return true
		}
		return false
	case RollingShrinkReviewStatusQueued:
		switch next {
		case RollingShrinkReviewStatusRunning:
			return true
		}
		return false
	case RollingShrinkReviewStatusRunning:
		return next == RollingShrinkReviewStatusDone || next == RollingShrinkReviewStatusFailed
	case RollingShrinkReviewStatusDone:
		return next == RollingShrinkReviewStatusFailed
	}
	return false
}

func (r *RollingShrinkReview) MoveTo(next RollingShrinkReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling shrink review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingShrinkReview) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RollingShrinkReview) WeightedVolume() float64 {
	return math.Round(r.DiscountRate*float64(r.Limit)*100) / 100
}

func (r *RollingShrinkReview) Copy() *RollingShrinkReview {
	return &RollingShrinkReview{
		Code:         r.Code,
		Label:        r.Label,
		Limit:        r.Limit,
		OwnerID:      r.OwnerID,
		DiscountRate: r.DiscountRate,
		Aisle:        r.Aisle,
		Title:        r.Title,
		Segment:      r.Segment,
		Pinned:       r.Pinned,
		Status:       r.Status,
	}
}

func (r *RollingShrinkReview) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRollingShrinkReview starts a rolling shrink review in status new.
func NewRollingShrinkReview(code string, label string) *RollingShrinkReview {
	return &RollingShrinkReview{
		Code:         code,
		Label:        label,
		Limit:        0,
		OwnerID:      "",
		DiscountRate: 0.0,
		Aisle:        "",
		Title:        "",
		Segment:      "",
		Pinned:       false,
		Status:       RollingShrinkReviewStatusNew,
	}
}

// RollingShrinkReviewRule is a rule a rolling shrink review must pass. Check returns its problems, or none.
type RollingShrinkReviewRule interface {
	Check(item *RollingShrinkReview) []string
}

type RollingShrinkReviewDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ RollingShrinkReviewRule = (*RollingShrinkReviewDiscountRateRangeRule)(nil)

func (r *RollingShrinkReviewDiscountRateRangeRule) Check(item *RollingShrinkReview) []string {
	value := item.DiscountRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingShrinkReviewAisleLengthRule struct {
	MaxLength int
}

var _ RollingShrinkReviewRule = (*RollingShrinkReviewAisleLengthRule)(nil)

func (r *RollingShrinkReviewAisleLengthRule) Check(item *RollingShrinkReview) []string {
	size := len(item.Aisle)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingShrinkReviewLabelLengthRule struct {
	MaxLength int
}

var _ RollingShrinkReviewRule = (*RollingShrinkReviewLabelLengthRule)(nil)

func (r *RollingShrinkReviewLabelLengthRule) Check(item *RollingShrinkReview) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingShrinkReviewAllowedAisleRule struct {
	Allowed []string
}

var _ RollingShrinkReviewRule = (*RollingShrinkReviewAllowedAisleRule)(nil)

func (r *RollingShrinkReviewAllowedAisleRule) Check(item *RollingShrinkReview) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is blocked", item.Aisle)}
	}
	return []string{}
}

// RollingShrinkReviewValidator runs every rule of a rolling shrink review.
type RollingShrinkReviewValidator struct {
	Rules []RollingShrinkReviewRule
}

func (r *RollingShrinkReviewValidator) Validate(item *RollingShrinkReview) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingShrinkReviewValidator) RequireValid(item *RollingShrinkReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingShrinkReviewValidator) ValidateAll(items []*RollingShrinkReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingShrinkReviewValidator() *RollingShrinkReviewValidator {
	return &RollingShrinkReviewValidator{
		Rules: []RollingShrinkReviewRule{
			&RollingShrinkReviewDiscountRateRangeRule{Min: 3.6, Max: 2751.1},
			&RollingShrinkReviewAisleLengthRule{MaxLength: 3600},
			&RollingShrinkReviewLabelLengthRule{MaxLength: 32},
			&RollingShrinkReviewAllowedAisleRule{Allowed: []string{"adaptive", "scheduled"}},
		},
	}
}

// RollingShrinkReviewStore keeps rolling shrink reviews by code.
type RollingShrinkReviewStore interface {
	Find(code string) (*RollingShrinkReview, bool)
	Save(item *RollingShrinkReview)
	Remove(code string) bool
	List() []*RollingShrinkReview
}

// MemoryRollingShrinkReviewStore keeps records in memory, in the order they were first saved.
type MemoryRollingShrinkReviewStore struct {
	Items map[string]*RollingShrinkReview
	Order []string
}

var _ RollingShrinkReviewStore = (*MemoryRollingShrinkReviewStore)(nil)

func (m *MemoryRollingShrinkReviewStore) Find(code string) (*RollingShrinkReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingShrinkReviewStore) Save(item *RollingShrinkReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingShrinkReviewStore) Remove(code string) bool {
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

func (m *MemoryRollingShrinkReviewStore) List() []*RollingShrinkReview {
	out := []*RollingShrinkReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingShrinkReviewStore() RollingShrinkReviewStore {
	return &MemoryRollingShrinkReviewStore{Items: map[string]*RollingShrinkReview{}, Order: []string{}}
}

// CachedRollingShrinkReviewStore serves reads from a short-lived cache in front of another store.
type CachedRollingShrinkReviewStore struct {
	Inner  RollingShrinkReviewStore
	Cache  *cache.TTLCache[*RollingShrinkReview]
	Hits   int
	Misses int
}

var _ RollingShrinkReviewStore = (*CachedRollingShrinkReviewStore)(nil)

func (c *CachedRollingShrinkReviewStore) Find(code string) (*RollingShrinkReview, bool) {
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

func (c *CachedRollingShrinkReviewStore) Save(item *RollingShrinkReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingShrinkReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingShrinkReviewStore) List() []*RollingShrinkReview {
	return c.Inner.List()
}

func NewCachedRollingShrinkReviewStore(inner RollingShrinkReviewStore, ttl int, clockValue clock.Clock) RollingShrinkReviewStore {
	return &CachedRollingShrinkReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingShrinkReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingShrinkReviewQuery selects rolling shrink reviews. Empty fields match all.
type RollingShrinkReviewQuery struct {
	Segment  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (r *RollingShrinkReviewQuery) Matches(item *RollingShrinkReview) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.Limit < r.MinLimit {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingShrinkReviewQuery) Apply(items []*RollingShrinkReview) []*RollingShrinkReview {
	matched := collections.Filter(items, func(candidate *RollingShrinkReview) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingShrinkReviews(store RollingShrinkReviewStore, query *RollingShrinkReviewQuery) []*RollingShrinkReview {
	return query.Apply(store.List())
}

// RollingShrinkReviewView how screens and exports show a rolling shrink review.
type RollingShrinkReviewView struct {
	CodeText     string
	Label        string
	Limit        string
	OwnerIDText  string
	DiscountRate string
	AisleText    string
	Title        string
	Segment      string
	Pinned       string
	StatusLabel  string
}

func ToRollingShrinkReviewView(item *RollingShrinkReview) *RollingShrinkReviewView {
	return &RollingShrinkReviewView{
		CodeText:     item.Code,
		Label:        item.Label,
		Limit:        strconv.Itoa(item.Limit),
		OwnerIDText:  text.Truncate(item.OwnerID, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		AisleText:    item.Aisle,
		Title:        text.Truncate(item.Title, 64),
		Segment:      text.Truncate(item.Segment, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingShrinkReviewViews(items []*RollingShrinkReview) []*RollingShrinkReviewView {
	views := []*RollingShrinkReviewView{}
	for _, item := range items {
		views = append(views, ToRollingShrinkReviewView(item))
	}
	return views
}

func SumRollingShrinkReviewView(view *RollingShrinkReviewView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedLimit) + parsedDiscountRate, nil
}

// RollingShrinkReviewWorkflow moves rolling shrink reviews through their life cycle and keeps a journal of
// what it did.
type RollingShrinkReviewWorkflow struct {
	Store     RollingShrinkReviewStore
	Validator *RollingShrinkReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingShrinkReviewWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingShrinkReviewWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling shrink review %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingShrinkReviewStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingShrinkReviewWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling shrink review %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingShrinkReviewStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingShrinkReviewWorkflow) Scan(cutoff int) int {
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

func NewRollingShrinkReviewWorkflow(store RollingShrinkReviewStore, clockValue clock.Clock) *RollingShrinkReviewWorkflow {
	return &RollingShrinkReviewWorkflow{
		Store:     store,
		Validator: DefaultRollingShrinkReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RollingShrinkReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RollingShrinkReviewBudgetFit counts how many amounts fit in a budget of 45424.0, in order.
func RollingShrinkReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45424.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRollingShrinkReview runs the default retry policy against a probe that succeeds late.
func ProbeRollingShrinkReview() int {
	policy := retry.DefaultPolicy("rolling-shrink-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
