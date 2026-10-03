package bundle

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

// RegionalMarkdownProposalStatus where a regional markdown proposal is in its life cycle.
type RegionalMarkdownProposalStatus string

const (
	RegionalMarkdownProposalStatusCreated   RegionalMarkdownProposalStatus = "created"
	RegionalMarkdownProposalStatusValidated RegionalMarkdownProposalStatus = "validated"
	RegionalMarkdownProposalStatusPublished RegionalMarkdownProposalStatus = "published"
	RegionalMarkdownProposalStatusRetired   RegionalMarkdownProposalStatus = "retired"
)

// RegionalMarkdownProposal is a regional markdown proposal as the markdown team keeps it.
type RegionalMarkdownProposal struct {
	Code         string
	Title        string
	Approved     bool
	Limit        int
	DiscountRate float64
	Attributes   map[string]string
	Source       string
	Status       RegionalMarkdownProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalMarkdownProposal) IsTerminal() bool {
	switch r.Status {
	case RegionalMarkdownProposalStatusRetired:
		return true
	}
	return false
}

func (r *RegionalMarkdownProposal) CanMoveTo(next RegionalMarkdownProposalStatus) bool {
	switch r.Status {
	case RegionalMarkdownProposalStatusCreated:
		return next == RegionalMarkdownProposalStatusValidated
	case RegionalMarkdownProposalStatusValidated:
		switch next {
		case RegionalMarkdownProposalStatusPublished, RegionalMarkdownProposalStatusRetired:
			return true
		}
		return false
	case RegionalMarkdownProposalStatusPublished:
		switch next {
		case RegionalMarkdownProposalStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalMarkdownProposal) MoveTo(next RegionalMarkdownProposalStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional markdown proposal %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalMarkdownProposal) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RegionalMarkdownProposal) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalMarkdownProposal) NetExposure() float64 {
	return math.Round(float64(r.Limit)*r.DiscountRate*100) / 100
}

func (r *RegionalMarkdownProposal) Copy() *RegionalMarkdownProposal {
	return &RegionalMarkdownProposal{
		Code:         r.Code,
		Title:        r.Title,
		Approved:     r.Approved,
		Limit:        r.Limit,
		DiscountRate: r.DiscountRate,
		Attributes:   r.Attributes,
		Source:       r.Source,
		Status:       r.Status,
	}
}

func (r *RegionalMarkdownProposal) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRegionalMarkdownProposal starts a regional markdown proposal in status created.
func NewRegionalMarkdownProposal(code string, title string) *RegionalMarkdownProposal {
	return &RegionalMarkdownProposal{
		Code:         code,
		Title:        title,
		Approved:     false,
		Limit:        0,
		DiscountRate: 0.0,
		Attributes:   map[string]string{},
		Source:       "",
		Status:       RegionalMarkdownProposalStatusCreated,
	}
}

// RegionalMarkdownProposalRule is a rule a regional markdown proposal must pass. Check returns its problems,
// or none.
type RegionalMarkdownProposalRule interface {
	Check(item *RegionalMarkdownProposal) []string
}

type RegionalMarkdownProposalApprovedGuardRule struct {
	Limit int
}

var _ RegionalMarkdownProposalRule = (*RegionalMarkdownProposalApprovedGuardRule)(nil)

func (r *RegionalMarkdownProposalApprovedGuardRule) Check(item *RegionalMarkdownProposal) []string {
	if item.Approved && item.Limit > r.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while approved", item.Limit, r.Limit)}
	}
	return []string{}
}

type RegionalMarkdownProposalDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalMarkdownProposalRule = (*RegionalMarkdownProposalDiscountRateRangeRule)(nil)

func (r *RegionalMarkdownProposalDiscountRateRangeRule) Check(item *RegionalMarkdownProposal) []string {
	value := item.DiscountRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalMarkdownProposalLimitRangeRule struct {
	Min int
	Max int
}

var _ RegionalMarkdownProposalRule = (*RegionalMarkdownProposalLimitRangeRule)(nil)

func (r *RegionalMarkdownProposalLimitRangeRule) Check(item *RegionalMarkdownProposal) []string {
	value := item.Limit
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalMarkdownProposalValidator runs every rule of a regional markdown proposal.
type RegionalMarkdownProposalValidator struct {
	Rules []RegionalMarkdownProposalRule
}

func (r *RegionalMarkdownProposalValidator) Validate(item *RegionalMarkdownProposal) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalMarkdownProposalValidator) RequireValid(item *RegionalMarkdownProposal) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalMarkdownProposalValidator) ValidateAll(items []*RegionalMarkdownProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalMarkdownProposalValidator() *RegionalMarkdownProposalValidator {
	return &RegionalMarkdownProposalValidator{
		Rules: []RegionalMarkdownProposalRule{
			&RegionalMarkdownProposalApprovedGuardRule{Limit: 3600},
			&RegionalMarkdownProposalDiscountRateRangeRule{Min: 7.4, Max: 4012.4},
			&RegionalMarkdownProposalLimitRangeRule{Min: 64, Max: 255},
		},
	}
}

// RegionalMarkdownProposalStore keeps regional markdown proposals by code.
type RegionalMarkdownProposalStore interface {
	Find(code string) (*RegionalMarkdownProposal, bool)
	Save(item *RegionalMarkdownProposal)
	Remove(code string) bool
	List() []*RegionalMarkdownProposal
}

// MemoryRegionalMarkdownProposalStore keeps records in memory, in the order they were first saved.
type MemoryRegionalMarkdownProposalStore struct {
	Items map[string]*RegionalMarkdownProposal
	Order []string
}

var _ RegionalMarkdownProposalStore = (*MemoryRegionalMarkdownProposalStore)(nil)

func (m *MemoryRegionalMarkdownProposalStore) Find(code string) (*RegionalMarkdownProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalMarkdownProposalStore) Save(item *RegionalMarkdownProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalMarkdownProposalStore) Remove(code string) bool {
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

func (m *MemoryRegionalMarkdownProposalStore) List() []*RegionalMarkdownProposal {
	out := []*RegionalMarkdownProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalMarkdownProposalStore() RegionalMarkdownProposalStore {
	return &MemoryRegionalMarkdownProposalStore{
		Items: map[string]*RegionalMarkdownProposal{},
		Order: []string{},
	}
}

// CachedRegionalMarkdownProposalStore serves reads from a short-lived cache in front of another store.
type CachedRegionalMarkdownProposalStore struct {
	Inner  RegionalMarkdownProposalStore
	Cache  *cache.TTLCache[*RegionalMarkdownProposal]
	Hits   int
	Misses int
}

var _ RegionalMarkdownProposalStore = (*CachedRegionalMarkdownProposalStore)(nil)

func (c *CachedRegionalMarkdownProposalStore) Find(code string) (*RegionalMarkdownProposal, bool) {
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

func (c *CachedRegionalMarkdownProposalStore) Save(item *RegionalMarkdownProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalMarkdownProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalMarkdownProposalStore) List() []*RegionalMarkdownProposal {
	return c.Inner.List()
}

func NewCachedRegionalMarkdownProposalStore(inner RegionalMarkdownProposalStore, ttl int, clockValue clock.Clock) RegionalMarkdownProposalStore {
	return &CachedRegionalMarkdownProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalMarkdownProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalMarkdownProposalQuery selects regional markdown proposals. Empty fields match all.
type RegionalMarkdownProposalQuery struct {
	Source   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (r *RegionalMarkdownProposalQuery) Matches(item *RegionalMarkdownProposal) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Limit < r.MinLimit {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalMarkdownProposalQuery) Apply(items []*RegionalMarkdownProposal) []*RegionalMarkdownProposal {
	matched := collections.Filter(items, func(candidate *RegionalMarkdownProposal) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalMarkdownProposals(store RegionalMarkdownProposalStore, query *RegionalMarkdownProposalQuery) []*RegionalMarkdownProposal {
	return query.Apply(store.List())
}

// RegionalMarkdownProposalReport totals of regional markdown proposals by source.
type RegionalMarkdownProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalMarkdownProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalMarkdownProposalReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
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

func BuildRegionalMarkdownProposalReport(title string, items []*RegionalMarkdownProposal, clockValue clock.Clock) *RegionalMarkdownProposalReport {
	groups := collections.GroupBy(items, func(entry *RegionalMarkdownProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalMarkdownProposal) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalMarkdownProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalMarkdownProposalCoordinator moves regional markdown proposals through their life cycle and keeps a
// journal of what it did.
type RegionalMarkdownProposalCoordinator struct {
	Store     RegionalMarkdownProposalStore
	Validator *RegionalMarkdownProposalValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalMarkdownProposalCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalMarkdownProposalCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional markdown proposal %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalMarkdownProposalStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RegionalMarkdownProposalCoordinator) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional markdown proposal %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalMarkdownProposalStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RegionalMarkdownProposalCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRegionalMarkdownProposalCoordinator(store RegionalMarkdownProposalStore, clockValue clock.Clock) *RegionalMarkdownProposalCoordinator {
	return &RegionalMarkdownProposalCoordinator{
		Store:     store,
		Validator: DefaultRegionalMarkdownProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRegionalMarkdownProposal names the band a regional markdown proposal score falls in.
func ClassifyRegionalMarkdownProposal(score float64) string {
	if score < 39.3 {
		return "high"
	}
	if score < 63.7 {
		return "minimal"
	}
	return "watch"
}

func RegionalMarkdownProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeRegionalMarkdownProposal runs the default retry policy against a probe that succeeds late.
func ProbeRegionalMarkdownProposal() int {
	policy := retry.DefaultPolicy("regional-markdown-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RegionalMarkdownProposalBudgetFit counts how many amounts fit in a budget of 80896.0, in order.
func RegionalMarkdownProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80896.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
