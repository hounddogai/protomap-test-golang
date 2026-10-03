package preferencemanifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceReservationStatus where a preference reservation is in its life cycle.
type PreferenceReservationStatus string

const (
	PreferenceReservationStatusDraft     PreferenceReservationStatus = "draft"
	PreferenceReservationStatusPending   PreferenceReservationStatus = "pending"
	PreferenceReservationStatusActive    PreferenceReservationStatus = "active"
	PreferenceReservationStatusSuspended PreferenceReservationStatus = "suspended"
	PreferenceReservationStatusClosed    PreferenceReservationStatus = "closed"
)

// PreferenceReservation is one preference reservation, with what the planners need to act on it.
type PreferenceReservation struct {
	Code      string
	Label     string
	Score     float64
	PromoCode string
	Pinned    bool
	PackSize  int
	Country   string
	Notes     string
	CreatedAt int
	Status    PreferenceReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceReservation) IsTerminal() bool {
	switch p.Status {
	case PreferenceReservationStatusClosed:
		return true
	}
	return false
}

func (p *PreferenceReservation) CanMoveTo(next PreferenceReservationStatus) bool {
	switch p.Status {
	case PreferenceReservationStatusDraft:
		switch next {
		case PreferenceReservationStatusPending, PreferenceReservationStatusClosed:
			return true
		}
		return false
	case PreferenceReservationStatusPending:
		return next == PreferenceReservationStatusClosed
	case PreferenceReservationStatusActive:
		switch next {
		case PreferenceReservationStatusClosed:
			return true
		}
		return false
	case PreferenceReservationStatusSuspended:
		switch next {
		case PreferenceReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceReservation) MoveTo(next PreferenceReservationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference reservation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PreferenceReservation) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PreferenceReservation) EffectiveTotal() float64 {
	return math.Round(float64(p.CreatedAt)*p.Score*100) / 100
}

func (p *PreferenceReservation) Copy() *PreferenceReservation {
	return &PreferenceReservation{
		Code:      p.Code,
		Label:     p.Label,
		Score:     p.Score,
		PromoCode: p.PromoCode,
		Pinned:    p.Pinned,
		PackSize:  p.PackSize,
		Country:   p.Country,
		Notes:     p.Notes,
		CreatedAt: p.CreatedAt,
		Status:    p.Status,
	}
}

func (p *PreferenceReservation) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPreferenceReservation starts a preference reservation in status draft.
func NewPreferenceReservation(code string, label string) *PreferenceReservation {
	return &PreferenceReservation{
		Code:      code,
		Label:     label,
		Score:     0.0,
		PromoCode: "",
		Pinned:    false,
		PackSize:  0,
		Country:   "",
		Notes:     "",
		CreatedAt: 0,
		Status:    PreferenceReservationStatusDraft,
	}
}

// PreferenceReservationRule is a rule a preference reservation must pass. Check returns its problems, or
// none.
type PreferenceReservationRule interface {
	Check(item *PreferenceReservation) []string
}

type PreferenceReservationPromoCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceReservationRule = (*PreferenceReservationPromoCodeLengthRule)(nil)

func (p *PreferenceReservationPromoCodeLengthRule) Check(item *PreferenceReservation) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceReservationCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ PreferenceReservationRule = (*PreferenceReservationCreatedAtRangeRule)(nil)

func (p *PreferenceReservationCreatedAtRangeRule) Check(item *PreferenceReservation) []string {
	value := item.CreatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceReservationScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceReservationRule = (*PreferenceReservationScoreRangeRule)(nil)

func (p *PreferenceReservationScoreRangeRule) Check(item *PreferenceReservation) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceReservationCodePrefixRule struct {
	Prefix string
}

var _ PreferenceReservationRule = (*PreferenceReservationCodePrefixRule)(nil)

func (p *PreferenceReservationCodePrefixRule) Check(item *PreferenceReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PreferenceReservationValidator runs every rule of a preference reservation.
type PreferenceReservationValidator struct {
	Rules []PreferenceReservationRule
}

func (p *PreferenceReservationValidator) Validate(item *PreferenceReservation) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceReservationValidator) RequireValid(item *PreferenceReservation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceReservationValidator) ValidateAll(items []*PreferenceReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceReservationValidator() *PreferenceReservationValidator {
	return &PreferenceReservationValidator{
		Rules: []PreferenceReservationRule{
			&PreferenceReservationPromoCodeLengthRule{MaxLength: 80},
			&PreferenceReservationCreatedAtRangeRule{Min: 120, Max: 255},
			&PreferenceReservationScoreRangeRule{Min: 9.4, Max: 1935.7},
			&PreferenceReservationCodePrefixRule{Prefix: "X"},
		},
	}
}

// PreferenceReservationStore keeps preference reservations by code.
type PreferenceReservationStore interface {
	Find(code string) (*PreferenceReservation, bool)
	Save(item *PreferenceReservation)
	Remove(code string) bool
	List() []*PreferenceReservation
}

// MemoryPreferenceReservationStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceReservationStore struct {
	Items map[string]*PreferenceReservation
	Order []string
}

var _ PreferenceReservationStore = (*MemoryPreferenceReservationStore)(nil)

func (m *MemoryPreferenceReservationStore) Find(code string) (*PreferenceReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceReservationStore) Save(item *PreferenceReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceReservationStore) Remove(code string) bool {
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

func (m *MemoryPreferenceReservationStore) List() []*PreferenceReservation {
	out := []*PreferenceReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceReservationStore() PreferenceReservationStore {
	return &MemoryPreferenceReservationStore{Items: map[string]*PreferenceReservation{}, Order: []string{}}
}

// CachedPreferenceReservationStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceReservationStore struct {
	Inner  PreferenceReservationStore
	Cache  *cache.TTLCache[*PreferenceReservation]
	Hits   int
	Misses int
}

var _ PreferenceReservationStore = (*CachedPreferenceReservationStore)(nil)

func (c *CachedPreferenceReservationStore) Find(code string) (*PreferenceReservation, bool) {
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

func (c *CachedPreferenceReservationStore) Save(item *PreferenceReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceReservationStore) List() []*PreferenceReservation {
	return c.Inner.List()
}

func NewCachedPreferenceReservationStore(inner PreferenceReservationStore, ttl int, clockValue clock.Clock) PreferenceReservationStore {
	return &CachedPreferenceReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceReservationQuery selects preference reservations. Empty fields match all.
type PreferenceReservationQuery struct {
	Country     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PreferenceReservationQuery) Matches(item *PreferenceReservation) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceReservationQuery) Apply(items []*PreferenceReservation) []*PreferenceReservation {
	matched := collections.Filter(items, func(candidate *PreferenceReservation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceReservations(store PreferenceReservationStore, query *PreferenceReservationQuery) []*PreferenceReservation {
	return query.Apply(store.List())
}

// PreferenceReservationView how screens and exports show a preference reservation.
type PreferenceReservationView struct {
	Code        string
	Label       string
	ScoreText   string
	PromoCode   string
	Pinned      string
	PackSize    string
	CountryText string
	Notes       string
	CreatedAt   string
	StatusLabel string
}

func ToPreferenceReservationView(item *PreferenceReservation) *PreferenceReservationView {
	return &PreferenceReservationView{
		Code:        item.Code,
		Label:       item.Label,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		PromoCode:   text.Truncate(item.PromoCode, 120),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		PackSize:    strconv.Itoa(item.PackSize),
		CountryText: item.Country,
		Notes:       item.Notes,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceReservationViews(items []*PreferenceReservation) []*PreferenceReservationView {
	views := []*PreferenceReservationView{}
	for _, item := range items {
		views = append(views, ToPreferenceReservationView(item))
	}
	return views
}

func SumPreferenceReservationView(view *PreferenceReservationView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedScore + float64(parsedPackSize) + float64(parsedCreatedAt), nil
}

// PreferenceReservationReport totals of preference reservations by country.
type PreferenceReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceReservationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceReservationReport(title string, items []*PreferenceReservation, clockValue clock.Clock) *PreferenceReservationReport {
	groups := collections.GroupBy(items, func(entry *PreferenceReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PreferenceReservation) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PreferenceReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PreferenceReservationDesk moves preference reservations through their life cycle and keeps a journal of
// what it did.
type PreferenceReservationDesk struct {
	Store     PreferenceReservationStore
	Validator *PreferenceReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceReservationDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceReservationDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference reservation %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PreferenceReservationDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference reservation %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PreferenceReservationDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPreferenceReservationDesk(store PreferenceReservationStore, clockValue clock.Clock) *PreferenceReservationDesk {
	return &PreferenceReservationDesk{
		Store:     store,
		Validator: DefaultPreferenceReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePreferenceReservation runs the default retry policy against a probe that succeeds late.
func ProbePreferenceReservation() int {
	policy := retry.DefaultPolicy("preference-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PreferenceReservationBudgetFit counts how many amounts fit in a budget of 50058.0, in order.
func PreferenceReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50058.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PreferenceReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
