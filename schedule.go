package main

import (
	"fmt"
	"time"
)

const (
	dateLayout  = "2006-01-02"
	openMinute  = 9 * 60
	closeMinute = 17 * 60
	slotMinutes = 30
	maxDaysOut  = 60
)

type Service struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Minutes int    `json:"minutes"`
}

var services = []Service{
	{ID: "haircut", Name: "Haircut", Minutes: 30},
	{ID: "colour", Name: "Hair colour", Minutes: 90},
	{ID: "treatment", Name: "Hair treatment", Minutes: 60},
}

func findService(id string) (Service, bool) {
	for _, service := range services {
		if service.ID == id {
			return service, true
		}
	}
	return Service{}, false
}

// Span is a period within one day, in minutes after midnight. End is not included,
// so a booking that ends at 10:00 does not touch one that starts at 10:00.
type Span struct {
	Start, End int
}

func (s Span) overlaps(other Span) bool {
	return s.Start < other.End && other.Start < s.End
}

// startTimes lists every start time that fits in opening hours on the given date
// and has not passed yet. It returns nothing for days that cannot be booked.
func startTimes(date string, minutes int, now time.Time) []int {
	today := now.Format(dateLayout)
	// Dates in this layout sort in calendar order, so they compare as text.
	if date < today || date > now.AddDate(0, 0, maxDaysOut).Format(dateLayout) {
		return nil
	}
	day, err := time.Parse(dateLayout, date)
	if err != nil || day.Weekday() == time.Sunday {
		return nil
	}

	var starts []int
	for start := openMinute; start+minutes <= closeMinute; start += slotMinutes {
		if date == today && start <= now.Hour()*60+now.Minute() {
			continue
		}
		starts = append(starts, start)
	}
	return starts
}

func freeTimes(starts []int, minutes int, booked []Span) []int {
	var free []int
	for _, start := range starts {
		taken := false
		for _, other := range booked {
			if other.overlaps(Span{Start: start, End: start + minutes}) {
				taken = true
				break
			}
		}
		if !taken {
			free = append(free, start)
		}
	}
	return free
}

func formatClock(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

func parseClock(text string) (int, error) {
	clock, err := time.Parse("15:04", text)
	if err != nil {
		return 0, err
	}
	return clock.Hour()*60 + clock.Minute(), nil
}
