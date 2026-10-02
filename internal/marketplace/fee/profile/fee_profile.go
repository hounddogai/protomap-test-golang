// Package profile holds the fee profile records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package profile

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

// FeeProfileStatus where a fee profile is in its life cycle.
type FeeProfileStatus string

const (
	FeeProfileStatusOpen     FeeProfileStatus = "open"
	FeeProfileStatusInReview FeeProfileStatus = "in_review"
	FeeProfileStatusResolved FeeProfileStatus = "resolved"
	FeeProfileStatusReopened FeeProfileStatus = "reopened"
	FeeProfileStatusArchived FeeProfileStatus = "archived"
)

// FeeProfile is a fee profile as the fee team keeps it.
type FeeProfile struct {
	Code         string
	Title        string
	Priority     int
	Currency     string
	DiscountRate float64
	Sequence     int
	GraceDays    int
	Approved     bool
	Pinned       bool
	Category     string
	Tags         []string
	Status       FeeProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeProfile) IsTerminal() bool {
	switch f.Status {
	case FeeProfileStatusArchived:
		return true
	}
	return false
}

func (f *FeeProfile) CanMoveTo(next FeeProfileStatus) bool {
	switch f.Status {
	case FeeProfileStatusOpen:
		switch next {
		case FeeProfileStatusInReview, FeeProfileStatusArchived:
			return true
		}
		return false
	case FeeProfileStatusInReview:
		return next == FeeProfileStatusResolved || next == FeeProfileStatusArchived
	case FeeProfileStatusResolved:
		switch next {
		case FeeProfileStatusReopened, FeeProfileStatusArchived:
			return true
		}
		return false
	case FeeProfileStatusReopened:
		return next == FeeProfileStatusArchived
	}
	return false
}

func (f *FeeProfile) MoveTo(next FeeProfileStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee profile %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeProfile) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FeeProfile) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FeeProfile) ProjectedValue() float64 {
	return math.Round((float64(f.Priority)+float64(f.GraceDays))*100) / 100
}

func (f *FeeProfile) Copy() *FeeProfile {
	return &FeeProfile{
		Code:         f.Code,
		Title:        f.Title,
		Priority:     f.Priority,
		Currency:     f.Currency,
		DiscountRate: f.DiscountRate,
		Sequence:     f.Sequence,
		GraceDays:    f.GraceDays,
		Approved:     f.Approved,
		Pinned:       f.Pinned,
		Category:     f.Category,
		Tags:         f.Tags,
		Status:       f.Status,
	}
}

func (f *FeeProfile) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewFeeProfile starts a fee profile in status open.
func NewFeeProfile(code string, title string) *FeeProfile {
	return &FeeProfile{
		Code:         code,
		Title:        title,
		Priority:     0,
		Currency:     "",
		DiscountRate: 0.0,
		Sequence:     0,
		GraceDays:    0,
		Approved:     false,
		Pinned:       false,
		Category:     "",
		Tags:         []string{},
		Status:       FeeProfileStatusOpen,
	}
}

// FeeProfileRule is a rule a fee profile must pass. Check returns its problems, or none.
type FeeProfileRule interface {
	Check(item *FeeProfile) []string
}

type FeeProfileCurrencyLengthRule struct {
	MaxLength int
}

var _ FeeProfileRule = (*FeeProfileCurrencyLengthRule)(nil)

func (f *FeeProfileCurrencyLengthRule) Check(item *FeeProfile) []string {
	size := len(item.Currency)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeProfileRequiredCategoryRule struct {
	Message string
}

var _ FeeProfileRule = (*FeeProfileRequiredCategoryRule)(nil)

func (f *FeeProfileRequiredCategoryRule) Check(item *FeeProfile) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeProfileSequenceRangeRule struct {
	Min int
	Max int
}

var _ FeeProfileRule = (*FeeProfileSequenceRangeRule)(nil)

func (f *FeeProfileSequenceRangeRule) Check(item *FeeProfile) []string {
	value := item.Sequence
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, f.Max))
	}
	return problems
}

type FeeProfileTitleLengthRule struct {
	MaxLength int
}

var _ FeeProfileRule = (*FeeProfileTitleLengthRule)(nil)

func (f *FeeProfileTitleLengthRule) Check(item *FeeProfile) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeProfileCodeLengthRule struct {
	MaxLength int
}

var _ FeeProfileRule = (*FeeProfileCodeLengthRule)(nil)

func (f *FeeProfileCodeLengthRule) Check(item *FeeProfile) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeProfileValidator runs every rule of a fee profile.
type FeeProfileValidator struct {
	Rules []FeeProfileRule
}

func (f *FeeProfileValidator) Validate(item *FeeProfile) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeProfileValidator) RequireValid(item *FeeProfile) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeProfileValidator) ValidateAll(items []*FeeProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeProfileValidator() *FeeProfileValidator {
	return &FeeProfileValidator{
		Rules: []FeeProfileRule{
			&FeeProfileCurrencyLengthRule{MaxLength: 86400},
			&FeeProfileRequiredCategoryRule{Message: "fee profile needs this field"},
			&FeeProfileSequenceRangeRule{Min: 16, Max: 80},
			&FeeProfileTitleLengthRule{MaxLength: 255},
			&FeeProfileCodeLengthRule{MaxLength: 255},
		},
	}
}

// FeeProfileStore keeps fee profiles by code.
type FeeProfileStore interface {
	Find(code string) (*FeeProfile, bool)
	Save(item *FeeProfile)
	Remove(code string) bool
	List() []*FeeProfile
}

// MemoryFeeProfileStore keeps records in memory, in the order they were first saved.
type MemoryFeeProfileStore struct {
	Items map[string]*FeeProfile
	Order []string
}

var _ FeeProfileStore = (*MemoryFeeProfileStore)(nil)

func (m *MemoryFeeProfileStore) Find(code string) (*FeeProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeProfileStore) Save(item *FeeProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeProfileStore) Remove(code string) bool {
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

func (m *MemoryFeeProfileStore) List() []*FeeProfile {
	out := []*FeeProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeProfileStore() FeeProfileStore {
	return &MemoryFeeProfileStore{Items: map[string]*FeeProfile{}, Order: []string{}}
}

// CachedFeeProfileStore serves reads from a short-lived cache in front of another store.
type CachedFeeProfileStore struct {
	Inner  FeeProfileStore
	Cache  *cache.TTLCache[*FeeProfile]
	Hits   int
	Misses int
}

var _ FeeProfileStore = (*CachedFeeProfileStore)(nil)

func (c *CachedFeeProfileStore) Find(code string) (*FeeProfile, bool) {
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

func (c *CachedFeeProfileStore) Save(item *FeeProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeProfileStore) List() []*FeeProfile {
	return c.Inner.List()
}

func NewCachedFeeProfileStore(inner FeeProfileStore, ttl int, clockValue clock.Clock) FeeProfileStore {
	return &CachedFeeProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeProfileQuery selects fee profiles. Empty fields match all.
type FeeProfileQuery struct {
	Category        string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FeeProfileQuery) Matches(item *FeeProfile) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeProfileQuery) Apply(items []*FeeProfile) []*FeeProfile {
	matched := collections.Filter(items, func(candidate *FeeProfile) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeProfiles(store FeeProfileStore, query *FeeProfileQuery) []*FeeProfile {
	return query.Apply(store.List())
}

// FeeProfileView how screens and exports show a fee profile.
type FeeProfileView struct {
	Code         string
	Title        string
	Priority     string
	CurrencyText string
	DiscountRate string
	Sequence     string
	GraceDays    string
	Approved     string
	PinnedText   string
	CategoryText string
	StatusLabel  string
}

func ToFeeProfileView(item *FeeProfile) *FeeProfileView {
	return &FeeProfileView{
		Code:         item.Code,
		Title:        item.Title,
		Priority:     strconv.Itoa(item.Priority),
		CurrencyText: item.Currency,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Sequence:     strconv.Itoa(item.Sequence),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Approved:     fmt.Sprintf("%v", item.Approved),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		CategoryText: item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeProfileViews(items []*FeeProfile) []*FeeProfileView {
	views := []*FeeProfileView{}
	for _, item := range items {
		views = append(views, ToFeeProfileView(item))
	}
	return views
}

func SumFeeProfileView(view *FeeProfileView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedPriority) + parsedDiscountRate + float64(parsedSequence), nil
}

// FeeProfileReport totals of fee profiles by category.
type FeeProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeProfileReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeProfileReport(title string, items []*FeeProfile, clockValue clock.Clock) *FeeProfileReport {
	groups := collections.GroupBy(items, func(entry *FeeProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FeeProfile) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FeeProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeProfileService moves fee profiles through their life cycle and keeps a journal of what it did.
type FeeProfileService struct {
	Store     FeeProfileStore
	Validator *FeeProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FeeProfileService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeProfileService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee profile %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeProfileStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FeeProfileService) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee profile %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeProfileStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FeeProfileService) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFeeProfileService(store FeeProfileStore, clockValue clock.Clock) *FeeProfileService {
	return &FeeProfileService{
		Store:     store,
		Validator: DefaultFeeProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeFeeProfileCode puts a fee profile code in its canonical FP- form.
func NormalizeFeeProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FP-") {
		return clean
	}
	return fmt.Sprintf("FP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFeeProfile runs the default retry policy against a probe that succeeds late.
func ProbeFeeProfile() int {
	policy := retry.DefaultPolicy("fee-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FeeProfileBudgetFit counts how many amounts fit in a budget of 10255.0, in order.
func FeeProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10255.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFeeProfile names the band a fee profile score falls in.
func ClassifyFeeProfile(score float64) string {
	if score < 80.3 {
		return "minimal"
	}
	if score < 96.3 {
		return "critical"
	}
	if score < 100.0 {
		return "low"
	}
	return "medium"
}
