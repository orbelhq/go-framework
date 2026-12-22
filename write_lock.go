package orbel

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// writeLocks serialises, in this process, the conditional writes of each resource: a PUT, PATCH, DELETE or POST
// that carries If-Match or If-None-Match runs its handler alone among those of the same resource, its path without
// the version and with ids without leading zeros, so that two conditional writes of one resource never both pass
// CheckPrecondition. A write without If-Match or If-None-Match, a write through the path of another resource and a
// write of another instance are not serialised with it. A lock lives while a
// request holds or waits for it: the map holds the resources being written, not every resource ever written.
type writeLocks struct {
	mutex sync.Mutex
	held  map[string]*writeLock
}

// writeLock is the turn of one resource, which one request at a time holds, and the number of requests that hold it
// or wait for it.
type writeLock struct {
	turn  chan struct{}
	users int
}

// hold waits for the turn of the resource of a conditional write and returns its release; it returns a no-op for
// any other request. A request whose context ends while it waits gets the error of its context, which is logged and
// answered as a 500 like any error of a handler, and its handler is not called.
func (l *writeLocks) hold(r *Request) (func(), error) {
	if !isConditionalWrite(r.Request) {
		return func() {}, nil
	}

	return l.take(r.Context(), r.route.resourceKey(r.Request))
}

// take waits for the turn of the resource of key, unless the context ends first.
func (l *writeLocks) take(ctx context.Context, key string) (func(), error) {
	lock := l.join(key)

	select {
	case lock.turn <- struct{}{}:
		return func() { l.release(key, lock) }, nil
	case <-ctx.Done():
		l.leave(key, lock)

		return nil, ctx.Err()
	}
}

// join is the lock of the resource, counted as used by one more request.
func (l *writeLocks) join(key string) *writeLock {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	lock := l.held[key]
	if lock == nil {
		lock = &writeLock{turn: make(chan struct{}, 1)}
		l.held[key] = lock
	}

	lock.users++

	return lock
}

// release gives the turn of the resource to the next request, then leaves its lock.
func (l *writeLocks) release(key string, lock *writeLock) {
	<-lock.turn
	l.leave(key, lock)
}

// leave counts the lock of the resource as used by one less request, and forgets it when no request uses it.
func (l *writeLocks) leave(key string, lock *writeLock) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	lock.users--
	if lock.users == 0 {
		delete(l.held, key)
	}
}

// isConditionalWrite tells whether the request changes a resource on the condition of its If-Match or
// If-None-Match.
func isConditionalWrite(r *http.Request) bool {
	return !isSafeMethod(r.Method) && (r.Header.Get("If-Match") != "" || r.Header.Get("If-None-Match") != "")
}

// resourceKey is the path of the resource that the request writes, the same whatever the version that asks for it
// and however its ids are written: /users/1 for /v1/users/01 and for /v2/users/1. A resource that the path does not
// name, such as /me, has one lock for all its clients.
func (route *Route) resourceKey(r *http.Request) string {
	path := route.path(func(name string) string { return canonicalValue(name, r.PathValue(name)) })
	_, unversioned, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")

	return "/" + unversioned
}

// canonicalValue is the value of a path parameter as one resource has it: an id without its leading zeros.
func canonicalValue(name, value string) string {
	if !isID(name) {
		return value
	}

	id, _ := strconv.Atoi(value)

	return strconv.Itoa(id)
}
