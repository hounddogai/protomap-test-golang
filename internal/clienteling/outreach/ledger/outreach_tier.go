package ledger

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

// OutreachTierStatus where a outreach tier is in its life cycle.
type OutreachTierStatus string

const (
	OutreachTierStatusRequested OutreachTierStatus = "requested"
	OutreachTierStatusGranted   OutreachTierStatus = "granted"
	OutreachTierStatusRevoked   OutreachTierStatus = "revoked"
	OutreachTierStatusExpired   OutreachTierStatus = "expired"
)

// OutreachTier is a outreach tier. Its code is unique within a tenant.
type OutreachTier struct {
	Code       string
	Title      string
	BasketSize int
	Country    string
	Notes      string
	Status     OutreachTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachTier) IsTerminal() bool {
	switch o.Status {
	case OutreachTierStatusExpired:
		return true
	}
	return false
}

func (o *OutreachTier) CanMoveTo(next OutreachTierStatus) bool {
	switch o.Status {
	case OutreachTierStatusRequested:
		switch next {
		case OutreachTierStatusExpired:
			return true
		}
		return false
	case OutreachTierStatusGranted:
		return next == OutreachTierStatusRevoked || next == OutreachTierStatusExpired
	case OutreachTierStatusRevoked:
		return next == OutreachTierStatusExpired
	}
	return false
}

func (o *OutreachTier) MoveTo(next OutreachTierStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach tier %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachTier) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OutreachTier) MeasuredValue() float64 {
	return float64(o.BasketSize)
}

func (o *OutreachTier) Copy() *OutreachTier {
	return &OutreachTier{
		Code:       o.Code,
		Title:      o.Title,
		BasketSize: o.BasketSize,
		Country:    o.Country,
		Notes:      o.Notes,
		Status:     o.Status,
	}
}

func (o *OutreachTier) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOutreachTier starts a outreach tier in status requested.
func NewOutreachTier(code string, title string) *OutreachTier {
	return &OutreachTier{
		Code:       code,
		Title:      title,
		BasketSize: 0,
		Country:    "",
		Notes:      "",
		Status:     OutreachTierStatusRequested,
	}
}

// OutreachTierRule is a rule a outreach tier must pass. Check returns its problems, or none.
type OutreachTierRule interface {
	Check(item *OutreachTier) []string
}

type OutreachTierNotesLengthRule struct {
	MaxLength int
}

var _ OutreachTierRule = (*OutreachTierNotesLengthRule)(nil)

func (o *OutreachTierNotesLengthRule) Check(item *OutreachTier) []string {
	size := len(item.Notes)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTierRequiredCountryRule struct {
	Message string
}

var _ OutreachTierRule = (*OutreachTierRequiredCountryRule)(nil)

func (o *OutreachTierRequiredCountryRule) Check(item *OutreachTier) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachTierTitleLengthRule struct {
	MaxLength int
}

var _ OutreachTierRule = (*OutreachTierTitleLengthRule)(nil)

func (o *OutreachTierTitleLengthRule) Check(item *OutreachTier) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTierRequiredCodeRule struct {
	Message string
}

var _ OutreachTierRule = (*OutreachTierRequiredCodeRule)(nil)

func (o *OutreachTierRequiredCodeRule) Check(item *OutreachTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachTierValidator runs every rule of a outreach tier.
type OutreachTierValidator struct {
	Rules []OutreachTierRule
}

func (o *OutreachTierValidator) Validate(item *OutreachTier) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachTierValidator) RequireValid(item *OutreachTier) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachTierValidator) ValidateAll(items []*OutreachTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachTierValidator() *OutreachTierValidator {
	return &OutreachTierValidator{
		Rules: []OutreachTierRule{
			&OutreachTierNotesLengthRule{MaxLength: 120},
			&OutreachTierRequiredCountryRule{Message: "outreach tier needs this field"},
			&OutreachTierTitleLengthRule{MaxLength: 3600},
			&OutreachTierRequiredCodeRule{Message: "outreach tier needs a value"},
		},
	}
}

// OutreachTierStore keeps outreach tiers by code.
type OutreachTierStore interface {
	Find(code string) (*OutreachTier, bool)
	Save(item *OutreachTier)
	Remove(code string) bool
	List() []*OutreachTier
}

// MemoryOutreachTierStore keeps records in memory, in the order they were first saved.
type MemoryOutreachTierStore struct {
	Items map[string]*OutreachTier
	Order []string
}

var _ OutreachTierStore = (*MemoryOutreachTierStore)(nil)

func (m *MemoryOutreachTierStore) Find(code string) (*OutreachTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachTierStore) Save(item *OutreachTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachTierStore) Remove(code string) bool {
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

func (m *MemoryOutreachTierStore) List() []*OutreachTier {
	out := []*OutreachTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachTierStore() OutreachTierStore {
	return &MemoryOutreachTierStore{Items: map[string]*OutreachTier{}, Order: []string{}}
}

// CachedOutreachTierStore serves reads from a short-lived cache in front of another store.
type CachedOutreachTierStore struct {
	Inner  OutreachTierStore
	Cache  *cache.TTLCache[*OutreachTier]
	Hits   int
	Misses int
}

var _ OutreachTierStore = (*CachedOutreachTierStore)(nil)

func (c *CachedOutreachTierStore) Find(code string) (*OutreachTier, bool) {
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

func (c *CachedOutreachTierStore) Save(item *OutreachTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachTierStore) List() []*OutreachTier {
	return c.Inner.List()
}

func NewCachedOutreachTierStore(inner OutreachTierStore, ttl int, clockValue clock.Clock) OutreachTierStore {
	return &CachedOutreachTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachTierQuery selects outreach tiers. Empty fields match all.
type OutreachTierQuery struct {
	Country       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (o *OutreachTierQuery) Matches(item *OutreachTier) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.BasketSize < o.MinBasketSize {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachTierQuery) Apply(items []*OutreachTier) []*OutreachTier {
	matched := collections.Filter(items, func(candidate *OutreachTier) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachTiers(store OutreachTierStore, query *OutreachTierQuery) []*OutreachTier {
	return query.Apply(store.List())
}

// OutreachTierView how screens and exports show a outreach tier.
type OutreachTierView struct {
	Code        string
	Title       string
	BasketSize  string
	Country     string
	Notes       string
	StatusLabel string
}

func ToOutreachTierView(item *OutreachTier) *OutreachTierView {
	return &OutreachTierView{
		Code:        text.Truncate(item.Code, 40),
		Title:       item.Title,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Country:     text.Truncate(item.Country, 40),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachTierViews(items []*OutreachTier) []*OutreachTierView {
	views := []*OutreachTierView{}
	for _, item := range items {
		views = append(views, ToOutreachTierView(item))
	}
	return views
}

func SumOutreachTierView(view *OutreachTierView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// OutreachTierReport totals of outreach tiers by country.
type OutreachTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachTierReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachTierReport(title string, items []*OutreachTier, clockValue clock.Clock) *OutreachTierReport {
	groups := collections.GroupBy(items, func(entry *OutreachTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachTier) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OutreachTierService moves outreach tiers through their life cycle and keeps a journal of what it did.
type OutreachTierService struct {
	Store     OutreachTierStore
	Validator *OutreachTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachTierService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachTierService) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach tier %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachTierStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OutreachTierService) Finish(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach tier %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachTierStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OutreachTierService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachTierService(store OutreachTierStore, clockValue clock.Clock) *OutreachTierService {
	return &OutreachTierService{
		Store:     store,
		Validator: DefaultOutreachTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func OutreachTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyOutreachTier names the band a outreach tier score falls in.
func ClassifyOutreachTier(score float64) string {
	if score < 23.6 {
		return "high"
	}
	if score < 60.6 {
		return "ok"
	}
	if score < 98.9 {
		return "watch"
	}
	return "elevated"
}
