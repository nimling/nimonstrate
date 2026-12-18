# Reading back what is stored

```
page show [route|url] [--only feature,bug,review,story,...]   one document of everything stored about the open page or the one given
page files [route|url]                                 the stored files of the page, by kind
```

Every stored file opens with frontmatter naming `host`, `page` (its title), `route` and `url`, plus what the file is: `feature` with `kind`, `region` and `where`; `bug` with `severity` and `evidence`; `kind: review` with `prompt` and `shots`; `kind: prep` with `score` and `version`; `kind: chart`; `kind: shared` with `pages`; `story` with `start`, `pace`, `last_run`, `last_result` and `video`. `page show` is the way in from a page: before working on a page, read it; it costs one call.

## Report

```
report [url]   one document of everything on record for the host, with a regression diff
```

`report` gathers the features, data, prep, security and bugs of a host into `<store>/<host>/report.md`. A finding that recurs on every page, a missing header say, is rolled up to one site-level line instead of repeating per route. It keeps a snapshot each run, so the next report names what is new and what is gone since the last one, which makes it a regression gate after a deploy.

## Data

```
collect page|site [route|url] [--depth --max --out]   the data a page shows, as one file per collection
data list|show|export [route|url]                         the collections on record
```

`collect` extracts with no model: tables and ARIA grids, definition lists, and repeated components, three or more siblings with the same tag and class list whose items carry two or more values. Utility classes such as Tailwind's are ignored when naming; a field is named by its data attribute, its semantic class, or its tag, title, heading, time, link, image, text. A collection is `<store>/<host>/data/<route>/<name>.md` with frontmatter `data`, `kind` (table, list or pairs), `host`, `page`, `route`, `url`, `region`, `component`, `where` and `fields`, then a markdown table, one row per item, item n at `<where> > :nth-child(n)`. `explore` collects along the way unless `--no-data`, and a re-collect replaces the page's collections. `page show` includes them.
