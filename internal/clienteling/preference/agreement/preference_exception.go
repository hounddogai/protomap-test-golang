package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceExceptionStatus where a preference exception is in its life cycle.
type PreferenceExceptionStatus string

const (
	PreferenceExceptionStatusRequested PreferenceExceptionStatus = "requested"
	PreferenceExceptionStatusGranted   PreferenceExceptionStatus = "granted"
	PreferenceExceptionStatusRevoked   PreferenceExceptionStatus = "revoked"
	PreferenceExceptionStatusExpired   PreferenceExceptionStatus = "expired"
)

// PreferenceException is one preference exception, with what the planners need to act on it.
type PreferenceException struct {
	Code        string
	Title       string
	ExternalRef string
	Country     string
	Label       string
	Reviewer    string
	Attributes  map[string]string
	MarginRate  float64
	ListPrice   float64
	Archived    bool
	Status      PreferenceExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceException) IsTerminal() bool {
	switch p.Status {
	case PreferenceExceptionStatusExpired:
		return true
	}
	return false
}

func (p *PreferenceException) CanMoveTo(next PreferenceExceptionStatus) bool {
	switch p.Status {
	case PreferenceExceptionStatusRequested:
		return next == PreferenceExceptionStatusExpired
	case PreferenceExceptionStatusGranted:
		switch next {
		case PreferenceExceptionStatusRevoked, PreferenceExceptionStatusExpired:
			return true
		}
		return false
	case PreferenceExceptionStatusRevoked:
		switch next {
		case PreferenceExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceException) MoveTo(next PreferenceExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceException) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PreferenceException) EffectiveTotal() float64 {
	return math.Round((p.ListPrice+p.MarginRate)*100) / 100
}

func (p *PreferenceException) Copy() *PreferenceException {
	return &PreferenceException{
		Code:        p.Code,
		Title:       p.Title,
		ExternalRef: p.ExternalRef,
		Country:     p.Country,
		Label:       p.Label,
		Reviewer:    p.Reviewer,
		Attributes:  p.Attributes,
		MarginRate:  p.MarginRate,
		ListPrice:   p.ListPrice,
		Archived:    p.Archived,
		Status:      p.Status,
	}
}

func (p *PreferenceException) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPreferenceException starts a preference exception in status requested.
func NewPreferenceException(code string, title string) *PreferenceException {
	return &PreferenceException{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		Country:     "",
		Label:       "",
		Reviewer:    "",
		Attributes:  map[string]string{},
		MarginRate:  0.0,
		ListPrice:   0.0,
		Archived:    false,
		Status:      PreferenceExceptionStatusRequested,
	}
}

// PreferenceExceptionRule is a rule a preference exception must pass. Check returns its problems, or none.
type PreferenceExceptionRule interface {
	Check(item *PreferenceException) []string
}

type PreferenceExceptionListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceExceptionRule = (*PreferenceExceptionListPriceRangeRule)(nil)

func (p *PreferenceExceptionListPriceRangeRule) Check(item *PreferenceException) []string {
	value := item.ListPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceExceptionRequiredCodeRule struct {
	Message string
}

var _ PreferenceExceptionRule = (*PreferenceExceptionRequiredCodeRule)(nil)

func (p *PreferenceExceptionRequiredCodeRule) Check(item *PreferenceException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceExceptionMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceExceptionRule = (*PreferenceExceptionMarginRateRangeRule)(nil)

func (p *PreferenceExceptionMarginRateRangeRule) Check(item *PreferenceException) []string {
	value := item.MarginRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceExceptionRequiredCountryRule struct {
	Message string
}

var _ PreferenceExceptionRule = (*PreferenceExceptionRequiredCountryRule)(nil)

func (p *PreferenceExceptionRequiredCountryRule) Check(item *PreferenceException) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceExceptionTitleLengthRule struct {
	MaxLength int
}

var _ PreferenceExceptionRule = (*PreferenceExceptionTitleLengthRule)(nil)

func (p *PreferenceExceptionTitleLengthRule) Check(item *PreferenceException) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceExceptionValidator runs every rule of a preference exception.
type PreferenceExceptionValidator struct {
	Rules []PreferenceExceptionRule
}

func (p *PreferenceExceptionValidator) Validate(item *PreferenceException) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceExceptionValidator) RequireValid(item *PreferenceException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceExceptionValidator) ValidateAll(items []*PreferenceException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceExceptionValidator() *PreferenceExceptionValidator {
	return &PreferenceExceptionValidator{
		Rules: []PreferenceExceptionRule{
			&PreferenceExceptionListPriceRangeRule{Min: 0.7, Max: 1053.2},
			&PreferenceExceptionRequiredCodeRule{Message: "preference exception needs this field"},
			&PreferenceExceptionMarginRateRangeRule{Min: 7.9, Max: 2622.5},
			&PreferenceExceptionRequiredCountryRule{Message: "preference exception needs an entry"},
			&PreferenceExceptionTitleLengthRule{MaxLength: 3600},
		},
	}
}

// PreferenceExceptionStore keeps preference exceptions by code.
type PreferenceExceptionStore interface {
	Find(code string) (*PreferenceException, bool)
	Save(item *PreferenceException)
	Remove(code string) bool
	List() []*PreferenceException
}

// MemoryPreferenceExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceExceptionStore struct {
	Items map[string]*PreferenceException
	Order []string
}

var _ PreferenceExceptionStore = (*MemoryPreferenceExceptionStore)(nil)

func (m *MemoryPreferenceExceptionStore) Find(code string) (*PreferenceException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceExceptionStore) Save(item *PreferenceException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceExceptionStore) Remove(code string) bool {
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

func (m *MemoryPreferenceExceptionStore) List() []*PreferenceException {
	out := []*PreferenceException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceExceptionStore() PreferenceExceptionStore {
	return &MemoryPreferenceExceptionStore{Items: map[string]*PreferenceException{}, Order: []string{}}
}

// CachedPreferenceExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceExceptionStore struct {
	Inner  PreferenceExceptionStore
	Cache  *cache.TTLCache[*PreferenceException]
	Hits   int
	Misses int
}

var _ PreferenceExceptionStore = (*CachedPreferenceExceptionStore)(nil)

func (c *CachedPreferenceExceptionStore) Find(code string) (*PreferenceException, bool) {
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

func (c *CachedPreferenceExceptionStore) Save(item *PreferenceException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceExceptionStore) List() []*PreferenceException {
	return c.Inner.List()
}

func NewCachedPreferenceExceptionStore(inner PreferenceExceptionStore, ttl int, clockValue clock.Clock) PreferenceExceptionStore {
	return &CachedPreferenceExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceExceptionQuery selects preference exceptions. Empty fields match all.
type PreferenceExceptionQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PreferenceExceptionQuery) Matches(item *PreferenceException) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceExceptionQuery) Apply(items []*PreferenceException) []*PreferenceException {
	matched := collections.Filter(items, func(candidate *PreferenceException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceExceptions(store PreferenceExceptionStore, query *PreferenceExceptionQuery) []*PreferenceException {
	return query.Apply(store.List())
}

// PreferenceExceptionReport totals of preference exceptions by country.
type PreferenceExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceExceptionReport) Render() string {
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

func BuildPreferenceExceptionReport(title string, items []*PreferenceException, clockValue clock.Clock) *PreferenceExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &PreferenceExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PreferenceExceptionDesk moves preference exceptions through their life cycle and keeps a journal of what it
// did.
type PreferenceExceptionDesk struct {
	Store     PreferenceExceptionStore
	Validator *PreferenceExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceExceptionDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceExceptionDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference exception %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceExceptionStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PreferenceExceptionDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference exception %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceExceptionStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PreferenceExceptionDesk) Scan(cutoff int) int {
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

func NewPreferenceExceptionDesk(store PreferenceExceptionStore, clockValue clock.Clock) *PreferenceExceptionDesk {
	return &PreferenceExceptionDesk{
		Store:     store,
		Validator: DefaultPreferenceExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPreferenceException names the band a preference exception score falls in.
func ClassifyPreferenceException(score float64) string {
	if score < 31.2 {
		return "minimal"
	}
	if score < 32.3 {
		return "medium"
	}
	return "low"
}

// PreferenceExceptionBudgetFit counts how many amounts fit in a budget of 50350.0, in order.
func PreferenceExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50350.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
