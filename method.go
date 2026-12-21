package orbel

import "net/http"

// isSafeMethod tells whether the method changes nothing (RFC 9110 §9.2.1): GET, HEAD or OPTIONS.
func isSafeMethod(method string) bool {
	return isReadMethod(method) || method == http.MethodOptions
}

// isReadMethod tells whether the method reads a resource: GET or HEAD.
func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}
