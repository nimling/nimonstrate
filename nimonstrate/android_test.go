package nimonstrate

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

const fakeAdbScript = `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_ADB/log"
if [ "$1" = devices ]; then cat "$FAKE_ADB/devices"; exit 0; fi
if [ "$1" = connect ]; then echo "connected to $2"; exit 0; fi
shift 2
case "$*" in
"exec-out screencap -p") echo "[Warning] Multiple displays were found"; cat "$FAKE_ADB/screen.png" ;;
*"uiautomator dump"*) cat "$FAKE_ADB/tree.xml" ;;
*"dumpsys activity"*) echo "    mResumedActivity: ActivityRecord{1a2b u0 com.example.tv/.MainActivity t12}" ;;
*"resolve-activity"*LEANBACK*) echo "No activity found" ;;
*"resolve-activity"*) printf 'priority=0\ncom.example.tv/.MainActivity\n' ;;
*"logcat"*) printf 'I/Game: started\nE/Game: FATAL boom\n' ;;
"shell cat > "*) cat > "$FAKE_ADB/run.sh" ;;
*"setsid sh run.sh"*) echo started ;;
*"rm -f running"*) echo part-1001.mp4; echo part-1002.mp4 ;;
"pull "*) cp "$FAKE_ADB/part.mp4" "$3" ;;
"install "*) echo Success ;;
esac
`

const fakeTree = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation="0"><node class="android.widget.FrameLayout" bounds="[0,0][1920,1080]" enabled="true"><node class="android.widget.TextView" resource-id="com.example.tv:id/title" text="Settings" bounds="[100,100][300,200]" enabled="true" /><node class="android.widget.Button" content-desc="Play now" clickable="true" bounds="[400,400][600,500]" enabled="true" /></node></hierarchy>`

func fakeAdb(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake adb is a shell script")
	}
	pinHome(t)
	dir := t.TempDir()
	var screen bytes.Buffer
	if err := png.Encode(&screen, image.NewRGBA(image.Rect(0, 0, 192, 108))); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{
		"adb":        []byte(fakeAdbScript),
		"screen.png": screen.Bytes(),
		"tree.xml":   []byte(fakeTree),
		"devices":    []byte("List of devices attached\n10.0.0.2:5555 device product:p model:Box device:d\nemulator-5554 offline\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKE_ADB", dir)
	t.Setenv(androidSerialEnv, "")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func fakeAdbLog(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil {
		return ""
	}
	return string(raw)
}

func TestAndroidDevicesAndSerialPick(t *testing.T) {
	dir := fakeAdb(t)

	var listed []androidDevice
	jsonCLI(t, &listed, "android", "devices")
	if len(listed) != 2 || listed[0].Serial != "10.0.0.2:5555" || listed[0].Model != "Box" || listed[1].State != "offline" {
		t.Fatalf("devices are %+v", listed)
	}

	okCLI(t, "android", "connect", "10.0.0.2:5555")
	okCLI(t, "android", "press", "back")
	if !strings.Contains(fakeAdbLog(t, dir), "-s 10.0.0.2:5555 shell input keyboard keyevent KEYCODE_BACK") {
		t.Fatalf("the only ready device is not picked: %s", fakeAdbLog(t, dir))
	}

	if code, _, errOut := runCLI(t, "android", "press", "back", "--serial", "emulator-5554"); code != cli.ExitRefused {
		t.Fatalf("an offline device exits %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "android", "press", "back", "--serial", "nope"); code != cli.ExitRefused {
		t.Fatalf("an unknown device exits %d: %s", code, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "devices"), []byte("a device\nb device\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "android", "press", "back"); code != cli.ExitRejected || !strings.Contains(errOut, "a, b") {
		t.Fatalf("two ready devices without --serial exit %d: %s", code, errOut)
	}
	t.Setenv(androidSerialEnv, "b")
	okCLI(t, "android", "press", "home")
	if !strings.Contains(fakeAdbLog(t, dir), "-s b shell input keyboard keyevent KEYCODE_HOME") {
		t.Fatalf("ANDROID_SERIAL does not pick: %s", fakeAdbLog(t, dir))
	}
}

func TestAndroidInput(t *testing.T) {
	dir := fakeAdb(t)

	okCLI(t, "android", "press", "down", "center", "button_a", "play_pause", "KEYCODE_F1")
	okCLI(t, "android", "press", "center", "--long")
	okCLI(t, "android", "tap", "@10,20")
	okCLI(t, "android", "tap", "@10,20", "--hold", "1s")
	okCLI(t, "android", "swipe", "1,2", "3,4", "--duration", "500ms")
	okCLI(t, "android", "type", "it's 100%sure")
	okCLI(t, "android", "tap", "title")
	okCLI(t, "android", "tap", "button:play now")
	okCLI(t, "android", "launch", "com.example.tv")
	okCLI(t, "android", "stop", "com.example.tv")

	log := fakeAdbLog(t, dir)
	for _, wanted := range []string{
		"input dpad keyevent KEYCODE_DPAD_DOWN && input dpad keyevent KEYCODE_DPAD_CENTER && input gamepad keyevent KEYCODE_BUTTON_A && input keyboard keyevent KEYCODE_MEDIA_PLAY_PAUSE && input keyboard keyevent KEYCODE_F1",
		"input dpad keyevent --longpress KEYCODE_DPAD_CENTER",
		"input tap 10 20",
		"input swipe 10 20 10 20 1000",
		"input swipe 1 2 3 4 500",
		`input text 'it'\''s%s100%' && input text 'sure'`,
		"input tap 200 150",
		"input tap 500 450",
		"am start -n 'com.example.tv/.MainActivity'",
		"am force-stop com.example.tv",
	} {
		if !strings.Contains(log, wanted) {
			t.Fatalf("adb was not given %q:\n%s", wanted, log)
		}
	}

	for _, args := range [][]string{
		{"android", "press", "banana"},
		{"android", "press", "back", "--repeat", "0"},
		{"android", "tap", "@x"},
		{"android", "swipe", "1", "2,3"},
		{"android", "type", "blåbær"},
		{"android", "stop", "com.example;reboot"},
	} {
		if code, _, errOut := runCLI(t, args...); code != cli.ExitRejected {
			t.Fatalf("%v exits %d, not 2: %s", args, code, errOut)
		}
	}
	if code, _, errOut := runCLI(t, "android", "tap", "Nothing here", "--timeout", "1ms"); code != cli.ExitRefused {
		t.Fatalf("a target that is not on screen exits %d: %s", code, errOut)
	}
}

func TestAndroidReads(t *testing.T) {
	fakeAdb(t)

	var shot androidShot
	jsonCLI(t, &shot, "android", "shot", "--out", "screen.png", "--max-side", "96")
	if shot.Box != "96x54" || shot.Scale != 0.5 || !fileExists(shot.Path) {
		t.Fatalf("the shot is %+v", shot)
	}

	var root androidElement
	jsonCLI(t, &root, "android", "tree")
	if len(root.Children) != 2 || root.Children[0].Frame != (box{X: 100, Y: 100, W: 200, H: 100}) || root.Children[1].Desc != "Play now" {
		t.Fatalf("the tree is %+v", root)
	}
	var out strings.Builder
	androidOutline(&out, root, 0, 0)
	wanted := "FrameLayout 0.00,0.00 1920.00x1080.00\n  TextView #title \"Settings\" 100.00,100.00 200.00x100.00\n  Button = \"Play now\" 400.00,400.00 200.00x100.00 clickable\n"
	if out.String() != wanted {
		t.Fatalf("the outline reads:\n%s", out.String())
	}

	var foreground androidActivity
	jsonCLI(t, &foreground, "android", "activity")
	if foreground != (androidActivity{Package: "com.example.tv", Activity: ".MainActivity"}) {
		t.Fatalf("the foreground is %+v", foreground)
	}

	if log := okCLI(t, "android", "logcat", "Game:I", "*:S", "--grep", "FATAL"); log != "E/Game: FATAL boom\n" {
		t.Fatalf("logcat is %q", log)
	}
	if !strings.Contains(fakeAdbLog(t, os.Getenv("FAKE_ADB")), "logcat -v time -d -t 200 Game:I *:S") {
		t.Fatalf("the filter is not given to logcat as typed: %s", fakeAdbLog(t, os.Getenv("FAKE_ADB")))
	}
	if code, _, errOut := runCLI(t, "android", "logcat", "--", "-c"); code != cli.ExitRejected {
		t.Fatalf("a logcat flag passed as a filter exits %d: %s", code, errOut)
	}
}

func TestAndroidInstallIsGuarded(t *testing.T) {
	dir := fakeAdb(t)
	if err := os.WriteFile("app.apk", []byte("apk"), 0o644); err != nil {
		t.Fatal(err)
	}

	okCLI(t, "android", "install", "app.apk", "--grant")
	if !strings.Contains(fakeAdbLog(t, dir), "install -r -g ") {
		t.Fatalf("the apk is not installed: %s", fakeAdbLog(t, dir))
	}
	okCLI(t, "config", "set", "--to", "prd", "protected=true")
	if code, _, errOut := runCLI(t, "android", "install", "app.apk", "--config", "prd"); code != cli.ExitRefused {
		t.Fatalf("an install on a protected config exits %d: %s", code, errOut)
	}
}

func TestAndroidRecordChainsPartsAndExports(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := fakeAdb(t)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=black:s=64x64:d=1:r=10", "-pix_fmt", "yuv420p", filepath.Join(dir, "part.mp4")).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}

	if code, _, errOut := runCLI(t, "android", "record", "stop"); code != cli.ExitRefused {
		t.Fatalf("stop with nothing running exits %d: %s", code, errOut)
	}
	var started androidRecordStatus
	jsonCLI(t, &started, "android", "record", "start", "--name", "Menu walk")
	script, err := os.ReadFile(filepath.Join(dir, "run.sh"))
	if err != nil || !strings.Contains(string(script), "screenrecord --time-limit 180 part-$i.mp4") || !strings.Contains(string(script), "while [ -f running ]") {
		t.Fatalf("the device script does not chain parts: %v %s", err, script)
	}
	if code, _, errOut := runCLI(t, "android", "record", "start"); code != cli.ExitRefused {
		t.Fatalf("a second start exits %d: %s", code, errOut)
	}

	var video androidVideo
	jsonCLI(t, &video, "android", "record", "stop", "--mp4", "--gif")
	if video.Parts != 2 || video.Duration < androidRecordLimit+0.9 || filepath.Base(video.MP4) != "menu-walk.mp4" || !fileExists(video.MP4) || !fileExists(video.GIF) {
		t.Fatalf("the video is %+v", video)
	}

	var kept androidVideo
	jsonCLI(t, &kept, "android", "record", "export", filepath.Base(started.Dir))
	if !strings.Contains(kept.MP4, filepath.Join("android-10-0-0-2-5555", "recordings")) || !fileExists(kept.MP4) || fileExists(video.MP4) {
		t.Fatalf("the kept video is %+v", kept)
	}
}

func TestAndroidTools(t *testing.T) {
	pinHome(t)

	hints := map[string]map[string]any{}
	for _, tool := range cli.Tools(rootCmd, pluginName) {
		hints[tool.Name] = tool.Annotations
	}
	for name, readOnly := range map[string]bool{
		"android_devices": true, "android_shot": true, "android_tree": true, "android_activity": true, "android_logcat": true, "android_record_status": true,
		"android_connect": false, "android_tap": false, "android_swipe": false, "android_press": false, "android_type": false, "android_launch": false,
		"android_stop": false, "android_install": false, "android_record_start": false, "android_record_stop": false, "android_record_export": false,
	} {
		found, listed := hints[name]
		if !listed {
			t.Fatalf("no tool %s", name)
		}
		if (found["readOnlyHint"] == true) != readOnly {
			t.Fatalf("%s is annotated %+v", name, found)
		}
	}
}
