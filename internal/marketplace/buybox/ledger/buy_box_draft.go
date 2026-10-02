package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxDraftStatus where a buy box draft is in its life cycle.
type BuyBoxDraftStatus string

const (
	BuyBoxDraftStatusOpen     BuyBoxDraftStatus = "open"
	BuyBoxDraftStatusInReview BuyBoxDraftStatus = "in_review"
	BuyBoxDraftStatusResolved BuyBoxDraftStatus = "resolved"
	BuyBoxDraftStatusReopened BuyBoxDraftStatus = "reopened"
	BuyBoxDraftStatusArchived BuyBoxDraftStatus = "archived"
)

// BuyBoxDraft is the record of a buy box draft and its current status.
type BuyBoxDraft struct {
	Code        string
	Title       string
	Currency    string
	Ceiling     float64
	UpdatedAt   int
	WindowDays  int
	Pinned      bool
	ExternalRef string
	ExpiresAt   int
	Name        string
	Status      BuyBoxDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxDraft) IsTerminal() bool {
	switch b.Status {
	case BuyBoxDraftStatusArchived:
		return true
	}
	return false
}

func (b *BuyBoxDraft) CanMoveTo(next BuyBoxDraftStatus) bool {
	switch b.Status {
	case BuyBoxDraftStatusOpen:
		return next == BuyBoxDraftStatusArchived
	case BuyBoxDraftStatusInReview:
		switch next {
		case BuyBoxDraftStatusReopened, BuyBoxDraftStatusArchived:
			return true
		}
		return false
	case BuyBoxDraftStatusResolved:
		switch next {
		case BuyBoxDraftStatusReopened, BuyBoxDraftStatusArchived:
			return true
		}
		return false
	case BuyBoxDraftStatusReopened:
		return next == BuyBoxDraftStatusArchived
	}
	return false
}

func (b *BuyBoxDraft) MoveTo(next BuyBoxDraftStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box draft %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxDraft) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BuyBoxDraft) EffectiveValue() float64 {
	return math.Round(float64(b.WindowDays)*float64(b.UpdatedAt)*100) / 100
}

func (b *BuyBoxDraft) Copy() *BuyBoxDraft {
	return &BuyBoxDraft{
		Code:        b.Code,
		Title:       b.Title,
		Currency:    b.Currency,
		Ceiling:     b.Ceiling,
		UpdatedAt:   b.UpdatedAt,
		WindowDays:  b.WindowDays,
		Pinned:      b.Pinned,
		ExternalRef: b.ExternalRef,
		ExpiresAt:   b.ExpiresAt,
		Name:        b.Name,
		Status:      b.Status,
	}
}

func (b *BuyBoxDraft) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBuyBoxDraft starts a buy box draft in status open.
func NewBuyBoxDraft(code string, title string) *BuyBoxDraft {
	return &BuyBoxDraft{
		Code:        code,
		Title:       title,
		Currency:    "",
		Ceiling:     0.0,
		UpdatedAt:   0,
		WindowDays:  0,
		Pinned:      false,
		ExternalRef: "",
		ExpiresAt:   0,
		Name:        "",
		Status:      BuyBoxDraftStatusOpen,
	}
}

// BuyBoxDraftRule is a rule a buy box draft must pass. Check returns its problems, or none.
type BuyBoxDraftRule interface {
	Check(item *BuyBoxDraft) []string
}

type BuyBoxDraftPinnedGuardRule struct {
	Limit float64
}

var _ BuyBoxDraftRule = (*BuyBoxDraftPinnedGuardRule)(nil)

func (b *BuyBoxDraftPinnedGuardRule) Check(item *BuyBoxDraft) []string {
	if item.Pinned && item.Ceiling > b.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while pinned", item.Ceiling, b.Limit)}
	}
	return []string{}
}

type BuyBoxDraftWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxDraftRule = (*BuyBoxDraftWindowDaysRangeRule)(nil)

func (b *BuyBoxDraftWindowDaysRangeRule) Check(item *BuyBoxDraft) []string {
	value := item.WindowDays
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxDraftExternalRefLengthRule struct {
	MaxLength int
}

var _ BuyBoxDraftRule = (*BuyBoxDraftExternalRefLengthRule)(nil)

func (b *BuyBoxDraftExternalRefLengthRule) Check(item *BuyBoxDraft) []string {
	size := len(item.ExternalRef)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxDraftRequiredExternalRefRule struct {
	Message string
}

var _ BuyBoxDraftRule = (*BuyBoxDraftRequiredExternalRefRule)(nil)

func (b *BuyBoxDraftRequiredExternalRefRule) Check(item *BuyBoxDraft) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxDraftRequiredCurrencyRule struct {
	Message string
}

var _ BuyBoxDraftRule = (*BuyBoxDraftRequiredCurrencyRule)(nil)

func (b *BuyBoxDraftRequiredCurrencyRule) Check(item *BuyBoxDraft) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxDraftCurrencyLengthRule struct {
	MaxLength int
}

var _ BuyBoxDraftRule = (*BuyBoxDraftCurrencyLengthRule)(nil)

func (b *BuyBoxDraftCurrencyLengthRule) Check(item *BuyBoxDraft) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BuyBoxDraftValidator runs every rule of a buy box draft.
type BuyBoxDraftValidator struct {
	Rules []BuyBoxDraftRule
}

func (b *BuyBoxDraftValidator) Validate(item *BuyBoxDraft) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (b *BuyBoxDraftValidator) RequireValid(item *BuyBoxDraft) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxDraftValidator) ValidateAll(items []*BuyBoxDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxDraftValidator() *BuyBoxDraftValidator {
	return &BuyBoxDraftValidator{
		Rules: []BuyBoxDraftRule{
			&BuyBoxDraftPinnedGuardRule{Limit: 5.8},
			&BuyBoxDraftWindowDaysRangeRule{Min: 32, Max: 120},
			&BuyBoxDraftExternalRefLengthRule{MaxLength: 86400},
			&BuyBoxDraftRequiredExternalRefRule{Message: "buy box draft needs a value"},
			&BuyBoxDraftRequiredCurrencyRule{Message: "buy box draft needs an entry"},
			&BuyBoxDraftCurrencyLengthRule{MaxLength: 120},
		},
	}
}

// BuyBoxDraftStore keeps buy box drafts by code.
type BuyBoxDraftStore interface {
	Find(code string) (*BuyBoxDraft, bool)
	Save(item *BuyBoxDraft)
	Remove(code string) bool
	List() []*BuyBoxDraft
}

// MemoryBuyBoxDraftStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxDraftStore struct {
	Items map[string]*BuyBoxDraft
	Order []string
}

var _ BuyBoxDraftStore = (*MemoryBuyBoxDraftStore)(nil)

func (m *MemoryBuyBoxDraftStore) Find(code string) (*BuyBoxDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxDraftStore) Save(item *BuyBoxDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxDraftStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxDraftStore) List() []*BuyBoxDraft {
	out := []*BuyBoxDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxDraftStore() BuyBoxDraftStore {
	return &MemoryBuyBoxDraftStore{Items: map[string]*BuyBoxDraft{}, Order: []string{}}
}

// CachedBuyBoxDraftStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxDraftStore struct {
	Inner  BuyBoxDraftStore
	Cache  *cache.TTLCache[*BuyBoxDraft]
	Hits   int
	Misses int
}

var _ BuyBoxDraftStore = (*CachedBuyBoxDraftStore)(nil)

func (c *CachedBuyBoxDraftStore) Find(code string) (*BuyBoxDraft, bool) {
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

func (c *CachedBuyBoxDraftStore) Save(item *BuyBoxDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxDraftStore) List() []*BuyBoxDraft {
	return c.Inner.List()
}

func NewCachedBuyBoxDraftStore(inner BuyBoxDraftStore, ttl int, clockValue clock.Clock) BuyBoxDraftStore {
	return &CachedBuyBoxDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxDraftQuery selects buy box drafts. Empty fields match all.
type BuyBoxDraftQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (b *BuyBoxDraftQuery) Matches(item *BuyBoxDraft) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.WindowDays < b.MinWindowDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxDraftQuery) Apply(items []*BuyBoxDraft) []*BuyBoxDraft {
	matched := collections.Filter(items, func(candidate *BuyBoxDraft) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxDrafts(store BuyBoxDraftStore, query *BuyBoxDraftQuery) []*BuyBoxDraft {
	return query.Apply(store.List())
}

// BuyBoxDraftFactor is one step of the buy box draft calculation.
type BuyBoxDraftFactor interface {
	Describe() string
	Adjust(item *BuyBoxDraft, value float64) float64
}

type TieredBuyBoxDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxDraftFactor = (*TieredBuyBoxDraftAdjuster)(nil)

func (tbbda *TieredBuyBoxDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbda.Bounds))
}

func (tbbda *TieredBuyBoxDraftAdjuster) Adjust(item *BuyBoxDraft, value float64) float64 {
	for index := range len(tbbda.Bounds) {
		if value <= tbbda.Bounds[index] && index < len(tbbda.Rates) {
			return value * tbbda.Rates[index]
		}
	}
	return value
}

type BuyBoxDraftUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxDraftFactor = (*BuyBoxDraftUpdatedAtOffsetAdjuster)(nil)

func (b *BuyBoxDraftUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", b.Weight)
}

func (b *BuyBoxDraftUpdatedAtOffsetAdjuster) Adjust(item *BuyBoxDraft, value float64) float64 {
	return value + float64(item.UpdatedAt)*b.Weight
}

type MinimumBuyBoxDraftAdjuster struct {
	Minimum float64
}

var _ BuyBoxDraftFactor = (*MinimumBuyBoxDraftAdjuster)(nil)

func (m *MinimumBuyBoxDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxDraftAdjuster) Adjust(item *BuyBoxDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BuyBoxDraftEngine runs the buy box draft steps in order and keeps a trace of each.
type BuyBoxDraftEngine struct {
	Steps   []BuyBoxDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxDraftEngine) Evaluate(item *BuyBoxDraft) float64 {
	current := item.EffectiveValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxDraftEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxDraftEngine) EvaluateAll(items []*BuyBoxDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBuyBoxDraftEngine() *BuyBoxDraftEngine {
	return &BuyBoxDraftEngine{
		Steps: []BuyBoxDraftFactor{
			&TieredBuyBoxDraftAdjuster{
				Bounds: []float64{1177.0, 6051.0, 8576.0, 8777.0},
				Rates:  []float64{0.89, 1.15, 0.83, 0.81},
			},
			&BuyBoxDraftUpdatedAtOffsetAdjuster{Weight: 0.15},
			&MinimumBuyBoxDraftAdjuster{Minimum: 24.7},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 14351.9,
	}
}

// BuyBoxDraftView how screens and exports show a buy box draft.
type BuyBoxDraftView struct {
	Code          string
	Title         string
	Currency      string
	CeilingText   string
	UpdatedAtText string
	WindowDays    string
	Pinned        string
	ExternalRef   string
	ExpiresAt     string
	Name          string
	StatusLabel   string
}

func ToBuyBoxDraftView(item *BuyBoxDraft) *BuyBoxDraftView {
	return &BuyBoxDraftView{
		Code:          item.Code,
		Title:         item.Title,
		Currency:      item.Currency,
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		ExternalRef:   item.ExternalRef,
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		Name:          item.Name,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxDraftViews(items []*BuyBoxDraft) []*BuyBoxDraftView {
	views := []*BuyBoxDraftView{}
	for _, item := range items {
		views = append(views, ToBuyBoxDraftView(item))
	}
	return views
}

func SumBuyBoxDraftView(view *BuyBoxDraftView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedCeiling + float64(parsedUpdatedAt) + float64(parsedWindowDays), nil
}

// BuyBoxDraftManager moves buy box drafts through their life cycle and keeps a journal of what it did.
type BuyBoxDraftManager struct {
	Store     BuyBoxDraftStore
	Validator *BuyBoxDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BuyBoxDraftEngine
}

func (b *BuyBoxDraftManager) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxDraftManager) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box draft %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxDraftStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BuyBoxDraftManager) Complete(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box draft %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxDraftStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BuyBoxDraftManager) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("buy box draft %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BuyBoxDraftManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBuyBoxDraftManager(store BuyBoxDraftStore, clockValue clock.Clock) *BuyBoxDraftManager {
	return &BuyBoxDraftManager{
		Store:     store,
		Validator: DefaultBuyBoxDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBuyBoxDraftEngine(),
	}
}

// BuyBoxDraftBudgetFit counts how many amounts fit in a budget of 81447.0, in order.
func BuyBoxDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81447.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBuyBoxDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
