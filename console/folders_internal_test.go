package console

import (
	"errors"
	"testing"
)

func TestTheWalkOfTheFoldersStopsAtAnError(t *testing.T) {
	unreadable := errors.New("permission denied")

	if err := (&folderWalk{}).visit("locked", nil, unreadable); !errors.Is(err, unreadable) {
		t.Errorf("visit = %v, want the error of the walk", err)
	}
}
