# Pictures

```
image stats <png> [--region x,y,w,h] [--fail-blank --blank-share 99.5 --tolerance 8]
image diff <before> <after> [more...] [--region x,y,w,h] [--fail-still --min-share 0.1 --tolerance 8]
image text <png> [--find <s|/re/>] [--region x,y,w,h]
image scan <png> [more...] --for <what> [--subject <s>] [--grid CxR] [--region x,y,w,h] [--zoom 2] [--model <name>] [--host <url>] [--mark <png>] [--fail-found]
```

`image` needs no session and no app: a browser `shot`, a `desktop shot` or any path. `stats`, `diff` and `text` measure without a model. Regions and boxes are pixels of the picture.

`stats` prints `width`, `height`, `mean_luminance` from 0 to 1, `black_share` and `white_share`, `top_color` with `top_share`, `dominant`, `edge_density`, the percent of pixels on a hard edge, and `blank`: at least `--blank-share` percent of the pixels within `--tolerance` of the most common colour. Transparent pixels, the rounded corners of a window capture, are left out. A shot of a whole window keeps its title bar, so measure a render with `--region` below it. `--fail-blank` exits 1.

`diff` takes two pictures, or a series in order, and prints `changed`, `changed_share`, `changed_pixels`, `regions`, the boxes of what changed, largest first and at most 20, and `steps`, the percent changed from each picture to the next. `changed` is one step above `--min-share` percent. Pictures of another size set `resized`. `--fail-still` exits 1 when nothing changed.

`text` reads the picture with the macOS Vision framework, macOS only: `text`, `confidence`, `box`, `cx`, `cy` per line. `--find` keeps the matches and exits 1 when there is none. The boxes of a browser `shot` are pixels, which are css pixels times the scale of the session.

`scan` has a local vision model in ollama look so that nobody has to open picture after picture; it is not a scored check, and a `found` is where to look, not a verdict to trust unseen. The picture, or its `--region`, is cut into `--grid` tiles numbered row by row from 1, each enlarged `--zoom` times. Each tile is `found` when the model sees what `--for` names, `clear` when not, `absent` when `--subject` is given and the tile does not show it, and `unclear` for any other answer, kept in `note`. It prints `model`, `for`, `subject`, `found` and per picture `file`, `width`, `height`, `found`, `marked` and `tiles` with `n`, `box`, `verdict`, `note`. `--mark` writes a copy with the found tiles boxed and numbered, with several pictures the index before the extension, and nothing when none is found. `--fail-found` exits 1. The model is `--model`, `NIMON_SCAN_MODEL` or `qwen3.5:9b`, pulled with `ollama pull`; the server `--host`, `OLLAMA_HOST` or `http://localhost:11434`; a tile has 120 s.
