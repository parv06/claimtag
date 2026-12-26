package broker

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// Some servers drop what follows a ';' in a path segment before they resolve
// '..'. To them "/v1/..;/admin" is "/admin", outside the binding's prefix.
func TestPathParametersCannotHideADotSegment(t *testing.T) {
	w := setup(t, nil)
	for _, path := range []string{
		"/api/v1/..;/admin", "/api/v1/..;x=1/admin", "/api/v1/.;/x", "/api/v1/..%3b/admin", "/api/v1/..%3B/admin", "/api/v1/a/..;jsessionid=1/..;/..;/admin",
	} {
		got := w.send("GET", path, "Bearer "+w.mask, nil)
		if got.status != 400 || !strings.Contains(got.body, "'.' or '..' segment") {
			t.Errorf("%s: status %d, body %s", path, got.status, got.body)
		}
	}
	if n := len(w.api.requests()); n != 0 {
		t.Fatalf("%d of these requests reached the host", n)
	}
	// A parameter on an ordinary segment is passed on as it is.
	if got := w.send("GET", "/api/v1/users;v=2/list", "Bearer "+w.mask, nil); got.status != 200 {
		t.Fatalf("a segment with a parameter: status %d, body %s", got.status, got.body)
	}
	if seen := w.api.requests(); len(seen) != 1 || seen[0].path != "/v1/users;v=2/list" || !seen[0].hadKey {
		t.Errorf("the host saw %+v", seen)
	}
}

// A binding for GET and POST is not widened by a request that asks the host
// to treat it as something else.
func TestMethodOverrideCannotWidenABinding(t *testing.T) {
	w := setup(t, nil)
	for _, name := range []string{"X-HTTP-Method-Override", "X-HTTP-Method", "X-Method-Override", "x-http-method-override"} {
		for _, wish := range []string{"DELETE", "delete", " PATCH ", "PUT", ""} {
			got := w.send("POST", "/api/v1/x", "Bearer "+w.mask, func(r *http.Request) { r.Header[http.CanonicalHeaderKey(name)] = []string{wish} })
			if got.status != 405 || !strings.Contains(got.body, "asks for a method the binding does not allow") {
				t.Errorf("%s: %q: status %d, body %s", name, wish, got.status, got.body)
			}
			if strings.Contains(got.body, "PATCH") || strings.Contains(got.body, "delete") {
				t.Errorf("the refusal repeats the caller's text: %s", got.body)
			}
		}
	}
	for _, query := range []string{"?_method=DELETE", "?a=1&_method=put", "?_method=GET&_method=DELETE"} {
		if got := w.send("POST", "/api/v1/x"+query, "Bearer "+w.mask, nil); got.status != 405 || !strings.Contains(got.body, "(_method)") {
			t.Errorf("%s: status %d, body %s", query, got.status, got.body)
		}
	}
	if n := len(w.api.requests()); n != 0 {
		t.Fatalf("%d of these requests reached the host", n)
	}
	// A wish for a method the binding allows goes through, as it came.
	got := w.send("POST", "/api/v1/x?_method=GET", "Bearer "+w.mask, func(r *http.Request) { r.Header.Set("X-HTTP-Method-Override", "get") })
	if got.status != 200 || len(w.api.requests()) != 1 || !w.api.requests()[0].hadKey {
		t.Errorf("an allowed wish: status %d, body %s", got.status, got.body)
	}
	if log := w.brokerLog(); len(log) == 0 || log[0].Result != "refused" || log[0].Received != "nothing" {
		t.Errorf("audit: %+v", log)
	}
}

// A host that repeats the original must not be asked for its answer in
// pieces: half an original is not recognised, and so not replaced.
func TestRangeIsNotPassedOn(t *testing.T) {
	w := setup(t, nil)
	got := w.send("GET", "/api/v1/echo", "Bearer "+w.mask, func(r *http.Request) {
		r.Header.Set("Range", "bytes=0-30")
		r.Header.Set("If-Range", `"abc"`)
	})
	if got.status != 200 || !strings.Contains(got.body, w.mask) {
		t.Fatalf("status %d", got.status)
	}
	seen := w.api.requests()
	if len(seen) != 1 || seen[0].ranges != "" || !seen[0].hadKey {
		t.Errorf("the host saw %+v", seen)
	}
}

// A status that is no HTTP status cannot be passed on. The caller is told,
// and the log still says that the original went out.
func TestOddStatusFromTheHost(t *testing.T) {
	w := setup(t, nil)
	got := w.send("GET", "/api/v1/odd-status", "Bearer "+w.mask, nil)
	if got.status != 502 || !strings.Contains(got.body, "status 99, which cannot be passed on") {
		t.Fatalf("status %d, body %s", got.status, got.body)
	}
	log := w.brokerLog()
	if len(log) != 1 || log[0].Result != "error" || log[0].Received != "upstream-response" || log[0].Dest == nil || log[0].Dest.Status != 99 {
		t.Fatalf("audit: %+v", log)
	}
	// The broker goes on working.
	if got := w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil); got.status != 200 {
		t.Errorf("the next request: status %d", got.status)
	}
}

// The log is told that an original went out while a long answer is still
// on its way, and again when it is complete.
func TestALongAnswerIsLoggedBeforeItEnds(t *testing.T) {
	old := stillRunning
	stillRunning = 150 * time.Millisecond
	t.Cleanup(func() { stillRunning = old })
	w := setup(t, nil)
	release := sync.OnceFunc(func() { close(w.api.release) })
	t.Cleanup(release) // also when the test fails: the host's answer must end for the test to
	done := make(chan answer, 1)
	go func() { done <- w.send("GET", "/api/v1/slow", "Bearer "+w.mask, nil) }()
	deadline := time.Now().Add(10 * time.Second)
	for len(w.brokerLog()) == 0 {
		select {
		case got := <-done:
			t.Fatalf("the answer ended before it was released: status %d, body %q", got.status, got.body)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the log has no line for an answer that has been on its way for 10 seconds")
		}
		time.Sleep(20 * time.Millisecond)
	}
	first := w.brokerLog()
	if len(first) != 1 || first[0].Result != "ok" || first[0].Received != "upstream-response" || !strings.Contains(first[0].Reason, "still being passed on") ||
		first[0].Dest == nil || first[0].Dest.Status != 200 || len(first[0].SecretIDs) != 1 {
		t.Fatalf("the first line: %+v", first)
	}
	release()
	got := <-done
	if got.status != 200 || got.body != "first\nlast\n" {
		t.Fatalf("the answer: status %d, body %q", got.status, got.body)
	}
	all := w.brokerLog()
	if len(all) != 2 || all[1].Result != "ok" || all[1].Reason != "" || all[1].Dest == nil || all[1].Dest.Status != 200 {
		t.Fatalf("the lines at the end: %+v", all)
	}
	// An answer that is quick gets its one line, as before.
	w.send("GET", "/api/v1/x", "Bearer "+w.mask, nil)
	time.Sleep(2 * stillRunning)
	if all := w.brokerLog(); len(all) != 3 {
		t.Errorf("a quick answer added %d lines, want 1", len(all)-2)
	}
}
