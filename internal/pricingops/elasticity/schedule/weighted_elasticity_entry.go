package schedule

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

// WeightedElasticityEntryStatus where a weighted elasticity entry is in its life cycle.
type WeightedElasticityEntryStatus string

const (
	WeightedElasticityEntryStatusProposed  WeightedElasticityEntryStatus = "proposed"
	WeightedElasticityEntryStatusApproved  WeightedElasticityEntryStatus = "approved"
	WeightedElasticityEntryStatusRejected  WeightedElasticityEntryStatus = "rejected"
	WeightedElasticityEntryStatusWithdrawn WeightedElasticityEntryStatus = "withdrawn"
)

// WeightedElasticityEntry is one weighted elasticity entry, with what the planners need to act on it.
type WeightedElasticityEntry struct {
	Code         string
	Title        string
	GraceDays    int
	PackSize     int
	Minimum      float64
	Active       bool
	Name         string
	BatchSize    int
	ContactEmail string
	OwnerID      string
	Status       WeightedElasticityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedElasticityEntry) IsTerminal() bool {
	switch w.Status {
	case WeightedElasticityEntryStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedElasticityEntry) CanMoveTo(next WeightedElasticityEntryStatus) bool {
	switch w.Status {
	case WeightedElasticityEntryStatusProposed:
		return next == WeightedElasticityEntryStatusRejected || next == WeightedElasticityEntryStatusWithdrawn
	case WeightedElasticityEntryStatusApproved:
		return next == WeightedElasticityEntryStatusWithdrawn
	case WeightedElasticityEntryStatusRejected:
		switch next {
		case WeightedElasticityEntryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedElasticityEntry) MoveTo(next WeightedElasticityEntryStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted elasticity entry %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedElasticityEntry) Label() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Title)
}

func (w *WeightedElasticityEntry) EffectiveExposure() float64 {
	return math.Round(float64(w.GraceDays)*w.Minimum*100) / 100
}

func (w *WeightedElasticityEntry) Copy() *WeightedElasticityEntry {
	return &WeightedElasticityEntry{
		Code:         w.Code,
		Title:        w.Title,
		GraceDays:    w.GraceDays,
		PackSize:     w.PackSize,
		Minimum:      w.Minimum,
		Active:       w.Active,
		Name:         w.Name,
		BatchSize:    w.BatchSize,
		ContactEmail: w.ContactEmail,
		OwnerID:      w.OwnerID,
		Status:       w.Status,
	}
}

func (w *WeightedElasticityEntry) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedElasticityEntry starts a weighted elasticity entry in status proposed.
func NewWeightedElasticityEntry(code string, title string) *WeightedElasticityEntry {
	return &WeightedElasticityEntry{
		Code:         code,
		Title:        title,
		GraceDays:    0,
		PackSize:     0,
		Minimum:      0.0,
		Active:       false,
		Name:         "",
		BatchSize:    0,
		ContactEmail: "",
		OwnerID:      "",
		Status:       WeightedElasticityEntryStatusProposed,
	}
}

// WeightedElasticityEntryRule is a rule a weighted elasticity entry must pass. Check returns its problems, or
// none.
type WeightedElasticityEntryRule interface {
	Check(item *WeightedElasticityEntry) []string
}

type WeightedElasticityEntryRequiredCodeRule struct {
	Message string
}

var _ WeightedElasticityEntryRule = (*WeightedElasticityEntryRequiredCodeRule)(nil)

func (w *WeightedElasticityEntryRequiredCodeRule) Check(item *WeightedElasticityEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedElasticityEntryContactEmailLengthRule struct {
	MaxLength int
}

var _ WeightedElasticityEntryRule = (*WeightedElasticityEntryContactEmailLengthRule)(nil)

func (w *WeightedElasticityEntryContactEmailLengthRule) Check(item *WeightedElasticityEntry) []string {
	size := len(item.ContactEmail)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedElasticityEntryGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ WeightedElasticityEntryRule = (*WeightedElasticityEntryGraceDaysRangeRule)(nil)

func (w *WeightedElasticityEntryGraceDaysRangeRule) Check(item *WeightedElasticityEntry) []string {
	value := item.GraceDays
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedElasticityEntryValidator runs every rule of a weighted elasticity entry.
type WeightedElasticityEntryValidator struct {
	Rules []WeightedElasticityEntryRule
}

func (w *WeightedElasticityEntryValidator) Validate(item *WeightedElasticityEntry) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedElasticityEntryValidator) RequireValid(item *WeightedElasticityEntry) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedElasticityEntryValidator) ValidateAll(items []*WeightedElasticityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedElasticityEntryValidator() *WeightedElasticityEntryValidator {
	return &WeightedElasticityEntryValidator{
		Rules: []WeightedElasticityEntryRule{
			&WeightedElasticityEntryRequiredCodeRule{Message: "weighted elasticity entry needs an entry"},
			&WeightedElasticityEntryContactEmailLengthRule{MaxLength: 120},
			&WeightedElasticityEntryGraceDaysRangeRule{Min: 16, Max: 3600},
		},
	}
}

// WeightedElasticityEntryStore keeps weighted elasticity entries by code.
type WeightedElasticityEntryStore interface {
	Find(code string) (*WeightedElasticityEntry, bool)
	Save(item *WeightedElasticityEntry)
	Remove(code string) bool
	List() []*WeightedElasticityEntry
}

// MemoryWeightedElasticityEntryStore keeps records in memory, in the order they were first saved.
type MemoryWeightedElasticityEntryStore struct {
	Items map[string]*WeightedElasticityEntry
	Order []string
}

var _ WeightedElasticityEntryStore = (*MemoryWeightedElasticityEntryStore)(nil)

func (m *MemoryWeightedElasticityEntryStore) Find(code string) (*WeightedElasticityEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedElasticityEntryStore) Save(item *WeightedElasticityEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedElasticityEntryStore) Remove(code string) bool {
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

func (m *MemoryWeightedElasticityEntryStore) List() []*WeightedElasticityEntry {
	out := []*WeightedElasticityEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedElasticityEntryStore() WeightedElasticityEntryStore {
	return &MemoryWeightedElasticityEntryStore{Items: map[string]*WeightedElasticityEntry{}, Order: []string{}}
}

// CachedWeightedElasticityEntryStore serves reads from a short-lived cache in front of another store.
type CachedWeightedElasticityEntryStore struct {
	Inner  WeightedElasticityEntryStore
	Cache  *cache.TTLCache[*WeightedElasticityEntry]
	Hits   int
	Misses int
}

var _ WeightedElasticityEntryStore = (*CachedWeightedElasticityEntryStore)(nil)

func (c *CachedWeightedElasticityEntryStore) Find(code string) (*WeightedElasticityEntry, bool) {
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

func (c *CachedWeightedElasticityEntryStore) Save(item *WeightedElasticityEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedElasticityEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedElasticityEntryStore) List() []*WeightedElasticityEntry {
	return c.Inner.List()
}

func NewCachedWeightedElasticityEntryStore(inner WeightedElasticityEntryStore, ttl int, clockValue clock.Clock) WeightedElasticityEntryStore {
	return &CachedWeightedElasticityEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedElasticityEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedElasticityEntryQuery selects weighted elasticity entries. Empty fields match all.
type WeightedElasticityEntryQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (w *WeightedElasticityEntryQuery) Matches(item *WeightedElasticityEntry) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.PackSize < w.MinPackSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedElasticityEntryQuery) Apply(items []*WeightedElasticityEntry) []*WeightedElasticityEntry {
	matched := collections.Filter(items, func(candidate *WeightedElasticityEntry) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedElasticityEntries(store WeightedElasticityEntryStore, query *WeightedElasticityEntryQuery) []*WeightedElasticityEntry {
	return query.Apply(store.List())
}

// WeightedElasticityEntryView how screens and exports show a weighted elasticity entry.
type WeightedElasticityEntryView struct {
	Code          string
	TitleText     string
	GraceDays     string
	PackSizeText  string
	Minimum       string
	Active        string
	Name          string
	BatchSizeText string
	ContactEmail  string
	OwnerID       string
	StatusLabel   string
}

func ToWeightedElasticityEntryView(item *WeightedElasticityEntry) *WeightedElasticityEntryView {
	return &WeightedElasticityEntryView{
		Code:          item.Code,
		TitleText:     item.Title,
		GraceDays:     strconv.Itoa(item.GraceDays),
		PackSizeText:  strconv.Itoa(item.PackSize),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Active:        fmt.Sprintf("%v", item.Active),
		Name:          item.Name,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		ContactEmail:  item.ContactEmail,
		OwnerID:       item.OwnerID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedElasticityEntryViews(items []*WeightedElasticityEntry) []*WeightedElasticityEntryView {
	views := []*WeightedElasticityEntryView{}
	for _, item := range items {
		views = append(views, ToWeightedElasticityEntryView(item))
	}
	return views
}

func SumWeightedElasticityEntryView(view *WeightedElasticityEntryView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedPackSize) + parsedMinimum, nil
}

// WeightedElasticityEntryReport totals of weighted elasticity entries by title.
type WeightedElasticityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedElasticityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedElasticityEntryReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedElasticityEntryReport(title string, items []*WeightedElasticityEntry, clockValue clock.Clock) *WeightedElasticityEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &WeightedElasticityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedElasticityEntryWorkflow moves weighted elasticity entries through their life cycle and keeps a
// journal of what it did.
type WeightedElasticityEntryWorkflow struct {
	Store     WeightedElasticityEntryStore
	Validator *WeightedElasticityEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedElasticityEntryWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedElasticityEntryWorkflow) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted elasticity entry %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedElasticityEntryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedElasticityEntryWorkflow) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted elasticity entry %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedElasticityEntryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedElasticityEntryWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedElasticityEntryWorkflow(store WeightedElasticityEntryStore, clockValue clock.Clock) *WeightedElasticityEntryWorkflow {
	return &WeightedElasticityEntryWorkflow{
		Store:     store,
		Validator: DefaultWeightedElasticityEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeWeightedElasticityEntry runs the default retry policy against a probe that succeeds late.
func ProbeWeightedElasticityEntry() int {
	policy := retry.DefaultPolicy("weighted-elasticity-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WeightedElasticityEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func MergeWeightedElasticityEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeWeightedElasticityEntryCode puts a weighted elasticity entry code in its canonical WEE- form.
func NormalizeWeightedElasticityEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WEE-") {
		return clean
	}
	return fmt.Sprintf("WEE-%v", strings.ReplaceAll(clean, " ", "-"))
}
