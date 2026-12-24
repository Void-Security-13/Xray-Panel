package sub

import (
	"io"
	"testing"
)

func TestDefaultPageRenders(t *testing.T) {
	data := map[string]any{"enabled": true, "expire": int64(0), "lastOnline": int64(0), "links": []string{"vless://a@b:1#c"}, "emails": []string{"x"}}
	if err := defaultPage.Execute(io.Discard, data); err != nil {
		t.Fatal(err)
	}
}
