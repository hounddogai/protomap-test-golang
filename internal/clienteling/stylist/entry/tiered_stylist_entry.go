// Package entry holds the tiered stylist entry records of clienteling's stylist work, and the rules, stores,
// and calculations around them.
package entry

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

// TieredStylistEntryStatus where a tiered stylist entry is in its life cycle.
type TieredStylistEntryStatus string

const (
	TieredStylistEntryStatusDraft     TieredStylistEntryStatus = "draft"
	TieredStylistEntryStatusPending   TieredStylistEntryStatus = "pending"
	TieredStylistEntryStatusActive    TieredStylistEntryStatus = "active"
	TieredStylistEntryStatusSuspended TieredStylistEntryStatus = "suspended"
	TieredStylistEntryStatusClosed    TieredStylistEntryStatus = "closed"
)

// TieredStylistEntry is a tiered stylist entry as the stylist team keeps it.
type TieredStylistEntry struct {
	Code            string
	Name            string
	Pinned          bool
	Limit           int
	ContactEmail    string
	UpdatedAt       int
	PromoCode       string
	SKU             string
	EndsAt          int
	DurationMinutes int
	Status          TieredStylistEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tse *TieredStylistEntry) IsTerminal() bool {
	switch tse.Status {
	case TieredStylistEntryStatusClosed:
		return true
	}
	return false
}

func (tse *TieredStylistEntry) CanMoveTo(next TieredStylistEntryStatus) bool {
	switch tse.Status {
	case TieredStylistEntryStatusDraft:
		switch next {
		case TieredStylistEntryStatusPending:
			return true
		}
		return false
	case TieredStylistEntryStatusPending:
		switch next {
		case TieredStylistEntryStatusActive, TieredStylistEntryStatusClosed:
			return true
		}
		return false
	case TieredStylistEntryStatusActive:
		return next == TieredStylistEntryStatusSuspended
	case TieredStylistEntryStatusSuspended:
		return next == TieredStylistEntryStatusClosed
	}
	return false
}

func (tse *TieredStylistEntry) MoveTo(next TieredStylistEntryStatus) error {
	if !tse.CanMoveTo(next) {
		return fmt.Errorf("tiered stylist entry %v cannot move from %v to %v", tse.Code, tse.Status, next)
	}
	tse.Status = next
	tse.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (tse *TieredStylistEntry) Label() string {
	return fmt.Sprintf("%v %v", "tiered stylist entry", tse.Code)
}

func (tse *TieredStylistEntry) NetLoad() float64 {
	return math.Round((float64(tse.EndsAt)+float64(tse.UpdatedAt))*100) / 100
}

func (tse *TieredStylistEntry) Copy() *TieredStylistEntry {
	return &TieredStylistEntry{
		Code:            tse.Code,
		Name:            tse.Name,
		Pinned:          tse.Pinned,
		Limit:           tse.Limit,
		ContactEmail:    tse.ContactEmail,
		UpdatedAt:       tse.UpdatedAt,
		PromoCode:       tse.PromoCode,
		SKU:             tse.SKU,
		EndsAt:          tse.EndsAt,
		DurationMinutes: tse.DurationMinutes,
		Status:          tse.Status,
	}
}

func (tse *TieredStylistEntry) GroupKey() string {
	return text.Normalize(tse.Name)
}

// NewTieredStylistEntry starts a tiered stylist entry in status draft.
func NewTieredStylistEntry(code string, name string) *TieredStylistEntry {
	return &TieredStylistEntry{
		Code:            code,
		Name:            name,
		Pinned:          false,
		Limit:           0,
		ContactEmail:    "",
		UpdatedAt:       0,
		PromoCode:       "",
		SKU:             "",
		EndsAt:          0,
		DurationMinutes: 0,
		Status:          TieredStylistEntryStatusDraft,
	}
}

// TieredStylistEntryRule is a rule a tiered stylist entry must pass. Check returns its problems, or none.
type TieredStylistEntryRule interface {
	Check(item *TieredStylistEntry) []string
}

type TieredStylistEntryRequiredContactEmailRule struct {
	Message string
}

var _ TieredStylistEntryRule = (*TieredStylistEntryRequiredContactEmailRule)(nil)

func (tsercer *TieredStylistEntryRequiredContactEmailRule) Check(item *TieredStylistEntry) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{tsercer.Message}
	}
	return []string{}
}

type TieredStylistEntryRequiredCodeRule struct {
	Message string
}

var _ TieredStylistEntryRule = (*TieredStylistEntryRequiredCodeRule)(nil)

func (tsercr *TieredStylistEntryRequiredCodeRule) Check(item *TieredStylistEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsercr.Message}
	}
	return []string{}
}

type TieredStylistEntryAllowedPromoCodeRule struct {
	Allowed []string
}

var _ TieredStylistEntryRule = (*TieredStylistEntryAllowedPromoCodeRule)(nil)

func (tseapcr *TieredStylistEntryAllowedPromoCodeRule) Check(item *TieredStylistEntry) []string {
	if len(tseapcr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tseapcr.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is not allowed", item.PromoCode)}
	}
	return []string{}
}

type TieredStylistEntryDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ TieredStylistEntryRule = (*TieredStylistEntryDurationMinutesRangeRule)(nil)

func (tsedmrr *TieredStylistEntryDurationMinutesRangeRule) Check(item *TieredStylistEntry) []string {
	value := item.DurationMinutes
	if value < tsedmrr.Min || value > tsedmrr.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, tsedmrr.Min, tsedmrr.Max)}
	}
	return []string{}
}

type TieredStylistEntryEndsAtRangeRule struct {
	Min int
	Max int
}

var _ TieredStylistEntryRule = (*TieredStylistEntryEndsAtRangeRule)(nil)

func (tseearr *TieredStylistEntryEndsAtRangeRule) Check(item *TieredStylistEntry) []string {
	value := item.EndsAt
	if value < tseearr.Min || value > tseearr.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, tseearr.Min, tseearr.Max)}
	}
	return []string{}
}

// TieredStylistEntryValidator runs every rule of a tiered stylist entry.
type TieredStylistEntryValidator struct {
	Rules []TieredStylistEntryRule
}

func (tsev *TieredStylistEntryValidator) Validate(item *TieredStylistEntry) []string {
	problems := []string{}
	for _, rule := range tsev.Rules {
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

func (tsev *TieredStylistEntryValidator) RequireValid(item *TieredStylistEntry) error {
	problems := tsev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsev *TieredStylistEntryValidator) ValidateAll(items []*TieredStylistEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredStylistEntryValidator() *TieredStylistEntryValidator {
	return &TieredStylistEntryValidator{
		Rules: []TieredStylistEntryRule{
			&TieredStylistEntryRequiredContactEmailRule{Message: "tiered stylist entry needs an entry"},
			&TieredStylistEntryRequiredCodeRule{Message: "tiered stylist entry needs a value"},
			&TieredStylistEntryAllowedPromoCodeRule{Allowed: []string{"global", "lenient", "manual"}},
			&TieredStylistEntryDurationMinutesRangeRule{Min: 32, Max: 64},
			&TieredStylistEntryEndsAtRangeRule{Min: 120, Max: 86400},
		},
	}
}

// TieredStylistEntryStore keeps tiered stylist entries by code.
type TieredStylistEntryStore interface {
	Find(code string) (*TieredStylistEntry, bool)
	Save(item *TieredStylistEntry)
	Remove(code string) bool
	List() []*TieredStylistEntry
}

// MemoryTieredStylistEntryStore keeps records in memory, in the order they were first saved.
type MemoryTieredStylistEntryStore struct {
	Items map[string]*TieredStylistEntry
	Order []string
}

var _ TieredStylistEntryStore = (*MemoryTieredStylistEntryStore)(nil)

func (m *MemoryTieredStylistEntryStore) Find(code string) (*TieredStylistEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredStylistEntryStore) Save(item *TieredStylistEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredStylistEntryStore) Remove(code string) bool {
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

func (m *MemoryTieredStylistEntryStore) List() []*TieredStylistEntry {
	out := []*TieredStylistEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredStylistEntryStore() TieredStylistEntryStore {
	return &MemoryTieredStylistEntryStore{Items: map[string]*TieredStylistEntry{}, Order: []string{}}
}

// CachedTieredStylistEntryStore serves reads from a short-lived cache in front of another store.
type CachedTieredStylistEntryStore struct {
	Inner  TieredStylistEntryStore
	Cache  *cache.TTLCache[*TieredStylistEntry]
	Hits   int
	Misses int
}

var _ TieredStylistEntryStore = (*CachedTieredStylistEntryStore)(nil)

func (c *CachedTieredStylistEntryStore) Find(code string) (*TieredStylistEntry, bool) {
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

func (c *CachedTieredStylistEntryStore) Save(item *TieredStylistEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredStylistEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredStylistEntryStore) List() []*TieredStylistEntry {
	return c.Inner.List()
}

func NewCachedTieredStylistEntryStore(inner TieredStylistEntryStore, ttl int, clockValue clock.Clock) TieredStylistEntryStore {
	return &CachedTieredStylistEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredStylistEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredStylistEntryQuery selects tiered stylist entries. Empty fields match all.
type TieredStylistEntryQuery struct {
	Name     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (tseq *TieredStylistEntryQuery) Matches(item *TieredStylistEntry) bool {
	if tseq.Name != "" && text.Normalize(item.Name) != text.Normalize(tseq.Name) {
		return false
	}
	if item.Limit < tseq.MinLimit {
		return false
	}
	if len(tseq.Statuses) > 0 && !slices.Contains(tseq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tseq *TieredStylistEntryQuery) Apply(items []*TieredStylistEntry) []*TieredStylistEntry {
	matched := collections.Filter(items, func(candidate *TieredStylistEntry) bool { return tseq.Matches(candidate) })
	if tseq.Limit > 0 && len(matched) > tseq.Limit {
		return collections.Take(matched, tseq.Limit)
	}
	return matched
}

func FindTieredStylistEntries(store TieredStylistEntryStore, query *TieredStylistEntryQuery) []*TieredStylistEntry {
	return query.Apply(store.List())
}

// TieredStylistEntryFactor is one step of the tiered stylist entry calculation.
type TieredStylistEntryFactor interface {
	Describe() string
	Adjust(item *TieredStylistEntry, value float64) float64
}

type NameTieredStylistEntryAdjuster struct {
	Factors map[string]float64
}

var _ TieredStylistEntryFactor = (*NameTieredStylistEntryAdjuster)(nil)

func (n *NameTieredStylistEntryAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredStylistEntryAdjuster) Adjust(item *TieredStylistEntry, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTieredStylistEntryAdjuster struct {
	Percent float64
}

var _ TieredStylistEntryFactor = (*PercentTieredStylistEntryAdjuster)(nil)

func (p *PercentTieredStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredStylistEntryAdjuster) Adjust(item *TieredStylistEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTieredStylistEntryAdjuster struct {
	Minimum float64
}

var _ TieredStylistEntryFactor = (*MinimumTieredStylistEntryAdjuster)(nil)

func (m *MinimumTieredStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredStylistEntryAdjuster) Adjust(item *TieredStylistEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapTieredStylistEntryAdjuster struct {
	Cap float64
}

var _ TieredStylistEntryFactor = (*CapTieredStylistEntryAdjuster)(nil)

func (c *CapTieredStylistEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredStylistEntryAdjuster) Adjust(item *TieredStylistEntry, value float64) float64 {
	return min(value, c.Cap)
}

// TieredStylistEntryEngine runs the tiered stylist entry steps in order and keeps a trace of each.
type TieredStylistEntryEngine struct {
	Steps   []TieredStylistEntryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsee *TieredStylistEntryEngine) Price(item *TieredStylistEntry) float64 {
	current := item.NetLoad()
	tsee.Trace = []string{}
	for _, step := range tsee.Steps {
		next := step.Adjust(item, current)
		tsee.Trace = append(tsee.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tsee.Floor, tsee.Ceiling)
}

func (tsee *TieredStylistEntryEngine) Explain() string {
	return strings.Join(tsee.Trace, "\n")
}

func (tsee *TieredStylistEntryEngine) EvaluateAll(items []*TieredStylistEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsee.Price(item)
	}
	return results
}

func DefaultTieredStylistEntryEngine() *TieredStylistEntryEngine {
	return &TieredStylistEntryEngine{
		Steps: []TieredStylistEntryFactor{
			&NameTieredStylistEntryAdjuster{Factors: map[string]float64{"central": 1.14}},
			&PercentTieredStylistEntryAdjuster{Percent: -24.5},
			&MinimumTieredStylistEntryAdjuster{Minimum: 17.7},
			&CapTieredStylistEntryAdjuster{Cap: 9125.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 40024.7,
	}
}

// TieredStylistEntryView how screens and exports show a tiered stylist entry.
type TieredStylistEntryView struct {
	Code            string
	Name            string
	Pinned          string
	Limit           string
	ContactEmail    string
	UpdatedAt       string
	PromoCode       string
	SKU             string
	EndsAt          string
	DurationMinutes string
	StatusLabel     string
}

func ToTieredStylistEntryView(item *TieredStylistEntry) *TieredStylistEntryView {
	return &TieredStylistEntryView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 80),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		Limit:           strconv.Itoa(item.Limit),
		ContactEmail:    text.Truncate(item.ContactEmail, 120),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		PromoCode:       item.PromoCode,
		SKU:             text.Truncate(item.SKU, 80),
		EndsAt:          strconv.Itoa(item.EndsAt),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredStylistEntryViews(items []*TieredStylistEntry) []*TieredStylistEntryView {
	views := []*TieredStylistEntryView{}
	for _, item := range items {
		views = append(views, ToTieredStylistEntryView(item))
	}
	return views
}

func SumTieredStylistEntryView(view *TieredStylistEntryView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedLimit) + float64(parsedUpdatedAt) + float64(parsedEndsAt), nil
}

// TieredStylistEntryService moves tiered stylist entries through their life cycle and keeps a journal of what
// it did.
type TieredStylistEntryService struct {
	Store     TieredStylistEntryStore
	Validator *TieredStylistEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredStylistEntryEngine
}

func (tses *TieredStylistEntryService) note(message string) {
	tses.Journal = append(tses.Journal, fmt.Sprintf("%v %v", tses.Clock.Now(), message))
}

func (tses *TieredStylistEntryService) Submit(code string) error {
	item, ok := tses.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered stylist entry %v not found", code)
	}
	if err := tses.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredStylistEntryStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tses.Store.Save(item)
	tses.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (tses *TieredStylistEntryService) Settle(code string, reason string) error {
	item, ok := tses.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered stylist entry %v not found", code)
	}
	if item.IsTerminal() {
		tses.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredStylistEntryStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tses.Store.Save(item)
	tses.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (tses *TieredStylistEntryService) Evaluate(code string) (float64, error) {
	item, ok := tses.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered stylist entry %v not found", code)
	}
	result := tses.Engine.Price(item)
	tses.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tses *TieredStylistEntryService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tses.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := tses.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tses.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredStylistEntryService(store TieredStylistEntryStore, clockValue clock.Clock) *TieredStylistEntryService {
	return &TieredStylistEntryService{
		Store:     store,
		Validator: DefaultTieredStylistEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredStylistEntryEngine(),
	}
}

func TieredStylistEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TieredStylistEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeTieredStylistEntry runs the default retry policy against a probe that succeeds late.
func ProbeTieredStylistEntry() int {
	policy := retry.DefaultPolicy("tiered-stylist-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TieredStylistEntryBudgetFit counts how many amounts fit in a budget of 200.0, in order.
func TieredStylistEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 200.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
