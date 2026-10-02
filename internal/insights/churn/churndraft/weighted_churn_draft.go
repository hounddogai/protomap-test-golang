// Package churndraft holds the weighted churn draft records of insights's churn work, and the rules, stores,
// and calculations around them.
package churndraft

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedChurnDraftStatus where a weighted churn draft is in its life cycle.
type WeightedChurnDraftStatus string

const (
	WeightedChurnDraftStatusPlanned    WeightedChurnDraftStatus = "planned"
	WeightedChurnDraftStatusScheduled  WeightedChurnDraftStatus = "scheduled"
	WeightedChurnDraftStatusInProgress WeightedChurnDraftStatus = "in_progress"
	WeightedChurnDraftStatusCompleted  WeightedChurnDraftStatus = "completed"
	WeightedChurnDraftStatusCancelled  WeightedChurnDraftStatus = "cancelled"
)

// WeightedChurnDraft is the record of a weighted churn draft and its current status.
type WeightedChurnDraft struct {
	Code         string
	Title        string
	Attributes   map[string]string
	OwnerID      string
	GraceDays    int
	Discount     float64
	WindowDays   int
	ContactEmail string
	ExpiresAt    int
	Status       WeightedChurnDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedChurnDraft) IsTerminal() bool {
	switch w.Status {
	case WeightedChurnDraftStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedChurnDraft) CanMoveTo(next WeightedChurnDraftStatus) bool {
	switch w.Status {
	case WeightedChurnDraftStatusPlanned:
		return next == WeightedChurnDraftStatusScheduled || next == WeightedChurnDraftStatusInProgress
	case WeightedChurnDraftStatusScheduled:
		switch next {
		case WeightedChurnDraftStatusCompleted:
			return true
		}
		return false
	case WeightedChurnDraftStatusInProgress:
		return next == WeightedChurnDraftStatusCancelled
	case WeightedChurnDraftStatusCompleted:
		switch next {
		case WeightedChurnDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedChurnDraft) MoveTo(next WeightedChurnDraftStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted churn draft %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedChurnDraft) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Title)
}

func (w *WeightedChurnDraft) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WeightedChurnDraft) ProjectedTotal() float64 {
	return math.Round((float64(w.ExpiresAt)+w.Discount)*100) / 100
}

func (w *WeightedChurnDraft) Copy() *WeightedChurnDraft {
	return &WeightedChurnDraft{
		Code:         w.Code,
		Title:        w.Title,
		Attributes:   w.Attributes,
		OwnerID:      w.OwnerID,
		GraceDays:    w.GraceDays,
		Discount:     w.Discount,
		WindowDays:   w.WindowDays,
		ContactEmail: w.ContactEmail,
		ExpiresAt:    w.ExpiresAt,
		Status:       w.Status,
	}
}

func (w *WeightedChurnDraft) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedChurnDraft starts a weighted churn draft in status planned.
func NewWeightedChurnDraft(code string, title string) *WeightedChurnDraft {
	return &WeightedChurnDraft{
		Code:         code,
		Title:        title,
		Attributes:   map[string]string{},
		OwnerID:      "",
		GraceDays:    0,
		Discount:     0.0,
		WindowDays:   0,
		ContactEmail: "",
		ExpiresAt:    0,
		Status:       WeightedChurnDraftStatusPlanned,
	}
}

// WeightedChurnDraftRule is a rule a weighted churn draft must pass. Check returns its problems, or none.
type WeightedChurnDraftRule interface {
	Check(item *WeightedChurnDraft) []string
}

type WeightedChurnDraftCodeLengthRule struct {
	MaxLength int
}

var _ WeightedChurnDraftRule = (*WeightedChurnDraftCodeLengthRule)(nil)

func (w *WeightedChurnDraftCodeLengthRule) Check(item *WeightedChurnDraft) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedChurnDraftRequiredTitleRule struct {
	Message string
}

var _ WeightedChurnDraftRule = (*WeightedChurnDraftRequiredTitleRule)(nil)

func (w *WeightedChurnDraftRequiredTitleRule) Check(item *WeightedChurnDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedChurnDraftGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedChurnDraftRule = (*WeightedChurnDraftGraceDaysRangeRule)(nil)

func (w *WeightedChurnDraftGraceDaysRangeRule) Check(item *WeightedChurnDraft) []string {
	value := item.GraceDays
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedChurnDraftWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedChurnDraftRule = (*WeightedChurnDraftWindowDaysRangeRule)(nil)

func (w *WeightedChurnDraftWindowDaysRangeRule) Check(item *WeightedChurnDraft) []string {
	value := item.WindowDays
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedChurnDraftValidator runs every rule of a weighted churn draft.
type WeightedChurnDraftValidator struct {
	Rules []WeightedChurnDraftRule
}

func (w *WeightedChurnDraftValidator) Validate(item *WeightedChurnDraft) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedChurnDraftValidator) RequireValid(item *WeightedChurnDraft) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedChurnDraftValidator) ValidateAll(items []*WeightedChurnDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedChurnDraftValidator() *WeightedChurnDraftValidator {
	return &WeightedChurnDraftValidator{
		Rules: []WeightedChurnDraftRule{
			&WeightedChurnDraftCodeLengthRule{MaxLength: 1000},
			&WeightedChurnDraftRequiredTitleRule{Message: "weighted churn draft needs an entry"},
			&WeightedChurnDraftGraceDaysRangeRule{Min: 255, Max: 255},
			&WeightedChurnDraftWindowDaysRangeRule{Min: 64, Max: 1000},
		},
	}
}

// WeightedChurnDraftStore keeps weighted churn drafts by code.
type WeightedChurnDraftStore interface {
	Find(code string) (*WeightedChurnDraft, bool)
	Save(item *WeightedChurnDraft)
	Remove(code string) bool
	List() []*WeightedChurnDraft
}

// MemoryWeightedChurnDraftStore keeps records in memory, in the order they were first saved.
type MemoryWeightedChurnDraftStore struct {
	Items map[string]*WeightedChurnDraft
	Order []string
}

var _ WeightedChurnDraftStore = (*MemoryWeightedChurnDraftStore)(nil)

func (m *MemoryWeightedChurnDraftStore) Find(code string) (*WeightedChurnDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedChurnDraftStore) Save(item *WeightedChurnDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedChurnDraftStore) Remove(code string) bool {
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

func (m *MemoryWeightedChurnDraftStore) List() []*WeightedChurnDraft {
	out := []*WeightedChurnDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedChurnDraftStore() WeightedChurnDraftStore {
	return &MemoryWeightedChurnDraftStore{Items: map[string]*WeightedChurnDraft{}, Order: []string{}}
}

// CachedWeightedChurnDraftStore serves reads from a short-lived cache in front of another store.
type CachedWeightedChurnDraftStore struct {
	Inner  WeightedChurnDraftStore
	Cache  *cache.TTLCache[*WeightedChurnDraft]
	Hits   int
	Misses int
}

var _ WeightedChurnDraftStore = (*CachedWeightedChurnDraftStore)(nil)

func (c *CachedWeightedChurnDraftStore) Find(code string) (*WeightedChurnDraft, bool) {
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

func (c *CachedWeightedChurnDraftStore) Save(item *WeightedChurnDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedChurnDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedChurnDraftStore) List() []*WeightedChurnDraft {
	return c.Inner.List()
}

func NewCachedWeightedChurnDraftStore(inner WeightedChurnDraftStore, ttl int, clockValue clock.Clock) WeightedChurnDraftStore {
	return &CachedWeightedChurnDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedChurnDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedChurnDraftQuery selects weighted churn drafts. Empty fields match all.
type WeightedChurnDraftQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (w *WeightedChurnDraftQuery) Matches(item *WeightedChurnDraft) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.GraceDays < w.MinGraceDays {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedChurnDraftQuery) Apply(items []*WeightedChurnDraft) []*WeightedChurnDraft {
	matched := collections.Filter(items, func(candidate *WeightedChurnDraft) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedChurnDrafts(store WeightedChurnDraftStore, query *WeightedChurnDraftQuery) []*WeightedChurnDraft {
	return query.Apply(store.List())
}

// WeightedChurnDraftView how screens and exports show a weighted churn draft.
type WeightedChurnDraftView struct {
	Code           string
	TitleText      string
	OwnerIDText    string
	GraceDays      string
	DiscountText   string
	WindowDaysText string
	ContactEmail   string
	ExpiresAt      string
	StatusLabel    string
}

func ToWeightedChurnDraftView(item *WeightedChurnDraft) *WeightedChurnDraftView {
	return &WeightedChurnDraftView{
		Code:           text.Truncate(item.Code, 64),
		TitleText:      item.Title,
		OwnerIDText:    item.OwnerID,
		GraceDays:      strconv.Itoa(item.GraceDays),
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		ContactEmail:   item.ContactEmail,
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedChurnDraftViews(items []*WeightedChurnDraft) []*WeightedChurnDraftView {
	views := []*WeightedChurnDraftView{}
	for _, item := range items {
		views = append(views, ToWeightedChurnDraftView(item))
	}
	return views
}

func SumWeightedChurnDraftView(view *WeightedChurnDraftView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedGraceDays) + parsedDiscount + float64(parsedWindowDays), nil
}

// WeightedChurnDraftService moves weighted churn drafts through their life cycle and keeps a journal of what
// it did.
type WeightedChurnDraftService struct {
	Store     WeightedChurnDraftStore
	Validator *WeightedChurnDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedChurnDraftService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedChurnDraftService) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted churn draft %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedChurnDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (w *WeightedChurnDraftService) Complete(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted churn draft %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedChurnDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (w *WeightedChurnDraftService) Scan(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedChurnDraftService(store WeightedChurnDraftStore, clockValue clock.Clock) *WeightedChurnDraftService {
	return &WeightedChurnDraftService{
		Store:     store,
		Validator: DefaultWeightedChurnDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeWeightedChurnDraftCode puts a weighted churn draft code in its canonical WCD- form.
func NormalizeWeightedChurnDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WCD-") {
		return clean
	}
	return fmt.Sprintf("WCD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedChurnDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeWeightedChurnDraft runs the default retry policy against a probe that succeeds late.
func ProbeWeightedChurnDraft() int {
	policy := retry.DefaultPolicy("weighted-churn-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedChurnDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
