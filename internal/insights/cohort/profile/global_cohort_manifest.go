package profile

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

// GlobalCohortManifestStatus where a global cohort manifest is in its life cycle.
type GlobalCohortManifestStatus string

const (
	GlobalCohortManifestStatusRequested GlobalCohortManifestStatus = "requested"
	GlobalCohortManifestStatusGranted   GlobalCohortManifestStatus = "granted"
	GlobalCohortManifestStatusRevoked   GlobalCohortManifestStatus = "revoked"
	GlobalCohortManifestStatusExpired   GlobalCohortManifestStatus = "expired"
)

// GlobalCohortManifest is a global cohort manifest. Its code is unique within a tenant.
type GlobalCohortManifest struct {
	Code      string
	Title     string
	Unit      string
	ExpiresAt int
	CreatedAt int
	Tags      []string
	Version   int
	VendorID  string
	Status    GlobalCohortManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCohortManifest) IsTerminal() bool {
	switch g.Status {
	case GlobalCohortManifestStatusExpired:
		return true
	}
	return false
}

func (g *GlobalCohortManifest) CanMoveTo(next GlobalCohortManifestStatus) bool {
	switch g.Status {
	case GlobalCohortManifestStatusRequested:
		switch next {
		case GlobalCohortManifestStatusRevoked:
			return true
		}
		return false
	case GlobalCohortManifestStatusGranted:
		return next == GlobalCohortManifestStatusRevoked || next == GlobalCohortManifestStatusExpired
	case GlobalCohortManifestStatusRevoked:
		return next == GlobalCohortManifestStatusExpired
	}
	return false
}

func (g *GlobalCohortManifest) MoveTo(next GlobalCohortManifestStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global cohort manifest %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.ExpiresAt = int(time.Now().Unix())
	g.Version += 1
	return nil
}

func (g *GlobalCohortManifest) Label() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Title)
}

func (g *GlobalCohortManifest) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalCohortManifest) EffectiveLoad() float64 {
	return math.Round((float64(g.ExpiresAt)-float64(g.CreatedAt))*100) / 100
}

func (g *GlobalCohortManifest) Copy() *GlobalCohortManifest {
	return &GlobalCohortManifest{
		Code:      g.Code,
		Title:     g.Title,
		Unit:      g.Unit,
		ExpiresAt: g.ExpiresAt,
		CreatedAt: g.CreatedAt,
		Tags:      g.Tags,
		Version:   g.Version,
		VendorID:  g.VendorID,
		Status:    g.Status,
	}
}

func (g *GlobalCohortManifest) GroupKey() string {
	return text.Normalize(g.Unit)
}

// NewGlobalCohortManifest starts a global cohort manifest in status requested.
func NewGlobalCohortManifest(code string, title string) *GlobalCohortManifest {
	return &GlobalCohortManifest{
		Code:      code,
		Title:     title,
		Unit:      "",
		ExpiresAt: 0,
		CreatedAt: 0,
		Tags:      []string{},
		Version:   0,
		VendorID:  "",
		Status:    GlobalCohortManifestStatusRequested,
	}
}

// GlobalCohortManifestRule is a rule a global cohort manifest must pass. Check returns its problems, or none.
type GlobalCohortManifestRule interface {
	Check(item *GlobalCohortManifest) []string
}

type GlobalCohortManifestAllowedUnitRule struct {
	Allowed []string
}

var _ GlobalCohortManifestRule = (*GlobalCohortManifestAllowedUnitRule)(nil)

func (g *GlobalCohortManifestAllowedUnitRule) Check(item *GlobalCohortManifest) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is inconsistent", item.Unit)}
	}
	return []string{}
}

type GlobalCohortManifestRequiredVendorIDRule struct {
	Message string
}

var _ GlobalCohortManifestRule = (*GlobalCohortManifestRequiredVendorIDRule)(nil)

func (g *GlobalCohortManifestRequiredVendorIDRule) Check(item *GlobalCohortManifest) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCohortManifestExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ GlobalCohortManifestRule = (*GlobalCohortManifestExpiresAtRangeRule)(nil)

func (g *GlobalCohortManifestExpiresAtRangeRule) Check(item *GlobalCohortManifest) []string {
	value := item.ExpiresAt
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalCohortManifestValidator runs every rule of a global cohort manifest.
type GlobalCohortManifestValidator struct {
	Rules []GlobalCohortManifestRule
}

func (g *GlobalCohortManifestValidator) Validate(item *GlobalCohortManifest) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCohortManifestValidator) RequireValid(item *GlobalCohortManifest) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCohortManifestValidator) ValidateAll(items []*GlobalCohortManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCohortManifestValidator() *GlobalCohortManifestValidator {
	return &GlobalCohortManifestValidator{
		Rules: []GlobalCohortManifestRule{
			&GlobalCohortManifestAllowedUnitRule{Allowed: []string{"legacy", "primary", "fallback"}},
			&GlobalCohortManifestRequiredVendorIDRule{Message: "global cohort manifest needs this field"},
			&GlobalCohortManifestExpiresAtRangeRule{Min: 16, Max: 3600},
		},
	}
}

// GlobalCohortManifestStore keeps global cohort manifests by code.
type GlobalCohortManifestStore interface {
	Find(code string) (*GlobalCohortManifest, bool)
	Save(item *GlobalCohortManifest)
	Remove(code string) bool
	List() []*GlobalCohortManifest
}

// MemoryGlobalCohortManifestStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCohortManifestStore struct {
	Items map[string]*GlobalCohortManifest
	Order []string
}

var _ GlobalCohortManifestStore = (*MemoryGlobalCohortManifestStore)(nil)

func (m *MemoryGlobalCohortManifestStore) Find(code string) (*GlobalCohortManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCohortManifestStore) Save(item *GlobalCohortManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCohortManifestStore) Remove(code string) bool {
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

func (m *MemoryGlobalCohortManifestStore) List() []*GlobalCohortManifest {
	out := []*GlobalCohortManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCohortManifestStore() GlobalCohortManifestStore {
	return &MemoryGlobalCohortManifestStore{Items: map[string]*GlobalCohortManifest{}, Order: []string{}}
}

// CachedGlobalCohortManifestStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCohortManifestStore struct {
	Inner  GlobalCohortManifestStore
	Cache  *cache.TTLCache[*GlobalCohortManifest]
	Hits   int
	Misses int
}

var _ GlobalCohortManifestStore = (*CachedGlobalCohortManifestStore)(nil)

func (c *CachedGlobalCohortManifestStore) Find(code string) (*GlobalCohortManifest, bool) {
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

func (c *CachedGlobalCohortManifestStore) Save(item *GlobalCohortManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCohortManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCohortManifestStore) List() []*GlobalCohortManifest {
	return c.Inner.List()
}

func NewCachedGlobalCohortManifestStore(inner GlobalCohortManifestStore, ttl int, clockValue clock.Clock) GlobalCohortManifestStore {
	return &CachedGlobalCohortManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCohortManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCohortManifestQuery selects global cohort manifests. Empty fields match all.
type GlobalCohortManifestQuery struct {
	Unit       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (g *GlobalCohortManifestQuery) Matches(item *GlobalCohortManifest) bool {
	if g.Unit != "" && text.Normalize(item.Unit) != text.Normalize(g.Unit) {
		return false
	}
	if item.Version < g.MinVersion {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCohortManifestQuery) Apply(items []*GlobalCohortManifest) []*GlobalCohortManifest {
	matched := collections.Filter(items, func(candidate *GlobalCohortManifest) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCohortManifests(store GlobalCohortManifestStore, query *GlobalCohortManifestQuery) []*GlobalCohortManifest {
	return query.Apply(store.List())
}

// GlobalCohortManifestView how screens and exports show a global cohort manifest.
type GlobalCohortManifestView struct {
	Code          string
	Title         string
	Unit          string
	ExpiresAt     string
	CreatedAtText string
	VersionText   string
	VendorID      string
	StatusLabel   string
}

func ToGlobalCohortManifestView(item *GlobalCohortManifest) *GlobalCohortManifestView {
	return &GlobalCohortManifestView{
		Code:          item.Code,
		Title:         item.Title,
		Unit:          item.Unit,
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		VersionText:   strconv.Itoa(item.Version),
		VendorID:      text.Truncate(item.VendorID, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCohortManifestViews(items []*GlobalCohortManifest) []*GlobalCohortManifestView {
	views := []*GlobalCohortManifestView{}
	for _, item := range items {
		views = append(views, ToGlobalCohortManifestView(item))
	}
	return views
}

func SumGlobalCohortManifestView(view *GlobalCohortManifestView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedCreatedAt) + float64(parsedVersion), nil
}

// GlobalCohortManifestReport totals of global cohort manifests by unit.
type GlobalCohortManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCohortManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCohortManifestReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCohortManifestReport(title string, items []*GlobalCohortManifest, clockValue clock.Clock) *GlobalCohortManifestReport {
	groups := collections.GroupBy(items, func(entry *GlobalCohortManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalCohortManifest) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalCohortManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalCohortManifestCoordinator moves global cohort manifests through their life cycle and keeps a journal
// of what it did.
type GlobalCohortManifestCoordinator struct {
	Store     GlobalCohortManifestStore
	Validator *GlobalCohortManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalCohortManifestCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCohortManifestCoordinator) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cohort manifest %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCohortManifestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (g *GlobalCohortManifestCoordinator) Complete(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cohort manifest %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCohortManifestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (g *GlobalCohortManifestCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewGlobalCohortManifestCoordinator(store GlobalCohortManifestStore, clockValue clock.Clock) *GlobalCohortManifestCoordinator {
	return &GlobalCohortManifestCoordinator{
		Store:     store,
		Validator: DefaultGlobalCohortManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeGlobalCohortManifest runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCohortManifest() int {
	policy := retry.DefaultPolicy("global-cohort-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeGlobalCohortManifestCode puts a global cohort manifest code in its canonical GCM- form.
func NormalizeGlobalCohortManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GCM-") {
		return clean
	}
	return fmt.Sprintf("GCM-%v", strings.ReplaceAll(clean, " ", "-"))
}
