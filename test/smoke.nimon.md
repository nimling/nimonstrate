---
story: Smoke coupon
viewport: 1440x900
timeout: 10s
retries: 1
---

# Smoke coupon

The coupon page in `test/smoke.html`, run from the repository root with `nimon tests run test/smoke.nimon.md --base-url "file://$PWD/test"`.

## Before each

1. Open the smoke page.
   ```
   go /smoke.html
   ```

## The page names the coupon

1. The heading reads Coupon and the tab is Smoke.
   ```
   expect 'role=heading[level=1]' exact:Coupon
   expect page title:Smoke
   ```

## A known coupon applies

1. Enter SUMMER25 and apply it.
   ```
   fill label="Coupon" SUMMER25
   click role=button[name="Apply"]
   expect css=#out text:"Discount applied"
   ```

## An unknown coupon is refused

1. Enter another code and apply it.
   ```
   fill label="Coupon" WINTER10
   click role=button[name="Apply"]
   expect css=#out exact:"Unknown coupon"
   ```

## The size select picks Large

1. Choose Large and read the value back.
   ```
   select css=#size Large
   expect css=#size value:l
   ```

## The page fits a phone without sideways scrolling

1. Narrow the viewport to a phone.
   ```
   resize mobile
   ```
2. Nothing is wider than the viewport.
   ```
   expect page js:"document.documentElement.scrollWidth <= innerWidth"
   ```
