package understand

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReword(t *testing.T) {
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"small"}]}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		asked = string(body)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"command":" wifi off "}`}}}})
	}))
	defer server.Close()
	got, err := Reword(server.URL+"/v1/", "", "get me off the network", []string{"wifi {on|off}"})
	if err != nil || got != "wifi off" {
		t.Errorf("got %q %v", got, err)
	}
	if !strings.Contains(asked, `"model":"small"`) || !strings.Contains(asked, "get me off the network") || !strings.Contains(asked, "wifi {on|off}") {
		t.Errorf("asked %s", asked)
	}
}
