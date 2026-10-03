package draft

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldReviewStatus where a payout hold review is in its life cycle.
type PayoutHoldReviewStatus string

const (
	PayoutHoldReviewStatusCreated   PayoutHoldReviewStatus = "created"
	PayoutHoldReviewStatusValidated PayoutHoldReviewStatus = "validated"
	PayoutHoldReviewStatusPublished PayoutHoldReviewStatus = "published"
	PayoutHoldReviewStatusRetired   PayoutHoldReviewStatus = "retired"
)

// PayoutHoldReview is the record of a payout hold review and its current status.
type PayoutHoldReview struct {
	Code     string
	Title    string
	Tags     []string
	Reviewer string
	Minimum  float64
	Archived bool
	Status   PayoutHoldReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldReview) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldReviewStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldReview) CanMoveTo(next PayoutHoldReviewStatus) bool {
	switch p.Status {
	case PayoutHoldReviewStatusCreated:
		switch next {
		case PayoutHoldReviewStatusPublished, PayoutHoldReviewStatusRetired:
			return true
		}
		return false
	case PayoutHoldReviewStatusValidated:
		switch next {
		case PayoutHoldReviewStatusRetired:
			return true
		}
		return false
	case PayoutHoldReviewStatusPublished:
		switch next {
		case PayoutHoldReviewStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldReview) MoveTo(next PayoutHoldReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldReview) Label() string {
	return fmt.Sprintf("%v %v", "payout hold review", p.Code)
}

func (p *PayoutHoldReview) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldReview) MeasuredValue() float64 {
	return p.Minimum
}

func (p *PayoutHoldReview) Copy() *PayoutHoldReview {
	return &PayoutHoldReview{
		Code:     p.Code,
		Title:    p.Title,
		Tags:     p.Tags,
		Reviewer: p.Reviewer,
		Minimum:  p.Minimum,
		Archived: p.Archived,
		Status:   p.Status,
	}
}

func (p *PayoutHoldReview) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPayoutHoldReview starts a payout hold review in status created.
func NewPayoutHoldReview(code string, title string) *PayoutHoldReview {
	return &PayoutHoldReview{
		Code:     code,
		Title:    title,
		Tags:     []string{},
		Reviewer: "",
		Minimum:  0.0,
		Archived: false,
		Status:   PayoutHoldReviewStatusCreated,
	}
}

// PayoutHoldReviewRule is a rule a payout hold review must pass. Check returns its problems, or none.
type PayoutHoldReviewRule interface {
	Check(item *PayoutHoldReview) []string
}

type PayoutHoldReviewRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldReviewRule = (*PayoutHoldReviewRequiredCodeRule)(nil)

func (p *PayoutHoldReviewRequiredCodeRule) Check(item *PayoutHoldReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldReviewAllowedReviewerRule struct {
	Allowed []string
}

var _ PayoutHoldReviewRule = (*PayoutHoldReviewAllowedReviewerRule)(nil)

func (p *PayoutHoldReviewAllowedReviewerRule) Check(item *PayoutHoldReview) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is inconsistent", item.Reviewer)}
	}
	return []string{}
}

type PayoutHoldReviewRequiredTitleRule struct {
	Message string
}

var _ PayoutHoldReviewRule = (*PayoutHoldReviewRequiredTitleRule)(nil)

func (p *PayoutHoldReviewRequiredTitleRule) Check(item *PayoutHoldReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldReviewTitleLengthRule struct {
	MaxLength int
}

var _ PayoutHoldReviewRule = (*PayoutHoldReviewTitleLengthRule)(nil)

func (p *PayoutHoldReviewTitleLengthRule) Check(item *PayoutHoldReview) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldReviewValidator runs every rule of a payout hold review.
type PayoutHoldReviewValidator struct {
	Rules []PayoutHoldReviewRule
}

func (p *PayoutHoldReviewValidator) Validate(item *PayoutHoldReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldReviewValidator) RequireValid(item *PayoutHoldReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldReviewValidator) ValidateAll(items []*PayoutHoldReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldReviewValidator() *PayoutHoldReviewValidator {
	return &PayoutHoldReviewValidator{
		Rules: []PayoutHoldReviewRule{
			&PayoutHoldReviewRequiredCodeRule{Message: "payout hold review needs a value"},
			&PayoutHoldReviewAllowedReviewerRule{Allowed: []string{"fallback"}},
			&PayoutHoldReviewRequiredTitleRule{Message: "payout hold review needs an entry"},
			&PayoutHoldReviewTitleLengthRule{MaxLength: 64},
		},
	}
}

// PayoutHoldReviewStore keeps payout hold reviews by code.
type PayoutHoldReviewStore interface {
	Find(code string) (*PayoutHoldReview, bool)
	Save(item *PayoutHoldReview)
	Remove(code string) bool
	List() []*PayoutHoldReview
}

// MemoryPayoutHoldReviewStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldReviewStore struct {
	Items map[string]*PayoutHoldReview
	Order []string
}

var _ PayoutHoldReviewStore = (*MemoryPayoutHoldReviewStore)(nil)

func (m *MemoryPayoutHoldReviewStore) Find(code string) (*PayoutHoldReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldReviewStore) Save(item *PayoutHoldReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldReviewStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldReviewStore) List() []*PayoutHoldReview {
	out := []*PayoutHoldReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldReviewStore() PayoutHoldReviewStore {
	return &MemoryPayoutHoldReviewStore{Items: map[string]*PayoutHoldReview{}, Order: []string{}}
}

// CachedPayoutHoldReviewStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldReviewStore struct {
	Inner  PayoutHoldReviewStore
	Cache  *cache.TTLCache[*PayoutHoldReview]
	Hits   int
	Misses int
}

var _ PayoutHoldReviewStore = (*CachedPayoutHoldReviewStore)(nil)

func (c *CachedPayoutHoldReviewStore) Find(code string) (*PayoutHoldReview, bool) {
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

func (c *CachedPayoutHoldReviewStore) Save(item *PayoutHoldReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldReviewStore) List() []*PayoutHoldReview {
	return c.Inner.List()
}

func NewCachedPayoutHoldReviewStore(inner PayoutHoldReviewStore, ttl int, clockValue clock.Clock) PayoutHoldReviewStore {
	return &CachedPayoutHoldReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldReview](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldReviewQuery selects payout hold reviews. Empty fields match all.
type PayoutHoldReviewQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PayoutHoldReviewQuery) Matches(item *PayoutHoldReview) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldReviewQuery) Apply(items []*PayoutHoldReview) []*PayoutHoldReview {
	matched := collections.Filter(items, func(candidate *PayoutHoldReview) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldReviews(store PayoutHoldReviewStore, query *PayoutHoldReviewQuery) []*PayoutHoldReview {
	return query.Apply(store.List())
}

// PayoutHoldReviewView how screens and exports show a payout hold review.
type PayoutHoldReviewView struct {
	CodeText     string
	Title        string
	ReviewerText string
	Minimum      string
	Archived     string
	StatusLabel  string
}

func ToPayoutHoldReviewView(item *PayoutHoldReview) *PayoutHoldReviewView {
	return &PayoutHoldReviewView{
		CodeText:     item.Code,
		Title:        item.Title,
		ReviewerText: item.Reviewer,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Archived:     fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldReviewViews(items []*PayoutHoldReview) []*PayoutHoldReviewView {
	views := []*PayoutHoldReviewView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldReviewView(item))
	}
	return views
}

func SumPayoutHoldReviewView(view *PayoutHoldReviewView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMinimum, nil
}

// PayoutHoldReviewService moves payout hold reviews through their life cycle and keeps a journal of what it
// did.
type PayoutHoldReviewService struct {
	Store     PayoutHoldReviewStore
	Validator *PayoutHoldReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldReviewService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldReviewService) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold review %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldReviewStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PayoutHoldReviewService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold review %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldReviewStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PayoutHoldReviewService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldReviewService(store PayoutHoldReviewStore, clockValue clock.Clock) *PayoutHoldReviewService {
	return &PayoutHoldReviewService{
		Store:     store,
		Validator: DefaultPayoutHoldReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PayoutHoldReviewBudgetFit counts how many amounts fit in a budget of 89643.0, in order.
func PayoutHoldReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89643.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PayoutHoldReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
