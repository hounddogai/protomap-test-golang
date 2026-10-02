package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultHandoffExceptionStatus where a default handoff exception is in its life cycle.
type DefaultHandoffExceptionStatus string

const (
	DefaultHandoffExceptionStatusNew     DefaultHandoffExceptionStatus = "new"
	DefaultHandoffExceptionStatusQueued  DefaultHandoffExceptionStatus = "queued"
	DefaultHandoffExceptionStatusRunning DefaultHandoffExceptionStatus = "running"
	DefaultHandoffExceptionStatusDone    DefaultHandoffExceptionStatus = "done"
	DefaultHandoffExceptionStatusFailed  DefaultHandoffExceptionStatus = "failed"
)

// DefaultHandoffException is the record of a default handoff exception and its current status.
type DefaultHandoffException struct {
	Code      string
	Name      string
	Pinned    bool
	UpdatedAt int
	Brand     string
	Status    DefaultHandoffExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultHandoffException) IsTerminal() bool {
	switch d.Status {
	case DefaultHandoffExceptionStatusFailed:
		return true
	}
	return false
}

func (d *DefaultHandoffException) CanMoveTo(next DefaultHandoffExceptionStatus) bool {
	switch d.Status {
	case DefaultHandoffExceptionStatusNew:
		return next == DefaultHandoffExceptionStatusDone
	case DefaultHandoffExceptionStatusQueued:
		switch next {
		case DefaultHandoffExceptionStatusRunning, DefaultHandoffExceptionStatusFailed:
			return true
		}
		return false
	case DefaultHandoffExceptionStatusRunning:
		return next == DefaultHandoffExceptionStatusFailed
	case DefaultHandoffExceptionStatusDone:
		return next == DefaultHandoffExceptionStatusFailed
	}
	return false
}

func (d *DefaultHandoffException) MoveTo(next DefaultHandoffExceptionStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default handoff exception %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultHandoffException) Label() string {
	return fmt.Sprintf("%v %v", "default handoff exception", d.Code)
}

func (d *DefaultHandoffException) MeasuredValue() float64 {
	return float64(d.UpdatedAt)
}

func (d *DefaultHandoffException) Copy() *DefaultHandoffException {
	return &DefaultHandoffException{
		Code:      d.Code,
		Name:      d.Name,
		Pinned:    d.Pinned,
		UpdatedAt: d.UpdatedAt,
		Brand:     d.Brand,
		Status:    d.Status,
	}
}

func (d *DefaultHandoffException) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultHandoffException starts a default handoff exception in status new.
func NewDefaultHandoffException(code string, name string) *DefaultHandoffException {
	return &DefaultHandoffException{
		Code:      code,
		Name:      name,
		Pinned:    false,
		UpdatedAt: 0,
		Brand:     "",
		Status:    DefaultHandoffExceptionStatusNew,
	}
}

// DefaultHandoffExceptionRule is a rule a default handoff exception must pass. Check returns its problems, or
// none.
type DefaultHandoffExceptionRule interface {
	Check(item *DefaultHandoffException) []string
}

type DefaultHandoffExceptionCodeLengthRule struct {
	MaxLength int
}

var _ DefaultHandoffExceptionRule = (*DefaultHandoffExceptionCodeLengthRule)(nil)

func (d *DefaultHandoffExceptionCodeLengthRule) Check(item *DefaultHandoffException) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultHandoffExceptionRequiredNameRule struct {
	Message string
}

var _ DefaultHandoffExceptionRule = (*DefaultHandoffExceptionRequiredNameRule)(nil)

func (d *DefaultHandoffExceptionRequiredNameRule) Check(item *DefaultHandoffException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultHandoffExceptionRequiredBrandRule struct {
	Message string
}

var _ DefaultHandoffExceptionRule = (*DefaultHandoffExceptionRequiredBrandRule)(nil)

func (d *DefaultHandoffExceptionRequiredBrandRule) Check(item *DefaultHandoffException) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultHandoffExceptionPinnedGuardRule struct {
	Limit int
}

var _ DefaultHandoffExceptionRule = (*DefaultHandoffExceptionPinnedGuardRule)(nil)

func (d *DefaultHandoffExceptionPinnedGuardRule) Check(item *DefaultHandoffException) []string {
	if item.Pinned && item.UpdatedAt > d.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while pinned", item.UpdatedAt, d.Limit)}
	}
	return []string{}
}

// DefaultHandoffExceptionValidator runs every rule of a default handoff exception.
type DefaultHandoffExceptionValidator struct {
	Rules []DefaultHandoffExceptionRule
}

func (d *DefaultHandoffExceptionValidator) Validate(item *DefaultHandoffException) []string {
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

func (d *DefaultHandoffExceptionValidator) RequireValid(item *DefaultHandoffException) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultHandoffExceptionValidator) ValidateAll(items []*DefaultHandoffException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultHandoffExceptionValidator() *DefaultHandoffExceptionValidator {
	return &DefaultHandoffExceptionValidator{
		Rules: []DefaultHandoffExceptionRule{
			&DefaultHandoffExceptionCodeLengthRule{MaxLength: 16},
			&DefaultHandoffExceptionRequiredNameRule{Message: "default handoff exception needs this field"},
			&DefaultHandoffExceptionRequiredBrandRule{Message: "default handoff exception needs this field"},
			&DefaultHandoffExceptionPinnedGuardRule{Limit: 16},
		},
	}
}

// DefaultHandoffExceptionStore keeps default handoff exceptions by code.
type DefaultHandoffExceptionStore interface {
	Find(code string) (*DefaultHandoffException, bool)
	Save(item *DefaultHandoffException)
	Remove(code string) bool
	List() []*DefaultHandoffException
}

// MemoryDefaultHandoffExceptionStore keeps records in memory, in the order they were first saved.
type MemoryDefaultHandoffExceptionStore struct {
	Items map[string]*DefaultHandoffException
	Order []string
}

var _ DefaultHandoffExceptionStore = (*MemoryDefaultHandoffExceptionStore)(nil)

func (m *MemoryDefaultHandoffExceptionStore) Find(code string) (*DefaultHandoffException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultHandoffExceptionStore) Save(item *DefaultHandoffException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultHandoffExceptionStore) Remove(code string) bool {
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

func (m *MemoryDefaultHandoffExceptionStore) List() []*DefaultHandoffException {
	out := []*DefaultHandoffException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultHandoffExceptionStore() DefaultHandoffExceptionStore {
	return &MemoryDefaultHandoffExceptionStore{Items: map[string]*DefaultHandoffException{}, Order: []string{}}
}

// CachedDefaultHandoffExceptionStore serves reads from a short-lived cache in front of another store.
type CachedDefaultHandoffExceptionStore struct {
	Inner  DefaultHandoffExceptionStore
	Cache  *cache.TTLCache[*DefaultHandoffException]
	Hits   int
	Misses int
}

var _ DefaultHandoffExceptionStore = (*CachedDefaultHandoffExceptionStore)(nil)

func (c *CachedDefaultHandoffExceptionStore) Find(code string) (*DefaultHandoffException, bool) {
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

func (c *CachedDefaultHandoffExceptionStore) Save(item *DefaultHandoffException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultHandoffExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultHandoffExceptionStore) List() []*DefaultHandoffException {
	return c.Inner.List()
}

func NewCachedDefaultHandoffExceptionStore(inner DefaultHandoffExceptionStore, ttl int, clockValue clock.Clock) DefaultHandoffExceptionStore {
	return &CachedDefaultHandoffExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultHandoffException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultHandoffExceptionQuery selects default handoff exceptions. Empty fields match all.
type DefaultHandoffExceptionQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (d *DefaultHandoffExceptionQuery) Matches(item *DefaultHandoffException) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.UpdatedAt < d.MinUpdatedAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultHandoffExceptionQuery) Apply(items []*DefaultHandoffException) []*DefaultHandoffException {
	matched := collections.Filter(items, func(candidate *DefaultHandoffException) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultHandoffExceptions(store DefaultHandoffExceptionStore, query *DefaultHandoffExceptionQuery) []*DefaultHandoffException {
	return query.Apply(store.List())
}

// DefaultHandoffExceptionView how screens and exports show a default handoff exception.
type DefaultHandoffExceptionView struct {
	Code        string
	Name        string
	Pinned      string
	UpdatedAt   string
	Brand       string
	StatusLabel string
}

func ToDefaultHandoffExceptionView(item *DefaultHandoffException) *DefaultHandoffExceptionView {
	return &DefaultHandoffExceptionView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Brand:       text.Truncate(item.Brand, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultHandoffExceptionViews(items []*DefaultHandoffException) []*DefaultHandoffExceptionView {
	views := []*DefaultHandoffExceptionView{}
	for _, item := range items {
		views = append(views, ToDefaultHandoffExceptionView(item))
	}
	return views
}

func SumDefaultHandoffExceptionView(view *DefaultHandoffExceptionView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedUpdatedAt), nil
}

// DefaultHandoffExceptionReport totals of default handoff exceptions by name.
type DefaultHandoffExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultHandoffExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultHandoffExceptionReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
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

func BuildDefaultHandoffExceptionReport(title string, items []*DefaultHandoffException, clockValue clock.Clock) *DefaultHandoffExceptionReport {
	groups := collections.GroupBy(items, func(entry *DefaultHandoffException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultHandoffException) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultHandoffExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultHandoffExceptionCode puts a default handoff exception code in its canonical DHE- form.
func NormalizeDefaultHandoffExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DHE-") {
		return clean
	}
	return fmt.Sprintf("DHE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDefaultHandoffExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
