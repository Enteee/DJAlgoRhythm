package webchat

import (
	"context"
	"errors"
	"sync"
	"testing"

	"djalgorhythm/internal/netd"
)

const testSpeaker = "54:60:09:e8:74:02"

// fakeDevices is a network helper in memory.
type fakeDevices struct {
	mu      sync.Mutex
	granted map[string]bool
	// macs maps a leased IP to its device, for MACForIP.
	macs map[string]string
	fail bool
}

func (f *fakeDevices) MACForIP(_ context.Context, ip string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail {
		return "", errors.New("helper down")
	}

	return f.macs[ip], nil
}

func (f *fakeDevices) List(context.Context) ([]netd.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail {
		return nil, errors.New("helper down")
	}

	return []netd.Device{{MAC: testSpeaker, Vendor: "Google, Inc.", Connected: true, Granted: f.granted[testSpeaker]}}, nil
}

func (f *fakeDevices) SetInternet(_ context.Context, mac string, allow bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail {
		return errors.New("helper down")
	}
	f.granted[mac] = allow

	return nil
}

func newDeviceRoom(t *testing.T, devices DeviceController) (admin, guest *client) {
	t.Helper()

	config := &Config{}
	if devices != nil {
		config.Devices = devices
	}

	room := newTestRoom(t, config)
	admin = room.connect(t, room.join(t, room.frontend.invites.adminToken))
	guest = room.connect(t, room.join(t, room.frontend.invites.guestToken))

	return admin, guest
}

func (c *client) awaitDevices(t *testing.T) []netd.Device {
	t.Helper()

	event := c.await(t, func(e *serverEvent) bool { return e.Type == eventDevices && e.Devices != nil })

	return *event.Devices
}

func TestOnlyAdminsAreToldAboutDeviceControl(t *testing.T) {
	admin, guest := newDeviceRoom(t, &fakeDevices{granted: map[string]bool{}})

	if !admin.hello.DeviceControl {
		t.Error("an admin's hello does not offer device control")
	}
	if guest.hello.DeviceControl {
		t.Error("a guest's hello offers device control")
	}
}

func TestAdminListsAndGrantsDevices(t *testing.T) {
	fake := &fakeDevices{granted: map[string]bool{}}
	admin, _ := newDeviceRoom(t, fake)

	admin.send(t, &clientAction{Type: actionListDevices})
	if devices := admin.awaitDevices(t); len(devices) != 1 || devices[0].Granted {
		t.Fatalf("devices = %+v, want the speaker without internet", devices)
	}

	admin.send(t, &clientAction{Type: actionSetDeviceInternet, MAC: "54-60-09-E8-74-02", Allow: true})
	if devices := admin.awaitDevices(t); len(devices) != 1 || !devices[0].Granted {
		t.Fatalf("after granting, devices = %+v", devices)
	}

	if !fake.granted[testSpeaker] {
		t.Error("the grant did not reach the helper (or the MAC was not normalized)")
	}
}

func TestGuestsCannotSeeOrChangeDevices(t *testing.T) {
	fake := &fakeDevices{granted: map[string]bool{}}
	_, guest := newDeviceRoom(t, fake)

	guest.send(t, &clientAction{Type: actionListDevices})
	guest.awaitError(t, codeAdminOnly)

	guest.send(t, &clientAction{Type: actionSetDeviceInternet, MAC: testSpeaker, Allow: true})
	guest.awaitError(t, codeAdminOnly)

	if fake.granted[testSpeaker] {
		t.Error("a guest granted a device internet")
	}
}

func TestRoomAdminsCanManageDevicesToo(t *testing.T) {
	admin, guest := newDeviceRoom(t, &fakeDevices{granted: map[string]bool{}})

	admin.setRole(t, guest, true)
	if hello := guest.awaitRole(t, "admin"); !hello.DeviceControl {
		t.Error("a promoted admin's hello does not offer device control")
	}

	guest.send(t, &clientAction{Type: actionListDevices})
	guest.awaitDevices(t)
}

func TestWithoutAHelperThereIsNoDevicePanel(t *testing.T) {
	admin, _ := newDeviceRoom(t, nil)

	if admin.hello.DeviceControl {
		t.Error("device control offered without a helper")
	}

	admin.send(t, &clientAction{Type: actionListDevices})
	admin.awaitError(t, codeNoDeviceControl)
}

func TestAHelperFailureIsReportedNotHidden(t *testing.T) {
	admin, _ := newDeviceRoom(t, &fakeDevices{fail: true})

	admin.send(t, &clientAction{Type: actionSetDeviceInternet, MAC: testSpeaker, Allow: true})
	admin.awaitError(t, codeDevicesUnavailable)
}
