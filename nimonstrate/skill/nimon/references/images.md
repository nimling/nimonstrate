# Pictures

```
image stats <png> [--region x,y,w,h] [--fail-blank --blank-share 99.5 --tolerance 8]
image diff <before> <after> [more...] [--region x,y,w,h] [--fail-still --min-share 0.1 --tolerance 8]
image text <png> [--find <s|/re/>] [--region x,y,w,h]
```

`image` measures a png without a model and needs no session and no app: a browser `shot`, a `desktop shot` or any path. Regions and boxes are pixels of the picture.

`stats` prints `width`, `height`, `mean_luminance` from 0 to 1, `black_share` and `white_share`, `top_color` with `top_share`, `dominant`, `edge_density`, the percent of pixels on a hard edge, and `blank`: at least `--blank-share` percent of the pixels within `--tolerance` of the most common colour. Transparent pixels, the rounded corners of a window capture, are left out. A shot of a whole window keeps its title bar, so measure a render with `--region` below it. `--fail-blank` exits 1.

`diff` takes two pictures, or a series in order, and prints `changed`, `changed_share`, `changed_pixels`, `regions`, the boxes of what changed, largest first and at most 20, and `steps`, the percent changed from each picture to the next. `changed` is one step above `--min-share` percent. Pictures of another size set `resized`. `--fail-still` exits 1 when nothing changed.

`text` reads the picture with the macOS Vision framework, macOS only: `text`, `confidence`, `box`, `cx`, `cy` per line. `--find` keeps the matches and exits 1 when there is none. The boxes of a browser `shot` are pixels, which are css pixels times the scale of the session.
