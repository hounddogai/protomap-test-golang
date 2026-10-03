package reserveledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedClickReserveWindowStatus where a capped click reserve window is in its life cycle.
type CappedClickReserveWindowStatus string

const (
	CappedClickReserveWindowStatusIdle     CappedClickReserveWindowStatus = "idle"
	CappedClickReserveWindowStatusWarming  CappedClickReserveWindowStatus = "warming"
	CappedClickReserveWindowStatusReady    CappedClickReserveWindowStatus = "ready"
	CappedClickReserveWindowStatusDraining CappedClickReserveWindowStatus = "draining"
	CappedClickReserveWindowStatusStopped  CappedClickReserveWindowStatus = "stopped"
)

// CappedClickReserveWindow is a capped click reserve window. Its code is unique within a tenant.
type CappedClickReserveWindow struct {
	Code       string
	Name       string
	Title      string
	Version    int
	Pinned     bool
	WindowDays int
	Cost       float64
	Capacity   int
	Status     CappedClickReserveWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedClickReserveWindow) IsTerminal() bool {
	switch c.Status {
	case CappedClickReserveWindowStatusStopped:
		return true
	}
	return false
}

func (c *CappedClickReserveWindow) CanMoveTo(next CappedClickReserveWindowStatus) bool {
	switch c.Status {
	case CappedClickReserveWindowStatusIdle:
		return next == CappedClickReserveWindowStatusStopped
	case CappedClickReserveWindowStatusWarming:
		switch next {
		case CappedClickReserveWindowStatusReady, CappedClickReserveWindowStatusDraining:
			return true
		}
		return false
	case CappedClickReserveWindowStatusReady:
		switch next {
		case CappedClickReserveWindowStatusDraining, CappedClickReserveWindowStatusStopped:
			return true
		}
		return false
	case CappedClickReserveWindowStatusDraining:
		switch next {
		case CappedClickReserveWindowStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CappedClickReserveWindow) MoveTo(next CappedClickReserveWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped click reserve window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CappedClickReserveWindow) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CappedClickReserveWindow) NetLoad() float64 {
	return math.Round((float64(c.WindowDays)-float64(c.Capacity))*100) / 100
}

func (c *CappedClickReserveWindow) Copy() *CappedClickReserveWindow {
	return &CappedClickReserveWindow{
		Code:       c.Code,
		Name:       c.Name,
		Title:      c.Title,
		Version:    c.Version,
		Pinned:     c.Pinned,
		WindowDays: c.WindowDays,
		Cost:       c.Cost,
		Capacity:   c.Capacity,
		Status:     c.Status,
	}
}

func (c *CappedClickReserveWindow) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedClickReserveWindow starts a capped click reserve window in status idle.
func NewCappedClickReserveWindow(code string, name string) *CappedClickReserveWindow {
	return &CappedClickReserveWindow{
		Code:       code,
		Name:       name,
		Title:      "",
		Version:    0,
		Pinned:     false,
		WindowDays: 0,
		Cost:       0.0,
		Capacity:   0,
		Status:     CappedClickReserveWindowStatusIdle,
	}
}

// CappedClickReserveWindowRule is a rule a capped click reserve window must pass. Check returns its problems,
// or none.
type CappedClickReserveWindowRule interface {
	Check(item *CappedClickReserveWindow) []string
}

type CappedClickReserveWindowPinnedGuardRule struct {
	Limit int
}

var _ CappedClickReserveWindowRule = (*CappedClickReserveWindowPinnedGuardRule)(nil)

func (c *CappedClickReserveWindowPinnedGuardRule) Check(item *CappedClickReserveWindow) []string {
	if item.Pinned && item.Version > c.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while pinned", item.Version, c.Limit)}
	}
	return []string{}
}

type CappedClickReserveWindowCostRangeRule struct {
	Min float64
	Max float64
}

var _ CappedClickReserveWindowRule = (*CappedClickReserveWindowCostRangeRule)(nil)

func (c *CappedClickReserveWindowCostRangeRule) Check(item *CappedClickReserveWindow) []string {
	value := item.Cost
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, c.Max))
	}
	return problems
}

type CappedClickReserveWindowNameLengthRule struct {
	MaxLength int
}

var _ CappedClickReserveWindowRule = (*CappedClickReserveWindowNameLengthRule)(nil)

func (c *CappedClickReserveWindowNameLengthRule) Check(item *CappedClickReserveWindow) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedClickReserveWindowTitleLengthRule struct {
	MaxLength int
}

var _ CappedClickReserveWindowRule = (*CappedClickReserveWindowTitleLengthRule)(nil)

func (c *CappedClickReserveWindowTitleLengthRule) Check(item *CappedClickReserveWindow) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedClickReserveWindowValidator runs every rule of a capped click reserve window.
type CappedClickReserveWindowValidator struct {
	Rules []CappedClickReserveWindowRule
}

func (c *CappedClickReserveWindowValidator) Validate(item *CappedClickReserveWindow) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedClickReserveWindowValidator) RequireValid(item *CappedClickReserveWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedClickReserveWindowValidator) ValidateAll(items []*CappedClickReserveWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedClickReserveWindowValidator() *CappedClickReserveWindowValidator {
	return &CappedClickReserveWindowValidator{
		Rules: []CappedClickReserveWindowRule{
			&CappedClickReserveWindowPinnedGuardRule{Limit: 32},
			&CappedClickReserveWindowCostRangeRule{Min: 3.4, Max: 1104.8},
			&CappedClickReserveWindowNameLengthRule{MaxLength: 86400},
			&CappedClickReserveWindowTitleLengthRule{MaxLength: 255},
		},
	}
}

// CappedClickReserveWindowView how screens and exports show a capped click reserve window.
type CappedClickReserveWindowView struct {
	Code        string
	Name        string
	Title       string
	VersionText string
	Pinned      string
	WindowDays  string
	Cost        string
	Capacity    string
	StatusLabel string
}

func ToCappedClickReserveWindowView(item *CappedClickReserveWindow) *CappedClickReserveWindowView {
	return &CappedClickReserveWindowView{
		Code:        text.Truncate(item.Code, 80),
		Name:        item.Name,
		Title:       item.Title,
		VersionText: strconv.Itoa(item.Version),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedClickReserveWindowViews(items []*CappedClickReserveWindow) []*CappedClickReserveWindowView {
	views := []*CappedClickReserveWindowView{}
	for _, item := range items {
		views = append(views, ToCappedClickReserveWindowView(item))
	}
	return views
}

func SumCappedClickReserveWindowView(view *CappedClickReserveWindowView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedVersion) + float64(parsedWindowDays) + parsedCost, nil
}

// CappedClickReserveWindowReport totals of capped click reserve windows by name.
type CappedClickReserveWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedClickReserveWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedClickReserveWindowReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCappedClickReserveWindowReport(title string, items []*CappedClickReserveWindow, clockValue clock.Clock) *CappedClickReserveWindowReport {
	groups := collections.GroupBy(items, func(entry *CappedClickReserveWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedClickReserveWindow) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedClickReserveWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyCappedClickReserveWindow names the band a capped click reserve window score falls in.
func ClassifyCappedClickReserveWindow(score float64) string {
	if score < 13.8 {
		return "medium"
	}
	if score < 34.6 {
		return "high"
	}
	if score < 77.7 {
		return "elevated"
	}
	return "low"
}

// NormalizeCappedClickReserveWindowCode puts a capped click reserve window code in its canonical CCRW- form.
func NormalizeCappedClickReserveWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CCRW-") {
		return clean
	}
	return fmt.Sprintf("CCRW-%v", strings.ReplaceAll(clean, " ", "-"))
}
