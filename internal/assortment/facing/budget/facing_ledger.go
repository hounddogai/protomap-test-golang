package budget

import (
	"fmt"
	"maps"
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

// FacingLedgerStatus where a facing ledger is in its life cycle.
type FacingLedgerStatus string

const (
	FacingLedgerStatusPlanned    FacingLedgerStatus = "planned"
	FacingLedgerStatusScheduled  FacingLedgerStatus = "scheduled"
	FacingLedgerStatusInProgress FacingLedgerStatus = "in_progress"
	FacingLedgerStatusCompleted  FacingLedgerStatus = "completed"
	FacingLedgerStatusCancelled  FacingLedgerStatus = "cancelled"
)

// FacingLedger is a facing ledger. Its code is unique within a tenant.
type FacingLedger struct {
	Code     string
	Label    string
	Quantity int
	TaxCode  string
	Approved bool
	Status   FacingLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingLedger) IsTerminal() bool {
	switch f.Status {
	case FacingLedgerStatusCancelled:
		return true
	}
	return false
}

func (f *FacingLedger) CanMoveTo(next FacingLedgerStatus) bool {
	switch f.Status {
	case FacingLedgerStatusPlanned:
		switch next {
		case FacingLedgerStatusInProgress:
			return true
		}
		return false
	case FacingLedgerStatusScheduled:
		return next == FacingLedgerStatusCompleted
	case FacingLedgerStatusInProgress:
		return next == FacingLedgerStatusCompleted
	case FacingLedgerStatusCompleted:
		switch next {
		case FacingLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FacingLedger) MoveTo(next FacingLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingLedger) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FacingLedger) MeasuredValue() float64 {
	return float64(f.Quantity)
}

func (f *FacingLedger) Copy() *FacingLedger {
	return &FacingLedger{
		Code:     f.Code,
		Label:    f.Label,
		Quantity: f.Quantity,
		TaxCode:  f.TaxCode,
		Approved: f.Approved,
		Status:   f.Status,
	}
}

func (f *FacingLedger) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingLedger starts a facing ledger in status planned.
func NewFacingLedger(code string, label string) *FacingLedger {
	return &FacingLedger{
		Code:     code,
		Label:    label,
		Quantity: 0,
		TaxCode:  "",
		Approved: false,
		Status:   FacingLedgerStatusPlanned,
	}
}

// FacingLedgerRule is a rule a facing ledger must pass. Check returns its problems, or none.
type FacingLedgerRule interface {
	Check(item *FacingLedger) []string
}

type FacingLedgerAllowedTaxCodeRule struct {
	Allowed []string
}

var _ FacingLedgerRule = (*FacingLedgerAllowedTaxCodeRule)(nil)

func (f *FacingLedgerAllowedTaxCodeRule) Check(item *FacingLedger) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is expired", item.TaxCode)}
	}
	return []string{}
}

type FacingLedgerLabelLengthRule struct {
	MaxLength int
}

var _ FacingLedgerRule = (*FacingLedgerLabelLengthRule)(nil)

func (f *FacingLedgerLabelLengthRule) Check(item *FacingLedger) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingLedgerRequiredLabelRule struct {
	Message string
}

var _ FacingLedgerRule = (*FacingLedgerRequiredLabelRule)(nil)

func (f *FacingLedgerRequiredLabelRule) Check(item *FacingLedger) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingLedgerQuantityRangeRule struct {
	Min int
	Max int
}

var _ FacingLedgerRule = (*FacingLedgerQuantityRangeRule)(nil)

func (f *FacingLedgerQuantityRangeRule) Check(item *FacingLedger) []string {
	value := item.Quantity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, f.Max))
	}
	return problems
}

// FacingLedgerValidator runs every rule of a facing ledger.
type FacingLedgerValidator struct {
	Rules []FacingLedgerRule
}

func (f *FacingLedgerValidator) Validate(item *FacingLedger) []string {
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

func (f *FacingLedgerValidator) RequireValid(item *FacingLedger) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingLedgerValidator) ValidateAll(items []*FacingLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingLedgerValidator() *FacingLedgerValidator {
	return &FacingLedgerValidator{
		Rules: []FacingLedgerRule{
			&FacingLedgerAllowedTaxCodeRule{Allowed: []string{"seasonal", "lenient"}},
			&FacingLedgerLabelLengthRule{MaxLength: 1000},
			&FacingLedgerRequiredLabelRule{Message: "facing ledger needs this field"},
			&FacingLedgerQuantityRangeRule{Min: 120, Max: 86400},
		},
	}
}

// FacingLedgerStore keeps facing ledgers by code.
type FacingLedgerStore interface {
	Find(code string) (*FacingLedger, bool)
	Save(item *FacingLedger)
	Remove(code string) bool
	List() []*FacingLedger
}

// MemoryFacingLedgerStore keeps records in memory, in the order they were first saved.
type MemoryFacingLedgerStore struct {
	Items map[string]*FacingLedger
	Order []string
}

var _ FacingLedgerStore = (*MemoryFacingLedgerStore)(nil)

func (m *MemoryFacingLedgerStore) Find(code string) (*FacingLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingLedgerStore) Save(item *FacingLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingLedgerStore) Remove(code string) bool {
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

func (m *MemoryFacingLedgerStore) List() []*FacingLedger {
	out := []*FacingLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingLedgerStore() FacingLedgerStore {
	return &MemoryFacingLedgerStore{Items: map[string]*FacingLedger{}, Order: []string{}}
}

// CachedFacingLedgerStore serves reads from a short-lived cache in front of another store.
type CachedFacingLedgerStore struct {
	Inner  FacingLedgerStore
	Cache  *cache.TTLCache[*FacingLedger]
	Hits   int
	Misses int
}

var _ FacingLedgerStore = (*CachedFacingLedgerStore)(nil)

func (c *CachedFacingLedgerStore) Find(code string) (*FacingLedger, bool) {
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

func (c *CachedFacingLedgerStore) Save(item *FacingLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingLedgerStore) List() []*FacingLedger {
	return c.Inner.List()
}

func NewCachedFacingLedgerStore(inner FacingLedgerStore, ttl int, clockValue clock.Clock) FacingLedgerStore {
	return &CachedFacingLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingLedgerQuery selects facing ledgers. Empty fields match all.
type FacingLedgerQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (f *FacingLedgerQuery) Matches(item *FacingLedger) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Quantity < f.MinQuantity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingLedgerQuery) Apply(items []*FacingLedger) []*FacingLedger {
	matched := collections.Filter(items, func(candidate *FacingLedger) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingLedgers(store FacingLedgerStore, query *FacingLedgerQuery) []*FacingLedger {
	return query.Apply(store.List())
}

// FacingLedgerView how screens and exports show a facing ledger.
type FacingLedgerView struct {
	Code         string
	Label        string
	QuantityText string
	TaxCode      string
	Approved     string
	StatusLabel  string
}

func ToFacingLedgerView(item *FacingLedger) *FacingLedgerView {
	return &FacingLedgerView{
		Code:         text.Truncate(item.Code, 80),
		Label:        text.Truncate(item.Label, 120),
		QuantityText: strconv.Itoa(item.Quantity),
		TaxCode:      item.TaxCode,
		Approved:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingLedgerViews(items []*FacingLedger) []*FacingLedgerView {
	views := []*FacingLedgerView{}
	for _, item := range items {
		views = append(views, ToFacingLedgerView(item))
	}
	return views
}

func SumFacingLedgerView(view *FacingLedgerView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// FacingLedgerReport totals of facing ledgers by label.
type FacingLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingLedgerReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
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

func BuildFacingLedgerReport(title string, items []*FacingLedger, clockValue clock.Clock) *FacingLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &FacingLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeFacingLedgerCode puts a facing ledger code in its canonical FL- form.
func NormalizeFacingLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FL-") {
		return clean
	}
	return fmt.Sprintf("FL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFacingLedger runs the default retry policy against a probe that succeeds late.
func ProbeFacingLedger() int {
	policy := retry.DefaultPolicy("facing-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
