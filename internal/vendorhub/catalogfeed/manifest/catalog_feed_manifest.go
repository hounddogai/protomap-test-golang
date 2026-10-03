// Package manifest holds the catalog feed manifest records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package manifest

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

// CatalogFeedManifestStatus where a catalog feed manifest is in its life cycle.
type CatalogFeedManifestStatus string

const (
	CatalogFeedManifestStatusPlanned    CatalogFeedManifestStatus = "planned"
	CatalogFeedManifestStatusScheduled  CatalogFeedManifestStatus = "scheduled"
	CatalogFeedManifestStatusInProgress CatalogFeedManifestStatus = "in_progress"
	CatalogFeedManifestStatusCompleted  CatalogFeedManifestStatus = "completed"
	CatalogFeedManifestStatusCancelled  CatalogFeedManifestStatus = "cancelled"
)

// CatalogFeedManifest is one catalog feed manifest, with what the planners need to act on it.
type CatalogFeedManifest struct {
	Code      string
	Title     string
	Threshold float64
	UpdatedAt int
	Ceiling   float64
	Name      string
	PackSize  int
	Status    CatalogFeedManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedManifest) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedManifestStatusCancelled:
		return true
	}
	return false
}

func (c *CatalogFeedManifest) CanMoveTo(next CatalogFeedManifestStatus) bool {
	switch c.Status {
	case CatalogFeedManifestStatusPlanned:
		switch next {
		case CatalogFeedManifestStatusInProgress, CatalogFeedManifestStatusCompleted:
			return true
		}
		return false
	case CatalogFeedManifestStatusScheduled:
		return next == CatalogFeedManifestStatusInProgress || next == CatalogFeedManifestStatusCancelled
	case CatalogFeedManifestStatusInProgress:
		switch next {
		case CatalogFeedManifestStatusCompleted, CatalogFeedManifestStatusCancelled:
			return true
		}
		return false
	case CatalogFeedManifestStatusCompleted:
		return next == CatalogFeedManifestStatusCancelled
	}
	return false
}

func (c *CatalogFeedManifest) MoveTo(next CatalogFeedManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedManifest) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CatalogFeedManifest) ProjectedVolume() float64 {
	return math.Round(c.Threshold*float64(c.UpdatedAt)*100) / 100
}

func (c *CatalogFeedManifest) Copy() *CatalogFeedManifest {
	return &CatalogFeedManifest{
		Code:      c.Code,
		Title:     c.Title,
		Threshold: c.Threshold,
		UpdatedAt: c.UpdatedAt,
		Ceiling:   c.Ceiling,
		Name:      c.Name,
		PackSize:  c.PackSize,
		Status:    c.Status,
	}
}

func (c *CatalogFeedManifest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedManifest starts a catalog feed manifest in status planned.
func NewCatalogFeedManifest(code string, title string) *CatalogFeedManifest {
	return &CatalogFeedManifest{
		Code:      code,
		Title:     title,
		Threshold: 0.0,
		UpdatedAt: 0,
		Ceiling:   0.0,
		Name:      "",
		PackSize:  0,
		Status:    CatalogFeedManifestStatusPlanned,
	}
}

// CatalogFeedManifestRule is a rule a catalog feed manifest must pass. Check returns its problems, or none.
type CatalogFeedManifestRule interface {
	Check(item *CatalogFeedManifest) []string
}

type CatalogFeedManifestNameLengthRule struct {
	MaxLength int
}

var _ CatalogFeedManifestRule = (*CatalogFeedManifestNameLengthRule)(nil)

func (c *CatalogFeedManifestNameLengthRule) Check(item *CatalogFeedManifest) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedManifestCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedManifestRule = (*CatalogFeedManifestCeilingRangeRule)(nil)

func (c *CatalogFeedManifestCeilingRangeRule) Check(item *CatalogFeedManifest) []string {
	value := item.Ceiling
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedManifestTitleLengthRule struct {
	MaxLength int
}

var _ CatalogFeedManifestRule = (*CatalogFeedManifestTitleLengthRule)(nil)

func (c *CatalogFeedManifestTitleLengthRule) Check(item *CatalogFeedManifest) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedManifestRequiredNameRule struct {
	Message string
}

var _ CatalogFeedManifestRule = (*CatalogFeedManifestRequiredNameRule)(nil)

func (c *CatalogFeedManifestRequiredNameRule) Check(item *CatalogFeedManifest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedManifestUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedManifestRule = (*CatalogFeedManifestUpdatedAtRangeRule)(nil)

func (c *CatalogFeedManifestUpdatedAtRangeRule) Check(item *CatalogFeedManifest) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, c.Max))
	}
	return problems
}

// CatalogFeedManifestValidator runs every rule of a catalog feed manifest.
type CatalogFeedManifestValidator struct {
	Rules []CatalogFeedManifestRule
}

func (c *CatalogFeedManifestValidator) Validate(item *CatalogFeedManifest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedManifestValidator) RequireValid(item *CatalogFeedManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedManifestValidator) ValidateAll(items []*CatalogFeedManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedManifestValidator() *CatalogFeedManifestValidator {
	return &CatalogFeedManifestValidator{
		Rules: []CatalogFeedManifestRule{
			&CatalogFeedManifestNameLengthRule{MaxLength: 1000},
			&CatalogFeedManifestCeilingRangeRule{Min: 6.5, Max: 4085.2},
			&CatalogFeedManifestTitleLengthRule{MaxLength: 1000},
			&CatalogFeedManifestRequiredNameRule{Message: "catalog feed manifest needs an entry"},
			&CatalogFeedManifestUpdatedAtRangeRule{Min: 1000, Max: 3600},
		},
	}
}

// CatalogFeedManifestStore keeps catalog feed manifests by code.
type CatalogFeedManifestStore interface {
	Find(code string) (*CatalogFeedManifest, bool)
	Save(item *CatalogFeedManifest)
	Remove(code string) bool
	List() []*CatalogFeedManifest
}

// MemoryCatalogFeedManifestStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedManifestStore struct {
	Items map[string]*CatalogFeedManifest
	Order []string
}

var _ CatalogFeedManifestStore = (*MemoryCatalogFeedManifestStore)(nil)

func (m *MemoryCatalogFeedManifestStore) Find(code string) (*CatalogFeedManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedManifestStore) Save(item *CatalogFeedManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedManifestStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedManifestStore) List() []*CatalogFeedManifest {
	out := []*CatalogFeedManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedManifestStore() CatalogFeedManifestStore {
	return &MemoryCatalogFeedManifestStore{Items: map[string]*CatalogFeedManifest{}, Order: []string{}}
}

// CachedCatalogFeedManifestStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedManifestStore struct {
	Inner  CatalogFeedManifestStore
	Cache  *cache.TTLCache[*CatalogFeedManifest]
	Hits   int
	Misses int
}

var _ CatalogFeedManifestStore = (*CachedCatalogFeedManifestStore)(nil)

func (c *CachedCatalogFeedManifestStore) Find(code string) (*CatalogFeedManifest, bool) {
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

func (c *CachedCatalogFeedManifestStore) Save(item *CatalogFeedManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedManifestStore) List() []*CatalogFeedManifest {
	return c.Inner.List()
}

func NewCachedCatalogFeedManifestStore(inner CatalogFeedManifestStore, ttl int, clockValue clock.Clock) CatalogFeedManifestStore {
	return &CachedCatalogFeedManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedManifestQuery selects catalog feed manifests. Empty fields match all.
type CatalogFeedManifestQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CatalogFeedManifestQuery) Matches(item *CatalogFeedManifest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedManifestQuery) Apply(items []*CatalogFeedManifest) []*CatalogFeedManifest {
	matched := collections.Filter(items, func(candidate *CatalogFeedManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedManifests(store CatalogFeedManifestStore, query *CatalogFeedManifestQuery) []*CatalogFeedManifest {
	return query.Apply(store.List())
}

// CatalogFeedManifestView how screens and exports show a catalog feed manifest.
type CatalogFeedManifestView struct {
	Code        string
	Title       string
	Threshold   string
	UpdatedAt   string
	Ceiling     string
	Name        string
	PackSize    string
	StatusLabel string
}

func ToCatalogFeedManifestView(item *CatalogFeedManifest) *CatalogFeedManifestView {
	return &CatalogFeedManifestView{
		Code:        item.Code,
		Title:       item.Title,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Name:        item.Name,
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedManifestViews(items []*CatalogFeedManifest) []*CatalogFeedManifestView {
	views := []*CatalogFeedManifestView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedManifestView(item))
	}
	return views
}

func SumCatalogFeedManifestView(view *CatalogFeedManifestView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedThreshold + float64(parsedUpdatedAt) + parsedCeiling, nil
}

// CatalogFeedManifestReport totals of catalog feed manifests by title.
type CatalogFeedManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedManifestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCatalogFeedManifestReport(title string, items []*CatalogFeedManifest, clockValue clock.Clock) *CatalogFeedManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &CatalogFeedManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedManifestWorkflow moves catalog feed manifests through their life cycle and keeps a journal of
// what it did.
type CatalogFeedManifestWorkflow struct {
	Store     CatalogFeedManifestStore
	Validator *CatalogFeedManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CatalogFeedManifestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedManifestWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed manifest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CatalogFeedManifestWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed manifest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CatalogFeedManifestWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedManifestWorkflow(store CatalogFeedManifestStore, clockValue clock.Clock) *CatalogFeedManifestWorkflow {
	return &CatalogFeedManifestWorkflow{
		Store:     store,
		Validator: DefaultCatalogFeedManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeCatalogFeedManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CatalogFeedManifestBudgetFit counts how many amounts fit in a budget of 41354.0, in order.
func CatalogFeedManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41354.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCatalogFeedManifestCode puts a catalog feed manifest code in its canonical CFM- form.
func NormalizeCatalogFeedManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CFM-") {
		return clean
	}
	return fmt.Sprintf("CFM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CatalogFeedManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
