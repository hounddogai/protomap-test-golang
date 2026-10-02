package batch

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

// DemandReviewStatus where a demand review is in its life cycle.
type DemandReviewStatus string

const (
	DemandReviewStatusNew     DemandReviewStatus = "new"
	DemandReviewStatusQueued  DemandReviewStatus = "queued"
	DemandReviewStatusRunning DemandReviewStatus = "running"
	DemandReviewStatusDone    DemandReviewStatus = "done"
	DemandReviewStatusFailed  DemandReviewStatus = "failed"
)

// DemandReview is one demand review, with what the planners need to act on it.
type DemandReview struct {
	Code      string
	Title     string
	UnitPrice float64
	StoreID   string
	Rate      float64
	Visible   bool
	ListPrice float64
	Segment   string
	Label     string
	Status    DemandReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandReview) IsTerminal() bool {
	switch d.Status {
	case DemandReviewStatusFailed:
		return true
	}
	return false
}

func (d *DemandReview) CanMoveTo(next DemandReviewStatus) bool {
	switch d.Status {
	case DemandReviewStatusNew:
		return next == DemandReviewStatusFailed
	case DemandReviewStatusQueued:
		switch next {
		case DemandReviewStatusRunning, DemandReviewStatusFailed:
			return true
		}
		return false
	case DemandReviewStatusRunning:
		switch next {
		case DemandReviewStatusDone:
			return true
		}
		return false
	case DemandReviewStatusDone:
		switch next {
		case DemandReviewStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DemandReview) MoveTo(next DemandReviewStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand review %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "demand review", d.Code)
}

func (d *DemandReview) AdjustedVolume() float64 {
	return math.Round(d.ListPrice*d.Rate*100) / 100
}

func (d *DemandReview) Copy() *DemandReview {
	return &DemandReview{
		Code:      d.Code,
		Title:     d.Title,
		UnitPrice: d.UnitPrice,
		StoreID:   d.StoreID,
		Rate:      d.Rate,
		Visible:   d.Visible,
		ListPrice: d.ListPrice,
		Segment:   d.Segment,
		Label:     d.Label,
		Status:    d.Status,
	}
}

func (d *DemandReview) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDemandReview starts a demand review in status new.
func NewDemandReview(code string, title string) *DemandReview {
	return &DemandReview{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		StoreID:   "",
		Rate:      0.0,
		Visible:   false,
		ListPrice: 0.0,
		Segment:   "",
		Label:     "",
		Status:    DemandReviewStatusNew,
	}
}

// DemandReviewRule is a rule a demand review must pass. Check returns its problems, or none.
type DemandReviewRule interface {
	Check(item *DemandReview) []string
}

type DemandReviewVisibleGuardRule struct {
	Limit float64
}

var _ DemandReviewRule = (*DemandReviewVisibleGuardRule)(nil)

func (d *DemandReviewVisibleGuardRule) Check(item *DemandReview) []string {
	if item.Visible && item.UnitPrice > d.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while visible", item.UnitPrice, d.Limit)}
	}
	return []string{}
}

type DemandReviewTitleLengthRule struct {
	MaxLength int
}

var _ DemandReviewRule = (*DemandReviewTitleLengthRule)(nil)

func (d *DemandReviewTitleLengthRule) Check(item *DemandReview) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandReviewRequiredStoreIDRule struct {
	Message string
}

var _ DemandReviewRule = (*DemandReviewRequiredStoreIDRule)(nil)

func (d *DemandReviewRequiredStoreIDRule) Check(item *DemandReview) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandReviewRequiredTitleRule struct {
	Message string
}

var _ DemandReviewRule = (*DemandReviewRequiredTitleRule)(nil)

func (d *DemandReviewRequiredTitleRule) Check(item *DemandReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandReviewListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ DemandReviewRule = (*DemandReviewListPriceRangeRule)(nil)

func (d *DemandReviewListPriceRangeRule) Check(item *DemandReview) []string {
	value := item.ListPrice
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandReviewCodePrefixRule struct {
	Prefix string
}

var _ DemandReviewRule = (*DemandReviewCodePrefixRule)(nil)

func (d *DemandReviewCodePrefixRule) Check(item *DemandReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DemandReviewValidator runs every rule of a demand review.
type DemandReviewValidator struct {
	Rules []DemandReviewRule
}

func (d *DemandReviewValidator) Validate(item *DemandReview) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandReviewValidator) RequireValid(item *DemandReview) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandReviewValidator) ValidateAll(items []*DemandReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandReviewValidator() *DemandReviewValidator {
	return &DemandReviewValidator{
		Rules: []DemandReviewRule{
			&DemandReviewVisibleGuardRule{Limit: 6.1},
			&DemandReviewTitleLengthRule{MaxLength: 64},
			&DemandReviewRequiredStoreIDRule{Message: "demand review needs this field"},
			&DemandReviewRequiredTitleRule{Message: "demand review needs this field"},
			&DemandReviewListPriceRangeRule{Min: 9.5, Max: 370.0},
			&DemandReviewCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// DemandReviewStore keeps demand reviews by code.
type DemandReviewStore interface {
	Find(code string) (*DemandReview, bool)
	Save(item *DemandReview)
	Remove(code string) bool
	List() []*DemandReview
}

// MemoryDemandReviewStore keeps records in memory, in the order they were first saved.
type MemoryDemandReviewStore struct {
	Items map[string]*DemandReview
	Order []string
}

var _ DemandReviewStore = (*MemoryDemandReviewStore)(nil)

func (m *MemoryDemandReviewStore) Find(code string) (*DemandReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandReviewStore) Save(item *DemandReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandReviewStore) Remove(code string) bool {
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

func (m *MemoryDemandReviewStore) List() []*DemandReview {
	out := []*DemandReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandReviewStore() DemandReviewStore {
	return &MemoryDemandReviewStore{Items: map[string]*DemandReview{}, Order: []string{}}
}

// CachedDemandReviewStore serves reads from a short-lived cache in front of another store.
type CachedDemandReviewStore struct {
	Inner  DemandReviewStore
	Cache  *cache.TTLCache[*DemandReview]
	Hits   int
	Misses int
}

var _ DemandReviewStore = (*CachedDemandReviewStore)(nil)

func (c *CachedDemandReviewStore) Find(code string) (*DemandReview, bool) {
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

func (c *CachedDemandReviewStore) Save(item *DemandReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandReviewStore) List() []*DemandReview {
	return c.Inner.List()
}

func NewCachedDemandReviewStore(inner DemandReviewStore, ttl int, clockValue clock.Clock) DemandReviewStore {
	return &CachedDemandReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandReviewQuery selects demand reviews. Empty fields match all.
type DemandReviewQuery struct {
	Segment  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (d *DemandReviewQuery) Matches(item *DemandReview) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Rate < d.MinRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandReviewQuery) Apply(items []*DemandReview) []*DemandReview {
	matched := collections.Filter(items, func(candidate *DemandReview) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandReviews(store DemandReviewStore, query *DemandReviewQuery) []*DemandReview {
	return query.Apply(store.List())
}

// DemandReviewService moves demand reviews through their life cycle and keeps a journal of what it did.
type DemandReviewService struct {
	Store     DemandReviewStore
	Validator *DemandReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DemandReviewService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandReviewService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand review %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandReviewStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DemandReviewService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand review %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandReviewStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DemandReviewService) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandReviewService(store DemandReviewStore, clockValue clock.Clock) *DemandReviewService {
	return &DemandReviewService{
		Store:     store,
		Validator: DefaultDemandReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DemandReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ClassifyDemandReview names the band a demand review score falls in.
func ClassifyDemandReview(score float64) string {
	if score < 79.3 {
		return "watch"
	}
	if score < 93.8 {
		return "minimal"
	}
	return "ok"
}

// ProbeDemandReview runs the default retry policy against a probe that succeeds late.
func ProbeDemandReview() int {
	policy := retry.DefaultPolicy("demand-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDemandReviewCode puts a demand review code in its canonical DR- form.
func NormalizeDemandReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DR-") {
		return clean
	}
	return fmt.Sprintf("DR-%v", strings.ReplaceAll(clean, " ", "-"))
}
