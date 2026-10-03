package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeReviewStatus where a fee review is in its life cycle.
type FeeReviewStatus string

const (
	FeeReviewStatusRequested FeeReviewStatus = "requested"
	FeeReviewStatusGranted   FeeReviewStatus = "granted"
	FeeReviewStatusRevoked   FeeReviewStatus = "revoked"
	FeeReviewStatusExpired   FeeReviewStatus = "expired"
)

// FeeReview is the record of a fee review and its current status.
type FeeReview struct {
	Code     string
	Label    string
	Reviewer string
	Retries  int
	Summary  string
	Status   FeeReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeReview) IsTerminal() bool {
	switch f.Status {
	case FeeReviewStatusExpired:
		return true
	}
	return false
}

func (f *FeeReview) CanMoveTo(next FeeReviewStatus) bool {
	switch f.Status {
	case FeeReviewStatusRequested:
		return next == FeeReviewStatusRevoked
	case FeeReviewStatusGranted:
		return next == FeeReviewStatusExpired
	case FeeReviewStatusRevoked:
		switch next {
		case FeeReviewStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FeeReview) MoveTo(next FeeReviewStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee review %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeReview) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FeeReview) MeasuredValue() float64 {
	return float64(f.Retries)
}

func (f *FeeReview) Copy() *FeeReview {
	return &FeeReview{
		Code:     f.Code,
		Label:    f.Label,
		Reviewer: f.Reviewer,
		Retries:  f.Retries,
		Summary:  f.Summary,
		Status:   f.Status,
	}
}

func (f *FeeReview) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFeeReview starts a fee review in status requested.
func NewFeeReview(code string, label string) *FeeReview {
	return &FeeReview{
		Code:     code,
		Label:    label,
		Reviewer: "",
		Retries:  0,
		Summary:  "",
		Status:   FeeReviewStatusRequested,
	}
}

// FeeReviewRule is a rule a fee review must pass. Check returns its problems, or none.
type FeeReviewRule interface {
	Check(item *FeeReview) []string
}

type FeeReviewAllowedLabelRule struct {
	Allowed []string
}

var _ FeeReviewRule = (*FeeReviewAllowedLabelRule)(nil)

func (f *FeeReviewAllowedLabelRule) Check(item *FeeReview) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type FeeReviewCodeLengthRule struct {
	MaxLength int
}

var _ FeeReviewRule = (*FeeReviewCodeLengthRule)(nil)

func (f *FeeReviewCodeLengthRule) Check(item *FeeReview) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeReviewRequiredLabelRule struct {
	Message string
}

var _ FeeReviewRule = (*FeeReviewRequiredLabelRule)(nil)

func (f *FeeReviewRequiredLabelRule) Check(item *FeeReview) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeReviewRequiredCodeRule struct {
	Message string
}

var _ FeeReviewRule = (*FeeReviewRequiredCodeRule)(nil)

func (f *FeeReviewRequiredCodeRule) Check(item *FeeReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeReviewSummaryLengthRule struct {
	MaxLength int
}

var _ FeeReviewRule = (*FeeReviewSummaryLengthRule)(nil)

func (f *FeeReviewSummaryLengthRule) Check(item *FeeReview) []string {
	size := len(item.Summary)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeReviewRequiredSummaryRule struct {
	Message string
}

var _ FeeReviewRule = (*FeeReviewRequiredSummaryRule)(nil)

func (f *FeeReviewRequiredSummaryRule) Check(item *FeeReview) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeReviewValidator runs every rule of a fee review.
type FeeReviewValidator struct {
	Rules []FeeReviewRule
}

func (f *FeeReviewValidator) Validate(item *FeeReview) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeReviewValidator) RequireValid(item *FeeReview) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeReviewValidator) ValidateAll(items []*FeeReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeReviewValidator() *FeeReviewValidator {
	return &FeeReviewValidator{
		Rules: []FeeReviewRule{
			&FeeReviewAllowedLabelRule{Allowed: []string{"lenient", "scheduled", "default"}},
			&FeeReviewCodeLengthRule{MaxLength: 86400},
			&FeeReviewRequiredLabelRule{Message: "fee review needs an entry"},
			&FeeReviewRequiredCodeRule{Message: "fee review needs a value"},
			&FeeReviewSummaryLengthRule{MaxLength: 64},
			&FeeReviewRequiredSummaryRule{Message: "fee review needs an entry"},
		},
	}
}

// FeeReviewStore keeps fee reviews by code.
type FeeReviewStore interface {
	Find(code string) (*FeeReview, bool)
	Save(item *FeeReview)
	Remove(code string) bool
	List() []*FeeReview
}

// MemoryFeeReviewStore keeps records in memory, in the order they were first saved.
type MemoryFeeReviewStore struct {
	Items map[string]*FeeReview
	Order []string
}

var _ FeeReviewStore = (*MemoryFeeReviewStore)(nil)

func (m *MemoryFeeReviewStore) Find(code string) (*FeeReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeReviewStore) Save(item *FeeReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeReviewStore) Remove(code string) bool {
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

func (m *MemoryFeeReviewStore) List() []*FeeReview {
	out := []*FeeReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeReviewStore() FeeReviewStore {
	return &MemoryFeeReviewStore{Items: map[string]*FeeReview{}, Order: []string{}}
}

// CachedFeeReviewStore serves reads from a short-lived cache in front of another store.
type CachedFeeReviewStore struct {
	Inner  FeeReviewStore
	Cache  *cache.TTLCache[*FeeReview]
	Hits   int
	Misses int
}

var _ FeeReviewStore = (*CachedFeeReviewStore)(nil)

func (c *CachedFeeReviewStore) Find(code string) (*FeeReview, bool) {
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

func (c *CachedFeeReviewStore) Save(item *FeeReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeReviewStore) List() []*FeeReview {
	return c.Inner.List()
}

func NewCachedFeeReviewStore(inner FeeReviewStore, ttl int, clockValue clock.Clock) FeeReviewStore {
	return &CachedFeeReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeReviewQuery selects fee reviews. Empty fields match all.
type FeeReviewQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FeeReviewQuery) Matches(item *FeeReview) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeReviewQuery) Apply(items []*FeeReview) []*FeeReview {
	matched := collections.Filter(items, func(candidate *FeeReview) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeReviews(store FeeReviewStore, query *FeeReviewQuery) []*FeeReview {
	return query.Apply(store.List())
}

// FeeReviewView how screens and exports show a fee review.
type FeeReviewView struct {
	Code        string
	Label       string
	Reviewer    string
	Retries     string
	Summary     string
	StatusLabel string
}

func ToFeeReviewView(item *FeeReview) *FeeReviewView {
	return &FeeReviewView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		Reviewer:    item.Reviewer,
		Retries:     strconv.Itoa(item.Retries),
		Summary:     text.Truncate(item.Summary, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeReviewViews(items []*FeeReview) []*FeeReviewView {
	views := []*FeeReviewView{}
	for _, item := range items {
		views = append(views, ToFeeReviewView(item))
	}
	return views
}

func SumFeeReviewView(view *FeeReviewView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRetries), nil
}

// FeeReviewService moves fee reviews through their life cycle and keeps a journal of what it did.
type FeeReviewService struct {
	Store     FeeReviewStore
	Validator *FeeReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FeeReviewService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeReviewService) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee review %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeReviewStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FeeReviewService) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee review %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeReviewStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FeeReviewService) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFeeReviewService(store FeeReviewStore, clockValue clock.Clock) *FeeReviewService {
	return &FeeReviewService{
		Store:     store,
		Validator: DefaultFeeReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// FeeReviewBudgetFit counts how many amounts fit in a budget of 68096.0, in order.
func FeeReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68096.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FeeReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFeeReview names the band a fee review score falls in.
func ClassifyFeeReview(score float64) string {
	if score < 51.2 {
		return "low"
	}
	if score < 76.4 {
		return "medium"
	}
	if score < 79.4 {
		return "elevated"
	}
	return "minimal"
}
