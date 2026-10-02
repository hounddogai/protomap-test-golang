package digest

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

// JournalClaimStatus where a journal claim is in its life cycle.
type JournalClaimStatus string

const (
	JournalClaimStatusCreated   JournalClaimStatus = "created"
	JournalClaimStatusValidated JournalClaimStatus = "validated"
	JournalClaimStatusPublished JournalClaimStatus = "published"
	JournalClaimStatusRetired   JournalClaimStatus = "retired"
)

// JournalClaim is a journal claim. Its code is unique within a tenant.
type JournalClaim struct {
	Code         string
	Title        string
	Description  string
	Region       string
	StoreID      string
	Active       bool
	LeadTimeDays int
	Status       JournalClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalClaim) IsTerminal() bool {
	switch j.Status {
	case JournalClaimStatusRetired:
		return true
	}
	return false
}

func (j *JournalClaim) CanMoveTo(next JournalClaimStatus) bool {
	switch j.Status {
	case JournalClaimStatusCreated:
		switch next {
		case JournalClaimStatusPublished, JournalClaimStatusRetired:
			return true
		}
		return false
	case JournalClaimStatusValidated:
		switch next {
		case JournalClaimStatusPublished, JournalClaimStatusRetired:
			return true
		}
		return false
	case JournalClaimStatusPublished:
		switch next {
		case JournalClaimStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (j *JournalClaim) MoveTo(next JournalClaimStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal claim %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalClaim) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Title)
}

func (j *JournalClaim) MeasuredValue() float64 {
	return float64(j.LeadTimeDays)
}

func (j *JournalClaim) Copy() *JournalClaim {
	return &JournalClaim{
		Code:         j.Code,
		Title:        j.Title,
		Description:  j.Description,
		Region:       j.Region,
		StoreID:      j.StoreID,
		Active:       j.Active,
		LeadTimeDays: j.LeadTimeDays,
		Status:       j.Status,
	}
}

func (j *JournalClaim) GroupKey() string {
	return text.Normalize(j.Region)
}

// NewJournalClaim starts a journal claim in status created.
func NewJournalClaim(code string, title string) *JournalClaim {
	return &JournalClaim{
		Code:         code,
		Title:        title,
		Description:  "",
		Region:       "",
		StoreID:      "",
		Active:       false,
		LeadTimeDays: 0,
		Status:       JournalClaimStatusCreated,
	}
}

// JournalClaimRule is a rule a journal claim must pass. Check returns its problems, or none.
type JournalClaimRule interface {
	Check(item *JournalClaim) []string
}

type JournalClaimRequiredTitleRule struct {
	Message string
}

var _ JournalClaimRule = (*JournalClaimRequiredTitleRule)(nil)

func (j *JournalClaimRequiredTitleRule) Check(item *JournalClaim) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalClaimAllowedDescriptionRule struct {
	Allowed []string
}

var _ JournalClaimRule = (*JournalClaimAllowedDescriptionRule)(nil)

func (j *JournalClaimAllowedDescriptionRule) Check(item *JournalClaim) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is expired", item.Description)}
	}
	return []string{}
}

type JournalClaimRequiredDescriptionRule struct {
	Message string
}

var _ JournalClaimRule = (*JournalClaimRequiredDescriptionRule)(nil)

func (j *JournalClaimRequiredDescriptionRule) Check(item *JournalClaim) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalClaimValidator runs every rule of a journal claim.
type JournalClaimValidator struct {
	Rules []JournalClaimRule
}

func (j *JournalClaimValidator) Validate(item *JournalClaim) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalClaimValidator) RequireValid(item *JournalClaim) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalClaimValidator) ValidateAll(items []*JournalClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalClaimValidator() *JournalClaimValidator {
	return &JournalClaimValidator{
		Rules: []JournalClaimRule{
			&JournalClaimRequiredTitleRule{Message: "journal claim needs an entry"},
			&JournalClaimAllowedDescriptionRule{Allowed: []string{"pending"}},
			&JournalClaimRequiredDescriptionRule{Message: "journal claim needs a value"},
		},
	}
}

// JournalClaimStore keeps journal claims by code.
type JournalClaimStore interface {
	Find(code string) (*JournalClaim, bool)
	Save(item *JournalClaim)
	Remove(code string) bool
	List() []*JournalClaim
}

// MemoryJournalClaimStore keeps records in memory, in the order they were first saved.
type MemoryJournalClaimStore struct {
	Items map[string]*JournalClaim
	Order []string
}

var _ JournalClaimStore = (*MemoryJournalClaimStore)(nil)

func (m *MemoryJournalClaimStore) Find(code string) (*JournalClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalClaimStore) Save(item *JournalClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalClaimStore) Remove(code string) bool {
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

func (m *MemoryJournalClaimStore) List() []*JournalClaim {
	out := []*JournalClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalClaimStore() JournalClaimStore {
	return &MemoryJournalClaimStore{Items: map[string]*JournalClaim{}, Order: []string{}}
}

// CachedJournalClaimStore serves reads from a short-lived cache in front of another store.
type CachedJournalClaimStore struct {
	Inner  JournalClaimStore
	Cache  *cache.TTLCache[*JournalClaim]
	Hits   int
	Misses int
}

var _ JournalClaimStore = (*CachedJournalClaimStore)(nil)

func (c *CachedJournalClaimStore) Find(code string) (*JournalClaim, bool) {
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

func (c *CachedJournalClaimStore) Save(item *JournalClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalClaimStore) List() []*JournalClaim {
	return c.Inner.List()
}

func NewCachedJournalClaimStore(inner JournalClaimStore, ttl int, clockValue clock.Clock) JournalClaimStore {
	return &CachedJournalClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalClaimQuery selects journal claims. Empty fields match all.
type JournalClaimQuery struct {
	Region          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (j *JournalClaimQuery) Matches(item *JournalClaim) bool {
	if j.Region != "" && text.Normalize(item.Region) != text.Normalize(j.Region) {
		return false
	}
	if item.LeadTimeDays < j.MinLeadTimeDays {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalClaimQuery) Apply(items []*JournalClaim) []*JournalClaim {
	matched := collections.Filter(items, func(candidate *JournalClaim) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalClaims(store JournalClaimStore, query *JournalClaimQuery) []*JournalClaim {
	return query.Apply(store.List())
}

// JournalClaimView how screens and exports show a journal claim.
type JournalClaimView struct {
	CodeText     string
	Title        string
	Description  string
	RegionText   string
	StoreID      string
	ActiveText   string
	LeadTimeDays string
	StatusLabel  string
}

func ToJournalClaimView(item *JournalClaim) *JournalClaimView {
	return &JournalClaimView{
		CodeText:     item.Code,
		Title:        item.Title,
		Description:  item.Description,
		RegionText:   item.Region,
		StoreID:      item.StoreID,
		ActiveText:   fmt.Sprintf("%v", item.Active),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalClaimViews(items []*JournalClaim) []*JournalClaimView {
	views := []*JournalClaimView{}
	for _, item := range items {
		views = append(views, ToJournalClaimView(item))
	}
	return views
}

func SumJournalClaimView(view *JournalClaimView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// JournalClaimReport totals of journal claims by region.
type JournalClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalClaimReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalClaimReport(title string, items []*JournalClaim, clockValue clock.Clock) *JournalClaimReport {
	groups := collections.GroupBy(items, func(entry *JournalClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalClaim) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func JournalClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// JournalClaimBudgetFit counts how many amounts fit in a budget of 52748.0, in order.
func JournalClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52748.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeJournalClaimCode puts a journal claim code in its canonical JC- form.
func NormalizeJournalClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JC-") {
		return clean
	}
	return fmt.Sprintf("JC-%v", strings.ReplaceAll(clean, " ", "-"))
}
