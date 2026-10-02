// Package rollup holds the remittance rollup records of ledgerops's remittance work, and the rules, stores,
// and calculations around them.
package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceRollupStatus where a remittance rollup is in its life cycle.
type RemittanceRollupStatus string

const (
	RemittanceRollupStatusProposed  RemittanceRollupStatus = "proposed"
	RemittanceRollupStatusApproved  RemittanceRollupStatus = "approved"
	RemittanceRollupStatusRejected  RemittanceRollupStatus = "rejected"
	RemittanceRollupStatusWithdrawn RemittanceRollupStatus = "withdrawn"
)

// RemittanceRollup is a remittance rollup. Its code is unique within a tenant.
type RemittanceRollup struct {
	Code       string
	Title      string
	ListPrice  float64
	PromoCode  string
	ShelfCode  string
	VendorID   string
	StartsAt   int
	MarginRate float64
	Status     RemittanceRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceRollup) IsTerminal() bool {
	switch r.Status {
	case RemittanceRollupStatusWithdrawn:
		return true
	}
	return false
}

func (r *RemittanceRollup) CanMoveTo(next RemittanceRollupStatus) bool {
	switch r.Status {
	case RemittanceRollupStatusProposed:
		return next == RemittanceRollupStatusRejected
	case RemittanceRollupStatusApproved:
		return next == RemittanceRollupStatusRejected || next == RemittanceRollupStatusWithdrawn
	case RemittanceRollupStatusRejected:
		switch next {
		case RemittanceRollupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceRollup) MoveTo(next RemittanceRollupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance rollup %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RemittanceRollup) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RemittanceRollup) WeightedVolume() float64 {
	return math.Round((r.MarginRate+float64(r.StartsAt))*100) / 100
}

func (r *RemittanceRollup) Copy() *RemittanceRollup {
	return &RemittanceRollup{
		Code:       r.Code,
		Title:      r.Title,
		ListPrice:  r.ListPrice,
		PromoCode:  r.PromoCode,
		ShelfCode:  r.ShelfCode,
		VendorID:   r.VendorID,
		StartsAt:   r.StartsAt,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RemittanceRollup) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRemittanceRollup starts a remittance rollup in status proposed.
func NewRemittanceRollup(code string, title string) *RemittanceRollup {
	return &RemittanceRollup{
		Code:       code,
		Title:      title,
		ListPrice:  0.0,
		PromoCode:  "",
		ShelfCode:  "",
		VendorID:   "",
		StartsAt:   0,
		MarginRate: 0.0,
		Status:     RemittanceRollupStatusProposed,
	}
}

// RemittanceRollupRule is a rule a remittance rollup must pass. Check returns its problems, or none.
type RemittanceRollupRule interface {
	Check(item *RemittanceRollup) []string
}

type RemittanceRollupCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceRollupRule = (*RemittanceRollupCodeLengthRule)(nil)

func (r *RemittanceRollupCodeLengthRule) Check(item *RemittanceRollup) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceRollupListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceRollupRule = (*RemittanceRollupListPriceRangeRule)(nil)

func (r *RemittanceRollupListPriceRangeRule) Check(item *RemittanceRollup) []string {
	value := item.ListPrice
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceRollupAllowedPromoCodeRule struct {
	Allowed []string
}

var _ RemittanceRollupRule = (*RemittanceRollupAllowedPromoCodeRule)(nil)

func (r *RemittanceRollupAllowedPromoCodeRule) Check(item *RemittanceRollup) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is stale", item.PromoCode)}
	}
	return []string{}
}

type RemittanceRollupPromoCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceRollupRule = (*RemittanceRollupPromoCodeLengthRule)(nil)

func (r *RemittanceRollupPromoCodeLengthRule) Check(item *RemittanceRollup) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceRollupTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceRollupRule = (*RemittanceRollupTitleLengthRule)(nil)

func (r *RemittanceRollupTitleLengthRule) Check(item *RemittanceRollup) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RemittanceRollupValidator runs every rule of a remittance rollup.
type RemittanceRollupValidator struct {
	Rules []RemittanceRollupRule
}

func (r *RemittanceRollupValidator) Validate(item *RemittanceRollup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceRollupValidator) RequireValid(item *RemittanceRollup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceRollupValidator) ValidateAll(items []*RemittanceRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceRollupValidator() *RemittanceRollupValidator {
	return &RemittanceRollupValidator{
		Rules: []RemittanceRollupRule{
			&RemittanceRollupCodeLengthRule{MaxLength: 64},
			&RemittanceRollupListPriceRangeRule{Min: 2.2, Max: 3773.5},
			&RemittanceRollupAllowedPromoCodeRule{Allowed: []string{}},
			&RemittanceRollupPromoCodeLengthRule{MaxLength: 16},
			&RemittanceRollupTitleLengthRule{MaxLength: 3600},
		},
	}
}

// RemittanceRollupStore keeps remittance rollups by code.
type RemittanceRollupStore interface {
	Find(code string) (*RemittanceRollup, bool)
	Save(item *RemittanceRollup)
	Remove(code string) bool
	List() []*RemittanceRollup
}

// MemoryRemittanceRollupStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceRollupStore struct {
	Items map[string]*RemittanceRollup
	Order []string
}

var _ RemittanceRollupStore = (*MemoryRemittanceRollupStore)(nil)

func (m *MemoryRemittanceRollupStore) Find(code string) (*RemittanceRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceRollupStore) Save(item *RemittanceRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceRollupStore) Remove(code string) bool {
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

func (m *MemoryRemittanceRollupStore) List() []*RemittanceRollup {
	out := []*RemittanceRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceRollupStore() RemittanceRollupStore {
	return &MemoryRemittanceRollupStore{Items: map[string]*RemittanceRollup{}, Order: []string{}}
}

// CachedRemittanceRollupStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceRollupStore struct {
	Inner  RemittanceRollupStore
	Cache  *cache.TTLCache[*RemittanceRollup]
	Hits   int
	Misses int
}

var _ RemittanceRollupStore = (*CachedRemittanceRollupStore)(nil)

func (c *CachedRemittanceRollupStore) Find(code string) (*RemittanceRollup, bool) {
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

func (c *CachedRemittanceRollupStore) Save(item *RemittanceRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceRollupStore) List() []*RemittanceRollup {
	return c.Inner.List()
}

func NewCachedRemittanceRollupStore(inner RemittanceRollupStore, ttl int, clockValue clock.Clock) RemittanceRollupStore {
	return &CachedRemittanceRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceRollupQuery selects remittance rollups. Empty fields match all.
type RemittanceRollupQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RemittanceRollupQuery) Matches(item *RemittanceRollup) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceRollupQuery) Apply(items []*RemittanceRollup) []*RemittanceRollup {
	matched := collections.Filter(items, func(candidate *RemittanceRollup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceRollups(store RemittanceRollupStore, query *RemittanceRollupQuery) []*RemittanceRollup {
	return query.Apply(store.List())
}

// RemittanceRollupStep is one step of the remittance rollup calculation.
type RemittanceRollupStep interface {
	Describe() string
	Adjust(item *RemittanceRollup, value float64) float64
}

type RemittanceRollupStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceRollupStep = (*RemittanceRollupStartsAtOffsetAdjuster)(nil)

func (r *RemittanceRollupStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", r.Weight)
}

func (r *RemittanceRollupStartsAtOffsetAdjuster) Adjust(item *RemittanceRollup, value float64) float64 {
	return value + float64(item.StartsAt)*r.Weight
}

type MinimumRemittanceRollupAdjuster struct {
	Minimum float64
}

var _ RemittanceRollupStep = (*MinimumRemittanceRollupAdjuster)(nil)

func (m *MinimumRemittanceRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceRollupAdjuster) Adjust(item *RemittanceRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingRemittanceRollupAdjuster struct {
	Step float64
}

var _ RemittanceRollupStep = (*RoundingRemittanceRollupAdjuster)(nil)

func (r *RoundingRemittanceRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceRollupAdjuster) Adjust(item *RemittanceRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRemittanceRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceRollupStep = (*FlaggedRemittanceRollupAdjuster)(nil)

func (f *FlaggedRemittanceRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceRollupAdjuster) Adjust(item *RemittanceRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRemittanceRollupAdjuster struct {
	Cap float64
}

var _ RemittanceRollupStep = (*CapRemittanceRollupAdjuster)(nil)

func (c *CapRemittanceRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceRollupAdjuster) Adjust(item *RemittanceRollup, value float64) float64 {
	return min(value, c.Cap)
}

// RemittanceRollupEngine runs the remittance rollup steps in order and keeps a trace of each.
type RemittanceRollupEngine struct {
	Steps   []RemittanceRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceRollupEngine) Compute(item *RemittanceRollup) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceRollupEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceRollupEngine) EvaluateAll(items []*RemittanceRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRemittanceRollupEngine(flagsValue *flags.Registry) *RemittanceRollupEngine {
	return &RemittanceRollupEngine{
		Steps: []RemittanceRollupStep{
			&RemittanceRollupStartsAtOffsetAdjuster{Weight: 1.2},
			&MinimumRemittanceRollupAdjuster{Minimum: 19.3},
			&RoundingRemittanceRollupAdjuster{Step: 0.05},
			&FlaggedRemittanceRollupAdjuster{Flags: flagsValue, Flag: "remittance-rollup-default", Percent: 0.2},
			&CapRemittanceRollupAdjuster{Cap: 46200.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 2454.9,
	}
}

// RemittanceRollupView how screens and exports show a remittance rollup.
type RemittanceRollupView struct {
	Code          string
	Title         string
	ListPriceText string
	PromoCodeText string
	ShelfCodeText string
	VendorID      string
	StartsAt      string
	MarginRate    string
	StatusLabel   string
}

func ToRemittanceRollupView(item *RemittanceRollup) *RemittanceRollupView {
	return &RemittanceRollupView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		PromoCodeText: item.PromoCode,
		ShelfCodeText: item.ShelfCode,
		VendorID:      item.VendorID,
		StartsAt:      strconv.Itoa(item.StartsAt),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceRollupViews(items []*RemittanceRollup) []*RemittanceRollupView {
	views := []*RemittanceRollupView{}
	for _, item := range items {
		views = append(views, ToRemittanceRollupView(item))
	}
	return views
}

func SumRemittanceRollupView(view *RemittanceRollupView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedListPrice + float64(parsedStartsAt) + parsedMarginRate, nil
}

// RemittanceRollupReport totals of remittance rollups by title.
type RemittanceRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceRollupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRemittanceRollupReport(title string, items []*RemittanceRollup, clockValue clock.Clock) *RemittanceRollupReport {
	groups := collections.GroupBy(items, func(entry *RemittanceRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceRollup) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceRollupDesk moves remittance rollups through their life cycle and keeps a journal of what it did.
type RemittanceRollupDesk struct {
	Store     RemittanceRollupStore
	Validator *RemittanceRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceRollupEngine
}

func (r *RemittanceRollupDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceRollupDesk) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance rollup %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceRollupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RemittanceRollupDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance rollup %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceRollupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RemittanceRollupDesk) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance rollup %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceRollupDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewRemittanceRollupDesk(store RemittanceRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceRollupDesk {
	return &RemittanceRollupDesk{
		Store:     store,
		Validator: DefaultRemittanceRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceRollupEngine(flagsValue),
	}
}

func RemittanceRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func RemittanceRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
