package claim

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

// RemittanceWindowStatus where a remittance window is in its life cycle.
type RemittanceWindowStatus string

const (
	RemittanceWindowStatusOpen     RemittanceWindowStatus = "open"
	RemittanceWindowStatusInReview RemittanceWindowStatus = "in_review"
	RemittanceWindowStatusResolved RemittanceWindowStatus = "resolved"
	RemittanceWindowStatusReopened RemittanceWindowStatus = "reopened"
	RemittanceWindowStatusArchived RemittanceWindowStatus = "archived"
)

// RemittanceWindow is a remittance window as the remittance team keeps it.
type RemittanceWindow struct {
	Code      string
	Name      string
	Maximum   float64
	OwnerID   string
	UpdatedAt int
	VendorID  string
	Checksum  string
	Ratio     float64
	Status    RemittanceWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceWindow) IsTerminal() bool {
	switch r.Status {
	case RemittanceWindowStatusArchived:
		return true
	}
	return false
}

func (r *RemittanceWindow) CanMoveTo(next RemittanceWindowStatus) bool {
	switch r.Status {
	case RemittanceWindowStatusOpen:
		switch next {
		case RemittanceWindowStatusReopened:
			return true
		}
		return false
	case RemittanceWindowStatusInReview:
		switch next {
		case RemittanceWindowStatusResolved, RemittanceWindowStatusReopened:
			return true
		}
		return false
	case RemittanceWindowStatusResolved:
		return next == RemittanceWindowStatusReopened || next == RemittanceWindowStatusArchived
	case RemittanceWindowStatusReopened:
		switch next {
		case RemittanceWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceWindow) MoveTo(next RemittanceWindowStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance window %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RemittanceWindow) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RemittanceWindow) ProjectedValue() float64 {
	return math.Round(r.Ratio*float64(r.UpdatedAt)*100) / 100
}

func (r *RemittanceWindow) Copy() *RemittanceWindow {
	return &RemittanceWindow{
		Code:      r.Code,
		Name:      r.Name,
		Maximum:   r.Maximum,
		OwnerID:   r.OwnerID,
		UpdatedAt: r.UpdatedAt,
		VendorID:  r.VendorID,
		Checksum:  r.Checksum,
		Ratio:     r.Ratio,
		Status:    r.Status,
	}
}

func (r *RemittanceWindow) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRemittanceWindow starts a remittance window in status open.
func NewRemittanceWindow(code string, name string) *RemittanceWindow {
	return &RemittanceWindow{
		Code:      code,
		Name:      name,
		Maximum:   0.0,
		OwnerID:   "",
		UpdatedAt: 0,
		VendorID:  "",
		Checksum:  "",
		Ratio:     0.0,
		Status:    RemittanceWindowStatusOpen,
	}
}

// RemittanceWindowRule is a rule a remittance window must pass. Check returns its problems, or none.
type RemittanceWindowRule interface {
	Check(item *RemittanceWindow) []string
}

type RemittanceWindowCodePrefixRule struct {
	Prefix string
}

var _ RemittanceWindowRule = (*RemittanceWindowCodePrefixRule)(nil)

func (r *RemittanceWindowCodePrefixRule) Check(item *RemittanceWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceWindowRequiredNameRule struct {
	Message string
}

var _ RemittanceWindowRule = (*RemittanceWindowRequiredNameRule)(nil)

func (r *RemittanceWindowRequiredNameRule) Check(item *RemittanceWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceWindowAllowedOwnerIDRule struct {
	Allowed []string
}

var _ RemittanceWindowRule = (*RemittanceWindowAllowedOwnerIDRule)(nil)

func (r *RemittanceWindowAllowedOwnerIDRule) Check(item *RemittanceWindow) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is stale", item.OwnerID)}
	}
	return []string{}
}

type RemittanceWindowOwnerIDLengthRule struct {
	MaxLength int
}

var _ RemittanceWindowRule = (*RemittanceWindowOwnerIDLengthRule)(nil)

func (r *RemittanceWindowOwnerIDLengthRule) Check(item *RemittanceWindow) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceWindowVendorIDLengthRule struct {
	MaxLength int
}

var _ RemittanceWindowRule = (*RemittanceWindowVendorIDLengthRule)(nil)

func (r *RemittanceWindowVendorIDLengthRule) Check(item *RemittanceWindow) []string {
	size := len(item.VendorID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceWindowMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceWindowRule = (*RemittanceWindowMaximumRangeRule)(nil)

func (r *RemittanceWindowMaximumRangeRule) Check(item *RemittanceWindow) []string {
	value := item.Maximum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RemittanceWindowValidator runs every rule of a remittance window.
type RemittanceWindowValidator struct {
	Rules []RemittanceWindowRule
}

func (r *RemittanceWindowValidator) Validate(item *RemittanceWindow) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceWindowValidator) RequireValid(item *RemittanceWindow) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceWindowValidator) ValidateAll(items []*RemittanceWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceWindowValidator() *RemittanceWindowValidator {
	return &RemittanceWindowValidator{
		Rules: []RemittanceWindowRule{
			&RemittanceWindowCodePrefixRule{Prefix: "REF"},
			&RemittanceWindowRequiredNameRule{Message: "remittance window needs an entry"},
			&RemittanceWindowAllowedOwnerIDRule{Allowed: []string{"capped", "tiered", "batched"}},
			&RemittanceWindowOwnerIDLengthRule{MaxLength: 1000},
			&RemittanceWindowVendorIDLengthRule{MaxLength: 255},
			&RemittanceWindowMaximumRangeRule{Min: 6.8, Max: 1034.3},
		},
	}
}

// RemittanceWindowStore keeps remittance windows by code.
type RemittanceWindowStore interface {
	Find(code string) (*RemittanceWindow, bool)
	Save(item *RemittanceWindow)
	Remove(code string) bool
	List() []*RemittanceWindow
}

// MemoryRemittanceWindowStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceWindowStore struct {
	Items map[string]*RemittanceWindow
	Order []string
}

var _ RemittanceWindowStore = (*MemoryRemittanceWindowStore)(nil)

func (m *MemoryRemittanceWindowStore) Find(code string) (*RemittanceWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceWindowStore) Save(item *RemittanceWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceWindowStore) Remove(code string) bool {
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

func (m *MemoryRemittanceWindowStore) List() []*RemittanceWindow {
	out := []*RemittanceWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceWindowStore() RemittanceWindowStore {
	return &MemoryRemittanceWindowStore{Items: map[string]*RemittanceWindow{}, Order: []string{}}
}

// CachedRemittanceWindowStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceWindowStore struct {
	Inner  RemittanceWindowStore
	Cache  *cache.TTLCache[*RemittanceWindow]
	Hits   int
	Misses int
}

var _ RemittanceWindowStore = (*CachedRemittanceWindowStore)(nil)

func (c *CachedRemittanceWindowStore) Find(code string) (*RemittanceWindow, bool) {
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

func (c *CachedRemittanceWindowStore) Save(item *RemittanceWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceWindowStore) List() []*RemittanceWindow {
	return c.Inner.List()
}

func NewCachedRemittanceWindowStore(inner RemittanceWindowStore, ttl int, clockValue clock.Clock) RemittanceWindowStore {
	return &CachedRemittanceWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceWindowQuery selects remittance windows. Empty fields match all.
type RemittanceWindowQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (r *RemittanceWindowQuery) Matches(item *RemittanceWindow) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Maximum < r.MinMaximum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceWindowQuery) Apply(items []*RemittanceWindow) []*RemittanceWindow {
	matched := collections.Filter(items, func(candidate *RemittanceWindow) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceWindows(store RemittanceWindowStore, query *RemittanceWindowQuery) []*RemittanceWindow {
	return query.Apply(store.List())
}

// RemittanceWindowView how screens and exports show a remittance window.
type RemittanceWindowView struct {
	Code        string
	Name        string
	MaximumText string
	OwnerID     string
	UpdatedAt   string
	VendorID    string
	Checksum    string
	Ratio       string
	StatusLabel string
}

func ToRemittanceWindowView(item *RemittanceWindow) *RemittanceWindowView {
	return &RemittanceWindowView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		VendorID:    item.VendorID,
		Checksum:    item.Checksum,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceWindowViews(items []*RemittanceWindow) []*RemittanceWindowView {
	views := []*RemittanceWindowView{}
	for _, item := range items {
		views = append(views, ToRemittanceWindowView(item))
	}
	return views
}

func SumRemittanceWindowView(view *RemittanceWindowView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMaximum + float64(parsedUpdatedAt) + parsedRatio, nil
}

// RemittanceWindowReport totals of remittance windows by name.
type RemittanceWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceWindowReport) Render() string {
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

func BuildRemittanceWindowReport(title string, items []*RemittanceWindow, clockValue clock.Clock) *RemittanceWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &RemittanceWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceWindowCoordinator moves remittance windows through their life cycle and keeps a journal of what
// it did.
type RemittanceWindowCoordinator struct {
	Store     RemittanceWindowStore
	Validator *RemittanceWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RemittanceWindowCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceWindowCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance window %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceWindowStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RemittanceWindowCoordinator) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance window %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceWindowStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RemittanceWindowCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRemittanceWindowCoordinator(store RemittanceWindowStore, clockValue clock.Clock) *RemittanceWindowCoordinator {
	return &RemittanceWindowCoordinator{
		Store:     store,
		Validator: DefaultRemittanceWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRemittanceWindowCode puts a remittance window code in its canonical RW- form.
func NormalizeRemittanceWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RW-") {
		return clean
	}
	return fmt.Sprintf("RW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RemittanceWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRemittanceWindow runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceWindow() int {
	policy := retry.DefaultPolicy("remittance-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
