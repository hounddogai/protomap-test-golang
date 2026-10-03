package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreMappingStatus where a ship from store mapping is in its life cycle.
type ShipFromStoreMappingStatus string

const (
	ShipFromStoreMappingStatusPlanned    ShipFromStoreMappingStatus = "planned"
	ShipFromStoreMappingStatusScheduled  ShipFromStoreMappingStatus = "scheduled"
	ShipFromStoreMappingStatusInProgress ShipFromStoreMappingStatus = "in_progress"
	ShipFromStoreMappingStatusCompleted  ShipFromStoreMappingStatus = "completed"
	ShipFromStoreMappingStatusCancelled  ShipFromStoreMappingStatus = "cancelled"
)

// ShipFromStoreMapping is one ship from store mapping, with what the planners need to act on it.
type ShipFromStoreMapping struct {
	Code      string
	Title     string
	UnitPrice float64
	Label     string
	Locale    string
	Status    ShipFromStoreMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreMapping) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreMappingStatusCancelled:
		return true
	}
	return false
}

func (s *ShipFromStoreMapping) CanMoveTo(next ShipFromStoreMappingStatus) bool {
	switch s.Status {
	case ShipFromStoreMappingStatusPlanned:
		return next == ShipFromStoreMappingStatusCancelled
	case ShipFromStoreMappingStatusScheduled:
		switch next {
		case ShipFromStoreMappingStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreMappingStatusInProgress:
		switch next {
		case ShipFromStoreMappingStatusCompleted, ShipFromStoreMappingStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreMappingStatusCompleted:
		return next == ShipFromStoreMappingStatusCancelled
	}
	return false
}

func (s *ShipFromStoreMapping) MoveTo(next ShipFromStoreMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ShipFromStoreMapping) MeasuredValue() float64 {
	return s.UnitPrice
}

func (s *ShipFromStoreMapping) Copy() *ShipFromStoreMapping {
	return &ShipFromStoreMapping{
		Code:      s.Code,
		Title:     s.Title,
		UnitPrice: s.UnitPrice,
		Label:     s.Label,
		Locale:    s.Locale,
		Status:    s.Status,
	}
}

func (s *ShipFromStoreMapping) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewShipFromStoreMapping starts a ship from store mapping in status planned.
func NewShipFromStoreMapping(code string, title string) *ShipFromStoreMapping {
	return &ShipFromStoreMapping{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		Label:     "",
		Locale:    "",
		Status:    ShipFromStoreMappingStatusPlanned,
	}
}

// ShipFromStoreMappingView how screens and exports show a ship from store mapping.
type ShipFromStoreMappingView struct {
	Code        string
	Title       string
	UnitPrice   string
	Label       string
	LocaleText  string
	StatusLabel string
}

func ToShipFromStoreMappingView(item *ShipFromStoreMapping) *ShipFromStoreMappingView {
	return &ShipFromStoreMappingView{
		Code:        text.Truncate(item.Code, 80),
		Title:       item.Title,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Label:       item.Label,
		LocaleText:  item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreMappingViews(items []*ShipFromStoreMapping) []*ShipFromStoreMappingView {
	views := []*ShipFromStoreMappingView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreMappingView(item))
	}
	return views
}

func SumShipFromStoreMappingView(view *ShipFromStoreMappingView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// ShipFromStoreMappingReport totals of ship from store mappings by locale.
type ShipFromStoreMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreMappingReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShipFromStoreMappingReport(title string, items []*ShipFromStoreMapping, clockValue clock.Clock) *ShipFromStoreMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShipFromStoreMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ShipFromStoreMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeShipFromStoreMapping runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreMapping() int {
	policy := retry.DefaultPolicy("ship-from-store-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeShipFromStoreMappingCode puts a ship from store mapping code in its canonical SFSM- form.
func NormalizeShipFromStoreMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSM-") {
		return clean
	}
	return fmt.Sprintf("SFSM-%v", strings.ReplaceAll(clean, " ", "-"))
}
