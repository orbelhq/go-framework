package orbel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"mime/multipart"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/problem"
)

// Idempotent runs a POST or a PATCH once, however many times its client sends it with the same Idempotency-Key: the
// others get the answer of the first, with Idempotent-Replayed: true (draft-ietf-httpapi-idempotency-key-header). 400
// without a key, 409 while the first one runs, 422 when the key came with another request. An error and a 5xx are not
// kept: nothing was written, and the key serves again.
//
// The handler runs in a transaction of App.Storage, which also keeps its answer, for IDEMPOTENCY_LIFETIME seconds: do
// not answer a secret, and call no slow service. The table is one of your migrations, which orbel make migration
// idempotency writes for your database: New refuses to start without it.
//
// A key belongs to the account of RequireSession, or else to the Authorization that the client sends: a middleware that
// signs clients in another way names them WithActor.
//
// Experimental: it follows a draft of the IETF, and may change in a minor release.
func (route *Route) Idempotent() *Route {
	route.isIdempotent = true

	return route
}

// checkIdempotency refuses a key that no client would send.
func (route *Route) checkIdempotency() error {
	if !route.isIdempotent {
		return nil
	}

	if route.Method != http.MethodPost && route.Method != http.MethodPatch {
		return errors.New("only a POST or a PATCH is Idempotent: HTTP says so of the others")
	}

	if route.isTool {
		return errors.New("an AI agent sends no Idempotency-Key")
	}

	return nil
}

// actorKey is the key of the actor of a request in its context.
type actorKey struct{}

// WithActor names who sends a request, for a middleware that signs clients in without the sessions of Orbel, so that
// the Idempotency-Key of a client is never that of another one:
//
//	next.ServeHTTP(w, r.WithContext(orbel.WithActor(r.Context(), tenant+"/"+user)))
func WithActor(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, actorKey{}, id)
}

// attempt is a request with its Idempotency-Key: the row that keeps its answer, what it asks for, and a mark of its
// own, which tells it from another request with the same key.
type attempt struct {
	id, fingerprint, owner string
}

// sentKey is the text of the draft, "8e03978e-...", or the same without its quotes, as most clients send it.
var sentKey = regexp.MustCompile(`^(?:"([!#-\[\]-~]{1,255})"|([!#-\[\]-~]{1,255}))$`)

// replayedHeader tells a client that the answer is the one that its key already got.
const replayedHeader = "Idempotent-Replayed"

// answerOnce answers a request of an Idempotent route: with the answer that its key already got, or else as answer
// does.
func (a *App) answerOnce(w http.ResponseWriter, request *Request) error {
	key := sentKey.FindStringSubmatch(strings.Join(request.Header.Values("Idempotency-Key"), ", "))
	if key == nil {
		return problem.New(http.StatusBadRequest,
			"Send an Idempotency-Key, such as a new UUID, and the same one to try again.")
	}

	body := &hashedBody{ReadCloser: request.Body, sum: sha256.New()}
	request.Body = body

	in, err := request.route.read(w, request.Request)
	if err != nil {
		return err
	}

	current := attempt{id: request.keyID(key[1] + key[2]), owner: newOwner()}
	if current.fingerprint, err = request.fingerprint(body); err != nil {
		return err
	}

	return a.runOnce(w, request, once{attempt: current, in: in})
}

// once is an attempt with the input of its request, checked.
type once struct {
	attempt
	in reflect.Value
}

// runOnce writes the answer that the key of the attempt got, or runs the handler and keeps its answer.
func (a *App) runOnce(w http.ResponseWriter, request *Request, current once) error {
	kept, err := a.keys.claim(request.Context(), current.attempt)
	if err != nil {
		return err
	}

	if kept != nil {
		w.Header().Set(replayedHeader, "true")
	} else {
		kept, err = a.keys.keep(request.Context(), current.attempt, func(ctx context.Context) (*representation, error) {
			return a.run(request.with(ctx), current.in)
		})
	}

	if err == nil {
		kept.write(w, request.Request)
	}

	return err
}

// with is the request in another context, before its handler compared anything.
func (r *Request) with(ctx context.Context) *Request {
	return &Request{Request: r.WithContext(ctx), route: r.route, page: r.page, session: r.session}
}

// keyID is the row of the key: a client, a method, a path and a key.
func (r *Request) keyID(key string) string {
	return digestOf(r.actor(), r.Method, r.URL.EscapedPath(), key)
}

// actor is whose key it is: the account of the session, the actor that a middleware named, or else the Authorization.
// Without any, every client shares the keys, which only a random one tells apart.
func (r *Request) actor() string {
	if r.session != nil {
		return "actor " + r.session.Account()
	}

	if id, isNamed := r.Context().Value(actorKey{}).(string); isNamed {
		return "actor " + id
	}

	return "header " + r.Header.Get("Authorization")
}

// fingerprint is what the request asks for. The bytes of a form change with its boundary: its fields and its files are
// what it asks for.
func (r *Request) fingerprint(body *hashedBody) (string, error) {
	sent := hex.EncodeToString(body.sum.Sum(nil))

	if r.MultipartForm != nil {
		var err error

		if sent, err = formDigest(r.MultipartForm); err != nil {
			return "", err
		}
	}

	return digestOf(r.URL.RawQuery, r.Header.Get("Accept-Version"), sent), nil
}

// hashedBody hashes the body as the route reads it.
type hashedBody struct {
	io.ReadCloser

	sum hash.Hash
}

func (b *hashedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	_, _ = b.sum.Write(p[:n]) // A hash never fails.

	return n, err
}

// formDigest is the digest of the fields of a form and of the content of its files.
func formDigest(form *multipart.Form) (string, error) {
	files := map[string][]string{}

	for field, headers := range form.File {
		sums, err := fileDigests(headers)
		if err != nil {
			return "", err
		}

		files[field] = sums
	}

	// A map of texts always encodes, its keys sorted.
	content, _ := json.Marshal([]any{form.Value, files})

	return digest(string(content)), nil
}

// fileDigests are the digests of the content of files, in their order.
func fileDigests(headers []*multipart.FileHeader) ([]string, error) {
	sums := make([]string, len(headers))

	for i, header := range headers {
		var err error

		if sums[i], err = fileDigest(header); err != nil {
			return nil, err
		}
	}

	return sums, nil
}

// fileDigest is the digest of the content of a file.
func fileDigest(header *multipart.FileHeader) (string, error) {
	file, err := header.Open()
	if err != nil {
		return "", err
	}

	defer func() { _ = file.Close() }()

	sum := sha256.New()
	_, err = io.Copy(sum, file)

	return hex.EncodeToString(sum.Sum(nil)), err
}

// digestOf is the digest of a list of texts, that JSON keeps apart.
func digestOf(texts ...string) string {
	content, _ := json.Marshal(texts)

	return digest(string(content))
}

// newOwner is the mark of an attempt: 128 random bits in hexadecimal.
func newOwner() string {
	mark := make([]byte, 16)
	_, _ = rand.Read(mark)

	return hex.EncodeToString(mark)
}

// Prune deletes what has expired and that nothing reads again: the entries of the cache, then the keys of the routes
// that are Idempotent. Run does it every hour; orbel cache prune does it for an API that never stays up that long.
func (a *App) Prune(ctx context.Context) error {
	err := a.cache.Prune(ctx)

	if a.firstIdempotent() != nil {
		err = errors.Join(err, a.keys.deleteExpired(ctx))
	}

	return err
}

// firstIdempotent is the first route that is Idempotent, nil without one.
func (a *App) firstIdempotent() *Route {
	if i := slices.IndexFunc(a.routes, func(route *Route) bool { return route.isIdempotent }); i >= 0 {
		return a.routes[i]
	}

	return nil
}

// checkKeys refuses an Idempotent route whose table cannot be read: each of its requests would answer 500.
func (a *App) checkKeys() error {
	route := a.firstIdempotent()
	if route == nil {
		return nil
	}

	if err := a.keys.check(); err != nil {
		return fmt.Errorf("orbel: %s is Idempotent and needs the table idempotency_keys, which orbel make migration "+
			"idempotency writes and orbel migrate creates: %w", route, err)
	}

	return nil
}
