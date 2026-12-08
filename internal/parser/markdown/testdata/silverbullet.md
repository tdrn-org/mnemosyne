---
tags:
  - project
  - webdesign
aliases:
  - Relaunch 2026
status: in-progress
date: "2026-12-07"
---

# Website Relaunch Project Plan

This is a sample note for the project. Further details on the design guidelines can be found on the [[Design System 2026]] page.

## Important Notes

> **note** Project Goal
> The new website should go live by the end of Q1 and be fully accessible.

## Task List

* [x] Hold kick-off meeting
* [ ] Create wireframes [assigned: [[John Doe]]] [due: 2026-12-15]
* [ ] Finalize homepage copy ==urgent== #todo

## Open Project Tasks (Live Query)

${query[[
  from index.tag "task"
  where page == _CTX.currentPage.name and not done
  select { name = name, due = due }
]]}

## Notes & Ideas

* **Color Palette:** Use dark blue and white as primary colors. [category: design]
* **Performance:** Keep load times under 1.5 seconds.
* **Discarded:** ~~Homepage animations~~ (too distracting).

### Tracking Code Example

```javascript
console.log("Analytics initialized");
```

---
**Related Links:** [Official SilverBullet Documentation](https://docs.silverbullet.md) | Budget footnote[^1]

[^1]: The exact budget will be approved in the next management meeting.
