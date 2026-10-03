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

// AppointmentMilestoneStatus where a appointment milestone is in its life cycle.
type AppointmentMilestoneStatus string

const (
	AppointmentMilestoneStatusRequested AppointmentMilestoneStatus = "requested"
	AppointmentMilestoneStatusGranted   AppointmentMilestoneStatus = "granted"
	AppointmentMilestoneStatusRevoked   AppointmentMilestoneStatus = "revoked"
	AppointmentMilestoneStatusExpired   AppointmentMilestoneStatus = "expired"
)

// AppointmentMilestone is a appointment milestone. Its code is unique within a tenant.
type AppointmentMilestone struct {
	Code      string
	Title     string
	Discount  float64
	ListPrice float64
	Archived  bool
	Channel   string
	OwnerID   string
	Status    AppointmentMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentMilestone) IsTerminal() bool {
	switch a.Status {
	case AppointmentMilestoneStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentMilestone) CanMoveTo(next AppointmentMilestoneStatus) bool {
	switch a.Status {
	case AppointmentMilestoneStatusRequested:
		switch next {
		case AppointmentMilestoneStatusExpired:
			return true
		}
		return false
	case AppointmentMilestoneStatusGranted:
		switch next {
		case AppointmentMilestoneStatusRevoked:
			return true
		}
		return false
	case AppointmentMilestoneStatusRevoked:
		return next == AppointmentMilestoneStatusExpired
	}
	return false
}

func (a *AppointmentMilestone) MoveTo(next AppointmentMilestoneStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment milestone %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentMilestone) Label() string {
	return fmt.Sprintf("%v %v", "appointment milestone", a.Code)
}

func (a *AppointmentMilestone) ProjectedTotal() float64 {
	return math.Round((a.ListPrice+a.Discount)*100) / 100
}

func (a *AppointmentMilestone) Copy() *AppointmentMilestone {
	return &AppointmentMilestone{
		Code:      a.Code,
		Title:     a.Title,
		Discount:  a.Discount,
		ListPrice: a.ListPrice,
		Archived:  a.Archived,
		Channel:   a.Channel,
		OwnerID:   a.OwnerID,
		Status:    a.Status,
	}
}

func (a *AppointmentMilestone) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAppointmentMilestone starts a appointment milestone in status requested.
func NewAppointmentMilestone(code string, title string) *AppointmentMilestone {
	return &AppointmentMilestone{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		ListPrice: 0.0,
		Archived:  false,
		Channel:   "",
		OwnerID:   "",
		Status:    AppointmentMilestoneStatusRequested,
	}
}

// AppointmentMilestoneRule is a rule a appointment milestone must pass. Check returns its problems, or none.
type AppointmentMilestoneRule interface {
	Check(item *AppointmentMilestone) []string
}

type AppointmentMilestoneRequiredCodeRule struct {
	Message string
}

var _ AppointmentMilestoneRule = (*AppointmentMilestoneRequiredCodeRule)(nil)

func (a *AppointmentMilestoneRequiredCodeRule) Check(item *AppointmentMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentMilestoneDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentMilestoneRule = (*AppointmentMilestoneDiscountRangeRule)(nil)

func (a *AppointmentMilestoneDiscountRangeRule) Check(item *AppointmentMilestone) []string {
	value := item.Discount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentMilestoneOwnerIDLengthRule struct {
	MaxLength int
}

var _ AppointmentMilestoneRule = (*AppointmentMilestoneOwnerIDLengthRule)(nil)

func (a *AppointmentMilestoneOwnerIDLengthRule) Check(item *AppointmentMilestone) []string {
	size := len(item.OwnerID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentMilestoneValidator runs every rule of a appointment milestone.
type AppointmentMilestoneValidator struct {
	Rules []AppointmentMilestoneRule
}

func (a *AppointmentMilestoneValidator) Validate(item *AppointmentMilestone) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentMilestoneValidator) RequireValid(item *AppointmentMilestone) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentMilestoneValidator) ValidateAll(items []*AppointmentMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentMilestoneValidator() *AppointmentMilestoneValidator {
	return &AppointmentMilestoneValidator{
		Rules: []AppointmentMilestoneRule{
			&AppointmentMilestoneRequiredCodeRule{Message: "appointment milestone needs a value"},
			&AppointmentMilestoneDiscountRangeRule{Min: 4.1, Max: 3110.1},
			&AppointmentMilestoneOwnerIDLengthRule{MaxLength: 80},
		},
	}
}

// AppointmentMilestoneStore keeps appointment milestones by code.
type AppointmentMilestoneStore interface {
	Find(code string) (*AppointmentMilestone, bool)
	Save(item *AppointmentMilestone)
	Remove(code string) bool
	List() []*AppointmentMilestone
}

// MemoryAppointmentMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentMilestoneStore struct {
	Items map[string]*AppointmentMilestone
	Order []string
}

var _ AppointmentMilestoneStore = (*MemoryAppointmentMilestoneStore)(nil)

func (m *MemoryAppointmentMilestoneStore) Find(code string) (*AppointmentMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentMilestoneStore) Save(item *AppointmentMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentMilestoneStore) Remove(code string) bool {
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

func (m *MemoryAppointmentMilestoneStore) List() []*AppointmentMilestone {
	out := []*AppointmentMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentMilestoneStore() AppointmentMilestoneStore {
	return &MemoryAppointmentMilestoneStore{Items: map[string]*AppointmentMilestone{}, Order: []string{}}
}

// CachedAppointmentMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentMilestoneStore struct {
	Inner  AppointmentMilestoneStore
	Cache  *cache.TTLCache[*AppointmentMilestone]
	Hits   int
	Misses int
}

var _ AppointmentMilestoneStore = (*CachedAppointmentMilestoneStore)(nil)

func (c *CachedAppointmentMilestoneStore) Find(code string) (*AppointmentMilestone, bool) {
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

func (c *CachedAppointmentMilestoneStore) Save(item *AppointmentMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentMilestoneStore) List() []*AppointmentMilestone {
	return c.Inner.List()
}

func NewCachedAppointmentMilestoneStore(inner AppointmentMilestoneStore, ttl int, clockValue clock.Clock) AppointmentMilestoneStore {
	return &CachedAppointmentMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentMilestoneQuery selects appointment milestones. Empty fields match all.
type AppointmentMilestoneQuery struct {
	Channel      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (a *AppointmentMilestoneQuery) Matches(item *AppointmentMilestone) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.ListPrice < a.MinListPrice {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentMilestoneQuery) Apply(items []*AppointmentMilestone) []*AppointmentMilestone {
	matched := collections.Filter(items, func(candidate *AppointmentMilestone) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentMilestones(store AppointmentMilestoneStore, query *AppointmentMilestoneQuery) []*AppointmentMilestone {
	return query.Apply(store.List())
}

// AppointmentMilestoneView how screens and exports show a appointment milestone.
type AppointmentMilestoneView struct {
	Code          string
	Title         string
	Discount      string
	ListPriceText string
	Archived      string
	Channel       string
	OwnerIDText   string
	StatusLabel   string
}

func ToAppointmentMilestoneView(item *AppointmentMilestone) *AppointmentMilestoneView {
	return &AppointmentMilestoneView{
		Code:          text.Truncate(item.Code, 80),
		Title:         item.Title,
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Channel:       text.Truncate(item.Channel, 120),
		OwnerIDText:   text.Truncate(item.OwnerID, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentMilestoneViews(items []*AppointmentMilestone) []*AppointmentMilestoneView {
	views := []*AppointmentMilestoneView{}
	for _, item := range items {
		views = append(views, ToAppointmentMilestoneView(item))
	}
	return views
}

func SumAppointmentMilestoneView(view *AppointmentMilestoneView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedDiscount + parsedListPrice, nil
}

// AppointmentMilestoneReport totals of appointment milestones by channel.
type AppointmentMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentMilestoneReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"channel", "count", "total", "share"})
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

func BuildAppointmentMilestoneReport(title string, items []*AppointmentMilestone, clockValue clock.Clock) *AppointmentMilestoneReport {
	groups := collections.GroupBy(items, func(entry *AppointmentMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentMilestone) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeAppointmentMilestoneCode puts a appointment milestone code in its canonical AM- form.
func NormalizeAppointmentMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAppointmentMilestone runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentMilestone() int {
	policy := retry.DefaultPolicy("appointment-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeAppointmentMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AppointmentMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
