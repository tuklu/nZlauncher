package intent

import "testing"

func TestTimeWordInPhrase(t *testing.T) {
	asks := NewAsks([]Ask{{ID: "lamp", Say: []string{"night lamp"}}, {ID: "alarm", Say: []string{"wake me"}}})
	if got := asks.Match("my night lamp", noNames); len(got) == 0 || got[0].Score < 1 || got[0].Value {
		t.Errorf("night belongs to the phrase: %+v", got)
	}
	if got := asks.Match("wake me tomorrow", noNames); len(got) == 0 || got[0].Score < 1 || !got[0].Value {
		t.Errorf("tomorrow is a value: %+v", got)
	}
}

func TestLoneSuffix(t *testing.T) {
	NewAsks([]Ask{{ID: "x", Say: []string{"night lamp"}}}).Match("what 's up", noNames)
}

func TestNameIsNotASlip(t *testing.T) {
	asks := NewAsks([]Ask{{ID: "alert", Say: []string{"alert sound"}}, {ID: "x", Say: []string{"night lamp"}}})
	if got := asks.Match("albert sound test", noNames); len(got) == 0 || got[0].Score < 0.75 {
		t.Error("albert is alert misspelt when nothing here is called that")
	}
	if got := asks.Match("albert sound test", func(w string) bool { return w == "albert" }); len(got) > 0 && got[0].Score > 0.5 {
		t.Errorf("albert is a name: %+v", got)
	}
}

func noNames(string) bool { return false }
