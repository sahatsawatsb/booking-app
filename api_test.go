package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// Monday 2 March 2026, 10:15 at the shop.
var testNow = time.Date(2026, 3, 2, 10, 15, 0, 0, time.UTC)

func newTestApp(t *testing.T) http.Handler {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	app := &App{store: store, now: func() time.Time { return testNow }}
	return app.Routes(fstest.MapFS{})
}

func send(app http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
	return recorder
}

func book(app http.Handler, service, date, clock string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(bookingRequest{
		ServiceID: service, Date: date, Time: clock, Customer: "Test Person", Phone: "080-000-0000",
	})
	return send(app, "POST", "/api/bookings", string(body))
}

func freeSlots(t *testing.T, app http.Handler, service, date string) []string {
	t.Helper()
	response := send(app, "GET", "/api/slots?service="+service+"&date="+date, "")
	var body struct{ Times []string }
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Times
}

func TestOnlyOnePersonGetsATime(t *testing.T) {
	app := newTestApp(t)
	const people = 30
	statuses := make([]int, people)
	var group sync.WaitGroup
	for person := range people {
		group.Go(func() {
			statuses[person] = book(app, "haircut", "2026-03-03", "11:00").Code
		})
	}
	group.Wait()

	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusConflict] != people-1 {
		t.Fatalf("want 1 booked and %d refused, got %v", people-1, counts)
	}
}

func TestLongServiceBlocksEveryTimeItCovers(t *testing.T) {
	app := newTestApp(t)
	if status := book(app, "colour", "2026-03-03", "10:00").Code; status != http.StatusCreated {
		t.Fatalf("booking returned %d", status)
	}

	times := freeSlots(t, app, "haircut", "2026-03-03")
	for _, taken := range []string{"10:00", "10:30", "11:00"} {
		if slices.Contains(times, taken) {
			t.Errorf("%s should be taken", taken)
		}
	}
	for _, free := range []string{"09:30", "11:30"} {
		if !slices.Contains(times, free) {
			t.Errorf("%s should be free", free)
		}
	}
	if status := book(app, "treatment", "2026-03-03", "09:30").Code; status != http.StatusConflict {
		t.Errorf("overlapping booking returned %d", status)
	}
}

func TestTimesThatCannotBeBooked(t *testing.T) {
	app := newTestApp(t)
	tests := map[string][3]string{
		"already passed today": {"haircut", "2026-03-02", "10:00"},
		"yesterday":            {"haircut", "2026-03-01", "11:00"},
		"Sunday":               {"haircut", "2026-03-08", "11:00"},
		"ends after closing":   {"colour", "2026-03-03", "16:00"},
		"between slots":        {"haircut", "2026-03-03", "11:10"},
		"too far ahead":        {"haircut", "2026-06-01", "11:00"},
		"not a real date":      {"haircut", "2026-03-32", "11:00"},
		"unknown service":      {"massage", "2026-03-03", "11:00"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if status := book(app, test[0], test[1], test[2]).Code; status != http.StatusBadRequest {
				t.Errorf("got status %d", status)
			}
		})
	}
	if first := freeSlots(t, app, "haircut", "2026-03-02")[0]; first != "10:30" {
		t.Errorf("first time today is %s, want 10:30", first)
	}
}

func TestCancelFreesTheTime(t *testing.T) {
	app := newTestApp(t)
	var booking struct{ Code string }
	if err := json.Unmarshal(book(app, "haircut", "2026-03-03", "11:00").Body.Bytes(), &booking); err != nil {
		t.Fatal(err)
	}

	path := "/api/bookings/" + booking.Code
	if status := send(app, "DELETE", path, "").Code; status != http.StatusNoContent {
		t.Fatalf("cancel returned %d", status)
	}
	if status := send(app, "DELETE", path, "").Code; status != http.StatusNotFound {
		t.Errorf("second cancel returned %d", status)
	}
	if !slices.Contains(freeSlots(t, app, "haircut", "2026-03-03"), "11:00") {
		t.Error("11:00 should be free again")
	}
}

func TestRejectsBadDetails(t *testing.T) {
	app := newTestApp(t)
	for name, body := range map[string]string{
		"not JSON":  `hello`,
		"no name":   `{"serviceId":"haircut","date":"2026-03-03","time":"11:00","customer":" ","phone":"0800000000"}`,
		"bad phone": `{"serviceId":"haircut","date":"2026-03-03","time":"11:00","customer":"Test","phone":"call me"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if status := send(app, "POST", "/api/bookings", body).Code; status != http.StatusBadRequest {
				t.Errorf("got status %d", status)
			}
		})
	}
}
