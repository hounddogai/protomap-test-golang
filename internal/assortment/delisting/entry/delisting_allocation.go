package entry

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingAllocationStatus where a delisting allocation is in its life cycle.
type DelistingAllocationStatus string

const (
	DelistingAllocationStatusProposed  DelistingAllocationStatus = "proposed"
	DelistingAllocationStatusApproved  DelistingAllocationStatus = "approved"
	DelistingAllocationStatusRejected  DelistingAllocationStatus = "rejected"
	DelistingAllocationStatusWithdrawn DelistingAllocationStatus = "withdrawn"
)

// DelistingAllocation is a delisting allocation as the delisting team keeps it.
type DelistingAllocation struct {
	Code        string
	Title       string
	ExternalRef string
	Label       string
	Brand       string
	Checksum    string
	Locale      string
	Amount      float64
	Status      DelistingAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingAllocation) IsTerminal() bool {
	switch d.Status {
	case DelistingAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (d *DelistingAllocation) CanMoveTo(next DelistingAllocationStatus) bool {
	switch d.Status {
	case DelistingAllocationStatusProposed:
		switch next {
		case DelistingAllocationStatusRejected, DelistingAllocationStatusWithdrawn:
			return true
		}
		return false
	case DelistingAllocationStatusApproved:
		return next == DelistingAllocationStatusWithdrawn
	case DelistingAllocationStatusRejected:
		switch next {
		case DelistingAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingAllocation) MoveTo(next DelistingAllocationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting allocation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting allocation", d.Code)
}

func (d *DelistingAllocation) MeasuredValue() float64 {
	return d.Amount
}

func (d *DelistingAllocation) Copy() *DelistingAllocation {
	return &DelistingAllocation{
		Code:        d.Code,
		Title:       d.Title,
		ExternalRef: d.ExternalRef,
		Label:       d.Label,
		Brand:       d.Brand,
		Checksum:    d.Checksum,
		Locale:      d.Locale,
		Amount:      d.Amount,
		Status:      d.Status,
	}
}

func (d *DelistingAllocation) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDelistingAllocation starts a delisting allocation in status proposed.
func NewDelistingAllocation(code string, title string) *DelistingAllocation {
	return &DelistingAllocation{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		Label:       "",
		Brand:       "",
		Checksum:    "",
		Locale:      "",
		Amount:      0.0,
		Status:      DelistingAllocationStatusProposed,
	}
}

// DelistingAllocationRule is a rule a delisting allocation must pass. Check returns its problems, or none.
type DelistingAllocationRule interface {
	Check(item *DelistingAllocation) []string
}

type DelistingAllocationExternalRefLengthRule struct {
	MaxLength int
}

var _ DelistingAllocationRule = (*DelistingAllocationExternalRefLengthRule)(nil)

func (d *DelistingAllocationExternalRefLengthRule) Check(item *DelistingAllocation) []string {
	size := len(item.ExternalRef)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingAllocationRequiredExternalRefRule struct {
	Message string
}

var _ DelistingAllocationRule = (*DelistingAllocationRequiredExternalRefRule)(nil)

func (d *DelistingAllocationRequiredExternalRefRule) Check(item *DelistingAllocation) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingAllocationCodePrefixRule struct {
	Prefix string
}

var _ DelistingAllocationRule = (*DelistingAllocationCodePrefixRule)(nil)

func (d *DelistingAllocationCodePrefixRule) Check(item *DelistingAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DelistingAllocationAllowedBrandRule struct {
	Allowed []string
}

var _ DelistingAllocationRule = (*DelistingAllocationAllowedBrandRule)(nil)

func (d *DelistingAllocationAllowedBrandRule) Check(item *DelistingAllocation) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is duplicated", item.Brand)}
	}
	return []string{}
}

// DelistingAllocationValidator runs every rule of a delisting allocation.
type DelistingAllocationValidator struct {
	Rules []DelistingAllocationRule
}

func (d *DelistingAllocationValidator) Validate(item *DelistingAllocation) []string {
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

func (d *DelistingAllocationValidator) RequireValid(item *DelistingAllocation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingAllocationValidator) ValidateAll(items []*DelistingAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingAllocationValidator() *DelistingAllocationValidator {
	return &DelistingAllocationValidator{
		Rules: []DelistingAllocationRule{
			&DelistingAllocationExternalRefLengthRule{MaxLength: 3600},
			&DelistingAllocationRequiredExternalRefRule{Message: "delisting allocation needs an entry"},
			&DelistingAllocationCodePrefixRule{Prefix: "OPS"},
			&DelistingAllocationAllowedBrandRule{Allowed: []string{"legacy", "capped"}},
		},
	}
}

// DelistingAllocationStore keeps delisting allocations by code.
type DelistingAllocationStore interface {
	Find(code string) (*DelistingAllocation, bool)
	Save(item *DelistingAllocation)
	Remove(code string) bool
	List() []*DelistingAllocation
}

// MemoryDelistingAllocationStore keeps records in memory, in the order they were first saved.
type MemoryDelistingAllocationStore struct {
	Items map[string]*DelistingAllocation
	Order []string
}

var _ DelistingAllocationStore = (*MemoryDelistingAllocationStore)(nil)

func (m *MemoryDelistingAllocationStore) Find(code string) (*DelistingAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingAllocationStore) Save(item *DelistingAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingAllocationStore) Remove(code string) bool {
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

func (m *MemoryDelistingAllocationStore) List() []*DelistingAllocation {
	out := []*DelistingAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingAllocationStore() DelistingAllocationStore {
	return &MemoryDelistingAllocationStore{Items: map[string]*DelistingAllocation{}, Order: []string{}}
}

// CachedDelistingAllocationStore serves reads from a short-lived cache in front of another store.
type CachedDelistingAllocationStore struct {
	Inner  DelistingAllocationStore
	Cache  *cache.TTLCache[*DelistingAllocation]
	Hits   int
	Misses int
}

var _ DelistingAllocationStore = (*CachedDelistingAllocationStore)(nil)

func (c *CachedDelistingAllocationStore) Find(code string) (*DelistingAllocation, bool) {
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

func (c *CachedDelistingAllocationStore) Save(item *DelistingAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingAllocationStore) List() []*DelistingAllocation {
	return c.Inner.List()
}

func NewCachedDelistingAllocationStore(inner DelistingAllocationStore, ttl int, clockValue clock.Clock) DelistingAllocationStore {
	return &CachedDelistingAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingAllocationQuery selects delisting allocations. Empty fields match all.
type DelistingAllocationQuery struct {
	Locale    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (d *DelistingAllocationQuery) Matches(item *DelistingAllocation) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.Amount < d.MinAmount {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingAllocationQuery) Apply(items []*DelistingAllocation) []*DelistingAllocation {
	matched := collections.Filter(items, func(candidate *DelistingAllocation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingAllocations(store DelistingAllocationStore, query *DelistingAllocationQuery) []*DelistingAllocation {
	return query.Apply(store.List())
}

// DelistingAllocationFactor is one step of the delisting allocation calculation.
type DelistingAllocationFactor interface {
	Describe() string
	Adjust(item *DelistingAllocation, value float64) float64
}

type DelistingAllocationAmountOffsetAdjuster struct {
	Weight float64
}

var _ DelistingAllocationFactor = (*DelistingAllocationAmountOffsetAdjuster)(nil)

func (d *DelistingAllocationAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", d.Weight)
}

func (d *DelistingAllocationAmountOffsetAdjuster) Adjust(item *DelistingAllocation, value float64) float64 {
	return value + item.Amount*d.Weight
}

type MinimumDelistingAllocationAdjuster struct {
	Minimum float64
}

var _ DelistingAllocationFactor = (*MinimumDelistingAllocationAdjuster)(nil)

func (m *MinimumDelistingAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingAllocationAdjuster) Adjust(item *DelistingAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedDelistingAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingAllocationFactor = (*FlaggedDelistingAllocationAdjuster)(nil)

func (f *FlaggedDelistingAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingAllocationAdjuster) Adjust(item *DelistingAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DelistingAllocationEngine runs the delisting allocation steps in order and keeps a trace of each.
type DelistingAllocationEngine struct {
	Steps   []DelistingAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingAllocationEngine) Evaluate(item *DelistingAllocation) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingAllocationEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingAllocationEngine) EvaluateAll(items []*DelistingAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingAllocationEngine(flagsValue *flags.Registry) *DelistingAllocationEngine {
	return &DelistingAllocationEngine{
		Steps: []DelistingAllocationFactor{
			&DelistingAllocationAmountOffsetAdjuster{Weight: 1.84},
			&MinimumDelistingAllocationAdjuster{Minimum: 42.8},
			&FlaggedDelistingAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-allocation-capped",
				Percent: 4.1,
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 48663.3,
	}
}

// DelistingAllocationView how screens and exports show a delisting allocation.
type DelistingAllocationView struct {
	Code         string
	Title        string
	ExternalRef  string
	Label        string
	Brand        string
	ChecksumText string
	Locale       string
	Amount       string
	StatusLabel  string
}

func ToDelistingAllocationView(item *DelistingAllocation) *DelistingAllocationView {
	return &DelistingAllocationView{
		Code:         item.Code,
		Title:        item.Title,
		ExternalRef:  item.ExternalRef,
		Label:        item.Label,
		Brand:        item.Brand,
		ChecksumText: item.Checksum,
		Locale:       item.Locale,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingAllocationViews(items []*DelistingAllocation) []*DelistingAllocationView {
	views := []*DelistingAllocationView{}
	for _, item := range items {
		views = append(views, ToDelistingAllocationView(item))
	}
	return views
}

func SumDelistingAllocationView(view *DelistingAllocationView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// DelistingAllocationReport totals of delisting allocations by locale.
type DelistingAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingAllocationReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDelistingAllocationReport(title string, items []*DelistingAllocation, clockValue clock.Clock) *DelistingAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DelistingAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DelistingAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeDelistingAllocationCode puts a delisting allocation code in its canonical DA- form.
func NormalizeDelistingAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DA-") {
		return clean
	}
	return fmt.Sprintf("DA-%v", strings.ReplaceAll(clean, " ", "-"))
}
