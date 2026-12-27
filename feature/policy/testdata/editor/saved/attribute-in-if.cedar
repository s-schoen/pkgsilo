permit (principal, action, resource)
when { if resource is Package then resource.name == "x" else true };
