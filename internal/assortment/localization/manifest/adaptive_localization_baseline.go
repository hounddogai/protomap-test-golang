package manifest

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

// AdaptiveLocalizationBaselineStatus where a adaptive localization baseline is in its life cycle.
type AdaptiveLocalizationBaselineStatus string

const (
	AdaptiveLocalizationBaselineStatusCreated   AdaptiveLocalizationBaselineStatus = "created"
	AdaptiveLocalizationBaselineStatusValidated AdaptiveLocalizationBaselineStatus = "validated"
	AdaptiveLocalizationBaselineStatusPublished AdaptiveLocalizationBaselineStatus = "published"
	AdaptiveLocalizationBaselineStatusRetired   AdaptiveLocalizationBaselineStatus = "retired"
)

// AdaptiveLocalizationBaseline is a adaptive localization baseline. Its code is unique within a tenant.
type AdaptiveLocalizationBaseline struct {
	Code         string
	Name         string
	Priority     int
	Phone        string
	Title        string
	Score        float64
	Active       bool
	MarginRate   float64
	ReorderPoint int
	Label        string
	Retries      int
	Status       AdaptiveLocalizationBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveLocalizationBaseline) IsTerminal() bool {
	switch a.Status {
	case AdaptiveLocalizationBaselineStatusRetired:
		return true
	}
	return false
}

func (a *AdaptiveLocalizationBaseline) CanMoveTo(next AdaptiveLocalizationBaselineStatus) bool {
	switch a.Status {
	case AdaptiveLocalizationBaselineStatusCreated:
		switch next {
		case AdaptiveLocalizationBaselineStatusPublished, AdaptiveLocalizationBaselineStatusRetired:
			return true
		}
		return false
	case AdaptiveLocalizationBaselineStatusValidated:
		return next == AdaptiveLocalizationBaselineStatusPublished
	case AdaptiveLocalizationBaselineStatusPublished:
		return next == AdaptiveLocalizationBaselineStatusRetired
	}
	return false
}

func (a *AdaptiveLocalizationBaseline) MoveTo(next AdaptiveLocalizationBaselineStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive localization baseline %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveLocalizationBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AdaptiveLocalizationBaseline) ProjectedVolume() float64 {
	return math.Round((a.Score-float64(a.Priority))*100) / 100
}

func (a *AdaptiveLocalizationBaseline) Copy() *AdaptiveLocalizationBaseline {
	return &AdaptiveLocalizationBaseline{
		Code:         a.Code,
		Name:         a.Name,
		Priority:     a.Priority,
		Phone:        a.Phone,
		Title:        a.Title,
		Score:        a.Score,
		Active:       a.Active,
		MarginRate:   a.MarginRate,
		ReorderPoint: a.ReorderPoint,
		Label:        a.Label,
		Retries:      a.Retries,
		Status:       a.Status,
	}
}

func (a *AdaptiveLocalizationBaseline) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveLocalizationBaseline starts a adaptive localization baseline in status created.
func NewAdaptiveLocalizationBaseline(code string, name string) *AdaptiveLocalizationBaseline {
	return &AdaptiveLocalizationBaseline{
		Code:         code,
		Name:         name,
		Priority:     0,
		Phone:        "",
		Title:        "",
		Score:        0.0,
		Active:       false,
		MarginRate:   0.0,
		ReorderPoint: 0,
		Label:        "",
		Retries:      0,
		Status:       AdaptiveLocalizationBaselineStatusCreated,
	}
}

// AdaptiveLocalizationBaselineRule is a rule a adaptive localization baseline must pass. Check returns its
// problems, or none.
type AdaptiveLocalizationBaselineRule interface {
	Check(item *AdaptiveLocalizationBaseline) []string
}

type AdaptiveLocalizationBaselineTitleLengthRule struct {
	MaxLength int
}

var _ AdaptiveLocalizationBaselineRule = (*AdaptiveLocalizationBaselineTitleLengthRule)(nil)

func (a *AdaptiveLocalizationBaselineTitleLengthRule) Check(item *AdaptiveLocalizationBaseline) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveLocalizationBaselineRequiredCodeRule struct {
	Message string
}

var _ AdaptiveLocalizationBaselineRule = (*AdaptiveLocalizationBaselineRequiredCodeRule)(nil)

func (a *AdaptiveLocalizationBaselineRequiredCodeRule) Check(item *AdaptiveLocalizationBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveLocalizationBaselineCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveLocalizationBaselineRule = (*AdaptiveLocalizationBaselineCodeLengthRule)(nil)

func (a *AdaptiveLocalizationBaselineCodeLengthRule) Check(item *AdaptiveLocalizationBaseline) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveLocalizationBaselineRequiredPhoneRule struct {
	Message string
}

var _ AdaptiveLocalizationBaselineRule = (*AdaptiveLocalizationBaselineRequiredPhoneRule)(nil)

func (a *AdaptiveLocalizationBaselineRequiredPhoneRule) Check(item *AdaptiveLocalizationBaseline) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveLocalizationBaselineValidator runs every rule of a adaptive localization baseline.
type AdaptiveLocalizationBaselineValidator struct {
	Rules []AdaptiveLocalizationBaselineRule
}

func (a *AdaptiveLocalizationBaselineValidator) Validate(item *AdaptiveLocalizationBaseline) []string {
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

func (a *AdaptiveLocalizationBaselineValidator) RequireValid(item *AdaptiveLocalizationBaseline) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveLocalizationBaselineValidator) ValidateAll(items []*AdaptiveLocalizationBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveLocalizationBaselineValidator() *AdaptiveLocalizationBaselineValidator {
	return &AdaptiveLocalizationBaselineValidator{
		Rules: []AdaptiveLocalizationBaselineRule{
			&AdaptiveLocalizationBaselineTitleLengthRule{MaxLength: 16},
			&AdaptiveLocalizationBaselineRequiredCodeRule{
				Message: "adaptive localization baseline needs this field",
			},
			&AdaptiveLocalizationBaselineCodeLengthRule{MaxLength: 86400},
			&AdaptiveLocalizationBaselineRequiredPhoneRule{
				Message: "adaptive localization baseline needs an entry",
			},
		},
	}
}

// AdaptiveLocalizationBaselineStore keeps adaptive localization baselines by code.
type AdaptiveLocalizationBaselineStore interface {
	Find(code string) (*AdaptiveLocalizationBaseline, bool)
	Save(item *AdaptiveLocalizationBaseline)
	Remove(code string) bool
	List() []*AdaptiveLocalizationBaseline
}

// MemoryAdaptiveLocalizationBaselineStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveLocalizationBaselineStore struct {
	Items map[string]*AdaptiveLocalizationBaseline
	Order []string
}

var _ AdaptiveLocalizationBaselineStore = (*MemoryAdaptiveLocalizationBaselineStore)(nil)

func (m *MemoryAdaptiveLocalizationBaselineStore) Find(code string) (*AdaptiveLocalizationBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveLocalizationBaselineStore) Save(item *AdaptiveLocalizationBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveLocalizationBaselineStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveLocalizationBaselineStore) List() []*AdaptiveLocalizationBaseline {
	out := []*AdaptiveLocalizationBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveLocalizationBaselineStore() AdaptiveLocalizationBaselineStore {
	return &MemoryAdaptiveLocalizationBaselineStore{
		Items: map[string]*AdaptiveLocalizationBaseline{},
		Order: []string{},
	}
}

// CachedAdaptiveLocalizationBaselineStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveLocalizationBaselineStore struct {
	Inner  AdaptiveLocalizationBaselineStore
	Cache  *cache.TTLCache[*AdaptiveLocalizationBaseline]
	Hits   int
	Misses int
}

var _ AdaptiveLocalizationBaselineStore = (*CachedAdaptiveLocalizationBaselineStore)(nil)

func (c *CachedAdaptiveLocalizationBaselineStore) Find(code string) (*AdaptiveLocalizationBaseline, bool) {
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

func (c *CachedAdaptiveLocalizationBaselineStore) Save(item *AdaptiveLocalizationBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveLocalizationBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveLocalizationBaselineStore) List() []*AdaptiveLocalizationBaseline {
	return c.Inner.List()
}

func NewCachedAdaptiveLocalizationBaselineStore(inner AdaptiveLocalizationBaselineStore, ttl int, clockValue clock.Clock) AdaptiveLocalizationBaselineStore {
	return &CachedAdaptiveLocalizationBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveLocalizationBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveLocalizationBaselineQuery selects adaptive localization baselines. Empty fields match all.
type AdaptiveLocalizationBaselineQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (a *AdaptiveLocalizationBaselineQuery) Matches(item *AdaptiveLocalizationBaseline) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Score < a.MinScore {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveLocalizationBaselineQuery) Apply(items []*AdaptiveLocalizationBaseline) []*AdaptiveLocalizationBaseline {
	matched := collections.Filter(items, func(candidate *AdaptiveLocalizationBaseline) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveLocalizationBaselines(store AdaptiveLocalizationBaselineStore, query *AdaptiveLocalizationBaselineQuery) []*AdaptiveLocalizationBaseline {
	return query.Apply(store.List())
}

// AdaptiveLocalizationBaselineView how screens and exports show a adaptive localization baseline.
type AdaptiveLocalizationBaselineView struct {
	CodeText     string
	Name         string
	Priority     string
	Phone        string
	Title        string
	Score        string
	Active       string
	MarginRate   string
	ReorderPoint string
	LabelText    string
	Retries      string
	StatusLabel  string
}

func ToAdaptiveLocalizationBaselineView(item *AdaptiveLocalizationBaseline) *AdaptiveLocalizationBaselineView {
	return &AdaptiveLocalizationBaselineView{
		CodeText:     item.Code,
		Name:         item.Name,
		Priority:     strconv.Itoa(item.Priority),
		Phone:        item.Phone,
		Title:        text.Truncate(item.Title, 80),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		LabelText:    item.Label,
		Retries:      strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveLocalizationBaselineViews(items []*AdaptiveLocalizationBaseline) []*AdaptiveLocalizationBaselineView {
	views := []*AdaptiveLocalizationBaselineView{}
	for _, item := range items {
		views = append(views, ToAdaptiveLocalizationBaselineView(item))
	}
	return views
}

func SumAdaptiveLocalizationBaselineView(view *AdaptiveLocalizationBaselineView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedPriority) + parsedScore + parsedMarginRate, nil
}

// AdaptiveLocalizationBaselineReport totals of adaptive localization baselines by name.
type AdaptiveLocalizationBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveLocalizationBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveLocalizationBaselineReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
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

func BuildAdaptiveLocalizationBaselineReport(title string, items []*AdaptiveLocalizationBaseline, clockValue clock.Clock) *AdaptiveLocalizationBaselineReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveLocalizationBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveLocalizationBaseline) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveLocalizationBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveLocalizationBaselineWorkflow moves adaptive localization baselines through their life cycle and
// keeps a journal of what it did.
type AdaptiveLocalizationBaselineWorkflow struct {
	Store     AdaptiveLocalizationBaselineStore
	Validator *AdaptiveLocalizationBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveLocalizationBaselineWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveLocalizationBaselineWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive localization baseline %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveLocalizationBaselineStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (a *AdaptiveLocalizationBaselineWorkflow) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive localization baseline %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveLocalizationBaselineStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (a *AdaptiveLocalizationBaselineWorkflow) Scan(cutoff int) int {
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

func NewAdaptiveLocalizationBaselineWorkflow(store AdaptiveLocalizationBaselineStore, clockValue clock.Clock) *AdaptiveLocalizationBaselineWorkflow {
	return &AdaptiveLocalizationBaselineWorkflow{
		Store:     store,
		Validator: DefaultAdaptiveLocalizationBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyAdaptiveLocalizationBaseline names the band a adaptive localization baseline score falls in.
func ClassifyAdaptiveLocalizationBaseline(score float64) string {
	if score < 16.9 {
		return "minimal"
	}
	if score < 34.6 {
		return "critical"
	}
	return "high"
}

func AdaptiveLocalizationBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
