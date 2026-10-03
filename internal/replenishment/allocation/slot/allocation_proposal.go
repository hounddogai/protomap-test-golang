package slot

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

// AllocationProposalStatus where a allocation proposal is in its life cycle.
type AllocationProposalStatus string

const (
	AllocationProposalStatusProposed  AllocationProposalStatus = "proposed"
	AllocationProposalStatusApproved  AllocationProposalStatus = "approved"
	AllocationProposalStatusRejected  AllocationProposalStatus = "rejected"
	AllocationProposalStatusWithdrawn AllocationProposalStatus = "withdrawn"
)

// AllocationProposal is a allocation proposal as the allocation team keeps it.
type AllocationProposal struct {
	Code        string
	Label       string
	TaxCode     string
	ExternalRef string
	Limit       int
	ShelfCode   string
	Minimum     float64
	Status      AllocationProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationProposal) IsTerminal() bool {
	switch a.Status {
	case AllocationProposalStatusWithdrawn:
		return true
	}
	return false
}

func (a *AllocationProposal) CanMoveTo(next AllocationProposalStatus) bool {
	switch a.Status {
	case AllocationProposalStatusProposed:
		return next == AllocationProposalStatusApproved || next == AllocationProposalStatusWithdrawn
	case AllocationProposalStatusApproved:
		switch next {
		case AllocationProposalStatusWithdrawn:
			return true
		}
		return false
	case AllocationProposalStatusRejected:
		switch next {
		case AllocationProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationProposal) MoveTo(next AllocationProposalStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation proposal %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationProposal) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AllocationProposal) ProjectedLoad() float64 {
	return math.Round((a.Minimum-float64(a.Limit))*100) / 100
}

func (a *AllocationProposal) Copy() *AllocationProposal {
	return &AllocationProposal{
		Code:        a.Code,
		Label:       a.Label,
		TaxCode:     a.TaxCode,
		ExternalRef: a.ExternalRef,
		Limit:       a.Limit,
		ShelfCode:   a.ShelfCode,
		Minimum:     a.Minimum,
		Status:      a.Status,
	}
}

func (a *AllocationProposal) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationProposal starts a allocation proposal in status proposed.
func NewAllocationProposal(code string, label string) *AllocationProposal {
	return &AllocationProposal{
		Code:        code,
		Label:       label,
		TaxCode:     "",
		ExternalRef: "",
		Limit:       0,
		ShelfCode:   "",
		Minimum:     0.0,
		Status:      AllocationProposalStatusProposed,
	}
}

// AllocationProposalRule is a rule a allocation proposal must pass. Check returns its problems, or none.
type AllocationProposalRule interface {
	Check(item *AllocationProposal) []string
}

type AllocationProposalRequiredCodeRule struct {
	Message string
}

var _ AllocationProposalRule = (*AllocationProposalRequiredCodeRule)(nil)

func (a *AllocationProposalRequiredCodeRule) Check(item *AllocationProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationProposalTaxCodeLengthRule struct {
	MaxLength int
}

var _ AllocationProposalRule = (*AllocationProposalTaxCodeLengthRule)(nil)

func (a *AllocationProposalTaxCodeLengthRule) Check(item *AllocationProposal) []string {
	size := len(item.TaxCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationProposalRequiredExternalRefRule struct {
	Message string
}

var _ AllocationProposalRule = (*AllocationProposalRequiredExternalRefRule)(nil)

func (a *AllocationProposalRequiredExternalRefRule) Check(item *AllocationProposal) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationProposalExternalRefLengthRule struct {
	MaxLength int
}

var _ AllocationProposalRule = (*AllocationProposalExternalRefLengthRule)(nil)

func (a *AllocationProposalExternalRefLengthRule) Check(item *AllocationProposal) []string {
	size := len(item.ExternalRef)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationProposalValidator runs every rule of a allocation proposal.
type AllocationProposalValidator struct {
	Rules []AllocationProposalRule
}

func (a *AllocationProposalValidator) Validate(item *AllocationProposal) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationProposalValidator) RequireValid(item *AllocationProposal) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationProposalValidator) ValidateAll(items []*AllocationProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationProposalValidator() *AllocationProposalValidator {
	return &AllocationProposalValidator{
		Rules: []AllocationProposalRule{
			&AllocationProposalRequiredCodeRule{Message: "allocation proposal needs this field"},
			&AllocationProposalTaxCodeLengthRule{MaxLength: 255},
			&AllocationProposalRequiredExternalRefRule{Message: "allocation proposal needs this field"},
			&AllocationProposalExternalRefLengthRule{MaxLength: 86400},
		},
	}
}

// AllocationProposalStore keeps allocation proposals by code.
type AllocationProposalStore interface {
	Find(code string) (*AllocationProposal, bool)
	Save(item *AllocationProposal)
	Remove(code string) bool
	List() []*AllocationProposal
}

// MemoryAllocationProposalStore keeps records in memory, in the order they were first saved.
type MemoryAllocationProposalStore struct {
	Items map[string]*AllocationProposal
	Order []string
}

var _ AllocationProposalStore = (*MemoryAllocationProposalStore)(nil)

func (m *MemoryAllocationProposalStore) Find(code string) (*AllocationProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationProposalStore) Save(item *AllocationProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationProposalStore) Remove(code string) bool {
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

func (m *MemoryAllocationProposalStore) List() []*AllocationProposal {
	out := []*AllocationProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationProposalStore() AllocationProposalStore {
	return &MemoryAllocationProposalStore{Items: map[string]*AllocationProposal{}, Order: []string{}}
}

// CachedAllocationProposalStore serves reads from a short-lived cache in front of another store.
type CachedAllocationProposalStore struct {
	Inner  AllocationProposalStore
	Cache  *cache.TTLCache[*AllocationProposal]
	Hits   int
	Misses int
}

var _ AllocationProposalStore = (*CachedAllocationProposalStore)(nil)

func (c *CachedAllocationProposalStore) Find(code string) (*AllocationProposal, bool) {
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

func (c *CachedAllocationProposalStore) Save(item *AllocationProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationProposalStore) List() []*AllocationProposal {
	return c.Inner.List()
}

func NewCachedAllocationProposalStore(inner AllocationProposalStore, ttl int, clockValue clock.Clock) AllocationProposalStore {
	return &CachedAllocationProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationProposalQuery selects allocation proposals. Empty fields match all.
type AllocationProposalQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (a *AllocationProposalQuery) Matches(item *AllocationProposal) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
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

func (a *AllocationProposalQuery) Apply(items []*AllocationProposal) []*AllocationProposal {
	matched := collections.Filter(items, func(candidate *AllocationProposal) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationProposals(store AllocationProposalStore, query *AllocationProposalQuery) []*AllocationProposal {
	return query.Apply(store.List())
}

// AllocationProposalView how screens and exports show a allocation proposal.
type AllocationProposalView struct {
	CodeText        string
	Label           string
	TaxCode         string
	ExternalRefText string
	Limit           string
	ShelfCode       string
	Minimum         string
	StatusLabel     string
}

func ToAllocationProposalView(item *AllocationProposal) *AllocationProposalView {
	return &AllocationProposalView{
		CodeText:        item.Code,
		Label:           item.Label,
		TaxCode:         item.TaxCode,
		ExternalRefText: item.ExternalRef,
		Limit:           strconv.Itoa(item.Limit),
		ShelfCode:       item.ShelfCode,
		Minimum:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationProposalViews(items []*AllocationProposal) []*AllocationProposalView {
	views := []*AllocationProposalView{}
	for _, item := range items {
		views = append(views, ToAllocationProposalView(item))
	}
	return views
}

func SumAllocationProposalView(view *AllocationProposalView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedLimit) + parsedMinimum, nil
}

// AllocationProposalReport totals of allocation proposals by label.
type AllocationProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationProposalReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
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

func BuildAllocationProposalReport(title string, items []*AllocationProposal, clockValue clock.Clock) *AllocationProposalReport {
	groups := collections.GroupBy(items, func(entry *AllocationProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AllocationProposal) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &AllocationProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AllocationProposalDesk moves allocation proposals through their life cycle and keeps a journal of what it
// did.
type AllocationProposalDesk struct {
	Store     AllocationProposalStore
	Validator *AllocationProposalValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AllocationProposalDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationProposalDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation proposal %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AllocationProposalDesk) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation proposal %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AllocationProposalDesk) Audit(cutoff int) int {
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

func NewAllocationProposalDesk(store AllocationProposalStore, clockValue clock.Clock) *AllocationProposalDesk {
	return &AllocationProposalDesk{
		Store:     store,
		Validator: DefaultAllocationProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AllocationProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAllocationProposalCode puts a allocation proposal code in its canonical AP- form.
func NormalizeAllocationProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AP-") {
		return clean
	}
	return fmt.Sprintf("AP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAllocationProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
