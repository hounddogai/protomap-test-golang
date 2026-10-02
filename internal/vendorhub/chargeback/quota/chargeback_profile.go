package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackProfileStatus where a chargeback profile is in its life cycle.
type ChargebackProfileStatus string

const (
	ChargebackProfileStatusProposed  ChargebackProfileStatus = "proposed"
	ChargebackProfileStatusApproved  ChargebackProfileStatus = "approved"
	ChargebackProfileStatusRejected  ChargebackProfileStatus = "rejected"
	ChargebackProfileStatusWithdrawn ChargebackProfileStatus = "withdrawn"
)

// ChargebackProfile is the record of a chargeback profile and its current status.
type ChargebackProfile struct {
	Code       string
	Name       string
	Minimum    float64
	GraceDays  int
	Quantity   int
	Notes      string
	Unit       string
	Pinned     bool
	Score      float64
	WindowDays int
	Summary    string
	Status     ChargebackProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackProfile) IsTerminal() bool {
	switch c.Status {
	case ChargebackProfileStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackProfile) CanMoveTo(next ChargebackProfileStatus) bool {
	switch c.Status {
	case ChargebackProfileStatusProposed:
		switch next {
		case ChargebackProfileStatusRejected, ChargebackProfileStatusWithdrawn:
			return true
		}
		return false
	case ChargebackProfileStatusApproved:
		switch next {
		case ChargebackProfileStatusRejected, ChargebackProfileStatusWithdrawn:
			return true
		}
		return false
	case ChargebackProfileStatusRejected:
		switch next {
		case ChargebackProfileStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackProfile) MoveTo(next ChargebackProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackProfile) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ChargebackProfile) WeightedLoad() float64 {
	return math.Round((c.Score+c.Minimum)*100) / 100
}

func (c *ChargebackProfile) Copy() *ChargebackProfile {
	return &ChargebackProfile{
		Code:       c.Code,
		Name:       c.Name,
		Minimum:    c.Minimum,
		GraceDays:  c.GraceDays,
		Quantity:   c.Quantity,
		Notes:      c.Notes,
		Unit:       c.Unit,
		Pinned:     c.Pinned,
		Score:      c.Score,
		WindowDays: c.WindowDays,
		Summary:    c.Summary,
		Status:     c.Status,
	}
}

func (c *ChargebackProfile) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewChargebackProfile starts a chargeback profile in status proposed.
func NewChargebackProfile(code string, name string) *ChargebackProfile {
	return &ChargebackProfile{
		Code:       code,
		Name:       name,
		Minimum:    0.0,
		GraceDays:  0,
		Quantity:   0,
		Notes:      "",
		Unit:       "",
		Pinned:     false,
		Score:      0.0,
		WindowDays: 0,
		Summary:    "",
		Status:     ChargebackProfileStatusProposed,
	}
}

// ChargebackProfileRule is a rule a chargeback profile must pass. Check returns its problems, or none.
type ChargebackProfileRule interface {
	Check(item *ChargebackProfile) []string
}

type ChargebackProfileMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackProfileRule = (*ChargebackProfileMinimumRangeRule)(nil)

func (c *ChargebackProfileMinimumRangeRule) Check(item *ChargebackProfile) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackProfileRequiredNameRule struct {
	Message string
}

var _ ChargebackProfileRule = (*ChargebackProfileRequiredNameRule)(nil)

func (c *ChargebackProfileRequiredNameRule) Check(item *ChargebackProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackProfileGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ ChargebackProfileRule = (*ChargebackProfileGraceDaysRangeRule)(nil)

func (c *ChargebackProfileGraceDaysRangeRule) Check(item *ChargebackProfile) []string {
	value := item.GraceDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackProfileRequiredUnitRule struct {
	Message string
}

var _ ChargebackProfileRule = (*ChargebackProfileRequiredUnitRule)(nil)

func (c *ChargebackProfileRequiredUnitRule) Check(item *ChargebackProfile) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackProfileValidator runs every rule of a chargeback profile.
type ChargebackProfileValidator struct {
	Rules []ChargebackProfileRule
}

func (c *ChargebackProfileValidator) Validate(item *ChargebackProfile) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackProfileValidator) RequireValid(item *ChargebackProfile) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackProfileValidator) ValidateAll(items []*ChargebackProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackProfileValidator() *ChargebackProfileValidator {
	return &ChargebackProfileValidator{
		Rules: []ChargebackProfileRule{
			&ChargebackProfileMinimumRangeRule{Min: 2.7, Max: 1830.7},
			&ChargebackProfileRequiredNameRule{Message: "chargeback profile needs an entry"},
			&ChargebackProfileGraceDaysRangeRule{Min: 16, Max: 80},
			&ChargebackProfileRequiredUnitRule{Message: "chargeback profile needs this field"},
		},
	}
}

// ChargebackProfileStore keeps chargeback profiles by code.
type ChargebackProfileStore interface {
	Find(code string) (*ChargebackProfile, bool)
	Save(item *ChargebackProfile)
	Remove(code string) bool
	List() []*ChargebackProfile
}

// MemoryChargebackProfileStore keeps records in memory, in the order they were first saved.
type MemoryChargebackProfileStore struct {
	Items map[string]*ChargebackProfile
	Order []string
}

var _ ChargebackProfileStore = (*MemoryChargebackProfileStore)(nil)

func (m *MemoryChargebackProfileStore) Find(code string) (*ChargebackProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackProfileStore) Save(item *ChargebackProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackProfileStore) Remove(code string) bool {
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

func (m *MemoryChargebackProfileStore) List() []*ChargebackProfile {
	out := []*ChargebackProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackProfileStore() ChargebackProfileStore {
	return &MemoryChargebackProfileStore{Items: map[string]*ChargebackProfile{}, Order: []string{}}
}

// CachedChargebackProfileStore serves reads from a short-lived cache in front of another store.
type CachedChargebackProfileStore struct {
	Inner  ChargebackProfileStore
	Cache  *cache.TTLCache[*ChargebackProfile]
	Hits   int
	Misses int
}

var _ ChargebackProfileStore = (*CachedChargebackProfileStore)(nil)

func (c *CachedChargebackProfileStore) Find(code string) (*ChargebackProfile, bool) {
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

func (c *CachedChargebackProfileStore) Save(item *ChargebackProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackProfileStore) List() []*ChargebackProfile {
	return c.Inner.List()
}

func NewCachedChargebackProfileStore(inner ChargebackProfileStore, ttl int, clockValue clock.Clock) ChargebackProfileStore {
	return &CachedChargebackProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackProfileQuery selects chargeback profiles. Empty fields match all.
type ChargebackProfileQuery struct {
	Unit       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *ChargebackProfileQuery) Matches(item *ChargebackProfile) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackProfileQuery) Apply(items []*ChargebackProfile) []*ChargebackProfile {
	matched := collections.Filter(items, func(candidate *ChargebackProfile) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackProfiles(store ChargebackProfileStore, query *ChargebackProfileQuery) []*ChargebackProfile {
	return query.Apply(store.List())
}

// ChargebackProfileView how screens and exports show a chargeback profile.
type ChargebackProfileView struct {
	Code           string
	Name           string
	Minimum        string
	GraceDaysText  string
	Quantity       string
	Notes          string
	Unit           string
	Pinned         string
	Score          string
	WindowDaysText string
	Summary        string
	StatusLabel    string
}

func ToChargebackProfileView(item *ChargebackProfile) *ChargebackProfileView {
	return &ChargebackProfileView{
		Code:           item.Code,
		Name:           item.Name,
		Minimum:        strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		Quantity:       strconv.Itoa(item.Quantity),
		Notes:          text.Truncate(item.Notes, 40),
		Unit:           item.Unit,
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Summary:        item.Summary,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackProfileViews(items []*ChargebackProfile) []*ChargebackProfileView {
	views := []*ChargebackProfileView{}
	for _, item := range items {
		views = append(views, ToChargebackProfileView(item))
	}
	return views
}

func SumChargebackProfileView(view *ChargebackProfileView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedMinimum + float64(parsedGraceDays) + float64(parsedQuantity), nil
}

// ChargebackProfileReport totals of chargeback profiles by unit.
type ChargebackProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackProfileReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackProfileReport(title string, items []*ChargebackProfile, clockValue clock.Clock) *ChargebackProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &ChargebackProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeChargebackProfile runs the default retry policy against a probe that succeeds late.
func ProbeChargebackProfile() int {
	policy := retry.DefaultPolicy("chargeback-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChargebackProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ChargebackProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
