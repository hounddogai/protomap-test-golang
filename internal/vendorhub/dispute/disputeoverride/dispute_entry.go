package disputeoverride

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

// DisputeEntryStatus where a dispute entry is in its life cycle.
type DisputeEntryStatus string

const (
	DisputeEntryStatusRequested DisputeEntryStatus = "requested"
	DisputeEntryStatusGranted   DisputeEntryStatus = "granted"
	DisputeEntryStatusRevoked   DisputeEntryStatus = "revoked"
	DisputeEntryStatusExpired   DisputeEntryStatus = "expired"
)

// DisputeEntry is a dispute entry. Its code is unique within a tenant.
type DisputeEntry struct {
	Code    string
	Title   string
	Minimum float64
	Active  bool
	Aisle   string
	Channel string
	Pinned  bool
	Status  DisputeEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeEntry) IsTerminal() bool {
	switch d.Status {
	case DisputeEntryStatusExpired:
		return true
	}
	return false
}

func (d *DisputeEntry) CanMoveTo(next DisputeEntryStatus) bool {
	switch d.Status {
	case DisputeEntryStatusRequested:
		return next == DisputeEntryStatusExpired
	case DisputeEntryStatusGranted:
		switch next {
		case DisputeEntryStatusRevoked, DisputeEntryStatusExpired:
			return true
		}
		return false
	case DisputeEntryStatusRevoked:
		switch next {
		case DisputeEntryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeEntry) MoveTo(next DisputeEntryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute entry %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeEntry) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DisputeEntry) MeasuredValue() float64 {
	return d.Minimum
}

func (d *DisputeEntry) Copy() *DisputeEntry {
	return &DisputeEntry{
		Code:    d.Code,
		Title:   d.Title,
		Minimum: d.Minimum,
		Active:  d.Active,
		Aisle:   d.Aisle,
		Channel: d.Channel,
		Pinned:  d.Pinned,
		Status:  d.Status,
	}
}

func (d *DisputeEntry) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDisputeEntry starts a dispute entry in status requested.
func NewDisputeEntry(code string, title string) *DisputeEntry {
	return &DisputeEntry{
		Code:    code,
		Title:   title,
		Minimum: 0.0,
		Active:  false,
		Aisle:   "",
		Channel: "",
		Pinned:  false,
		Status:  DisputeEntryStatusRequested,
	}
}

// DisputeEntryRule is a rule a dispute entry must pass. Check returns its problems, or none.
type DisputeEntryRule interface {
	Check(item *DisputeEntry) []string
}

type DisputeEntryAllowedAisleRule struct {
	Allowed []string
}

var _ DisputeEntryRule = (*DisputeEntryAllowedAisleRule)(nil)

func (d *DisputeEntryAllowedAisleRule) Check(item *DisputeEntry) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is expired", item.Aisle)}
	}
	return []string{}
}

type DisputeEntryCodeLengthRule struct {
	MaxLength int
}

var _ DisputeEntryRule = (*DisputeEntryCodeLengthRule)(nil)

func (d *DisputeEntryCodeLengthRule) Check(item *DisputeEntry) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeEntryChannelLengthRule struct {
	MaxLength int
}

var _ DisputeEntryRule = (*DisputeEntryChannelLengthRule)(nil)

func (d *DisputeEntryChannelLengthRule) Check(item *DisputeEntry) []string {
	size := len(item.Channel)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeEntryValidator runs every rule of a dispute entry.
type DisputeEntryValidator struct {
	Rules []DisputeEntryRule
}

func (d *DisputeEntryValidator) Validate(item *DisputeEntry) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeEntryValidator) RequireValid(item *DisputeEntry) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeEntryValidator) ValidateAll(items []*DisputeEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeEntryValidator() *DisputeEntryValidator {
	return &DisputeEntryValidator{
		Rules: []DisputeEntryRule{
			&DisputeEntryAllowedAisleRule{Allowed: []string{}},
			&DisputeEntryCodeLengthRule{MaxLength: 16},
			&DisputeEntryChannelLengthRule{MaxLength: 3600},
		},
	}
}

// DisputeEntryView how screens and exports show a dispute entry.
type DisputeEntryView struct {
	Code        string
	TitleText   string
	MinimumText string
	Active      string
	Aisle       string
	Channel     string
	PinnedText  string
	StatusLabel string
}

func ToDisputeEntryView(item *DisputeEntry) *DisputeEntryView {
	return &DisputeEntryView{
		Code:        item.Code,
		TitleText:   item.Title,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		Aisle:       item.Aisle,
		Channel:     text.Truncate(item.Channel, 64),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeEntryViews(items []*DisputeEntry) []*DisputeEntryView {
	views := []*DisputeEntryView{}
	for _, item := range items {
		views = append(views, ToDisputeEntryView(item))
	}
	return views
}

func SumDisputeEntryView(view *DisputeEntryView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMinimum, nil
}

// DisputeEntryReport totals of dispute entries by channel.
type DisputeEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeEntryReport) Render() string {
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

func BuildDisputeEntryReport(title string, items []*DisputeEntry, clockValue clock.Clock) *DisputeEntryReport {
	groups := collections.GroupBy(items, func(entry *DisputeEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeEntry) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeEntryBudgetFit counts how many amounts fit in a budget of 29973.0, in order.
func DisputeEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29973.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDisputeEntryCode puts a dispute entry code in its canonical DE- form.
func NormalizeDisputeEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DE-") {
		return clean
	}
	return fmt.Sprintf("DE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDisputeEntry names the band a dispute entry score falls in.
func ClassifyDisputeEntry(score float64) string {
	if score < 17.3 {
		return "high"
	}
	if score < 40.4 {
		return "critical"
	}
	if score < 76.1 {
		return "watch"
	}
	return "ok"
}
