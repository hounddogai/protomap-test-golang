// Package schedule holds the delisting schedule records of assortment's delisting work, and the rules,
// stores, and calculations around them.
package schedule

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

// DelistingScheduleStatus where a delisting schedule is in its life cycle.
type DelistingScheduleStatus string

const (
	DelistingScheduleStatusIdle     DelistingScheduleStatus = "idle"
	DelistingScheduleStatusWarming  DelistingScheduleStatus = "warming"
	DelistingScheduleStatusReady    DelistingScheduleStatus = "ready"
	DelistingScheduleStatusDraining DelistingScheduleStatus = "draining"
	DelistingScheduleStatusStopped  DelistingScheduleStatus = "stopped"
)

// DelistingSchedule is the record of a delisting schedule and its current status.
type DelistingSchedule struct {
	Code            string
	Title           string
	VendorID        string
	StartsAt        int
	DurationMinutes int
	Channel         string
	Segment         string
	Pinned          bool
	PackSize        int
	Label           string
	TaxCode         string
	Status          DelistingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingSchedule) IsTerminal() bool {
	switch d.Status {
	case DelistingScheduleStatusStopped:
		return true
	}
	return false
}

func (d *DelistingSchedule) CanMoveTo(next DelistingScheduleStatus) bool {
	switch d.Status {
	case DelistingScheduleStatusIdle:
		switch next {
		case DelistingScheduleStatusWarming, DelistingScheduleStatusStopped:
			return true
		}
		return false
	case DelistingScheduleStatusWarming:
		switch next {
		case DelistingScheduleStatusDraining:
			return true
		}
		return false
	case DelistingScheduleStatusReady:
		return next == DelistingScheduleStatusDraining || next == DelistingScheduleStatusStopped
	case DelistingScheduleStatusDraining:
		return next == DelistingScheduleStatusStopped
	}
	return false
}

func (d *DelistingSchedule) MoveTo(next DelistingScheduleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting schedule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting schedule", d.Code)
}

func (d *DelistingSchedule) ProjectedTotal() float64 {
	return math.Round((float64(d.StartsAt)-float64(d.PackSize))*100) / 100
}

func (d *DelistingSchedule) Copy() *DelistingSchedule {
	return &DelistingSchedule{
		Code:            d.Code,
		Title:           d.Title,
		VendorID:        d.VendorID,
		StartsAt:        d.StartsAt,
		DurationMinutes: d.DurationMinutes,
		Channel:         d.Channel,
		Segment:         d.Segment,
		Pinned:          d.Pinned,
		PackSize:        d.PackSize,
		Label:           d.Label,
		TaxCode:         d.TaxCode,
		Status:          d.Status,
	}
}

func (d *DelistingSchedule) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDelistingSchedule starts a delisting schedule in status idle.
func NewDelistingSchedule(code string, title string) *DelistingSchedule {
	return &DelistingSchedule{
		Code:            code,
		Title:           title,
		VendorID:        "",
		StartsAt:        0,
		DurationMinutes: 0,
		Channel:         "",
		Segment:         "",
		Pinned:          false,
		PackSize:        0,
		Label:           "",
		TaxCode:         "",
		Status:          DelistingScheduleStatusIdle,
	}
}

// DelistingScheduleRule is a rule a delisting schedule must pass. Check returns its problems, or none.
type DelistingScheduleRule interface {
	Check(item *DelistingSchedule) []string
}

type DelistingScheduleRequiredChannelRule struct {
	Message string
}

var _ DelistingScheduleRule = (*DelistingScheduleRequiredChannelRule)(nil)

func (d *DelistingScheduleRequiredChannelRule) Check(item *DelistingSchedule) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingScheduleRequiredCodeRule struct {
	Message string
}

var _ DelistingScheduleRule = (*DelistingScheduleRequiredCodeRule)(nil)

func (d *DelistingScheduleRequiredCodeRule) Check(item *DelistingSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingScheduleVendorIDLengthRule struct {
	MaxLength int
}

var _ DelistingScheduleRule = (*DelistingScheduleVendorIDLengthRule)(nil)

func (d *DelistingScheduleVendorIDLengthRule) Check(item *DelistingSchedule) []string {
	size := len(item.VendorID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingScheduleCodeLengthRule struct {
	MaxLength int
}

var _ DelistingScheduleRule = (*DelistingScheduleCodeLengthRule)(nil)

func (d *DelistingScheduleCodeLengthRule) Check(item *DelistingSchedule) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingSchedulePackSizeRangeRule struct {
	Min int
	Max int
}

var _ DelistingScheduleRule = (*DelistingSchedulePackSizeRangeRule)(nil)

func (d *DelistingSchedulePackSizeRangeRule) Check(item *DelistingSchedule) []string {
	value := item.PackSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingScheduleTitleLengthRule struct {
	MaxLength int
}

var _ DelistingScheduleRule = (*DelistingScheduleTitleLengthRule)(nil)

func (d *DelistingScheduleTitleLengthRule) Check(item *DelistingSchedule) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingScheduleValidator runs every rule of a delisting schedule.
type DelistingScheduleValidator struct {
	Rules []DelistingScheduleRule
}

func (d *DelistingScheduleValidator) Validate(item *DelistingSchedule) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingScheduleValidator) RequireValid(item *DelistingSchedule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingScheduleValidator) ValidateAll(items []*DelistingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingScheduleValidator() *DelistingScheduleValidator {
	return &DelistingScheduleValidator{
		Rules: []DelistingScheduleRule{
			&DelistingScheduleRequiredChannelRule{Message: "delisting schedule needs this field"},
			&DelistingScheduleRequiredCodeRule{Message: "delisting schedule needs an entry"},
			&DelistingScheduleVendorIDLengthRule{MaxLength: 32},
			&DelistingScheduleCodeLengthRule{MaxLength: 3600},
			&DelistingSchedulePackSizeRangeRule{Min: 255, Max: 3600},
			&DelistingScheduleTitleLengthRule{MaxLength: 64},
		},
	}
}

// DelistingScheduleStore keeps delisting schedules by code.
type DelistingScheduleStore interface {
	Find(code string) (*DelistingSchedule, bool)
	Save(item *DelistingSchedule)
	Remove(code string) bool
	List() []*DelistingSchedule
}

// MemoryDelistingScheduleStore keeps records in memory, in the order they were first saved.
type MemoryDelistingScheduleStore struct {
	Items map[string]*DelistingSchedule
	Order []string
}

var _ DelistingScheduleStore = (*MemoryDelistingScheduleStore)(nil)

func (m *MemoryDelistingScheduleStore) Find(code string) (*DelistingSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingScheduleStore) Save(item *DelistingSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingScheduleStore) Remove(code string) bool {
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

func (m *MemoryDelistingScheduleStore) List() []*DelistingSchedule {
	out := []*DelistingSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingScheduleStore() DelistingScheduleStore {
	return &MemoryDelistingScheduleStore{Items: map[string]*DelistingSchedule{}, Order: []string{}}
}

// CachedDelistingScheduleStore serves reads from a short-lived cache in front of another store.
type CachedDelistingScheduleStore struct {
	Inner  DelistingScheduleStore
	Cache  *cache.TTLCache[*DelistingSchedule]
	Hits   int
	Misses int
}

var _ DelistingScheduleStore = (*CachedDelistingScheduleStore)(nil)

func (c *CachedDelistingScheduleStore) Find(code string) (*DelistingSchedule, bool) {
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

func (c *CachedDelistingScheduleStore) Save(item *DelistingSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingScheduleStore) List() []*DelistingSchedule {
	return c.Inner.List()
}

func NewCachedDelistingScheduleStore(inner DelistingScheduleStore, ttl int, clockValue clock.Clock) DelistingScheduleStore {
	return &CachedDelistingScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingSchedule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingScheduleQuery selects delisting schedules. Empty fields match all.
type DelistingScheduleQuery struct {
	Channel     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (d *DelistingScheduleQuery) Matches(item *DelistingSchedule) bool {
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

func (d *DelistingScheduleQuery) Apply(items []*DelistingSchedule) []*DelistingSchedule {
	matched := collections.Filter(items, func(candidate *DelistingSchedule) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingSchedules(store DelistingScheduleStore, query *DelistingScheduleQuery) []*DelistingSchedule {
	return query.Apply(store.List())
}

// DelistingScheduleFactor is one step of the delisting schedule calculation.
type DelistingScheduleFactor interface {
	Describe() string
	Adjust(item *DelistingSchedule, value float64) float64
}

type RoundingDelistingScheduleAdjuster struct {
	Step float64
}

var _ DelistingScheduleFactor = (*RoundingDelistingScheduleAdjuster)(nil)

func (r *RoundingDelistingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingScheduleAdjuster) Adjust(item *DelistingSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDelistingScheduleAdjuster struct {
	Percent float64
}

var _ DelistingScheduleFactor = (*PercentDelistingScheduleAdjuster)(nil)

func (p *PercentDelistingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingScheduleAdjuster) Adjust(item *DelistingSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDelistingScheduleAdjuster struct {
	Minimum float64
}

var _ DelistingScheduleFactor = (*MinimumDelistingScheduleAdjuster)(nil)

func (m *MinimumDelistingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingScheduleAdjuster) Adjust(item *DelistingSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DelistingScheduleEngine runs the delisting schedule steps in order and keeps a trace of each.
type DelistingScheduleEngine struct {
	Steps   []DelistingScheduleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingScheduleEngine) Compute(item *DelistingSchedule) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingScheduleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingScheduleEngine) EvaluateAll(items []*DelistingSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingScheduleEngine() *DelistingScheduleEngine {
	return &DelistingScheduleEngine{
		Steps: []DelistingScheduleFactor{
			&RoundingDelistingScheduleAdjuster{Step: 0.5},
			&PercentDelistingScheduleAdjuster{Percent: -15.5},
			&MinimumDelistingScheduleAdjuster{Minimum: 44.6},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 96857.9,
	}
}

// DelistingScheduleView how screens and exports show a delisting schedule.
type DelistingScheduleView struct {
	Code                string
	Title               string
	VendorIDText        string
	StartsAt            string
	DurationMinutesText string
	Channel             string
	SegmentText         string
	Pinned              string
	PackSize            string
	LabelText           string
	TaxCode             string
	StatusLabel         string
}

func ToDelistingScheduleView(item *DelistingSchedule) *DelistingScheduleView {
	return &DelistingScheduleView{
		Code:                item.Code,
		Title:               text.Truncate(item.Title, 80),
		VendorIDText:        item.VendorID,
		StartsAt:            strconv.Itoa(item.StartsAt),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Channel:             item.Channel,
		SegmentText:         item.Segment,
		Pinned:              fmt.Sprintf("%v", item.Pinned),
		PackSize:            strconv.Itoa(item.PackSize),
		LabelText:           item.Label,
		TaxCode:             text.Truncate(item.TaxCode, 80),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingScheduleViews(items []*DelistingSchedule) []*DelistingScheduleView {
	views := []*DelistingScheduleView{}
	for _, item := range items {
		views = append(views, ToDelistingScheduleView(item))
	}
	return views
}

func SumDelistingScheduleView(view *DelistingScheduleView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedDurationMinutes) + float64(parsedPackSize), nil
}

// DelistingScheduleReport totals of delisting schedules by channel.
type DelistingScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingScheduleReport) Render() string {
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

func BuildDelistingScheduleReport(title string, items []*DelistingSchedule, clockValue clock.Clock) *DelistingScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &DelistingScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DelistingScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func DelistingScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
