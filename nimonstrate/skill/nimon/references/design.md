# Design

```
design system [url]        write DESIGN.md for the host from its live styles: colour, type, shape and component tokens
design element <target>    one element, a clipped image and its computed tokens, to recreate it elsewhere
```

The reverse of building a design system: nimon reads the rendered page and writes what it sees. `design system` emits a DESIGN.md with the token frontmatter and the sections a design tool reads, colours, typography, shapes, layout, components, drawn from the computed styles across the host. `design element` captures one element as a clipped png beside a markdown table of its font, colour, background, border, radius, shadow, padding, layout and any resolved CSS variables, enough to rebuild it in another project. `explore --design` and `review --design` capture the element of each feature and each bug the same way, beside its file.
