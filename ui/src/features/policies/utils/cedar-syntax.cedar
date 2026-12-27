// Every construct of Cedar's policy syntax. The server accepts the syntax, though not the names,
// which aren't in its schema.
@id("every \"construct\"")
@if
permit (
  principal is App::User in App::Group::"admins",
  action in [Action::"read", Action::"write",],
  resource == Repository::"// no comment",
)
when {
  if principal has address.city && !(context.count + 1 >= -2 * 3 - resource.size)
  then resource.path like "pool/*\*" || principal in [Group::"a", Group::"b"]
  else true
}
unless {
  ip(context["source ip"]).isInRange(ip("10.0.0.0/8")) /* the
  local network */ || { size: 1, "a key": [false, "\u{1F600}"], }.size != 1
};

forbid (principal in Group::"b", action == Action::"read", resource is Repository);

forbid (principal is User, action in Action::"read", resource in Group::"c")
when { resource is Repository in Group::"d" || context has "a key" || 1 < 2 && 2 <= 3 && 3 > 2 }; // End
