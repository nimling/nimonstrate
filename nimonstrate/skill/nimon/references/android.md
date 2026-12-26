# Android devices

```
android devices                              every device adb knows, with serial or host:port, state, model and product
android connect <host:port>                  add a device over TCP
android shot [--out] [--region x,y,w,h] [--max-side <px>]   a png of the screen
android tree [--depth <n>]                   the uiautomator tree: class, resource id, text, content description, frame, clickable, enabled, focused
android tap <target|@x,y> [--hold <d>]       an id, a text, a content description or class:name of the tree, or a point; --hold is a long press
android swipe <x,y> <x,y> [--duration 300ms]
android press <key>... [--long] [--repeat <n>]   keys in order: remote, media, gamepad, or any KEYCODE_ name
android type <text>                          printable ASCII into the focused field
android launch <package[/activity]>          android stop <package>
android activity                             the package and activity in the foreground
android logcat [tag:priority]... [--grep <re>] [--lines 200] [--follow <d>]
android install <apk> [--downgrade --grant]  replaces the installed app
android record start [--name --size WxH --bit-rate n] | status | stop [--mp4 --gif] | export <id> [--format mp4,gif]
```

`android` drives a device or an emulator over `adb`, found on `PATH`, with no browser session and no daemon. `--serial` or `ANDROID_SERIAL` picks the device; with one ready device neither is needed. A device over the network is added with `connect` and named by its `host:port`.

Every point, frame and region is in screen pixels. The `scale` of a shot reply is png pixels per screen pixel, so a point of a picture shrunk with `--max-side` divided by it, plus the origin of `--region`, is a point to tap.

A target of `tap` is matched in order against a resource id, full or without its `<package>:id/`, an exact text or content description, a `class:name` such as `button:Play`, and last a substring of a text or description. It is looked for until `--timeout`. A screen that never goes idle, a playing video or a game, has no tree: `shot` shows it and `tap @x,y` or `press` drives it.

`press` takes `up`, `down`, `left`, `right`, `center`, `back`, `home`, `menu`, `recents`, `power`, `play_pause`, `play`, `pause`, `stop`, `next`, `previous`, `rewind`, `fast_forward`, `volume_up`, `volume_down`, `mute`, `search`, `settings`, `guide`, `info`, `channel_up`, `channel_down`, `enter`, `tab`, `space`, `escape`, `backspace`, `delete`, the gamepad's `button_a`, `button_b`, `button_x`, `button_y`, `button_l1`, `button_r1`, `button_l2`, `button_r2`, `button_thumbl`, `button_thumbr`, `button_start`, `button_select`, `button_mode`, a letter, a digit, or a `KEYCODE_` name or number.

`record start` leaves `screenrecord` running on the device, a new part every three minutes, until `record stop` pulls the parts and `ffmpeg` joins them. Sound is not recorded, and a screen that never changes records no frames. The video lands in the temp folder; `record export <id>`, the folder name `stop` prints, moves it to `<store>/android-<serial>/recordings`.

`logcat --lines` counts the log before the filters, so a narrow filter takes a larger number.

`install`, and every command that drives the device, is a write: a protected config asks before it runs.
