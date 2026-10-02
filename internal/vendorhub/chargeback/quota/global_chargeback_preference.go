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

// GlobalChargebackPreferenceStatus where a global chargeback preference is in its life cycle.
type GlobalChargebackPreferenceStatus string

const (
	GlobalChargebackPreferenceStatusProposed  GlobalChargebackPreferenceStatus = "proposed"
	GlobalChargebackPreferenceStatusApproved  GlobalChargebackPreferenceStatus = "approved"
	GlobalChargebackPreferenceStatusRejected  GlobalChargebackPreferenceStatus = "rejected"
	GlobalChargebackPreferenceStatusWithdrawn GlobalChargebackPreferenceStatus = "withdrawn"
)

// GlobalChargebackPreference is the record of a global chargeback preference and its current status.
type GlobalChargebackPreference struct {
	Code        string
	Name        string
	Limit       int
	Description string
	VendorID    string
	Priority    int
	UnitPrice   float64
	Quantity    int
	Status      GlobalChargebackPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalChargebackPreference) IsTerminal() bool {
	switch g.Status {
	case GlobalChargebackPreferenceStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalChargebackPreference) CanMoveTo(next GlobalChargebackPreferenceStatus) bool {
	switch g.Status {
	case GlobalChargebackPreferenceStatusProposed:
		switch next {
		case GlobalChargebackPreferenceStatusWithdrawn:
			return true
		}
		return false
	case GlobalChargebackPreferenceStatusApproved:
		return next == GlobalChargebackPreferenceStatusRejected || next == GlobalChargebackPreferenceStatusWithdrawn
	case GlobalChargebackPreferenceStatusRejected:
		switch next {
		case GlobalChargebackPreferenceStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalChargebackPreference) MoveTo(next GlobalChargebackPreferenceStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global chargeback preference %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalChargebackPreference) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Name)
}

func (g *GlobalChargebackPreference) WeightedVolume() float64 {
	return math.Round((float64(g.Quantity)+g.UnitPrice)*100) / 100
}

func (g *GlobalChargebackPreference) Copy() *GlobalChargebackPreference {
	return &GlobalChargebackPreference{
		Code:        g.Code,
		Name:        g.Name,
		Limit:       g.Limit,
		Description: g.Description,
		VendorID:    g.VendorID,
		Priority:    g.Priority,
		UnitPrice:   g.UnitPrice,
		Quantity:    g.Quantity,
		Status:      g.Status,
	}
}

func (g *GlobalChargebackPreference) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalChargebackPreference starts a global chargeback preference in status proposed.
func NewGlobalChargebackPreference(code string, name string) *GlobalChargebackPreference {
	return &GlobalChargebackPreference{
		Code:        code,
		Name:        name,
		Limit:       0,
		Description: "",
		VendorID:    "",
		Priority:    0,
		UnitPrice:   0.0,
		Quantity:    0,
		Status:      GlobalChargebackPreferenceStatusProposed,
	}
}

// GlobalChargebackPreferenceRule is a rule a global chargeback preference must pass. Check returns its
// problems, or none.
type GlobalChargebackPreferenceRule interface {
	Check(item *GlobalChargebackPreference) []string
}

type GlobalChargebackPreferenceRequiredNameRule struct {
	Message string
}

var _ GlobalChargebackPreferenceRule = (*GlobalChargebackPreferenceRequiredNameRule)(nil)

func (g *GlobalChargebackPreferenceRequiredNameRule) Check(item *GlobalChargebackPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalChargebackPreferenceDescriptionLengthRule struct {
	MaxLength int
}

var _ GlobalChargebackPreferenceRule = (*GlobalChargebackPreferenceDescriptionLengthRule)(nil)

func (g *GlobalChargebackPreferenceDescriptionLengthRule) Check(item *GlobalChargebackPreference) []string {
	size := len(item.Description)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalChargebackPreferenceNameLengthRule struct {
	MaxLength int
}

var _ GlobalChargebackPreferenceRule = (*GlobalChargebackPreferenceNameLengthRule)(nil)

func (g *GlobalChargebackPreferenceNameLengthRule) Check(item *GlobalChargebackPreference) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalChargebackPreferenceValidator runs every rule of a global chargeback preference.
type GlobalChargebackPreferenceValidator struct {
	Rules []GlobalChargebackPreferenceRule
}

func (g *GlobalChargebackPreferenceValidator) Validate(item *GlobalChargebackPreference) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalChargebackPreferenceValidator) RequireValid(item *GlobalChargebackPreference) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalChargebackPreferenceValidator) ValidateAll(items []*GlobalChargebackPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalChargebackPreferenceValidator() *GlobalChargebackPreferenceValidator {
	return &GlobalChargebackPreferenceValidator{
		Rules: []GlobalChargebackPreferenceRule{
			&GlobalChargebackPreferenceRequiredNameRule{Message: "global chargeback preference needs a value"},
			&GlobalChargebackPreferenceDescriptionLengthRule{MaxLength: 86400},
			&GlobalChargebackPreferenceNameLengthRule{MaxLength: 32},
		},
	}
}

// GlobalChargebackPreferenceStore keeps global chargeback preferences by code.
type GlobalChargebackPreferenceStore interface {
	Find(code string) (*GlobalChargebackPreference, bool)
	Save(item *GlobalChargebackPreference)
	Remove(code string) bool
	List() []*GlobalChargebackPreference
}

// MemoryGlobalChargebackPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryGlobalChargebackPreferenceStore struct {
	Items map[string]*GlobalChargebackPreference
	Order []string
}

var _ GlobalChargebackPreferenceStore = (*MemoryGlobalChargebackPreferenceStore)(nil)

func (m *MemoryGlobalChargebackPreferenceStore) Find(code string) (*GlobalChargebackPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalChargebackPreferenceStore) Save(item *GlobalChargebackPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalChargebackPreferenceStore) Remove(code string) bool {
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

func (m *MemoryGlobalChargebackPreferenceStore) List() []*GlobalChargebackPreference {
	out := []*GlobalChargebackPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalChargebackPreferenceStore() GlobalChargebackPreferenceStore {
	return &MemoryGlobalChargebackPreferenceStore{
		Items: map[string]*GlobalChargebackPreference{},
		Order: []string{},
	}
}

// CachedGlobalChargebackPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedGlobalChargebackPreferenceStore struct {
	Inner  GlobalChargebackPreferenceStore
	Cache  *cache.TTLCache[*GlobalChargebackPreference]
	Hits   int
	Misses int
}

var _ GlobalChargebackPreferenceStore = (*CachedGlobalChargebackPreferenceStore)(nil)

func (c *CachedGlobalChargebackPreferenceStore) Find(code string) (*GlobalChargebackPreference, bool) {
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

func (c *CachedGlobalChargebackPreferenceStore) Save(item *GlobalChargebackPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalChargebackPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalChargebackPreferenceStore) List() []*GlobalChargebackPreference {
	return c.Inner.List()
}

func NewCachedGlobalChargebackPreferenceStore(inner GlobalChargebackPreferenceStore, ttl int, clockValue clock.Clock) GlobalChargebackPreferenceStore {
	return &CachedGlobalChargebackPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalChargebackPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalChargebackPreferenceQuery selects global chargeback preferences. Empty fields match all.
type GlobalChargebackPreferenceQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (g *GlobalChargebackPreferenceQuery) Matches(item *GlobalChargebackPreference) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Quantity < g.MinQuantity {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalChargebackPreferenceQuery) Apply(items []*GlobalChargebackPreference) []*GlobalChargebackPreference {
	matched := collections.Filter(items, func(candidate *GlobalChargebackPreference) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalChargebackPreferences(store GlobalChargebackPreferenceStore, query *GlobalChargebackPreferenceQuery) []*GlobalChargebackPreference {
	return query.Apply(store.List())
}

// GlobalChargebackPreferenceView how screens and exports show a global chargeback preference.
type GlobalChargebackPreferenceView struct {
	Code            string
	Name            string
	Limit           string
	DescriptionText string
	VendorID        string
	Priority        string
	UnitPrice       string
	Quantity        string
	StatusLabel     string
}

func ToGlobalChargebackPreferenceView(item *GlobalChargebackPreference) *GlobalChargebackPreferenceView {
	return &GlobalChargebackPreferenceView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 40),
		Limit:           strconv.Itoa(item.Limit),
		DescriptionText: item.Description,
		VendorID:        item.VendorID,
		Priority:        strconv.Itoa(item.Priority),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Quantity:        strconv.Itoa(item.Quantity),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalChargebackPreferenceViews(items []*GlobalChargebackPreference) []*GlobalChargebackPreferenceView {
	views := []*GlobalChargebackPreferenceView{}
	for _, item := range items {
		views = append(views, ToGlobalChargebackPreferenceView(item))
	}
	return views
}

func SumGlobalChargebackPreferenceView(view *GlobalChargebackPreferenceView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedLimit) + float64(parsedPriority) + parsedUnitPrice, nil
}

// GlobalChargebackPreferenceReport totals of global chargeback preferences by name.
type GlobalChargebackPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalChargebackPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalChargebackPreferenceReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalChargebackPreferenceReport(title string, items []*GlobalChargebackPreference, clockValue clock.Clock) *GlobalChargebackPreferenceReport {
	groups := collections.GroupBy(items, func(entry *GlobalChargebackPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalChargebackPreference) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalChargebackPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalChargebackPreferenceWorkflow moves global chargeback preferences through their life cycle and keeps a
// journal of what it did.
type GlobalChargebackPreferenceWorkflow struct {
	Store     GlobalChargebackPreferenceStore
	Validator *GlobalChargebackPreferenceValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalChargebackPreferenceWorkflow) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalChargebackPreferenceWorkflow) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global chargeback preference %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalChargebackPreferenceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (g *GlobalChargebackPreferenceWorkflow) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global chargeback preference %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalChargebackPreferenceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (g *GlobalChargebackPreferenceWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalChargebackPreferenceWorkflow(store GlobalChargebackPreferenceStore, clockValue clock.Clock) *GlobalChargebackPreferenceWorkflow {
	return &GlobalChargebackPreferenceWorkflow{
		Store:     store,
		Validator: DefaultGlobalChargebackPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeGlobalChargebackPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalChargebackPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeGlobalChargebackPreference runs the default retry policy against a probe that succeeds late.
func ProbeGlobalChargebackPreference() int {
	policy := retry.DefaultPolicy("global-chargeback-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// GlobalChargebackPreferenceBudgetFit counts how many amounts fit in a budget of 43240.0, in order.
func GlobalChargebackPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43240.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
