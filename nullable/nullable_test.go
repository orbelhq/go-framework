package nullable_test

import (
	"encoding/json"
	"testing"

	"github.com/orbelhq/go-framework/v3/nullable"
)

// change is a body that may set the seat, clear it, or leave it as it is.
type change struct {
	Seat nullable.Value[string] `json:"seat,omitzero"`
}

func TestAValueIsSetClearedOrLeftOut(t *testing.T) {
	for _, body := range []string{`{"seat":"A1"}`, `{"seat":null}`, `{}`} {
		var read change

		err := json.Unmarshal([]byte(body), &read)
		written, _ := json.Marshal(read)

		if err != nil || string(written) != body || read.Seat.Set != (body != `{}`) {
			t.Errorf("%s = %+v, then %s, %v", body, read.Seat, written, err)
		}
	}
}
