package zonecheckpoint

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

// LenientPriceZoneMappingStatus where a lenient price zone mapping is in its life cycle.
type LenientPriceZoneMappingStatus string

const (
	LenientPriceZoneMappingStatusOpen     LenientPriceZoneMappingStatus = "open"
	LenientPriceZoneMappingStatusInReview LenientPriceZoneMappingStatus = "in_review"
	LenientPriceZoneMappingStatusResolved LenientPriceZoneMappingStatus = "resolved"
	LenientPriceZoneMappingStatusReopened LenientPriceZoneMappingStatus = "reopened"
	LenientPriceZoneMappingStatusArchived LenientPriceZoneMappingStatus = "archived"
)

// LenientPriceZoneMapping is a lenient price zone mapping as the price zone team keeps it.
type LenientPriceZoneMapping struct {
	Code     string
	Name     string
	Revision int
	Segment  string
	PackSize int
	Cost     float64
	Checksum string
	Score    float64
	Weight   float64
	Source   string
	Status   LenientPriceZoneMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceZoneMapping) IsTerminal() bool {
	switch l.Status {
	case LenientPriceZoneMappingStatusArchived:
		return true
	}
	return false
}

func (l *LenientPriceZoneMapping) CanMoveTo(next LenientPriceZoneMappingStatus) bool {
	switch l.Status {
	case LenientPriceZoneMappingStatusOpen:
		return next == LenientPriceZoneMappingStatusResolved || next == LenientPriceZoneMappingStatusReopened
	case LenientPriceZoneMappingStatusInReview:
		return next == LenientPriceZoneMappingStatusReopened
	case LenientPriceZoneMappingStatusResolved:
		return next == LenientPriceZoneMappingStatusReopened || next == LenientPriceZoneMappingStatusArchived
	case LenientPriceZoneMappingStatusReopened:
		switch next {
		case LenientPriceZoneMappingStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPriceZoneMapping) MoveTo(next LenientPriceZoneMappingStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price zone mapping %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LenientPriceZoneMapping) Label() string {
	return fmt.Sprintf("%v %v", "lenient price zone mapping", l.Code)
}

func (l *LenientPriceZoneMapping) ProjectedValue() float64 {
	return math.Round(l.Weight*l.Cost*100) / 100
}

func (l *LenientPriceZoneMapping) Copy() *LenientPriceZoneMapping {
	return &LenientPriceZoneMapping{
		Code:     l.Code,
		Name:     l.Name,
		Revision: l.Revision,
		Segment:  l.Segment,
		PackSize: l.PackSize,
		Cost:     l.Cost,
		Checksum: l.Checksum,
		Score:    l.Score,
		Weight:   l.Weight,
		Source:   l.Source,
		Status:   l.Status,
	}
}

func (l *LenientPriceZoneMapping) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLenientPriceZoneMapping starts a lenient price zone mapping in status open.
func NewLenientPriceZoneMapping(code string, name string) *LenientPriceZoneMapping {
	return &LenientPriceZoneMapping{
		Code:     code,
		Name:     name,
		Revision: 0,
		Segment:  "",
		PackSize: 0,
		Cost:     0.0,
		Checksum: "",
		Score:    0.0,
		Weight:   0.0,
		Source:   "",
		Status:   LenientPriceZoneMappingStatusOpen,
	}
}

// LenientPriceZoneMappingRule is a rule a lenient price zone mapping must pass. Check returns its problems,
// or none.
type LenientPriceZoneMappingRule interface {
	Check(item *LenientPriceZoneMapping) []string
}

type LenientPriceZoneMappingCodeLengthRule struct {
	MaxLength int
}

var _ LenientPriceZoneMappingRule = (*LenientPriceZoneMappingCodeLengthRule)(nil)

func (l *LenientPriceZoneMappingCodeLengthRule) Check(item *LenientPriceZoneMapping) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceZoneMappingRequiredChecksumRule struct {
	Message string
}

var _ LenientPriceZoneMappingRule = (*LenientPriceZoneMappingRequiredChecksumRule)(nil)

func (l *LenientPriceZoneMappingRequiredChecksumRule) Check(item *LenientPriceZoneMapping) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceZoneMappingRequiredNameRule struct {
	Message string
}

var _ LenientPriceZoneMappingRule = (*LenientPriceZoneMappingRequiredNameRule)(nil)

func (l *LenientPriceZoneMappingRequiredNameRule) Check(item *LenientPriceZoneMapping) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceZoneMappingCostRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceZoneMappingRule = (*LenientPriceZoneMappingCostRangeRule)(nil)

func (l *LenientPriceZoneMappingCostRangeRule) Check(item *LenientPriceZoneMapping) []string {
	value := item.Cost
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientPriceZoneMappingChecksumLengthRule struct {
	MaxLength int
}

var _ LenientPriceZoneMappingRule = (*LenientPriceZoneMappingChecksumLengthRule)(nil)

func (l *LenientPriceZoneMappingChecksumLengthRule) Check(item *LenientPriceZoneMapping) []string {
	size := len(item.Checksum)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientPriceZoneMappingValidator runs every rule of a lenient price zone mapping.
type LenientPriceZoneMappingValidator struct {
	Rules []LenientPriceZoneMappingRule
}

func (l *LenientPriceZoneMappingValidator) Validate(item *LenientPriceZoneMapping) []string {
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

func (l *LenientPriceZoneMappingValidator) RequireValid(item *LenientPriceZoneMapping) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPriceZoneMappingValidator) ValidateAll(items []*LenientPriceZoneMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPriceZoneMappingValidator() *LenientPriceZoneMappingValidator {
	return &LenientPriceZoneMappingValidator{
		Rules: []LenientPriceZoneMappingRule{
			&LenientPriceZoneMappingCodeLengthRule{MaxLength: 1000},
			&LenientPriceZoneMappingRequiredChecksumRule{Message: "lenient price zone mapping needs a value"},
			&LenientPriceZoneMappingRequiredNameRule{Message: "lenient price zone mapping needs an entry"},
			&LenientPriceZoneMappingCostRangeRule{Min: 9.5, Max: 2167.0},
			&LenientPriceZoneMappingChecksumLengthRule{MaxLength: 80},
		},
	}
}

// LenientPriceZoneMappingStore keeps lenient price zone mappings by code.
type LenientPriceZoneMappingStore interface {
	Find(code string) (*LenientPriceZoneMapping, bool)
	Save(item *LenientPriceZoneMapping)
	Remove(code string) bool
	List() []*LenientPriceZoneMapping
}

// MemoryLenientPriceZoneMappingStore keeps records in memory, in the order they were first saved.
type MemoryLenientPriceZoneMappingStore struct {
	Items map[string]*LenientPriceZoneMapping
	Order []string
}

var _ LenientPriceZoneMappingStore = (*MemoryLenientPriceZoneMappingStore)(nil)

func (m *MemoryLenientPriceZoneMappingStore) Find(code string) (*LenientPriceZoneMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPriceZoneMappingStore) Save(item *LenientPriceZoneMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPriceZoneMappingStore) Remove(code string) bool {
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

func (m *MemoryLenientPriceZoneMappingStore) List() []*LenientPriceZoneMapping {
	out := []*LenientPriceZoneMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPriceZoneMappingStore() LenientPriceZoneMappingStore {
	return &MemoryLenientPriceZoneMappingStore{Items: map[string]*LenientPriceZoneMapping{}, Order: []string{}}
}

// CachedLenientPriceZoneMappingStore serves reads from a short-lived cache in front of another store.
type CachedLenientPriceZoneMappingStore struct {
	Inner  LenientPriceZoneMappingStore
	Cache  *cache.TTLCache[*LenientPriceZoneMapping]
	Hits   int
	Misses int
}

var _ LenientPriceZoneMappingStore = (*CachedLenientPriceZoneMappingStore)(nil)

func (c *CachedLenientPriceZoneMappingStore) Find(code string) (*LenientPriceZoneMapping, bool) {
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

func (c *CachedLenientPriceZoneMappingStore) Save(item *LenientPriceZoneMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPriceZoneMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPriceZoneMappingStore) List() []*LenientPriceZoneMapping {
	return c.Inner.List()
}

func NewCachedLenientPriceZoneMappingStore(inner LenientPriceZoneMappingStore, ttl int, clockValue clock.Clock) LenientPriceZoneMappingStore {
	return &CachedLenientPriceZoneMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPriceZoneMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPriceZoneMappingQuery selects lenient price zone mappings. Empty fields match all.
type LenientPriceZoneMappingQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LenientPriceZoneMappingQuery) Matches(item *LenientPriceZoneMapping) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPriceZoneMappingQuery) Apply(items []*LenientPriceZoneMapping) []*LenientPriceZoneMapping {
	matched := collections.Filter(items, func(candidate *LenientPriceZoneMapping) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPriceZoneMappings(store LenientPriceZoneMappingStore, query *LenientPriceZoneMappingQuery) []*LenientPriceZoneMapping {
	return query.Apply(store.List())
}

// LenientPriceZoneMappingView how screens and exports show a lenient price zone mapping.
type LenientPriceZoneMappingView struct {
	Code         string
	Name         string
	Revision     string
	Segment      string
	PackSizeText string
	Cost         string
	Checksum     string
	ScoreText    string
	WeightText   string
	Source       string
	StatusLabel  string
}

func ToLenientPriceZoneMappingView(item *LenientPriceZoneMapping) *LenientPriceZoneMappingView {
	return &LenientPriceZoneMappingView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Revision:     strconv.Itoa(item.Revision),
		Segment:      item.Segment,
		PackSizeText: strconv.Itoa(item.PackSize),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Checksum:     item.Checksum,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Source:       item.Source,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPriceZoneMappingViews(items []*LenientPriceZoneMapping) []*LenientPriceZoneMappingView {
	views := []*LenientPriceZoneMappingView{}
	for _, item := range items {
		views = append(views, ToLenientPriceZoneMappingView(item))
	}
	return views
}

func SumLenientPriceZoneMappingView(view *LenientPriceZoneMappingView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedRevision) + float64(parsedPackSize) + parsedCost, nil
}

// LenientPriceZoneMappingReport totals of lenient price zone mappings by segment.
type LenientPriceZoneMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientPriceZoneMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientPriceZoneMappingReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"segment", "count", "total", "share"})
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

func BuildLenientPriceZoneMappingReport(title string, items []*LenientPriceZoneMapping, clockValue clock.Clock) *LenientPriceZoneMappingReport {
	groups := collections.GroupBy(items, func(entry *LenientPriceZoneMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientPriceZoneMapping) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientPriceZoneMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientPriceZoneMappingService moves lenient price zone mappings through their life cycle and keeps a
// journal of what it did.
type LenientPriceZoneMappingService struct {
	Store     LenientPriceZoneMappingStore
	Validator *LenientPriceZoneMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientPriceZoneMappingService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientPriceZoneMappingService) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient price zone mapping %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientPriceZoneMappingStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LenientPriceZoneMappingService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient price zone mapping %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientPriceZoneMappingStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LenientPriceZoneMappingService) Sweep(cutoff int) int {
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

func NewLenientPriceZoneMappingService(store LenientPriceZoneMappingStore, clockValue clock.Clock) *LenientPriceZoneMappingService {
	return &LenientPriceZoneMappingService{
		Store:     store,
		Validator: DefaultLenientPriceZoneMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientPriceZoneMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeLenientPriceZoneMappingCode puts a lenient price zone mapping code in its canonical LPZM- form.
func NormalizeLenientPriceZoneMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPZM-") {
		return clean
	}
	return fmt.Sprintf("LPZM-%v", strings.ReplaceAll(clean, " ", "-"))
}
