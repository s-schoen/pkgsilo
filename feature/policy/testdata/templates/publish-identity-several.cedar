// build-bot may publish to internal: stable, testing
permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action in [
    Action::"repository:read",
    Action::"repository:read:name",
    Action::"repository:readDistributions"
  ],
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
);

permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action == Action::"package:create",
  resource in Repository::"0198c5a2-0000-7000-8000-000000000001"
);

permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action == Action::"package:publish",
  resource in Repository::"0198c5a2-0000-7000-8000-000000000001"
) when { ["stable", "testing"].contains(context.distribution) };
