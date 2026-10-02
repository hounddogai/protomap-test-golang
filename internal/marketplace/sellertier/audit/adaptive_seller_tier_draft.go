package audit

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

// AdaptiveSellerTierDraftStatus where a adaptive seller tier draft is in its life cycle.
type AdaptiveSellerTierDraftStatus string

const (
	AdaptiveSellerTierDraftStatusProposed  AdaptiveSellerTierDraftStatus = "proposed"
	AdaptiveSellerTierDraftStatusApproved  AdaptiveSellerTierDraftStatus = "approved"
	AdaptiveSellerTierDraftStatusRejected  AdaptiveSellerTierDraftStatus = "rejected"
	AdaptiveSellerTierDraftStatusWithdrawn AdaptiveSellerTierDraftStatus = "withdrawn"
)

// AdaptiveSellerTierDraft is the record of a adaptive seller tier draft and its current status.
type AdaptiveSellerTierDraft struct {
	Code            string
	Title           string
	DurationMinutes int
	DiscountRate    float64
	Attempts        int
	Brand           string
	Status          AdaptiveSellerTierDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveSellerTierDraft) IsTerminal() bool {
	switch a.Status {
	case AdaptiveSellerTierDraftStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveSellerTierDraft) CanMoveTo(next AdaptiveSellerTierDraftStatus) bool {
	switch a.Status {
	case AdaptiveSellerTierDraftStatusProposed:
		switch next {
		case AdaptiveSellerTierDraftStatusWithdrawn:
			return true
		}
		return false
	case AdaptiveSellerTierDraftStatusApproved:
		return next == AdaptiveSellerTierDraftStatusRejected || next == AdaptiveSellerTierDraftStatusWithdrawn
	case AdaptiveSellerTierDraftStatusRejected:
		switch next {
		case AdaptiveSellerTierDraftStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveSellerTierDraft) MoveTo(next AdaptiveSellerTierDraftStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive seller tier draft %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveSellerTierDraft) Label() string {
	return fmt.Sprintf("%v %v", "adaptive seller tier draft", a.Code)
}

func (a *AdaptiveSellerTierDraft) NetVolume() float64 {
	return math.Round((a.DiscountRate-float64(a.DurationMinutes))*100) / 100
}

func (a *AdaptiveSellerTierDraft) Copy() *AdaptiveSellerTierDraft {
	return &AdaptiveSellerTierDraft{
		Code:            a.Code,
		Title:           a.Title,
		DurationMinutes: a.DurationMinutes,
		DiscountRate:    a.DiscountRate,
		Attempts:        a.Attempts,
		Brand:           a.Brand,
		Status:          a.Status,
	}
}

func (a *AdaptiveSellerTierDraft) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveSellerTierDraft starts a adaptive seller tier draft in status proposed.
func NewAdaptiveSellerTierDraft(code string, title string) *AdaptiveSellerTierDraft {
	return &AdaptiveSellerTierDraft{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		DiscountRate:    0.0,
		Attempts:        0,
		Brand:           "",
		Status:          AdaptiveSellerTierDraftStatusProposed,
	}
}

// AdaptiveSellerTierDraftRule is a rule a adaptive seller tier draft must pass. Check returns its problems,
// or none.
type AdaptiveSellerTierDraftRule interface {
	Check(item *AdaptiveSellerTierDraft) []string
}

type AdaptiveSellerTierDraftRequiredCodeRule struct {
	Message string
}

var _ AdaptiveSellerTierDraftRule = (*AdaptiveSellerTierDraftRequiredCodeRule)(nil)

func (a *AdaptiveSellerTierDraftRequiredCodeRule) Check(item *AdaptiveSellerTierDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveSellerTierDraftRequiredTitleRule struct {
	Message string
}

var _ AdaptiveSellerTierDraftRule = (*AdaptiveSellerTierDraftRequiredTitleRule)(nil)

func (a *AdaptiveSellerTierDraftRequiredTitleRule) Check(item *AdaptiveSellerTierDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveSellerTierDraftAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveSellerTierDraftRule = (*AdaptiveSellerTierDraftAttemptsRangeRule)(nil)

func (a *AdaptiveSellerTierDraftAttemptsRangeRule) Check(item *AdaptiveSellerTierDraft) []string {
	value := item.Attempts
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AdaptiveSellerTierDraftValidator runs every rule of a adaptive seller tier draft.
type AdaptiveSellerTierDraftValidator struct {
	Rules []AdaptiveSellerTierDraftRule
}

func (a *AdaptiveSellerTierDraftValidator) Validate(item *AdaptiveSellerTierDraft) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveSellerTierDraftValidator) RequireValid(item *AdaptiveSellerTierDraft) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveSellerTierDraftValidator) ValidateAll(items []*AdaptiveSellerTierDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveSellerTierDraftValidator() *AdaptiveSellerTierDraftValidator {
	return &AdaptiveSellerTierDraftValidator{
		Rules: []AdaptiveSellerTierDraftRule{
			&AdaptiveSellerTierDraftRequiredCodeRule{Message: "adaptive seller tier draft needs an entry"},
			&AdaptiveSellerTierDraftRequiredTitleRule{Message: "adaptive seller tier draft needs this field"},
			&AdaptiveSellerTierDraftAttemptsRangeRule{Min: 16, Max: 3600},
		},
	}
}

// AdaptiveSellerTierDraftStore keeps adaptive seller tier drafts by code.
type AdaptiveSellerTierDraftStore interface {
	Find(code string) (*AdaptiveSellerTierDraft, bool)
	Save(item *AdaptiveSellerTierDraft)
	Remove(code string) bool
	List() []*AdaptiveSellerTierDraft
}

// MemoryAdaptiveSellerTierDraftStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveSellerTierDraftStore struct {
	Items map[string]*AdaptiveSellerTierDraft
	Order []string
}

var _ AdaptiveSellerTierDraftStore = (*MemoryAdaptiveSellerTierDraftStore)(nil)

func (m *MemoryAdaptiveSellerTierDraftStore) Find(code string) (*AdaptiveSellerTierDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveSellerTierDraftStore) Save(item *AdaptiveSellerTierDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveSellerTierDraftStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveSellerTierDraftStore) List() []*AdaptiveSellerTierDraft {
	out := []*AdaptiveSellerTierDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveSellerTierDraftStore() AdaptiveSellerTierDraftStore {
	return &MemoryAdaptiveSellerTierDraftStore{Items: map[string]*AdaptiveSellerTierDraft{}, Order: []string{}}
}

// CachedAdaptiveSellerTierDraftStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveSellerTierDraftStore struct {
	Inner  AdaptiveSellerTierDraftStore
	Cache  *cache.TTLCache[*AdaptiveSellerTierDraft]
	Hits   int
	Misses int
}

var _ AdaptiveSellerTierDraftStore = (*CachedAdaptiveSellerTierDraftStore)(nil)

func (c *CachedAdaptiveSellerTierDraftStore) Find(code string) (*AdaptiveSellerTierDraft, bool) {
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

func (c *CachedAdaptiveSellerTierDraftStore) Save(item *AdaptiveSellerTierDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveSellerTierDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveSellerTierDraftStore) List() []*AdaptiveSellerTierDraft {
	return c.Inner.List()
}

func NewCachedAdaptiveSellerTierDraftStore(inner AdaptiveSellerTierDraftStore, ttl int, clockValue clock.Clock) AdaptiveSellerTierDraftStore {
	return &CachedAdaptiveSellerTierDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveSellerTierDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveSellerTierDraftQuery selects adaptive seller tier drafts. Empty fields match all.
type AdaptiveSellerTierDraftQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveSellerTierDraftQuery) Matches(item *AdaptiveSellerTierDraft) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Attempts < a.MinAttempts {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveSellerTierDraftQuery) Apply(items []*AdaptiveSellerTierDraft) []*AdaptiveSellerTierDraft {
	matched := collections.Filter(items, func(candidate *AdaptiveSellerTierDraft) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveSellerTierDrafts(store AdaptiveSellerTierDraftStore, query *AdaptiveSellerTierDraftQuery) []*AdaptiveSellerTierDraft {
	return query.Apply(store.List())
}

// AdaptiveSellerTierDraftView how screens and exports show a adaptive seller tier draft.
type AdaptiveSellerTierDraftView struct {
	CodeText            string
	Title               string
	DurationMinutesText string
	DiscountRate        string
	AttemptsText        string
	Brand               string
	StatusLabel         string
}

func ToAdaptiveSellerTierDraftView(item *AdaptiveSellerTierDraft) *AdaptiveSellerTierDraftView {
	return &AdaptiveSellerTierDraftView{
		CodeText:            item.Code,
		Title:               item.Title,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		AttemptsText:        strconv.Itoa(item.Attempts),
		Brand:               item.Brand,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveSellerTierDraftViews(items []*AdaptiveSellerTierDraft) []*AdaptiveSellerTierDraftView {
	views := []*AdaptiveSellerTierDraftView{}
	for _, item := range items {
		views = append(views, ToAdaptiveSellerTierDraftView(item))
	}
	return views
}

func SumAdaptiveSellerTierDraftView(view *AdaptiveSellerTierDraftView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedDiscountRate + float64(parsedAttempts), nil
}

// AdaptiveSellerTierDraftDesk moves adaptive seller tier drafts through their life cycle and keeps a journal
// of what it did.
type AdaptiveSellerTierDraftDesk struct {
	Store     AdaptiveSellerTierDraftStore
	Validator *AdaptiveSellerTierDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveSellerTierDraftDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveSellerTierDraftDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive seller tier draft %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveSellerTierDraftStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AdaptiveSellerTierDraftDesk) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive seller tier draft %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveSellerTierDraftStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AdaptiveSellerTierDraftDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveSellerTierDraftDesk(store AdaptiveSellerTierDraftStore, clockValue clock.Clock) *AdaptiveSellerTierDraftDesk {
	return &AdaptiveSellerTierDraftDesk{
		Store:     store,
		Validator: DefaultAdaptiveSellerTierDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AdaptiveSellerTierDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func AdaptiveSellerTierDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.08
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAdaptiveSellerTierDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
