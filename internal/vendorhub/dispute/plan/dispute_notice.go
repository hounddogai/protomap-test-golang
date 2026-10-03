package plan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeNoticeStatus where a dispute notice is in its life cycle.
type DisputeNoticeStatus string

const (
	DisputeNoticeStatusOpen     DisputeNoticeStatus = "open"
	DisputeNoticeStatusInReview DisputeNoticeStatus = "in_review"
	DisputeNoticeStatusResolved DisputeNoticeStatus = "resolved"
	DisputeNoticeStatusReopened DisputeNoticeStatus = "reopened"
	DisputeNoticeStatusArchived DisputeNoticeStatus = "archived"
)

// DisputeNotice is one dispute notice, with what the planners need to act on it.
type DisputeNotice struct {
	Code      string
	Name      string
	UpdatedAt int
	Tags      []string
	Brand     string
	ShelfCode string
	Ratio     float64
	PackSize  int
	Status    DisputeNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeNotice) IsTerminal() bool {
	switch d.Status {
	case DisputeNoticeStatusArchived:
		return true
	}
	return false
}

func (d *DisputeNotice) CanMoveTo(next DisputeNoticeStatus) bool {
	switch d.Status {
	case DisputeNoticeStatusOpen:
		switch next {
		case DisputeNoticeStatusInReview, DisputeNoticeStatusReopened:
			return true
		}
		return false
	case DisputeNoticeStatusInReview:
		return next == DisputeNoticeStatusResolved || next == DisputeNoticeStatusReopened
	case DisputeNoticeStatusResolved:
		return next == DisputeNoticeStatusReopened || next == DisputeNoticeStatusArchived
	case DisputeNoticeStatusReopened:
		switch next {
		case DisputeNoticeStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeNotice) MoveTo(next DisputeNoticeStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute notice %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeNotice) Label() string {
	return fmt.Sprintf("%v %v", "dispute notice", d.Code)
}

func (d *DisputeNotice) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DisputeNotice) AdjustedTotal() float64 {
	return math.Round(d.Ratio*float64(d.PackSize)*100) / 100
}

func (d *DisputeNotice) Copy() *DisputeNotice {
	return &DisputeNotice{
		Code:      d.Code,
		Name:      d.Name,
		UpdatedAt: d.UpdatedAt,
		Tags:      d.Tags,
		Brand:     d.Brand,
		ShelfCode: d.ShelfCode,
		Ratio:     d.Ratio,
		PackSize:  d.PackSize,
		Status:    d.Status,
	}
}

func (d *DisputeNotice) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDisputeNotice starts a dispute notice in status open.
func NewDisputeNotice(code string, name string) *DisputeNotice {
	return &DisputeNotice{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Tags:      []string{},
		Brand:     "",
		ShelfCode: "",
		Ratio:     0.0,
		PackSize:  0,
		Status:    DisputeNoticeStatusOpen,
	}
}

// DisputeNoticeRule is a rule a dispute notice must pass. Check returns its problems, or none.
type DisputeNoticeRule interface {
	Check(item *DisputeNotice) []string
}

type DisputeNoticeRequiredNameRule struct {
	Message string
}

var _ DisputeNoticeRule = (*DisputeNoticeRequiredNameRule)(nil)

func (d *DisputeNoticeRequiredNameRule) Check(item *DisputeNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeNoticeRatioRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeNoticeRule = (*DisputeNoticeRatioRangeRule)(nil)

func (d *DisputeNoticeRatioRangeRule) Check(item *DisputeNotice) []string {
	value := item.Ratio
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeNoticeBrandLengthRule struct {
	MaxLength int
}

var _ DisputeNoticeRule = (*DisputeNoticeBrandLengthRule)(nil)

func (d *DisputeNoticeBrandLengthRule) Check(item *DisputeNotice) []string {
	size := len(item.Brand)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeNoticeCodeLengthRule struct {
	MaxLength int
}

var _ DisputeNoticeRule = (*DisputeNoticeCodeLengthRule)(nil)

func (d *DisputeNoticeCodeLengthRule) Check(item *DisputeNotice) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ DisputeNoticeRule = (*DisputeNoticeAllowedCodeRule)(nil)

func (d *DisputeNoticeAllowedCodeRule) Check(item *DisputeNotice) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

// DisputeNoticeValidator runs every rule of a dispute notice.
type DisputeNoticeValidator struct {
	Rules []DisputeNoticeRule
}

func (d *DisputeNoticeValidator) Validate(item *DisputeNotice) []string {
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

func (d *DisputeNoticeValidator) RequireValid(item *DisputeNotice) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeNoticeValidator) ValidateAll(items []*DisputeNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeNoticeValidator() *DisputeNoticeValidator {
	return &DisputeNoticeValidator{
		Rules: []DisputeNoticeRule{
			&DisputeNoticeRequiredNameRule{Message: "dispute notice needs a value"},
			&DisputeNoticeRatioRangeRule{Min: 7.9, Max: 2507.6},
			&DisputeNoticeBrandLengthRule{MaxLength: 16},
			&DisputeNoticeCodeLengthRule{MaxLength: 86400},
			&DisputeNoticeAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// DisputeNoticeView how screens and exports show a dispute notice.
type DisputeNoticeView struct {
	CodeText    string
	Name        string
	UpdatedAt   string
	Brand       string
	ShelfCode   string
	RatioText   string
	PackSize    string
	StatusLabel string
}

func ToDisputeNoticeView(item *DisputeNotice) *DisputeNoticeView {
	return &DisputeNoticeView{
		CodeText:    text.Truncate(item.Code, 120),
		Name:        item.Name,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Brand:       item.Brand,
		ShelfCode:   item.ShelfCode,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeNoticeViews(items []*DisputeNotice) []*DisputeNoticeView {
	views := []*DisputeNoticeView{}
	for _, item := range items {
		views = append(views, ToDisputeNoticeView(item))
	}
	return views
}

func SumDisputeNoticeView(view *DisputeNoticeView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedRatio + float64(parsedPackSize), nil
}

// DisputeNoticeReport totals of dispute notices by name.
type DisputeNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeNoticeReport) Render() string {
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

func BuildDisputeNoticeReport(title string, items []*DisputeNotice, clockValue clock.Clock) *DisputeNoticeReport {
	groups := collections.GroupBy(items, func(entry *DisputeNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeNotice) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeDisputeNoticeCode puts a dispute notice code in its canonical DN- form.
func NormalizeDisputeNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DN-") {
		return clean
	}
	return fmt.Sprintf("DN-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DisputeNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
