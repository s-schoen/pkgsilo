permit (principal, action, resource)
when { !(resource is Package) || resource.name == "x" };
