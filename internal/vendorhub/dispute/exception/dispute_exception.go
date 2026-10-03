// Package exception holds the dispute exception records of vendorhub's dispute work, and the rules, stores,
// and calculations around them.
package exception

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

// DisputeExceptionStatus where a dispute exception is in its life cycle.
type DisputeExceptionStatus string

const (
	DisputeExceptionStatusOpen     DisputeExceptionStatus = "open"
	DisputeExceptionStatusInReview DisputeExceptionStatus = "in_review"
	DisputeExceptionStatusResolved DisputeExceptionStatus = "resolved"
	DisputeExceptionStatusReopened DisputeExceptionStatus = "reopened"
	DisputeExceptionStatusArchived DisputeExceptionStatus = "archived"
)

// DisputeException is one dispute exception, with what the planners need to act on it.
type DisputeException struct {
	Code        string
	Name        string
	Channel     string
	Region      string
	Description string
	Currency    string
	Limit       int
	VendorID    string
	Status      DisputeExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeException) IsTerminal() bool {
	switch d.Status {
	case DisputeExceptionStatusArchived:
		return true
	}
	return false
}

func (d *DisputeException) CanMoveTo(next DisputeExceptionStatus) bool {
	switch d.Status {
	case DisputeExceptionStatusOpen:
		switch next {
		case DisputeExceptionStatusInReview, DisputeExceptionStatusReopened:
			return true
		}
		return false
	case DisputeExceptionStatusInReview:
		switch next {
		case DisputeExceptionStatusReopened:
			return true
		}
		return false
	case DisputeExceptionStatusResolved:
		switch next {
		case DisputeExceptionStatusReopened:
			return true
		}
		return false
	case DisputeExceptionStatusReopened:
		return next == DisputeExceptionStatusArchived
	}
	return false
}

func (d *DisputeException) MoveTo(next DisputeExceptionStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute exception %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeException) Label() string {
	return fmt.Sprintf("%v %v", "dispute exception", d.Code)
}

func (d *DisputeException) MeasuredValue() float64 {
	return float64(d.Limit)
}

func (d *DisputeException) Copy() *DisputeException {
	return &DisputeException{
		Code:        d.Code,
		Name:        d.Name,
		Channel:     d.Channel,
		Region:      d.Region,
		Description: d.Description,
		Currency:    d.Currency,
		Limit:       d.Limit,
		VendorID:    d.VendorID,
		Status:      d.Status,
	}
}

func (d *DisputeException) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDisputeException starts a dispute exception in status open.
func NewDisputeException(code string, name string) *DisputeException {
	return &DisputeException{
		Code:        code,
		Name:        name,
		Channel:     "",
		Region:      "",
		Description: "",
		Currency:    "",
		Limit:       0,
		VendorID:    "",
		Status:      DisputeExceptionStatusOpen,
	}
}

// DisputeExceptionRule is a rule a dispute exception must pass. Check returns its problems, or none.
type DisputeExceptionRule interface {
	Check(item *DisputeException) []string
}

type DisputeExceptionChannelLengthRule struct {
	MaxLength int
}

var _ DisputeExceptionRule = (*DisputeExceptionChannelLengthRule)(nil)

func (d *DisputeExceptionChannelLengthRule) Check(item *DisputeException) []string {
	size := len(item.Channel)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeExceptionRequiredRegionRule struct {
	Message string
}

var _ DisputeExceptionRule = (*DisputeExceptionRequiredRegionRule)(nil)

func (d *DisputeExceptionRequiredRegionRule) Check(item *DisputeException) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeExceptionRequiredNameRule struct {
	Message string
}

var _ DisputeExceptionRule = (*DisputeExceptionRequiredNameRule)(nil)

func (d *DisputeExceptionRequiredNameRule) Check(item *DisputeException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeExceptionRequiredCodeRule struct {
	Message string
}

var _ DisputeExceptionRule = (*DisputeExceptionRequiredCodeRule)(nil)

func (d *DisputeExceptionRequiredCodeRule) Check(item *DisputeException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeExceptionNameLengthRule struct {
	MaxLength int
}

var _ DisputeExceptionRule = (*DisputeExceptionNameLengthRule)(nil)

func (d *DisputeExceptionNameLengthRule) Check(item *DisputeException) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeExceptionValidator runs every rule of a dispute exception.
type DisputeExceptionValidator struct {
	Rules []DisputeExceptionRule
}

func (d *DisputeExceptionValidator) Validate(item *DisputeException) []string {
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

func (d *DisputeExceptionValidator) RequireValid(item *DisputeException) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeExceptionValidator) ValidateAll(items []*DisputeException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeExceptionValidator() *DisputeExceptionValidator {
	return &DisputeExceptionValidator{
		Rules: []DisputeExceptionRule{
			&DisputeExceptionChannelLengthRule{MaxLength: 86400},
			&DisputeExceptionRequiredRegionRule{Message: "dispute exception needs an entry"},
			&DisputeExceptionRequiredNameRule{Message: "dispute exception needs an entry"},
			&DisputeExceptionRequiredCodeRule{Message: "dispute exception needs a value"},
			&DisputeExceptionNameLengthRule{MaxLength: 255},
		},
	}
}

// DisputeExceptionView how screens and exports show a dispute exception.
type DisputeExceptionView struct {
	Code            string
	NameText        string
	Channel         string
	Region          string
	DescriptionText string
	Currency        string
	Limit           string
	VendorID        string
	StatusLabel     string
}

func ToDisputeExceptionView(item *DisputeException) *DisputeExceptionView {
	return &DisputeExceptionView{
		Code:            text.Truncate(item.Code, 40),
		NameText:        item.Name,
		Channel:         item.Channel,
		Region:          item.Region,
		DescriptionText: text.Truncate(item.Description, 80),
		Currency:        item.Currency,
		Limit:           strconv.Itoa(item.Limit),
		VendorID:        item.VendorID,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeExceptionViews(items []*DisputeException) []*DisputeExceptionView {
	views := []*DisputeExceptionView{}
	for _, item := range items {
		views = append(views, ToDisputeExceptionView(item))
	}
	return views
}

func SumDisputeExceptionView(view *DisputeExceptionView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedLimit), nil
}

// DisputeExceptionReport totals of dispute exceptions by channel.
type DisputeExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeExceptionReport) Render() string {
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

func BuildDisputeExceptionReport(title string, items []*DisputeException, clockValue clock.Clock) *DisputeExceptionReport {
	groups := collections.GroupBy(items, func(entry *DisputeException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeException) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyDisputeException names the band a dispute exception score falls in.
func ClassifyDisputeException(score float64) string {
	if score < 29.5 {
		return "medium"
	}
	if score < 89.0 {
		return "ok"
	}
	return "minimal"
}

func DisputeExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeDisputeExceptionCode puts a dispute exception code in its canonical DE- form.
func NormalizeDisputeExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DE-") {
		return clean
	}
	return fmt.Sprintf("DE-%v", strings.ReplaceAll(clean, " ", "-"))
}
