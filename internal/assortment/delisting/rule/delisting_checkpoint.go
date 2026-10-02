package rule

import (
	"fmt"
	"maps"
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

// DelistingCheckpointStatus where a delisting checkpoint is in its life cycle.
type DelistingCheckpointStatus string

const (
	DelistingCheckpointStatusIdle     DelistingCheckpointStatus = "idle"
	DelistingCheckpointStatusWarming  DelistingCheckpointStatus = "warming"
	DelistingCheckpointStatusReady    DelistingCheckpointStatus = "ready"
	DelistingCheckpointStatusDraining DelistingCheckpointStatus = "draining"
	DelistingCheckpointStatusStopped  DelistingCheckpointStatus = "stopped"
)

// DelistingCheckpoint is a delisting checkpoint. Its code is unique within a tenant.
type DelistingCheckpoint struct {
	Code     string
	Label    string
	Category string
	Priority int
	SKU      string
	Status   DelistingCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingCheckpoint) IsTerminal() bool {
	switch d.Status {
	case DelistingCheckpointStatusStopped:
		return true
	}
	return false
}

func (d *DelistingCheckpoint) CanMoveTo(next DelistingCheckpointStatus) bool {
	switch d.Status {
	case DelistingCheckpointStatusIdle:
		switch next {
		case DelistingCheckpointStatusReady, DelistingCheckpointStatusStopped:
			return true
		}
		return false
	case DelistingCheckpointStatusWarming:
		switch next {
		case DelistingCheckpointStatusReady, DelistingCheckpointStatusDraining:
			return true
		}
		return false
	case DelistingCheckpointStatusReady:
		switch next {
		case DelistingCheckpointStatusDraining:
			return true
		}
		return false
	case DelistingCheckpointStatusDraining:
		switch next {
		case DelistingCheckpointStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingCheckpoint) MoveTo(next DelistingCheckpointStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting checkpoint %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting checkpoint", d.Code)
}

func (d *DelistingCheckpoint) MeasuredValue() float64 {
	return float64(d.Priority)
}

func (d *DelistingCheckpoint) Copy() *DelistingCheckpoint {
	return &DelistingCheckpoint{
		Code:     d.Code,
		Label:    d.Label,
		Category: d.Category,
		Priority: d.Priority,
		SKU:      d.SKU,
		Status:   d.Status,
	}
}

func (d *DelistingCheckpoint) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDelistingCheckpoint starts a delisting checkpoint in status idle.
func NewDelistingCheckpoint(code string, label string) *DelistingCheckpoint {
	return &DelistingCheckpoint{
		Code:     code,
		Label:    label,
		Category: "",
		Priority: 0,
		SKU:      "",
		Status:   DelistingCheckpointStatusIdle,
	}
}

// DelistingCheckpointRule is a rule a delisting checkpoint must pass. Check returns its problems, or none.
type DelistingCheckpointRule interface {
	Check(item *DelistingCheckpoint) []string
}

type DelistingCheckpointSKULengthRule struct {
	MaxLength int
}

var _ DelistingCheckpointRule = (*DelistingCheckpointSKULengthRule)(nil)

func (d *DelistingCheckpointSKULengthRule) Check(item *DelistingCheckpoint) []string {
	size := len(item.SKU)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingCheckpointRequiredLabelRule struct {
	Message string
}

var _ DelistingCheckpointRule = (*DelistingCheckpointRequiredLabelRule)(nil)

func (d *DelistingCheckpointRequiredLabelRule) Check(item *DelistingCheckpoint) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ DelistingCheckpointRule = (*DelistingCheckpointCodeLengthRule)(nil)

func (d *DelistingCheckpointCodeLengthRule) Check(item *DelistingCheckpoint) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingCheckpointRequiredCodeRule struct {
	Message string
}

var _ DelistingCheckpointRule = (*DelistingCheckpointRequiredCodeRule)(nil)

func (d *DelistingCheckpointRequiredCodeRule) Check(item *DelistingCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingCheckpointValidator runs every rule of a delisting checkpoint.
type DelistingCheckpointValidator struct {
	Rules []DelistingCheckpointRule
}

func (d *DelistingCheckpointValidator) Validate(item *DelistingCheckpoint) []string {
	problems := []string{}
	for _, ruleValue := range d.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingCheckpointValidator) RequireValid(item *DelistingCheckpoint) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingCheckpointValidator) ValidateAll(items []*DelistingCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingCheckpointValidator() *DelistingCheckpointValidator {
	return &DelistingCheckpointValidator{
		Rules: []DelistingCheckpointRule{
			&DelistingCheckpointSKULengthRule{MaxLength: 255},
			&DelistingCheckpointRequiredLabelRule{Message: "delisting checkpoint needs a value"},
			&DelistingCheckpointCodeLengthRule{MaxLength: 16},
			&DelistingCheckpointRequiredCodeRule{Message: "delisting checkpoint needs an entry"},
		},
	}
}

// DelistingCheckpointStore keeps delisting checkpoints by code.
type DelistingCheckpointStore interface {
	Find(code string) (*DelistingCheckpoint, bool)
	Save(item *DelistingCheckpoint)
	Remove(code string) bool
	List() []*DelistingCheckpoint
}

// MemoryDelistingCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryDelistingCheckpointStore struct {
	Items map[string]*DelistingCheckpoint
	Order []string
}

var _ DelistingCheckpointStore = (*MemoryDelistingCheckpointStore)(nil)

func (m *MemoryDelistingCheckpointStore) Find(code string) (*DelistingCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingCheckpointStore) Save(item *DelistingCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingCheckpointStore) Remove(code string) bool {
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

func (m *MemoryDelistingCheckpointStore) List() []*DelistingCheckpoint {
	out := []*DelistingCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingCheckpointStore() DelistingCheckpointStore {
	return &MemoryDelistingCheckpointStore{Items: map[string]*DelistingCheckpoint{}, Order: []string{}}
}

// CachedDelistingCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedDelistingCheckpointStore struct {
	Inner  DelistingCheckpointStore
	Cache  *cache.TTLCache[*DelistingCheckpoint]
	Hits   int
	Misses int
}

var _ DelistingCheckpointStore = (*CachedDelistingCheckpointStore)(nil)

func (c *CachedDelistingCheckpointStore) Find(code string) (*DelistingCheckpoint, bool) {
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

func (c *CachedDelistingCheckpointStore) Save(item *DelistingCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingCheckpointStore) List() []*DelistingCheckpoint {
	return c.Inner.List()
}

func NewCachedDelistingCheckpointStore(inner DelistingCheckpointStore, ttl int, clockValue clock.Clock) DelistingCheckpointStore {
	return &CachedDelistingCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingCheckpointQuery selects delisting checkpoints. Empty fields match all.
type DelistingCheckpointQuery struct {
	Category    string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (d *DelistingCheckpointQuery) Matches(item *DelistingCheckpoint) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Priority < d.MinPriority {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingCheckpointQuery) Apply(items []*DelistingCheckpoint) []*DelistingCheckpoint {
	matched := collections.Filter(items, func(candidate *DelistingCheckpoint) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingCheckpoints(store DelistingCheckpointStore, query *DelistingCheckpointQuery) []*DelistingCheckpoint {
	return query.Apply(store.List())
}

// DelistingCheckpointView how screens and exports show a delisting checkpoint.
type DelistingCheckpointView struct {
	Code        string
	LabelText   string
	Category    string
	Priority    string
	SKU         string
	StatusLabel string
}

func ToDelistingCheckpointView(item *DelistingCheckpoint) *DelistingCheckpointView {
	return &DelistingCheckpointView{
		Code:        item.Code,
		LabelText:   item.Label,
		Category:    text.Truncate(item.Category, 40),
		Priority:    strconv.Itoa(item.Priority),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingCheckpointViews(items []*DelistingCheckpoint) []*DelistingCheckpointView {
	views := []*DelistingCheckpointView{}
	for _, item := range items {
		views = append(views, ToDelistingCheckpointView(item))
	}
	return views
}

func SumDelistingCheckpointView(view *DelistingCheckpointView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPriority), nil
}

// DelistingCheckpointReport totals of delisting checkpoints by category.
type DelistingCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingCheckpointReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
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

func BuildDelistingCheckpointReport(title string, items []*DelistingCheckpoint, clockValue clock.Clock) *DelistingCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DelistingCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DelistingCheckpointService moves delisting checkpoints through their life cycle and keeps a journal of what
// it did.
type DelistingCheckpointService struct {
	Store     DelistingCheckpointStore
	Validator *DelistingCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DelistingCheckpointService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingCheckpointService) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting checkpoint %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingCheckpointStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DelistingCheckpointService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingCheckpointStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DelistingCheckpointService) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDelistingCheckpointService(store DelistingCheckpointStore, clockValue clock.Clock) *DelistingCheckpointService {
	return &DelistingCheckpointService{
		Store:     store,
		Validator: DefaultDelistingCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDelistingCheckpoint names the band a delisting checkpoint score falls in.
func ClassifyDelistingCheckpoint(score float64) string {
	if score < 43.7 {
		return "minimal"
	}
	if score < 59.4 {
		return "low"
	}
	if score < 80.1 {
		return "critical"
	}
	if score < 88.1 {
		return "high"
	}
	return "watch"
}

func DelistingCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
