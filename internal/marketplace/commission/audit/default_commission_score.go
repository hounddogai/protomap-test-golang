package audit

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

// DefaultCommissionScoreStatus where a default commission score is in its life cycle.
type DefaultCommissionScoreStatus string

const (
	DefaultCommissionScoreStatusCreated   DefaultCommissionScoreStatus = "created"
	DefaultCommissionScoreStatusValidated DefaultCommissionScoreStatus = "validated"
	DefaultCommissionScoreStatusPublished DefaultCommissionScoreStatus = "published"
	DefaultCommissionScoreStatusRetired   DefaultCommissionScoreStatus = "retired"
)

// DefaultCommissionScore is one default commission score, with what the planners need to act on it.
type DefaultCommissionScore struct {
	Code      string
	Name      string
	Aisle     string
	GraceDays int
	Minimum   float64
	Status    DefaultCommissionScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCommissionScore) IsTerminal() bool {
	switch d.Status {
	case DefaultCommissionScoreStatusRetired:
		return true
	}
	return false
}

func (d *DefaultCommissionScore) CanMoveTo(next DefaultCommissionScoreStatus) bool {
	switch d.Status {
	case DefaultCommissionScoreStatusCreated:
		return next == DefaultCommissionScoreStatusValidated || next == DefaultCommissionScoreStatusRetired
	case DefaultCommissionScoreStatusValidated:
		return next == DefaultCommissionScoreStatusRetired
	case DefaultCommissionScoreStatusPublished:
		return next == DefaultCommissionScoreStatusRetired
	}
	return false
}

func (d *DefaultCommissionScore) MoveTo(next DefaultCommissionScoreStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default commission score %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCommissionScore) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultCommissionScore) AdjustedValue() float64 {
	return math.Round((d.Minimum-float64(d.GraceDays))*100) / 100
}

func (d *DefaultCommissionScore) Copy() *DefaultCommissionScore {
	return &DefaultCommissionScore{
		Code:      d.Code,
		Name:      d.Name,
		Aisle:     d.Aisle,
		GraceDays: d.GraceDays,
		Minimum:   d.Minimum,
		Status:    d.Status,
	}
}

func (d *DefaultCommissionScore) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultCommissionScore starts a default commission score in status created.
func NewDefaultCommissionScore(code string, name string) *DefaultCommissionScore {
	return &DefaultCommissionScore{
		Code:      code,
		Name:      name,
		Aisle:     "",
		GraceDays: 0,
		Minimum:   0.0,
		Status:    DefaultCommissionScoreStatusCreated,
	}
}

// DefaultCommissionScoreRule is a rule a default commission score must pass. Check returns its problems, or
// none.
type DefaultCommissionScoreRule interface {
	Check(item *DefaultCommissionScore) []string
}

type DefaultCommissionScoreGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ DefaultCommissionScoreRule = (*DefaultCommissionScoreGraceDaysRangeRule)(nil)

func (d *DefaultCommissionScoreGraceDaysRangeRule) Check(item *DefaultCommissionScore) []string {
	value := item.GraceDays
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultCommissionScoreCodeLengthRule struct {
	MaxLength int
}

var _ DefaultCommissionScoreRule = (*DefaultCommissionScoreCodeLengthRule)(nil)

func (d *DefaultCommissionScoreCodeLengthRule) Check(item *DefaultCommissionScore) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCommissionScoreAisleLengthRule struct {
	MaxLength int
}

var _ DefaultCommissionScoreRule = (*DefaultCommissionScoreAisleLengthRule)(nil)

func (d *DefaultCommissionScoreAisleLengthRule) Check(item *DefaultCommissionScore) []string {
	size := len(item.Aisle)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCommissionScoreCodePrefixRule struct {
	Prefix string
}

var _ DefaultCommissionScoreRule = (*DefaultCommissionScoreCodePrefixRule)(nil)

func (d *DefaultCommissionScoreCodePrefixRule) Check(item *DefaultCommissionScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultCommissionScoreValidator runs every rule of a default commission score.
type DefaultCommissionScoreValidator struct {
	Rules []DefaultCommissionScoreRule
}

func (d *DefaultCommissionScoreValidator) Validate(item *DefaultCommissionScore) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCommissionScoreValidator) RequireValid(item *DefaultCommissionScore) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCommissionScoreValidator) ValidateAll(items []*DefaultCommissionScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCommissionScoreValidator() *DefaultCommissionScoreValidator {
	return &DefaultCommissionScoreValidator{
		Rules: []DefaultCommissionScoreRule{
			&DefaultCommissionScoreGraceDaysRangeRule{Min: 16, Max: 64},
			&DefaultCommissionScoreCodeLengthRule{MaxLength: 120},
			&DefaultCommissionScoreAisleLengthRule{MaxLength: 16},
			&DefaultCommissionScoreCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DefaultCommissionScoreStore keeps default commission scores by code.
type DefaultCommissionScoreStore interface {
	Find(code string) (*DefaultCommissionScore, bool)
	Save(item *DefaultCommissionScore)
	Remove(code string) bool
	List() []*DefaultCommissionScore
}

// MemoryDefaultCommissionScoreStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCommissionScoreStore struct {
	Items map[string]*DefaultCommissionScore
	Order []string
}

var _ DefaultCommissionScoreStore = (*MemoryDefaultCommissionScoreStore)(nil)

func (m *MemoryDefaultCommissionScoreStore) Find(code string) (*DefaultCommissionScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCommissionScoreStore) Save(item *DefaultCommissionScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCommissionScoreStore) Remove(code string) bool {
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

func (m *MemoryDefaultCommissionScoreStore) List() []*DefaultCommissionScore {
	out := []*DefaultCommissionScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCommissionScoreStore() DefaultCommissionScoreStore {
	return &MemoryDefaultCommissionScoreStore{Items: map[string]*DefaultCommissionScore{}, Order: []string{}}
}

// CachedDefaultCommissionScoreStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCommissionScoreStore struct {
	Inner  DefaultCommissionScoreStore
	Cache  *cache.TTLCache[*DefaultCommissionScore]
	Hits   int
	Misses int
}

var _ DefaultCommissionScoreStore = (*CachedDefaultCommissionScoreStore)(nil)

func (c *CachedDefaultCommissionScoreStore) Find(code string) (*DefaultCommissionScore, bool) {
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

func (c *CachedDefaultCommissionScoreStore) Save(item *DefaultCommissionScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCommissionScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCommissionScoreStore) List() []*DefaultCommissionScore {
	return c.Inner.List()
}

func NewCachedDefaultCommissionScoreStore(inner DefaultCommissionScoreStore, ttl int, clockValue clock.Clock) DefaultCommissionScoreStore {
	return &CachedDefaultCommissionScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCommissionScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCommissionScoreQuery selects default commission scores. Empty fields match all.
type DefaultCommissionScoreQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (d *DefaultCommissionScoreQuery) Matches(item *DefaultCommissionScore) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.GraceDays < d.MinGraceDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCommissionScoreQuery) Apply(items []*DefaultCommissionScore) []*DefaultCommissionScore {
	matched := collections.Filter(items, func(candidate *DefaultCommissionScore) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCommissionScores(store DefaultCommissionScoreStore, query *DefaultCommissionScoreQuery) []*DefaultCommissionScore {
	return query.Apply(store.List())
}

// DefaultCommissionScoreView how screens and exports show a default commission score.
type DefaultCommissionScoreView struct {
	CodeText    string
	NameText    string
	Aisle       string
	GraceDays   string
	Minimum     string
	StatusLabel string
}

func ToDefaultCommissionScoreView(item *DefaultCommissionScore) *DefaultCommissionScoreView {
	return &DefaultCommissionScoreView{
		CodeText:    item.Code,
		NameText:    item.Name,
		Aisle:       item.Aisle,
		GraceDays:   strconv.Itoa(item.GraceDays),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCommissionScoreViews(items []*DefaultCommissionScore) []*DefaultCommissionScoreView {
	views := []*DefaultCommissionScoreView{}
	for _, item := range items {
		views = append(views, ToDefaultCommissionScoreView(item))
	}
	return views
}

func SumDefaultCommissionScoreView(view *DefaultCommissionScoreView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedGraceDays) + parsedMinimum, nil
}

// DefaultCommissionScoreReport totals of default commission scores by name.
type DefaultCommissionScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultCommissionScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultCommissionScoreReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultCommissionScoreReport(title string, items []*DefaultCommissionScore, clockValue clock.Clock) *DefaultCommissionScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &DefaultCommissionScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultCommissionScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeDefaultCommissionScoreCode puts a default commission score code in its canonical DCS- form.
func NormalizeDefaultCommissionScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCS-") {
		return clean
	}
	return fmt.Sprintf("DCS-%v", strings.ReplaceAll(clean, " ", "-"))
}
