package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxBodyBytes  = 4 << 10
	maxNameLength = 80
)

var phonePattern = regexp.MustCompile(`^\+?[0-9][0-9 -]{6,18}[0-9]$`)

type App struct {
	store *Store
	now   func() time.Time // the time at the shop
}

type bookingRequest struct {
	ServiceID string `json:"serviceId"`
	Date      string `json:"date"`
	Time      string `json:"time"`
	Customer  string `json:"customer"`
	Phone     string `json:"phone"`
}

func (a *App) Routes(pages fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/services", a.listServices)
	mux.HandleFunc("GET /api/slots", a.listSlots)
	mux.HandleFunc("POST /api/bookings", a.createBooking)
	mux.HandleFunc("DELETE /api/bookings/{code}", a.cancelBooking)
	mux.Handle("GET /", http.FileServerFS(pages))
	return mux
}

func (a *App) listServices(w http.ResponseWriter, _ *http.Request) {
	today := a.now()
	writeJSON(w, http.StatusOK, map[string]any{
		"services":  services,
		"firstDate": today.Format(dateLayout),
		"lastDate":  today.AddDate(0, 0, maxDaysOut).Format(dateLayout),
	})
}

func (a *App) listSlots(w http.ResponseWriter, r *http.Request) {
	service, ok := findService(r.URL.Query().Get("service"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Choose a service.")
		return
	}
	date := r.URL.Query().Get("date")
	if _, err := time.Parse(dateLayout, date); err != nil {
		writeError(w, http.StatusBadRequest, "Use a date like 2026-03-14.")
		return
	}
	booked, err := a.store.BookedSpans(r.Context(), date)
	if err != nil {
		writeServerError(w, err)
		return
	}

	times := []string{}
	for _, start := range freeTimes(startTimes(date, service.Minutes, a.now()), service.Minutes, booked) {
		times = append(times, formatClock(start))
	}
	writeJSON(w, http.StatusOK, map[string]any{"times": times})
}

func (a *App) createBooking(w http.ResponseWriter, r *http.Request) {
	var request bookingRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "The request is not valid JSON.")
		return
	}
	booking, problem := a.newBooking(request)
	if problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}

	err := a.store.Add(r.Context(), booking)
	if errors.Is(err, ErrTaken) {
		writeError(w, http.StatusConflict, "Someone just booked this time. Please pick another.")
		return
	}
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"code": booking.Code,
		"date": booking.Date,
		"time": formatClock(booking.Span.Start),
	})
}

// newBooking checks a request. The second result says what the customer should fix.
func (a *App) newBooking(request bookingRequest) (Booking, string) {
	service, ok := findService(request.ServiceID)
	if !ok {
		return Booking{}, "Choose a service."
	}
	customer := strings.TrimSpace(request.Customer)
	if customer == "" || utf8.RuneCountInString(customer) > maxNameLength {
		return Booking{}, "Enter your name."
	}
	phone := strings.TrimSpace(request.Phone)
	if !phonePattern.MatchString(phone) {
		return Booking{}, "Enter a phone number, using digits, spaces or dashes."
	}
	start, err := parseClock(request.Time)
	if err != nil || !slices.Contains(startTimes(request.Date, service.Minutes, a.now()), start) {
		return Booking{}, "This time cannot be booked. Please pick another."
	}
	return Booking{
		Code:      rand.Text(),
		ServiceID: service.ID,
		Customer:  customer,
		Phone:     phone,
		Date:      request.Date,
		Span:      Span{Start: start, End: start + service.Minutes},
	}, ""
}

func (a *App) cancelBooking(w http.ResponseWriter, r *http.Request) {
	err := a.store.Cancel(r.Context(), r.PathValue("code"))
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "No booking has this code.")
		return
	}
	if err != nil {
		writeServerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeServerError(w http.ResponseWriter, err error) {
	log.Printf("server error: %v", err)
	writeError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
}
