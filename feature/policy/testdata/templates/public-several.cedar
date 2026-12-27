// Anyone may pull internal: stable, testing
permit (
  principal == Anonymous::"anonymous",
  action == Action::"repository:pull",
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
) when { ["stable", "testing"].contains(context.distribution) };
