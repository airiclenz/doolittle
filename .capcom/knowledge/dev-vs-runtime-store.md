---
title: "Never write personal task data into this repository's .capcom: it tracks development only"
labels: [rule]
---

capcom has two unrelated roles in this project. Do not confuse them.

1. **Development tracker for this repository.** The `.capcom/` directory in this repo holds
   the issues and notes for building the product. File development tickets here.
2. **Runtime datastore of the product.** The finished product stores the owner's personal
   tasks in a separate, dedicated data repository that uses capcom's file format
   (see `d14-personal-data-repo`). That repository does not exist yet, and it is never
   this one.

Personal task data must never be written into this repository's `.capcom/` directory:
not in tests, spikes or demos either. A spike that needs a capcom store creates a
throwaway one outside this working tree.
