permit (
  principal,
  action in /* both */ [
    // Publishing
    Action::"package:publish",
    Action::"package:unpublish" /* the last one */
  ],
  resource in // The internal one.
    Repository::"0198c5a2-0000-7000-8000-000000000001"
)
when { context.distribution == "stable" };

permit (principal, action == /* pull */ Action::"repository:pull", resource)
when { context.distribution == "stable" };
