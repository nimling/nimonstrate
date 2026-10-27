---
story: Hvergel home
base_url: http://localhost:8090
viewport: 1440x900
timeout: 10s
retries: 1
---

# Hvergel home

The home page of a local hvergel, `just dev` in the hvergel repository, signed in as its debug user.

## Before each

1. Open Home.
   ```
   go /
   ```

## The header names the page

1. The page header title reads Home and the tab is hvergel.
   ```
   expect 'role=heading[level=2]' exact:Home
   expect page title:hvergel
   ```

## The breadcrumb opens the pages list

1. Click Pages in the breadcrumb, and the pages answer.
   ```
   click 'css=nav[aria-label=breadcrumb] >> role=link[name="Pages"]'
   network wait /api/pages --status 200
   expect page url:/pages
   expect 'role=heading[level=2]' exact:Pages
   ```
2. The list has a row for Home.
   ```
   expect 'role=row >> has-text=Home' visible
   expect role=row count>=2
   ```

## Home fits a phone without sideways scrolling

1. Narrow the viewport to a phone.
   ```
   resize mobile
   ```
2. Nothing is wider than the viewport.
   ```
   expect page js:"document.documentElement.scrollWidth <= innerWidth"
   ```
