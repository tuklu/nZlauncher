//go:build dbusmock

package platform

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type stuck struct{}

func (stuck) GetServerInformation() (string, string, string, string, *dbus.Error) {
	select {}
}

func TestHungServiceDoesNotHangQueries(t *testing.T) {
	const name = "org.freedesktop.Notifications"
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Export(stuck{}, "/org/freedesktop/Notifications", name)
	if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Skip("needs a bus of its own: dbus-run-session -- go test -tags dbusmock ./internal/platform")
	}
	done := make(chan bool)
	go func() { Detect(); done <- true }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("still waiting for a notification daemon that hangs")
	}
}
