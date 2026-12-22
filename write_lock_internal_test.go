package orbel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
)

func TestOnlyAnUnsafeRequestWithAConditionIsAConditionalWrite(t *testing.T) {
	cases := map[string]bool{
		"GET If-Match": false, "HEAD If-None-Match": false, "OPTIONS If-Match": false, "PATCH ": false,
		"PATCH If-Match": true, "PUT If-None-Match": true, "DELETE If-Match": true, "POST If-None-Match": true,
	}

	got := map[string]bool{}
	for request := range cases {
		got[request] = isConditionalWrite(conditionalRequest(request))
	}

	if !maps.Equal(got, cases) {
		t.Errorf("isConditionalWrite = %v, want %v", got, cases)
	}
}

// conditionalRequest is a request of a method and a header, written "PATCH If-Match".
func conditionalRequest(methodAndHeader string) *http.Request {
	var method, header string

	_, _ = fmt.Sscan(methodAndHeader, &method, &header)
	request := httptest.NewRequestWithContext(context.Background(), method, "/", http.NoBody)

	if header != "" {
		request.Header.Set(header, `"tag"`)
	}

	return request
}

func TestTheResourceOfAWriteIsTheSameForEveryVersionAndWritingOfItsIDs(t *testing.T) {
	route := routeOf("/v2/shops/{shop_id}/items/{slug}")
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, route.Path, http.NoBody)
	request.SetPathValue("shop_id", "007")
	request.SetPathValue("slug", "a01")

	if got := route.resourceKey(request); got != "/shops/7/items/a01" {
		t.Errorf("resourceKey = %q, want /shops/7/items/a01", got)
	}
}

// lockingApp is an app that locks the resources of its writes, and its locks.
func lockingApp() (*App, *writeLocks) {
	locks := newWriteLocks()

	return &App{writes: locks}, locks
}

// lockingWrite is a conditional write of an app of its own, and the locks of that app.
func lockingWrite(t *testing.T) (*Request, *writeLocks) {
	t.Helper()

	app, locks := lockingApp()
	request := conditionalWrite(t.Context(), http.MethodPatch, "1")
	request.route.app = app

	return request, locks
}

func TestTheLockOfAResourceIsForgottenWhenNoRequestUsesIt(t *testing.T) {
	locks := newWriteLocks()
	first, second := locks.join("/users/1"), locks.join("/users/1")
	kept := useAndRelease(locks, first)
	left := useAndRelease(locks, second)

	if got := [][]string{kept, left}; first != second || !reflect.DeepEqual(got, [][]string{{"/users/1"}, {}}) {
		t.Errorf("same lock %t, resources held after each leave = %v, want one lock, then none", first == second, got)
	}
}

// useAndRelease takes the turn of /users/1, releases it, and lists the resources whose locks are still held.
func useAndRelease(locks *writeLocks, lock *writeLock) []string {
	lock.turn <- struct{}{}
	locks.release("/users/1", lock)

	return slices.AppendSeq([]string{}, maps.Keys(locks.held))
}

// routeOf is a route of the path, without a handler.
func routeOf(path string) *Route {
	route := &Route{Path: path}
	route.segments = compilePath(path)
	route.parameters = parametersOf(route.segments)

	return route
}

// conditionalWrite is a request of the method on /v1/users/{id} with If-Match, in the context.
func conditionalWrite(ctx context.Context, method, id string) *Request {
	request := httptest.NewRequestWithContext(ctx, method, "/v1/users/"+id, http.NoBody)
	request.Header.Set("If-Match", `"tag"`)
	request.SetPathValue("id", id)

	return &Request{Request: request, route: routeOf("/v1/users/{id}")}
}

func TestAConditionalWriteIsServedOnceTheOneBeforeItReleasesItsResource(t *testing.T) {
	app, locks := lockingApp()
	release, _ := app.holdResource(conditionalWrite(t.Context(), http.MethodPatch, "1"))
	served := make(chan error)

	go func() { served <- holdAndRelease(app, conditionalWrite(t.Context(), http.MethodPatch, "1")) }()

	release()

	if err := <-served; err != nil || len(locks.held) != 0 {
		t.Errorf("second write = %v with %v held, want it served, then no lock", err, locks.held)
	}
}

// holdAndRelease holds the resource of the request, then releases it.
func holdAndRelease(app *App, request *Request) error {
	release, err := app.holdResource(request)
	if err == nil {
		release()
	}

	return err
}

func TestAConditionalWriteWhoseClientLeftWhileItWaitedIsNotServed(t *testing.T) {
	app, locks := lockingApp()
	release, _ := app.holdResource(conditionalWrite(t.Context(), http.MethodPatch, "1"))

	_, err := app.holdResource(conditionalWrite(canceled(t), http.MethodDelete, "01"))
	release()

	if !errors.Is(err, context.Canceled) || len(locks.held) != 0 {
		t.Errorf("write of a client that left = %v with %v held, want context.Canceled and no lock", err, locks.held)
	}
}

func TestTheHandlerOfAConditionalWriteWhoseClientLeftIsNotCalled(t *testing.T) {
	var called bool

	request := conditionalWrite(canceled(t), http.MethodPatch, "1")
	request.route.app, request.route.handler = heldApp(t), func(*Request) (any, error) { called = true; return nil, nil }

	if _, err := call(request); !errors.Is(err, context.Canceled) || called {
		t.Errorf("call = %v, handler called %t, want context.Canceled and no call", err, called)
	}
}

// heldApp is an app in which a conditional write holds /users/1 until the end of the test.
func heldApp(t *testing.T) *App {
	t.Helper()

	app := &App{writes: newWriteLocks()}
	release, _ := app.holdResource(conditionalWrite(t.Context(), http.MethodPatch, "1"))
	t.Cleanup(release)

	return app
}

// canceled is a context that has ended.
func canceled(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
}

func TestAPanicInTheHandlerOfAConditionalWriteReleasesItsResource(t *testing.T) {
	request, locks := lockingWrite(t)
	request.route.handler = func(*Request) (any, error) { panic("handler") }

	if recovered := panicOf(request); recovered != "handler" || len(locks.held) != 0 {
		t.Errorf("panic %v with %v held, want the panic of the handler and no lock", recovered, locks.held)
	}
}

// panicOf calls the handler of the request and gives the value of its panic.
func panicOf(request *Request) (recovered any) {
	defer func() { recovered = recover() }()

	_, _ = call(request)

	return nil
}

func TestTheConditionalWritesOfTwoResourcesRunAtOnce(t *testing.T) {
	app, locks := lockingApp()
	_, first := app.holdResource(conditionalWrite(t.Context(), http.MethodPatch, "1"))
	_, second := app.holdResource(conditionalWrite(t.Context(), http.MethodPut, "2"))

	got := []any{first, second, slices.Sorted(maps.Keys(locks.held))}
	if want := []any{nil, nil, []string{"/users/1", "/users/2"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("errors of the writes and resources held = %v, want %v: both served at once", got, want)
	}
}

func TestAConditionalWriteHoldsItsResourceWhileItsHandlerRuns(t *testing.T) {
	var held int

	request, locks := lockingWrite(t)
	request.route.handler = func(*Request) (any, error) { held = len(locks.held); return nil, nil }

	if _, err := call(request); err != nil || held != 1 {
		t.Errorf("call = %v with %d resources held during the handler, want no error and 1", err, held)
	}
}
