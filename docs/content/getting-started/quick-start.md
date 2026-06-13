---
title: "Quick start"
description: "Run your first cs50 command."
weight: 30
---

Once `cs50` is on your `PATH`:

```bash
cs50 --help       # see the command tree
cs50 version      # build info
```

This is a fresh scaffold, so the command tree is just `version` for now. Add
your first real command in `cli/`, build on the `cs50` library package,
and document it here.

A good first command usually fetches one thing and prints it as JSON, so the
output pipes straight into `jq` and the rest of your tools.
