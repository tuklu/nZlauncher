package intent

import "testing"

func TestTimeWordInPhrase(t *testing.T) {
	asks := NewAsks([]Ask{{ID: "lamp", Say: []string{"night lamp"}}, {ID: "alarm", Say: []string{"wake me"}}})
	if got := asks.Match("my night lamp"); len(got) == 0 || got[0].Score < 1 || got[0].Value {
		t.Errorf("night belongs to the phrase: %+v", got)
	}
	if got := asks.Match("wake me tomorrow"); len(got) == 0 || got[0].Score < 1 || !got[0].Value {
		t.Errorf("tomorrow is a value: %+v", got)
	}
}
