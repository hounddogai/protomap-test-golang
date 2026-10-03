package upliftquota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftBaselineStatus where a uplift baseline is in its life cycle.
type UpliftBaselineStatus string

const (
	UpliftBaselineStatusPlanned    UpliftBaselineStatus = "planned"
	UpliftBaselineStatusScheduled  UpliftBaselineStatus = "scheduled"
	UpliftBaselineStatusInProgress UpliftBaselineStatus = "in_progress"
	UpliftBaselineStatusCompleted  UpliftBaselineStatus = "completed"
	UpliftBaselineStatusCancelled  UpliftBaselineStatus = "cancelled"
)

// UpliftBaseline is a uplift baseline. Its code is unique within a tenant.
type UpliftBaseline struct {
	Code         string
	Name         string
	Summary      string
	Description  string
	ExpiresAt    int
	Pinned       bool
	UpdatedAt    int
	ContactEmail string
	Limit        int
	ReorderPoint int
	Status       UpliftBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftBaseline) IsTerminal() bool {
	switch u.Status {
	case UpliftBaselineStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftBaseline) CanMoveTo(next UpliftBaselineStatus) bool {
	switch u.Status {
	case UpliftBaselineStatusPlanned:
		return next == UpliftBaselineStatusInProgress || next == UpliftBaselineStatusCancelled
	case UpliftBaselineStatusScheduled:
		return next == UpliftBaselineStatusCompleted
	case UpliftBaselineStatusInProgress:
		switch next {
		case UpliftBaselineStatusCompleted:
			return true
		}
		return false
	case UpliftBaselineStatusCompleted:
		switch next {
		case UpliftBaselineStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftBaseline) MoveTo(next UpliftBaselineStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift baseline %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftBaseline) Label() string {
	return fmt.Sprintf("%v %v", "uplift baseline", u.Code)
}

func (u *UpliftBaseline) NetVolume() float64 {
	return math.Round(float64(u.UpdatedAt)*float64(u.ReorderPoint)*100) / 100
}

func (u *UpliftBaseline) Copy() *UpliftBaseline {
	return &UpliftBaseline{
		Code:         u.Code,
		Name:         u.Name,
		Summary:      u.Summary,
		Description:  u.Description,
		ExpiresAt:    u.ExpiresAt,
		Pinned:       u.Pinned,
		UpdatedAt:    u.UpdatedAt,
		ContactEmail: u.ContactEmail,
		Limit:        u.Limit,
		ReorderPoint: u.ReorderPoint,
		Status:       u.Status,
	}
}

func (u *UpliftBaseline) GroupKey() string {
	return text.Normalize(u.Name)
}

// NewUpliftBaseline starts a uplift baseline in status planned.
func NewUpliftBaseline(code string, name string) *UpliftBaseline {
	return &UpliftBaseline{
		Code:         code,
		Name:         name,
		Summary:      "",
		Description:  "",
		ExpiresAt:    0,
		Pinned:       false,
		UpdatedAt:    0,
		ContactEmail: "",
		Limit:        0,
		ReorderPoint: 0,
		Status:       UpliftBaselineStatusPlanned,
	}
}

// UpliftBaselineRule is a rule a uplift baseline must pass. Check returns its problems, or none.
type UpliftBaselineRule interface {
	Check(item *UpliftBaseline) []string
}

type UpliftBaselineAllowedContactEmailRule struct {
	Allowed []string
}

var _ UpliftBaselineRule = (*UpliftBaselineAllowedContactEmailRule)(nil)

func (u *UpliftBaselineAllowedContactEmailRule) Check(item *UpliftBaseline) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is too long", item.ContactEmail)}
	}
	return []string{}
}

type UpliftBaselineExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ UpliftBaselineRule = (*UpliftBaselineExpiresAtRangeRule)(nil)

func (u *UpliftBaselineExpiresAtRangeRule) Check(item *UpliftBaseline) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftBaselineRequiredNameRule struct {
	Message string
}

var _ UpliftBaselineRule = (*UpliftBaselineRequiredNameRule)(nil)

func (u *UpliftBaselineRequiredNameRule) Check(item *UpliftBaseline) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftBaselineCodeLengthRule struct {
	MaxLength int
}

var _ UpliftBaselineRule = (*UpliftBaselineCodeLengthRule)(nil)

func (u *UpliftBaselineCodeLengthRule) Check(item *UpliftBaseline) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftBaselineRequiredCodeRule struct {
	Message string
}

var _ UpliftBaselineRule = (*UpliftBaselineRequiredCodeRule)(nil)

func (u *UpliftBaselineRequiredCodeRule) Check(item *UpliftBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftBaselineNameLengthRule struct {
	MaxLength int
}

var _ UpliftBaselineRule = (*UpliftBaselineNameLengthRule)(nil)

func (u *UpliftBaselineNameLengthRule) Check(item *UpliftBaseline) []string {
	size := len(item.Name)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftBaselineValidator runs every rule of a uplift baseline.
type UpliftBaselineValidator struct {
	Rules []UpliftBaselineRule
}

func (u *UpliftBaselineValidator) Validate(item *UpliftBaseline) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftBaselineValidator) RequireValid(item *UpliftBaseline) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftBaselineValidator) ValidateAll(items []*UpliftBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftBaselineValidator() *UpliftBaselineValidator {
	return &UpliftBaselineValidator{
		Rules: []UpliftBaselineRule{
			&UpliftBaselineAllowedContactEmailRule{Allowed: []string{"fallback", "tiered"}},
			&UpliftBaselineExpiresAtRangeRule{Min: 32, Max: 3600},
			&UpliftBaselineRequiredNameRule{Message: "uplift baseline needs this field"},
			&UpliftBaselineCodeLengthRule{MaxLength: 64},
			&UpliftBaselineRequiredCodeRule{Message: "uplift baseline needs an entry"},
			&UpliftBaselineNameLengthRule{MaxLength: 3600},
		},
	}
}

// UpliftBaselineStore keeps uplift baselines by code.
type UpliftBaselineStore interface {
	Find(code string) (*UpliftBaseline, bool)
	Save(item *UpliftBaseline)
	Remove(code string) bool
	List() []*UpliftBaseline
}

// MemoryUpliftBaselineStore keeps records in memory, in the order they were first saved.
type MemoryUpliftBaselineStore struct {
	Items map[string]*UpliftBaseline
	Order []string
}

var _ UpliftBaselineStore = (*MemoryUpliftBaselineStore)(nil)

func (m *MemoryUpliftBaselineStore) Find(code string) (*UpliftBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftBaselineStore) Save(item *UpliftBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftBaselineStore) Remove(code string) bool {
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

func (m *MemoryUpliftBaselineStore) List() []*UpliftBaseline {
	out := []*UpliftBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftBaselineStore() UpliftBaselineStore {
	return &MemoryUpliftBaselineStore{Items: map[string]*UpliftBaseline{}, Order: []string{}}
}

// CachedUpliftBaselineStore serves reads from a short-lived cache in front of another store.
type CachedUpliftBaselineStore struct {
	Inner  UpliftBaselineStore
	Cache  *cache.TTLCache[*UpliftBaseline]
	Hits   int
	Misses int
}

var _ UpliftBaselineStore = (*CachedUpliftBaselineStore)(nil)

func (c *CachedUpliftBaselineStore) Find(code string) (*UpliftBaseline, bool) {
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

func (c *CachedUpliftBaselineStore) Save(item *UpliftBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftBaselineStore) List() []*UpliftBaseline {
	return c.Inner.List()
}

func NewCachedUpliftBaselineStore(inner UpliftBaselineStore, ttl int, clockValue clock.Clock) UpliftBaselineStore {
	return &CachedUpliftBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftBaselineQuery selects uplift baselines. Empty fields match all.
type UpliftBaselineQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (u *UpliftBaselineQuery) Matches(item *UpliftBaseline) bool {
	if u.Name != "" && text.Normalize(item.Name) != text.Normalize(u.Name) {
		return false
	}
	if item.ExpiresAt < u.MinExpiresAt {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftBaselineQuery) Apply(items []*UpliftBaseline) []*UpliftBaseline {
	matched := collections.Filter(items, func(candidate *UpliftBaseline) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftBaselines(store UpliftBaselineStore, query *UpliftBaselineQuery) []*UpliftBaseline {
	return query.Apply(store.List())
}

// UpliftBaselineView how screens and exports show a uplift baseline.
type UpliftBaselineView struct {
	Code             string
	Name             string
	SummaryText      string
	DescriptionText  string
	ExpiresAt        string
	Pinned           string
	UpdatedAt        string
	ContactEmail     string
	LimitText        string
	ReorderPointText string
	StatusLabel      string
}

func ToUpliftBaselineView(item *UpliftBaseline) *UpliftBaselineView {
	return &UpliftBaselineView{
		Code:             item.Code,
		Name:             text.Truncate(item.Name, 40),
		SummaryText:      text.Truncate(item.Summary, 120),
		DescriptionText:  item.Description,
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		ContactEmail:     item.ContactEmail,
		LimitText:        strconv.Itoa(item.Limit),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftBaselineViews(items []*UpliftBaseline) []*UpliftBaselineView {
	views := []*UpliftBaselineView{}
	for _, item := range items {
		views = append(views, ToUpliftBaselineView(item))
	}
	return views
}

func SumUpliftBaselineView(view *UpliftBaselineView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedUpdatedAt) + float64(parsedLimit), nil
}

// UpliftBaselineReport totals of uplift baselines by name.
type UpliftBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftBaselineReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftBaselineReport(title string, items []*UpliftBaseline, clockValue clock.Clock) *UpliftBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &UpliftBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftBaselineManager moves uplift baselines through their life cycle and keeps a journal of what it did.
type UpliftBaselineManager struct {
	Store     UpliftBaselineStore
	Validator *UpliftBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (u *UpliftBaselineManager) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftBaselineManager) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift baseline %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftBaselineStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (u *UpliftBaselineManager) Complete(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift baseline %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftBaselineStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (u *UpliftBaselineManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftBaselineManager(store UpliftBaselineStore, clockValue clock.Clock) *UpliftBaselineManager {
	return &UpliftBaselineManager{
		Store:     store,
		Validator: DefaultUpliftBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeUpliftBaseline runs the default retry policy against a probe that succeeds late.
func ProbeUpliftBaseline() int {
	policy := retry.DefaultPolicy("uplift-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeUpliftBaselineCode puts a uplift baseline code in its canonical UB- form.
func NormalizeUpliftBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UB-") {
		return clean
	}
	return fmt.Sprintf("UB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// UpliftBaselineBudgetFit counts how many amounts fit in a budget of 46585.0, in order.
func UpliftBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46585.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func UpliftBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
