# Recording and video

```
record start [--name <name>]
record stop [--mp4] [--gif] [--no-zoom]      NIMON_RECORD_FORMAT when neither flag is given
record status | list | export <id> --format mp4,gif   export keeps the recording: it moves to <store>/<host>/recordings
video edit <file> [--audio <file>] [--follow-cursor --sample 5 --view 5cm|180px --zoom-out auto|<s>|none --cursor <png>] [--out <mp4>]
caption <text> [--for 2s]                spotlight <target|off>  zoom <target|x,y,w,h|reset>      overlay keys|cursor|all on|off
overlay burst confetti|emoji|off [--when click,keys] [--emoji 🎉🚀]
```

A recording is a folder in the temp folder of the session, gone when the session closes unless `record export` moved it to `<store>/<host>/recordings/`, with frames, `timeline.json`, `steps.json`, `console.json`, `network.json`, `report.md` and the videos. Elements matching `NIMON_RECORD_REDACT` or carrying `data-nim-redact` are pixelated.

`overlay burst` throws confetti, or emoji rising from the point, on every click, every keystroke, or both with `--when click,keys`, for the open session; `NIMON_BURST`, `NIMON_BURST_WHEN` and `NIMON_BURST_EMOJI` set it for every session. It is off by default. `zoom` writes a camera keyframe applied when the video is composed; the live page never moves.

## Editing a video file

`video edit` works on any video file, a macOS screen recording made outside nimon included, and needs no session. `--audio` replaces the sound with the file given, looped to the length of the video; without it the original sound is kept.

`--follow-cursor` finds the OS cursor with ffmpeg `find_rect` on `--sample` frames a second, not every frame, smooths the path over three samples and writes one camera keyframe per sample, so the camera eases between them through the same camera `record` composes with. `--view` is the height of the screen kept around the cursor: in px, or in cm on the display the video was recorded on, read from the attached display whose pixel size matches the video; with no such display attached it refuses and `--view` is given in px. `--zoom-out auto` returns to the full frame at the first scene change, a window or a page appearing, and tracking stops there; seconds name the moment, `none` follows to the end.

The built in cursor is the macOS arrow at 1x and 2x, the better match chosen on the first two seconds; when it is not found, cut the cursor from one frame and pass it as `--cursor`. The result names the file, the zoom, the zoom out and how many samples found the cursor. Read the video's frames as a contact sheet of a few frames, never frame by frame, to keep the cost down.
