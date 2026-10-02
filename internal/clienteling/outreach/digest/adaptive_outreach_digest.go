package digest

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

// AdaptiveOutreachDigestStatus where a adaptive outreach digest is in its life cycle.
type AdaptiveOutreachDigestStatus string

const (
	AdaptiveOutreachDigestStatusIdle     AdaptiveOutreachDigestStatus = "idle"
	AdaptiveOutreachDigestStatusWarming  AdaptiveOutreachDigestStatus = "warming"
	AdaptiveOutreachDigestStatusReady    AdaptiveOutreachDigestStatus = "ready"
	AdaptiveOutreachDigestStatusDraining AdaptiveOutreachDigestStatus = "draining"
	AdaptiveOutreachDigestStatusStopped  AdaptiveOutreachDigestStatus = "stopped"
)

// AdaptiveOutreachDigest is the record of a adaptive outreach digest and its current status.
type AdaptiveOutreachDigest struct {
	Code            string
	Title           string
	BasketSize      int
	Margin          float64
	TaxCode         string
	Country         string
	Budget          float64
	DurationMinutes int
	Minimum         float64
	ListPrice       float64
	Status          AdaptiveOutreachDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveOutreachDigest) IsTerminal() bool {
	switch a.Status {
	case AdaptiveOutreachDigestStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveOutreachDigest) CanMoveTo(next AdaptiveOutreachDigestStatus) bool {
	switch a.Status {
	case AdaptiveOutreachDigestStatusIdle:
		return next == AdaptiveOutreachDigestStatusWarming
	case AdaptiveOutreachDigestStatusWarming:
		return next == AdaptiveOutreachDigestStatusDraining || next == AdaptiveOutreachDigestStatusStopped
	case AdaptiveOutreachDigestStatusReady:
		switch next {
		case AdaptiveOutreachDigestStatusDraining, AdaptiveOutreachDigestStatusStopped:
			return true
		}
		return false
	case AdaptiveOutreachDigestStatusDraining:
		switch next {
		case AdaptiveOutreachDigestStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveOutreachDigest) MoveTo(next AdaptiveOutreachDigestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive outreach digest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveOutreachDigest) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AdaptiveOutreachDigest) NetExposure() float64 {
	return math.Round((a.Margin-a.Budget)*100) / 100
}

func (a *AdaptiveOutreachDigest) Copy() *AdaptiveOutreachDigest {
	return &AdaptiveOutreachDigest{
		Code:            a.Code,
		Title:           a.Title,
		BasketSize:      a.BasketSize,
		Margin:          a.Margin,
		TaxCode:         a.TaxCode,
		Country:         a.Country,
		Budget:          a.Budget,
		DurationMinutes: a.DurationMinutes,
		Minimum:         a.Minimum,
		ListPrice:       a.ListPrice,
		Status:          a.Status,
	}
}

func (a *AdaptiveOutreachDigest) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAdaptiveOutreachDigest starts a adaptive outreach digest in status idle.
func NewAdaptiveOutreachDigest(code string, title string) *AdaptiveOutreachDigest {
	return &AdaptiveOutreachDigest{
		Code:            code,
		Title:           title,
		BasketSize:      0,
		Margin:          0.0,
		TaxCode:         "",
		Country:         "",
		Budget:          0.0,
		DurationMinutes: 0,
		Minimum:         0.0,
		ListPrice:       0.0,
		Status:          AdaptiveOutreachDigestStatusIdle,
	}
}

// AdaptiveOutreachDigestRule is a rule a adaptive outreach digest must pass. Check returns its problems, or
// none.
type AdaptiveOutreachDigestRule interface {
	Check(item *AdaptiveOutreachDigest) []string
}

type AdaptiveOutreachDigestMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveOutreachDigestRule = (*AdaptiveOutreachDigestMarginRangeRule)(nil)

func (a *AdaptiveOutreachDigestMarginRangeRule) Check(item *AdaptiveOutreachDigest) []string {
	value := item.Margin
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveOutreachDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveOutreachDigestRule = (*AdaptiveOutreachDigestTaxCodeLengthRule)(nil)

func (a *AdaptiveOutreachDigestTaxCodeLengthRule) Check(item *AdaptiveOutreachDigest) []string {
	size := len(item.TaxCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveOutreachDigestCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveOutreachDigestRule = (*AdaptiveOutreachDigestCodePrefixRule)(nil)

func (a *AdaptiveOutreachDigestCodePrefixRule) Check(item *AdaptiveOutreachDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveOutreachDigestAllowedTitleRule struct {
	Allowed []string
}

var _ AdaptiveOutreachDigestRule = (*AdaptiveOutreachDigestAllowedTitleRule)(nil)

func (a *AdaptiveOutreachDigestAllowedTitleRule) Check(item *AdaptiveOutreachDigest) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type AdaptiveOutreachDigestBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveOutreachDigestRule = (*AdaptiveOutreachDigestBasketSizeRangeRule)(nil)

func (a *AdaptiveOutreachDigestBasketSizeRangeRule) Check(item *AdaptiveOutreachDigest) []string {
	value := item.BasketSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AdaptiveOutreachDigestValidator runs every rule of a adaptive outreach digest.
type AdaptiveOutreachDigestValidator struct {
	Rules []AdaptiveOutreachDigestRule
}

func (a *AdaptiveOutreachDigestValidator) Validate(item *AdaptiveOutreachDigest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveOutreachDigestValidator) RequireValid(item *AdaptiveOutreachDigest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveOutreachDigestValidator) ValidateAll(items []*AdaptiveOutreachDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveOutreachDigestValidator() *AdaptiveOutreachDigestValidator {
	return &AdaptiveOutreachDigestValidator{
		Rules: []AdaptiveOutreachDigestRule{
			&AdaptiveOutreachDigestMarginRangeRule{Min: 4.4, Max: 126.2},
			&AdaptiveOutreachDigestTaxCodeLengthRule{MaxLength: 86400},
			&AdaptiveOutreachDigestCodePrefixRule{Prefix: "Q"},
			&AdaptiveOutreachDigestAllowedTitleRule{Allowed: []string{"strict", "strict"}},
			&AdaptiveOutreachDigestBasketSizeRangeRule{Min: 32, Max: 80},
		},
	}
}

// AdaptiveOutreachDigestStore keeps adaptive outreach digests by code.
type AdaptiveOutreachDigestStore interface {
	Find(code string) (*AdaptiveOutreachDigest, bool)
	Save(item *AdaptiveOutreachDigest)
	Remove(code string) bool
	List() []*AdaptiveOutreachDigest
}

// MemoryAdaptiveOutreachDigestStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveOutreachDigestStore struct {
	Items map[string]*AdaptiveOutreachDigest
	Order []string
}

var _ AdaptiveOutreachDigestStore = (*MemoryAdaptiveOutreachDigestStore)(nil)

func (m *MemoryAdaptiveOutreachDigestStore) Find(code string) (*AdaptiveOutreachDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveOutreachDigestStore) Save(item *AdaptiveOutreachDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveOutreachDigestStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveOutreachDigestStore) List() []*AdaptiveOutreachDigest {
	out := []*AdaptiveOutreachDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveOutreachDigestStore() AdaptiveOutreachDigestStore {
	return &MemoryAdaptiveOutreachDigestStore{Items: map[string]*AdaptiveOutreachDigest{}, Order: []string{}}
}

// CachedAdaptiveOutreachDigestStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveOutreachDigestStore struct {
	Inner  AdaptiveOutreachDigestStore
	Cache  *cache.TTLCache[*AdaptiveOutreachDigest]
	Hits   int
	Misses int
}

var _ AdaptiveOutreachDigestStore = (*CachedAdaptiveOutreachDigestStore)(nil)

func (c *CachedAdaptiveOutreachDigestStore) Find(code string) (*AdaptiveOutreachDigest, bool) {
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

func (c *CachedAdaptiveOutreachDigestStore) Save(item *AdaptiveOutreachDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveOutreachDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveOutreachDigestStore) List() []*AdaptiveOutreachDigest {
	return c.Inner.List()
}

func NewCachedAdaptiveOutreachDigestStore(inner AdaptiveOutreachDigestStore, ttl int, clockValue clock.Clock) AdaptiveOutreachDigestStore {
	return &CachedAdaptiveOutreachDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveOutreachDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveOutreachDigestQuery selects adaptive outreach digests. Empty fields match all.
type AdaptiveOutreachDigestQuery struct {
	Country    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (a *AdaptiveOutreachDigestQuery) Matches(item *AdaptiveOutreachDigest) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.Minimum < a.MinMinimum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveOutreachDigestQuery) Apply(items []*AdaptiveOutreachDigest) []*AdaptiveOutreachDigest {
	matched := collections.Filter(items, func(candidate *AdaptiveOutreachDigest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveOutreachDigests(store AdaptiveOutreachDigestStore, query *AdaptiveOutreachDigestQuery) []*AdaptiveOutreachDigest {
	return query.Apply(store.List())
}

// AdaptiveOutreachDigestView how screens and exports show a adaptive outreach digest.
type AdaptiveOutreachDigestView struct {
	Code            string
	Title           string
	BasketSize      string
	Margin          string
	TaxCodeText     string
	Country         string
	Budget          string
	DurationMinutes string
	MinimumText     string
	ListPrice       string
	StatusLabel     string
}

func ToAdaptiveOutreachDigestView(item *AdaptiveOutreachDigest) *AdaptiveOutreachDigestView {
	return &AdaptiveOutreachDigestView{
		Code:            item.Code,
		Title:           text.Truncate(item.Title, 80),
		BasketSize:      strconv.Itoa(item.BasketSize),
		Margin:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		TaxCodeText:     item.TaxCode,
		Country:         item.Country,
		Budget:          strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		MinimumText:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveOutreachDigestViews(items []*AdaptiveOutreachDigest) []*AdaptiveOutreachDigestView {
	views := []*AdaptiveOutreachDigestView{}
	for _, item := range items {
		views = append(views, ToAdaptiveOutreachDigestView(item))
	}
	return views
}

func SumAdaptiveOutreachDigestView(view *AdaptiveOutreachDigestView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedBasketSize) + parsedMargin + parsedBudget, nil
}

// AdaptiveOutreachDigestReport totals of adaptive outreach digests by country.
type AdaptiveOutreachDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveOutreachDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveOutreachDigestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveOutreachDigestReport(title string, items []*AdaptiveOutreachDigest, clockValue clock.Clock) *AdaptiveOutreachDigestReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveOutreachDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveOutreachDigest) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveOutreachDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveOutreachDigestDesk moves adaptive outreach digests through their life cycle and keeps a journal of
// what it did.
type AdaptiveOutreachDigestDesk struct {
	Store     AdaptiveOutreachDigestStore
	Validator *AdaptiveOutreachDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveOutreachDigestDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveOutreachDigestDesk) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive outreach digest %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveOutreachDigestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AdaptiveOutreachDigestDesk) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive outreach digest %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveOutreachDigestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AdaptiveOutreachDigestDesk) Sweep(cutoff int) int {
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

func NewAdaptiveOutreachDigestDesk(store AdaptiveOutreachDigestStore, clockValue clock.Clock) *AdaptiveOutreachDigestDesk {
	return &AdaptiveOutreachDigestDesk{
		Store:     store,
		Validator: DefaultAdaptiveOutreachDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AdaptiveOutreachDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeAdaptiveOutreachDigestCode puts a adaptive outreach digest code in its canonical AOD- form.
func NormalizeAdaptiveOutreachDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AOD-") {
		return clean
	}
	return fmt.Sprintf("AOD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AdaptiveOutreachDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAdaptiveOutreachDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
