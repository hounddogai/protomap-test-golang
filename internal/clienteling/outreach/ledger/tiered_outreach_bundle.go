package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredOutreachBundleStatus where a tiered outreach bundle is in its life cycle.
type TieredOutreachBundleStatus string

const (
	TieredOutreachBundleStatusOpen     TieredOutreachBundleStatus = "open"
	TieredOutreachBundleStatusInReview TieredOutreachBundleStatus = "in_review"
	TieredOutreachBundleStatusResolved TieredOutreachBundleStatus = "resolved"
	TieredOutreachBundleStatusReopened TieredOutreachBundleStatus = "reopened"
	TieredOutreachBundleStatusArchived TieredOutreachBundleStatus = "archived"
)

// TieredOutreachBundle is a tiered outreach bundle. Its code is unique within a tenant.
type TieredOutreachBundle struct {
	Code            string
	Title           string
	WindowDays      int
	Active          bool
	Weight          float64
	Name            string
	DurationMinutes int
	DiscountRate    float64
	Status          TieredOutreachBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tob *TieredOutreachBundle) IsTerminal() bool {
	switch tob.Status {
	case TieredOutreachBundleStatusArchived:
		return true
	}
	return false
}

func (tob *TieredOutreachBundle) CanMoveTo(next TieredOutreachBundleStatus) bool {
	switch tob.Status {
	case TieredOutreachBundleStatusOpen:
		return next == TieredOutreachBundleStatusInReview
	case TieredOutreachBundleStatusInReview:
		switch next {
		case TieredOutreachBundleStatusResolved, TieredOutreachBundleStatusReopened:
			return true
		}
		return false
	case TieredOutreachBundleStatusResolved:
		return next == TieredOutreachBundleStatusReopened || next == TieredOutreachBundleStatusArchived
	case TieredOutreachBundleStatusReopened:
		return next == TieredOutreachBundleStatusArchived
	}
	return false
}

func (tob *TieredOutreachBundle) MoveTo(next TieredOutreachBundleStatus) error {
	if !tob.CanMoveTo(next) {
		return fmt.Errorf("tiered outreach bundle %v cannot move from %v to %v", tob.Code, tob.Status, next)
	}
	tob.Status = next
	return nil
}

func (tob *TieredOutreachBundle) Label() string {
	return fmt.Sprintf("%v / %v", tob.Code, tob.Title)
}

func (tob *TieredOutreachBundle) NetValue() float64 {
	return math.Round(float64(tob.DurationMinutes)*tob.Weight*100) / 100
}

func (tob *TieredOutreachBundle) Copy() *TieredOutreachBundle {
	return &TieredOutreachBundle{
		Code:            tob.Code,
		Title:           tob.Title,
		WindowDays:      tob.WindowDays,
		Active:          tob.Active,
		Weight:          tob.Weight,
		Name:            tob.Name,
		DurationMinutes: tob.DurationMinutes,
		DiscountRate:    tob.DiscountRate,
		Status:          tob.Status,
	}
}

func (tob *TieredOutreachBundle) GroupKey() string {
	return text.Normalize(tob.Title)
}

// NewTieredOutreachBundle starts a tiered outreach bundle in status open.
func NewTieredOutreachBundle(code string, title string) *TieredOutreachBundle {
	return &TieredOutreachBundle{
		Code:            code,
		Title:           title,
		WindowDays:      0,
		Active:          false,
		Weight:          0.0,
		Name:            "",
		DurationMinutes: 0,
		DiscountRate:    0.0,
		Status:          TieredOutreachBundleStatusOpen,
	}
}

// TieredOutreachBundleRule is a rule a tiered outreach bundle must pass. Check returns its problems, or none.
type TieredOutreachBundleRule interface {
	Check(item *TieredOutreachBundle) []string
}

type TieredOutreachBundleTitleLengthRule struct {
	MaxLength int
}

var _ TieredOutreachBundleRule = (*TieredOutreachBundleTitleLengthRule)(nil)

func (tobtlr *TieredOutreachBundleTitleLengthRule) Check(item *TieredOutreachBundle) []string {
	size := len(item.Title)
	if size > tobtlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tobtlr.MaxLength)}
	}
	return []string{}
}

type TieredOutreachBundleRequiredNameRule struct {
	Message string
}

var _ TieredOutreachBundleRule = (*TieredOutreachBundleRequiredNameRule)(nil)

func (tobrnr *TieredOutreachBundleRequiredNameRule) Check(item *TieredOutreachBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tobrnr.Message}
	}
	return []string{}
}

type TieredOutreachBundleRequiredTitleRule struct {
	Message string
}

var _ TieredOutreachBundleRule = (*TieredOutreachBundleRequiredTitleRule)(nil)

func (tobrtr *TieredOutreachBundleRequiredTitleRule) Check(item *TieredOutreachBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tobrtr.Message}
	}
	return []string{}
}

type TieredOutreachBundleNameLengthRule struct {
	MaxLength int
}

var _ TieredOutreachBundleRule = (*TieredOutreachBundleNameLengthRule)(nil)

func (tobnlr *TieredOutreachBundleNameLengthRule) Check(item *TieredOutreachBundle) []string {
	size := len(item.Name)
	if size > tobnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tobnlr.MaxLength)}
	}
	return []string{}
}

// TieredOutreachBundleValidator runs every rule of a tiered outreach bundle.
type TieredOutreachBundleValidator struct {
	Rules []TieredOutreachBundleRule
}

func (tobv *TieredOutreachBundleValidator) Validate(item *TieredOutreachBundle) []string {
	problems := []string{}
	for _, rule := range tobv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tobv *TieredOutreachBundleValidator) RequireValid(item *TieredOutreachBundle) error {
	problems := tobv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tobv *TieredOutreachBundleValidator) ValidateAll(items []*TieredOutreachBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tobv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredOutreachBundleValidator() *TieredOutreachBundleValidator {
	return &TieredOutreachBundleValidator{
		Rules: []TieredOutreachBundleRule{
			&TieredOutreachBundleTitleLengthRule{MaxLength: 1000},
			&TieredOutreachBundleRequiredNameRule{Message: "tiered outreach bundle needs this field"},
			&TieredOutreachBundleRequiredTitleRule{Message: "tiered outreach bundle needs an entry"},
			&TieredOutreachBundleNameLengthRule{MaxLength: 64},
		},
	}
}

// TieredOutreachBundleStore keeps tiered outreach bundles by code.
type TieredOutreachBundleStore interface {
	Find(code string) (*TieredOutreachBundle, bool)
	Save(item *TieredOutreachBundle)
	Remove(code string) bool
	List() []*TieredOutreachBundle
}

// MemoryTieredOutreachBundleStore keeps records in memory, in the order they were first saved.
type MemoryTieredOutreachBundleStore struct {
	Items map[string]*TieredOutreachBundle
	Order []string
}

var _ TieredOutreachBundleStore = (*MemoryTieredOutreachBundleStore)(nil)

func (m *MemoryTieredOutreachBundleStore) Find(code string) (*TieredOutreachBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredOutreachBundleStore) Save(item *TieredOutreachBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredOutreachBundleStore) Remove(code string) bool {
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

func (m *MemoryTieredOutreachBundleStore) List() []*TieredOutreachBundle {
	out := []*TieredOutreachBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredOutreachBundleStore() TieredOutreachBundleStore {
	return &MemoryTieredOutreachBundleStore{Items: map[string]*TieredOutreachBundle{}, Order: []string{}}
}

// CachedTieredOutreachBundleStore serves reads from a short-lived cache in front of another store.
type CachedTieredOutreachBundleStore struct {
	Inner  TieredOutreachBundleStore
	Cache  *cache.TTLCache[*TieredOutreachBundle]
	Hits   int
	Misses int
}

var _ TieredOutreachBundleStore = (*CachedTieredOutreachBundleStore)(nil)

func (c *CachedTieredOutreachBundleStore) Find(code string) (*TieredOutreachBundle, bool) {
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

func (c *CachedTieredOutreachBundleStore) Save(item *TieredOutreachBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredOutreachBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredOutreachBundleStore) List() []*TieredOutreachBundle {
	return c.Inner.List()
}

func NewCachedTieredOutreachBundleStore(inner TieredOutreachBundleStore, ttl int, clockValue clock.Clock) TieredOutreachBundleStore {
	return &CachedTieredOutreachBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredOutreachBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredOutreachBundleQuery selects tiered outreach bundles. Empty fields match all.
type TieredOutreachBundleQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (tobq *TieredOutreachBundleQuery) Matches(item *TieredOutreachBundle) bool {
	if tobq.Title != "" && text.Normalize(item.Title) != text.Normalize(tobq.Title) {
		return false
	}
	if item.DiscountRate < tobq.MinDiscountRate {
		return false
	}
	if len(tobq.Statuses) > 0 && !slices.Contains(tobq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tobq *TieredOutreachBundleQuery) Apply(items []*TieredOutreachBundle) []*TieredOutreachBundle {
	matched := collections.Filter(items, func(candidate *TieredOutreachBundle) bool { return tobq.Matches(candidate) })
	if tobq.Limit > 0 && len(matched) > tobq.Limit {
		return collections.Take(matched, tobq.Limit)
	}
	return matched
}

func FindTieredOutreachBundles(store TieredOutreachBundleStore, query *TieredOutreachBundleQuery) []*TieredOutreachBundle {
	return query.Apply(store.List())
}

// TieredOutreachBundleView how screens and exports show a tiered outreach bundle.
type TieredOutreachBundleView struct {
	CodeText        string
	Title           string
	WindowDays      string
	ActiveText      string
	Weight          string
	Name            string
	DurationMinutes string
	DiscountRate    string
	StatusLabel     string
}

func ToTieredOutreachBundleView(item *TieredOutreachBundle) *TieredOutreachBundleView {
	return &TieredOutreachBundleView{
		CodeText:        item.Code,
		Title:           item.Title,
		WindowDays:      strconv.Itoa(item.WindowDays),
		ActiveText:      fmt.Sprintf("%v", item.Active),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredOutreachBundleViews(items []*TieredOutreachBundle) []*TieredOutreachBundleView {
	views := []*TieredOutreachBundleView{}
	for _, item := range items {
		views = append(views, ToTieredOutreachBundleView(item))
	}
	return views
}

func SumTieredOutreachBundleView(view *TieredOutreachBundleView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedWindowDays) + parsedWeight + float64(parsedDurationMinutes), nil
}

// TieredOutreachBundleCoordinator moves tiered outreach bundles through their life cycle and keeps a journal
// of what it did.
type TieredOutreachBundleCoordinator struct {
	Store     TieredOutreachBundleStore
	Validator *TieredOutreachBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (tobc *TieredOutreachBundleCoordinator) note(message string) {
	tobc.Journal = append(tobc.Journal, fmt.Sprintf("%v %v", tobc.Clock.Now(), message))
}

func (tobc *TieredOutreachBundleCoordinator) Submit(code string) error {
	item, ok := tobc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered outreach bundle %v not found", code)
	}
	if err := tobc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredOutreachBundleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tobc.Store.Save(item)
	tobc.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (tobc *TieredOutreachBundleCoordinator) Complete(code string, reason string) error {
	item, ok := tobc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered outreach bundle %v not found", code)
	}
	if item.IsTerminal() {
		tobc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredOutreachBundleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tobc.Store.Save(item)
	tobc.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (tobc *TieredOutreachBundleCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range tobc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tobc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tobc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredOutreachBundleCoordinator(store TieredOutreachBundleStore, clockValue clock.Clock) *TieredOutreachBundleCoordinator {
	return &TieredOutreachBundleCoordinator{
		Store:     store,
		Validator: DefaultTieredOutreachBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeTieredOutreachBundle runs the default retry policy against a probe that succeeds late.
func ProbeTieredOutreachBundle() int {
	policy := retry.DefaultPolicy("tiered-outreach-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeTieredOutreachBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredOutreachBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
