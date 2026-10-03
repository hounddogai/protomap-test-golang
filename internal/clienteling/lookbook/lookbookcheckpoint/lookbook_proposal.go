package lookbookcheckpoint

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

// LookbookProposalStatus where a lookbook proposal is in its life cycle.
type LookbookProposalStatus string

const (
	LookbookProposalStatusProposed  LookbookProposalStatus = "proposed"
	LookbookProposalStatusApproved  LookbookProposalStatus = "approved"
	LookbookProposalStatusRejected  LookbookProposalStatus = "rejected"
	LookbookProposalStatusWithdrawn LookbookProposalStatus = "withdrawn"
)

// LookbookProposal is one lookbook proposal, with what the planners need to act on it.
type LookbookProposal struct {
	Code      string
	Title     string
	TaxCode   string
	Margin    float64
	Quantity  int
	GraceDays int
	Country   string
	UnitPrice float64
	Channel   string
	Status    LookbookProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookProposal) IsTerminal() bool {
	switch l.Status {
	case LookbookProposalStatusWithdrawn:
		return true
	}
	return false
}

func (l *LookbookProposal) CanMoveTo(next LookbookProposalStatus) bool {
	switch l.Status {
	case LookbookProposalStatusProposed:
		return next == LookbookProposalStatusApproved || next == LookbookProposalStatusRejected
	case LookbookProposalStatusApproved:
		switch next {
		case LookbookProposalStatusWithdrawn:
			return true
		}
		return false
	case LookbookProposalStatusRejected:
		switch next {
		case LookbookProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookProposal) MoveTo(next LookbookProposalStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook proposal %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookProposal) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LookbookProposal) ProjectedValue() float64 {
	return math.Round((l.UnitPrice-float64(l.GraceDays))*100) / 100
}

func (l *LookbookProposal) Copy() *LookbookProposal {
	return &LookbookProposal{
		Code:      l.Code,
		Title:     l.Title,
		TaxCode:   l.TaxCode,
		Margin:    l.Margin,
		Quantity:  l.Quantity,
		GraceDays: l.GraceDays,
		Country:   l.Country,
		UnitPrice: l.UnitPrice,
		Channel:   l.Channel,
		Status:    l.Status,
	}
}

func (l *LookbookProposal) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLookbookProposal starts a lookbook proposal in status proposed.
func NewLookbookProposal(code string, title string) *LookbookProposal {
	return &LookbookProposal{
		Code:      code,
		Title:     title,
		TaxCode:   "",
		Margin:    0.0,
		Quantity:  0,
		GraceDays: 0,
		Country:   "",
		UnitPrice: 0.0,
		Channel:   "",
		Status:    LookbookProposalStatusProposed,
	}
}

// LookbookProposalRule is a rule a lookbook proposal must pass. Check returns its problems, or none.
type LookbookProposalRule interface {
	Check(item *LookbookProposal) []string
}

type LookbookProposalCodeLengthRule struct {
	MaxLength int
}

var _ LookbookProposalRule = (*LookbookProposalCodeLengthRule)(nil)

func (l *LookbookProposalCodeLengthRule) Check(item *LookbookProposal) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookProposalCountryLengthRule struct {
	MaxLength int
}

var _ LookbookProposalRule = (*LookbookProposalCountryLengthRule)(nil)

func (l *LookbookProposalCountryLengthRule) Check(item *LookbookProposal) []string {
	size := len(item.Country)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookProposalTitleLengthRule struct {
	MaxLength int
}

var _ LookbookProposalRule = (*LookbookProposalTitleLengthRule)(nil)

func (l *LookbookProposalTitleLengthRule) Check(item *LookbookProposal) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookProposalMarginRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookProposalRule = (*LookbookProposalMarginRangeRule)(nil)

func (l *LookbookProposalMarginRangeRule) Check(item *LookbookProposal) []string {
	value := item.Margin
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, l.Max))
	}
	return problems
}

// LookbookProposalValidator runs every rule of a lookbook proposal.
type LookbookProposalValidator struct {
	Rules []LookbookProposalRule
}

func (l *LookbookProposalValidator) Validate(item *LookbookProposal) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookProposalValidator) RequireValid(item *LookbookProposal) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookProposalValidator) ValidateAll(items []*LookbookProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookProposalValidator() *LookbookProposalValidator {
	return &LookbookProposalValidator{
		Rules: []LookbookProposalRule{
			&LookbookProposalCodeLengthRule{MaxLength: 86400},
			&LookbookProposalCountryLengthRule{MaxLength: 32},
			&LookbookProposalTitleLengthRule{MaxLength: 16},
			&LookbookProposalMarginRangeRule{Min: 4.6, Max: 2889.6},
		},
	}
}

// LookbookProposalStore keeps lookbook proposals by code.
type LookbookProposalStore interface {
	Find(code string) (*LookbookProposal, bool)
	Save(item *LookbookProposal)
	Remove(code string) bool
	List() []*LookbookProposal
}

// MemoryLookbookProposalStore keeps records in memory, in the order they were first saved.
type MemoryLookbookProposalStore struct {
	Items map[string]*LookbookProposal
	Order []string
}

var _ LookbookProposalStore = (*MemoryLookbookProposalStore)(nil)

func (m *MemoryLookbookProposalStore) Find(code string) (*LookbookProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookProposalStore) Save(item *LookbookProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookProposalStore) Remove(code string) bool {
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

func (m *MemoryLookbookProposalStore) List() []*LookbookProposal {
	out := []*LookbookProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookProposalStore() LookbookProposalStore {
	return &MemoryLookbookProposalStore{Items: map[string]*LookbookProposal{}, Order: []string{}}
}

// CachedLookbookProposalStore serves reads from a short-lived cache in front of another store.
type CachedLookbookProposalStore struct {
	Inner  LookbookProposalStore
	Cache  *cache.TTLCache[*LookbookProposal]
	Hits   int
	Misses int
}

var _ LookbookProposalStore = (*CachedLookbookProposalStore)(nil)

func (c *CachedLookbookProposalStore) Find(code string) (*LookbookProposal, bool) {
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

func (c *CachedLookbookProposalStore) Save(item *LookbookProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookProposalStore) List() []*LookbookProposal {
	return c.Inner.List()
}

func NewCachedLookbookProposalStore(inner LookbookProposalStore, ttl int, clockValue clock.Clock) LookbookProposalStore {
	return &CachedLookbookProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookProposalQuery selects lookbook proposals. Empty fields match all.
type LookbookProposalQuery struct {
	Country      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (l *LookbookProposalQuery) Matches(item *LookbookProposal) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.UnitPrice < l.MinUnitPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookProposalQuery) Apply(items []*LookbookProposal) []*LookbookProposal {
	matched := collections.Filter(items, func(candidate *LookbookProposal) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookProposals(store LookbookProposalStore, query *LookbookProposalQuery) []*LookbookProposal {
	return query.Apply(store.List())
}

// LookbookProposalView how screens and exports show a lookbook proposal.
type LookbookProposalView struct {
	Code         string
	Title        string
	TaxCode      string
	Margin       string
	QuantityText string
	GraceDays    string
	CountryText  string
	UnitPrice    string
	ChannelText  string
	StatusLabel  string
}

func ToLookbookProposalView(item *LookbookProposal) *LookbookProposalView {
	return &LookbookProposalView{
		Code:         text.Truncate(item.Code, 120),
		Title:        text.Truncate(item.Title, 80),
		TaxCode:      item.TaxCode,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		GraceDays:    strconv.Itoa(item.GraceDays),
		CountryText:  item.Country,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ChannelText:  item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookProposalViews(items []*LookbookProposal) []*LookbookProposalView {
	views := []*LookbookProposalView{}
	for _, item := range items {
		views = append(views, ToLookbookProposalView(item))
	}
	return views
}

func SumLookbookProposalView(view *LookbookProposalView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMargin + float64(parsedQuantity) + float64(parsedGraceDays), nil
}

// LookbookProposalReport totals of lookbook proposals by country.
type LookbookProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookProposalReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookProposalReport(title string, items []*LookbookProposal, clockValue clock.Clock) *LookbookProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &LookbookProposalReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LookbookProposalDesk moves lookbook proposals through their life cycle and keeps a journal of what it did.
type LookbookProposalDesk struct {
	Store     LookbookProposalStore
	Validator *LookbookProposalValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LookbookProposalDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookProposalDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook proposal %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LookbookProposalDesk) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook proposal %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LookbookProposalDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookProposalDesk(store LookbookProposalStore, clockValue clock.Clock) *LookbookProposalDesk {
	return &LookbookProposalDesk{
		Store:     store,
		Validator: DefaultLookbookProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLookbookProposal names the band a lookbook proposal score falls in.
func ClassifyLookbookProposal(score float64) string {
	if score < 2.2 {
		return "watch"
	}
	if score < 8.9 {
		return "high"
	}
	if score < 90.4 {
		return "low"
	}
	return "critical"
}

func MergeLookbookProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
