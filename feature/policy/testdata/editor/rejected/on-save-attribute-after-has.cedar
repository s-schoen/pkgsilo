permit (principal, action == Action::"package:read", resource)
when { resource has version && resource.nope == "x" };
