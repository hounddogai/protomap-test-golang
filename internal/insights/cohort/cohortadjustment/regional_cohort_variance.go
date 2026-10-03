package cohortadjustment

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

// RegionalCohortVarianceStatus where a regional cohort variance is in its life cycle.
type RegionalCohortVarianceStatus string

const (
	RegionalCohortVarianceStatusNew     RegionalCohortVarianceStatus = "new"
	RegionalCohortVarianceStatusQueued  RegionalCohortVarianceStatus = "queued"
	RegionalCohortVarianceStatusRunning RegionalCohortVarianceStatus = "running"
	RegionalCohortVarianceStatusDone    RegionalCohortVarianceStatus = "done"
	RegionalCohortVarianceStatusFailed  RegionalCohortVarianceStatus = "failed"
)

// RegionalCohortVariance is a regional cohort variance. Its code is unique within a tenant.
type RegionalCohortVariance struct {
	Code         string
	Name         string
	LeadTimeDays int
	ExternalRef  string
	Approved     bool
	Status       RegionalCohortVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCohortVariance) IsTerminal() bool {
	switch r.Status {
	case RegionalCohortVarianceStatusFailed:
		return true
	}
	return false
}

func (r *RegionalCohortVariance) CanMoveTo(next RegionalCohortVarianceStatus) bool {
	switch r.Status {
	case RegionalCohortVarianceStatusNew:
		switch next {
		case RegionalCohortVarianceStatusQueued, RegionalCohortVarianceStatusDone:
			return true
		}
		return false
	case RegionalCohortVarianceStatusQueued:
		switch next {
		case RegionalCohortVarianceStatusFailed:
			return true
		}
		return false
	case RegionalCohortVarianceStatusRunning:
		return next == RegionalCohortVarianceStatusDone || next == RegionalCohortVarianceStatusFailed
	case RegionalCohortVarianceStatusDone:
		switch next {
		case RegionalCohortVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCohortVariance) MoveTo(next RegionalCohortVarianceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional cohort variance %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCohortVariance) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalCohortVariance) MeasuredValue() float64 {
	return float64(r.LeadTimeDays)
}

func (r *RegionalCohortVariance) Copy() *RegionalCohortVariance {
	return &RegionalCohortVariance{
		Code:         r.Code,
		Name:         r.Name,
		LeadTimeDays: r.LeadTimeDays,
		ExternalRef:  r.ExternalRef,
		Approved:     r.Approved,
		Status:       r.Status,
	}
}

func (r *RegionalCohortVariance) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalCohortVariance starts a regional cohort variance in status new.
func NewRegionalCohortVariance(code string, name string) *RegionalCohortVariance {
	return &RegionalCohortVariance{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		ExternalRef:  "",
		Approved:     false,
		Status:       RegionalCohortVarianceStatusNew,
	}
}

// RegionalCohortVarianceRule is a rule a regional cohort variance must pass. Check returns its problems, or
// none.
type RegionalCohortVarianceRule interface {
	Check(item *RegionalCohortVariance) []string
}

type RegionalCohortVarianceCodePrefixRule struct {
	Prefix string
}

var _ RegionalCohortVarianceRule = (*RegionalCohortVarianceCodePrefixRule)(nil)

func (r *RegionalCohortVarianceCodePrefixRule) Check(item *RegionalCohortVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalCohortVarianceAllowedExternalRefRule struct {
	Allowed []string
}

var _ RegionalCohortVarianceRule = (*RegionalCohortVarianceAllowedExternalRefRule)(nil)

func (r *RegionalCohortVarianceAllowedExternalRefRule) Check(item *RegionalCohortVariance) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is expired", item.ExternalRef)}
	}
	return []string{}
}

type RegionalCohortVarianceNameLengthRule struct {
	MaxLength int
}

var _ RegionalCohortVarianceRule = (*RegionalCohortVarianceNameLengthRule)(nil)

func (r *RegionalCohortVarianceNameLengthRule) Check(item *RegionalCohortVariance) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCohortVarianceRequiredNameRule struct {
	Message string
}

var _ RegionalCohortVarianceRule = (*RegionalCohortVarianceRequiredNameRule)(nil)

func (r *RegionalCohortVarianceRequiredNameRule) Check(item *RegionalCohortVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCohortVarianceApprovedGuardRule struct {
	Limit int
}

var _ RegionalCohortVarianceRule = (*RegionalCohortVarianceApprovedGuardRule)(nil)

func (r *RegionalCohortVarianceApprovedGuardRule) Check(item *RegionalCohortVariance) []string {
	if item.Approved && item.LeadTimeDays > r.Limit {
		return []string{fmt.Sprintf("lead time days %v exceeds %v while approved", item.LeadTimeDays, r.Limit)}
	}
	return []string{}
}

// RegionalCohortVarianceValidator runs every rule of a regional cohort variance.
type RegionalCohortVarianceValidator struct {
	Rules []RegionalCohortVarianceRule
}

func (r *RegionalCohortVarianceValidator) Validate(item *RegionalCohortVariance) []string {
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

func (r *RegionalCohortVarianceValidator) RequireValid(item *RegionalCohortVariance) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCohortVarianceValidator) ValidateAll(items []*RegionalCohortVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCohortVarianceValidator() *RegionalCohortVarianceValidator {
	return &RegionalCohortVarianceValidator{
		Rules: []RegionalCohortVarianceRule{
			&RegionalCohortVarianceCodePrefixRule{Prefix: "X"},
			&RegionalCohortVarianceAllowedExternalRefRule{Allowed: []string{"default", "capped", "capped"}},
			&RegionalCohortVarianceNameLengthRule{MaxLength: 120},
			&RegionalCohortVarianceRequiredNameRule{Message: "regional cohort variance needs this field"},
			&RegionalCohortVarianceApprovedGuardRule{Limit: 86400},
		},
	}
}

// RegionalCohortVarianceStore keeps regional cohort variances by code.
type RegionalCohortVarianceStore interface {
	Find(code string) (*RegionalCohortVariance, bool)
	Save(item *RegionalCohortVariance)
	Remove(code string) bool
	List() []*RegionalCohortVariance
}

// MemoryRegionalCohortVarianceStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCohortVarianceStore struct {
	Items map[string]*RegionalCohortVariance
	Order []string
}

var _ RegionalCohortVarianceStore = (*MemoryRegionalCohortVarianceStore)(nil)

func (m *MemoryRegionalCohortVarianceStore) Find(code string) (*RegionalCohortVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCohortVarianceStore) Save(item *RegionalCohortVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCohortVarianceStore) Remove(code string) bool {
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

func (m *MemoryRegionalCohortVarianceStore) List() []*RegionalCohortVariance {
	out := []*RegionalCohortVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCohortVarianceStore() RegionalCohortVarianceStore {
	return &MemoryRegionalCohortVarianceStore{Items: map[string]*RegionalCohortVariance{}, Order: []string{}}
}

// CachedRegionalCohortVarianceStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCohortVarianceStore struct {
	Inner  RegionalCohortVarianceStore
	Cache  *cache.TTLCache[*RegionalCohortVariance]
	Hits   int
	Misses int
}

var _ RegionalCohortVarianceStore = (*CachedRegionalCohortVarianceStore)(nil)

func (c *CachedRegionalCohortVarianceStore) Find(code string) (*RegionalCohortVariance, bool) {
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

func (c *CachedRegionalCohortVarianceStore) Save(item *RegionalCohortVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCohortVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCohortVarianceStore) List() []*RegionalCohortVariance {
	return c.Inner.List()
}

func NewCachedRegionalCohortVarianceStore(inner RegionalCohortVarianceStore, ttl int, clockValue clock.Clock) RegionalCohortVarianceStore {
	return &CachedRegionalCohortVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCohortVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCohortVarianceQuery selects regional cohort variances. Empty fields match all.
type RegionalCohortVarianceQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (r *RegionalCohortVarianceQuery) Matches(item *RegionalCohortVariance) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.LeadTimeDays < r.MinLeadTimeDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCohortVarianceQuery) Apply(items []*RegionalCohortVariance) []*RegionalCohortVariance {
	matched := collections.Filter(items, func(candidate *RegionalCohortVariance) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCohortVariances(store RegionalCohortVarianceStore, query *RegionalCohortVarianceQuery) []*RegionalCohortVariance {
	return query.Apply(store.List())
}

// RegionalCohortVarianceAdjuster is one step of the regional cohort variance calculation.
type RegionalCohortVarianceAdjuster interface {
	Describe() string
	Adjust(item *RegionalCohortVariance, value float64) float64
}

type PercentRegionalCohortVarianceAdjuster struct {
	Percent float64
}

var _ RegionalCohortVarianceAdjuster = (*PercentRegionalCohortVarianceAdjuster)(nil)

func (p *PercentRegionalCohortVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCohortVarianceAdjuster) Adjust(item *RegionalCohortVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameRegionalCohortVarianceAdjuster struct {
	Factors map[string]float64
}

var _ RegionalCohortVarianceAdjuster = (*NameRegionalCohortVarianceAdjuster)(nil)

func (n *NameRegionalCohortVarianceAdjuster) Describe() string {
	return "by name"
}

func (n *NameRegionalCohortVarianceAdjuster) Adjust(item *RegionalCohortVariance, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRegionalCohortVarianceAdjuster struct {
	Cap float64
}

var _ RegionalCohortVarianceAdjuster = (*CapRegionalCohortVarianceAdjuster)(nil)

func (c *CapRegionalCohortVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCohortVarianceAdjuster) Adjust(item *RegionalCohortVariance, value float64) float64 {
	return min(value, c.Cap)
}

type RegionalCohortVarianceLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCohortVarianceAdjuster = (*RegionalCohortVarianceLeadTimeDaysOffsetAdjuster)(nil)

func (r *RegionalCohortVarianceLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", r.Weight)
}

func (r *RegionalCohortVarianceLeadTimeDaysOffsetAdjuster) Adjust(item *RegionalCohortVariance, value float64) float64 {
	return value + float64(item.LeadTimeDays)*r.Weight
}

type RoundingRegionalCohortVarianceAdjuster struct {
	Step float64
}

var _ RegionalCohortVarianceAdjuster = (*RoundingRegionalCohortVarianceAdjuster)(nil)

func (r *RoundingRegionalCohortVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCohortVarianceAdjuster) Adjust(item *RegionalCohortVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RegionalCohortVarianceEngine runs the regional cohort variance steps in order and keeps a trace of each.
type RegionalCohortVarianceEngine struct {
	Steps   []RegionalCohortVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCohortVarianceEngine) Run(item *RegionalCohortVariance) float64 {
	current := item.MeasuredValue()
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

func (r *RegionalCohortVarianceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCohortVarianceEngine) EvaluateAll(items []*RegionalCohortVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalCohortVarianceEngine() *RegionalCohortVarianceEngine {
	return &RegionalCohortVarianceEngine{
		Steps: []RegionalCohortVarianceAdjuster{
			&PercentRegionalCohortVarianceAdjuster{Percent: -17.2},
			&NameRegionalCohortVarianceAdjuster{Factors: map[string]float64{"south": 1.2}},
			&CapRegionalCohortVarianceAdjuster{Cap: 45790.0},
			&RegionalCohortVarianceLeadTimeDaysOffsetAdjuster{Weight: 1.71},
			&RoundingRegionalCohortVarianceAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 67941.7,
	}
}

// RegionalCohortVarianceView how screens and exports show a regional cohort variance.
type RegionalCohortVarianceView struct {
	CodeText         string
	NameText         string
	LeadTimeDaysText string
	ExternalRef      string
	ApprovedText     string
	StatusLabel      string
}

func ToRegionalCohortVarianceView(item *RegionalCohortVariance) *RegionalCohortVarianceView {
	return &RegionalCohortVarianceView{
		CodeText:         text.Truncate(item.Code, 80),
		NameText:         item.Name,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		ExternalRef:      text.Truncate(item.ExternalRef, 80),
		ApprovedText:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCohortVarianceViews(items []*RegionalCohortVariance) []*RegionalCohortVarianceView {
	views := []*RegionalCohortVarianceView{}
	for _, item := range items {
		views = append(views, ToRegionalCohortVarianceView(item))
	}
	return views
}

func SumRegionalCohortVarianceView(view *RegionalCohortVarianceView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// RegionalCohortVarianceReport totals of regional cohort variances by name.
type RegionalCohortVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCohortVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCohortVarianceReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRegionalCohortVarianceReport(title string, items []*RegionalCohortVariance, clockValue clock.Clock) *RegionalCohortVarianceReport {
	groups := collections.GroupBy(items, func(entry *RegionalCohortVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalCohortVariance) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalCohortVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeRegionalCohortVariance runs the default retry policy against a probe that succeeds late.
func ProbeRegionalCohortVariance() int {
	policy := retry.DefaultPolicy("regional-cohort-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeRegionalCohortVarianceCode puts a regional cohort variance code in its canonical RCV- form.
func NormalizeRegionalCohortVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCV-") {
		return clean
	}
	return fmt.Sprintf("RCV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeRegionalCohortVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalCohortVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
