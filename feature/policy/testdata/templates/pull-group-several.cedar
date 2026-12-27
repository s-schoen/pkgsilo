// members of Web servers may pull internal: stable, testing
permit (
  principal in Group::"0198c5a2-0000-7000-8000-000000000003",
  action == Action::"repository:pull",
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
) when { ["stable", "testing"].contains(context.distribution) };
