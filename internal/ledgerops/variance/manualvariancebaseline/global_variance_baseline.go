// Package manualvariancebaseline holds the global variance baseline records of ledgerops's variance work, and
// the rules, stores, and calculations around them.
package manualvariancebaseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalVarianceBaselineStatus where a global variance baseline is in its life cycle.
type GlobalVarianceBaselineStatus string

const (
	GlobalVarianceBaselineStatusNew     GlobalVarianceBaselineStatus = "new"
	GlobalVarianceBaselineStatusQueued  GlobalVarianceBaselineStatus = "queued"
	GlobalVarianceBaselineStatusRunning GlobalVarianceBaselineStatus = "running"
	GlobalVarianceBaselineStatusDone    GlobalVarianceBaselineStatus = "done"
	GlobalVarianceBaselineStatusFailed  GlobalVarianceBaselineStatus = "failed"
)

// GlobalVarianceBaseline is a global variance baseline. Its code is unique within a tenant.
type GlobalVarianceBaseline struct {
	Code         string
	Title        string
	Attempts     int
	Version      int
	Weight       float64
	Summary      string
	OwnerID      string
	Margin       float64
	Score        float64
	Capacity     int
	LeadTimeDays int
	Status       GlobalVarianceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalVarianceBaseline) IsTerminal() bool {
	switch g.Status {
	case GlobalVarianceBaselineStatusFailed:
		return true
	}
	return false
}

func (g *GlobalVarianceBaseline) CanMoveTo(next GlobalVarianceBaselineStatus) bool {
	switch g.Status {
	case GlobalVarianceBaselineStatusNew:
		return next == GlobalVarianceBaselineStatusQueued || next == GlobalVarianceBaselineStatusRunning
	case GlobalVarianceBaselineStatusQueued:
		return next == GlobalVarianceBaselineStatusRunning || next == GlobalVarianceBaselineStatusFailed
	case GlobalVarianceBaselineStatusRunning:
		return next == GlobalVarianceBaselineStatusDone || next == GlobalVarianceBaselineStatusFailed
	case GlobalVarianceBaselineStatusDone:
		switch next {
		case GlobalVarianceBaselineStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalVarianceBaseline) MoveTo(next GlobalVarianceBaselineStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global variance baseline %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Version += 1
	return nil
}

func (g *GlobalVarianceBaseline) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Title)
}

func (g *GlobalVarianceBaseline) WeightedTotal() float64 {
	return math.Round((float64(g.Capacity)+g.Weight)*100) / 100
}

func (g *GlobalVarianceBaseline) Copy() *GlobalVarianceBaseline {
	return &GlobalVarianceBaseline{
		Code:         g.Code,
		Title:        g.Title,
		Attempts:     g.Attempts,
		Version:      g.Version,
		Weight:       g.Weight,
		Summary:      g.Summary,
		OwnerID:      g.OwnerID,
		Margin:       g.Margin,
		Score:        g.Score,
		Capacity:     g.Capacity,
		LeadTimeDays: g.LeadTimeDays,
		Status:       g.Status,
	}
}

func (g *GlobalVarianceBaseline) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalVarianceBaseline starts a global variance baseline in status new.
func NewGlobalVarianceBaseline(code string, title string) *GlobalVarianceBaseline {
	return &GlobalVarianceBaseline{
		Code:         code,
		Title:        title,
		Attempts:     0,
		Version:      0,
		Weight:       0.0,
		Summary:      "",
		OwnerID:      "",
		Margin:       0.0,
		Score:        0.0,
		Capacity:     0,
		LeadTimeDays: 0,
		Status:       GlobalVarianceBaselineStatusNew,
	}
}

// GlobalVarianceBaselineRule is a rule a global variance baseline must pass. Check returns its problems, or
// none.
type GlobalVarianceBaselineRule interface {
	Check(item *GlobalVarianceBaseline) []string
}

type GlobalVarianceBaselineCodeLengthRule struct {
	MaxLength int
}

var _ GlobalVarianceBaselineRule = (*GlobalVarianceBaselineCodeLengthRule)(nil)

func (g *GlobalVarianceBaselineCodeLengthRule) Check(item *GlobalVarianceBaseline) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalVarianceBaselineRequiredCodeRule struct {
	Message string
}

var _ GlobalVarianceBaselineRule = (*GlobalVarianceBaselineRequiredCodeRule)(nil)

func (g *GlobalVarianceBaselineRequiredCodeRule) Check(item *GlobalVarianceBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalVarianceBaselineAttemptsRangeRule struct {
	Min int
	Max int
}

var _ GlobalVarianceBaselineRule = (*GlobalVarianceBaselineAttemptsRangeRule)(nil)

func (g *GlobalVarianceBaselineAttemptsRangeRule) Check(item *GlobalVarianceBaseline) []string {
	value := item.Attempts
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalVarianceBaselineCodePrefixRule struct {
	Prefix string
}

var _ GlobalVarianceBaselineRule = (*GlobalVarianceBaselineCodePrefixRule)(nil)

func (g *GlobalVarianceBaselineCodePrefixRule) Check(item *GlobalVarianceBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalVarianceBaselineValidator runs every rule of a global variance baseline.
type GlobalVarianceBaselineValidator struct {
	Rules []GlobalVarianceBaselineRule
}

func (g *GlobalVarianceBaselineValidator) Validate(item *GlobalVarianceBaseline) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalVarianceBaselineValidator) RequireValid(item *GlobalVarianceBaseline) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalVarianceBaselineValidator) ValidateAll(items []*GlobalVarianceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalVarianceBaselineValidator() *GlobalVarianceBaselineValidator {
	return &GlobalVarianceBaselineValidator{
		Rules: []GlobalVarianceBaselineRule{
			&GlobalVarianceBaselineCodeLengthRule{MaxLength: 3600},
			&GlobalVarianceBaselineRequiredCodeRule{Message: "global variance baseline needs this field"},
			&GlobalVarianceBaselineAttemptsRangeRule{Min: 64, Max: 86400},
			&GlobalVarianceBaselineCodePrefixRule{Prefix: "X"},
		},
	}
}

// GlobalVarianceBaselineStore keeps global variance baselines by code.
type GlobalVarianceBaselineStore interface {
	Find(code string) (*GlobalVarianceBaseline, bool)
	Save(item *GlobalVarianceBaseline)
	Remove(code string) bool
	List() []*GlobalVarianceBaseline
}

// MemoryGlobalVarianceBaselineStore keeps records in memory, in the order they were first saved.
type MemoryGlobalVarianceBaselineStore struct {
	Items map[string]*GlobalVarianceBaseline
	Order []string
}

var _ GlobalVarianceBaselineStore = (*MemoryGlobalVarianceBaselineStore)(nil)

func (m *MemoryGlobalVarianceBaselineStore) Find(code string) (*GlobalVarianceBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalVarianceBaselineStore) Save(item *GlobalVarianceBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalVarianceBaselineStore) Remove(code string) bool {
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

func (m *MemoryGlobalVarianceBaselineStore) List() []*GlobalVarianceBaseline {
	out := []*GlobalVarianceBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalVarianceBaselineStore() GlobalVarianceBaselineStore {
	return &MemoryGlobalVarianceBaselineStore{Items: map[string]*GlobalVarianceBaseline{}, Order: []string{}}
}

// CachedGlobalVarianceBaselineStore serves reads from a short-lived cache in front of another store.
type CachedGlobalVarianceBaselineStore struct {
	Inner  GlobalVarianceBaselineStore
	Cache  *cache.TTLCache[*GlobalVarianceBaseline]
	Hits   int
	Misses int
}

var _ GlobalVarianceBaselineStore = (*CachedGlobalVarianceBaselineStore)(nil)

func (c *CachedGlobalVarianceBaselineStore) Find(code string) (*GlobalVarianceBaseline, bool) {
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

func (c *CachedGlobalVarianceBaselineStore) Save(item *GlobalVarianceBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalVarianceBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalVarianceBaselineStore) List() []*GlobalVarianceBaseline {
	return c.Inner.List()
}

func NewCachedGlobalVarianceBaselineStore(inner GlobalVarianceBaselineStore, ttl int, clockValue clock.Clock) GlobalVarianceBaselineStore {
	return &CachedGlobalVarianceBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalVarianceBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalVarianceBaselineQuery selects global variance baselines. Empty fields match all.
type GlobalVarianceBaselineQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (g *GlobalVarianceBaselineQuery) Matches(item *GlobalVarianceBaseline) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.Attempts < g.MinAttempts {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalVarianceBaselineQuery) Apply(items []*GlobalVarianceBaseline) []*GlobalVarianceBaseline {
	matched := collections.Filter(items, func(candidate *GlobalVarianceBaseline) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalVarianceBaselines(store GlobalVarianceBaselineStore, query *GlobalVarianceBaselineQuery) []*GlobalVarianceBaseline {
	return query.Apply(store.List())
}

// GlobalVarianceBaselineView how screens and exports show a global variance baseline.
type GlobalVarianceBaselineView struct {
	Code         string
	Title        string
	Attempts     string
	VersionText  string
	Weight       string
	Summary      string
	OwnerID      string
	Margin       string
	ScoreText    string
	Capacity     string
	LeadTimeDays string
	StatusLabel  string
}

func ToGlobalVarianceBaselineView(item *GlobalVarianceBaseline) *GlobalVarianceBaselineView {
	return &GlobalVarianceBaselineView{
		Code:         item.Code,
		Title:        item.Title,
		Attempts:     strconv.Itoa(item.Attempts),
		VersionText:  strconv.Itoa(item.Version),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Summary:      item.Summary,
		OwnerID:      item.OwnerID,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Capacity:     strconv.Itoa(item.Capacity),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalVarianceBaselineViews(items []*GlobalVarianceBaseline) []*GlobalVarianceBaselineView {
	views := []*GlobalVarianceBaselineView{}
	for _, item := range items {
		views = append(views, ToGlobalVarianceBaselineView(item))
	}
	return views
}

func SumGlobalVarianceBaselineView(view *GlobalVarianceBaselineView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedVersion) + parsedWeight, nil
}

// GlobalVarianceBaselineDesk moves global variance baselines through their life cycle and keeps a journal of
// what it did.
type GlobalVarianceBaselineDesk struct {
	Store     GlobalVarianceBaselineStore
	Validator *GlobalVarianceBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalVarianceBaselineDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalVarianceBaselineDesk) Start(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global variance baseline %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalVarianceBaselineStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalVarianceBaselineDesk) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global variance baseline %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalVarianceBaselineStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalVarianceBaselineDesk) Audit(cutoff int) int {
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

func NewGlobalVarianceBaselineDesk(store GlobalVarianceBaselineStore, clockValue clock.Clock) *GlobalVarianceBaselineDesk {
	return &GlobalVarianceBaselineDesk{
		Store:     store,
		Validator: DefaultGlobalVarianceBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeGlobalVarianceBaselineCode puts a global variance baseline code in its canonical GVB- form.
func NormalizeGlobalVarianceBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GVB-") {
		return clean
	}
	return fmt.Sprintf("GVB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeGlobalVarianceBaseline runs the default retry policy against a probe that succeeds late.
func ProbeGlobalVarianceBaseline() int {
	policy := retry.DefaultPolicy("global-variance-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyGlobalVarianceBaseline names the band a global variance baseline score falls in.
func ClassifyGlobalVarianceBaseline(score float64) string {
	if score < 6.8 {
		return "critical"
	}
	if score < 28.4 {
		return "low"
	}
	if score < 42.1 {
		return "high"
	}
	return "medium"
}

func MergeGlobalVarianceBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
