package commands

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestRenderSystemdService(t *testing.T) {
	unit := renderSystemdService("/opt/mineos/mineos", "/opt/mineos", "mc")

	wants := []string{
		"Type=oneshot",
		"ExecStart=/opt/mineos/mineos watch --once",
		"WorkingDirectory=/opt/mineos",
		"User=mc",
	}
	for _, want := range wants {
		if !strings.Contains(unit, want) {
			t.Errorf("systemd service missing %q\n%s", want, unit)
		}
	}

	notWants := []string{
		"[Install]",
		"Restart=",
	}
	for _, notWant := range notWants {
		if strings.Contains(unit, notWant) {
			t.Errorf("systemd service should not contain %q\n%s", notWant, unit)
		}
	}
}

func TestRenderSystemdServiceNoUser(t *testing.T) {
	unit := renderSystemdService("/opt/mineos/mineos", "/opt/mineos", "")

	if strings.Contains(unit, "User=") {
		t.Errorf("systemd service should not contain a User= line when runUser is empty\n%s", unit)
	}
}

func TestRenderSystemdPath(t *testing.T) {
	unit := renderSystemdPath("/opt/mineos/data")

	wants := []string{
		"PathExists=/opt/mineos/data/update-request.json",
		"Unit=mineos-watch.service",
		"WantedBy=multi-user.target",
	}
	for _, want := range wants {
		if !strings.Contains(unit, want) {
			t.Errorf("systemd path unit missing %q\n%s", want, unit)
		}
	}
}

func TestRenderLaunchdPlist(t *testing.T) {
	plist := renderLaunchdPlist("net.mineos.watch", "/opt/mineos/mineos", "/opt/mineos", "/opt/mineos/data")

	wants := []string{
		"net.mineos.watch",
		"/opt/mineos/mineos",
		"watch",
		"--once",
		"<key>WatchPaths</key>",
		"/opt/mineos/data",
	}
	for _, want := range wants {
		if !strings.Contains(plist, want) {
			t.Errorf("launchd plist missing %q\n%s", want, plist)
		}
	}

	notWants := []string{
		"RunAtLoad",
		"KeepAlive",
	}
	for _, notWant := range notWants {
		if strings.Contains(plist, notWant) {
			t.Errorf("launchd plist should not contain %q\n%s", notWant, plist)
		}
	}

	var anything interface{}
	if err := xml.Unmarshal([]byte(plist), &anything); err != nil {
		t.Errorf("launchd plist is not valid XML: %v\n%s", err, plist)
	}
}
