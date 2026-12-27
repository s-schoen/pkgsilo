permit (principal, action, resource)
when { resource has owner }
when { resource.owner == principal };
