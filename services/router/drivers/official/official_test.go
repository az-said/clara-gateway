package official

import (
	"strings"
	"testing"
)

func TestErrNotPublished(t *testing.T) {
	err := ErrNotPublished("dots")
	if err == nil || !strings.Contains(err.Error(), "dots") || !strings.Contains(err.Error(), "not published") {
		t.Fatal(err)
	}
}
