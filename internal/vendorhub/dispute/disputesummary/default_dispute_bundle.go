package disputesummary

import (
	"fmt"
	"maps"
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

// DefaultDisputeBundleStatus where a default dispute bundle is in its life cycle.
type DefaultDisputeBundleStatus string

const (
	DefaultDisputeBundleStatusDraft     DefaultDisputeBundleStatus = "draft"
	DefaultDisputeBundleStatusPending   DefaultDisputeBundleStatus = "pending"
	DefaultDisputeBundleStatusActive    DefaultDisputeBundleStatus = "active"
	DefaultDisputeBundleStatusSuspended DefaultDisputeBundleStatus = "suspended"
	DefaultDisputeBundleStatusClosed    DefaultDisputeBundleStatus = "closed"
)

// DefaultDisputeBundle is the record of a default dispute bundle and its current status.
type DefaultDisputeBundle struct {
	Code      string
	Title     string
	Channel   string
	ShelfCode string
	StartsAt  int
	SKU       string
	Status    DefaultDisputeBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultDisputeBundle) IsTerminal() bool {
	switch d.Status {
	case DefaultDisputeBundleStatusClosed:
		return true
	}
	return false
}

func (d *DefaultDisputeBundle) CanMoveTo(next DefaultDisputeBundleStatus) bool {
	switch d.Status {
	case DefaultDisputeBundleStatusDraft:
		return next == DefaultDisputeBundleStatusActive
	case DefaultDisputeBundleStatusPending:
		return next == DefaultDisputeBundleStatusActive || next == DefaultDisputeBundleStatusClosed
	case DefaultDisputeBundleStatusActive:
		return next == DefaultDisputeBundleStatusClosed
	case DefaultDisputeBundleStatusSuspended:
		switch next {
		case DefaultDisputeBundleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultDisputeBundle) MoveTo(next DefaultDisputeBundleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default dispute bundle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultDisputeBundle) Label() string {
	return fmt.Sprintf("%v %v", "default dispute bundle", d.Code)
}

func (d *DefaultDisputeBundle) MeasuredValue() float64 {
	return float64(d.StartsAt)
}

func (d *DefaultDisputeBundle) Copy() *DefaultDisputeBundle {
	return &DefaultDisputeBundle{
		Code:      d.Code,
		Title:     d.Title,
		Channel:   d.Channel,
		ShelfCode: d.ShelfCode,
		StartsAt:  d.StartsAt,
		SKU:       d.SKU,
		Status:    d.Status,
	}
}

func (d *DefaultDisputeBundle) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultDisputeBundle starts a default dispute bundle in status draft.
func NewDefaultDisputeBundle(code string, title string) *DefaultDisputeBundle {
	return &DefaultDisputeBundle{
		Code:      code,
		Title:     title,
		Channel:   "",
		ShelfCode: "",
		StartsAt:  0,
		SKU:       "",
		Status:    DefaultDisputeBundleStatusDraft,
	}
}

// DefaultDisputeBundleRule is a rule a default dispute bundle must pass. Check returns its problems, or none.
type DefaultDisputeBundleRule interface {
	Check(item *DefaultDisputeBundle) []string
}

type DefaultDisputeBundleAllowedSKURule struct {
	Allowed []string
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleAllowedSKURule)(nil)

func (d *DefaultDisputeBundleAllowedSKURule) Check(item *DefaultDisputeBundle) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is blocked", item.SKU)}
	}
	return []string{}
}

type DefaultDisputeBundleTitleLengthRule struct {
	MaxLength int
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleTitleLengthRule)(nil)

func (d *DefaultDisputeBundleTitleLengthRule) Check(item *DefaultDisputeBundle) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultDisputeBundleRequiredChannelRule struct {
	Message string
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleRequiredChannelRule)(nil)

func (d *DefaultDisputeBundleRequiredChannelRule) Check(item *DefaultDisputeBundle) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDisputeBundleCodePrefixRule struct {
	Prefix string
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleCodePrefixRule)(nil)

func (d *DefaultDisputeBundleCodePrefixRule) Check(item *DefaultDisputeBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultDisputeBundleRequiredTitleRule struct {
	Message string
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleRequiredTitleRule)(nil)

func (d *DefaultDisputeBundleRequiredTitleRule) Check(item *DefaultDisputeBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDisputeBundleRequiredCodeRule struct {
	Message string
}

var _ DefaultDisputeBundleRule = (*DefaultDisputeBundleRequiredCodeRule)(nil)

func (d *DefaultDisputeBundleRequiredCodeRule) Check(item *DefaultDisputeBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultDisputeBundleValidator runs every rule of a default dispute bundle.
type DefaultDisputeBundleValidator struct {
	Rules []DefaultDisputeBundleRule
}

func (d *DefaultDisputeBundleValidator) Validate(item *DefaultDisputeBundle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultDisputeBundleValidator) RequireValid(item *DefaultDisputeBundle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultDisputeBundleValidator) ValidateAll(items []*DefaultDisputeBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultDisputeBundleValidator() *DefaultDisputeBundleValidator {
	return &DefaultDisputeBundleValidator{
		Rules: []DefaultDisputeBundleRule{
			&DefaultDisputeBundleAllowedSKURule{Allowed: []string{"pending"}},
			&DefaultDisputeBundleTitleLengthRule{MaxLength: 120},
			&DefaultDisputeBundleRequiredChannelRule{Message: "default dispute bundle needs a value"},
			&DefaultDisputeBundleCodePrefixRule{Prefix: "X"},
			&DefaultDisputeBundleRequiredTitleRule{Message: "default dispute bundle needs an entry"},
			&DefaultDisputeBundleRequiredCodeRule{Message: "default dispute bundle needs a value"},
		},
	}
}

// DefaultDisputeBundleStore keeps default dispute bundles by code.
type DefaultDisputeBundleStore interface {
	Find(code string) (*DefaultDisputeBundle, bool)
	Save(item *DefaultDisputeBundle)
	Remove(code string) bool
	List() []*DefaultDisputeBundle
}

// MemoryDefaultDisputeBundleStore keeps records in memory, in the order they were first saved.
type MemoryDefaultDisputeBundleStore struct {
	Items map[string]*DefaultDisputeBundle
	Order []string
}

var _ DefaultDisputeBundleStore = (*MemoryDefaultDisputeBundleStore)(nil)

func (m *MemoryDefaultDisputeBundleStore) Find(code string) (*DefaultDisputeBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultDisputeBundleStore) Save(item *DefaultDisputeBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultDisputeBundleStore) Remove(code string) bool {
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

func (m *MemoryDefaultDisputeBundleStore) List() []*DefaultDisputeBundle {
	out := []*DefaultDisputeBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultDisputeBundleStore() DefaultDisputeBundleStore {
	return &MemoryDefaultDisputeBundleStore{Items: map[string]*DefaultDisputeBundle{}, Order: []string{}}
}

// CachedDefaultDisputeBundleStore serves reads from a short-lived cache in front of another store.
type CachedDefaultDisputeBundleStore struct {
	Inner  DefaultDisputeBundleStore
	Cache  *cache.TTLCache[*DefaultDisputeBundle]
	Hits   int
	Misses int
}

var _ DefaultDisputeBundleStore = (*CachedDefaultDisputeBundleStore)(nil)

func (c *CachedDefaultDisputeBundleStore) Find(code string) (*DefaultDisputeBundle, bool) {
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

func (c *CachedDefaultDisputeBundleStore) Save(item *DefaultDisputeBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultDisputeBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultDisputeBundleStore) List() []*DefaultDisputeBundle {
	return c.Inner.List()
}

func NewCachedDefaultDisputeBundleStore(inner DefaultDisputeBundleStore, ttl int, clockValue clock.Clock) DefaultDisputeBundleStore {
	return &CachedDefaultDisputeBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultDisputeBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultDisputeBundleQuery selects default dispute bundles. Empty fields match all.
type DefaultDisputeBundleQuery struct {
	Channel     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (d *DefaultDisputeBundleQuery) Matches(item *DefaultDisputeBundle) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.StartsAt < d.MinStartsAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultDisputeBundleQuery) Apply(items []*DefaultDisputeBundle) []*DefaultDisputeBundle {
	matched := collections.Filter(items, func(candidate *DefaultDisputeBundle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultDisputeBundles(store DefaultDisputeBundleStore, query *DefaultDisputeBundleQuery) []*DefaultDisputeBundle {
	return query.Apply(store.List())
}

// DefaultDisputeBundleView how screens and exports show a default dispute bundle.
type DefaultDisputeBundleView struct {
	Code        string
	Title       string
	Channel     string
	ShelfCode   string
	StartsAt    string
	SKU         string
	StatusLabel string
}

func ToDefaultDisputeBundleView(item *DefaultDisputeBundle) *DefaultDisputeBundleView {
	return &DefaultDisputeBundleView{
		Code:        item.Code,
		Title:       item.Title,
		Channel:     text.Truncate(item.Channel, 80),
		ShelfCode:   item.ShelfCode,
		StartsAt:    strconv.Itoa(item.StartsAt),
		SKU:         text.Truncate(item.SKU, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultDisputeBundleViews(items []*DefaultDisputeBundle) []*DefaultDisputeBundleView {
	views := []*DefaultDisputeBundleView{}
	for _, item := range items {
		views = append(views, ToDefaultDisputeBundleView(item))
	}
	return views
}

func SumDefaultDisputeBundleView(view *DefaultDisputeBundleView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

// DefaultDisputeBundleReport totals of default dispute bundles by channel.
type DefaultDisputeBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultDisputeBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultDisputeBundleReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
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

func BuildDefaultDisputeBundleReport(title string, items []*DefaultDisputeBundle, clockValue clock.Clock) *DefaultDisputeBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DefaultDisputeBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultDisputeBundleService moves default dispute bundles through their life cycle and keeps a journal of
// what it did.
type DefaultDisputeBundleService struct {
	Store     DefaultDisputeBundleStore
	Validator *DefaultDisputeBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultDisputeBundleService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultDisputeBundleService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default dispute bundle %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultDisputeBundleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultDisputeBundleService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default dispute bundle %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultDisputeBundleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultDisputeBundleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultDisputeBundleService(store DefaultDisputeBundleStore, clockValue clock.Clock) *DefaultDisputeBundleService {
	return &DefaultDisputeBundleService{
		Store:     store,
		Validator: DefaultDefaultDisputeBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeDefaultDisputeBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDefaultDisputeBundle names the band a default dispute bundle score falls in.
func ClassifyDefaultDisputeBundle(score float64) string {
	if score < 7.0 {
		return "high"
	}
	if score < 21.1 {
		return "ok"
	}
	if score < 29.4 {
		return "watch"
	}
	if score < 39.1 {
		return "critical"
	}
	return "elevated"
}

func DefaultDisputeBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
