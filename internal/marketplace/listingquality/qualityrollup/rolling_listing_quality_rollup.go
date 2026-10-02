// Package qualityrollup holds the rolling listing quality rollup records of marketplace's listing quality
// work, and the rules, stores, and calculations around them.
package qualityrollup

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

// RollingListingQualityRollupStatus where a rolling listing quality rollup is in its life cycle.
type RollingListingQualityRollupStatus string

const (
	RollingListingQualityRollupStatusCreated   RollingListingQualityRollupStatus = "created"
	RollingListingQualityRollupStatusValidated RollingListingQualityRollupStatus = "validated"
	RollingListingQualityRollupStatusPublished RollingListingQualityRollupStatus = "published"
	RollingListingQualityRollupStatusRetired   RollingListingQualityRollupStatus = "retired"
)

// RollingListingQualityRollup is one rolling listing quality rollup, with what the planners need to act on
// it.
type RollingListingQualityRollup struct {
	Code        string
	Title       string
	Visible     bool
	Attributes  map[string]string
	Budget      float64
	Country     string
	Brand       string
	Description string
	EndsAt      int
	BatchSize   int
	Status      RollingListingQualityRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingListingQualityRollup) IsTerminal() bool {
	switch r.Status {
	case RollingListingQualityRollupStatusRetired:
		return true
	}
	return false
}

func (r *RollingListingQualityRollup) CanMoveTo(next RollingListingQualityRollupStatus) bool {
	switch r.Status {
	case RollingListingQualityRollupStatusCreated:
		return next == RollingListingQualityRollupStatusValidated || next == RollingListingQualityRollupStatusPublished
	case RollingListingQualityRollupStatusValidated:
		switch next {
		case RollingListingQualityRollupStatusPublished, RollingListingQualityRollupStatusRetired:
			return true
		}
		return false
	case RollingListingQualityRollupStatusPublished:
		return next == RollingListingQualityRollupStatusRetired
	}
	return false
}

func (r *RollingListingQualityRollup) MoveTo(next RollingListingQualityRollupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling listing quality rollup %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RollingListingQualityRollup) Label() string {
	return fmt.Sprintf("%v %v", "rolling listing quality rollup", r.Code)
}

func (r *RollingListingQualityRollup) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingListingQualityRollup) EffectiveLoad() float64 {
	return math.Round(float64(r.EndsAt)*r.Budget*100) / 100
}

func (r *RollingListingQualityRollup) Copy() *RollingListingQualityRollup {
	return &RollingListingQualityRollup{
		Code:        r.Code,
		Title:       r.Title,
		Visible:     r.Visible,
		Attributes:  r.Attributes,
		Budget:      r.Budget,
		Country:     r.Country,
		Brand:       r.Brand,
		Description: r.Description,
		EndsAt:      r.EndsAt,
		BatchSize:   r.BatchSize,
		Status:      r.Status,
	}
}

func (r *RollingListingQualityRollup) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRollingListingQualityRollup starts a rolling listing quality rollup in status created.
func NewRollingListingQualityRollup(code string, title string) *RollingListingQualityRollup {
	return &RollingListingQualityRollup{
		Code:        code,
		Title:       title,
		Visible:     false,
		Attributes:  map[string]string{},
		Budget:      0.0,
		Country:     "",
		Brand:       "",
		Description: "",
		EndsAt:      0,
		BatchSize:   0,
		Status:      RollingListingQualityRollupStatusCreated,
	}
}

// RollingListingQualityRollupRule is a rule a rolling listing quality rollup must pass. Check returns its
// problems, or none.
type RollingListingQualityRollupRule interface {
	Check(item *RollingListingQualityRollup) []string
}

type RollingListingQualityRollupAllowedCountryRule struct {
	Allowed []string
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupAllowedCountryRule)(nil)

func (r *RollingListingQualityRollupAllowedCountryRule) Check(item *RollingListingQualityRollup) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is inconsistent", item.Country)}
	}
	return []string{}
}

type RollingListingQualityRollupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupBudgetRangeRule)(nil)

func (r *RollingListingQualityRollupBudgetRangeRule) Check(item *RollingListingQualityRollup) []string {
	value := item.Budget
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingListingQualityRollupCodePrefixRule struct {
	Prefix string
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupCodePrefixRule)(nil)

func (r *RollingListingQualityRollupCodePrefixRule) Check(item *RollingListingQualityRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingListingQualityRollupVisibleGuardRule struct {
	Limit float64
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupVisibleGuardRule)(nil)

func (r *RollingListingQualityRollupVisibleGuardRule) Check(item *RollingListingQualityRollup) []string {
	if item.Visible && item.Budget > r.Limit {
		return []string{fmt.Sprintf("budget %v exceeds %v while visible", item.Budget, r.Limit)}
	}
	return []string{}
}

type RollingListingQualityRollupRequiredCodeRule struct {
	Message string
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupRequiredCodeRule)(nil)

func (r *RollingListingQualityRollupRequiredCodeRule) Check(item *RollingListingQualityRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingListingQualityRollupTitleLengthRule struct {
	MaxLength int
}

var _ RollingListingQualityRollupRule = (*RollingListingQualityRollupTitleLengthRule)(nil)

func (r *RollingListingQualityRollupTitleLengthRule) Check(item *RollingListingQualityRollup) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingListingQualityRollupValidator runs every rule of a rolling listing quality rollup.
type RollingListingQualityRollupValidator struct {
	Rules []RollingListingQualityRollupRule
}

func (r *RollingListingQualityRollupValidator) Validate(item *RollingListingQualityRollup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingListingQualityRollupValidator) RequireValid(item *RollingListingQualityRollup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingListingQualityRollupValidator) ValidateAll(items []*RollingListingQualityRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingListingQualityRollupValidator() *RollingListingQualityRollupValidator {
	return &RollingListingQualityRollupValidator{
		Rules: []RollingListingQualityRollupRule{
			&RollingListingQualityRollupAllowedCountryRule{Allowed: []string{}},
			&RollingListingQualityRollupBudgetRangeRule{Min: 7.2, Max: 1875.1},
			&RollingListingQualityRollupCodePrefixRule{Prefix: "X"},
			&RollingListingQualityRollupVisibleGuardRule{Limit: 9.5},
			&RollingListingQualityRollupRequiredCodeRule{
				Message: "rolling listing quality rollup needs an entry",
			},
			&RollingListingQualityRollupTitleLengthRule{MaxLength: 32},
		},
	}
}

// RollingListingQualityRollupStore keeps rolling listing quality rollups by code.
type RollingListingQualityRollupStore interface {
	Find(code string) (*RollingListingQualityRollup, bool)
	Save(item *RollingListingQualityRollup)
	Remove(code string) bool
	List() []*RollingListingQualityRollup
}

// MemoryRollingListingQualityRollupStore keeps records in memory, in the order they were first saved.
type MemoryRollingListingQualityRollupStore struct {
	Items map[string]*RollingListingQualityRollup
	Order []string
}

var _ RollingListingQualityRollupStore = (*MemoryRollingListingQualityRollupStore)(nil)

func (m *MemoryRollingListingQualityRollupStore) Find(code string) (*RollingListingQualityRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingListingQualityRollupStore) Save(item *RollingListingQualityRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingListingQualityRollupStore) Remove(code string) bool {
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

func (m *MemoryRollingListingQualityRollupStore) List() []*RollingListingQualityRollup {
	out := []*RollingListingQualityRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingListingQualityRollupStore() RollingListingQualityRollupStore {
	return &MemoryRollingListingQualityRollupStore{
		Items: map[string]*RollingListingQualityRollup{},
		Order: []string{},
	}
}

// CachedRollingListingQualityRollupStore serves reads from a short-lived cache in front of another store.
type CachedRollingListingQualityRollupStore struct {
	Inner  RollingListingQualityRollupStore
	Cache  *cache.TTLCache[*RollingListingQualityRollup]
	Hits   int
	Misses int
}

var _ RollingListingQualityRollupStore = (*CachedRollingListingQualityRollupStore)(nil)

func (c *CachedRollingListingQualityRollupStore) Find(code string) (*RollingListingQualityRollup, bool) {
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

func (c *CachedRollingListingQualityRollupStore) Save(item *RollingListingQualityRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingListingQualityRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingListingQualityRollupStore) List() []*RollingListingQualityRollup {
	return c.Inner.List()
}

func NewCachedRollingListingQualityRollupStore(inner RollingListingQualityRollupStore, ttl int, clockValue clock.Clock) RollingListingQualityRollupStore {
	return &CachedRollingListingQualityRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingListingQualityRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingListingQualityRollupQuery selects rolling listing quality rollups. Empty fields match all.
type RollingListingQualityRollupQuery struct {
	Country   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (r *RollingListingQualityRollupQuery) Matches(item *RollingListingQualityRollup) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.EndsAt < r.MinEndsAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingListingQualityRollupQuery) Apply(items []*RollingListingQualityRollup) []*RollingListingQualityRollup {
	matched := collections.Filter(items, func(candidate *RollingListingQualityRollup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingListingQualityRollups(store RollingListingQualityRollupStore, query *RollingListingQualityRollupQuery) []*RollingListingQualityRollup {
	return query.Apply(store.List())
}

// RollingListingQualityRollupView how screens and exports show a rolling listing quality rollup.
type RollingListingQualityRollupView struct {
	Code        string
	Title       string
	Visible     string
	BudgetText  string
	Country     string
	Brand       string
	Description string
	EndsAt      string
	BatchSize   string
	StatusLabel string
}

func ToRollingListingQualityRollupView(item *RollingListingQualityRollup) *RollingListingQualityRollupView {
	return &RollingListingQualityRollupView{
		Code:        item.Code,
		Title:       item.Title,
		Visible:     fmt.Sprintf("%v", item.Visible),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Country:     text.Truncate(item.Country, 80),
		Brand:       item.Brand,
		Description: item.Description,
		EndsAt:      strconv.Itoa(item.EndsAt),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingListingQualityRollupViews(items []*RollingListingQualityRollup) []*RollingListingQualityRollupView {
	views := []*RollingListingQualityRollupView{}
	for _, item := range items {
		views = append(views, ToRollingListingQualityRollupView(item))
	}
	return views
}

func SumRollingListingQualityRollupView(view *RollingListingQualityRollupView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedBudget + float64(parsedEndsAt) + float64(parsedBatchSize), nil
}

// RollingListingQualityRollupReport totals of rolling listing quality rollups by country.
type RollingListingQualityRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingListingQualityRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingListingQualityRollupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingListingQualityRollupReport(title string, items []*RollingListingQualityRollup, clockValue clock.Clock) *RollingListingQualityRollupReport {
	groups := collections.GroupBy(items, func(entry *RollingListingQualityRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingListingQualityRollup) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingListingQualityRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingListingQualityRollupWorkflow moves rolling listing quality rollups through their life cycle and
// keeps a journal of what it did.
type RollingListingQualityRollupWorkflow struct {
	Store     RollingListingQualityRollupStore
	Validator *RollingListingQualityRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingListingQualityRollupWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingListingQualityRollupWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling listing quality rollup %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingListingQualityRollupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RollingListingQualityRollupWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling listing quality rollup %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingListingQualityRollupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RollingListingQualityRollupWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingListingQualityRollupWorkflow(store RollingListingQualityRollupStore, clockValue clock.Clock) *RollingListingQualityRollupWorkflow {
	return &RollingListingQualityRollupWorkflow{
		Store:     store,
		Validator: DefaultRollingListingQualityRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRollingListingQualityRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRollingListingQualityRollupCode puts a rolling listing quality rollup code in its canonical RLQR-
// form.
func NormalizeRollingListingQualityRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RLQR-") {
		return clean
	}
	return fmt.Sprintf("RLQR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingListingQualityRollup names the band a rolling listing quality rollup score falls in.
func ClassifyRollingListingQualityRollup(score float64) string {
	if score < 16.6 {
		return "medium"
	}
	if score < 22.1 {
		return "elevated"
	}
	return "ok"
}

// ProbeRollingListingQualityRollup runs the default retry policy against a probe that succeeds late.
func ProbeRollingListingQualityRollup() int {
	policy := retry.DefaultPolicy("rolling-listing-quality-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
